package user_config

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

const CURRENT_SCHEMA_VERSION_APPLICATION_CONFIG_DAO = "1.0.0"

type applicationConfigDAOSQLite3Impl struct {
	filename string
	db       *sql.DB
	m        *sync.RWMutex
}

func NewApplicationConfigDAOSQLite3Impl(ctx context.Context, filename string) (ApplicationConfigDAO, error) {
	var err error
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filename)+sqlite3impl.ConfigDBDSNParams)
	if err != nil {
		err = fmt.Errorf("error at open database %s: %w", filename, err)
		return nil, err
	}
	sqlite3impl.KeepConfigDBConnections(db)

	if isOld, oldVerDAO, err := checkAndResolveDataSchemaApplicationConfigDAO(ctx, db); err != nil {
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
CREATE TABLE IF NOT EXISTS APPLICATION_CONFIG (
  USER_ID NOT NULL,
  DEVICE NOT NULL,
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(USER_ID, DEVICE, KEY)
);
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create APPLICATION_CONFIG table statement %s: %w", filename, err)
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
		err = fmt.Errorf("error at create APPLICATION_CONFIG table to %s: %w", filename, err)
		return nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_APPLICATION_CONFIG ON APPLICATION_CONFIG (USER_ID, DEVICE, KEY);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create APPLICATION_CONFIG index statement %s: %w", filename, err)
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
		err = fmt.Errorf("error at create APPLICATION_CONFIG index to %s: %w", filename, err)
		return nil, err
	}

	if gkill_options.Optimize {
		err = sqlite3impl.Optimize(db)
		if err != nil {
			err = fmt.Errorf("error at optimize db %w", err)
			return nil, err
		}
	}

	return &applicationConfigDAOSQLite3Impl{
		filename: filename,
		db:       db,
		m:        &sync.RWMutex{},
	}, nil
}

func GetDefaultApplicationConfig(userID string, device string) *ApplicationConfig {
	return &ApplicationConfig{
		UserID:                    userID,
		Device:                    device,
		UseDarkTheme:              (applicationConfigDefaultValue["USE_DARK_THEME"]).(bool),
		GoogleMapAPIKey:           (applicationConfigDefaultValue["GOOGLE_MAP_API_KEY"]).(string),
		RykvImageListColumnNumber: (applicationConfigDefaultValue["RYKV_IMAGE_LIST_COLUMN_NUMBER"]).(json.Number),
		RykvHotReload:             (applicationConfigDefaultValue["RYKV_HOT_RELOAD"]).(bool),
		MiDefaultBoard:            (applicationConfigDefaultValue["MI_DEFAULT_BOARD"]).(string),
		RykvDefaultPeriod:         (applicationConfigDefaultValue["RYKV_DEFAULT_PERIOD"]).(json.Number),
		MiDefaultPeriod:           (applicationConfigDefaultValue["MI_DEFAULT_PERIOD"]).(json.Number),
		IsShowShareFooter:         (applicationConfigDefaultValue["IS_SHOW_SHARE_FOOTER"]).(bool),
		DefaultPage:               (applicationConfigDefaultValue["DEFAULT_PAGE"]).(string),
		ShowTagsInList:            (applicationConfigDefaultValue["SHOW_TAGS_IN_LIST"]).(bool),
		ShowTutorialOnStartup:     (applicationConfigDefaultValue["SHOW_TUTORIAL_ON_STARTUP"]).(bool),
		RyuuJSONData:              (applicationConfigDefaultValue["RYUU_JSON_DATA"]).(*json.RawMessage),
		TagStruct:                 (applicationConfigDefaultValue["TAG_STRUCT"]).(*json.RawMessage),
		RepStruct:                 (applicationConfigDefaultValue["REP_STRUCT"]).(*json.RawMessage),
		RepTypeStruct:             (applicationConfigDefaultValue["REP_TYPE_STRUCT"]).(*json.RawMessage),
		DeviceStruct:              (applicationConfigDefaultValue["DEVICE_STRUCT"]).(*json.RawMessage),
		MiBoardStruct:             (applicationConfigDefaultValue["MI_BOARD_STRUCT"]).(*json.RawMessage),
		KFTLTemplate:              (applicationConfigDefaultValue["KFTL_TEMPLATE_STRUCT"]).(*json.RawMessage),
		DnoteJSONData:             (applicationConfigDefaultValue["DNOTE_JSON_DATA"]).(*json.RawMessage),
		DashboardJSONData:         (applicationConfigDefaultValue["DASHBOARD_JSON_DATA"]).(*json.RawMessage),
		PlayingTimeIsJSONData:     (applicationConfigDefaultValue["PLAYING_TIMEIS_JSON_DATA"]).(*json.RawMessage),
		SavedFindQueryJSONData:    (applicationConfigDefaultValue["SAVED_FIND_QUERY_JSON_DATA"]).(*json.RawMessage),
	}
}

