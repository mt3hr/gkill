package sdk

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/mattn/go-zglob"
)

// globTestTree は指定の展開を比べるためのフォルダを作る。
func globTestTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"Log_a/deep/Log_deep", "log_lower", ".Log_hidden", "Log_ 空白 と+記号(1)", "Log_é", "Log_[1]",
		"Other/Log_x", "Log_empty", "NoMatch", "Log_a.b",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	for _, file := range []string{"Log_file.zip", "other.zip", "Log_a/Log_inner.zip", "Other/inner.zip"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte("x"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	linkForGlobTest(t, filepath.Join(root, "Other"), filepath.Join(root, "Log_link"))
	linkForGlobTest(t, filepath.Join(root, "gone"), filepath.Join(root, "Log_dangling"))
	return filepath.ToSlash(root)
}

// linkForGlobTest はフォルダへのリンクを作る。Windows のシンボリックリンクは権限が要るので、ジャンクションにする。
func linkForGlobTest(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		return
	}
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, output)
	}
}

// 1階層だけを読む展開は、go-zglob で全部をたどった結果と同じになる
func TestExpandGlob_SameAsZglob(t *testing.T) {
	root := globTestTree(t)
	patterns := []string{
		// 1階層だけを読む形
		"/Log_*", "/LOG_*", "/log_*", "/*", "/*.zip", "/*_a", "/L*g_*", "/.*", "/Log_ *", "/Log_*(1)", "/Log_a.*",
		"/Nothing_*", "/Log_a/*", "/Log_a/Log_*", "/Log_empty/*", "/Log_[1]/*",
		"/Log_*/", "//Log_*", "/./Log_*", "/Log_a/./*", "/Log_*/.",
		// 親が無い・フォルダでない
		"/gone/Log_*", "/Log_file.zip/*",
		// 全部をたどる形
		"/**", "/**/Log_*", "/Log_**", "/Log_a/**/*.zip", "/*/Log_*", "/{Log,Other}_*", "/Log_[a1]*", "/Log_?*",
		"/Log_!(a)*", "/Log_a/../Log_*", "/*/../Log_*",
	}
	total := 0
	for _, suffix := range patterns {
		pattern := root + suffix
		want, wantErr := zglob.Glob(pattern)
		got, gotErr := expandGlob(pattern)
		if (gotErr == nil) != (wantErr == nil) {
			t.Errorf("%s: err = %v, want %v", suffix, gotErr, wantErr)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", suffix, got, want)
		}
		total += len(want)
	}
	if total == 0 {
		t.Fatal("どの指定も0件で、比べたことにならない")
	}
	if runtime.GOOS != "windows" {
		return
	}
	// 区切りが \ の書き方
	pattern := filepath.FromSlash(root) + `\Log_*`
	want, _ := zglob.Glob(pattern)
	got, err := expandGlob(pattern)
	slices.Sort(want)
	slices.Sort(got)
	if err != nil || len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("%s: got %v (%v), want %v", pattern, got, err, want)
	}
}

// 最後の区切りにだけ * がある指定は、下のフォルダをたどらない
func TestExpandGlob_WalksOnlyWhenNeeded(t *testing.T) {
	root := globTestTree(t)
	walked := []string{}
	globWalk = func(pattern string) ([]string, error) {
		walked = append(walked, pattern)
		return zglob.Glob(pattern)
	}
	listed := []string{}
	readDir = func(dir string) ([]os.DirEntry, error) {
		listed = append(listed, filepath.ToSlash(dir))
		return os.ReadDir(dir)
	}
	t.Cleanup(func() { globWalk, readDir = zglob.Glob, os.ReadDir })

	for _, suffix := range []string{"/Log_*", "/*.zip", "/*", "/Log_*/", "//Log_*", "/./Log_*", "/Log_?*"} {
		walked, listed = nil, nil
		if matches, err := expandGlob(root + suffix); err != nil || len(matches) == 0 && suffix != "/Log_?*" {
			t.Errorf("%s: %v (%v)", suffix, matches, err)
		}
		if len(walked) != 0 || !slices.Equal(listed, []string{root}) {
			t.Errorf("%s: 全部たどった = %v, 一覧を読んだフォルダ = %v, want %v だけ", suffix, walked, listed, root)
		}
	}
	// 階層をまたぐかもしれない書き方は、今までどおり全部たどる。1階層だけ読むと、エラーも出ずに件数が減る
	for _, suffix := range []string{
		"/**/Log_*", "/Log_**", "/*/Log_*", "/{Log,Other}_*", "/Log_[a1]*", "/Log_[!b]*", "/Log_!(a)*", "/Log_a/../Log_*", "/$GKILL_X/Log_*",
	} {
		walked, listed = nil, nil
		_, _ = expandGlob(root + suffix)
		if len(walked) != 1 || len(listed) != 0 {
			t.Errorf("%s: 全部たどった = %v, 一覧を読んだフォルダ = %v, want 全部たどるだけ", suffix, walked, listed)
		}
	}
	walked = nil
	_, _ = expandGlob("Log_*") // 相対パスは、go-zglob が返すパスの形が違う
	if len(walked) != 1 {
		t.Error("相対パスの指定を1階層だけ読んだ")
	}
}

// ドライブやルートの直下の指定は0件のまま。全部たどることだけをやめる
func TestExpandGlob_RootIsNotWalked(t *testing.T) {
	globWalk = func(pattern string) ([]string, error) {
		t.Errorf("%s を全部たどった", pattern)
		return nil, nil
	}
	t.Cleanup(func() { globWalk = zglob.Glob })
	root := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	if matches, err := expandGlob(root + "*"); err != nil || len(matches) != 0 {
		t.Errorf("matches = %v, err = %v, want 0件", matches, err)
	}
}

// 親のフォルダが無い・読めないときは、「0件」ではなく「見つからない指定」になる。
// 〈名前〉_* は、〈名前〉のフォルダがあれば0件でも警告しない（user_data.go）ので、0件とみなすと読めないことに気づけない。
func TestExpandSourcePatterns_UnreadableParentIsMissing(t *testing.T) {
	root := t.TempDir()
	t.Setenv(UserDataEnv, root)
	mkdirForTest(t, root, "Twitter")
	mkdirForTest(t, root, "Twitter_2024")
	pattern := filepath.Join(root, "Twitter_*")
	if src := ExpandSourcePatterns([]string{pattern}); len(src.Dirs) != 1 || len(src.Missing) != 0 {
		t.Fatalf("Dirs = %v, Missing = %v", src.Dirs, src.Missing)
	}
	readDir = func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission }
	t.Cleanup(func() { readDir = os.ReadDir })
	if src := ExpandSourcePatterns([]string{pattern}); len(src.Dirs) != 0 || !slices.Equal(src.Missing, []string{pattern}) {
		t.Errorf("読めない: Dirs = %v, Missing = %v", src.Dirs, src.Missing)
	}
	readDir = os.ReadDir
	gone := filepath.Join(root, "gone", "Twitter_*")
	if src := ExpandSourcePatterns([]string{gone}); !slices.Equal(src.Missing, []string{gone}) {
		t.Errorf("親が無い: Missing = %v", src.Missing)
	}
}
