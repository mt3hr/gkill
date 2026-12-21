// Package unused_cache は、元データが無くなって使われなくなったキャッシュを、30日の猶予を置いて消します。
//
// キャッシュの種類は知りません。キャッシュフォルダ1つと「この名前は使用中か」を答える関数を受け取り、
// 未使用になった日の記録・猶予・削除だけを受け持ちます。
//
// 必ず守る条件:
//   - 「元データが無い」（Unused）と「今は確かめられない」（Indeterminate）を分ける。
//     Indeterminate のときは、日付も付けず、削除もしない
//   - 最終アクセス日時やファイルの古さでは判定しない
//   - 触るのは渡されたフォルダの中の、IsTarget に当てはまる名前だけ。リンクはたどらず、消さない
//
// 理由と却下案: documents/adr/0232-remove-unused-caches-after-30-days.md
package unused_cache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// GraceDays は、未使用になってから消すまでの日数です。意味検索のキャッシュ（semantic_search）と同じ値です。
const GraceDays = 30

// removingPrefix は、消している途中のフォルダに付ける名前の先頭です。
// 途中で止まっても、次の実行が名前だけで「消してよいもの」と分かるようにしています。
const removingPrefix = ".gkill_removing_"

// State は、キャッシュ1件が使われているかどうかの判定です。
type State int

const (
	// Indeterminate は、元データの有無を今は確かめられないことです（未接続・読み取り失敗など）。
	// 判定し忘れたときに消さないよう、ゼロ値にしています。
	Indeterminate State = iota
	// InUse は、元データが今もあることです。
	InUse
	// Unused は、元データが無いと確かめられたことです。
	Unused
)

// Judge は、キャッシュの名前それぞれが使用中かを答える関数を返します。
// 元データの列挙はこの中で行います。列挙が最後までできなかったら、Indeterminate を答えるかエラーを返します。
type Judge func(ctx context.Context, names []string) (func(name string) State, error)

// Target は、整理するキャッシュフォルダ1つです。
type Target struct {
	// Dir はキャッシュフォルダです。このフォルダ自体は、別のドライブへのリンクでもかまいません。
	Dir string
	// IsFolder は、キャッシュ1件がフォルダ（ZIP の展開先など）かどうかです。false なら1件が1ファイルです。
	IsFolder bool
	// Recursive は、下の階層のファイルも1件として数えるかどうかです。名前は / 区切りの相対パスになります。
	Recursive bool
	// IsTarget は、gkill が作ったキャッシュの名前かどうかを返します。false の名前には触りません。
	IsTarget func(name string) bool
	// Judge は使用中かどうかを判定します。
	Judge Judge
	// RemoveDirWhenEmpty は、中身が無くなったらフォルダも消すかどうかです。
	RemoveDirWhenEmpty bool
}

// Options は整理のしかたです。
type Options struct {
	// Now は今の時刻です。テストで日付を進められるように、呼び出し側から渡します。
	Now time.Time
	// DryRun は、何も書かず、何も消さずに、件数だけを数えるかどうかです。
	DryRun bool
	// SkipIfCheckedToday は、今日すでに確認したフォルダを飛ばすかどうかです。
	SkipIfCheckedToday bool
}

// Result は整理の結果です。ログと画面へそのまま出せるよう、件数と容量だけを持ちます。
type Result struct {
	// Checked は確認した件数です。InUse・NewlyUnused・Waiting・Restored・Deleted・Indeterminate・Failed の合計になります。
	Checked int
	// InUse は使用中の件数です（猶予中から戻ったものは Restored に数えます）。
	InUse int
	// NewlyUnused は、今回初めて未使用と分かった件数です。
	NewlyUnused int
	// Waiting は、未使用になってから30日たっていない件数です。
	Waiting int
	// Restored は、猶予中に元データが戻った件数です。
	Restored int
	// Deleted は消した件数です（DryRun のときは、消すはずの件数）。
	Deleted int
	// DeletedBytes は消した容量です。
	DeletedBytes int64
	// Indeterminate は、元データを確かめられず何もしなかった件数です。
	Indeterminate int
	// Failed は、消せなかった件数です。日付は残るので、次の実行でやり直します。
	Failed int
	// Ignored は、名前の形が違う・リンクであるなどの理由で触らなかった件数です。
	Ignored int
	// SkippedDirs は、今日すでに確認したので飛ばしたフォルダの数です。
	SkippedDirs int
}

