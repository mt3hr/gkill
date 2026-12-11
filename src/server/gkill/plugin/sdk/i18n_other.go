//go:build !windows

package sdk

// platformLanguages は Windows 以外では何も返さない（環境変数と Android の getprop で決める）。
func platformLanguages() []string {
	return nil
}
