package reps

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	gorilla_mux "github.com/gorilla/mux"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

const unusedCacheTestUserID = "testuser"

var unusedCacheTestDay0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// unusedCacheEnv は、合成した記録先フォルダとキャッシュフォルダを一時フォルダに作ったものです。
type unusedCacheEnv struct {
	t            *testing.T
	base         string
	repositories *GkillRepositories
	unresolved   map[string]bool
}

func newUnusedCacheEnv(t *testing.T) *unusedCacheEnv {
	t.Helper()
	base := t.TempDir()
	origCacheDir := gkill_options.CacheDir
	gkill_options.CacheDir = filepath.Join(base, "caches")
	t.Cleanup(func() { gkill_options.CacheDir = origCacheDir })
	return &unusedCacheEnv{t: t, base: base, repositories: &GkillRepositories{}, unresolved: map[string]bool{}}
}

// addRep は、parent の下に name というフォルダの rep を作り、files を置いて索引に入れます。
func (e *unusedCacheEnv) addRep(parent string, name string, files map[string]string) (rep IDFKyouRepository, contentDir string) {
	e.t.Helper()
	contentDir = filepath.Join(e.base, parent, name)
	if err := os.MkdirAll(filepath.Join(contentDir, ".gkill"), os.ModePerm); err != nil {
		e.t.Fatal(err)
	}
	for rel, content := range files {
		e.write(filepath.Join(contentDir, filepath.FromSlash(rel)), content)
	}
	ignore := []string{".gkill"}
	open := func(fullConnect bool) IDFKyouRepository {
		opened, err := NewIDFDirRep(e.t.Context(), unusedCacheTestUserID, contentDir, filepath.Join(contentDir, ".gkill", "gkill_id.db"), fullConnect, gorilla_mux.NewRouter(), false, &ignore, nil)
		if err != nil {
			e.t.Fatal(err)
		}
		return opened
	}
	// DBのファイルを作ったら閉じて、つなぎっぱなしにしない形で開き直す（テストの途中でフォルダごと動かすため）
	if err := open(true).Close(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
	rep = open(false)
	e.t.Cleanup(func() { _ = rep.Close(context.Background()) })
	if err := rep.IDF(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
	e.repositories.IDFKyouReps = append(e.repositories.IDFKyouReps, rep)
	return rep, contentDir
}

func (e *unusedCacheEnv) write(path string, content string) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), os.ModePerm); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *unusedCacheEnv) cachePath(cacheName string, repName string, name string) string {
	return filepath.Join(gkill_options.CacheDir, cacheName, unusedCacheTestUserID, repName, name)
}

// addCache は、キャッシュのファイルを1つ置きます。
func (e *unusedCacheEnv) addCache(cacheName string, repName string, name string) string {
	path := e.cachePath(cacheName, repName, name)
	e.write(path, "x")
	return path
}

func (e *unusedCacheEnv) sweep(cacheName string, days int) unused_cache.Result {
	e.t.Helper()
	config := DerivedCacheConfig{IsUnresolved: func(folderName string, _ []string) bool { return e.unresolved[folderName] }}
	result, err := e.repositories.RemoveUnusedDerivedCaches(e.t.Context(), cacheName, unusedCacheTestUserID, config, unused_cache.Options{Now: unusedCacheTestDay0.AddDate(0, 0, days)})
	if err != nil {
		e.t.Fatalf("RemoveUnusedDerivedCaches: %v", err)
	}
	return result
}

func thumbNameOf(rel string, content string) string {
	return thumbCacheNameFor(rel, int64(len(content)), 200, 200, thumbModeCrop)
}

func mustExist(t *testing.T, want bool, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if _, err := os.Lstat(path); (err == nil) != want {
			t.Errorf("%s が残っているか = %v; want %v", filepath.Base(path), err == nil, want)
		}
	}
}

