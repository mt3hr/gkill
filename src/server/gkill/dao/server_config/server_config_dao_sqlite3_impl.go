package server_config

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

const CURRENT_SCHEMA_VERSION_SERVER_CONFIG_DAO = "1.0.0"

type serverConfigDAOSQLite3Impl struct {
	filename string
	db       *sql.DB
	m        *sync.RWMutex
}

func NewServerConfigDAOSQLite3Impl(ctx context.Context, filename string) (ServerConfigDAO, error) {
	var err error
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filename)+sqlite3impl.ConfigDBDSNParams)
	if err != nil {
		err = fmt.Errorf("error at open database %s: %w", filename, err)
		return nil, err
	}
	sqlite3impl.KeepConfigDBConnections(db)

	if isOld, oldVerDAO, err := checkAndResolveDataSchemaServerConfigDAO(ctx, db); err != nil {
		return nil, err
	} else if isOld {
		if oldVerDAO != nil {
			return oldVerDAO, nil
		} else {
			err = fmt.Errorf("error at load database schema %s", filename)
			return nil, err
		}
	}

	if gkill_options.Optimize {
		err = sqlite3impl.DeleteAllIndex(db)
		if err != nil {
			err = fmt.Errorf("error at delete all index %w", err)
			return nil, err
		}
	}

	sql := `
CREATE TABLE IF NOT EXISTS "SERVER_CONFIG" (
  DEVICE NOT NULL,
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(DEVICE, KEY)
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create SERVER_CONFIG table statement %s: %w", filename, err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create SERVER_CONFIG table to %s: %w", filename, err)
		return nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_SERVER_CONFIG ON SERVER_CONFIG (DEVICE, KEY);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create SERVER_CONFIG index statement %s: %w", filename, err)
		return nil, err
	}
	defer func() {
		err := indexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogIndexSQL(ctx, indexSQL)
	_, err = indexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create SERVER_CONFIG index to %s: %w", filename, err)
		return nil, err
	}

	if gkill_options.Optimize {
		err = sqlite3impl.Optimize(db)
		if err != nil {
			err = fmt.Errorf("error at optimize db %w", err)
			return nil, err
		}
	}

	return &serverConfigDAOSQLite3Impl{
		filename: filename,
		db:       db,
		m:        &sync.RWMutex{},
	}, nil
}

// OpenServerConfigDAOReadOnly は既にある server_config.db を読み取り専用で開く。
//
// NewServerConfigDAOSQLite3Impl と違い、バージョンの確認も表の作成もしない（何も書かない）。
// 起動中のサーバが同じ DB を初期化している最中に外から読む経路（setup の起動待ち）のためのもので、
// ここで書くと、新規のホームでサーバのバージョンの確認と競合する（ADR-0225）。
// ファイルが無ければ os.ErrNotExist を包んだエラーを返す（作らない）。表がまだ無ければ読み取りが SQL のエラーで失敗する。
// 書き込みのメソッドは読み取り専用の接続なので失敗する。
func OpenServerConfigDAOReadOnly(filename string) (ServerConfigDAO, error) {
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if err != nil {
		return nil, err
	}
	return &serverConfigDAOSQLite3Impl{
		filename: filename,
		db:       db,
		m:        &sync.RWMutex{},
	}, nil
}

func GetDefaultServerConfig(device string) *ServerConfig {
	return &ServerConfig{
		Device:                      device,
		EnableThisDevice:            serverConfigDefaultValue["ENABLE_THIS_DEVICE"].(bool),
		IsLocalOnlyAccess:           serverConfigDefaultValue["IS_LOCAL_ONLY_ACCESS"].(bool),
		Address:                     serverConfigDefaultValue["ADDRESS"].(string),
		EnableTLS:                   serverConfigDefaultValue["ENABLE_TLS"].(bool),
		TLSCertFile:                 serverConfigDefaultValue["TLS_CERT_FILE"].(string),
		TLSKeyFile:                  serverConfigDefaultValue["TLS_KEY_FILE"].(string),
		OpenDirectoryCommand:        serverConfigDefaultValue["OPEN_DIRECTORY_COMMAND"].(string),
		OpenFileCommand:             serverConfigDefaultValue["OPEN_FILE_COMMAND"].(string),
		URLogTimeout:                time.Duration(serverConfigDefaultValue["URLOG_TIMEOUT"].(int64)),
		URLogUserAgent:              serverConfigDefaultValue["URLOG_USERAGENT"].(string),
		UploadSizeLimitMonth:        serverConfigDefaultValue["UPLOAD_SIZE_LIMIT_MONTH"].(int),
		UserDataDirectory:           serverConfigDefaultValue["USER_DATA_DIRECTORY"].(string),
		GkillNotificationPublicKey:  serverConfigDefaultValue["GKILL_NOTIFICATION_PUBLIC_KEY"].(string),
		GkillNotificationPrivateKey: serverConfigDefaultValue["GKILL_NOTIFICATION_PRIVATE_KEY"].(string),
		UseGkillNotification:        serverConfigDefaultValue["USE_GKILL_NOTIFICATION"].(bool),
		GoogleMapAPIKey:             serverConfigDefaultValue["GOOGLE_MAP_API_KEY"].(string),
		LanHostname:                 serverConfigDefaultValue["LAN_HOSTNAME"].(string),
		GlobalHostname:              serverConfigDefaultValue["GLOBAL_HOSTNAME"].(string),
		DisableSemantic:             serverConfigDefaultValue["DISABLE_SEMANTIC"].(bool),
		IsFTSCacheInMemory:          serverConfigDefaultValue["IS_FTS_CACHE_IN_MEMORY"].(bool),
		FetchURLogFavicon:           serverConfigDefaultValue["FETCH_URLOG_FAVICON"].(bool),
	}
}

var serverConfigDefaultValue = map[string]any{
	"DEVICE":                         "",
	"ENABLE_THIS_DEVICE":             false,
	"IS_LOCAL_ONLY_ACCESS":           DefaultIsLocalOnlyAccess,
	"ADDRESS":                        DefaultListenAddress,
	"ENABLE_TLS":                     false,
	"TLS_CERT_FILE":                  gkill_options.TLSCertFileDefault,
	"TLS_KEY_FILE":                   gkill_options.TLSKeyFileDefault,
	"OPEN_DIRECTORY_COMMAND":         DefaultOpenDirectoryCommand(),
	"OPEN_FILE_COMMAND":              DefaultOpenFileCommand(),
	"URLOG_TIMEOUT":                  int64(time.Minute),
	"URLOG_USERAGENT":                "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/60.0.3112.113 Safari/537.36",
	"UPLOAD_SIZE_LIMIT_MONTH":        -1,
	"USER_DATA_DIRECTORY":            gkill_options.DataDirectoryDefault,
	"GKILL_NOTIFICATION_PUBLIC_KEY":  "",
	"GKILL_NOTIFICATION_PRIVATE_KEY": "",
	"USE_GKILL_NOTIFICATION":         true,
	"GOOGLE_MAP_API_KEY":             "",
	"LAN_HOSTNAME":                   "",
	"GLOBAL_HOSTNAME":                "",
	"DISABLE_SEMANTIC":               false,
	// 索引をディスクに置くのは、メモリを節約したい利用者が選んだときだけ（ADR-0231）
	"IS_FTS_CACHE_IN_MEMORY": true,
	// ブックマークのアイコンは、外部の favicon サービスへホスト名を送って取る。止めたい人だけが外す
	"FETCH_URLOG_FAVICON": true,
}

func (s *serverConfigDAOSQLite3Impl) GetAllServerConfigs(ctx context.Context) ([]*ServerConfig, error) {
	s.m.RLock()
	defer s.m.RUnlock()
	sql := fmt.Sprintf(`