var nullJSONStr = json.RawMessage("null")
var emptyArrayJSONStr = json.RawMessage("[]")
var applicationConfigDefaultValue = map[string]any{
	"USER_ID":                       "",
	"DEVICE":                        "",
	"USE_DARK_THEME":                false,
	"GOOGLE_MAP_API_KEY":            "",
	"RYKV_IMAGE_LIST_COLUMN_NUMBER": json.Number("3"),
	"RYKV_HOT_RELOAD":               true,
	"RYKV_DEFAULT_PERIOD":           json.Number("-1"),
	"MI_DEFAULT_BOARD":              "Inbox",
	"MI_DEFAULT_PERIOD":             json.Number("-1"),
	"IS_SHOW_SHARE_FOOTER":          false,
	"DEFAULT_PAGE":                  "rykv",
	"SHOW_TAGS_IN_LIST":             true,
	"SHOW_TUTORIAL_ON_STARTUP":      true,
	"RYUU_JSON_DATA":                &emptyArrayJSONStr,
	"TAG_STRUCT":                    &nullJSONStr,
	"REP_STRUCT":                    &nullJSONStr,
	"REP_TYPE_STRUCT":               &nullJSONStr,
	"DEVICE_STRUCT":                 &nullJSONStr,
	"MI_BOARD_STRUCT":               &nullJSONStr,
	"KFTL_TEMPLATE_STRUCT":          &nullJSONStr,
	"DNOTE_JSON_DATA":               &nullJSONStr,
	"DASHBOARD_JSON_DATA":           &nullJSONStr,
	"PLAYING_TIMEIS_JSON_DATA":      &nullJSONStr,
	"SAVED_FIND_QUERY_JSON_DATA":    &nullJSONStr,
	// 空文字は「利用者が決めていない」。値を入れておくと、gkill のデフォルト値を見直しても反映されなくなる
	"SEMANTIC_MIN_SCORE": "",
}

func formatSemanticMinScore(score *float64) string {
	if score == nil {
		return ""
	}
	return strconv.FormatFloat(*score, 'f', -1, 64)
}

func parseSemanticMinScore(value string) (*float64, error) {
	score, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil, fmt.Errorf("error at parse SEMANTIC_MIN_SCORE %q: %w", value, err)
	}
	return &score, nil
}

// NewAccountDefaultPage は、新しく作ったアカウントが最初に開く画面（記録ビュー。ADR-0423）。
// 上のデフォルト値（DEFAULT_PAGE = rykv）は変えない ―― デフォルト値は「端末ごとの設定がまだ無い」ときにも使われるので、
// 変えると今いる利用者が新しい端末で開いたときにも記録ビューへ切り替わる。新しいアカウントに限るため、
// アカウントを作るハンドラ（handle_add_account.go）だけがこの値で上書きする
const NewAccountDefaultPage = "simple_record_view"

var ignoreDeviceNameConfigKey = []string{
	"RYUU_JSON_DATA",
	"TAG_STRUCT",
	"REP_STRUCT",
	"REP_TYPE_STRUCT",
	"DEVICE_STRUCT",
	"MI_BOARD_STRUCT",
	"KFTL_TEMPLATE_STRUCT",
	"DNOTE_JSON_DATA",
	"DASHBOARD_JSON_DATA",
	"PLAYING_TIMEIS_JSON_DATA",
	"SAVED_FIND_QUERY_JSON_DATA",
	"SEMANTIC_MIN_SCORE",
}

