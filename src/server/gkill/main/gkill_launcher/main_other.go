//go:build !windows

package main

import (
	"fmt"
	"os"
)

// main は Windows 以外では何もしない（ログオン時タスクから起動する用途は Windows だけ）。
func main() {
	fmt.Fprintln(os.Stderr, "gkill_launcher は Windows 専用です。gkill_server を直接起動してください")
	os.Exit(1)
}
