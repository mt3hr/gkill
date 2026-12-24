//go:build windows

package child_process

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// テストの実行ファイルを、この環境変数を付けて起動し直して「親」「子」の役をさせる。
const testRoleEnv = "GKILL_CHILD_PROCESS_TEST_ROLE"

func TestMain(m *testing.M) {
	switch os.Getenv(testRoleEnv) {
	case "parent":
		runTestParent()
	case "child":
		// テストが途中で止まっても残り続けないよう、待つ時間に上限を付ける
		time.Sleep(2 * time.Minute)
	default:
		os.Exit(m.Run())
	}
}

func testRoleCommand(role string) *exec.Cmd {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), testRoleEnv+"="+role)
	return cmd
}

// runTestParent は Start で子を起動して PID を出し、止められるのを待つ。
func runTestParent() {
	child := testRoleCommand("child")
	if _, err := Start(child); err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	fmt.Println(child.Process.Pid)
	time.Sleep(2 * time.Minute)
}

// openTestProcess は、終わったかどうかを見るためのハンドルを開く。動いていなければテストを失敗にする。
func openTestProcess(t *testing.T, pid int) windows.Handle {
	t.Helper()
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess: %v", err)
	}
	t.Cleanup(func() {
		// テストが失敗したときに、起動した子を残さない（終わっていれば何も起きない）
		_ = windows.TerminateProcess(process, 1)
		_ = windows.CloseHandle(process)
	})
	if hasExited(t, process, 0) {
		t.Fatal("止める前に終わっている")
	}
	return process
}

func hasExited(t *testing.T, process windows.Handle, timeout time.Duration) bool {
	t.Helper()
	event, err := windows.WaitForSingleObject(process, uint32(timeout.Milliseconds()))
	if err != nil {
		t.Fatalf("WaitForSingleObject: %v", err)
	}
	return event == windows.WAIT_OBJECT_0
}

// 親が強制終了されても（後片付けのコードが動かなくても）、Start で起動した子が残らないこと。
func TestStartedChildEndsWhenParentIsKilled(t *testing.T) {
	parent := testRoleCommand("parent")
	stdout, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = parent.Process.Kill()
		_ = parent.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("子の PID を読めない: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("子を起動できない: %s", line)
	}
	child := openTestProcess(t, pid)

	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if !hasExited(t, child, 30*time.Second) {
		t.Error("親が終わっても子が残っている")
	}
}

// ジョブオブジェクトを閉じると、入れたプロセスが終わること。
func TestClosingJobEndsAssignedProcess(t *testing.T) {
	job, err := NewKillOnCloseJob()
	if err != nil {
		t.Fatal(err)
	}
	cmd := testRoleCommand("child")
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	process := openTestProcess(t, cmd.Process.Pid)
	assignErr := AssignToJob(job, cmd.Process.Pid)
	if err := windows.CloseHandle(job); err != nil {
		t.Fatal(err)
	}
	if assignErr != nil {
		t.Fatalf("AssignToJob: %v", assignErr)
	}
	if !hasExited(t, process, 30*time.Second) {
		t.Error("ジョブオブジェクトを閉じてもプロセスが残っている")
	}
}
