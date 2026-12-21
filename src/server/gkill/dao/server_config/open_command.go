package server_config

import "runtime"

// Windows の「フォルダを開く」「ファイルを開く」のコマンド。
// 以前はどの OS でもこの値を最初の設定に入れていたので、OS 別の判定にも使う（ResolveOpenCommand）。
const (
	windowsOpenDirectoryCommand = "explorer /select,$filename"
	windowsOpenFileCommand      = "rundll32 url.dll,FileProtocolHandler $filename"
)

// DefaultOpenDirectoryCommand は「フォルダを開く」で起動するコマンドの、この OS での初期値を返す。
func DefaultOpenDirectoryCommand() string {
	return defaultOpenDirectoryCommand(runtime.GOOS)
}

// DefaultOpenFileCommand は「ファイルを開く」で起動するコマンドの、この OS での初期値を返す。
func DefaultOpenFileCommand() string {
	return defaultOpenFileCommand(runtime.GOOS)
}

func defaultOpenDirectoryCommand(goos string) string {
	switch goos {
	case "windows":
		return windowsOpenDirectoryCommand
	case "darwin":
		return "open -R $filename"
	default:
		// ファイルを選んだ状態で開く共通の方法が無いので、入っているフォルダを開く
		return "xdg-open $dirname"
	}
}

func defaultOpenFileCommand(goos string) string {
	switch goos {
	case "windows":
		return windowsOpenFileCommand
	case "darwin":
		return "open $filename"
	default:
		return "xdg-open $filename"
	}
}

// ResolveOpenCommand は、保存されたコマンドから、実際に起動するコマンドを返す。
// Windows 以外で Windows の初期値のままなら、利用者が選んだ値ではなく動かない初期値なので、この OS の初期値を使う。
// 保存されている値は書き換えない。
func ResolveOpenCommand(command string) string {
	return resolveOpenCommand(runtime.GOOS, command)
}

func resolveOpenCommand(goos string, command string) string {
	switch command {
	case windowsOpenDirectoryCommand:
		return defaultOpenDirectoryCommand(goos)
	case windowsOpenFileCommand:
		return defaultOpenFileCommand(goos)
	default:
		return command
	}
}
