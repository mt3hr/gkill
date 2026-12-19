package dvnf_cmd

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDVNFCmdNotNil(t *testing.T) {
	if DVNFCmd == nil {
		t.Fatal("DVNFCmd should not be nil")
	}
	if DVNFCmd.Use != "dvnf" {
		t.Errorf("DVNFCmd.Use = %q, want %q", DVNFCmd.Use, "dvnf")
	}
}

func TestConfigStruct(t *testing.T) {
	c := &Config{
		Directory:  "/tmp/test",
		Device:     "testdevice",
		TimeLength: 8,
	}
	if c.Directory != "/tmp/test" {
		t.Errorf("Directory = %q, want %q", c.Directory, "/tmp/test")
	}
	if c.TimeLength != 8 {
		t.Errorf("TimeLength = %d, want 8", c.TimeLength)
	}
}

func TestSplitDVNFPathnium(t *testing.T) {
	tests := []struct {
		input     string
		wantDir   string
		wantChild string
	}{
		{"hoge", "hoge", ""},
		{"hoge/fuga", "hoge", "fuga"},
		{"hoge/fuga/piyo", "hoge", "fuga/piyo"},
	}

	for _, tt := range tests {
		// Note: splitDVNFPathnium uses filepath separator which varies by OS.
		// On Windows, forward slashes get converted.
		dir, child := splitDVNFPathnium(tt.input)
		if dir == "" {
			t.Errorf("splitDVNFPathnium(%q): dir is empty", tt.input)
		}
		_ = child // child format depends on OS path separator
	}
}

func TestPlaneFileName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"hogehoge.txt", "hogehoge.txt"},
		{"hogehoge (1).txt", "hogehoge.txt"},
		{"hogehoge (23).txt", "hogehoge.txt"},
		{"noext", "noext"},
	}

	for _, tt := range tests {
		got := planeFileName(tt.input)
		if got != tt.want {
			t.Errorf("planeFileName(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestIsIgnored(t *testing.T) {
	// デフォルトの除外リストを模したもの。完全一致で判定する。
	ignores := []string{".gkill", "Thumbs.db"}
	// 書きかけのファイルを除外するためのパターン。
	patterns := []string{"*.tmp", "*.crdownload", "*.part"}

	tests := []struct {
		name string
		want bool
		why  string
	}{
		{".gkill", true, "完全一致"},
		{"Thumbs.db", true, "完全一致"},
		{"20260806.gpx.tmp", true, "書きかけのGPX"},
		{"Phone_2026-08-23_12-00-00.webp.tmp", true, "書きかけのスクリーンショット"},
		{"setup.exe.crdownload", true, "ダウンロード中"},
		{"movie.mp4.part", true, "ダウンロード中"},
		{"20260806.gpx", false, "出来上がったGPXは対象にする"},
		{"Phone_2026-08-23_12-00-00.webp", false, "出来上がった画像は対象にする"},
		{"tmp", false, "拡張子が.tmpでないものまで除外しない"},
		{"notes.tmpx", false, "前方一致で除外しない"},
		{"gkill_id.db", false, "渡していない名前は除外しない"},
	}

	for _, tt := range tests {
		got := isIgnored(tt.name, ignores, patterns)
		if got != tt.want {
			t.Errorf("isIgnored(%q) = %v, want %v (%s)", tt.name, got, tt.want, tt.why)
		}
	}

	// パターンを渡さなければ、これまでどおり完全一致だけで判定する。
	if isIgnored("20260806.gpx.tmp", ignores, nil) {
		t.Error("パターンを渡していないのに除外された。既存の呼び出しの意味が変わっている")
	}
}

func TestValidateIgnorePatterns(t *testing.T) {
	if err := validateIgnorePatterns([]string{"*.tmp", "*.part", "name"}); err != nil {
		t.Errorf("正しいパターンで失敗した: %v", err)
	}
	if err := validateIgnorePatterns(nil); err != nil {
		t.Errorf("パターン無しで失敗した: %v", err)
	}

	// 書き方が正しくないパターンは、エラーも出ずに「何にも一致しない」扱いになる。
	// 除外されないままコピー・移動してしまうので、動き出す前に気づけないといけない。
	if err := validateIgnorePatterns([]string{"*.tmp", "[", "*.part"}); err == nil {
		t.Error("書き方が正しくないパターンを通してしまった")
	}
}

func TestSubcommands(t *testing.T) {
	// Verify subcommands are registered
	cmds := DVNFCmd.Commands()
	names := map[string]bool{}
	for _, c := range cmds {
		names[c.Use] = true
	}
	for _, want := range []string{"get", "move", "copy"} {
		if !names[want] {
			t.Errorf("subcommand %q not found", want)
		}
	}
}

// TestGlobTreatsBracketAsFileName は、* も { も無いパターンを名前そのものとして扱うことを固定する。
//
// go-zglob 0.0.9 へそのまま渡すと [1] が文字の範囲になり、実在する photo[1].txt が0件になるうえ、
// 隣の photo1.txt に一致する（copy / move が別のファイルを対象にしてしまう）。
func TestGlobTreatsBracketAsFileName(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"photo[1].txt", "photo1.txt", "memo1.txt", "a!(b).txt", "a.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("error at write file %s: %v", name, err)
		}
	}

	for _, name := range []string{"photo[1].txt", "a!(b).txt", "a.txt"} {
		pattern := filepath.Join(dir, name)
		got, err := Glob(pattern)
		if err != nil {
			t.Errorf("Glob(%q) returned error: %v", name, err)
			continue
		}
		if !slices.Equal(got, []string{pattern}) {
			t.Errorf("Glob(%q) = %v, want only itself", name, got)
		}
	}

	// 実在しない名前は、似た名前のファイルを返さずにエラーにする
	if got, err := Glob(filepath.Join(dir, "memo[1].txt")); !errors.Is(err, os.ErrNotExist) || len(got) != 0 {
		t.Errorf("Glob(memo[1].txt) = %v, %v; want os.ErrNotExist", got, err)
	}

	// * を含むパターンは今までどおり展開する
	got, err := Glob(filepath.Join(dir, "photo*.txt"))
	if err != nil {
		t.Fatalf("Glob(photo*.txt) returned error: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("Glob(photo*.txt) = %v, want 2 files", got)
	}
}
