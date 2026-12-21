package dao

// 使われなくなったキャッシュを、利用者1人ぶんまとめて整理する。
// 猶予と削除は dao/unused_cache、IDFのファイルの確認は dao/reps/unused_derived_cache.go が受け持ち、
// ここは記録先の設定とプラグインのフォルダを見て「参照元が残っているか」を答える。
// 理由と却下案: documents/adr/0232-remove-unused-caches-after-30-days.md

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// UnusedCacheKind は、整理するキャッシュの種類です。値は remove_unused_cache の引数と同じです。
type UnusedCacheKind string

const (
	UnusedCacheThumb    UnusedCacheKind = "thumb"
	UnusedCacheVideo    UnusedCacheKind = "video"
	UnusedCacheZip      UnusedCacheKind = "zip"
	UnusedCachePlugin   UnusedCacheKind = "plugin"
	UnusedCacheLocalRep UnusedCacheKind = "local_rep"
)

// AllUnusedCacheKinds は、整理できるキャッシュの全種類です。
//
// 意味検索のキャッシュは入りません。同じ規則の整理を generate_semantic_cache が行うためです（semantic_search.RemoveUnused）。
var AllUnusedCacheKinds = []UnusedCacheKind{UnusedCacheThumb, UnusedCacheVideo, UnusedCacheZip, UnusedCachePlugin, UnusedCacheLocalRep}

// PluginCacheDirName はプラグインが作るキャッシュの保存先です（plugin/sdk/cache_path.go と同じ場所）。
const PluginCacheDirName = "plugin_cache"

// derivedCacheNameOf は、記録先のファイルから作るキャッシュの、caches の下のフォルダ名です。
var derivedCacheNameOf = map[UnusedCacheKind]string{
	UnusedCacheThumb: reps.ThumbCacheDirName,
	UnusedCacheVideo: reps.VideoCacheDirName,
	UnusedCacheZip:   reps.ZipCacheDirName,
}

// UnusedCacheRequest は、整理の対象と条件です。
type UnusedCacheRequest struct {
	UserID string
	Device string
	Kinds  []UnusedCacheKind
	// LoadRepositories は、記録先をまだ読み込んでいない利用者のぶんを、読み込んでから整理するかどうかです。
	// false なら、サムネイル・動画・ZIP は飛ばします。読み込みは重いので、サーバの自動実行では行いません。
	LoadRepositories bool
	Options          unused_cache.Options
}

// UnusedCacheReport は、キャッシュ1種類の結果です。
type UnusedCacheReport struct {
	Kind   UnusedCacheKind
	Result unused_cache.Result
}

