package reps

// IDFのファイルから作るキャッシュ（サムネイル・互換動画・ZIPの展開先）のうち、元のファイルが無くなったものを探す。
// 日付の記録・猶予・削除は dao/unused_cache が受け持つ。ここは「使用中か」を答えるだけ。
// 理由と却下案: documents/adr/0232-remove-unused-caches-after-30-days.md

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 派生キャッシュの種類です。caches の下のフォルダ名をそのまま使います。
const (
	ThumbCacheDirName = "thumb_cache"
	VideoCacheDirName = "video_cache"
	ZipCacheDirName   = "zip_cache"
)

// ErrCacheSourceUnavailable は、元のファイルがあるかどうかを今は確かめられないことです（未接続・読み取り失敗など）。
// 「元のファイルが無い」とは別のもので、このエラーになった範囲では、未使用の記録も削除もしません。
//
// メッセージにパスやファイル名を入れません（そのままログに出すため）。
var ErrCacheSourceUnavailable = errors.New("cache source is not available")

// derivedCacheKind は、派生キャッシュ1種類の名前の決まりです。
type derivedCacheKind struct {
	isFolder bool
	// parse は、キャッシュの名前から元のファイルを表すキーを取り出します。キーは「ハッシュ_残り」の形です。
	// gkill が付ける形の名前でなければ ok が false、もう使われない名前（書きかけ・古い世代）なら isObsolete が true です。
	parse func(name string) (key string, isObsolete bool, ok bool)
	// keyOf は、元のファイルのキーを返します。parse が返すキーと同じ形にします。
	hashOf func(contentDir string, rel string) string
	keyOf  func(hash string, info fs.FileInfo) string
}

// 名前の形は、作る側（thumbCacheNameFor・CompatCacheName・ZipCacheFolderName と一時ファイルの名前）に合わせています。
// 作る側だけを変えると、使用中のキャッシュが「形の違う名前」になって残り続けるか、未使用とみなされます
// （TestDerivedCacheKindParsesGeneratedNames が食い違いを見つけます）。
var (
	thumbCacheNamePattern = regexp.MustCompile(`^([0-9a-f]{40}_\d+)_\d+x\d+(?:_fit)?\.jpg(\.failed|(?:\.\d+\.\d+)?\.tmp(?:\.[a-z]+)?)?$`)
	videoCacheNamePattern = regexp.MustCompile(`^([0-9a-f]{40}_\d+)_compat_(\d+)p\.mp4(\.failed|\.nocompat-g\d+|\.tmp\.mp4)?$`)
	zipCacheNamePattern   = regexp.MustCompile(`^([0-9a-f]{40})(_\d+_-?\d+)?(\.tmp)?$`)
)

var derivedCacheKinds = map[string]derivedCacheKind{
	ThumbCacheDirName: {
		parse: func(name string) (string, bool, bool) {
			match := thumbCacheNamePattern.FindStringSubmatch(name)
			if match == nil {
				return "", false, false
			}
			return match[1], match[2] != "" && match[2] != thumbFailedMarkerSuffix, true
		},
		hashOf: hashOfRel,
		keyOf:  hashAndSizeKey,
	},
	VideoCacheDirName: {
		parse: func(name string) (string, bool, bool) {
			match := videoCacheNamePattern.FindStringSubmatch(name)
			if match == nil {
				return "", false, false
			}
			isCurrentSuffix := match[3] == "" || match[3] == compatFailedMarkerSuffix || match[3] == noCompatMarkerSuffix
			return match[1], match[2] != fmt.Sprint(compatVideoMaxHeight) || !isCurrentSuffix, true
		},
		hashOf: hashOfRel,
		keyOf:  hashAndSizeKey,
	},
	ZipCacheDirName: {
		isFolder: true,
		parse: func(name string) (string, bool, bool) {
			match := zipCacheNamePattern.FindStringSubmatch(name)
			if match == nil {
				return "", false, false
			}
			// 大きさと更新時刻の無い名前は、2026-12-21 より前の形。中身が今のZIPと同じかを確かめられないので使わない
			return match[1] + match[2], match[2] == "" || match[3] != "", true
		},
		hashOf: func(contentDir string, rel string) string {
			return zipCacheHash(idfContentPath(contentDir, rel))
		},
		keyOf: zipCacheKey,
	},
}

func hashOfRel(_ string, rel string) string {
	sum := sha1.Sum([]byte(rel))
	return hex.EncodeToString(sum[:])
}

func hashAndSizeKey(hash string, info fs.FileInfo) string {
	return fmt.Sprintf("%s_%d", hash, info.Size())
}

