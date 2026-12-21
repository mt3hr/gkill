package dao

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

const (
	unusedCacheUser   = "testuser"
	unusedCacheDevice = "test_device"
)

var unusedCacheDay0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type unusedCacheManagerEnv struct {
	t       *testing.T
	home    string
	manager *GkillDAOManager
}

func newUnusedCacheManagerEnv(t *testing.T) *unusedCacheManagerEnv {
	t.Helper()
	home := setupGitRepGlobTestOptions(t)
	manager, err := NewGkillDAOManager()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	env := &unusedCacheManagerEnv{t: t, home: home, manager: manager}
	env.addAccount(unusedCacheUser)
	return env
}

func (e *unusedCacheManagerEnv) addAccount(userID string) {
	e.t.Helper()
	if _, err := e.manager.ConfigDAOs.AccountDAO.AddAccount(e.t.Context(), &account.Account{UserID: userID, IsEnable: true}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *unusedCacheManagerEnv) write(elements ...string) string {
	e.t.Helper()
	path := filepath.Join(append([]string{e.home}, elements...)...)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), os.ModePerm), os.WriteFile(path, []byte("x"), 0o644)); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func (e *unusedCacheManagerEnv) sweep(kind UnusedCacheKind, days int) unused_cache.Result {
	e.t.Helper()
	reports, err := e.manager.RemoveUnusedCaches(e.t.Context(), UnusedCacheRequest{
		UserID: unusedCacheUser, Device: unusedCacheDevice, Kinds: []UnusedCacheKind{kind},
		Options: unused_cache.Options{Now: unusedCacheDay0.AddDate(0, 0, days)},
	})
	if err != nil {
		e.t.Fatalf("RemoveUnusedCaches: %v", err)
	}
	if len(reports) == 0 {
		return unused_cache.Result{}
	}
	return reports[0].Result
}