// RemoveUnusedCaches は、元データが無くなって30日たったキャッシュを消します。結果は件数だけをログにも残します。
//
// ほかのプロセスが整理中なら、何もせずに unused_cache.ErrLocked を返します。
// 元データを確かめられなかっただけのときは、エラーにしません（結果の Indeterminate に数えます）。
func (g *GkillDAOManager) RemoveUnusedCaches(ctx context.Context, request UnusedCacheRequest) ([]UnusedCacheReport, error) {
	unlock, err := unused_cache.Lock(os.ExpandEnv(gkill_options.CacheDir))
	if err != nil {
		return nil, err
	}
	defer unlock()

	if err := g.requireSeparateCacheDirOfUser(ctx, request.UserID); err != nil {
		return nil, err
	}
	allDefines, err := g.ConfigDAOs.RepositoryDAO.GetAllRepositories(ctx)
	if err != nil {
		return nil, fmt.Errorf("error at get all repositories: %w", err)
	}
	defines := repositoryDefines(slices.DeleteFunc(slices.Clone(allDefines), func(define *user_config.Repository) bool { return define.UserID != request.UserID }))

	reports := []UnusedCacheReport{}
	var errs []error
	for _, kind := range request.Kinds {
		if err := ctx.Err(); err != nil {
			return reports, errors.Join(append(errs, err)...)
		}
		var result unused_cache.Result
		var err error
		switch kind {
		case UnusedCacheThumb, UnusedCacheVideo, UnusedCacheZip:
			_, repositories, isLoaded := g.lookupRepositories(request.UserID, request.Device)
			if !isLoaded {
				if !request.LoadRepositories {
					continue
				}
				if repositories, err = g.GetRepositories(request.UserID, request.Device); err != nil {
					errs = append(errs, fmt.Errorf("error at get repositories: %w", err))
					continue
				}
			}
			result, err = repositories.RemoveUnusedDerivedCaches(ctx, derivedCacheNameOf[kind], request.UserID, reps.DerivedCacheConfig{
				IsUnresolved: func(folderName string, loadedDirs []string) bool {
					return defines.isDirectoryUnresolved(request.Device, folderName, loadedDirs)
				},
			}, request.Options)
		case UnusedCachePlugin:
			result, err = removeUnusedPluginCaches(ctx, request.UserID, request.Options)
		case UnusedCacheLocalRep:
			result, err = removeUnusedLocalRepCaches(ctx, request.UserID, defines, request.Options)
		default:
			err = fmt.Errorf("unknown cache kind: %q", kind)
		}
		if errors.Is(err, reps.ErrCacheSourceUnavailable) {
			slog.Log(ctx, gkill_log.Info, "unused cache check is skipped because its source is not available", "cache", string(kind), "reason", fmt.Sprintf("%q", err), "indeterminate", result.Indeterminate)
			err = nil
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("error at remove unused %s cache: %w", kind, err))
		}
		reports = append(reports, UnusedCacheReport{Kind: kind, Result: result})
		slog.Log(ctx, gkill_log.Info, "unused cache checked", append([]any{"cache", string(kind), "user_id", fmt.Sprintf("%q", request.UserID), "dry_run", request.Options.DryRun}, result.LogAttrs()...)...)
	}
	return reports, errors.Join(errs...)
}

// requireSeparateCacheDirOfUser は、利用者が実在し、キャッシュのフォルダがほかの利用者と重ならないことを確かめます。
//
// 大文字小文字を区別しない環境では、大小だけが違う2人の利用者が同じフォルダを使います。
// 片方の設定だけで判定すると、もう1人が使っているキャッシュを消してしまいます。
func (g *GkillDAOManager) requireSeparateCacheDirOfUser(ctx context.Context, userID string) error {
	accounts, err := g.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		return fmt.Errorf("error at get all accounts: %w", err)
	}
	isFound, isShared := false, false
	for _, account := range accounts {
		if account.UserID == userID {
			isFound = true
		} else if foldRepPath(account.UserID) == foldRepPath(userID) {
			isShared = true
		}
	}
	if !isFound {
		return fmt.Errorf("user is not found: %q", userID)
	}
	if isShared {
		return fmt.Errorf("cache folder is shared with another user whose id differs only in case: %q", userID)
	}
	return nil
}

// repositoryDefines は、利用者1人の記録先の設定（全端末・無効にしたものも含む）です。
type repositoryDefines []*user_config.Repository

// isDirectoryUnresolved は、folderName という名前のフォルダを指す設定のうち、
// 今の rep（loadedDirs）に入っていないものが残っているかを返します。
//
// 残っていれば、その記録先は「外された」のではなく「今は見えない・無効にしてある」だけかもしれないので、
// folderName のキャッシュを判定してはいけません。
//
//   - 読み込み済みの rep があるとき（loadedDirs が空でない）は、この端末の設定だけを見る。
//     別の端末の同じ名前の記録先は、この端末のキャッシュを使わないため
//   - 読み込み済みの rep が無いときは、別の端末の設定も見る。端末名を変えた後に、前の名前の設定が残っていることがあるため
func (r repositoryDefines) isDirectoryUnresolved(device string, folderName string, loadedDirs []string) bool {
	isLoaded := func(dir string) bool {
		return slices.ContainsFunc(loadedDirs, func(loadedDir string) bool {
			return foldRepPath(normalizeRepFilePattern(loadedDir)) == foldRepPath(dir)
		})
	}
	for _, define := range r {
		isCurrentDevice := define.Device == device
		if define.Type != "directory" || (len(loadedDirs) != 0 && !isCurrentDevice) {
			continue
		}
		pattern := normalizeRepFilePattern(os.ExpandEnv(define.File))
		dir, base := splitRepFilePattern(pattern)
		// 波括弧などのパターンは1つの名前だけでは確かめられないので、当てはまるかもしれないものとして残す
		if !strings.ContainsAny(base, "{(") && !matchRepFileSegment(strings.ReplaceAll(base, "..", ""), folderName) {
			continue
		}
		if !repFilePatternHasWildcard(pattern) {
			if isLoaded(pattern) {
				continue
			}
			return true
		}
		if repFilePatternNeedsWalk(pattern) || !isCurrentDevice {
			return true
		}
		entries, err := os.ReadDir(filepath.FromSlash(dir))
		if err != nil {
			return true
		}
		// 接続が切れたドライブは空のフォルダに見えることがある。パターンに当てはまるものが1つも無ければ、確かめられたことにしない
		hasMatch := false
		for _, entry := range entries {
			if !matchRepFileSegment(base, entry.Name()) {
				continue
			}
			hasMatch = true
			if foldRepPath(strings.ReplaceAll(entry.Name(), "..", "")) == foldRepPath(folderName) && !isLoaded(dir+"/"+entry.Name()) {
				return true
			}
		}
		if !hasMatch {
			return true
		}
	}
	return false
}

