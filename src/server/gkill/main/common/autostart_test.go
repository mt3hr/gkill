package common

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// TestBuildAutostartTaskXML はタスクの要点を固定する。どれかが崩れると、管理者権限を求められる・
// 72 時間で止められる・バッテリー駆動で起動しない・利用者以外で動く、のどれかがエラーも出ずに起きる。
func TestBuildAutostartTaskXML(t *testing.T) {
	userID := `TESTPC\test&user`
	xmlText, err := buildTaskXML(userID, `C:\Program Files\gkill\gkill_launcher.exe`,
		autostartTaskDefinition(userID, []string{"--gkill_home_dir", `C:\Users\testuser\gkill test`, "--address", "127.0.0.1:19997"}))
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
	if _, err := buildTaskXML("", `C:\gkill_launcher.exe`, autostartTaskDefinition("", nil)); err == nil {
		t.Error("利用者が空でも組めてしまう")
	}
	noArgs, _ := buildTaskXML("u", `C:\gkill\gkill_launcher.exe`, autostartTaskDefinition("u", nil))
	if strings.Contains(noArgs, "<Arguments>") {
		t.Error("引数が無いのに Arguments を書いた")
	}
	driveRoot, _ := buildTaskXML("u", `C:\gkill_launcher.exe`, autostartTaskDefinition("u", nil))
	if !strings.Contains(driveRoot, `<WorkingDirectory>C:\</WorkingDirectory>`) {
		t.Errorf("ドライブ直下の作業ディレクトリが C:\\ にならない:\n%s", driveRoot)
	}
}

// TestSemanticCacheTaskDefinition は、毎日のタスクの要点を固定する。電池では動かさない・PC が動いていなかった日の分を
// 後で動かす・登録した直後に動き出さない（最初の日時が先にある）・サーバと別のログに書く（--background_job）。
func TestSemanticCacheTaskDefinition(t *testing.T) {
	for now, want := range map[time.Time]string{
		time.Date(2026, 1, 31, 2, 59, 0, 0, time.Local): "2026-01-31T03:00:00",
		time.Date(2026, 1, 31, 3, 0, 0, 0, time.Local):  "2026-02-01T03:00:00",
		time.Date(2026, 1, 31, 15, 0, 0, 0, time.Local): "2026-02-01T03:00:00",
	} {
		xmlText, err := buildTaskXML(`TESTPC\testuser`, `C:\gkill\gkill_launcher.exe`, semanticCacheTaskDefinition(now, []string{"--address", "127.0.0.1:19997"}))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"<CalendarTrigger><StartBoundary>" + want + "</StartBoundary><Enabled>true</Enabled><ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay></CalendarTrigger>",
			"<LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel>",
			"<DisallowStartIfOnBatteries>true</DisallowStartIfOnBatteries>",
			"<StopIfGoingOnBatteries>true</StopIfGoingOnBatteries>",
			"<StartWhenAvailable>true</StartWhenAvailable>",
			"<ExecutionTimeLimit>PT3H</ExecutionTimeLimit>",
			"<Arguments>--background_job semantic_cache generate_semantic_cache all --max_minutes 120 --address 127.0.0.1:19997</Arguments>",
		} {
			if !strings.Contains(xmlText, want) {
				t.Errorf("%s: タスクの XML に %s が無い:\n%s", now, want, xmlText)
			}
		}
	}
	// タスクに書く引数を、コマンドが実際に受け取れる
	if err := GenerateSemanticCacheCmd.Flags().Lookup("max_minutes").Value.Set(semanticCacheTaskMaxMinutes); err != nil {
		t.Error(err)
	}
	semanticCacheMaxMinutes = 0
}

