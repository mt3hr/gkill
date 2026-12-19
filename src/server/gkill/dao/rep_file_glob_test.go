package dao

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mattn/go-zglob"
)

// setupRepFilePatternTree は展開の検証用に、実運用のrep の保存先と同じ形のツリーを作る。
// rep ディレクトリの中には .gkill と実ファイルが入っていて、
// 「再帰すると余計なものに一致するが、1階層の * では一致しない」状況を再現する。
func setupRepFilePatternTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	dirs := []string{
		"Archive_All_20200101/.gkill",
		"Archive_All_20210101/.gkill",
		"Archive_Sub/nested/Archive_Deep",
		"Photo_All_20200101",
		"other",
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), os.ModePerm); err != nil {
			t.Fatalf("error at make directory %s: %v", dir, err)
		}
	}

	files := []string{
		"Archive_All_20200101/.gkill/gkill_id.db",
		"Archive_All_20200101/photo.jpg",
		"KC_X.db",
		"KC_Y.db",
		"KC_.db",
		"KC_X.dbx",
		"Kmemo.db",
		"literal[a].db",
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte("x"), os.ModePerm); err != nil {
			t.Fatalf("error at write file %s: %v", file, err)
		}
	}
	return root
}

func toSlashSorted(paths []string) []string {
	normalized := make([]string, 0, len(paths))
	for _, p := range paths {
		normalized = append(normalized, filepath.ToSlash(filepath.Clean(p)))
	}
	slices.Sort(normalized)
	return normalized
}

// TestExpandRepFilePatternMatchesZglob は、非再帰展開が go-zglob と同じ集合を返すことを確かめる。
// この規則が守られないと、repが増えたり消えたりする（どちらもエラーにならない）。
func TestExpandRepFilePatternMatchesZglob(t *testing.T) {
	root := filepath.ToSlash(setupRepFilePatternTree(t))
	ctx := context.Background()

	patterns := []string{
		root + "/Archive_*",
		root + "/Photo_*",
		root + "/KC_*.db",
		root + "/Kmemo.db",
		root + "/*",
		root + "/NotExist_*",
		root + "/NotExist.db",
		root + "/**/Archive_Deep",
	}

	for _, pattern := range patterns {
		t.Run(pattern, func(t *testing.T) {
			want, err := zglob.Glob(pattern)
			if err != nil && !strings.Contains(err.Error(), "file does not exist") {
				t.Fatalf("error at zglob.Glob %s: %v", pattern, err)
			}
			got := expandRepFilePattern(ctx, pattern)

			wantSorted, gotSorted := toSlashSorted(want), toSlashSorted(got)
			if !slices.Equal(wantSorted, gotSorted) {
				t.Errorf("expandRepFilePattern(%s) = %v, zglob.Glob = %v", pattern, gotSorted, wantSorted)
			}
		})
	}
}

// TestExpandRepFilePatternDoesNotRecurse は、* が / をまたがないことを確かめる。
// またいでしまうと、rep の保存先の中の入れ子ディレクトリまでrepとして読み込まれる。
func TestExpandRepFilePatternDoesNotRecurse(t *testing.T) {
	root := filepath.ToSlash(setupRepFilePatternTree(t))

	got := toSlashSorted(expandRepFilePattern(context.Background(), root+"/Archive_*"))
	want := toSlashSorted([]string{
		root + "/Archive_All_20200101",
		root + "/Archive_All_20210101",
		root + "/Archive_Sub",
	})
	if !slices.Equal(got, want) {
		t.Errorf("expandRepFilePattern = %v, want %v", got, want)
	}
}