// foldRepPath は、大文字小文字を区別しない環境で同じパスになるものをそろえます。
func foldRepPath(path string) string {
	if repFilePatternIgnoreCase {
		return strings.ToLower(path)
	}
	return path
}

// removeUnusedPluginCaches は、外したプラグイン（と、フォルダの名前を変えたプラグイン）のキャッシュを整理します。
//
// 見るのは plugins/{利用者} の中にフォルダと manifest.json があるかだけです。プラグインの起動の成否や、
// 取り込み元が見えるかどうかは使いません（どちらも一時的に失敗するため）。cache.db の中の行にも触りません。
// 取り込み元の保管コピー（source_archive）と設定は plugins の下にあり、ここでは読むだけです。
func removeUnusedPluginCaches(ctx context.Context, userID string, options unused_cache.Options) (unused_cache.Result, error) {
	cacheDir, err := reps.UserCacheDir(PluginCacheDirName, userID)
	if err != nil {
		return unused_cache.Result{}, err
	}
	pluginsDir := pluginsDirOfUser(userID)
	return unused_cache.Sweep(ctx, unused_cache.Target{
		Dir:      cacheDir,
		IsFolder: true,
		IsTarget: func(name string) bool { return isSingleSafePathElement(name) && !strings.HasPrefix(name, ".") },
		Judge: func(ctx context.Context, _ []string) (func(string) unused_cache.State, error) {
			entries, err := os.ReadDir(pluginsDir)
			if err != nil {
				return nil, fmt.Errorf("plugins folder is not readable: %w", reps.ErrCacheSourceUnavailable)
			}
			folders := map[string]string{}
			for _, entry := range entries {
				folders[foldRepPath(entry.Name())] = entry.Name()
			}
			return func(name string) unused_cache.State {
				folder, exist := folders[foldRepPath(name)]
				if !exist {
					return unused_cache.Unused
				}
				files, err := os.ReadDir(filepath.Join(pluginsDir, folder))
				if err != nil {
					return unused_cache.Indeterminate
				}
				for _, file := range files {
					if strings.EqualFold(file.Name(), "manifest.json") {
						return unused_cache.InUse
					}
				}
				return unused_cache.Unused // 保管コピーだけが残っている（uninstallPlugin）
			}, nil
		},
	}, options)
}

// localRepCacheNamePattern は、rep のローカルコピーのファイル名です。SQLite が横に作るファイルも含みます。
var localRepCacheNamePattern = regexp.MustCompile(`(?i)^(.+\.db)(-wal|-shm|-journal)?$`)