// Add は、もう1つの結果を足します。
func (r *Result) Add(other Result) {
	r.Checked += other.Checked
	r.InUse += other.InUse
	r.NewlyUnused += other.NewlyUnused
	r.Waiting += other.Waiting
	r.Restored += other.Restored
	r.Deleted += other.Deleted
	r.DeletedBytes += other.DeletedBytes
	r.Indeterminate += other.Indeterminate
	r.Failed += other.Failed
	r.Ignored += other.Ignored
	r.SkippedDirs += other.SkippedDirs
}

// LogAttrs は、slog に渡す項目を返します。
func (r *Result) LogAttrs() []any {
	return []any{
		"checked", r.Checked,
		"in_use", r.InUse,
		"newly_unused", r.NewlyUnused,
		"waiting", r.Waiting,
		"restored", r.Restored,
		"deleted", r.Deleted,
		"deleted_bytes", r.DeletedBytes,
		"indeterminate", r.Indeterminate,
		"failed", r.Failed,
		"ignored", r.Ignored,
		"skipped_dirs", r.SkippedDirs,
	}
}

// Sweep は、キャッシュフォルダ1つを整理します。フォルダが無ければ何もしません。
//
// 呼び出す側は Lock を取っておきます（2つのプロセスが同じ管理ファイルを書かないように）。
//
// フォルダを開いたまま判定しません。判定（元データの列挙）は長くかかることがあり、
// その間 clear_cache がフォルダを消せるようにしておくためです。
func Sweep(ctx context.Context, target Target, options Options) (Result, error) {
	result := Result{}
	startedAt := time.Now()
	today := dayOf(options.Now)

	names, ledger, ignored, err := readCacheDir(target)
	if errors.Is(err, fs.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if options.SkipIfCheckedToday && ledger.LastCheckedDay == today {
		result.SkippedDirs = 1
		return result, nil
	}
	result.Ignored = ignored

	states, err := judgeAll(ctx, target, names)
	if err != nil {
		result.Checked, result.Indeterminate = len(names), len(names)
		return result, err
	}

	expired := []string{}
	for _, name := range names {
		if states[name] == Unused && ledger.isExpired(name, today) {
			expired = append(expired, name)
		}
	}
	// 消す直前に、消す候補だけをもう一度確かめる。1回目の判定の間に戻ってきた元データのキャッシュを消さないため
	if len(expired) != 0 {
		again, err := judgeAll(ctx, target, expired)
		if err != nil {
			result.Checked, result.Indeterminate = len(names), len(names)
			return result, err
		}
		for _, name := range expired {
			states[name] = again[name]
		}
	}

	root, err := os.OpenRoot(target.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		// 判定の間に clear_cache で消された
		return Result{}, nil
	}
	if err != nil {
		return result, fmt.Errorf("error at open cache dir: %w", err)
	}
	defer func() { _ = root.Close() }()

	// 判定の間に消えたものは数えない。1件ずつ stat せずに、一覧を読み直して確かめる
	remaining, _, err := listNames(root, target)
	if err != nil {
		return result, err
	}
	next := ledgerFile{LastCheckedDay: today, Unused: map[string]int64{}}
	for _, name := range names {
		if _, isFound := slices.BinarySearch(remaining, name); !isFound {
			continue
		}
		result.Checked++
		since, isMarked := ledger.Unused[name]
		switch {
		case states[name] == Indeterminate:
			result.Indeterminate++
			if isMarked {
				next.Unused[name] = since
			}
		case states[name] == InUse:
			if isMarked {
				result.Restored++
			} else {
				result.InUse++
			}
		case !isMarked:
			result.NewlyUnused++
			next.Unused[name] = today
		case !ledger.isExpired(name, today):
			result.Waiting++
			if since <= 0 || since > today {
				since = today // 時計が進んでいた間に付いた未来の日付など、ありえない日付は今日から数え直す
			}
			next.Unused[name] = since
		default:
			deleted, size, err := removeEntry(ctx, root, target, name, startedAt, options.DryRun)
			switch {
			case err != nil:
				result.Failed++
				next.Unused[name] = since
			case !deleted:
				// 判定を始めた後に作り直されている。使われ始めたのかもしれないので、次の実行に任せる
				result.Waiting++
				next.Unused[name] = since
			default:
				result.Deleted++
				result.DeletedBytes += size
			}
		}
	}
	if options.DryRun {
		return result, nil
	}
	if err := cleanUpRemovingDirs(root); err != nil {
		result.Failed++
	}
	if target.RemoveDirWhenEmpty && len(next.Unused) == 0 && removeDirIfEmpty(root, target.Dir) {
		return result, nil
	}
	if err := writeLedger(root, next); err != nil {
		return result, fmt.Errorf("error at write unused cache ledger: %w", err)
	}
	return result, nil
}

// dayOf は日付を1つの整数にします。意味検索のキャッシュと同じ数え方です。
func dayOf(t time.Time) int64 {
	return t.Unix() / 86400
}

func judgeAll(ctx context.Context, target Target, names []string) (map[string]State, error) {
	states := make(map[string]State, len(names))
	if len(names) == 0 {
		return states, nil
	}
	stateOf, err := target.Judge(ctx, names)
	if err != nil {
		return nil, fmt.Errorf("error at judge unused cache: %w", err)
	}
	// 途中で止められた列挙の結果は、足りないかもしれないので使わない
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, name := range names {
		states[name] = stateOf(name)
	}
	return states, nil
}

// readCacheDir は、整理の対象になる名前と、前回までの記録を読みます。ignored は、名前の形が違うかリンクなので触らないものの数です。
func readCacheDir(target Target) (names []string, ledger ledgerFile, ignored int, err error) {
	root, err := os.OpenRoot(target.Dir)
	if err != nil {
		return nil, ledgerFile{}, 0, fmt.Errorf("error at open cache dir: %w", err)
	}
	defer func() { _ = root.Close() }()

	names, ignored, err = listNames(root, target)
	if err != nil {
		return nil, ledgerFile{}, 0, err
	}
	return names, readLedger(root), ignored, nil
}

// listNames は、整理の対象になる名前を並べ替えて返します。
func listNames(root *os.Root, target Target) (names []string, ignored int, err error) {
	var readDir func(dir string) error
	readDir = func(dir string) error {
		entries, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			return fmt.Errorf("error at read cache dir: %w", err)
		}
		for _, entry := range entries {
			name := path.Join(dir, entry.Name())
			if dir == "." && isOwnFile(name) {
				continue
			}
			if target.Recursive && entry.Type().IsDir() {
				if err := readDir(name); err != nil {
					return err
				}
				continue
			}
			if !isExpectedType(entry.Type(), target.IsFolder) || !target.IsTarget(name) {
				ignored++
				continue
			}
			names = append(names, name)
		}
		return nil
	}
	if err := readDir("."); err != nil {
		return nil, 0, err
	}
	slices.Sort(names)
	return names, ignored, nil
}