// TestExpandRepFilePatternTreatsBracketAsLiteral は
// [ と !( をメタ文字にしないことを確かめる（? は Windows でファイル名に使えないので matchRepFileSegment 側で見る）。
// filepath.Match や go-zglob 0.0.9 へ渡すと文字の範囲として解釈され、
// 実在する rep が0件になったり、隣の無関係な rep にマッチしたりする。
func TestExpandRepFilePatternTreatsBracketAsLiteral(t *testing.T) {
	root := filepath.ToSlash(setupRepFilePatternTree(t))
	ctx := context.Background()
	for _, dir := range []string{"Box[1]/inner", "Box1/inner", "Box2", "!(Box2)/inner"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), os.ModePerm); err != nil {
			t.Fatalf("error at make directory %s: %v", dir, err)
		}
	}

	cases := []struct {
		pattern string
		want    []string
	}{
		{root + "/literal[a].db", []string{root + "/literal[a].db"}},
		{root + "/Box[1]", []string{root + "/Box[1]"}},
		{root + "/Box[1]/inner", []string{root + "/Box[1]/inner"}},
		{root + "/Box[1]/in*", []string{root + "/Box[1]/inner"}},
		{root + "/Box[2]", []string{}},
		{root + "/!(Box2)", []string{root + "/!(Box2)"}},
		{root + "/!(Box2)/inner", []string{root + "/!(Box2)/inner"}},
		{root + "/!(other)", []string{}},
	}
	for _, c := range cases {
		got := toSlashSorted(expandRepFilePattern(ctx, c.pattern))
		if !slices.Equal(got, toSlashSorted(c.want)) {
			t.Errorf("expandRepFilePattern(%s) = %v, want %v", c.pattern, got, c.want)
		}
	}
}

// TestExpandRepFilePatternCollapsesDuplicatedSeparators は区切りの二連をまとめることを確かめる。
// 設定に使われている環境変数のうち1つは末尾に区切りを持つ値で、展開すると必ずこの形になる。
func TestExpandRepFilePatternCollapsesDuplicatedSeparators(t *testing.T) {
	root := filepath.ToSlash(setupRepFilePatternTree(t))

	got := toSlashSorted(expandRepFilePattern(context.Background(), root+"//KC_*.db"))
	want := toSlashSorted([]string{root + "/KC_.db", root + "/KC_X.db", root + "/KC_Y.db"})
	if !slices.Equal(got, want) {
		t.Errorf("expandRepFilePattern = %v, want %v", got, want)
	}
}

// TestExpandRepFilePatternSkipsFilesystemRoot は、環境変数が未設定のときに
// ファイルシステム全体をスキャンしないことを確かめる。
// go-zglob はこの形（"/Archive_*"）でドライブ全体をたどっていた。
func TestExpandRepFilePatternSkipsFilesystemRoot(t *testing.T) {
	for _, pattern := range []string{"/Archive_*", "C:/Archive_*"} {
		if got := expandRepFilePattern(context.Background(), pattern); len(got) != 0 {
			t.Errorf("expandRepFilePattern(%s) = %v, want empty", pattern, got)
		}
	}
}

// TestExpandRepFilePatternMissingParent は親ディレクトリが無いときに0件を返すことを確かめる。
func TestExpandRepFilePatternMissingParent(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	if got := expandRepFilePattern(context.Background(), root+"/not_exist_dir/KC_*.db"); len(got) != 0 {
		t.Errorf("expandRepFilePattern = %v, want empty", got)
	}
}

// TestMatchDisabledRepFile は、無効にした定義の一致判定が展開と同じ判定でワイルドカードを見分けることを確かめる。
// [ を文字の範囲と見なすと、無効にした Box[1] がほかの定義の * に一致して読み込まれ、
// 代わりに無関係な Box1 が外れる（どちらもエラーにならない）。
func TestMatchDisabledRepFile(t *testing.T) {
	path := func(names ...string) string {
		return filepath.Join(append([]string{filepath.FromSlash("/data/reps")}, names...)...)
	}
	cases := []struct {
		pattern  string
		filename string
		want     bool
	}{
		{path("Kmemo.db"), path("Kmemo.db"), true},
		{path("Kmemo.db"), path("Kmemo.db2"), false},
		{path("Box[1]"), path("Box[1]"), true},
		{path("Box[1]"), path("Box1"), false},
		{path("!(Box2)"), path("!(Box2)"), true},
		{path("!(Box2)"), path("other"), false},
		{path("Archive_*"), path("Archive_All_20200101"), true},
		{path("Archive_*"), path("Photo_All_20200101"), false},
	}
	for _, c := range cases {
		if got := matchDisabledRepFile(c.pattern, c.filename); got != c.want {
			t.Errorf("matchDisabledRepFile(%q, %q) = %v, want %v", c.pattern, c.filename, got, c.want)
		}
	}
}

