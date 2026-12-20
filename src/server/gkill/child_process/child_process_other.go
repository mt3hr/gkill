//go:build !windows && !linux

package child_process

import "os/exec"

// Start は cmd を起動する。終わったら done に Wait の結果が届く。
func Start(cmd *exec.Cmd) (done <-chan error, err error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	return finished, nil
}