// キャッシュを作る側の名前と、整理する側の名前の形が食い違うと、使用中のものを消すか、いつまでも消えない。
func TestDerivedCacheKindParsesGeneratedNames(t *testing.T) {
	hash := strings.Repeat("a", 40)
	video := (&IDFVideoFileServer{maxHeight: compatVideoMaxHeight}).CompatCacheName("a/b.mov", 12)
	thumb := thumbCacheNameFor("a/b.jpg", 12, 200, 100, thumbModeCrop)
	fit := thumbCacheNameFor("a/b.jpg", 12, 200, 100, thumbModeFit)
	for _, tc := range []struct {
		cacheName  string
		name       string
		wantKey    string
		isObsolete bool
		ok         bool
	}{
		{ThumbCacheDirName, thumb, hashOfRel("", "a/b.jpg") + "_12", false, true},
		{ThumbCacheDirName, fit, hashOfRel("", "a/b.jpg") + "_12", false, true},
		{ThumbCacheDirName, thumb + thumbFailedMarkerSuffix, hashOfRel("", "a/b.jpg") + "_12", false, true},
		{ThumbCacheDirName, thumbTmpPath(thumb), hashOfRel("", "a/b.jpg") + "_12", true, true},
		{ThumbCacheDirName, thumbTmpPathExt(fit, ".jpg"), hashOfRel("", "a/b.jpg") + "_12", true, true},
		{ThumbCacheDirName, "photo.jpg", "", false, false},
		{ThumbCacheDirName, hash + "_12_200x100.jpg.bak", "", false, false},
		{ThumbCacheDirName, "../" + thumb, "", false, false},
		{VideoCacheDirName, video, hashOfRel("", "a/b.mov") + "_12", false, true},
		{VideoCacheDirName, video + compatFailedMarkerSuffix, hashOfRel("", "a/b.mov") + "_12", false, true},
		{VideoCacheDirName, video + noCompatMarkerSuffix, hashOfRel("", "a/b.mov") + "_12", false, true},
		{VideoCacheDirName, video + ".nocompat-g0", hashOfRel("", "a/b.mov") + "_12", true, true},
		{VideoCacheDirName, video + ".tmp.mp4", hashOfRel("", "a/b.mov") + "_12", true, true},
		{VideoCacheDirName, hash + "_12_compat_480p.mp4", hash + "_12", true, true},
		{VideoCacheDirName, "movie.mp4", "", false, false},
		{ZipCacheDirName, hash + "_12_34", hash + "_12_34", false, true},
		{ZipCacheDirName, hash + "_12_34.tmp", hash + "_12_34", true, true},
		{ZipCacheDirName, hash, hash, true, true},
		{ZipCacheDirName, "book", "", false, false},
	} {
		key, isObsolete, ok := derivedCacheKinds[tc.cacheName].parse(tc.name)
		if key != tc.wantKey || isObsolete != tc.isObsolete || ok != tc.ok {
			t.Errorf("%s %s = %q, %v, %v; want %q, %v, %v", tc.cacheName, tc.name, key, isObsolete, ok, tc.wantKey, tc.isObsolete, tc.ok)
		}
	}
}

