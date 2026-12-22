//go:build windows

package gkill_server_api

import (
	"os/exec"
	"syscall"
)

// setOpenCommandLine は、Windows でコマンドラインをそのまま渡します（windowsOpenCommandLine）。
func setOpenCommandLine(cmd *exec.Cmd, fields []string, vars map[string]string) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: windowsOpenCommandLine(fields, vars)}
}
