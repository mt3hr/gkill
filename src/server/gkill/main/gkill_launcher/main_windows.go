//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// startupFailureWindow は、この時間より早くサーバが失敗で終わったら「起動できなかった」とみなして画面に知らせる。
// 動き続けたあとの終了（利用者が設定を変えて再起動した等）ではウィンドウを出さない。
const startupFailureWindow = 30 * time.Second

func main() {
	os.Exit(run())
}

func run() int {
	jobName, args, ok := splitBackgroundJob(os.Args[1:])
	if !ok {
		return 1
	}
	// 毎日の処理は、gkill が止まっている日には失敗するのが普通なので、ウィンドウで知らせない（理由はログに残る）
	showError := showErrorBox
	if jobName != "" {
		showError = func(string) {}
	}

	exe, err := os.Executable()
	if err != nil {
		showError(fmt.Sprintf("gkill_launcher の場所が分かりません: %v", err))
		return 1
	}
	serverPath := filepath.Join(filepath.Dir(exe), "gkill_server.exe")

	gkillHomeDir := gkillHomeDirFromArgs(args, userHomeDir(os.Getenv))
	logPath, prevLogPath := consoleLogPaths(gkillHomeDir, jobName)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		showError(fmt.Sprintf("ログの保存先 %s を作成できません: %v", filepath.Dir(logPath), err))
		return 1
	}
	if err := os.Rename(logPath, prevLogPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		// 前回の分を回せなくても起動は続ける（今回の分で上書きされるだけ）
		fmt.Fprintf(os.Stderr, "error at rotate console log: %v\n", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		showError(fmt.Sprintf("ログ %s を開けません: %v", logPath, err))
		return 1
	}
	defer func() { _ = logFile.Close() }()

	job, err := newKillOnCloseJob()
	if err != nil {
		fmt.Fprintf(logFile, "gkill_launcher: ジョブオブジェクトを作れませんでした（タスクを止めてもサーバが残ることがあります）: %v\n", err)
	}

	cmd := exec.Command(serverPath, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Dir = filepath.Dir(serverPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	startedAt := time.Now()
	if err := cmd.Start(); err != nil {
		showError(fmt.Sprintf("gkill_server を起動できません（%s）: %v", serverPath, err))
		return 1
	}
	if job != 0 {
		if err := assignToJob(job, cmd.Process.Pid); err != nil {
			fmt.Fprintf(logFile, "gkill_launcher: サーバをジョブオブジェクトに入れられませんでした: %v\n", err)
		}
	}

	waitErr := cmd.Wait()
	if waitErr == nil {
		return 0
	}
	exitCode := 1
	if exitErr, ok := errors.AsType[*exec.ExitError](waitErr); ok {
		exitCode = exitErr.ExitCode()
	}
	if time.Since(startedAt) < startupFailureWindow {
		_ = logFile.Sync()
		content, _ := os.ReadFile(logPath)
		showError(fmt.Sprintf("gkill を起動できませんでした（終了コード %d）。\n\n%s\n\n詳しくは %s を見てください。",
			exitCode, lastLines(string(content), 15), logPath))
	}
	return exitCode
}

// newKillOnCloseJob は、最後のハンドルが閉じたら中のプロセスをまとめて止めるジョブオブジェクトを作る。
// ランチャが止まる（タスクの停止で強制終了されても）とハンドルが閉じるので、サーバとその子（プラグイン）も止まる。
func newKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func assignToJob(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	return windows.AssignProcessToJobObject(job, process)
}

// showErrorBox はウィンドウを持たないランチャーから、利用者に失敗を知らせる唯一の手段（メッセージボックス）。
func showErrorBox(text string) {
	textPtr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	captionPtr, err := windows.UTF16PtrFromString("gkill")
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, textPtr, captionPtr, windows.MB_OK|windows.MB_ICONERROR)
}
