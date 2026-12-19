//go:build windows

package common

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// TestStopMCPProcessesHelper は下のテストが起動する子プロセス（環境変数がある時だけ待ち続ける。ふだんはスキップする）。
func TestStopMCPProcessesHelper(t *testing.T) {
	if os.Getenv("GKILL_TEST_STOP_MCP_HELPER") != "1" {
		t.Skip("TestStopMCPProcessesStopsOnlyMCPOfSameExe の子プロセス用")
	}
	time.Sleep(2 * time.Minute)
}

// 同じ exe で `mcp` を動かしているプロセスだけを止め、待ち受けるサーバ（mcp の無いコマンドライン）と自分は止めない。
// AI アプリが起動した MCP サーバが exe を使用中だと、インストーラーが exe を上書きもアンインストールもできない。
func TestStopMCPProcessesStopsOnlyMCPOfSameExe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	start := func(args ...string) *exec.Cmd {
		cmd := exec.Command(exe, append([]string{"-test.run=^TestStopMCPProcessesHelper$", "--"}, args...)...)
		// gkill_server の引数は "--" の後ろに置く（テストの実行ファイルが未対応の引数で止まらないように）
		cmd.Env = append(os.Environ(), "GKILL_TEST_STOP_MCP_HELPER=1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return cmd
	}
	mcpProcess := start("--gkill_home_dir", `C:\gkill home`, "mcp", "--kind", "read")
	serverProcess := start("--gkill_home_dir", `C:\gkill home`)
	time.Sleep(time.Second)

	stopped, err := stopMCPProcesses(exe)
	if err != nil {
		t.Fatalf("stopMCPProcesses: %v", err)
	}
	if !slices.Contains(stopped, uint32(mcpProcess.Process.Pid)) {
		t.Errorf("mcp のプロセス（%d）が止まっていない: %v", mcpProcess.Process.Pid, stopped)
	}
	if slices.Contains(stopped, uint32(serverProcess.Process.Pid)) {
		t.Errorf("待ち受けるサーバ（%d）まで止めた: %v", serverProcess.Process.Pid, stopped)
	}
	if len(stopped) != 1 {
		t.Errorf("止めたのは mcp の1つだけのはず: %v", stopped)
	}
	waited := make(chan error, 1)
	go func() { waited <- mcpProcess.Wait() }()
	select {
	case <-waited:
	case <-time.After(10 * time.Second):
		t.Error("止めたはずの mcp のプロセスが終わっていない")
	}

	// 別の exe（場所が違う）の mcp は止めない
	other, err := stopMCPProcesses(`C:\nowhere\gkill_server.exe`)
	if err != nil || len(other) != 0 {
		t.Errorf("場所の違う exe では何も止めないはず: %v %v", other, err)
	}
}