func existsForTest(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestRemoveUnusedPluginCaches(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	manifest := env.write("plugins", unusedCacheUser, "installed", "manifest.json")
	archive := env.write("plugins", unusedCacheUser, "uninstalled", "source_archive", "log.jsonl")
	installed := env.write("caches", PluginCacheDirName, unusedCacheUser, "installed", "cache.db")
	uninstalled := env.write("caches", PluginCacheDirName, unusedCacheUser, "uninstalled", "cache.db")
	removedFolder := env.write("caches", PluginCacheDirName, unusedCacheUser, "removed", "extract", "1", "export.db")
	otherUser := env.write("caches", PluginCacheDirName, "testuser2", "removed", "cache.db")

	if got := env.sweep(UnusedCachePlugin, 0); got.InUse != 1 || got.NewlyUnused != 2 {
		t.Fatalf("1日目 = %+v", got)
	}

	// プラグインのフォルダが見えない間は、期限を過ぎても消さない
	pluginsDir := filepath.Join(env.home, "plugins", unusedCacheUser)
	if err := os.Rename(pluginsDir, pluginsDir+"_unplugged"); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(UnusedCachePlugin, 60); got.Indeterminate != 3 || got.Deleted != 0 {
		t.Fatalf("plugins フォルダが見えないとき = %+v", got)
	}
	if err := os.Rename(pluginsDir+"_unplugged", pluginsDir); err != nil {
		t.Fatal(err)
	}

	if got := env.sweep(UnusedCachePlugin, 61); got.InUse != 1 || got.Deleted != 2 {
		t.Fatalf("30日後 = %+v", got)
	}
	for path, want := range map[string]bool{
		manifest: true, archive: true, installed: true, otherUser: true,
		filepath.Dir(uninstalled): false, filepath.Dir(filepath.Dir(filepath.Dir(removedFolder))): false,
	} {
		if existsForTest(path) != want {
			t.Errorf("%s が残っているか = %v; want %v", path, !want, want)
		}
	}
}

func TestRemoveUnusedCachesOfReinstalledPlugin(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	env.write("plugins", unusedCacheUser, "other", "manifest.json")
	cache := env.write("caches", PluginCacheDirName, unusedCacheUser, "reinstalled", "cache.db")
	env.sweep(UnusedCachePlugin, 0)
	env.write("plugins", unusedCacheUser, "reinstalled", "manifest.json")
	if got := env.sweep(UnusedCachePlugin, 29); got.Restored != 1 {
		t.Fatalf("入れ直したとき = %+v", got)
	}
	if got := env.sweep(UnusedCachePlugin, 60); got.InUse != 1 || !existsForTest(cache) {
		t.Fatalf("入れ直した後 = %+v", got)
	}
}

// define は、記録先の設定を登録します。種類ごとに書き込み先が1つ要るので、関係の無い置き場所の一式と一緒に入れます。
func (e *unusedCacheManagerEnv) define(userID string, defines ...*user_config.Repository) {
	e.t.Helper()
	defines = append(defines, writeRepositoriesForTest(e.t, userID, unusedCacheDevice, filepath.Join(e.home, "writable", userID))...)
	for i, define := range defines {
		define.ID = fmt.Sprintf("%s_%d", userID, i)
		define.UserID, define.Device = userID, unusedCacheDevice
		define.File = filepath.ToSlash(define.File)
	}
	if _, err := e.manager.ConfigDAOs.RepositoryDAO.AddRepositories(e.t.Context(), defines); err != nil {
		e.t.Fatal(err)
	}
}

// localCopyOf は、元のDBに対応するローカルコピーを、本体と同じパスの決まりで置きます。
func (e *unusedCacheManagerEnv) localCopyOf(original string) string {
	e.t.Helper()
	return e.write("caches", reps.LocalRepCacheDirName, unusedCacheUser, toLocalRepCacheName(filepath.ToSlash(original)))
}

func TestRemoveUnusedLocalRepCaches(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	data := filepath.Join(env.home, "datas")
	kept := env.write("datas", "Kmemo.db")
	env.write("datas", "disabled", "Tag.db")
	env.write("datas", "glob", "Text_1.db")
	env.write("datas", "Files", ".gkill", "gkill_id.db")
	env.write("datas", "Files", "photo.jpg")
	env.define(unusedCacheUser,
		&user_config.Repository{Type: "kmemo", File: kept, IsEnable: true},
		&user_config.Repository{Type: "tag", File: filepath.Join(data, "disabled", "Tag.db")},
		&user_config.Repository{Type: "text", File: filepath.Join(data, "glob", "Text_*.db"), IsEnable: true},
		&user_config.Repository{Type: "directory", File: filepath.Join(data, "Files"), IsEnable: true},
		&user_config.Repository{Type: "kc", File: filepath.Join(env.home, "unplugged", "KC.db"), IsEnable: true},
		&user_config.Repository{Type: "nlog", File: filepath.Join(env.home, "walk", "*", "deep", "Nlog.db"), IsEnable: true},
	)
	env.define("testuser2", &user_config.Repository{Type: "mi", File: filepath.Join(data, "Mi.db"), IsEnable: true})

	keep := []string{
		env.localCopyOf(kept),
		env.localCopyOf(filepath.Join(data, "disabled", "Tag.db")),               // 無効にしただけ
		env.localCopyOf(filepath.Join(data, "glob", "Text_1.db")),                // パターンの設定
		env.localCopyOf(filepath.Join(data, "Files", ".gkill", "gkill_id.db")),   // フォルダの記録先の索引
		env.localCopyOf(filepath.Join(env.home, "unplugged", "KC.db")),           // 元のフォルダが見えない
		env.localCopyOf(filepath.Join(env.home, "walk", "x", "deep", "Nlog.db")), // 途中がワイルドカードの設定
	}
	remove := []string{
		env.localCopyOf(filepath.Join(data, "glob", "Text_2.db")), // 元のDBが消えた
		env.localCopyOf(filepath.Join(data, "Removed.db")),        // 設定から外された
		env.localCopyOf(filepath.Join(data, "Removed.db") + "-journal"),
		env.localCopyOf(filepath.Join(data, "Mi.db")), // 別の利用者の設定にしか無い
	}
	if got := env.sweep(UnusedCacheLocalRep, 0); got.InUse != 4 || got.Indeterminate != 2 || got.NewlyUnused != 4 {
		t.Fatalf("1日目 = %+v", got)
	}
	if got := env.sweep(UnusedCacheLocalRep, 30); got.Deleted != 4 {
		t.Fatalf("30日後 = %+v", got)
	}
	for _, path := range keep {
		if !existsForTest(path) {
			t.Errorf("使用中か確かめられないコピーが消えた: %s", path)
		}
	}
	for _, path := range remove {
		if existsForTest(path) {
			t.Errorf("未使用のコピーが残っている: %s", path)
		}
	}
	if !existsForTest(kept) {
		t.Error("元のDBが消えた")
	}
}

// 設定を1件も読めないときは、全部を「外された」とみなさない。
func TestRemoveUnusedLocalRepCachesWithoutAnyDefine(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	env.localCopyOf(filepath.Join(env.home, "datas", "Kmemo.db"))
	if got := env.sweep(UnusedCacheLocalRep, 0); got.Indeterminate != 1 || got.NewlyUnused != 0 {
		t.Fatalf("設定が空のとき = %+v", got)
	}
}

func TestIsDirectoryUnresolved(t *testing.T) {
	base := t.TempDir()
	for _, dir := range []string{"disk1/Photos", "disk1/Books", "empty"} {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(dir)), os.ModePerm); err != nil {
			t.Fatal(err)
		}
	}
	at := func(path string) string { return filepath.ToSlash(filepath.Join(base, filepath.FromSlash(path))) }
	const device, otherDevice = "pc", "phone"
	for name, tc := range map[string]struct {
		defines []*user_config.Repository
		loaded  []string
		want    bool
	}{
		"設定がすべて読み込めている": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/Photos")}},
			loaded:  []string{filepath.FromSlash(at("disk1/Photos"))},
		},
		"同じ名前のもう1つが読み込めていない": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/Photos")}, {Device: device, Type: "directory", File: at("unplugged/Photos")}},
			loaded:  []string{at("disk1/Photos")},
			want:    true,
		},
		"別の端末の同じ名前は、読み込み済みなら見ない": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/Photos")}, {Device: otherDevice, Type: "directory", File: at("unplugged/Photos")}},
			loaded:  []string{at("disk1/Photos")},
		},
		"読み込めた rep が無ければ、別の端末の設定も見る": {
			defines: []*user_config.Repository{{Device: otherDevice, Type: "directory", File: at("unplugged/Photos")}},
			want:    true,
		},
		"設定から外された": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/Books")}, {Device: device, Type: "kmemo", File: at("disk1/Photos")}},
		},
		"パターンの設定で読み込めている": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/*")}},
			loaded:  []string{at("disk1/Photos")},
		},
		"パターンの設定でフォルダはあるのに読み込めていない": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("disk1/P*")}},
			want:    true,
		},
		"パターンの設定の親フォルダが見えない": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("unplugged/*")}},
			want:    true,
		},
		"パターンの設定の親フォルダが空に見える": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("empty/*")}},
			want:    true,
		},
		"途中の階層のパターン": {
			defines: []*user_config.Repository{{Device: device, Type: "directory", File: at("**/Photos")}},
			want:    true,
		},
	} {
		if got := repositoryDefines(tc.defines).isDirectoryUnresolved(device, "Photos", tc.loaded); got != tc.want {
			t.Errorf("%s = %v; want %v", name, got, tc.want)
		}
	}
	// パターンの親フォルダは見えていて、そのフォルダだけが無い
	defines := repositoryDefines{{Device: device, Type: "directory", File: at("disk1/*")}}
	if defines.isDirectoryUnresolved(device, "Gone", nil) {
		t.Error("無くなったと確かめられるフォルダを、確かめられないとしている")
	}
}