func TestRemoveUnusedThumbCache(t *testing.T) {
	env := newUnusedCacheEnv(t)
	_, contentDir := env.addRep("disk", "Photos", map[string]string{
		"keep.jpg": "keep", "sub/deleted.jpg": "deleted", "moved.jpg": "moved", "updated.jpg": "before", "gone_dir/a.jpg": "a",
	})
	keep := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("keep.jpg", "keep"))
	keepOther := env.addCache(ThumbCacheDirName, "Photos", thumbCacheNameFor("keep.jpg", 4, 999, 999, thumbModeFit))
	keepFailed := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("keep.jpg", "keep")+thumbFailedMarkerSuffix)
	gone := []string{
		env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("sub/deleted.jpg", "deleted")),
		env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("sub/deleted.jpg", "deleted")+thumbFailedMarkerSuffix),
		env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("moved.jpg", "moved")),
		env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("updated.jpg", "before")),
		env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("gone_dir/a.jpg", "a")),
	}
	note := env.addCache(ThumbCacheDirName, "Photos", "note.txt")
	if got := env.sweep(ThumbCacheDirName, 0); got.InUse != 8 || got.NewlyUnused != 0 || got.Ignored != 1 {
		t.Fatalf("元のファイルが全部あるとき = %+v", got)
	}

	for _, err := range []error{
		os.Remove(filepath.Join(contentDir, "sub", "deleted.jpg")),
		os.Rename(filepath.Join(contentDir, "moved.jpg"), filepath.Join(contentDir, "sub", "renamed.jpg")),
		os.WriteFile(filepath.Join(contentDir, "updated.jpg"), []byte("after update"), 0o644),
		os.RemoveAll(filepath.Join(contentDir, "gone_dir")),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	afterMove := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("sub/renamed.jpg", "moved"))
	afterUpdate := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("updated.jpg", "after update"))

	if got := env.sweep(ThumbCacheDirName, 1); got.InUse != 5 || got.NewlyUnused != 5 {
		t.Fatalf("元のファイルが無くなった日 = %+v", got)
	}
	env.sweep(ThumbCacheDirName, 30)
	mustExist(t, true, gone...)
	if got := env.sweep(ThumbCacheDirName, 31); got.Deleted != 5 || got.InUse != 5 {
		t.Fatalf("30日後 = %+v", got)
	}
	mustExist(t, false, gone...)
	mustExist(t, true, keep, keepOther, keepFailed, afterMove, afterUpdate, note, filepath.Join(contentDir, "keep.jpg"), filepath.Join(contentDir, "sub", "renamed.jpg"))
}

// 一括生成と配信が実際に作ったサムネイルを、整理が使用中と判定すること。
// 名前を作る側と見分ける側で相対パスの書き方が違うと、使っているキャッシュを全部消してしまう。
func TestRemoveUnusedThumbCacheKeepsGeneratedThumbs(t *testing.T) {
	env := newUnusedCacheEnv(t)
	source := filepath.Join(env.base, "source.png")
	writeTestImage(t, source, 0)
	image, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	rep, contentDir := env.addRep("disk", "Photos", map[string]string{
		"top.png": string(image), "sub/deep/写真 1.png": string(image) + "0", "sub/Upper.PNG": string(image) + "00",
	})
	if err := rep.GenerateThumbCache(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 0); got.InUse != 3 || got.NewlyUnused != 0 || got.Ignored != 0 {
		t.Fatalf("一括生成したサムネイル = %+v", got)
	}

	server, ok := rep.(*idfKyouRepositorySQLite3Impl).thumbGenerator.(http.Handler)
	if !ok {
		t.Fatal("サムネイルの配信が http.Handler でない")
	}
	for _, url := range []string{"/top.png?thumb=64x64", "/sub/deep/%E5%86%99%E7%9C%9F%201.png?thumb=64x64&thumb_mode=fit", "/sub/Upper.PNG?thumb=64x64"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, url, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s = %d", url, recorder.Code)
		}
	}
	if got := env.sweep(ThumbCacheDirName, 60); got.InUse != 6 || got.NewlyUnused != 0 {
		t.Fatalf("配信で作ったサムネイルを足した後 = %+v", got)
	}
	if err := os.Remove(filepath.Join(contentDir, "top.png")); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 61); got.InUse != 4 || got.NewlyUnused != 2 {
		t.Fatalf("元のファイルを1つ消した後 = %+v", got)
	}
}

func TestRemoveUnusedVideoCacheMarkers(t *testing.T) {
	env := newUnusedCacheEnv(t)
	_, contentDir := env.addRep("disk", "Movies", map[string]string{"keep.mov": "keep", "gone.mov": "gone"})
	nameOf := func(rel string) string {
		return (&IDFVideoFileServer{maxHeight: compatVideoMaxHeight}).CompatCacheName(rel, 4)
	}
	used := []string{
		env.addCache(VideoCacheDirName, "Movies", nameOf("keep.mov")),
		env.addCache(VideoCacheDirName, "Movies", nameOf("keep.mov")+compatFailedMarkerSuffix),
		env.addCache(VideoCacheDirName, "Movies", nameOf("keep.mov")+noCompatMarkerSuffix),
	}
	unused := []string{
		env.addCache(VideoCacheDirName, "Movies", nameOf("keep.mov")+".nocompat-g0"), // 判定が古い世代のマーク
		env.addCache(VideoCacheDirName, "Movies", nameOf("keep.mov")+".tmp.mp4"),     // 途中で止まった変換
		env.addCache(VideoCacheDirName, "Movies", nameOf("gone.mov")),
		env.addCache(VideoCacheDirName, "Movies", nameOf("gone.mov")+compatFailedMarkerSuffix),
		env.addCache(VideoCacheDirName, "Movies", nameOf("gone.mov")+noCompatMarkerSuffix),
	}
	if err := os.Remove(filepath.Join(contentDir, "gone.mov")); err != nil {
		t.Fatal(err)
	}
	env.sweep(VideoCacheDirName, 0)
	if got := env.sweep(VideoCacheDirName, 30); got.Deleted != 5 || got.InUse != 3 {
		t.Fatalf("30日後 = %+v", got)
	}
	mustExist(t, true, used...)
	mustExist(t, false, unused...)
}