// TestRepFilePatternNeedsWalk は go-zglob へ渡す条件を確かめる。
// 渡し忘れると ** を含む設定が、エラーも出ないまま0件になる。
func TestRepFilePatternNeedsWalk(t *testing.T) {
	cases := map[string]bool{
		"/a/b/Archive_*":  false,
		"/a/b/KC_*.db":    false,
		"/a/b/Kmemo.db":   false,
		"/a/b/*":          false,
		"/a/b/**":         true,
		"/a/**/c":         true,
		"/a/*/c":          true,
		"/a/{x,y}/c":      true,
		"/a/!(x)/c":       true,
		"/a/b/literal?.d": false,
		"/a/b/lit[a].db":  false,
	}
	for pattern, want := range cases {
		if got := repFilePatternNeedsWalk(pattern); got != want {
			t.Errorf("repFilePatternNeedsWalk(%s) = %v, want %v", pattern, got, want)
		}
	}
}

// TestMatchRepFileSegmentIgnoreCase は大小無視の有無で結果が変わることを確かめる。
// go-zglob は windows / darwin で大小を無視しており、綴りを間違えた設定を救っている。
func TestMatchRepFileSegmentIgnoreCase(t *testing.T) {
	original := repFilePatternIgnoreCase
	t.Cleanup(func() { repFilePatternIgnoreCase = original })

	repFilePatternIgnoreCase = true
	if !matchRepFileSegment("archive_*", "Archive_All_20200101") {
		t.Error("matchRepFileSegment should ignore case when repFilePatternIgnoreCase is true")
	}

	repFilePatternIgnoreCase = false
	if matchRepFileSegment("archive_*", "Archive_All_20200101") {
		t.Error("matchRepFileSegment should respect case when repFilePatternIgnoreCase is false")
	}
	if !matchRepFileSegment("Archive_*", "Archive_All_20200101") {
		t.Error("matchRepFileSegment should match the same case")
	}
}

// TestMatchRepFileSegment は1セグメントの一致判定の境界を確かめる。
func TestMatchRepFileSegment(t *testing.T) {
	original := repFilePatternIgnoreCase
	t.Cleanup(func() { repFilePatternIgnoreCase = original })
	repFilePatternIgnoreCase = false

	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"KC_*.db", "KC_X.db", true},
		{"KC_*.db", "KC_.db", true},
		{"KC_*.db", "KC_X.dbx", false},
		{"KC_*.db", "Kmemo.db", false},
		{"*", "anything", true},
		{"*", "", true},
		{"Photo_*", "Photo_All", true},
		{"Photo_*", "PhotoOff_All", false},
		{"Kmemo.db", "Kmemo.db", true},
		{"Kmemo.db", "Kmemo.db2", false},
		{"a*b*c", "axxbyyc", true},
		{"a*b*c", "axxc", false},
		{"*.db", ".db", true},
		// ? と [ はメタ文字ではない（ファイル名に使える文字なので、名前として比較する）
		{"literal?name.db", "literal?name.db", true},
		{"literal?name.db", "literalXname.db", false},
		{"lit[a].db", "lit[a].db", true},
		{"lit[a].db", "lita.db", false},
	}
	for _, c := range cases {
		if got := matchRepFileSegment(c.pattern, c.name); got != c.want {
			t.Errorf("matchRepFileSegment(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}
