package common

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

func TestWriteRepositoryFilesOutsideHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "restored")
	t.Setenv("GKILL_HOME", home)
	original := func(name string) string { return filepath.Join(root, "gkill", "datas", "testuser", name) }

	repository := func(file string, change func(*user_config.Repository)) *user_config.Repository {
		r := &user_config.Repository{Device: "TestPC", File: file, IsEnable: true, UseToWrite: true}
		if change != nil {
			change(r)
		}
		return r
	}
	got := writeRepositoryFilesOutsideHome([]*user_config.Repository{
		repository(original("Mi.db"), nil),
		repository(original("Kmemo.db"), nil),
		repository(original("Kmemo.db"), nil),
		repository("$GKILL_HOME/datas/testuser/Tag.db", nil),
		repository(filepath.Join(home, "datas", "testuser", "Text.db"), nil),
		repository(original("ReadOnly.db"), func(r *user_config.Repository) { r.UseToWrite = false }),
		repository(original("Disabled.db"), func(r *user_config.Repository) { r.IsEnable = false }),
		repository(original("OtherDevice.db"), func(r *user_config.Repository) { r.Device = "OtherPC" }),
	}, "TestPC", home)

	if want := []string{original("Kmemo.db"), original("Mi.db")}; !slices.Equal(got, want) {
		t.Errorf("writeRepositoryFilesOutsideHome = %v, want %v", got, want)
	}
}