func zipCacheHash(zipFilePath string) string {
	sum := sha1.Sum([]byte(zipFilePath))
	return hex.EncodeToString(sum[:])
}

func zipCacheKey(hash string, info fs.FileInfo) string {
	return fmt.Sprintf("%s_%d_%d", hash, info.Size(), info.ModTime().UnixNano())
}

// ZipCacheFolderName は、ZIPの展開先フォルダの名前を返します。
//
// パスに加えて大きさと更新時刻も入れます。パスだけだと、同じ名前のままZIPを差し替えても古い展開先が使われ続け、
// 前の中身が表示されたままになります。
func ZipCacheFolderName(zipFilePath string) (string, error) {
	info, err := os.Stat(zipFilePath)
	if err != nil {
		return "", fmt.Errorf("error at stat zip file: %w", err)
	}
	return zipCacheKey(zipCacheHash(zipFilePath), info), nil
}

// derivedCacheReferencer は、派生キャッシュの元になるファイルを確かめられる rep です。末端の実装だけが持ちます。
type derivedCacheReferencer interface {
	// derivedCacheContentDir は、ファイルの置いてあるフォルダを返します。
	derivedCacheContentDir() string
	// existingDerivedCacheKeys は、今あるファイルのうち、wanted に入っているもののキーを keys へ足します。
	// 全部を確かめられなければ ErrCacheSourceUnavailable を返します。
	existingDerivedCacheKeys(ctx context.Context, kind derivedCacheKind, wanted wantedCacheKeys, keys map[string]struct{}) error
}

// wantedCacheKeys は、キャッシュフォルダにあるものだけを探すための集合です。
type wantedCacheKeys struct {
	hashes map[string]struct{}
	keys   map[string]struct{}
}

// DerivedCacheConfig は、記録先の設定を見て答える側（dao）が渡すものです。
type DerivedCacheConfig struct {
	// IsUnresolved は、folderName のキャッシュを使っているかもしれないのに、今は確かめられない設定が残っているかを返します。
	// loadedDirs は、folderName を使う読み込み済みの rep の置き場所です（無ければ空）。
	IsUnresolved func(folderName string, loadedDirs []string) bool
}

