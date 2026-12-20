//go:build linux

package child_process

import (
	"os/exec"
	"runtime"
	"syscall"
)

// Start は cmd を起動する。終わったら done に Wait の結果が届く。
//
// Pdeathsig は「親のプロセス」ではなく「起動した OS スレッド」が終わったときに届くので、
// 子が終わるまで、起動したスレッドを手放さない（Go は使わなくなったスレッドを終わらせることがある）。
func Start(cmd *exec.Cmd) (done <-chan error, err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	started, finished := make(chan error), make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		// 優先度を下げられなくても動くので、失敗は見ない
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
		started <- nil
		finished <- cmd.Wait()
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return finished, nil
}