SELECT 
  /* ENABLE_THIS_DEVICE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ENABLE_THIS_DEVICE'
  ) AS ENABLE_THIS_DEVICE,
  /* DEVICE */
  DEVICE AS DEVICE,
  /* IS_LOCAL_ONLY_ACCESS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'IS_LOCAL_ONLY_ACCESS'
  ) AS IS_LOCAL_ONLY_ACCESS,
  /* ADDRESS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ADDRESS'
  ) AS ADDRESS,
  /* ENABLE_TLS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ENABLE_TLS'
  ) AS ENABLE_TLS,
  /* TLS_CERT_FILE */(
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'TLS_CERT_FILE'
  ) AS TLS_CERT_FILE,
  /* TLS_KEY_FILE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'TLS_KEY_FILE'
  ) AS TLS_KEY_FILE,
  /* OPEN_DIRECTORY_COMMAND */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'OPEN_DIRECTORY_COMMAND'
  ) AS OPEN_DIRECTORY_COMMAND,
  /* OPEN_FILE_COMMAND */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'OPEN_FILE_COMMAND'
  ) AS OPEN_FILE_COMMAND,
  /* URLOG_TIMEOUT */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'URLOG_TIMEOUT'
  ) AS URLOG_TIMEOUT,
  /* URLOG_USERAGENT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'URLOG_USERAGENT'
  ) AS URLOG_USERAGENT,
  /* UPLOAD_SIZE_LIMIT_MONTH */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'UPLOAD_SIZE_LIMIT_MONTH'
  ) AS UPLOAD_SIZE_LIMIT_MONTH,
  /* USER_DATA_DIRECTORY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'USER_DATA_DIRECTORY'
  ) AS USER_DATA_DIRECTORY,
  /* GKILL_NOTIFICATION_PUBLIC_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GKILL_NOTIFICATION_PUBLIC_KEY'
  ) AS GKILL_NOTIFICATION_PUBLIC_KEY,
  /* GKILL_NOTIFICATION_PRIVATE_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GKILL_NOTIFICATION_PRIVATE_KEY'
  ) AS GKILL_NOTIFICATION_PRIVATE_KEY,
  /* USE_GKILL_NOTIFICATION */ (
      SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'USE_GKILL_NOTIFICATION'
  ) AS USE_GKILL_NOTIFICATION,
  /* GOOGLE_MAP_API_KEY */ (
      SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GOOGLE_MAP_API_KEY'
  ) AS GOOGLE_MAP_API_KEY,
  /* LAN_HOSTNAME */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'LAN_HOSTNAME'
  ) AS LAN_HOSTNAME,
  /* GLOBAL_HOSTNAME */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GLOBAL_HOSTNAME'
  ) AS GLOBAL_HOSTNAME,
  /* DISABLE_SEMANTIC */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'DISABLE_SEMANTIC'
  ) AS DISABLE_SEMANTIC,
  /* IS_FTS_CACHE_IN_MEMORY */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'IS_FTS_CACHE_IN_MEMORY'
  ) AS IS_FTS_CACHE_IN_MEMORY,
  /* FETCH_URLOG_FAVICON */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'FETCH_URLOG_FAVICON'
  ) AS FETCH_URLOG_FAVICON
