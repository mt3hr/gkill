//go:build windows

package child_process

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NewKillOnCloseJob は、最後のハンドルが閉じたら中のプロセスをまとめて止めるジョブオブジェクトを作る。
// 持ち主が強制終了されてもハンドルは閉じるので、子プロセスとその子が残らない。
func NewKillOnCloseJob() (windows.Handle, error) {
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

// AssignToJob はプロセスをジョブオブジェクトに入れる。
func AssignToJob(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	return windows.AssignProcessToJobObject(job, process)
}

// sharedJob は、このプロセスが起動した子を入れるジョブオブジェクト。閉じない（終わるときに OS が閉じる）。
var sharedJob = sync.OnceValues(NewKillOnCloseJob)

// Start は cmd を、画面にウィンドウを出さず、ほかの操作より優先度を下げて起動する。終わったら done に Wait の結果が届く。
func Start(cmd *exec.Cmd) (done <-chan error, err error) {
	job, err := sharedJob()
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS,
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	finished := make(chan error, 1)
	if err := AssignToJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	go func() { finished <- cmd.Wait() }()
	return finished, nil
}
