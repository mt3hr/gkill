package common

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// TestBuildAutostartTaskXML はタスクの要点を固定する。どれかが崩れると、管理者権限を求められる・
// 72 時間で止められる・電池駆動で起動しない・利用者以外で動く、のどれかが黙って起きる。
func TestBuildAutostartTaskXML(t *testing.T) {
	xmlText, err := buildAutostartTaskXML(`TESTPC\test&user`, `C:\Program Files\gkill\gkill_launcher.exe`,
		[]string{"--gkill_home_dir", `C:\Users\testuser\gkill test`, "--address", "127.0.0.1:19997"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<LogonTrigger><Enabled>true</Enabled><UserId>TESTPC\\test&amp;user</UserId></LogonTrigger>",
		"<LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel>",
		"<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>",
		"<DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>",
		"<StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>",
		"<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>",
		`<Command>"C:\Program Files\gkill\gkill_launcher.exe"</Command>`,
		`<Arguments>--gkill_home_dir "C:\Users\testuser\gkill test" --address 127.0.0.1:19997</Arguments>`,
		`<WorkingDirectory>C:\Program Files\gkill</WorkingDirectory>`,
	} {
		if !strings.Contains(xmlText, want) {
			t.Errorf("タスクの XML に %s が無い:\n%s", want, xmlText)
		}
	}
	if _, err := buildAutostartTaskXML("", `C:\gkill_launcher.exe`, nil); err == nil {
		t.Error("利用者が空でも組めてしまう")
	}
	noArgs, _ := buildAutostartTaskXML("u", `C:\gkill\gkill_launcher.exe`, nil)
	if strings.Contains(noArgs, "<Arguments>") {
		t.Error("引数が無いのに Arguments を書いた")
	}
	driveRoot, _ := buildAutostartTaskXML("u", `C:\gkill_launcher.exe`, nil)
	if !strings.Contains(driveRoot, `<WorkingDirectory>C:\</WorkingDirectory>`) {
		t.Errorf("ドライブ直下の作業ディレクトリが C:\\ にならない:\n%s", driveRoot)
	}
}

// TestWindowsDir は、作業ディレクトリの算出が動いている OS に依らないことを固定する（CI は ubuntu で回る）。
func TestWindowsDir(t *testing.T) {
	cases := map[string]string{
		`C:\Program Files\gkill\gkill_launcher.exe`: `C:\Program Files\gkill`,
		`C:\gkill_launcher.exe`:                     `C:\`,
		`C:/gkill/gkill_launcher.exe`:               `C:/gkill`,
		`\\server\share\gkill\gkill_launcher.exe`:   `\\server\share\gkill`,
		`gkill_launcher.exe`:                        `.`,
	}
	for in, want := range cases {
		if got := windowsDir(in); got != want {
			t.Errorf("windowsDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEncodeUTF16LEWithBOM(t *testing.T) {
	b := encodeUTF16LEWithBOM("aあ")
	if b[0] != 0xFF || b[1] != 0xFE {
		t.Fatalf("BOM が無い: %v", b[:2])
	}
	units := make([]uint16, 0, (len(b)-2)/2)
	for i := 2; i < len(b); i += 2 {
		units = append(units, uint16(b[i])|uint16(b[i+1])<<8)
	}
	if got := string(utf16.Decode(units)); got != "aあ" {
		t.Errorf("戻すと %q", got)
	}
}

func TestQuoteWindowsArg(t *testing.T) {
	cases := map[string]string{
		"plain":           "plain",
		"":                `""`,
		`C:\a b\c`:        `"C:\a b\c"`,
		`say "hi"`:        `"say \"hi\""`,
		`C:\dir with sp\`: `"C:\dir with sp\\"`,
	}
	for in, want := range cases {
		if got := quoteWindowsArg(in); got != want {
			t.Errorf("quoteWindowsArg(%q) = %s, want %s", in, got, want)
		}
	}
}

// fakeCommandRunner は schtasks の呼び出しを記録する。failFor の先頭の引数で始まる呼び出しは失敗させる。
type fakeCommandRunner struct {
	calls   []string
	failFor map[string]bool
	onCall  func(args []string)
}

func (f *fakeCommandRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if f.onCall != nil {
		f.onCall(args)
	}
	if len(args) != 0 && f.failFor[args[0]] {
		return []byte("ERROR"), errors.New("exit status 1")
	}
	return nil, nil
}

func newTestAutostartController(runner *fakeCommandRunner, running func(context.Context) (bool, error)) *autostartController {
	return &autostartController{
		TaskName:      "gkill_test_task",
		LauncherPath:  `C:\gkill\gkill_launcher.exe`,
		UserID:        `TESTPC\testuser`,
		TempDir:       os.TempDir(),
		Run:           runner.run,
		ServerRunning: running,
		StopTimeout:   time.Second,
		Sleep:         func(time.Duration) {},
	}
}

// TestAutostartRegisterWritesXMLThenRemovesIt は、XML を書いてから /Create し、終わったら一時ファイルを消すことを固定する。
func TestAutostartRegisterWritesXMLThenRemovesIt(t *testing.T) {
	xmlPath := ""
	runner := &fakeCommandRunner{onCall: func(args []string) {
		for i, arg := range args {
			if arg == "/XML" && i+1 < len(args) {
				xmlPath = args[i+1]
				b, err := os.ReadFile(xmlPath)
				if err != nil || len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE {
					t.Errorf("/Create の時点で UTF-16 の XML が読めない: %v", err)
				}
			}
		}
	}}
	c := newTestAutostartController(runner, nil)
	if err := c.Register(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || !strings.HasPrefix(runner.calls[0], "schtasks /Create /TN gkill_test_task /XML ") || !strings.HasSuffix(runner.calls[0], " /F") {
		t.Errorf("calls = %v", runner.calls)
	}
	if _, err := os.Stat(xmlPath); !errors.Is(err, os.ErrNotExist) {
		t.Error("一時の XML が残っている")
	}
}

// TestAutostartUnregisterMissingTaskSucceeds は、タスクが無ければ何もせずに成功することを固定する（アンインストールを何度呼んでもよい）。
func TestAutostartUnregisterMissingTaskSucceeds(t *testing.T) {
	runner := &fakeCommandRunner{failFor: map[string]bool{"/Query": true}}
	c := newTestAutostartController(runner, nil)
	if err := c.Unregister(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 {
		t.Errorf("無いタスクに /Query 以外を投げた: %v", runner.calls)
	}
}

// TestAutostartUnregisterStopsThenDeletes は、止めて（待ち受けが閉じてから）消す順序を固定する。
func TestAutostartUnregisterStopsThenDeletes(t *testing.T) {
	runner := &fakeCommandRunner{failFor: map[string]bool{"/End": true}}
	polls := 0
	c := newTestAutostartController(runner, func(context.Context) (bool, error) {
		polls++
		return polls < 3, nil
	})
	if err := c.Unregister(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"schtasks /Query /TN gkill_test_task",
		"schtasks /Query /TN gkill_test_task",
		"schtasks /End /TN gkill_test_task",
		"schtasks /Delete /TN gkill_test_task /F",
	}
	if strings.Join(runner.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls =\n%s", strings.Join(runner.calls, "\n"))
	}
	if polls != 3 {
		t.Errorf("待ち受けが閉じるまで待っていない: polls = %d", polls)
	}
}

// TestAutostartStopTimesOutWhenServerKeepsListening は、タスク以外から起動したサーバが待ち受けたままなら、
// 黙って戻らずに失敗することを固定する（続けて exe を上書きすると失敗するので、ここで理由を出す）。
func TestAutostartStopTimesOutWhenServerKeepsListening(t *testing.T) {
	runner := &fakeCommandRunner{}
	c := newTestAutostartController(runner, func(context.Context) (bool, error) { return true, nil })
	c.StopTimeout = 0
	if err := c.Stop(context.Background(), io.Discard); err == nil {
		t.Error("待ち受けたままなのに成功した")
	}
}