FROM SERVER_CONFIG AS GROUPED_SERVER_CONFIG
GROUP BY DEVICE
`,
		serverConfigDefaultValue["ENABLE_THIS_DEVICE"],
		serverConfigDefaultValue["IS_LOCAL_ONLY_ACCESS"],
		serverConfigDefaultValue["ADDRESS"],
		serverConfigDefaultValue["ENABLE_TLS"],
		serverConfigDefaultValue["TLS_CERT_FILE"],
		serverConfigDefaultValue["TLS_KEY_FILE"],
		serverConfigDefaultValue["OPEN_DIRECTORY_COMMAND"],
		serverConfigDefaultValue["OPEN_FILE_COMMAND"],
		serverConfigDefaultValue["URLOG_TIMEOUT"],
		serverConfigDefaultValue["URLOG_USERAGENT"],
		serverConfigDefaultValue["UPLOAD_SIZE_LIMIT_MONTH"],
		serverConfigDefaultValue["USER_DATA_DIRECTORY"],
		serverConfigDefaultValue["GKILL_NOTIFICATION_PUBLIC_KEY"],
		serverConfigDefaultValue["GKILL_NOTIFICATION_PRIVATE_KEY"],
		serverConfigDefaultValue["USE_GKILL_NOTIFICATION"],
		serverConfigDefaultValue["GOOGLE_MAP_API_KEY"],
		serverConfigDefaultValue["LAN_HOSTNAME"],
		serverConfigDefaultValue["GLOBAL_HOSTNAME"],
		serverConfigDefaultValue["DISABLE_SEMANTIC"],
		serverConfigDefaultValue["IS_FTS_CACHE_IN_MEMORY"],
		serverConfigDefaultValue["FETCH_URLOG_FAVICON"],
	)
	gkill_log.LogSQL(ctx, sql)
	stmt, err := s.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all server configs sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	serverConfigs := []*ServerConfig{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			serverConfig := &ServerConfig{}
			err = rows.Scan(
				&serverConfig.EnableThisDevice,
				&serverConfig.Device,
				&serverConfig.IsLocalOnlyAccess,
				&serverConfig.Address,
				&serverConfig.EnableTLS,
				&serverConfig.TLSCertFile,
				&serverConfig.TLSKeyFile,
				&serverConfig.OpenDirectoryCommand,
				&serverConfig.OpenFileCommand,
				&serverConfig.URLogTimeout,
				&serverConfig.URLogUserAgent,
				&serverConfig.UploadSizeLimitMonth,
				&serverConfig.UserDataDirectory,
				&serverConfig.GkillNotificationPublicKey,
				&serverConfig.GkillNotificationPrivateKey,
				&serverConfig.UseGkillNotification,
				&serverConfig.GoogleMapAPIKey,
				&serverConfig.LanHostname,
				&serverConfig.GlobalHostname,
				&serverConfig.DisableSemantic,
				&serverConfig.IsFTSCacheInMemory,
				&serverConfig.FetchURLogFavicon,
			)
			if err != nil {
				return nil, err
			}
			serverConfigs = append(serverConfigs, serverConfig)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return serverConfigs, nil
}

func (s *serverConfigDAOSQLite3Impl) GetServerConfig(ctx context.Context, device string) (*ServerConfig, error) {
	s.m.RLock()
	defer s.m.RUnlock()
	sql := fmt.Sprintf(`
SELECT 
  /* ENABLE_THIS_DEVICE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ENABLE_THIS_DEVICE'
  ) AS ENABLE_THIS_DEVICE,
  /* DEVICE */
  DEVICE AS DEVICE,
  /* IS_LOCAL_ONLY_ACCESS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'IS_LOCAL_ONLY_ACCESS'
  ) AS IS_LOCAL_ONLY_ACCESS,
  /* ADDRESS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ADDRESS'
  ) AS ADDRESS,
  /* ENABLE_TLS */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'ENABLE_TLS'
  ) AS ENABLE_TLS,
  /* TLS_CERT_FILE */(
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'TLS_CERT_FILE'
  ) AS TLS_CERT_FILE,
  /* TLS_KEY_FILE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'TLS_KEY_FILE'
  ) AS TLS_KEY_FILE,
  /* OPEN_DIRECTORY_COMMAND */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'OPEN_DIRECTORY_COMMAND'
  ) AS OPEN_DIRECTORY_COMMAND,
  /* OPEN_FILE_COMMAND */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'OPEN_FILE_COMMAND'
  ) AS OPEN_FILE_COMMAND,
  /* URLOG_TIMEOUT */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'URLOG_TIMEOUT'
  ) AS URLOG_TIMEOUT,
  /* URLOG_USERAGENT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'URLOG_USERAGENT'
  ) AS URLOG_USERAGENT,
  /* UPLOAD_SIZE_LIMIT_MONTH */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'UPLOAD_SIZE_LIMIT_MONTH'
  ) AS UPLOAD_SIZE_LIMIT_MONTH,
  /* USER_DATA_DIRECTORY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'USER_DATA_DIRECTORY'
  ) AS USER_DATA_DIRECTORY,
  /* GKILL_NOTIFICATION_PUBLIC_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GKILL_NOTIFICATION_PUBLIC_KEY'
  ) AS GKILL_NOTIFICATION_PUBLIC_KEY,
  /* GKILL_NOTIFICATION_PRIVATE_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GKILL_NOTIFICATION_PRIVATE_KEY'
  ) AS GKILL_NOTIFICATION_PRIVATE_KEY,
  /* USE_GKILL_NOTIFICATION */ (
      SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'USE_GKILL_NOTIFICATION'
  ) AS USE_GKILL_NOTIFICATION,
  /* GOOGLE_MAP_API_KEY */ (
      SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GOOGLE_MAP_API_KEY'
  ) AS GOOGLE_MAP_API_KEY,
  /* LAN_HOSTNAME */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'LAN_HOSTNAME'
  ) AS LAN_HOSTNAME,
  /* GLOBAL_HOSTNAME */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE '%v'
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'GLOBAL_HOSTNAME'
  ) AS GLOBAL_HOSTNAME,
  /* DISABLE_SEMANTIC */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'DISABLE_SEMANTIC'
  ) AS DISABLE_SEMANTIC,
  /* IS_FTS_CACHE_IN_MEMORY */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'IS_FTS_CACHE_IN_MEMORY'
  ) AS IS_FTS_CACHE_IN_MEMORY,
  /* FETCH_URLOG_FAVICON */ (
      SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE %v
	  END
	FROM SERVER_CONFIG
	WHERE DEVICE = GROUPED_SERVER_CONFIG.DEVICE
	AND KEY = 'FETCH_URLOG_FAVICON'
  ) AS FETCH_URLOG_FAVICON