// removeUnusedLocalRepCaches は、--cache_reps_local が作った rep のDBのコピーを整理します。
//
// オプションを外しただけでは未使用としません。コピー元のDBが設定に残っていて、ファイルもあれば使用中です。
func removeUnusedLocalRepCaches(ctx context.Context, userID string, defines repositoryDefines, options unused_cache.Options) (unused_cache.Result, error) {
	cacheDir, err := reps.UserCacheDir(reps.LocalRepCacheDirName, userID)
	if err != nil {
		return unused_cache.Result{}, err
	}
	return unused_cache.Sweep(ctx, unused_cache.Target{
		Dir:       cacheDir,
		Recursive: true,
		IsTarget:  localRepCacheNamePattern.MatchString,
		Judge: func(ctx context.Context, _ []string) (func(string) unused_cache.State, error) {
			if len(defines) == 0 {
				return nil, fmt.Errorf("no repository is configured: %w", reps.ErrCacheSourceUnavailable)
			}
			lister := dirLister{}
			return func(name string) unused_cache.State {
				if ctx.Err() != nil {
					return unused_cache.Indeterminate
				}
				return defines.localRepCacheState(name, lister)
			}, nil
		},
		RemoveDirWhenEmpty: true,
	}, options)
}

// localRepCacheState は、コピー1件の元のDBが残っているかを返します。name は / 区切りの相対パスです。
//
// コピーのパスは、元のパスから ":" と ".." を除いたものです（reps の localRepCacheDBFileName）。逆には戻せないので、
// 設定の側を同じ形に変えて比べます。
func (r repositoryDefines) localRepCacheState(name string, lister dirLister) unused_cache.State {
	match := localRepCacheNamePattern.FindStringSubmatch(name)
	if match == nil {
		return unused_cache.Indeterminate
	}
	const indexSuffix = "/.gkill/gkill_id.db"
	state := unused_cache.Unused // どの設定にも当たらなければ、設定から外された記録先のコピー
	for _, define := range r {
		copied, suffix := match[1], ""
		if define.Type == "directory" {
			var isIndex bool
			if copied, isIndex = strings.CutSuffix(copied, indexSuffix); !isIndex {
				continue
			}
			suffix = indexSuffix
		}
		pattern := normalizeRepFilePattern(os.ExpandEnv(define.File))
		copiedPattern := toLocalRepCacheName(pattern)
		if repFilePatternHasWildcard(pattern) && repFilePatternNeedsWalk(pattern) {
			// 途中の階層にワイルドカードがある設定。固定の部分が合えば、残っている記録先のものかもしれない
			fixed := copiedPattern[:strings.IndexAny(copiedPattern, "*{")]
			if strings.HasPrefix(foldRepPath(copied), foldRepPath(fixed)) {
				return unused_cache.Indeterminate
			}
			continue
		}
		copiedPatternDir, copiedPatternBase := splitRepFilePattern(copiedPattern)
		copiedDir, copiedBase := splitRepFilePattern(copied)
		if foldRepPath(copiedPatternDir) != foldRepPath(copiedDir) || !matchRepFileSegment(copiedPatternBase, copiedBase) {
			continue
		}
		originalDir, _ := splitRepFilePattern(pattern)
		originalBase := copiedBase
		if suffix != "" {
			originalDir, originalBase = originalDir+"/"+copiedBase+"/.gkill", "gkill_id.db"
		}
		switch lister.stateOf(originalDir, originalBase) {
		case unused_cache.InUse:
			return unused_cache.InUse
		case unused_cache.Indeterminate:
			state = unused_cache.Indeterminate
		}
	}
	return state
}

func toLocalRepCacheName(path string) string {
	return strings.TrimLeft(strings.ReplaceAll(strings.ReplaceAll(path, ":", ""), "..", ""), "/")
}

// dirLister は、フォルダの一覧を1回だけ読んで覚えます。
type dirLister map[string]map[string]struct{}

// stateOf は、dir に base というファイルがあるかを返します。
// フォルダを読めないとき・空のとき（接続が切れて空に見えることがある）は、確かめられないとします。
func (d dirLister) stateOf(dir string, base string) unused_cache.State {
	names, isRead := d[dir]
	if !isRead {
		names = map[string]struct{}{}
		if entries, err := os.ReadDir(filepath.FromSlash(dir)); err == nil {
			for _, entry := range entries {
				// 先の無いリンクも一覧には名前が出るので、使用中になる（消さない側）
				names[foldRepPath(toLocalRepCacheName(entry.Name()))] = struct{}{}
			}
		}
		d[dir] = names
	}
	if len(names) == 0 {
		return unused_cache.Indeterminate
	}
	if _, exist := names[foldRepPath(base)]; exist {
		return unused_cache.InUse
	}
	return unused_cache.Unused
}