// 読み込みから整理までを通して、元のファイルが消えたサムネイルだけが消えること。
func TestRemoveUnusedCachesLoadsRepositories(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	origLoadIDFRepOnly := gkill_options.LoadIDFRepOnly
	gkill_options.LoadIDFRepOnly = true
	t.Cleanup(func() { gkill_options.LoadIDFRepOnly = origLoadIDFRepOnly })
	dataDir := filepath.Join(env.home, "datas", unusedCacheUser)
	if _, err := env.manager.ConfigDAOs.RepositoryDAO.AddRepositories(t.Context(), writeRepositoriesForTest(t, unusedCacheUser, unusedCacheDevice, dataDir)); err != nil {
		t.Fatal(err)
	}
	const unusedName = "0000000000000000000000000000000000000000_1_200x200.jpg" // 元のファイルが無いサムネイルの名前（架空の値）
	unused := env.write("caches", reps.ThumbCacheDirName, unusedCacheUser, "Files", unusedName)

	// 読み込んでいない利用者のぶんは、自動実行では飛ばす
	if got := env.sweep(UnusedCacheThumb, 0); got.Checked != 0 {
		t.Fatalf("読み込んでいないとき = %+v", got)
	}
	request := UnusedCacheRequest{UserID: unusedCacheUser, Device: unusedCacheDevice, Kinds: AllUnusedCacheKinds, LoadRepositories: true, Options: unused_cache.Options{Now: unusedCacheDay0}}
	reports, err := env.manager.RemoveUnusedCaches(t.Context(), request)
	if err != nil || len(reports) != len(AllUnusedCacheKinds) || reports[0].Result.NewlyUnused != 1 {
		t.Fatalf("1日目 = %+v, %v", reports, err)
	}
	if got := env.sweep(UnusedCacheThumb, 30); got.Deleted != 1 || existsForTest(unused) {
		t.Fatalf("30日後 = %+v", got)
	}
}