FROM SERVER_CONFIG AS GROUPED_SERVER_CONFIG
GROUP BY DEVICE
HAVING DEVICE = ?
`,
		serverConfigDefaultValue["ENABLE_THIS_DEVICE"],
		serverConfigDefaultValue["IS_LOCAL_ONLY_ACCESS"],
		serverConfigDefaultValue["ADDRESS"],
		serverConfigDefaultValue["ENABLE_TLS"],
		serverConfigDefaultValue["TLS_CERT_FILE"],
		serverConfigDefaultValue["TLS_KEY_FILE"],
		serverConfigDefaultValue["OPEN_DIRECTORY_COMMAND"],
		serverConfigDefaultValue["OPEN_FILE_COMMAND"],
		serverConfigDefaultValue["URLOG_TIMEOUT"],
		serverConfigDefaultValue["URLOG_USERAGENT"],
		serverConfigDefaultValue["UPLOAD_SIZE_LIMIT_MONTH"],
		serverConfigDefaultValue["USER_DATA_DIRECTORY"],
		serverConfigDefaultValue["GKILL_NOTIFICATION_PUBLIC_KEY"],
		serverConfigDefaultValue["GKILL_NOTIFICATION_PRIVATE_KEY"],
		serverConfigDefaultValue["USE_GKILL_NOTIFICATION"],
		serverConfigDefaultValue["GOOGLE_MAP_API_KEY"],
		serverConfigDefaultValue["LAN_HOSTNAME"],
		serverConfigDefaultValue["GLOBAL_HOSTNAME"],
		serverConfigDefaultValue["DISABLE_SEMANTIC"],
		serverConfigDefaultValue["IS_FTS_CACHE_IN_MEMORY"],
		serverConfigDefaultValue["FETCH_URLOG_FAVICON"],
	)
	gkill_log.LogSQL(ctx, sql)
	stmt, err := s.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get server config sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		device,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	serverConfigs := []*ServerConfig{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			serverConfig := &ServerConfig{}
			err = rows.Scan(
				&serverConfig.EnableThisDevice,
				&serverConfig.Device,
				&serverConfig.IsLocalOnlyAccess,
				&serverConfig.Address,
				&serverConfig.EnableTLS,
				&serverConfig.TLSCertFile,
				&serverConfig.TLSKeyFile,
				&serverConfig.OpenDirectoryCommand,
				&serverConfig.OpenFileCommand,
				&serverConfig.URLogTimeout,
				&serverConfig.URLogUserAgent,
				&serverConfig.UploadSizeLimitMonth,
				&serverConfig.UserDataDirectory,
				&serverConfig.GkillNotificationPublicKey,
				&serverConfig.GkillNotificationPrivateKey,
				&serverConfig.UseGkillNotification,
				&serverConfig.GoogleMapAPIKey,
				&serverConfig.LanHostname,
				&serverConfig.GlobalHostname,
				&serverConfig.DisableSemantic,
				&serverConfig.IsFTSCacheInMemory,
				&serverConfig.FetchURLogFavicon,
			)
			// 途中の列で止まると「ローカルのみ許可」が false のまま残るので、読めたところまでの設定を返さない
			if err != nil {
				return nil, fmt.Errorf("error at scan server config device = %s: %w", device, err)
			}
			serverConfigs = append(serverConfigs, serverConfig)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(serverConfigs) == 0 {
		return GetDefaultServerConfig(device), nil
	} else if len(serverConfigs) == 1 {
		return serverConfigs[0], nil
	}
	return nil, fmt.Errorf("複数のサーバコンフィグが見つかりました。: %w", err)
}

func (s *serverConfigDAOSQLite3Impl) AddServerConfig(ctx context.Context, serverConfig *ServerConfig) (bool, error) {
	s.m.Lock()
	defer s.m.Unlock()
	sql := `
