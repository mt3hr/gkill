//go:build !windows

package main

import (
	"fmt"
	"os"
)

// showStartupError は、Windows 以外では起動を止める理由を stderr へ出す（端末から起動していれば見える）。
func showStartupError(text string) {
	fmt.Fprintln(os.Stderr, text)
}