func TestRemoveUnusedCachesRefusesUnclearOwner(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	cache := env.write("caches", PluginCacheDirName, "nobody", "removed", "cache.db")
	request := UnusedCacheRequest{UserID: "nobody", Device: unusedCacheDevice, Kinds: []UnusedCacheKind{UnusedCachePlugin}, Options: unused_cache.Options{Now: unusedCacheDay0}}
	if _, err := env.manager.RemoveUnusedCaches(t.Context(), request); err == nil {
		t.Error("存在しない利用者のキャッシュを整理している")
	}

	orig := repFilePatternIgnoreCase
	repFilePatternIgnoreCase = true
	t.Cleanup(func() { repFilePatternIgnoreCase = orig })
	env.addAccount("TestUser")
	request.UserID = unusedCacheUser
	if _, err := env.manager.RemoveUnusedCaches(t.Context(), request); err == nil {
		t.Error("大小だけが違う別の利用者とフォルダを共有しているのに整理している")
	}
	if !existsForTest(cache) {
		t.Error("所有者の分からないキャッシュが消えた")
	}
}

func TestRemoveUnusedCachesDoesNotRunTwiceAtOnce(t *testing.T) {
	env := newUnusedCacheManagerEnv(t)
	unlock, err := unused_cache.Lock(gkill_options.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, err = env.manager.RemoveUnusedCaches(context.Background(), UnusedCacheRequest{UserID: unusedCacheUser, Device: unusedCacheDevice, Kinds: AllUnusedCacheKinds, Options: unused_cache.Options{Now: unusedCacheDay0}})
	if !errors.Is(err, unused_cache.ErrLocked) {
		t.Fatalf("別の処理が整理中 = %v; want ErrLocked", err)
	}
}
