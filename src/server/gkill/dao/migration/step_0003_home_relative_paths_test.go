package migration

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

const testDevice = "TestPC"

// newHomeWithRepositories は files の保存先を持つ、データのバージョン 2 のホームの configs を作る。
func newHomeWithRepositories(t *testing.T, homeDir string, files map[string]string, dataDirectory string) string {
	t.Helper()
	ctx := context.Background()
	configDir := filepath.Join(homeDir, "configs")
	mkdirAll(t, configDir)

	serverConfigDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(configDir, ServerConfigDBName))
	if err != nil {
		t.Fatalf("NewServerConfigDAOSQLite3Impl failed: %v", err)
	}
	for device, enable := range map[string]bool{testDevice: true, "OtherPC": false} {
		config := &server_config.ServerConfig{Device: device, EnableThisDevice: enable, UserDataDirectory: dataDirectory, TLSCertFile: "$GKILL_HOME/tls/cert.cer", TLSKeyFile: "$GKILL_HOME/tls/key.pem"}
		if _, err := serverConfigDAO.AddServerConfig(ctx, config); err != nil {
			t.Fatalf("AddServerConfig failed: %v", err)
		}
	}
	if err := serverConfigDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	repositoryDAO, err := user_config.NewRepositoryDAOSQLite3Impl(ctx, filepath.Join(configDir, userConfigDBName))
	if err != nil {
		t.Fatalf("NewRepositoryDAOSQLite3Impl failed: %v", err)
	}
	if err := repositoryDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	for id, file := range files {
		device := testDevice
		if id == "other-device" {
			device = "OtherPC"
		}
		db, err := sqlite3impl.OpenExistingConfigDBForMigration(filepath.Join(configDir, userConfigDBName))
		if err != nil {
			t.Fatalf("OpenExistingConfigDBForMigration failed: %v", err)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO REPOSITORY VALUES (?, 'testuser', ?, 'kmemo', ?, 1, 1, 0, 1)`, id, device, file)
		sqlite3impl.CloseQuietly(db)
		if err != nil {
			t.Fatalf("insert repository failed: %v", err)
		}
	}
	if err := writeDataVersion(ctx, filepath.Join(configDir, ServerConfigDBName), 2); err != nil {
		t.Fatalf("writeDataVersion failed: %v", err)
	}
	return configDir
}

func readStrings(t *testing.T, filename string, query string) map[string]string {
	t.Helper()
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if err != nil {
		t.Fatalf("OpenExistingDBReadOnly failed: %v", err)
	}
	defer sqlite3impl.CloseQuietly(db)
	rows, err := queryStrings(context.Background(), db, query, 2)
	if err != nil {
		t.Fatalf("queryStrings failed: %v", err)
	}
	values := map[string]string{}
	for _, row := range rows {
		values[row[0]] = row[1]
	}
	return values
}

// ホームの中を絶対パスで指す保存先だけを $GKILL_HOME の形にし、外を指すものとほかの端末の設定は変えない。
func TestHomeRelativePathsRewritesOnlyPathsInsideHome(t *testing.T) {
	ctx := context.Background()
	homeDir := filepath.Join(t.TempDir(), "gkill")
	outside := filepath.Join(filepath.Dir(homeDir), "external", "Kmemo.db")
	insideOfOtherDevice := filepath.Join(homeDir, "datas", "testuser", "Other.db")
	configDir := newHomeWithRepositories(t, homeDir, map[string]string{
		"inside":       filepath.Join(homeDir, "datas", "testuser", "Kmemo.db"),
		"outside":      outside,
		"already":      "$GKILL_HOME/datas/testuser/Mi.db",
		"other-device": insideOfOtherDevice,
	}, filepath.Join(homeDir, "datas"))

	if _, err := CheckBeforeStart(ctx, configDir); err == nil {
		t.Fatal("変換が残っているのに起動を許した")
	}
	backupRoot := filepath.Join(homeDir, "backups")
	if err := Migrate(ctx, Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	files := readStrings(t, filepath.Join(configDir, userConfigDBName), `SELECT ID, FILE FROM REPOSITORY`)
	for id, want := range map[string]string{
		"inside":       "$GKILL_HOME/datas/testuser/Kmemo.db",
		"outside":      outside,
		"already":      "$GKILL_HOME/datas/testuser/Mi.db",
		"other-device": insideOfOtherDevice,
	} {
		if files[id] != want {
			t.Errorf("%s の保存先 = %q, want %q", id, files[id], want)
		}
	}
	directories := readStrings(t, filepath.Join(configDir, ServerConfigDBName), `SELECT DEVICE, VALUE FROM SERVER_CONFIG WHERE KEY = 'USER_DATA_DIRECTORY'`)
	if directories[testDevice] != "$GKILL_HOME/datas" {
		t.Errorf("この端末の USER_DATA_DIRECTORY = %q, want %q", directories[testDevice], "$GKILL_HOME/datas")
	}
	if directories["OtherPC"] != filepath.Join(homeDir, "datas") {
		t.Errorf("ほかの端末の USER_DATA_DIRECTORY を書き換えた: %q", directories["OtherPC"])
	}

	backup := listBackupDirs(t, backupRoot)
	if len(backup) != 1 {
		t.Fatalf("バックアップ = %v, want 1件", backup)
	}
	before := readStrings(t, filepath.Join(backupRoot, backup[0], userConfigDBName), `SELECT ID, FILE FROM REPOSITORY`)
	if before["inside"] != filepath.Join(homeDir, "datas", "testuser", "Kmemo.db") {
		t.Errorf("バックアップに変換前の値が無い: %q", before["inside"])
	}
}

// ホームの外だけを指す設定（元のホームを絶対パスで指したまま復元したもの）では、やることが無く起動できる。
func TestHomeRelativePathsLeavesRestoredHomePointingElsewhere(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "gkill")
	configDir := newHomeWithRepositories(t, filepath.Join(root, "restored"), map[string]string{
		"original": filepath.Join(original, "datas", "testuser", "Kmemo.db"),
	}, filepath.Join(original, "datas"))
	status, err := Inspect(context.Background(), configDir)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if len(status.Pending) != 0 {
		t.Errorf("Pending = %+v, want なし", status.Pending)
	}
}

// 移行のあとに利用者が設定画面で絶対パスを書いても、次の起動を拒否しない。
func TestHomeRelativePathsDoesNotRefuseAbsolutePathWrittenAfterMigration(t *testing.T) {
	ctx := context.Background()
	homeDir := filepath.Join(t.TempDir(), "gkill")
	configDir := newHomeWithRepositories(t, homeDir, map[string]string{
		"inside": filepath.Join(homeDir, "datas", "testuser", "Kmemo.db"),
	}, "$GKILL_HOME/datas")
	if err := RecordCurrentDataVersion(ctx, configDir); err != nil {
		t.Fatalf("RecordCurrentDataVersion failed: %v", err)
	}
	if _, err := CheckBeforeStart(ctx, configDir); err != nil {
		t.Errorf("移行済みのホームの起動を拒否した: %v", err)
	}
}