func TestRemoveUnusedZipCache(t *testing.T) {
	env := newUnusedCacheEnv(t)
	_, contentDir := env.addRep("disk", "Books", map[string]string{"keep.zip": "keep", "replaced.zip": "before", "gone.cbz": "gone"})
	folderOf := func(rel string) string {
		t.Helper()
		name, err := ZipCacheFolderName(filepath.Join(contentDir, rel))
		if err != nil {
			t.Fatal(err)
		}
		folder := env.cachePath(ZipCacheDirName, "Books", name)
		env.write(filepath.Join(folder, "sub", "page.txt"), "page")
		return folder
	}
	keep, replacedBefore, gone := folderOf("keep.zip"), folderOf("replaced.zip"), folderOf("gone.cbz")
	oldForm := env.cachePath(ZipCacheDirName, "Books", zipCacheHash(filepath.Join(contentDir, "keep.zip")))
	env.write(filepath.Join(oldForm, "page.txt"), "page")

	replacedPath := filepath.Join(contentDir, "replaced.zip")
	env.write(replacedPath, "after!")
	modTime := unusedCacheTestDay0.AddDate(0, 0, -1)
	if err := os.Chtimes(replacedPath, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	replacedAfter := folderOf("replaced.zip")
	if err := os.Remove(filepath.Join(contentDir, "gone.cbz")); err != nil {
		t.Fatal(err)
	}

	if got := env.sweep(ZipCacheDirName, 0); got.InUse != 2 || got.NewlyUnused != 3 {
		t.Fatalf("1日目 = %+v", got)
	}
	if got := env.sweep(ZipCacheDirName, 30); got.Deleted != 3 || got.DeletedBytes != 12 {
		t.Fatalf("30日後 = %+v", got)
	}
	mustExist(t, true, keep, replacedAfter, replacedPath)
	mustExist(t, false, replacedBefore, gone, oldForm)
}

// 同じ名前のフォルダを指す rep は、キャッシュフォルダを共有する。どちらか一方でも使っていれば消さない。
func TestRemoveUnusedDerivedCacheJoinsRepsSharingFolder(t *testing.T) {
	env := newUnusedCacheEnv(t)
	env.addRep("disk1", "Photos", map[string]string{"a.jpg": "aaaa"})
	_, second := env.addRep("disk2", "Photos", map[string]string{"a.jpg": "aaaa", "b.jpg": "b"})
	shared := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("a.jpg", "aaaa"))
	onlySecond := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("b.jpg", "b"))
	if got := env.sweep(ThumbCacheDirName, 0); got.InUse != 2 {
		t.Fatalf("両方の rep にあるとき = %+v", got)
	}

	if err := os.Remove(filepath.Join(second, "a.jpg")); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 1); got.InUse != 2 {
		t.Fatalf("片方の rep だけから消えたとき = %+v", got)
	}

	// もう一方の置き場所が見えなくなったら、フォルダ全体を判定しない
	if err := os.Rename(filepath.Join(env.base, "disk2"), filepath.Join(env.base, "unplugged")); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 60); got.Indeterminate != 2 || got.NewlyUnused != 0 {
		t.Fatalf("片方のドライブが外れたとき = %+v", got)
	}
	mustExist(t, true, shared, onlySecond)
}

