package server_config

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

func newTempServerConfigDAO(t *testing.T) ServerConfigDAO {
	t.Helper()
	// t.TempDir() は後始末でファイルを消せないとテストを失敗させるので、接続の閉じ忘れ（ファイルを開いたまま）もここで見つかる
	dao, err := NewServerConfigDAOSQLite3Impl(context.Background(), filepath.Join(t.TempDir(), "server_config.db"))
	if err != nil {
		t.Fatalf("failed to create server config dao: %v", err)
	}
	t.Cleanup(func() { dao.Close(context.Background()) })
	return dao
}

func makeTestServerConfig(device string) *ServerConfig {
	return &ServerConfig{
		EnableThisDevice:     true,
		Device:               device,
		IsLocalOnlyAccess:    false,
		Address:              ":9999",
		EnableTLS:            false,
		URLogTimeout:         10 * time.Second,
		UploadSizeLimitMonth: -1,
		UserDataDirectory:    "",
	}
}

func TestServerConfigAddAndGet(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()

	cfg := makeTestServerConfig("test-device")
	ok, err := dao.AddServerConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	if !ok {
		t.Fatal("AddServerConfig returned false")
	}

	got, err := dao.GetServerConfig(ctx, "test-device")
	if err != nil {
		t.Fatalf("GetServerConfig failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetServerConfig returned nil")
	}
	if got.Device != "test-device" {
		t.Errorf("Device = %q, want %q", got.Device, "test-device")
	}
	if got.Address != ":9999" {
		t.Errorf("Address = %q, want %q", got.Address, ":9999")
	}
}

func TestServerConfigGetAll(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()

	for _, device := range []string{"device-a", "device-b"} {
		cfg := makeTestServerConfig(device)
		if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
			t.Fatalf("AddServerConfig failed: %v", err)
		}
	}

	all, err := dao.GetAllServerConfigs(ctx)
	if err != nil {
		t.Fatalf("GetAllServerConfigs failed: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("expected 2 configs, got %d", len(all))
	}
}

func TestServerConfigUpdate(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()

	cfg := makeTestServerConfig("dev-upd")
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}

	cfg.Address = ":8080"
	ok, err := dao.UpdateServerConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("UpdateServerConfig failed: %v", err)
	}
	if !ok {
		t.Fatal("UpdateServerConfig returned false")
	}

	got, err := dao.GetServerConfig(ctx, "dev-upd")
	if err != nil {
		t.Fatalf("GetServerConfig failed: %v", err)
	}
	if got.Address != ":8080" {
		t.Errorf("Address = %q, want %q", got.Address, ":8080")
	}
}

func TestServerConfigDelete(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()

	cfg := makeTestServerConfig("dev-del")
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}

	ok, err := dao.DeleteServerConfig(ctx, "dev-del")
	if err != nil {
		t.Fatalf("DeleteServerConfig failed: %v", err)
	}
	if !ok {
		t.Fatal("DeleteServerConfig returned false")
	}

	got, err := dao.GetServerConfig(ctx, "dev-del")
	if err != nil {
		t.Fatalf("GetServerConfig after delete should not error: %v", err)
	}
	if got == nil {
		t.Fatal("GetServerConfig returned nil")
	}
	if got.EnableThisDevice {
		t.Error("deleted device should return default EnableThisDevice=false")
	}
}

// 意味検索を使わない設定が、追加・更新・入れ替えのどの書き方でも保存されること。
// 設定の行が無い既存の DB では false（使う）と読むこと。
func TestServerConfigDisableSemanticRoundTrip(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()
	expect := func(step string, want bool) {
		t.Helper()
		got, err := dao.GetServerConfig(ctx, "dev-semantic")
		if err != nil {
			t.Fatalf("%s: GetServerConfig failed: %v", step, err)
		}
		all, err := dao.GetAllServerConfigs(ctx)
		if err != nil || len(all) != 1 {
			t.Fatalf("%s: GetAllServerConfigs = %d configs, err = %v", step, len(all), err)
		}
		if got.DisableSemantic != want || all[0].DisableSemantic != want {
			t.Errorf("%s: DisableSemantic = %v (one) / %v (all), want %v", step, got.DisableSemantic, all[0].DisableSemantic, want)
		}
	}

	cfg := makeTestServerConfig("dev-semantic")
	cfg.DisableSemantic = true
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	expect("add", true)

	cfg.DisableSemantic = false
	if _, err := dao.UpdateServerConfig(ctx, cfg); err != nil {
		t.Fatalf("UpdateServerConfig failed: %v", err)
	}
	expect("update", false)

	cfg.DisableSemantic = true
	if _, err := dao.DeleteWriteServerConfigs(ctx, []*ServerConfig{cfg}); err != nil {
		t.Fatalf("DeleteWriteServerConfigs failed: %v", err)
	}
	expect("delete write", true)

	impl, ok := dao.(*serverConfigDAOSQLite3Impl)
	if !ok {
		t.Fatalf("unexpected dao type %T", dao)
	}
	if _, err := impl.db.ExecContext(ctx, "DELETE FROM SERVER_CONFIG WHERE KEY = 'DISABLE_SEMANTIC'"); err != nil {
		t.Fatalf("delete setting row failed: %v", err)
	}
	expect("no row", false)
}