func (a *applicationConfigDAOSQLite3Impl) GetAllApplicationConfigs(ctx context.Context) ([]*ApplicationConfig, error) {
	a.m.RLock()
	defer a.m.RUnlock()
	sql := `
SELECT 
  /* USER_ID */
  USER_ID AS USER_ID,
  /* DEVICE */ 
  DEVICE AS DEVICE,
  /* USE_DARK_THEME */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'USE_DARK_THEME'
  ) AS USE_DARK_THEME,
  /* GOOGLE_MAP_API_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'GOOGLE_MAP_API_KEY'
  ) AS GOOGLE_MAP_API_KEY,
  /* RYKV_IMAGE_LIST_COLUMN_NUMBER */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_IMAGE_LIST_COLUMN_NUMBER'
  ) AS RYKV_IMAGE_LIST_COLUMN_NUMBER,
  /* RYKV_HOT_RELOAD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_HOT_RELOAD'
  ) AS RYKV_HOT_RELOAD,
  /* MI_DEFAULT_BOARD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'MI_DEFAULT_BOARD'
  ) AS MI_DEFAULT_BOARD,
  /* RYKV_DEFAULT_PERIOD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_DEFAULT_PERIOD'
  ) AS RYKV_DEFAULT_PERIOD,
  /* MI_DEFAULT_PERIOD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'MI_DEFAULT_PERIOD'
  ) AS MI_DEFAULT_PERIOD,
  /* IS_SHOW_SHARE_FOOTER */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'IS_SHOW_SHARE_FOOTER'
  ) AS IS_SHOW_SHARE_FOOTER,
  /* DEFAULT_PAGE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'DEFAULT_PAGE'
  ) AS DEFAULT_PAGE,
  /* SHOW_TAGS_IN_LIST */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'SHOW_TAGS_IN_LIST'
  ) AS SHOW_TAGS_IN_LIST,
  /* SHOW_TUTORIAL_ON_STARTUP */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'SHOW_TUTORIAL_ON_STARTUP'
  ) AS SHOW_TUTORIAL_ON_STARTUP,
  /* RYUU_JSON_DATA */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'RYUU_JSON_DATA'
  ) AS RYUU_JSON_DATA,
  /* TAG_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'TAG_STRUCT'
  ) AS TAG_STRUCT,
  /* REP_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'REP_STRUCT'
  ) AS REP_STRUCT,
  /* REP_TYPE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'REP_TYPE_STRUCT'
  ) AS REP_TYPE_STRUCT,
  /* DEVICE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DEVICE_STRUCT'
  ) AS DEVICE_STRUCT,
  /* MI_BOARD_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'MI_BOARD_STRUCT'
  ) AS MI_BOARD_STRUCT,
  /* KFTL_TEMPLATE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'KFTL_TEMPLATE_STRUCT'
  ) AS KFTL_TEMPLATE_STRUCT,
  /* DNOTE_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DNOTE_JSON_DATA'
  ) AS DNOTE_JSON_DATA,
  /* DASHBOARD_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DASHBOARD_JSON_DATA'
  ) AS DASHBOARD_JSON_DATA,
  /* PLAYING_TIMEIS_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'PLAYING_TIMEIS_JSON_DATA'
  ) AS PLAYING_TIMEIS_JSON_DATA,
  /* SAVED_FIND_QUERY_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'SAVED_FIND_QUERY_JSON_DATA'
  ) AS SAVED_FIND_QUERY_JSON_DATA,
  /* SEMANTIC_MIN_SCORE */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'SEMANTIC_MIN_SCORE'
  ) AS SEMANTIC_MIN_SCORE
FROM APPLICATION_CONFIG AS GROUPED_APPLICATION_CONFIG
GROUP BY USER_ID, DEVICE
`

	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all application configs sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	rows, err := stmt.QueryContext(ctx,
		applicationConfigDefaultValue["USE_DARK_THEME"],
		applicationConfigDefaultValue["GOOGLE_MAP_API_KEY"],
		applicationConfigDefaultValue["RYKV_IMAGE_LIST_COLUMN_NUMBER"],
		applicationConfigDefaultValue["RYKV_HOT_RELOAD"],
		applicationConfigDefaultValue["MI_DEFAULT_BOARD"],
		applicationConfigDefaultValue["RYKV_DEFAULT_PERIOD"],
		applicationConfigDefaultValue["MI_DEFAULT_PERIOD"],
		applicationConfigDefaultValue["IS_SHOW_SHARE_FOOTER"],
		applicationConfigDefaultValue["DEFAULT_PAGE"],
		applicationConfigDefaultValue["SHOW_TAGS_IN_LIST"],
		applicationConfigDefaultValue["SHOW_TUTORIAL_ON_STARTUP"],
		applicationConfigDefaultValue["RYUU_JSON_DATA"],
		applicationConfigDefaultValue["TAG_STRUCT"],
		applicationConfigDefaultValue["REP_STRUCT"],
		applicationConfigDefaultValue["REP_TYPE_STRUCT"],
		applicationConfigDefaultValue["DEVICE_STRUCT"],
		applicationConfigDefaultValue["MI_BOARD_STRUCT"],
		applicationConfigDefaultValue["KFTL_TEMPLATE_STRUCT"],
		applicationConfigDefaultValue["DNOTE_JSON_DATA"],
		applicationConfigDefaultValue["DASHBOARD_JSON_DATA"],
		applicationConfigDefaultValue["PLAYING_TIMEIS_JSON_DATA"],
		applicationConfigDefaultValue["SAVED_FIND_QUERY_JSON_DATA"],
		applicationConfigDefaultValue["SEMANTIC_MIN_SCORE"],
	)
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

	applicationConfigs := []*ApplicationConfig{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			applicationConfig := &ApplicationConfig{}
			ryuuJSONData := ""
			tagStrcut := ""
			repStruct := ""
			repTypeStruct := ""
			deviceStruct := ""
			miBoardStruct := ""
			kftlTemplateStruct := ""
			dnoteJsonData := ""
			dashboardJsonData := ""
			playingTimeisJsonData := ""
			savedFindQueryJsonData := ""
			semanticMinScore := ""

			err = rows.Scan(
				&applicationConfig.UserID,
				&applicationConfig.Device,
				&applicationConfig.UseDarkTheme,
				&applicationConfig.GoogleMapAPIKey,
				&applicationConfig.RykvImageListColumnNumber,
				&applicationConfig.RykvHotReload,
				&applicationConfig.MiDefaultBoard,
				&applicationConfig.RykvDefaultPeriod,
				&applicationConfig.MiDefaultPeriod,
				&applicationConfig.IsShowShareFooter,
				&applicationConfig.DefaultPage,
				&applicationConfig.ShowTagsInList,
				&applicationConfig.ShowTutorialOnStartup,
				&ryuuJSONData,
				&tagStrcut,
				&repStruct,
				&repTypeStruct,
				&deviceStruct,
				&miBoardStruct,
				&kftlTemplateStruct,
				&dnoteJsonData,
				&dashboardJsonData,
				&playingTimeisJsonData,
				&savedFindQueryJsonData,
				&semanticMinScore,
			)
			if err != nil {
				return nil, err
			}

			if ryuuJSONData != "" {
				r := json.RawMessage(ryuuJSONData)
				applicationConfig.RyuuJSONData = &r
			}
			if tagStrcut != "" {
				t := json.RawMessage(tagStrcut)
				applicationConfig.TagStruct = &t
			}
			if repStruct != "" {
				r := json.RawMessage(repStruct)
				applicationConfig.RepStruct = &r
			}
			if repTypeStruct != "" {
				r := json.RawMessage(repTypeStruct)
				applicationConfig.RepTypeStruct = &r
			}
			if deviceStruct != "" {
				d := json.RawMessage(deviceStruct)
				applicationConfig.DeviceStruct = &d
			}
			if miBoardStruct != "" {
				m := json.RawMessage(miBoardStruct)
				applicationConfig.MiBoardStruct = &m
			}
			if kftlTemplateStruct != "" {
				k := json.RawMessage(kftlTemplateStruct)
				applicationConfig.KFTLTemplate = &k
			}
			if dnoteJsonData != "" {
				d := json.RawMessage(dnoteJsonData)
				applicationConfig.DnoteJSONData = &d
			}
			if dashboardJsonData != "" {
				d := json.RawMessage(dashboardJsonData)
				applicationConfig.DashboardJSONData = &d
			}
			if playingTimeisJsonData != "" {
				p := json.RawMessage(playingTimeisJsonData)
				applicationConfig.PlayingTimeIsJSONData = &p
			}
			if savedFindQueryJsonData != "" {
				s := json.RawMessage(savedFindQueryJsonData)
				applicationConfig.SavedFindQueryJSONData = &s
			}
			if semanticMinScore != "" {
				applicationConfig.SemanticMinScore, err = parseSemanticMinScore(semanticMinScore)
				if err != nil {
					return nil, err
				}
			}

			applicationConfigs = append(applicationConfigs, applicationConfig)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return applicationConfigs, nil
}

func (a *applicationConfigDAOSQLite3Impl) GetApplicationConfig(ctx context.Context, userID string, device string) (*ApplicationConfig, error) {
	a.m.RLock()
	defer a.m.RUnlock()
	sql := `
SELECT 
  /* USER_ID */
  USER_ID AS USER_ID,
  /* DEVICE */ 
  DEVICE AS DEVICE,
  /* USE_DARK_THEME */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'USE_DARK_THEME'
  ) AS USE_DARK_THEME,
  /* GOOGLE_MAP_API_KEY */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'GOOGLE_MAP_API_KEY'
  ) AS GOOGLE_MAP_API_KEY,
  /* RYKV_IMAGE_LIST_COLUMN_NUMBER */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_IMAGE_LIST_COLUMN_NUMBER'
  ) AS RYKV_IMAGE_LIST_COLUMN_NUMBER,
  /* RYKV_HOT_RELOAD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_HOT_RELOAD'
  ) AS RYKV_HOT_RELOAD,
  /* MI_DEFAULT_BOARD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'MI_DEFAULT_BOARD'
  ) AS MI_DEFAULT_BOARD,
  /* RYKV_DEFAULT_PERIOD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'RYKV_DEFAULT_PERIOD'
  ) AS RYKV_DEFAULT_PERIOD,
  /* MI_DEFAULT_PERIOD */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'MI_DEFAULT_PERIOD'
  ) AS MI_DEFAULT_PERIOD,
  /* IS_SHOW_SHARE_FOOTER */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'IS_SHOW_SHARE_FOOTER'
  ) AS IS_SHOW_SHARE_FOOTER,
  /* DEFAULT_PAGE */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'DEFAULT_PAGE'
  ) AS DEFAULT_PAGE,
  /* SHOW_TAGS_IN_LIST */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'SHOW_TAGS_IN_LIST'
  ) AS SHOW_TAGS_IN_LIST,
  /* SHOW_TUTORIAL_ON_STARTUP */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = GROUPED_APPLICATION_CONFIG.DEVICE
	AND KEY = 'SHOW_TUTORIAL_ON_STARTUP'
  ) AS SHOW_TUTORIAL_ON_STARTUP,
  /* RYUU_JSON_DATA */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'RYUU_JSON_DATA'
  ) AS RYUU_JSON_DATA,
  /* TAG_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'TAG_STRUCT'
  ) AS TAG_STRUCT,
  /* REP_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'REP_STRUCT'
  ) AS REP_STRUCT,
  /* REP_TYPE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'REP_TYPE_STRUCT'
  ) AS REP_TYPE_STRUCT,
  /* DEVICE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DEVICE_STRUCT'
  ) AS DEVICE_STRUCT,
  /* MI_BOARD_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'MI_BOARD_STRUCT'
  ) AS MI_BOARD_STRUCT,
  /* KFTL_TEMPLATE_STRUCT */ (
    SELECT 
	  CASE 
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1 
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'KFTL_TEMPLATE_STRUCT'
  ) AS KFTL_TEMPLATE_STRUCT,
  /* DNOTE_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DNOTE_JSON_DATA'
  ) AS DNOTE_JSON_DATA,
  /* DASHBOARD_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'DASHBOARD_JSON_DATA'
  ) AS DASHBOARD_JSON_DATA,
  /* PLAYING_TIMEIS_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'PLAYING_TIMEIS_JSON_DATA'
  ) AS PLAYING_TIMEIS_JSON_DATA,
  /* SAVED_FIND_QUERY_JSON_DATA */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'SAVED_FIND_QUERY_JSON_DATA'
  ) AS SAVED_FIND_QUERY_JSON_DATA,
  /* SEMANTIC_MIN_SCORE */ (
    SELECT
	  CASE
	    WHEN VALUE IS NOT NULL AND COUNT(VALUE) = 1
		THEN VALUE
		ELSE ?
	  END
	FROM APPLICATION_CONFIG
	WHERE USER_ID = GROUPED_APPLICATION_CONFIG.USER_ID
	AND DEVICE = 'ALL'
	AND KEY = 'SEMANTIC_MIN_SCORE'
  ) AS SEMANTIC_MIN_SCORE
FROM APPLICATION_CONFIG AS GROUPED_APPLICATION_CONFIG
GROUP BY USER_ID, DEVICE
HAVING USER_ID = ? AND DEVICE = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get application config sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		applicationConfigDefaultValue["USE_DARK_THEME"],
		applicationConfigDefaultValue["GOOGLE_MAP_API_KEY"],
		applicationConfigDefaultValue["RYKV_IMAGE_LIST_COLUMN_NUMBER"],
		applicationConfigDefaultValue["RYKV_HOT_RELOAD"],
		applicationConfigDefaultValue["MI_DEFAULT_BOARD"],
		applicationConfigDefaultValue["RYKV_DEFAULT_PERIOD"],
		applicationConfigDefaultValue["MI_DEFAULT_PERIOD"],
		applicationConfigDefaultValue["IS_SHOW_SHARE_FOOTER"],
		applicationConfigDefaultValue["DEFAULT_PAGE"],
		applicationConfigDefaultValue["SHOW_TAGS_IN_LIST"],
		applicationConfigDefaultValue["SHOW_TUTORIAL_ON_STARTUP"],
		applicationConfigDefaultValue["RYUU_JSON_DATA"],
		applicationConfigDefaultValue["TAG_STRUCT"],
		applicationConfigDefaultValue["REP_STRUCT"],
		applicationConfigDefaultValue["REP_TYPE_STRUCT"],
		applicationConfigDefaultValue["DEVICE_STRUCT"],
		applicationConfigDefaultValue["MI_BOARD_STRUCT"],
		applicationConfigDefaultValue["KFTL_TEMPLATE_STRUCT"],
		applicationConfigDefaultValue["DNOTE_JSON_DATA"],
		applicationConfigDefaultValue["DASHBOARD_JSON_DATA"],
		applicationConfigDefaultValue["PLAYING_TIMEIS_JSON_DATA"],
		applicationConfigDefaultValue["SAVED_FIND_QUERY_JSON_DATA"],
		applicationConfigDefaultValue["SEMANTIC_MIN_SCORE"],

		userID,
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

	applicationConfigs := []*ApplicationConfig{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			applicationConfig := &ApplicationConfig{}
			ryuuJSONData := ""
			tagStrcut := ""
			repStruct := ""
			repTypeStruct := ""
			deviceStruct := ""
			miBoardStruct := ""
			kftlTemplateStruct := ""
			dnoteJsonData := ""
			dashboardJsonData := ""
			playingTimeisJsonData := ""
			savedFindQueryJsonData := ""
			semanticMinScore := ""

			err = rows.Scan(
				&applicationConfig.UserID,
				&applicationConfig.Device,
				&applicationConfig.UseDarkTheme,
				&applicationConfig.GoogleMapAPIKey,
				&applicationConfig.RykvImageListColumnNumber,
				&applicationConfig.RykvHotReload,
				&applicationConfig.MiDefaultBoard,
				&applicationConfig.RykvDefaultPeriod,
				&applicationConfig.MiDefaultPeriod,
				&applicationConfig.IsShowShareFooter,
				&applicationConfig.DefaultPage,
				&applicationConfig.ShowTagsInList,
				&applicationConfig.ShowTutorialOnStartup,
				&ryuuJSONData,
				&tagStrcut,
				&repStruct,
				&repTypeStruct,
				&deviceStruct,
				&miBoardStruct,
				&kftlTemplateStruct,
				&dnoteJsonData,
				&dashboardJsonData,
				&playingTimeisJsonData,
				&savedFindQueryJsonData,
				&semanticMinScore,
			)

			if ryuuJSONData != "" {
				r := json.RawMessage(ryuuJSONData)
				applicationConfig.RyuuJSONData = &r
			}
			if tagStrcut != "" {
				t := json.RawMessage(tagStrcut)
				applicationConfig.TagStruct = &t
			}
			if repStruct != "" {
				r := json.RawMessage(repStruct)
				applicationConfig.RepStruct = &r
			}
			if repTypeStruct != "" {
				r := json.RawMessage(repTypeStruct)
				applicationConfig.RepTypeStruct = &r
			}
			if deviceStruct != "" {
				d := json.RawMessage(deviceStruct)
				applicationConfig.DeviceStruct = &d
			}
			if miBoardStruct != "" {
				m := json.RawMessage(miBoardStruct)
				applicationConfig.MiBoardStruct = &m
			}
			if kftlTemplateStruct != "" {
				k := json.RawMessage(kftlTemplateStruct)
				applicationConfig.KFTLTemplate = &k
			}
			if dnoteJsonData != "" {
				d := json.RawMessage(dnoteJsonData)
				applicationConfig.DnoteJSONData = &d
			}
			if dashboardJsonData != "" {
				d := json.RawMessage(dashboardJsonData)
				applicationConfig.DashboardJSONData = &d
			}
			if playingTimeisJsonData != "" {
				p := json.RawMessage(playingTimeisJsonData)
				applicationConfig.PlayingTimeIsJSONData = &p
			}
			if savedFindQueryJsonData != "" {
				s := json.RawMessage(savedFindQueryJsonData)
				applicationConfig.SavedFindQueryJSONData = &s
			}
			if semanticMinScore != "" {
				applicationConfig.SemanticMinScore, err = parseSemanticMinScore(semanticMinScore)
				if err != nil {
					return nil, err
				}
			}

			applicationConfigs = append(applicationConfigs, applicationConfig)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(applicationConfigs) == 0 {
		// なかったらデフォ値を返す。
		application_config := &ApplicationConfig{
			UserID:                    userID,
			Device:                    device,
			UseDarkTheme:              (applicationConfigDefaultValue["USE_DARK_THEME"]).(bool),
			GoogleMapAPIKey:           (applicationConfigDefaultValue["GOOGLE_MAP_API_KEY"]).(string),
			RykvImageListColumnNumber: (applicationConfigDefaultValue["RYKV_IMAGE_LIST_COLUMN_NUMBER"]).(json.Number),
			RykvHotReload:             (applicationConfigDefaultValue["RYKV_HOT_RELOAD"]).(bool),
			MiDefaultBoard:            (applicationConfigDefaultValue["MI_DEFAULT_BOARD"]).(string),
			RykvDefaultPeriod:         (applicationConfigDefaultValue["RYKV_DEFAULT_PERIOD"]).(json.Number),
			MiDefaultPeriod:           (applicationConfigDefaultValue["MI_DEFAULT_PERIOD"]).(json.Number),
			IsShowShareFooter:         (applicationConfigDefaultValue["IS_SHOW_SHARE_FOOTER"]).(bool),
			DefaultPage:               (applicationConfigDefaultValue["DEFAULT_PAGE"]).(string),
			ShowTagsInList:            (applicationConfigDefaultValue["SHOW_TAGS_IN_LIST"]).(bool),
			ShowTutorialOnStartup:     (applicationConfigDefaultValue["SHOW_TUTORIAL_ON_STARTUP"]).(bool),
			RyuuJSONData:              (applicationConfigDefaultValue["RYUU_JSON_DATA"]).(*json.RawMessage),
			TagStruct:                 (applicationConfigDefaultValue["TAG_STRUCT"]).(*json.RawMessage),
			RepStruct:                 (applicationConfigDefaultValue["REP_STRUCT"]).(*json.RawMessage),
			RepTypeStruct:             (applicationConfigDefaultValue["REP_TYPE_STRUCT"]).(*json.RawMessage),
			DeviceStruct:              (applicationConfigDefaultValue["DEVICE_STRUCT"]).(*json.RawMessage),
			MiBoardStruct:             (applicationConfigDefaultValue["MI_BOARD_STRUCT"]).(*json.RawMessage),
			KFTLTemplate:              (applicationConfigDefaultValue["KFTL_TEMPLATE_STRUCT"]).(*json.RawMessage),
			DnoteJSONData:             (applicationConfigDefaultValue["DNOTE_JSON_DATA"]).(*json.RawMessage),
			DashboardJSONData:         (applicationConfigDefaultValue["DASHBOARD_JSON_DATA"]).(*json.RawMessage),
			PlayingTimeIsJSONData:     (applicationConfigDefaultValue["PLAYING_TIMEIS_JSON_DATA"]).(*json.RawMessage),
			SavedFindQueryJSONData:    (applicationConfigDefaultValue["SAVED_FIND_QUERY_JSON_DATA"]).(*json.RawMessage),
		}
		return application_config, nil
	} else if len(applicationConfigs) == 1 {
		return applicationConfigs[0], nil
	}
	return nil, fmt.Errorf("複数のアプリケーションコンフィグが見つかりました。: %w", err)
}

func (a *applicationConfigDAOSQLite3Impl) AddApplicationConfig(ctx context.Context, applicationConfig *ApplicationConfig) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
INSERT INTO APPLICATION_CONFIG (
  USER_ID,
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?,
  ?
)
`

	tx, err := a.db.BeginTx(ctx, nil)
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

	insertStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add application config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	insertValuesMap := map[string]any{
		"USE_DARK_THEME":                applicationConfig.UseDarkTheme,
		"GOOGLE_MAP_API_KEY":            applicationConfig.GoogleMapAPIKey,
		"RYKV_IMAGE_LIST_COLUMN_NUMBER": applicationConfig.RykvImageListColumnNumber,
		"RYKV_HOT_RELOAD":               applicationConfig.RykvHotReload,
		"MI_DEFAULT_BOARD":              applicationConfig.MiDefaultBoard,
		"RYKV_DEFAULT_PERIOD":           applicationConfig.RykvDefaultPeriod,
		"MI_DEFAULT_PERIOD":             applicationConfig.MiDefaultPeriod,
		"IS_SHOW_SHARE_FOOTER":          applicationConfig.IsShowShareFooter,
		"DEFAULT_PAGE":                  applicationConfig.DefaultPage,
		"SHOW_TAGS_IN_LIST":             applicationConfig.ShowTagsInList,
		"SHOW_TUTORIAL_ON_STARTUP":      applicationConfig.ShowTutorialOnStartup,
		"RYUU_JSON_DATA":                applicationConfig.RyuuJSONData,
		"TAG_STRUCT":                    applicationConfig.TagStruct,
		"REP_STRUCT":                    applicationConfig.RepStruct,
		"REP_TYPE_STRUCT":               applicationConfig.RepTypeStruct,
		"DEVICE_STRUCT":                 applicationConfig.DeviceStruct,
		"MI_BOARD_STRUCT":               applicationConfig.MiBoardStruct,
		"KFTL_TEMPLATE_STRUCT":          applicationConfig.KFTLTemplate,
		"DNOTE_JSON_DATA":               applicationConfig.DnoteJSONData,
		"DASHBOARD_JSON_DATA":           applicationConfig.DashboardJSONData,
		"PLAYING_TIMEIS_JSON_DATA":      applicationConfig.PlayingTimeIsJSONData,
		"SAVED_FIND_QUERY_JSON_DATA":    applicationConfig.SavedFindQueryJSONData,
		"SEMANTIC_MIN_SCORE":            formatSemanticMinScore(applicationConfig.SemanticMinScore),
	}
	for key, value := range insertValuesMap {
		gkill_log.LogSQL(ctx, sql)
		device := applicationConfig.Device
		isIgnoreDeviceNameKey := false
		for _, ignoreDeviceNameKey := range ignoreDeviceNameConfigKey {
			if key == ignoreDeviceNameKey {
				isIgnoreDeviceNameKey = true
				break
			}
		}
		if isIgnoreDeviceNameKey {
			device = "ALL"
		}
		queryArgs := []any{
			applicationConfig.UserID,
			device,
			key,
			value,
		}
		queryArgsForLog := []any{
			applicationConfig.UserID,
			device,
			key,
			sqlite3impl.MaskSensitiveValueForLog(key, value),
		}
		gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
		_, err = insertStmt.ExecContext(ctx, queryArgs...)
		if err != nil {
			err = fmt.Errorf("error at add application config sql: %w", err)
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}
	}

	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (a *applicationConfigDAOSQLite3Impl) AddDefaultApplicationConfig(ctx context.Context, userID string, device string) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
INSERT INTO APPLICATION_CONFIG (
  USER_ID,
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?,
  ?
)
`

	tx, err := a.db.BeginTx(ctx, nil)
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

	insertStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add application config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	insertValuesMap := map[string]any{
		"USE_DARK_THEME":                applicationConfigDefaultValue["USE_DARK_THEME"],
		"GOOGLE_MAP_API_KEY":            applicationConfigDefaultValue["GOOGLE_MAP_API_KEY"],
		"RYKV_IMAGE_LIST_COLUMN_NUMBER": applicationConfigDefaultValue["RYKV_IMAGE_LIST_COLUMN_NUMBER"],
		"RYKV_HOT_RELOAD":               applicationConfigDefaultValue["RYKV_HOT_RELOAD"],
		"RYKV_DEFAULT_PERIOD":           applicationConfigDefaultValue["RYKV_DEFAULT_PERIOD"],
		"MI_DEFAULT_BOARD":              applicationConfigDefaultValue["MI_DEFAULT_BOARD"],
		"MI_DEFAULT_PERIOD":             applicationConfigDefaultValue["MI_DEFAULT_PERIOD"],
		"IS_SHOW_SHARE_FOOTER":          applicationConfigDefaultValue["IS_SHOW_SHARE_FOOTER"],
		"DEFAULT_PAGE":                  applicationConfigDefaultValue["DEFAULT_PAGE"],
		"SHOW_TAGS_IN_LIST":             applicationConfigDefaultValue["SHOW_TAGS_IN_LIST"],
		"SHOW_TUTORIAL_ON_STARTUP":      applicationConfigDefaultValue["SHOW_TUTORIAL_ON_STARTUP"],
		"RYUU_JSON_DATA":                applicationConfigDefaultValue["RYUU_JSON_DATA"],
		"TAG_STRUCT":                    applicationConfigDefaultValue["TAG_STRUCT"],
		"REP_STRUCT":                    applicationConfigDefaultValue["REP_STRUCT"],
		"REP_TYPE_STRUCT":               applicationConfigDefaultValue["REP_TYPE_STRUCT"],
		"DEVICE_STRUCT":                 applicationConfigDefaultValue["DEVICE_STRUCT"],
		"MI_BOARD_STRUCT":               applicationConfigDefaultValue["MI_BOARD_STRUCT"],
		"KFTL_TEMPLATE_STRUCT":          applicationConfigDefaultValue["KFTL_TEMPLATE_STRUCT"],
		"DNOTE_JSON_DATA":               applicationConfigDefaultValue["DNOTE_JSON_DATA"],
		"DASHBOARD_JSON_DATA":           applicationConfigDefaultValue["DASHBOARD_JSON_DATA"],
		"PLAYING_TIMEIS_JSON_DATA":      applicationConfigDefaultValue["PLAYING_TIMEIS_JSON_DATA"],
		"SAVED_FIND_QUERY_JSON_DATA":    applicationConfigDefaultValue["SAVED_FIND_QUERY_JSON_DATA"],
		"SEMANTIC_MIN_SCORE":            applicationConfigDefaultValue["SEMANTIC_MIN_SCORE"],
	}
	for key, value := range insertValuesMap {
		gkill_log.LogSQL(ctx, sql)
		isIgnoreDeviceNameKey := false
		for _, ignoreDeviceNameKey := range ignoreDeviceNameConfigKey {
			if key == ignoreDeviceNameKey {
				isIgnoreDeviceNameKey = true
				break
			}
		}
		if isIgnoreDeviceNameKey {
			device = "ALL"
		}
		queryArgs := []any{
			userID,
			device,
			key,
			value,
		}
		gkill_log.LogSQLQuery(ctx, sql, queryArgs)
		_, err = insertStmt.ExecContext(ctx, queryArgs...)
		if err != nil {
			err = fmt.Errorf("error at add application config sql: %w", err)
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}
	}

	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (a *applicationConfigDAOSQLite3Impl) UpdateApplicationConfig(ctx context.Context, applicationConfig *ApplicationConfig) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
UPDATE APPLICATION_CONFIG SET
VALUE = ?
WHERE USER_ID = ?
AND DEVICE = ?
AND KEY = ?
`
	checkExistSQL := `
SELECT COUNT(*)
FROM APPLICATION_CONFIG
WHERE USER_ID = ?
AND DEVICE = ?
AND KEY = ?
`
	insertSQL := `
INSERT INTO APPLICATION_CONFIG (
  USER_ID,
  DEVICE,
  KEY,
  VALUE
) VALUES (
  ?,
  ?,
  ?,
  ?
)
`

	tx, err := a.db.BeginTx(ctx, nil)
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

	updateValuesMap := map[string]any{
		"USE_DARK_THEME":                applicationConfig.UseDarkTheme,
		"GOOGLE_MAP_API_KEY":            applicationConfig.GoogleMapAPIKey,
		"RYKV_IMAGE_LIST_COLUMN_NUMBER": applicationConfig.RykvImageListColumnNumber,
		"RYKV_HOT_RELOAD":               applicationConfig.RykvHotReload,
		"MI_DEFAULT_BOARD":              applicationConfig.MiDefaultBoard,
		"RYKV_DEFAULT_PERIOD":           applicationConfig.RykvDefaultPeriod,
		"MI_DEFAULT_PERIOD":             applicationConfig.MiDefaultPeriod,
		"IS_SHOW_SHARE_FOOTER":          applicationConfig.IsShowShareFooter,
		"DEFAULT_PAGE":                  applicationConfig.DefaultPage,
		"SHOW_TAGS_IN_LIST":             applicationConfig.ShowTagsInList,
		"SHOW_TUTORIAL_ON_STARTUP":      applicationConfig.ShowTutorialOnStartup,
		"RYUU_JSON_DATA":                applicationConfig.RyuuJSONData,
		"TAG_STRUCT":                    applicationConfig.TagStruct,
		"REP_STRUCT":                    applicationConfig.RepStruct,
		"REP_TYPE_STRUCT":               applicationConfig.RepTypeStruct,
		"DEVICE_STRUCT":                 applicationConfig.DeviceStruct,
		"MI_BOARD_STRUCT":               applicationConfig.MiBoardStruct,
		"KFTL_TEMPLATE_STRUCT":          applicationConfig.KFTLTemplate,
		"DNOTE_JSON_DATA":               applicationConfig.DnoteJSONData,
		"DASHBOARD_JSON_DATA":           applicationConfig.DashboardJSONData,
		"PLAYING_TIMEIS_JSON_DATA":      applicationConfig.PlayingTimeIsJSONData,
		"SAVED_FIND_QUERY_JSON_DATA":    applicationConfig.SavedFindQueryJSONData,
		"SEMANTIC_MIN_SCORE":            formatSemanticMinScore(applicationConfig.SemanticMinScore),
	}

	checkExistStmt, err := tx.PrepareContext(ctx, checkExistSQL)
	if err != nil {
		err = fmt.Errorf("error at pre get application config sql: %w", err)
		return false, err
	}
	defer func() {
		err := checkExistStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	insertStmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add application config sql: %w", err)
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	updateStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	defer func() {
		err := updateStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	// レコード自体が存在しなかったらいれる
	for key, value := range updateValuesMap {
		gkill_log.LogSQL(ctx, sql)

		device := applicationConfig.Device
		isIgnoreDeviceNameKey := false
		for _, ignoreDeviceNameKey := range ignoreDeviceNameConfigKey {
			if key == ignoreDeviceNameKey {
				isIgnoreDeviceNameKey = true
				break
			}
		}
		if isIgnoreDeviceNameKey {
			device = "ALL"
		}
		queryArgs := []any{
			applicationConfig.UserID,
			device,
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
			device := applicationConfig.Device
			isIgnoreDeviceNameKey := false
			for _, ignoreDeviceNameKey := range ignoreDeviceNameConfigKey {
				if key == ignoreDeviceNameKey {
					isIgnoreDeviceNameKey = true
					break
				}
			}
			if isIgnoreDeviceNameKey {
				device = "ALL"
			}
			queryArgs := []any{
				applicationConfig.UserID,
				device,
				key,
				value,
			}
			queryArgsForLog := []any{
				applicationConfig.UserID,
				device,
				key,
				sqlite3impl.MaskSensitiveValueForLog(key, value),
			}
			gkill_log.LogSQLQuery(ctx, insertSQL, queryArgsForLog)
			_, err = insertStmt.ExecContext(ctx, queryArgs...)

			if err != nil {
				err = fmt.Errorf("error at add application config sql: %w", err)
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
		}
	}

	// 更新する
	for key, value := range updateValuesMap {
		gkill_log.LogSQL(ctx, sql)
		device := applicationConfig.Device
		isIgnoreDeviceNameKey := false
		for _, ignoreDeviceNameKey := range ignoreDeviceNameConfigKey {
			if key == ignoreDeviceNameKey {
				isIgnoreDeviceNameKey = true
				break
			}
		}
		if isIgnoreDeviceNameKey {
			device = "ALL"
		}
		queryArgs := []any{
			value,
			applicationConfig.UserID,
			device,
			key,
		}
		queryArgsForLog := []any{
			sqlite3impl.MaskSensitiveValueForLog(key, value),
			applicationConfig.UserID,
			device,
			key,
		}
		gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
		_, err = updateStmt.ExecContext(ctx, queryArgs...)
		if err != nil {
			err = fmt.Errorf("error at query :%w", err)
			return false, err
		}
	}

	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit: %w", err)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (a *applicationConfigDAOSQLite3Impl) DeleteApplicationConfig(ctx context.Context, userID string, device string) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
DELETE FROM APPLICATION_CONFIG 
WHERE USER_ID = ? AND DEVICE = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete application config sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		userID,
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

func (a *applicationConfigDAOSQLite3Impl) Close(ctx context.Context) error {
	a.m.Lock()
	defer a.m.Unlock()
	return a.db.Close()
}

func checkAndResolveDataSchemaApplicationConfigDAO(ctx context.Context, db *sql.DB) (isOld bool, oldVerDAO ApplicationConfigDAO, err error) {
	schemaVersionKey := "SCHEMA_VERSION_APPLICATION_CONFIG"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_APPLICATION_CONFIG_DAO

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