func TestRemoveUnusedDerivedCacheKeepsAllWhenSourceUnavailable(t *testing.T) {
	for name, breakSource := range map[string]func(env *unusedCacheEnv, contentDir string) error{
		"記録先のフォルダが無い": func(env *unusedCacheEnv, contentDir string) error {
			return os.Rename(filepath.Dir(contentDir), filepath.Join(env.base, "unplugged"))
		},
		"接続が切れて空のフォルダに見える": func(env *unusedCacheEnv, contentDir string) error {
			if err := os.Rename(contentDir, filepath.Join(env.base, "unplugged")); err != nil {
				return err
			}
			return os.MkdirAll(contentDir, os.ModePerm)
		},
		"索引のDBが壊れている": func(_ *unusedCacheEnv, contentDir string) error {
			return os.WriteFile(filepath.Join(contentDir, ".gkill", "gkill_id.db"), []byte("broken"), 0o644)
		},
		"設定に残っている rep を読み込めていない": func(env *unusedCacheEnv, _ string) error {
			env.unresolved["Photos"] = true
			return nil
		},
		"rep が切り離されている": func(env *unusedCacheEnv, _ string) error {
			env.repositories.AppendLoadFailure(RepLoadFailure{RepName: "Photos", RepType: "directory"})
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := newUnusedCacheEnv(t)
			_, contentDir := env.addRep("disk", "Photos", map[string]string{"a.jpg": "a", "sub/b.jpg": "b"})
			files := []string{
				env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("a.jpg", "a")),
				env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("sub/b.jpg", "b")),
				env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("gone.jpg", "gone")),
			}
			env.sweep(ThumbCacheDirName, 0) // gone.jpg にだけ日付が付く
			if err := breakSource(env, contentDir); err != nil {
				t.Fatal(err)
			}
			if got := env.sweep(ThumbCacheDirName, 60); got.Indeterminate != 3 || got.Deleted != 0 || got.NewlyUnused != 0 {
				t.Fatalf("確かめられないとき = %+v", got)
			}
			mustExist(t, true, files...)
		})
	}
}

// 途中のフォルダがリンクで、その先が見えないときは「消えた」とみなさない。
func TestRemoveUnusedDerivedCacheKeepsAllWhenLinkedFolderIsUnavailable(t *testing.T) {
	env := newUnusedCacheEnv(t)
	_, contentDir := env.addRep("disk", "Photos", map[string]string{"linked/a.jpg": "a"})
	cached := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("linked/a.jpg", "a"))
	linked := filepath.Join(contentDir, "linked")
	other := filepath.Join(env.base, "other_disk")
	if err := os.Rename(linked, other); err != nil {
		t.Fatal(err)
	}
	makeTestDirLink(t, other, linked)
	if got := env.sweep(ThumbCacheDirName, 0); got.InUse != 1 {
		t.Fatalf("リンク先があるとき = %+v", got)
	}
	if err := os.Rename(other, filepath.Join(env.base, "unplugged")); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 60); got.Indeterminate != 1 || got.NewlyUnused != 0 {
		t.Fatalf("リンク先が無いとき = %+v", got)
	}
	mustExist(t, true, cached)
}

// 使う rep が無くなったキャッシュフォルダは、30日後に中身ごと消え、空のフォルダも残らない。
func TestRemoveUnusedDerivedCacheOfAbandonedRep(t *testing.T) {
	env := newUnusedCacheEnv(t)
	env.addRep("disk", "Photos", map[string]string{"a.jpg": "a"})
	used := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("a.jpg", "a"))
	abandoned := env.addCache(ThumbCacheDirName, "OldPhotos", thumbNameOf("a.jpg", "a"))
	otherUser := filepath.Join(gkill_options.CacheDir, ThumbCacheDirName, "testuser2", "OldPhotos", thumbNameOf("a.jpg", "a"))
	env.write(otherUser, "x")
	oldLayout := filepath.Join(gkill_options.CacheDir, ThumbCacheDirName, "OldPhotos", thumbNameOf("a.jpg", "a"))
	env.write(oldLayout, "x")

	env.sweep(ThumbCacheDirName, 0)
	mustExist(t, true, abandoned)
	if got := env.sweep(ThumbCacheDirName, 30); got.Deleted != 1 || got.InUse != 1 {
		t.Fatalf("30日後 = %+v", got)
	}
	mustExist(t, false, filepath.Dir(abandoned))
	mustExist(t, true, used, otherUser, oldLayout)
}