// ワード検索の索引をメモリに置くかの設定が、追加・更新・入れ替えのどの書き方でも保存されること。
// 設定の行が無い既存の DB では true（メモリ。デフォルト）と読み、false と区別すること（ADR-0231）。
func TestServerConfigIsFTSCacheInMemoryRoundTrip(t *testing.T) {
	if !GetDefaultServerConfig("any-device").IsFTSCacheInMemory {
		t.Fatalf("デフォルトはメモリ（true）")
	}
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()
	expect := func(step string, want bool) {
		t.Helper()
		got, err := dao.GetServerConfig(ctx, "dev-fts")
		if err != nil {
			t.Fatalf("%s: GetServerConfig failed: %v", step, err)
		}
		all, err := dao.GetAllServerConfigs(ctx)
		if err != nil || len(all) != 1 {
			t.Fatalf("%s: GetAllServerConfigs = %d configs, err = %v", step, len(all), err)
		}
		if got.IsFTSCacheInMemory != want || all[0].IsFTSCacheInMemory != want {
			t.Errorf("%s: IsFTSCacheInMemory = %v (one) / %v (all), want %v", step, got.IsFTSCacheInMemory, all[0].IsFTSCacheInMemory, want)
		}
	}

	cfg := makeTestServerConfig("dev-fts")
	cfg.IsFTSCacheInMemory = false
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	expect("add", false)

	cfg.IsFTSCacheInMemory = true
	if _, err := dao.UpdateServerConfig(ctx, cfg); err != nil {
		t.Fatalf("UpdateServerConfig failed: %v", err)
	}
	expect("update", true)

	cfg.IsFTSCacheInMemory = false
	if _, err := dao.DeleteWriteServerConfigs(ctx, []*ServerConfig{cfg}); err != nil {
		t.Fatalf("DeleteWriteServerConfigs failed: %v", err)
	}
	expect("delete write", false)

	impl, ok := dao.(*serverConfigDAOSQLite3Impl)
	if !ok {
		t.Fatalf("unexpected dao type %T", dao)
	}
	if _, err := impl.db.ExecContext(ctx, "DELETE FROM SERVER_CONFIG WHERE KEY = 'IS_FTS_CACHE_IN_MEMORY'"); err != nil {
		t.Fatalf("delete setting row failed: %v", err)
	}
	expect("no row", true)
}

// ブックマークのアイコンを外部の favicon サービスから取るかの設定が、追加・更新・入れ替えで保存されること。
// 設定の行が無い既存の DB では true（取る。今までどおり）と読むこと。
func TestServerConfigFetchURLogFaviconRoundTrip(t *testing.T) {
	if !GetDefaultServerConfig("any-device").FetchURLogFavicon {
		t.Fatalf("デフォルトは取る（true）")
	}
	dao := newTempServerConfigDAO(t)
	ctx := context.Background()
	expect := func(step string, want bool) {
		t.Helper()
		got, err := dao.GetServerConfig(ctx, "dev-favicon")
		if err != nil {
			t.Fatalf("%s: GetServerConfig failed: %v", step, err)
		}
		all, err := dao.GetAllServerConfigs(ctx)
		if err != nil || len(all) != 1 {
			t.Fatalf("%s: GetAllServerConfigs = %d configs, err = %v", step, len(all), err)
		}
		if got.FetchURLogFavicon != want || all[0].FetchURLogFavicon != want {
			t.Errorf("%s: FetchURLogFavicon = %v (one) / %v (all), want %v", step, got.FetchURLogFavicon, all[0].FetchURLogFavicon, want)
		}
	}

	cfg := makeTestServerConfig("dev-favicon")
	cfg.FetchURLogFavicon = false
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	expect("add", false)

	cfg.FetchURLogFavicon = true
	if _, err := dao.UpdateServerConfig(ctx, cfg); err != nil {
		t.Fatalf("UpdateServerConfig failed: %v", err)
	}
	expect("update", true)

	cfg.FetchURLogFavicon = false
	if _, err := dao.DeleteWriteServerConfigs(ctx, []*ServerConfig{cfg}); err != nil {
		t.Fatalf("DeleteWriteServerConfigs failed: %v", err)
	}
	expect("delete write", false)

	impl, ok := dao.(*serverConfigDAOSQLite3Impl)
	if !ok {
		t.Fatalf("unexpected dao type %T", dao)
	}
	if _, err := impl.db.ExecContext(ctx, "DELETE FROM SERVER_CONFIG WHERE KEY = 'FETCH_URLOG_FAVICON'"); err != nil {
		t.Fatalf("delete setting row failed: %v", err)
	}
	expect("no row", true)
}

