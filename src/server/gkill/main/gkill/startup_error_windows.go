//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

// showStartupError は、起動を止める理由をメッセージボックスで見せる。
// gkill.exe はウィンドウだけのアプリなので、ウィンドウを開く前に止まるときに利用者へ知らせる手段はこれしか無い。
func showStartupError(text string) {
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