func TestRemoveUnusedDerivedCacheMatchesIndexedSpelling(t *testing.T) {
	orig := derivedCacheIgnoreNameCase
	derivedCacheIgnoreNameCase = true
	t.Cleanup(func() { derivedCacheIgnoreNameCase = orig })

	env := newUnusedCacheEnv(t)
	_, contentDir := env.addRep("disk", "Photos", map[string]string{"IMG.JPG": "a"})
	indexed := env.addCache(ThumbCacheDirName, "Photos", thumbNameOf("IMG.JPG", "a"))
	if err := os.Rename(filepath.Join(contentDir, "IMG.JPG"), filepath.Join(contentDir, "img.jpg")); err != nil {
		t.Fatal(err)
	}
	if got := env.sweep(ThumbCacheDirName, 0); got.InUse != 1 {
		t.Fatalf("索引の綴りで作られたキャッシュを未使用とみなしている = %+v", got)
	}
	mustExist(t, true, indexed)
}

func TestRemoveUnusedDerivedCacheRejectsUnsafeUserID(t *testing.T) {
	env := newUnusedCacheEnv(t)
	for _, userID := range []string{"", "..", "../other", `a\b`} {
		if _, err := env.repositories.RemoveUnusedDerivedCaches(t.Context(), ThumbCacheDirName, userID, DerivedCacheConfig{}, unused_cache.Options{Now: unusedCacheTestDay0}); err == nil {
			t.Errorf("userID %q を受け付けた", userID)
		}
	}
}

// BenchmarkRemoveUnusedThumbCache は、合成した2000件のファイルとキャッシュを1回確認する時間を測ります。
func BenchmarkRemoveUnusedThumbCache(b *testing.B) {
	base := b.TempDir()
	origCacheDir := gkill_options.CacheDir
	gkill_options.CacheDir = filepath.Join(base, "caches")
	b.Cleanup(func() { gkill_options.CacheDir = origCacheDir })
	contentDir := filepath.Join(base, "Photos")
	cacheDir := filepath.Join(gkill_options.CacheDir, ThumbCacheDirName, unusedCacheTestUserID, "Photos")
	for _, dir := range []string{filepath.Join(contentDir, ".gkill"), cacheDir} {
		if err := os.MkdirAll(dir, os.ModePerm); err != nil {
			b.Fatal(err)
		}
	}
	for n := range 2000 {
		rel := fmt.Sprintf("%05d.jpg", n)
		if err := os.WriteFile(filepath.Join(contentDir, rel), []byte("x"), 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cacheDir, thumbNameOf(rel, "x")), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	ignore := []string{".gkill"}
	rep, err := NewIDFDirRep(b.Context(), unusedCacheTestUserID, contentDir, filepath.Join(contentDir, ".gkill", "gkill_id.db"), true, gorilla_mux.NewRouter(), false, &ignore, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = rep.Close(context.Background()) })
	if err := rep.IDF(b.Context()); err != nil {
		b.Fatal(err)
	}
	repositories := &GkillRepositories{IDFKyouReps: IDFKyouRepositories{rep}}
	config := DerivedCacheConfig{IsUnresolved: func(string, []string) bool { return false }}
	b.ReportAllocs()
	for b.Loop() {
		result, err := repositories.RemoveUnusedDerivedCaches(b.Context(), ThumbCacheDirName, unusedCacheTestUserID, config, unused_cache.Options{Now: unusedCacheTestDay0})
		if err != nil || result.InUse != 2000 {
			b.Fatalf("%+v %v", result, err)
		}
	}
}

// makeTestDirLink はフォルダへのリンクを作ります。Windows では、権限の要らないジャンクションにします。
func makeTestDirLink(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