// isExpectedType は、通常のファイル（IsFolder なら通常のフォルダ）かどうかを返します。
// シンボリックリンクと Windows のジャンクションは、どちらでもないので false になります。
func isExpectedType(mode fs.FileMode, isFolder bool) bool {
	if isFolder {
		return mode.Type() == fs.ModeDir
	}
	return mode.IsRegular()
}

// IsOwnName は、このパッケージがキャッシュフォルダの中に作るもの（管理ファイル・消している途中のフォルダ）かどうかを返します。
// キャッシュフォルダの中身を配信する側が、これを配信しないために使います。
func IsOwnName(name string) bool {
	return isOwnFile(name)
}

func isOwnFile(name string) bool {
	return name == ledgerFileName || strings.HasPrefix(name, ledgerTmpPrefix) || strings.HasPrefix(name, removingPrefix)
}

// removeEntry はキャッシュ1件を消します。判定を始めた後に更新されていたら、消さずに false を返します。
func removeEntry(ctx context.Context, root *os.Root, target Target, name string, startedAt time.Time, isDryRun bool) (deleted bool, size int64, err error) {
	if err := ctx.Err(); err != nil {
		return false, 0, err
	}
	// 一覧を読んだ後にリンクへ差し替えられていないか、消す直前の情報で確かめる
	info, err := root.Lstat(name)
	if err != nil {
		return false, 0, fmt.Errorf("error at stat unused cache: %w", err)
	}
	if !isExpectedType(info.Mode(), target.IsFolder) {
		return false, 0, fmt.Errorf("unexpected type of cache entry")
	}
	if info.ModTime().After(startedAt) {
		return false, 0, nil
	}
	if !target.IsFolder {
		if isDryRun {
			return true, info.Size(), nil
		}
		if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, 0, fmt.Errorf("error at remove unused cache file: %w", err)
		}
		removeEmptyParents(root, name)
		return true, info.Size(), nil
	}

	size = folderSize(root, name)
	if isDryRun {
		return true, size, nil
	}
	// 先に名前を変える。中のファイルが使用中なら Windows ではここで失敗し、中身が半分だけ消えた状態にならない
	removing := removingPrefix + name
	if err := root.RemoveAll(removing); err != nil {
		return false, 0, fmt.Errorf("error at remove leftover of unused cache folder: %w", err)
	}
	if err := root.Rename(name, removing); err != nil {
		return false, 0, fmt.Errorf("error at rename unused cache folder: %w", err)
	}
	// 名前を変えた後は、もうキャッシュとしては使われない。中身を消しきれなくても、次の実行が cleanUpRemovingDirs で片付ける
	_ = root.RemoveAll(removing)
	return true, size, nil
}