INSERT INTO SERVER_CONFIG (
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?
)
`
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return false, err
	}
	// 全項目を1つのトランザクションで書く（途中で失敗したら1行も残さない）。
	// 以前は始めたトランザクションを使わず確定もしないまま戻っていて、接続が DB ファイルを開いたまま残っていた
	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback add server config", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	insertValuesMap := map[string]any{
		"ENABLE_THIS_DEVICE":             serverConfig.EnableThisDevice,
		"IS_LOCAL_ONLY_ACCESS":           serverConfig.IsLocalOnlyAccess,
		"ADDRESS":                        serverConfig.Address,
		"ENABLE_TLS":                     serverConfig.EnableTLS,
		"TLS_CERT_FILE":                  serverConfig.TLSCertFile,
		"TLS_KEY_FILE":                   serverConfig.TLSKeyFile,
		"OPEN_DIRECTORY_COMMAND":         serverConfig.OpenDirectoryCommand,
		"OPEN_FILE_COMMAND":              serverConfig.OpenFileCommand,
		"URLOG_TIMEOUT":                  serverConfig.URLogTimeout,
		"URLOG_USERAGENT":                serverConfig.URLogUserAgent,
		"UPLOAD_SIZE_LIMIT_MONTH":        serverConfig.UploadSizeLimitMonth,
		"USER_DATA_DIRECTORY":            serverConfig.UserDataDirectory,
		"GKILL_NOTIFICATION_PUBLIC_KEY":  serverConfig.GkillNotificationPublicKey,
		"GKILL_NOTIFICATION_PRIVATE_KEY": serverConfig.GkillNotificationPrivateKey,
		"USE_GKILL_NOTIFICATION":         serverConfig.UseGkillNotification,
		"GOOGLE_MAP_API_KEY":             serverConfig.GoogleMapAPIKey,
		"LAN_HOSTNAME":                   serverConfig.LanHostname,
		"GLOBAL_HOSTNAME":                serverConfig.GlobalHostname,
		"DISABLE_SEMANTIC":               serverConfig.DisableSemantic,
		"IS_FTS_CACHE_IN_MEMORY":         serverConfig.IsFTSCacheInMemory,
		"FETCH_URLOG_FAVICON":            serverConfig.FetchURLogFavicon,
	}

	stmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add server config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for key, value := range insertValuesMap {
		gkill_log.LogSQL(ctx, sql)
		queryArgs := []any{
			serverConfig.Device,
			key,
			value,
		}
		queryArgsForLog := []any{
			serverConfig.Device,
			key,
			sqlite3impl.MaskSensitiveValueForLog(key, value),
		}
		gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
		_, err = stmt.ExecContext(ctx, queryArgs...)

		if err != nil {
			err = fmt.Errorf("error at add server config sql: %w", err)
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}
	}
	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit add server config: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (s *serverConfigDAOSQLite3Impl) UpdateServerConfigs(ctx context.Context, serverConfigs []*ServerConfig) (bool, error) {
	s.m.Lock()
	defer s.m.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return false, err
	}
	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback at update cache", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	sql := `
UPDATE SERVER_CONFIG SET
VALUE = ?
WHERE DEVICE = ?
AND KEY = ?
`
	checkExistSQL := `
SELECT COUNT(*)
FROM SERVER_CONFIG
WHERE DEVICE = ?
AND KEY = ?
`
	insertSQL := `
INSERT INTO SERVER_CONFIG (
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?
)
`

	checkExistStmt, err := tx.PrepareContext(ctx, checkExistSQL)
	if err != nil {
		err = fmt.Errorf("error at pre get server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := checkExistStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	countStmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add server config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := countStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	updateStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at update server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := updateStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, serverConfig := range serverConfigs {
		updateValuesMap := map[string]any{
			"ENABLE_THIS_DEVICE":             serverConfig.EnableThisDevice,
			"IS_LOCAL_ONLY_ACCESS":           serverConfig.IsLocalOnlyAccess,
			"ADDRESS":                        serverConfig.Address,
			"ENABLE_TLS":                     serverConfig.EnableTLS,
			"TLS_CERT_FILE":                  serverConfig.TLSCertFile,
			"TLS_KEY_FILE":                   serverConfig.TLSKeyFile,
			"OPEN_DIRECTORY_COMMAND":         serverConfig.OpenDirectoryCommand,
			"OPEN_FILE_COMMAND":              serverConfig.OpenFileCommand,
			"URLOG_TIMEOUT":                  serverConfig.URLogTimeout,
			"URLOG_USERAGENT":                serverConfig.URLogUserAgent,
			"UPLOAD_SIZE_LIMIT_MONTH":        serverConfig.UploadSizeLimitMonth,
			"USER_DATA_DIRECTORY":            serverConfig.UserDataDirectory,
			"GKILL_NOTIFICATION_PUBLIC_KEY":  serverConfig.GkillNotificationPublicKey,
			"GKILL_NOTIFICATION_PRIVATE_KEY": serverConfig.GkillNotificationPrivateKey,
			"USE_GKILL_NOTIFICATION":         serverConfig.UseGkillNotification,
			"GOOGLE_MAP_API_KEY":             serverConfig.GoogleMapAPIKey,
			"LAN_HOSTNAME":                   serverConfig.LanHostname,
			"GLOBAL_HOSTNAME":                serverConfig.GlobalHostname,
			"DISABLE_SEMANTIC":               serverConfig.DisableSemantic,
			"IS_FTS_CACHE_IN_MEMORY":         serverConfig.IsFTSCacheInMemory,
			"FETCH_URLOG_FAVICON":            serverConfig.FetchURLogFavicon,
		}
		// レコード自体が存在しなかったらいれる
		for key, value := range updateValuesMap {
			gkill_log.LogSQL(ctx, sql)
			queryArgs := []any{
				serverConfig.Device,
				key,
			}
			gkill_log.LogSQLQuery(ctx, checkExistSQL, queryArgs)
			row := checkExistStmt.QueryRowContext(ctx, queryArgs...)
			err = row.Err()
			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}

			recordCount := 0
			err = row.Scan(&recordCount)
			if err != nil {
				err = fmt.Errorf("error at scan:%w", err)
				return false, err
			}
			if recordCount == 0 {
				gkill_log.LogSQL(ctx, insertSQL)
				queryArgs := []any{
					serverConfig.Device,
					key,
					value,
				}
				queryArgsForLog := []any{
					serverConfig.Device,
					key,
					sqlite3impl.MaskSensitiveValueForLog(key, value),
				}
				gkill_log.LogSQLQuery(ctx, insertSQL, queryArgsForLog)
				_, err = countStmt.ExecContext(ctx, queryArgs...)

				if err != nil {
					err = fmt.Errorf("error at add server config sql: %w", err)
					err = fmt.Errorf("error at query :%w", err)
					return false, err
				}
			}
		}

		// 更新する
		for key, value := range updateValuesMap {
			gkill_log.LogSQL(ctx, sql)
			queryArgs := []any{
				value,
				serverConfig.Device,
				key,
			}
			queryArgsForLog := []any{
				sqlite3impl.MaskSensitiveValueForLog(key, value),
				serverConfig.Device,
				key,
			}
			gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
			_, err = updateStmt.ExecContext(ctx, queryArgs...)

			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
		}
	}
	// 有効なDEVICEが存在しなければエラーで戻す
	checkEnableDeviceCountSQL := `