// RemoveUnusedDerivedCaches は、利用者1人の派生キャッシュ1種類（cacheName）を整理します。
//
// 同じ名前のフォルダを指す rep は、同じキャッシュフォルダを共有します（derivedCacheDirForUser）。
// rep ごとに判定すると、もう一方の rep が使っているキャッシュを消すので、キャッシュフォルダごとに全部の rep を合わせて判定します。
func (g *GkillRepositories) RemoveUnusedDerivedCaches(ctx context.Context, cacheName string, userID string, config DerivedCacheConfig, options unused_cache.Options) (unused_cache.Result, error) {
	total := unused_cache.Result{}
	kind, ok := derivedCacheKinds[cacheName]
	if !ok {
		return total, fmt.Errorf("unknown derived cache kind: %q", cacheName)
	}
	userDir, err := UserCacheDir(cacheName, userID)
	if err != nil {
		return total, err
	}
	folders, err := os.ReadDir(userDir)
	if errors.Is(err, fs.ErrNotExist) {
		return total, nil
	}
	if err != nil {
		return total, fmt.Errorf("error at read %s: %w", cacheName, err)
	}

	leaves, err := g.IDFKyouReps.UnWrapTyped()
	if err != nil {
		return total, fmt.Errorf("error at unwrap idf reps: %w", err)
	}
	repsOfFolder := map[string][]IDFKyouRepository{}
	for _, leaf := range leaves {
		referencer, ok := leaf.(derivedCacheReferencer)
		if !ok {
			return total, fmt.Errorf("error at list derived cache source from %T: %w", leaf, ErrCacheSourceUnavailable)
		}
		folderName := foldCacheName(filepath.Base(derivedCacheDirForUser(cacheName, userID, referencer.derivedCacheContentDir())))
		repsOfFolder[folderName] = append(repsOfFolder[folderName], leaf)
	}
	failedFolders := map[string]struct{}{}
	for _, failure := range g.LoadFailures() {
		failedFolders[foldCacheName(failure.RepName)] = struct{}{}
	}

	var errs []error
	for _, folder := range folders {
		if err := ctx.Err(); err != nil {
			return total, errors.Join(append(errs, err)...)
		}
		if folder.Type() != fs.ModeDir {
			total.Ignored++
			continue
		}
		folderName := foldCacheName(folder.Name())
		folderReps := repsOfFolder[folderName]
		_, hasFailure := failedFolders[folderName]
		result, err := unused_cache.Sweep(ctx, unused_cache.Target{
			Dir:      filepath.Join(userDir, folder.Name()),
			IsFolder: kind.isFolder,
			IsTarget: func(name string) bool {
				_, _, ok := kind.parse(name)
				return ok
			},
			Judge: func(ctx context.Context, names []string) (func(string) unused_cache.State, error) {
				if hasFailure {
					return nil, fmt.Errorf("a repository is detached: %w", ErrCacheSourceUnavailable)
				}
				return judgeDerivedCache(ctx, kind, folder.Name(), folderReps, config, names)
			},
			// 使う rep が無いフォルダだけ、空になったら消す（ある rep のものは、すぐにまた作られる）
			RemoveDirWhenEmpty: len(folderReps) == 0,
		}, options)
		total.Add(result)
		if errors.Is(err, ErrCacheSourceUnavailable) {
			slog.Log(ctx, gkill_log.Info, "unused cache check is skipped because its source is not available", "cache", cacheName, "reason", fmt.Sprintf("%q", err), "indeterminate", result.Indeterminate)
			continue
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// foldCacheName は、大文字小文字を区別しない環境で同じフォルダになる名前をそろえます。
func foldCacheName(name string) string {
	if derivedCacheIgnoreNameCase {
		return strings.ToLower(name)
	}
	return name
}

func judgeDerivedCache(ctx context.Context, kind derivedCacheKind, folderName string, folderReps []IDFKyouRepository, config DerivedCacheConfig, names []string) (func(string) unused_cache.State, error) {
	loadedDirs := []string{}
	for _, rep := range folderReps {
		loadedDirs = append(loadedDirs, rep.(derivedCacheReferencer).derivedCacheContentDir())
	}
	if config.IsUnresolved(folderName, loadedDirs) {
		return nil, fmt.Errorf("a configured repository is not loaded: %w", ErrCacheSourceUnavailable)
	}

	wanted := wantedCacheKeys{hashes: make(map[string]struct{}, len(names)), keys: make(map[string]struct{}, len(names))}
	for _, name := range names {
		if key, isObsolete, ok := kind.parse(name); ok && !isObsolete {
			hash, _, _ := strings.Cut(key, "_")
			wanted.hashes[hash] = struct{}{}
			wanted.keys[key] = struct{}{}
		}
	}
	keys := map[string]struct{}{}
	for _, rep := range folderReps {
		if err := rep.(derivedCacheReferencer).existingDerivedCacheKeys(ctx, kind, wanted, keys); err != nil {
			return nil, err
		}
	}
	return func(name string) unused_cache.State {
		key, isObsolete, ok := kind.parse(name)
		if !ok {
			return unused_cache.Indeterminate
		}
		if isInSet(keys, key) && !isObsolete {
			return unused_cache.InUse
		}
		return unused_cache.Unused
	}, nil
}

func isInSet(set map[string]struct{}, value string) bool {
	_, exist := set[value]
	return exist
}

func (i *idfKyouRepositorySQLite3Impl) derivedCacheContentDir() string {
	return i.contentDir
}

// existingDerivedCacheKeys の仕様は derivedCacheReferencer を参照。
//
// 索引（IDF テーブル）の行ではなく、ディスクにあるファイルを見ます。索引は追加専用で、消えたファイルの行も残るからです。
// 逆に、gkill の画面で削除した記録でも、ファイルがあれば使用中です（記録は元に戻せる）。
func (i *idfKyouRepositorySQLite3Impl) existingDerivedCacheKeys(ctx context.Context, kind derivedCacheKind, wanted wantedCacheKeys, keys map[string]struct{}) error {
	// 接続が切れたドライブは「空のフォルダ」に見えることがある。索引のDBが見えるかどうかで、列挙の前後に確かめる
	if err := i.requireDerivedCacheSource(); err != nil {
		return err
	}
	targetFiles, err := i.findTargetFilesForDerivedCache(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("index is not readable: %w", ErrCacheSourceUnavailable)
	}
	basesOfDir := map[string][]string{}
	for _, targetFile := range targetFiles {
		rel := strings.TrimPrefix(filepath.ToSlash(targetFile), "/")
		if rel == "" {
			continue
		}
		dir := path.Dir(rel)
		basesOfDir[dir] = append(basesOfDir[dir], path.Base(rel))
	}

	vanished := map[string]bool{}
	for dir, bases := range basesOfDir {
		if err := ctx.Err(); err != nil {
			return err
		}
		absDir := i.contentDir
		if dir != "." {
			joined, ok := SecureJoin(i.contentDir, dir)
			if !ok {
				continue // rep の外を指す行。キャッシュを作る側も受け付けない
			}
			absDir = joined
		}
		entries, err := os.ReadDir(absDir)
		if err != nil {
			if !isVanishedUnder(i.contentDir, absDir, vanished) {
				return fmt.Errorf("a folder is not readable: %w", ErrCacheSourceUnavailable)
			}
			continue
		}
		if err := i.addExistingKeysInDir(kind, dir, absDir, entries, bases, wanted, keys); err != nil {
			return err
		}
	}
	return i.requireDerivedCacheSource()
}

func (i *idfKyouRepositorySQLite3Impl) requireDerivedCacheSource() error {
	if info, err := os.Stat(i.contentDir); err != nil || !info.IsDir() {
		return fmt.Errorf("content folder is not found: %w", ErrCacheSourceUnavailable)
	}
	if info, err := os.Stat(i.idDBFile); err != nil || info.IsDir() {
		return fmt.Errorf("index file is not found: %w", ErrCacheSourceUnavailable)
	}
	return nil
}

// addExistingKeysInDir は、1つのフォルダにあるファイルのキーを足します。
//
// 拡張子では絞りません。絞り方がキャッシュを作る側と食い違うと、使用中のキャッシュを未使用とみなすためです。
// 大きさと更新時刻を見るのは、キャッシュ側にハッシュがあったファイルだけです。
func (i *idfKyouRepositorySQLite3Impl) addExistingKeysInDir(kind derivedCacheKind, dir string, absDir string, entries []fs.DirEntry, indexedBases []string, wanted wantedCacheKeys, keys map[string]struct{}) error {
	entryOfLowerName := map[string]fs.DirEntry{}
	addKey := func(name string, entry fs.DirEntry) error {
		hash := kind.hashOf(i.contentDir, path.Join(dir, name))
		if !isInSet(wanted.hashes, hash) {
			return nil
		}
		// 一覧の情報で足りれば、1件ずつの stat はしない（外付けのドライブでは、数十万件の stat だけで長く待つ。ADR-0212）。
		// 一覧の大きさと更新時刻は古いことがある（Windows のハードリンクなど）ので、合わないときだけ stat で確かめる
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			if key := kind.keyOf(hash, info); isInSet(wanted.keys, key) {
				keys[key] = struct{}{}
				return nil
			}
		}
		info, err := os.Stat(filepath.Join(absDir, entry.Name()))
		if errors.Is(err, fs.ErrNotExist) && entry.Type()&fs.ModeSymlink == 0 {
			return nil // 一覧を読んだ後に消えた
		}
		if err != nil {
			// 先の無いリンクは、リンク先のドライブが外れているだけかもしれない
			return fmt.Errorf("a file is not readable: %w", ErrCacheSourceUnavailable)
		}
		if !info.IsDir() {
			keys[kind.keyOf(hash, info)] = struct{}{}
		}
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := addKey(entry.Name(), entry); err != nil {
			return err
		}
		if derivedCacheIgnoreNameCase {
			entryOfLowerName[strings.ToLower(entry.Name())] = entry
		}
	}
	// 索引と実際のファイル名で大文字小文字が違うと、キャッシュの名前は索引の綴りで作られている
	for _, base := range indexedBases {
		entry, exist := entryOfLowerName[strings.ToLower(base)]
		if !exist || entry.Name() == base {
			continue
		}
		if err := addKey(base, entry); err != nil {
			return err
		}
	}
	return nil
}

// isVanishedUnder は、読めなかったフォルダ absDir が「本当に無くなった」と確かめられたかを返します。
//
// 親の一覧に名前が無いときだけ true です。名前があるのに読めない（権限・リンク切れ・読み取り失敗）ときは false で、
// 呼び出し側は「確かめられない」として扱います。
func isVanishedUnder(rootDir string, absDir string, known map[string]bool) bool {
	if isVanished, exist := known[absDir]; exist {
		return isVanished
	}
	isVanished := func() bool {
		parent := filepath.Dir(absDir)
		if absDir == filepath.Clean(rootDir) || parent == absDir {
			return false
		}
		entries, err := os.ReadDir(parent)
		if err != nil {
			return isVanishedUnder(rootDir, parent, known)
		}
		name := foldCacheName(filepath.Base(absDir))
		for _, entry := range entries {
			if foldCacheName(entry.Name()) == name {
				return entry.Type().IsRegular() // 同じ名前のファイルに置き換わっていれば、フォルダは無い
			}
		}
		return true
	}()
	known[absDir] = isVanished
	return isVanished
}

// lockForClearCache は、キャッシュを丸ごと消す間、未使用のキャッシュの整理と重ならないようにします。
func lockForClearCache() (unlock func()) {
	return unused_cache.LockForClear(os.ExpandEnv(gkill_options.CacheDir))
}