func TestIsSemanticCacheCommandLine(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want bool
	}{
		{[]string{"gkill_server.exe", "generate_semantic_cache", "all"}, true},
		{[]string{"gkill_server.exe", "--gkill_home_dir", "x", "generate_semantic_cache", "all"}, true},
		{[]string{"gkill_server.exe"}, false},
		{[]string{"generate_semantic_cache"}, false},
		{[]string{"gkill_server.exe", "mcp"}, false},
		{nil, false},
	} {
		if got := isSemanticCacheCommandLine(tt.args); got != tt.want {
			t.Errorf("isSemanticCacheCommandLine(%v) = %v", tt.args, got)
		}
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
	for _, call := range runner.calls {
		if !strings.HasPrefix(call, "schtasks /Query ") {
			t.Errorf("無いタスクに /Query 以外を投げた: %v", runner.calls)
		}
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
	// データを作る側が先（動いているサーバに計算結果を送っているので）。片方でも残すと exe が使用中のままになる
	want := []string{
		"schtasks /Query /TN gkill_test_task_semantic_cache",
		"schtasks /End /TN gkill_test_task_semantic_cache",
		"schtasks /Delete /TN gkill_test_task_semantic_cache /F",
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
// 成功扱いにせず失敗することを固定する（続けて exe を上書きすると失敗するので、ここで理由を出す）。
func TestAutostartStopTimesOutWhenServerKeepsListening(t *testing.T) {
	runner := &fakeCommandRunner{}
	c := newTestAutostartController(runner, func(context.Context) (bool, error) { return true, nil })
	c.StopTimeout = 0
	if err := c.Stop(context.Background(), io.Discard); err == nil {
		t.Error("待ち受けたままなのに成功した")
	}
}

// TestAutostartStopAlsoStopsSemanticCache は、stop がデータを作るタスクも止め、その gkill_server が終わるまで待つことを固定する。
// 待たずに戻ると、続けて exe を上書きする更新が失敗する。
func TestAutostartStopAlsoStopsSemanticCache(t *testing.T) {
	runner := &fakeCommandRunner{}
	c := newTestAutostartController(runner, func(context.Context) (bool, error) { return false, nil })
	polls := 0
	c.SemanticCacheRunning = func() (bool, error) {
		polls++
		return polls < 3, nil
	}
	if err := c.Stop(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if polls != 3 {
		t.Errorf("終わるまで待っていない: polls = %d", polls)
	}
	ends := slices.DeleteFunc(slices.Clone(runner.calls), func(call string) bool { return !strings.HasPrefix(call, "schtasks /End ") })
	if want := []string{"schtasks /End /TN gkill_test_task_semantic_cache", "schtasks /End /TN gkill_test_task"}; !slices.Equal(ends, want) {
		t.Errorf("止めた順 = %v, want %v", ends, want)
	}

	c.StopTimeout = 0
	c.SemanticCacheRunning = func() (bool, error) { return true, nil }
	if err := c.Stop(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "意味検索用のデータを作っている") {
		t.Errorf("動いたままなのに理由を出していない: %v", err)
	}
}

// TestAutostartStatus は、インストーラーが読む1行の形を固定する。
func TestAutostartStatus(t *testing.T) {
	runner := &fakeCommandRunner{}
	c := newTestAutostartController(runner, nil)
	out := &strings.Builder{}
	if err := c.Status(context.Background(), out); err != nil {
		t.Fatal(err)
	}
	if want := "task=server registered=1 name=gkill_test_task\ntask=semantic_cache registered=1 name=gkill_test_task_semantic_cache\n"; out.String() != want {
		t.Errorf("status =\n%s", out)
	}
	runner.failFor = map[string]bool{"/Query": true}
	out.Reset()
	if err := c.Status(context.Background(), out); err != nil || strings.Count(out.String(), "registered=0") != 2 {
		t.Errorf("status =\n%s %v", out, err)
	}
}

// TestAutostartRegisterSemanticCache は、毎日のタスクを別の名前で登録し、ログオン時タスクに触らないことを固定する。
func TestAutostartRegisterSemanticCache(t *testing.T) {
	runner := &fakeCommandRunner{}
	c := newTestAutostartController(runner, nil)
	if err := c.RegisterSemanticCache(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := c.UnregisterSemanticCache(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, call := range runner.calls {
		if !strings.Contains(call, "/TN gkill_test_task_semantic_cache") {
			t.Errorf("ログオン時タスクに触っている: %s", call)
		}
	}
}
