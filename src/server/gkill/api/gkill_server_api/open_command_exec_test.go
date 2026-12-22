package gkill_server_api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// 「開く」コマンドの引数の組み立て。名前を入れてから空白で分けていたので、空白を含むファイル名が別の引数に分かれていた。

func TestExpandOpenCommandArgsKeepsSpacesInValue(t *testing.T) {
	got := expandOpenCommandArgs([]string{"xdg-open", "$filename"}, map[string]string{"filename": "/data/my photo.jpg"})
	want := []string{"xdg-open", "/data/my photo.jpg"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWindowsOpenCommandLineQuotesOnlyValues(t *testing.T) {
	vars := map[string]string{"filename": `C:\data\my photo.jpg`, "dirname": `C:\`}
	cases := []struct{ template, want string }{
		{"explorer /select,$filename", `explorer /select,"C:\data\my photo.jpg"`},
		{"rundll32 url.dll,FileProtocolHandler $filename", `rundll32 url.dll,FileProtocolHandler "C:\data\my photo.jpg"`},
		// ルートの末尾の \ は2つに重ねないと、閉じる引用符を打ち消してしまう
		{"explorer $dirname", `explorer "C:\\"`},
	}
	for _, c := range cases {
		fields := strings.Fields(c.template)
		if got := windowsOpenCommandLine(fields, vars); got != c.want {
			t.Errorf("%s: got %s, want %s", c.template, got, c.want)
		}
	}
}

func TestQuoteWindowsCommandLineValueEscapesQuotes(t *testing.T) {
	if got, want := quoteWindowsCommandLineValue(`a\"b`), `"a\\\"b"`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestNewOpenCommandRejectsEmptyTemplate(t *testing.T) {
	if _, err := newOpenCommand("   ", nil); err == nil {
		t.Fatal("空のコマンドでエラーにならない")
	}
}

// 実際にプロセスを起動して、空白を含む名前が1つの引数のまま届くことを確かめる。
// 起動するのはこのテストのバイナリ自身（TestOpenCommandHelperProcess が受け取った引数を書き出す）。
func TestNewOpenCommandPassesNameWithSpacesAsOneArgument(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "my photo (1).jpg")
	out := filepath.Join(dir, "args.json")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// テストのバイナリのパスにも空白が入りうるので、変数として渡す
	cmd, err := newOpenCommand("$exe -test.run=^TestOpenCommandHelperProcess$ /select,$filename", map[string]string{
		"exe":      exe,
		"filename": target,
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "GKILL_OPEN_COMMAND_HELPER_OUT="+out)
	if err := cmd.Run(); err != nil {
		t.Fatalf("起動に失敗: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(args, "/select,"+target) {
		t.Fatalf("名前が1つの引数で届いていない（%s）: %q", runtime.GOOS, args)
	}
}

func TestOpenCommandHelperProcess(t *testing.T) {
	out := os.Getenv("GKILL_OPEN_COMMAND_HELPER_OUT")
	if out == "" {
		t.Skip("newOpenCommand のテストから起動されたときだけ動く")
	}
	raw, err := json.Marshal(os.Args[1:])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
