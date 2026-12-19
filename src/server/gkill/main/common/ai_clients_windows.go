//go:build windows

package common

import (
	"errors"
	"fmt"
	"path/filepath"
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

// stopMCPProcesses は、image と同じ実行ファイルで MCP サーバ（`mcp` サブコマンド）を動かしているプロセスを止め、止めた PID を返す。
// AI アプリが起動した gkill の MCP サーバは、アプリを閉じるまで exe を使用中のままにするので、インストーラーが exe を上書き・削除できない。
// 待ち受けるサーバ（ログオン時タスク）は止めない（autostart stop が待ち受けを閉じるまで待って止める）。
func stopMCPProcesses(image string) ([]uint32, error) {
	targets, err := findProcesses(image, isMCPCommandLine)
	if err != nil {
		return nil, err
	}
	stopped := []uint32{}
	errs := []error{}
	for _, pid := range targets {
		if err := terminateAndWait(pid); err != nil {
			errs = append(errs, fmt.Errorf("pid %d: %w", pid, err))
			continue
		}
		stopped = append(stopped, pid)
	}
	return stopped, errors.Join(errs...)
}

// semanticCacheProcessRunning は、image と同じ実行ファイルで generate_semantic_cache を動かしているプロセスがあるかを返す。
func semanticCacheProcessRunning(image string) (bool, error) {
	pids, err := findProcesses(image, isSemanticCacheCommandLine)
	return len(pids) != 0, err
}

// findProcesses は、image と同じ実行ファイルで、コマンドラインが match に当てはまるプロセスの PID を返す。
// 自分自身と、場所やコマンドラインを読めないプロセスは数えない。
func findProcesses(image string, match func(args []string) bool) ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("error at list processes: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	self := windows.GetCurrentProcessId()
	base := filepath.Base(image)
	targets := []uint32{}
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		pid := entry.ProcessID
		if pid != self && strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), base) &&
			sameExecutable(processImagePath(pid), image) && match(processArgs(pid)) {
			targets = append(targets, pid)
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, fmt.Errorf("error at list processes: %w", err)
	}
	return targets, nil
}

// sameExecutable は2つの実行ファイルの場所が同じかを返す（大文字小文字と区切りの違いは同じと見る）。
func sameExecutable(a string, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// processArgs はプロセスのコマンドラインを引数に分けて返す（読めなければ nil）。
func processArgs(pid uint32) []string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var size uint32
	_ = windows.NtQueryInformationProcess(handle, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size == 0 {
		return nil
	}
	buffer := make([]byte, size)
	if err := windows.NtQueryInformationProcess(handle, windows.ProcessCommandLineInformation, unsafe.Pointer(&buffer[0]), size, &size); err != nil {
		return nil
	}
	commandLine := (*windows.NTUnicodeString)(unsafe.Pointer(&buffer[0])).String()
	args, err := windows.DecomposeCommandLine(commandLine)
	if err != nil {
		return nil
	}
	return args
}

// terminateAndWait はプロセスを止め、exe が使用中でなくなるよう終わるまで待つ。
func terminateAndWait(pid uint32) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Errorf("error at open process: %w", err)
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	if err := windows.TerminateProcess(handle, 1); err != nil {
		return fmt.Errorf("error at terminate process: %w", err)
	}
	event, err := windows.WaitForSingleObject(handle, 10000)
	if err != nil {
		return fmt.Errorf("error at wait process: %w", err)
	}
	if event != windows.WAIT_OBJECT_0 {
		return errors.New("process did not exit in 10 seconds")
	}
	return nil
}
