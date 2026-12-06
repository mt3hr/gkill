//go:build !windows

package common

// claudeDesktopRunning は Windows 以外では調べない（インストーラーもサンプルデータのバッチも Windows 向け）。
func claudeDesktopRunning() (bool, error) {
	return false, nil
}

// installedPackages は Windows 以外では空（Store アプリが無い）。
func installedPackages() []string {
	return nil
}