// GetDefaultServerConfig（行が無い端末のフォールバック）と定数が一致すること。
// 初回起動ブロックも同じ定数を引くので、デフォルトの待受が2通りに分かれて食い違う事故を防ぐ（ADR-0708）。
func TestGetDefaultServerConfigUsesListenDefaults(t *testing.T) {
	got := GetDefaultServerConfig("any-device")
	if got.Address != DefaultListenAddress {
		t.Errorf("Address = %q, want %q", got.Address, DefaultListenAddress)
	}
	if got.IsLocalOnlyAccess != DefaultIsLocalOnlyAccess {
		t.Errorf("IsLocalOnlyAccess = %v, want %v", got.IsLocalOnlyAccess, DefaultIsLocalOnlyAccess)
	}
	if got.EnableTLS {
		t.Error("EnableTLS = true。デフォルトでは証明書が無いので TLS は無効であること")
	}
}

// 行が無い端末を GetServerConfig すると、SQL のフォールバックではなく GetDefaultServerConfig が返ること。
// どちらの経路でもデフォルトはループバック限定になる。
func TestGetServerConfigUnknownDeviceReturnsListenDefaults(t *testing.T) {
	dao := newTempServerConfigDAO(t)
	got, err := dao.GetServerConfig(context.Background(), "unknown-device")
	if err != nil {
		t.Fatalf("GetServerConfig failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetServerConfig returned nil")
	}
	if got.Address != DefaultListenAddress {
		t.Errorf("Address = %q, want %q", got.Address, DefaultListenAddress)
	}
	if got.IsLocalOnlyAccess != DefaultIsLocalOnlyAccess {
		t.Errorf("IsLocalOnlyAccess = %v, want %v", got.IsLocalOnlyAccess, DefaultIsLocalOnlyAccess)
	}
}

// TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently は、バージョンの行を「読んだら無かった」直後に
// 別の接続が同じ行を書いても、コンストラクタが UNIQUE 違反で失敗しないことを確かめる。
// 新規のホームで、起動中のサーバと起動を待つ setup が同じ server_config.db を同時に開くとこの順になり、
// サーバのほうが失敗して起動しなかった（ADR-0225）。割り込みは、INSERT の直前に同じ行を書くトリガーで毎回確実に起こす。
func TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "server_config.db")

	db, err := sql.Open("sqlite", "file:"+filename+sqlite3impl.ConfigDBDSNParams)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	for _, statement := range []string{
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`CREATE TABLE CONCURRENT_WRITER_FIRED (N);`,
		// 再帰トリガーはデフォルトで無効なので、トリガーの中の INSERT はこのトリガーをもう一度動かさない
		`CREATE TRIGGER SIMULATE_CONCURRENT_WRITER BEFORE INSERT ON GKILL_META_INFO
BEGIN
  INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES(NEW.KEY, NEW.VALUE);
  INSERT INTO CONCURRENT_WRITER_FIRED(N) VALUES(1);
END;`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("failed to prepare db: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("failed to close db: %v", err)
	}

	dao, err := NewServerConfigDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("別の接続がバージョンの行を先に書いたら開けなかった: %v", err)
	}
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("failed to close dao: %v", err)
	}

	db, err = sql.Open("sqlite", "file:"+filename+sqlite3impl.ConfigDBDSNParams)
	if err != nil {
		t.Fatalf("failed to reopen db: %v", err)
	}
	defer db.Close()
	// 割り込みが本当に起きたか（トリガーが1回だけ発火したか）を見る。起きていなければこのテストは何も確かめていない
	fired := 0
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM CONCURRENT_WRITER_FIRED`).Scan(&fired); err != nil {
		t.Fatalf("failed to count trigger: %v", err)
	}
	if fired != 1 {
		t.Fatalf("割り込みのトリガーが %d 回発火した（1回のはず）", fired)
	}
	rows, version := 0, ""
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(VALUE) FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_SERVER_CONFIG'`).Scan(&rows, &version); err != nil {
		t.Fatalf("failed to read schema version: %v", err)
	}
	if rows != 1 || version != CURRENT_SCHEMA_VERSION_SERVER_CONFIG_DAO {
		t.Fatalf("バージョンの行 = %d 行 / %q（1行 / %q のはず）", rows, version, CURRENT_SCHEMA_VERSION_SERVER_CONFIG_DAO)
	}
}

