//go:build !windows

package gkill_server_api

import "os/exec"

// setOpenCommandLine は、Windows 以外では何もしません（引数は exec.Command がそのまま渡す）。
func setOpenCommandLine(_ *exec.Cmd, _ []string, _ map[string]string) {}
