package migration

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// 数えるのは、この端末の有効な書き込み先のうち、ホームの外を指すものだけ（起動時の注意と同じ）。
func TestWriteFilesOutsideHome(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	homeDir := filepath.Join(root, "restored")
	t.Setenv("GKILL_HOME", homeDir)
	original := func(name string) string { return filepath.Join(root, "gkill", "datas", "testuser", name) }
	configDir := newHomeWithRepositories(t, homeDir, map[string]string{
		"mi":           original("Mi.db"),
		"kmemo":        original("Kmemo.db"),
		"same":         original("Kmemo.db"),
		"variable":     "$GKILL_HOME/datas/testuser/Tag.db",
		"inside":       filepath.Join(homeDir, "datas", "testuser", "Text.db"),
		"read-only":    original("ReadOnly.db"),
		"disabled":     original("Disabled.db"),
		"other-device": original("OtherDevice.db"),
	}, "$GKILL_HOME/datas")
	userConfigDB := filepath.Join(configDir, userConfigDBName)
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(userConfigDB)
	if err != nil {
		t.Fatalf("OpenExistingConfigDBForMigration failed: %v", err)
	}
	for _, stmt := range []string{
		`UPDATE REPOSITORY SET USE_TO_WRITE = 0 WHERE ID = 'read-only'`,
		`UPDATE REPOSITORY SET IS_ENABLE = 0 WHERE ID = 'disabled'`,
		// 真偽値が文字列で入っている古い設定も数える
		`UPDATE REPOSITORY SET USE_TO_WRITE = 'true', IS_ENABLE = 'true' WHERE ID = 'mi'`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("exec %q failed: %v", stmt, err)
		}
	}
	sqlite3impl.CloseQuietly(db)

	got, err := WriteFilesOutsideHome(ctx, configDir)
	if err != nil {
		t.Fatalf("WriteFilesOutsideHome failed: %v", err)
	}
	if want := []string{original("Kmemo.db"), original("Mi.db")}; !slices.Equal(got, want) {
		t.Errorf("WriteFilesOutsideHome = %v, want %v", got, want)
	}
}

// 新しいホームでは空を返し、設定 DB を作らない（作ると、以後「新規」と判定できなくなる）。
func TestWriteFilesOutsideHomeCreatesNothingForFreshHome(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "gkill", "configs")
	got, err := WriteFilesOutsideHome(context.Background(), configDir)
	if err != nil || len(got) != 0 {
		t.Fatalf("WriteFilesOutsideHome = %v, %v, want 空", got, err)
	}
	if _, err := os.Stat(configDir); !os.IsNotExist(err) {
		t.Errorf("新しいホームにフォルダを作った: %v", err)
	}
}