// TestOpenServerConfigDAOReadOnlyWritesNothing は、setup の起動待ちが使う読み取り専用の関数が
// server_config.db を作らず、何も書かないことを確かめる（ADR-0225）。
func TestOpenServerConfigDAOReadOnlyWritesNothing(t *testing.T) {
	ctx := context.Background()

	t.Run("ファイルが無ければ作らない", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "server_config.db")
		if _, err := OpenServerConfigDAOReadOnly(filename); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("err = %v（os.ErrNotExist のはず）", err)
		}
		if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("server_config.db を作ってしまった: %v", err)
		}
	})

	t.Run("サーバが作り始めたばかりの空のファイルには書かない", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "server_config.db")
		if err := os.WriteFile(filename, nil, 0o600); err != nil {
			t.Fatalf("failed to create empty db file: %v", err)
		}
		dao, err := OpenServerConfigDAOReadOnly(filename)
		if err != nil {
			t.Fatalf("OpenServerConfigDAOReadOnly failed: %v", err)
		}
		if _, err := dao.GetAllServerConfigs(ctx); err == nil {
			t.Error("表の無い DB の読み取りが成功した（表を作ったのでは）")
		}
		if err := dao.Close(ctx); err != nil {
			t.Fatalf("failed to close dao: %v", err)
		}
		info, err := os.Stat(filename)
		if err != nil {
			t.Fatalf("failed to stat db file: %v", err)
		}
		if info.Size() != 0 {
			t.Fatalf("空のファイルに %d バイト書いた", info.Size())
		}
	})

	t.Run("サーバが書いた設定を読め、書き込みは拒む", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "server_config.db")
		writer, err := NewServerConfigDAOSQLite3Impl(ctx, filename)
		if err != nil {
			t.Fatalf("failed to create writer dao: %v", err)
		}
		if _, err := writer.AddServerConfig(ctx, makeTestServerConfig("test-device")); err != nil {
			t.Fatalf("AddServerConfig failed: %v", err)
		}
		if err := writer.Close(ctx); err != nil {
			t.Fatalf("failed to close writer dao: %v", err)
		}
		before, err := os.ReadFile(filename)
		if err != nil {
			t.Fatalf("failed to read db file: %v", err)
		}

		reader, err := OpenServerConfigDAOReadOnly(filename)
		if err != nil {
			t.Fatalf("OpenServerConfigDAOReadOnly failed: %v", err)
		}
		configs, err := reader.GetAllServerConfigs(ctx)
		if err != nil {
			t.Fatalf("GetAllServerConfigs failed: %v", err)
		}
		if len(configs) != 1 || configs[0].Device != "test-device" || !configs[0].EnableThisDevice {
			t.Fatalf("読めた設定が違う: %d 件", len(configs))
		}
		if _, err := reader.AddServerConfig(ctx, makeTestServerConfig("other-device")); err == nil {
			t.Error("読み取り専用の接続で書き込みが成功した")
		}
		if err := reader.Close(ctx); err != nil {
			t.Fatalf("failed to close reader dao: %v", err)
		}
		after, err := os.ReadFile(filename)
		if err != nil {
			t.Fatalf("failed to read db file: %v", err)
		}
		if !bytes.Equal(before, after) {
			t.Fatal("読み取り専用の関数で開いたあと、DB の中身が変わった")
		}
	})
}