SELECT COUNT(*) AS COUNT
FROM SERVER_CONFIG
WHERE KEY = 'ENABLE_THIS_DEVICE'
AND VALUE = ?
GROUP BY DEVICE
`
	gkill_log.LogSQL(ctx, checkEnableDeviceCountSQL)
	checkEnableDeviceStmt, err := tx.PrepareContext(ctx, checkEnableDeviceCountSQL)
	if err != nil {
		err = fmt.Errorf("error at check enable device server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := checkEnableDeviceStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	enableDeviceCount := 0
	queryArgs := []any{
		true,
	}
	gkill_log.LogSQLQuery(ctx, checkEnableDeviceCountSQL, queryArgs)
	rows, err := checkEnableDeviceStmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	enableDeviceCount = 0
	for rows.Next() {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		default:
			enableCount := 0
			err = rows.Scan(
				&enableCount,
			)
			if err != nil {
				slog.Log(ctx, gkill_log.Debug, "error at scan", "error", fmt.Sprintf("%q", err))
				break
			}
			enableDeviceCount += enableCount
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return false, err
	}
	if enableDeviceCount != 1 {
		err = fmt.Errorf("enable device count is not 1")
		return false, err
	}
	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (s *serverConfigDAOSQLite3Impl) UpdateServerConfig(ctx context.Context, serverConfig *ServerConfig) (bool, error) {
	s.m.Lock()
	defer s.m.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return false, err
	}
	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback at update cache", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	sql := `
UPDATE SERVER_CONFIG SET
VALUE = ?
WHERE DEVICE = ?
AND KEY = ?
`
	checkExistSQL := `
SELECT COUNT(*)
FROM SERVER_CONFIG
WHERE DEVICE = ?
AND KEY = ?
`
	insertSQL := `
INSERT INTO SERVER_CONFIG (
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?
)
`
	updateValuesMap := map[string]any{
		"ENABLE_THIS_DEVICE":             serverConfig.EnableThisDevice,
		"IS_LOCAL_ONLY_ACCESS":           serverConfig.IsLocalOnlyAccess,
		"ADDRESS":                        serverConfig.Address,
		"ENABLE_TLS":                     serverConfig.EnableTLS,
		"TLS_CERT_FILE":                  serverConfig.TLSCertFile,
		"TLS_KEY_FILE":                   serverConfig.TLSKeyFile,
		"OPEN_DIRECTORY_COMMAND":         serverConfig.OpenDirectoryCommand,
		"OPEN_FILE_COMMAND":              serverConfig.OpenFileCommand,
		"URLOG_TIMEOUT":                  serverConfig.URLogTimeout,
		"URLOG_USERAGENT":                serverConfig.URLogUserAgent,
		"UPLOAD_SIZE_LIMIT_MONTH":        serverConfig.UploadSizeLimitMonth,
		"USER_DATA_DIRECTORY":            serverConfig.UserDataDirectory,
		"GKILL_NOTIFICATION_PUBLIC_KEY":  serverConfig.GkillNotificationPublicKey,
		"GKILL_NOTIFICATION_PRIVATE_KEY": serverConfig.GkillNotificationPrivateKey,
		"USE_GKILL_NOTIFICATION":         serverConfig.UseGkillNotification,
		"GOOGLE_MAP_API_KEY":             serverConfig.GoogleMapAPIKey,
		"LAN_HOSTNAME":                   serverConfig.LanHostname,
		"GLOBAL_HOSTNAME":                serverConfig.GlobalHostname,
		"DISABLE_SEMANTIC":               serverConfig.DisableSemantic,
		"IS_FTS_CACHE_IN_MEMORY":         serverConfig.IsFTSCacheInMemory,
		"FETCH_URLOG_FAVICON":            serverConfig.FetchURLogFavicon,
	}

	stmt, err := tx.PrepareContext(ctx, checkExistSQL)
	if err != nil {
		err = fmt.Errorf("error at pre get server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	countStmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add server config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := countStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	// レコード自体が存在しなかったらいれる
	for key, value := range updateValuesMap {
		gkill_log.LogSQL(ctx, sql)
		queryArgs := []any{
			serverConfig.Device,
			key,
		}
		gkill_log.LogSQLQuery(ctx, checkExistSQL, queryArgs)
		row := stmt.QueryRowContext(ctx, queryArgs...)
		err = row.Err()
		if err != nil {
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}

		recordCount := 0
		err = row.Scan(&recordCount)
		if err != nil {
			err = fmt.Errorf("error at scan:%w", err)
			return false, err
		}
		if recordCount == 0 {
			gkill_log.LogSQL(ctx, insertSQL)
			queryArgs := []any{
				serverConfig.Device,
				key,
				value,
			}
			queryArgsForLog := []any{
				serverConfig.Device,
				key,
				sqlite3impl.MaskSensitiveValueForLog(key, value),
			}
			gkill_log.LogSQLQuery(ctx, insertSQL, queryArgsForLog)
			_, err = countStmt.ExecContext(ctx, queryArgs...)

			if err != nil {
				err = fmt.Errorf("error at add server config sql: %w", err)
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
		}
	}

	updateStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at update server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := updateStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for key, value := range updateValuesMap {
		gkill_log.LogSQL(ctx, sql)
		queryArgs := []any{
			value,
			serverConfig.Device,
			key,
		}
		queryArgsForLog := []any{
			sqlite3impl.MaskSensitiveValueForLog(key, value),
			serverConfig.Device,
			key,
		}
		gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
		_, err = updateStmt.ExecContext(ctx, queryArgs...)

		if err != nil {
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}
	}

	// 有効なDEVICEが存在しなければエラーで戻す
	checkEnableDeviceCountSQL := `