// cleanUpRemovingDirs は、前の実行が消している途中で止まったフォルダを片付けます。
func cleanUpRemovingDirs(root *os.Root) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("error at read cache dir: %w", err)
	}
	var errs []error
	for _, entry := range entries {
		if entry.Type() == fs.ModeDir && strings.HasPrefix(entry.Name(), removingPrefix) {
			errs = append(errs, root.RemoveAll(entry.Name()))
		}
	}
	return errors.Join(errs...)
}

func folderSize(root *os.Root, name string) int64 {
	size := int64(0)
	_ = fs.WalkDir(root.FS(), name, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return nil // 容量はログに出すだけなので、読めないものは数えない
		}
		if info, err := entry.Info(); err == nil {
			size += info.Size()
		}
		return nil
	})
	return size
}

// removeEmptyParents は、ファイルを消して空になった途中のフォルダを消します。空でなければ Remove が失敗するので、そこで止まります。
func removeEmptyParents(root *os.Root, name string) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if err := root.Remove(dir); err != nil {
			return
		}
	}
}

// removeDirIfEmpty は、管理ファイルのほかに何も無ければ、キャッシュフォルダごと消します。
func removeDirIfEmpty(root *os.Root, dir string) bool {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Name() != ledgerFileName {
			return false
		}
	}
	if err := root.Remove(ledgerFileName); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	// 開いたままだと Windows では消せない。閉じた後の消し方は Remove なので、間に何か作られていれば失敗して残る
	_ = root.Close()
	return os.Remove(dir) == nil
}