// TestAddServerConfigReleasesConnectionAndIsAtomic は、AddServerConfig が始めたトランザクションを確定して接続を返すこと、
// 途中で失敗したら1行も残さないことを確かめる。以前はトランザクションを始めたまま使わず、確定も取り消しもせずに戻っていた。
// その接続は DAO を閉じても残ってファイルを開き続け（Windows では消せない）、途中で失敗すると書きかけの行が残った。
// 新規のホームの初回起動（デフォルトのサーバ設定を書く）で毎回通る経路。
func TestAddServerConfigReleasesConnectionAndIsAtomic(t *testing.T) {
	ctx := context.Background()

	t.Run("書き終えたら接続を返す", func(t *testing.T) {
		dao, err := NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(t.TempDir(), "server_config.db"))
		if err != nil {
			t.Fatalf("failed to create dao: %v", err)
		}
		defer dao.Close(ctx)
		if _, err := dao.AddServerConfig(ctx, makeTestServerConfig("test-device")); err != nil {
			t.Fatalf("AddServerConfig failed: %v", err)
		}
		if inUse := dao.(*serverConfigDAOSQLite3Impl).db.Stats().InUse; inUse != 0 {
			t.Fatalf("AddServerConfig のあと、使用中の接続が %d 本残っている（トランザクションを確定していない）", inUse)
		}
		got, err := dao.GetServerConfig(ctx, "test-device")
		if err != nil || got == nil || got.Address != ":9999" {
			t.Fatalf("書いた設定を読めない: %v", err)
		}
	})

	t.Run("途中で失敗したら1行も残さない", func(t *testing.T) {
		dao, err := NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(t.TempDir(), "server_config.db"))
		if err != nil {
			t.Fatalf("failed to create dao: %v", err)
		}
		defer dao.Close(ctx)
		db := dao.(*serverConfigDAOSQLite3Impl).db
		// 6行目の INSERT を失敗させる（項目を書く順は map の反復順で決まらないので、何行目かで止める）
		if _, err := db.ExecContext(ctx, `
CREATE TRIGGER FAIL_ON_SIXTH_ROW BEFORE INSERT ON SERVER_CONFIG
WHEN (SELECT COUNT(*) FROM SERVER_CONFIG WHERE DEVICE = NEW.DEVICE) >= 5
BEGIN
  SELECT RAISE(ABORT, 'simulated failure');
END;`); err != nil {
			t.Fatalf("failed to create trigger: %v", err)
		}
		if _, err := dao.AddServerConfig(ctx, makeTestServerConfig("test-device")); err == nil {
			t.Fatal("6行目で失敗するはずの AddServerConfig が成功した")
		}
		rows := 0
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM SERVER_CONFIG WHERE DEVICE = 'test-device'`).Scan(&rows); err != nil {
			t.Fatalf("failed to count rows: %v", err)
		}
		if rows != 0 {
			t.Fatalf("失敗した AddServerConfig の書きかけが %d 行残った", rows)
		}
		if inUse := db.Stats().InUse; inUse != 0 {
			t.Fatalf("失敗した AddServerConfig のあと、使用中の接続が %d 本残っている", inUse)
		}
	})
}

// 設定の値が読み取れないときは、読めたところまでの設定を返さずエラーにする。
//
// 読み取りは列の順に進むので、IS_LOCAL_ONLY_ACCESS で止まると「ローカルのみ許可」が false のまま残る。
// エラーを確かめずに返すと、外からの要求まで通す設定として扱われる。
func TestGetServerConfigReturnsErrorWhenValueIsUnreadable(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "server_config.db")
	dao, err := NewServerConfigDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("failed to create server config dao: %v", err)
	}
	t.Cleanup(func() { dao.Close(ctx) })

	cfg := makeTestServerConfig("test-device")
	cfg.IsLocalOnlyAccess = true
	if _, err := dao.AddServerConfig(ctx, cfg); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}

	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filename))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	for _, key := range []string{"IS_LOCAL_ONLY_ACCESS", "URLOG_TIMEOUT"} {
		t.Run(key, func(t *testing.T) {
			var original any
			if err := db.QueryRowContext(ctx, `SELECT VALUE FROM SERVER_CONFIG WHERE DEVICE = ? AND KEY = ?`, "test-device", key).Scan(&original); err != nil {
				t.Fatalf("read original value: %v", err)
			}
			if _, err := db.ExecContext(ctx, `UPDATE SERVER_CONFIG SET VALUE = 'unreadable' WHERE DEVICE = ? AND KEY = ?`, "test-device", key); err != nil {
				t.Fatalf("write unreadable value: %v", err)
			}
			got, err := dao.GetServerConfig(ctx, "test-device")
			if err == nil {
				t.Errorf("GetServerConfig() のエラーが nil。IsLocalOnlyAccess=%v の設定が返っている", got.IsLocalOnlyAccess)
			}
			if err != nil && got != nil {
				t.Errorf("エラーなのに設定が返っている: %+v", got)
			}
			if _, err := db.ExecContext(ctx, `UPDATE SERVER_CONFIG SET VALUE = ? WHERE DEVICE = ? AND KEY = ?`, original, "test-device", key); err != nil {
				t.Fatalf("restore value: %v", err)
			}
		})
	}

	got, err := dao.GetServerConfig(ctx, "test-device")
	if err != nil {
		t.Fatalf("値を戻した後の GetServerConfig failed: %v", err)
	}
	if !got.IsLocalOnlyAccess {
		t.Error("IsLocalOnlyAccess = false, want true")
	}
}
