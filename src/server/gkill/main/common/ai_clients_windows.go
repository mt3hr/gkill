//go:build windows

package common

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// claudeDesktopRunning は Claude Desktop（claude.exe）が動いているかを返す。
//
// Claude Code の実行ファイルも claude.exe なので、名前だけでは見分けられない。実行ファイルの場所で見分ける
// （Store / MSIX 版は WindowsApps\Claude_*、旧インストーラー版は %LOCALAPPDATA%\AnthropicClaude）。
// 場所を読めないプロセス（別の利用者・権限の高いもの）は数えない。
func claudeDesktopRunning() (bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, fmt.Errorf("error at list processes: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "claude.exe") && isClaudeDesktopImage(processImagePath(entry.ProcessID)) {
			return true, nil
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return false, nil
	}
	return false, fmt.Errorf("error at list processes: %w", err)
}

func processImagePath(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

// appModelPackagesKey は、この利用者に登録された Store（MSIX）アプリの一覧。管理者権限なしで読める。
// %LOCALAPPDATA%\Packages は初回起動まで作られないので、入れたばかりのアプリはこちらで見つける。
const appModelPackagesKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

// installedPackages は Store アプリのパッケージ名を返す（読めなければ空）。
func installedPackages() []string {
	key, err := registry.OpenKey(registry.CURRENT_USER, appModelPackagesKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer func() { _ = key.Close() }()
	names, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	return names
}