SELECT COUNT(*) AS COUNT
FROM SERVER_CONFIG
WHERE KEY = 'ENABLE_THIS_DEVICE'
AND VALUE = ?
GROUP BY DEVICE
`
	gkill_log.LogSQL(ctx, sql)
	checkEnableDeviceStmt, err := tx.PrepareContext(ctx, checkEnableDeviceCountSQL)
	if err != nil {
		err = fmt.Errorf("error at check enable device server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := checkEnableDeviceStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		true,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := checkEnableDeviceStmt.QueryContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	enableDeviceCount := 0
	for rows.Next() {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		default:
			enableCount := 0
			err = rows.Scan(
				&enableCount,
			)
			if err != nil {
				slog.Log(ctx, gkill_log.Debug, "error at scan", "error", fmt.Sprintf("%q", err))
				break
			}
			enableDeviceCount += enableCount
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return false, err
	}
	if enableDeviceCount != 1 {
		err = fmt.Errorf("enable device count is not 1")
		return false, err
	}
	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (s *serverConfigDAOSQLite3Impl) DeleteServerConfig(ctx context.Context, device string) (bool, error) {
	s.m.Lock()
	defer s.m.Unlock()
	sql := `
DELETE FROM SERVER_CONFIG 
WHERE DEVICE = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := s.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		device,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (s *serverConfigDAOSQLite3Impl) DeleteWriteServerConfigs(ctx context.Context, serverConfigs []*ServerConfig) (bool, error) {
	s.m.Lock()
	defer s.m.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return false, err
	}
	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback at update cache", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	// 全レコード削除
	deleteSQL := `
DELETE FROM SERVER_CONFIG 
`
	gkill_log.LogSQL(ctx, deleteSQL)

	stmt, err := tx.PrepareContext(ctx, deleteSQL)
	if err != nil {
		err = fmt.Errorf("error at delete server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, deleteSQL)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}

	// 渡された値を登録
	insertSQL := `
INSERT INTO SERVER_CONFIG (
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?
)
`

	insertStmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, serverConfig := range serverConfigs {
		insertValuesMap := map[string]any{
			"ENABLE_THIS_DEVICE":             serverConfig.EnableThisDevice,
			"IS_LOCAL_ONLY_ACCESS":           serverConfig.IsLocalOnlyAccess,
			"ADDRESS":                        serverConfig.Address,
			"ENABLE_TLS":                     serverConfig.EnableTLS,
			"TLS_CERT_FILE":                  serverConfig.TLSCertFile,
			"TLS_KEY_FILE":                   serverConfig.TLSKeyFile,
			"OPEN_DIRECTORY_COMMAND":         serverConfig.OpenDirectoryCommand,
			"OPEN_FILE_COMMAND":              serverConfig.OpenFileCommand,
			"URLOG_TIMEOUT":                  serverConfig.URLogTimeout,
			"URLOG_USERAGENT":                serverConfig.URLogUserAgent,
			"UPLOAD_SIZE_LIMIT_MONTH":        serverConfig.UploadSizeLimitMonth,
			"USER_DATA_DIRECTORY":            serverConfig.UserDataDirectory,
			"GKILL_NOTIFICATION_PUBLIC_KEY":  serverConfig.GkillNotificationPublicKey,
			"GKILL_NOTIFICATION_PRIVATE_KEY": serverConfig.GkillNotificationPrivateKey,
			"USE_GKILL_NOTIFICATION":         serverConfig.UseGkillNotification,
			"GOOGLE_MAP_API_KEY":             serverConfig.GoogleMapAPIKey,
			"LAN_HOSTNAME":                   serverConfig.LanHostname,
			"GLOBAL_HOSTNAME":                serverConfig.GlobalHostname,
			"DISABLE_SEMANTIC":               serverConfig.DisableSemantic,
			"IS_FTS_CACHE_IN_MEMORY":         serverConfig.IsFTSCacheInMemory,
			"FETCH_URLOG_FAVICON":            serverConfig.FetchURLogFavicon,
		}

		for key, value := range insertValuesMap {
			queryArgs := []any{
				serverConfig.Device,
				key,
				value,
			}
			queryArgsForLog := []any{
				serverConfig.Device,
				key,
				sqlite3impl.MaskSensitiveValueForLog(key, value),
			}
			gkill_log.LogSQL(ctx, insertSQL)
			gkill_log.LogSQLQuery(ctx, insertSQL, queryArgsForLog)
			_, err = insertStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
		}
	}

	// 有効なDEVICEが存在しなければエラーで戻す
	checkEnableDeviceCountSQL := `
SELECT COUNT(*) AS COUNT
FROM SERVER_CONFIG
WHERE KEY = 'ENABLE_THIS_DEVICE'
AND VALUE = ?
GROUP BY DEVICE
`
	gkill_log.LogSQL(ctx, checkEnableDeviceCountSQL)
	checkEnableDeviceStmt, err := tx.PrepareContext(ctx, checkEnableDeviceCountSQL)
	if err != nil {
		err = fmt.Errorf("error at check enable device server config sql: %w", err)
		return false, err
	}
	defer func() {
		err := checkEnableDeviceStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgsCheckEnableDevice := []any{
		true,
	}
	gkill_log.LogSQLQuery(ctx, checkEnableDeviceCountSQL, queryArgsCheckEnableDevice)
	rows, err := checkEnableDeviceStmt.QueryContext(ctx, queryArgsCheckEnableDevice...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	enableDeviceCount := 0
	for rows.Next() {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		default:
			enableCount := 0
			err = rows.Scan(
				&enableCount,
			)
			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
			enableDeviceCount += enableCount
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return false, err
	}
	if enableDeviceCount != 1 {
		err = fmt.Errorf("enable device count is not 1")
		return false, err
	}
	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (s *serverConfigDAOSQLite3Impl) Close(ctx context.Context) error {
	s.m.Lock()
	defer s.m.Unlock()
	return s.db.Close()
}

func checkAndResolveDataSchemaServerConfigDAO(ctx context.Context, db *sql.DB) (isOld bool, oldVerDAO ServerConfigDAO, err error) {
	schemaVersionKey := "SCHEMA_VERSION_SERVER_CONFIG"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_SERVER_CONFIG_DAO

	// テーブルとインデックスがなければ作る
	createTableSQL := `
CREATE TABLE IF NOT EXISTS GKILL_META_INFO (
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(KEY)
);`
	gkill_log.LogSQL(ctx, createTableSQL)
	stmt, err := db.PrepareContext(ctx, createTableSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, createTableSQL)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table: %w", err)
		return false, nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_GKILL_META_INFO ON GKILL_META_INFO (KEY);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := indexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogIndexSQL(ctx, indexSQL)
	_, err = indexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index: %w", err)
		return false, nil, err
	}

	// スキーマのバージョンを取得する
	selectSchemaVersionSQL := `
SELECT 
  VALUE
FROM GKILL_META_INFO
WHERE KEY = ?
`
	gkill_log.LogSQL(ctx, selectSchemaVersionSQL)
	selectSchemaVersionStmt, err := db.PrepareContext(ctx, selectSchemaVersionSQL)
	if err != nil {
		err = fmt.Errorf("error at get schema version sql: %w", err)
		return false, nil, err
	}
	defer func() {
		err := selectSchemaVersionStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()
	dbSchemaVersion := ""
	queryArgs := []any{schemaVersionKey}
	gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
	err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
	if err != nil {
		// データがなかったら今のバージョンをいれる
		if errors.Is(err, sql.ErrNoRows) {
			// 同じ新規の DB を別の接続（起動を待つ setup、同時に起動した別のプロセスなど）が同時に開くと、
			// どちらも「行が無い」と読んで書きに来る。後から来た側を UNIQUE 違反で失敗させず、下で読み直す（ADR-0225）
			insertCurrentVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO NOTHING`
			gkill_log.LogSQL(ctx, insertCurrentVersionSQL)
			insertCurrentVersionStmt, err := db.PrepareContext(ctx, insertCurrentVersionSQL)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				err = fmt.Errorf("error at insert schema version sql: %w", err)
				return false, nil, err
			}
			defer func() {
				err := insertCurrentVersionStmt.Close()
				if err != nil {
					slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
				}
			}()
			queryArgs := []any{schemaVersionKey, currentSchemaVersion}
			gkill_log.LogSQLQuery(ctx, insertCurrentVersionSQL, queryArgs)
			_, err = insertCurrentVersionStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				err = fmt.Errorf("error at query :%w", err)
				return false, nil, err
			}

			queryArgs = []any{schemaVersionKey}
			gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
			err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				return false, nil, err
			}
		} else {
			err = fmt.Errorf("error at query :%w", err)
			return false, nil, err
		}
	}

	// ここから 過去バージョンのスキーマだった場合の対応
	if currentSchemaVersion != dbSchemaVersion {
		switch dbSchemaVersion {
		case "1.0.0":
			// 過去のDAOを作って返す or 最新のDAOに変換して返す
		}
		err = fmt.Errorf("invalid db schema version %s", dbSchemaVersion)
		return true, nil, err
	}
	// ここまで 過去バージョンのスキーマだった場合の対応

	return false, nil, nil
}
