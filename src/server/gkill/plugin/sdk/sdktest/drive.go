// Package sdktest はプラグインのテストで使う道具。プラグイン本体から import しないこと。
package sdktest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// Drive は抜き差しできる外付けのドライブの代わり（一時フォルダの中に作る）。
type Drive struct {
	t       testing.TB
	dir     string
	storage string
}

// NewDrive はつながった状態のドライブを作る。
//
// ドライブをつなぐ場所（親フォルダ）の一覧は、外した後も読める。Linux の /media や macOS の /Volumes と同じ見え方で、
// 「親を読めて名前が無い」だけでは消えたと言えないことも一緒に確かめられる。
func NewDrive(t testing.TB) *Drive {
	t.Helper()
	base := t.TempDir()
	mountParent := filepath.Join(base, "mount")
	drive := &Drive{t: t, dir: filepath.Join(mountParent, "drive"), storage: filepath.Join(base, "unplugged")}
	if err := os.MkdirAll(drive.dir, 0o755); err != nil {
		t.Fatalf("mkdir drive: %v", err)
	}
	t.Cleanup(sdk.SetMountParentForTesting(mountParent))
	return drive
}

// Mkdir はドライブの中にフォルダを作り、そのパスを返す。
func (d *Drive) Mkdir(name string) string {
	d.t.Helper()
	dir := filepath.Join(d.dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		d.t.Fatalf("mkdir %s: %v", dir, err)
	}
	return dir
}

// Unplug はドライブを外す。
func (d *Drive) Unplug() {
	d.t.Helper()
	if err := os.Rename(d.dir, d.storage); err != nil {
		d.t.Fatalf("unplug: %v", err)
	}
}

// Plug は外したドライブをつなぎ直す。
func (d *Drive) Plug() {
	d.t.Helper()
	if err := os.Rename(d.storage, d.dir); err != nil {
		d.t.Fatalf("plug: %v", err)
	}
}
