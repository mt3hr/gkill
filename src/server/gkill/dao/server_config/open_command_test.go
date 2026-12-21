package server_config

import "testing"

// Windows の初期値が Windows 以外で起動されないこと、利用者が書いた値は変えないことを確かめる。
func TestResolveOpenCommand(t *testing.T) {
	cases := []struct {
		name    string
		goos    string
		command string
		want    string
	}{
		{"Windows はそのまま（フォルダ）", "windows", windowsOpenDirectoryCommand, windowsOpenDirectoryCommand},
		{"Windows はそのまま（ファイル）", "windows", windowsOpenFileCommand, windowsOpenFileCommand},
		{"Linux のフォルダ", "linux", windowsOpenDirectoryCommand, "xdg-open $dirname"},
		{"Linux のファイル", "linux", windowsOpenFileCommand, "xdg-open $filename"},
		{"macOS のフォルダ", "darwin", windowsOpenDirectoryCommand, "open -R $filename"},
		{"macOS のファイル", "darwin", windowsOpenFileCommand, "open $filename"},
		{"利用者が書いた値は変えない", "linux", "nautilus --select $filename", "nautilus --select $filename"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveOpenCommand(tc.goos, tc.command); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
