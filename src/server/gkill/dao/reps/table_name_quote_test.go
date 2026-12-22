package reps

// table_name_quote_test.go は、キャッシュ rep の表名（"<利用者ID>_KMEMO" のように利用者 ID を含む）を
// SQL へ埋めるときに必ず引用していることを確かめる。
//
// 利用者 ID には `-`・空白・`.`・日本語が入りうる（Windows インストーラーのクイックインストールは
// Windows のユーザー名をそのまま利用者 ID にする）。表名を引用せずに埋めると SQL の構文エラーになり、
// 認証ミドルウェアの GetRepositories が「error at new cached mi rep: error at get board names sql:
// SQL logic error: near "-": syntax error」で失敗して、その利用者の全 API が ERR000018（500）になった。
// 同じ形が GenerateFindSQLCommon の「最新のレコード判定」（相関サブクエリ）へ引用していない表名を渡す9型にもあり、
// こちらは構築は通って検索（最新版だけを引くデフォルトの検索）のたびに失敗していた。
//
// 守り方は2つ。
//   - 実行: 引用が要る利用者 ID で全キャッシュ rep を作り、再構築・検索・1件取得・履歴・ボード名などを実行する。
//   - ソーススキャン: 表名を入れる変数（tableName / tableNameAlias）へは文字列リテラルか sqlite3impl.QuoteIdent(...) しか
//     入れない。fmt.Sprintf / fmt.Fprintf の引数へ dbName を引用せずに渡さない。

import (
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// userIDsThatNeedQuoting は、引用しないと SQL の識別子として正しく解釈されない利用者 ID（すべて合成値）。
// `"` は QuoteIdent が `""` へエスケープすることの確認（Windows のユーザー名には入らないが、add_user では作れる）。
var userIDsThatNeedQuoting = []string{
	"testuser-a",
	"testuser a",
	"testuser.a",
	"テストユーザーa",
	`testuser"a`,
}

// openCacheFileDBForQuoteTest は本番の CacheMemoryDB と同じく、ファイルの SQLite を WAL で開く。
// 全キャッシュ rep が1つの DB に表を並べる形も本番と同じにする（":memory:" は接続ごとに別の DB になる）。
func openCacheFileDBForQuoteTest(t *testing.T) *sql.DB {
	t.Helper()
	// SQLite がファイルを開いたままだと Windows で t.TempDir() の自動削除が失敗するので、自前で作って後片付けは best-effort にする
	dir, err := os.MkdirTemp("", "gkill_table_name_quote_test_*")
	if err != nil {
		t.Fatalf("os.MkdirTemp failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "cache.db"))+"?_pragma=busy_timeout(6000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// quoteProbe は1つの型のキャッシュ rep について、構築から読み取り関数の一覧までをまとめたもの。
// build は実 rep へ1件書いてからキャッシュ rep を作り、UpdateCache で作り直したものを返す（読み取りの対象は id）。
type quoteProbe struct {
	name  string
	build func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead)
}

// quoteTestRepo は全キャッシュ rep に共通する口のうち、ここで呼ぶもの。
type quoteTestRepo = interface {
	UpdateCache(context.Context) error
	GetLatestDataRepositoryAddress(context.Context, bool) ([]gkill_cache.LatestDataRepositoryAddress, error)
}

// buildCachedForQuote は実 rep へ書く → キャッシュ rep を作る → Close の登録、を型によらずまとめる。
func buildCachedForQuote[R any](t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string,
	base R, add func(R) error, construct func(ctx context.Context, base R, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (R, error)) R {
	t.Helper()
	if err := add(base); err != nil {
		t.Fatalf("実 rep への追加に失敗: %v", err)
	}
	repo, err := construct(ctx, base, cacheDB, m, dbName)
	if err != nil {
		t.Fatalf("キャッシュ rep の構築に失敗（表名 %q）: %v", dbName, err)
	}
	if closer, ok := any(repo).(interface{ Close(context.Context) error }); ok {
		t.Cleanup(func() { _ = closer.Close(ctx) })
	}
	return repo
}

func quoteProbes() []quoteProbe {
	return []quoteProbe{
		{"kmemo", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-kmemo"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempKmemoRepo(t),
				func(r KmemoRepository) error { return r.AddKmemoInfo(ctx, makeKmemo(id, "表名の引用")) },
				NewKmemoRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindKmemo", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindKmemo(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetKmemo", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetKmemo(ctx, id, nil)) }},
				metaRead{"GetKmemoHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetKmemoHistories(ctx, id)) }},
			)
		}},
		{"kc", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-kc"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempKCRepo(t),
				func(r KCRepository) error { return r.AddKCInfo(ctx, makeKC(id, "表名の引用", 1)) },
				NewKCRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindKC", func(ctx context.Context) ([]any, error) { return listAsAny(repo.FindKC(ctx, makeDefaultFindQuery())) }},
				metaRead{"GetKC", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetKC(ctx, id, nil)) }},
				metaRead{"GetKCHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetKCHistories(ctx, id)) }},
			)
		}},
		{"lantana", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-lantana"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempLantanaRepo(t),
				func(r LantanaRepository) error { return r.AddLantanaInfo(ctx, makeLantana(id, 5)) },
				NewLantanaRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindLantana", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindLantana(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetLantana", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetLantana(ctx, id, nil)) }},
				metaRead{"GetLantanaHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetLantanaHistories(ctx, id)) }},
			)
		}},
		{"nlog", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-nlog"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempNlogRepo(t),
				func(r NlogRepository) error {
					return r.AddNlogInfo(ctx, makeNlog(id, "表名の引用", "テスト店", 100))
				},
				NewNlogRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindNlog", func(ctx context.Context) ([]any, error) { return listAsAny(repo.FindNlog(ctx, makeDefaultFindQuery())) }},
				metaRead{"GetNlog", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetNlog(ctx, id, nil)) }},
				metaRead{"GetNlogHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetNlogHistories(ctx, id)) }},
			)
		}},
		{"timeis", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-timeis"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempTimeIsRepo(t),
				func(r TimeIsRepository) error { return r.AddTimeIsInfo(ctx, makeTimeIs(id, "表名の引用")) },
				NewTimeIsRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindTimeIs", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindTimeIs(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"FindLatestTimeIsOverlapping", func(ctx context.Context) ([]any, error) {
					return listAsAny(TimeIsRepositories{repo}.FindLatestTimeIsOverlapping(ctx, testTime(), testTime()))
				}},
				metaRead{"GetTimeIs", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetTimeIs(ctx, id, nil)) }},
				metaRead{"GetTimeIsHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTimeIsHistories(ctx, id)) }},
			)
		}},
		{"urlog", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-urlog"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempURLogRepo(t),
				func(r URLogRepository) error {
					return r.AddURLogInfo(ctx, makeURLog(id, "https://example.com/quote", "表名の引用"))
				},
				NewURLogRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindURLog", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindURLog(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetURLog", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetURLog(ctx, id, nil)) }},
				metaRead{"GetURLogHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetURLogHistories(ctx, id)) }},
			)
		}},
		{"mi", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-mi"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempMiRepo(t),
				func(r MiRepository) error { return r.AddMiInfo(ctx, makeMi(id, "表名の引用")) },
				NewMiRepositoryCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindMi", func(ctx context.Context) ([]any, error) { return listAsAny(repo.FindMi(ctx, makeDefaultFindQuery())) }},
				metaRead{"GetMi", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetMi(ctx, id, nil)) }},
				metaRead{"GetMiHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetMiHistories(ctx, id)) }},
				metaRead{"GetBoardNames", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetBoardNames(ctx)) }},
			)
		}},
		{"mirekyou", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-mirekyou"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempMiReKyouRepo(t),
				func(r MiReKyouRepository) error {
					return r.AddMiReKyouInfo(ctx, makeMiReKyou(id, "quote-mirekyou-target"))
				},
				func(ctx context.Context, base MiReKyouRepository, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (MiReKyouRepository, error) {
					return NewMiReKyouRepositoryCachedSQLite3Impl(ctx, base, nil, cacheDB, m, dbName)
				})
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindMiReKyou", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindMiReKyou(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetMiReKyou", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetMiReKyou(ctx, id, nil)) }},
				metaRead{"GetMiReKyouHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetMiReKyouHistories(ctx, id)) }},
				metaRead{"GetMiReKyousAllLatest", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetMiReKyousAllLatest(ctx)) }},
				metaRead{"GetBoardNames", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetBoardNames(ctx)) }},
			)
		}},
		{"rekyou", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-rekyou"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempReKyouRepo(t, nil),
				func(r ReKyouRepository) error { return r.AddReKyouInfo(ctx, makeReKyou(id, "quote-rekyou-target")) },
				func(ctx context.Context, base ReKyouRepository, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (ReKyouRepository, error) {
					return NewReKyouRepositoryCachedSQLite3Impl(ctx, base, nil, cacheDB, m, dbName)
				})
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindReKyou", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindReKyou(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetReKyou", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetReKyou(ctx, id, nil)) }},
				metaRead{"GetReKyouHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetReKyouHistories(ctx, id)) }},
				metaRead{"GetReKyousAllLatest", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetReKyousAllLatest(ctx)) }},
			)
		}},
		{"idf", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id = "quote-idf"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempIDFKyouRepo(t),
				func(r IDFKyouRepository) error {
					// キャッシュ実装は CONTENT_PATH が空の行を読み飛ばすので、保存先の絶対パスに見える値を入れておく。
					return r.AddIDFKyouInfo(ctx, IDFKyou{ID: id, TargetFile: "quote.txt", ContentPath: "/quote/quote.txt", DataType: "idf",
						RelatedTime: testTime(), CreateTime: testTime(), UpdateTime: testTime()})
				},
				NewIDFCachedRep)
			return repo, append(kyouMetaReads(repo, id),
				metaRead{"FindIDFKyou", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindIDFKyou(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"GetIDFKyou", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetIDFKyou(ctx, id, nil)) }},
				metaRead{"GetIDFKyouHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetIDFKyouHistories(ctx, id)) }},
				metaRead{"GetIDFKyouByTargetFile", func(ctx context.Context) ([]any, error) {
					return oneAsAny(repo.GetIDFKyouByTargetFile(ctx, "quote.txt"))
				}},
			)
		}},
		{"tag", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id, targetID, tagName = "quote-tag", "quote-tag-target", "TagA"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempTagRepo(t),
				func(r TagRepository) error { return r.AddTagInfo(ctx, makeTag(id, targetID, tagName)) },
				NewTagRepositoryCachedSQLite3Impl)
			return repo, []metaRead{
				{"FindTags", func(ctx context.Context) ([]any, error) { return listAsAny(repo.FindTags(ctx, makeDefaultFindQuery())) }},
				{"GetTag", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetTag(ctx, id, nil)) }},
				{"GetTagsByTagName", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTagsByTagName(ctx, tagName)) }},
				{"GetTagsByTargetID", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTagsByTargetID(ctx, targetID)) }},
				{"GetTagHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTagHistories(ctx, id)) }},
				{"GetAllTagNames", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetAllTagNames(ctx)) }},
				{"GetAllTags", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetAllTags(ctx)) }},
				{"FindLatestTagRefs", func(ctx context.Context) ([]any, error) { return listAsAny(FindLatestTagRefs(ctx, repo)) }},
			}
		}},
		{"text", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id, targetID = "quote-text", "quote-text-target"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempTextRepo(t),
				func(r TextRepository) error { return r.AddTextInfo(ctx, makeText(id, targetID, "表名の引用")) },
				NewTextRepositoryCachedSQLite3Impl)
			return repo, []metaRead{
				{"FindTexts", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindTexts(ctx, makeDefaultFindQuery()))
				}},
				{"GetText", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetText(ctx, id, nil)) }},
				{"GetTextsByTargetID", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTextsByTargetID(ctx, targetID)) }},
				{"GetTextHistories", func(ctx context.Context) ([]any, error) { return listAsAny(repo.GetTextHistories(ctx, id)) }},
			}
		}},
		{"notification", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			const id, targetID = "quote-notification", "quote-notification-target"
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, newTempNotificationRepo(t),
				func(r NotificationRepository) error {
					return r.AddNotificationInfo(ctx, makeNotification(id, targetID, "表名の引用"))
				},
				NewNotificationRepositoryCachedSQLite3Impl)
			return repo, []metaRead{
				{"FindNotifications", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindNotifications(ctx, makeDefaultFindQuery()))
				}},
				{"GetNotification", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetNotification(ctx, id, nil)) }},
				{"GetNotificationsByTargetID", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.GetNotificationsByTargetID(ctx, targetID))
				}},
				{"GetNotificationsBetweenNotificationTime", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.GetNotificationsBetweenNotificationTime(ctx, testTime().Add(-time.Hour), testTime().Add(time.Hour)))
				}},
				{"GetNotificationHistories", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.GetNotificationHistories(ctx, id))
				}},
			}
		}},
		{"git_commit_log", func(t *testing.T, ctx context.Context, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (quoteTestRepo, []metaRead) {
			base, firstHash, _ := newTempGitCommitLogRepo(t)
			repo := buildCachedForQuote(t, ctx, cacheDB, m, dbName, base,
				func(GitCommitLogRepository) error { return nil }, // コミットは newTempGitCommitLogRepo が作ってある
				NewGitRepCachedSQLite3Impl)
			return repo, append(kyouMetaReads(repo, firstHash),
				metaRead{"FindGitCommitLog", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindGitCommitLog(ctx, makeDefaultFindQuery()))
				}},
				metaRead{"FindGitCommitLogByIDs", func(ctx context.Context) ([]any, error) {
					return listAsAny(repo.FindGitCommitLogByIDs(ctx, []string{firstHash}))
				}},
				metaRead{"GetGitCommitLog", func(ctx context.Context) ([]any, error) { return oneAsAny(repo.GetGitCommitLog(ctx, firstHash, nil)) }},
			)
		}},
	}
}

// TestCachedRepsAcceptUserIDsThatNeedQuoting は、引用が要る利用者 ID の表名で全キャッシュ rep を作り、
// 再構築（UpdateCache）・最新版アドレスの列挙・各読み取り関数がエラー無しで書いた記録を返すことを見る。
// 本番（gkill_dao_manager.go）と同じく「<利用者ID>_<種別>」の表名を、1つのキャッシュ DB に並べる。
func TestCachedRepsAcceptUserIDsThatNeedQuoting(t *testing.T) {
	for _, userID := range userIDsThatNeedQuoting {
		t.Run(userID, func(t *testing.T) {
			ctx := context.Background()
			cacheDB := openCacheFileDBForQuoteTest(t)
			m := &sync.RWMutex{}
			for _, probe := range quoteProbes() {
				t.Run(probe.name, func(t *testing.T) {
					dbName := userID + "_" + strings.ToUpper(probe.name)
					repo, reads := probe.build(t, ctx, cacheDB, m, dbName)
					if err := repo.UpdateCache(ctx); err != nil {
						t.Fatalf("UpdateCache failed（表名 %q）: %v", dbName, err)
					}
					addresses, err := repo.GetLatestDataRepositoryAddress(ctx, false)
					if err != nil {
						t.Fatalf("GetLatestDataRepositoryAddress failed（表名 %q）: %v", dbName, err)
					}
					if len(addresses) == 0 {
						t.Errorf("GetLatestDataRepositoryAddress が書いた記録を返さない（表名 %q）", dbName)
					}
					for _, r := range reads {
						got, err := r.read(ctx)
						if err != nil {
							t.Errorf("%s failed（表名 %q）: %v", r.name, dbName, err)
							continue
						}
						if len(got) == 0 {
							t.Errorf("%s が書いた記録を返さない（表名 %q）", r.name, dbName)
						}
					}
				})
			}
		})
	}
}

// TestLatestDataRepositoryAddressAcceptsUserIDsThatNeedQuoting は、最新版アドレス表
// （"LATEST_DATA_REPOSITORY_ADDRESS_<利用者ID>"）も引用が要る利用者 ID で読み書きできることを見る。
func TestLatestDataRepositoryAddressAcceptsUserIDsThatNeedQuoting(t *testing.T) {
	for _, userID := range userIDsThatNeedQuoting {
		t.Run(userID, func(t *testing.T) {
			ctx := context.Background()
			dao, err := gkill_cache.NewLatestDataRepositoryAddressSQLite3Impl(userID, openCacheFileDBForQuoteTest(t), &sync.RWMutex{})
			if err != nil {
				t.Fatalf("NewLatestDataRepositoryAddressSQLite3Impl failed: %v", err)
			}
			t.Cleanup(func() { _ = dao.Close(ctx) })
			address := gkill_cache.LatestDataRepositoryAddress{
				TargetID:                               "quote-address",
				LatestDataRepositoryName:               "repo-alpha",
				DataUpdateTime:                         testTime(),
				LatestDataRepositoryAddressUpdatedTime: testTime(),
			}
			if _, err := dao.AddOrUpdateLatestDataRepositoryAddress(ctx, address); err != nil {
				t.Fatalf("AddOrUpdateLatestDataRepositoryAddress failed: %v", err)
			}
			got, err := dao.GetLatestDataRepositoryAddress(ctx, address.TargetID)
			if err != nil {
				t.Fatalf("GetLatestDataRepositoryAddress failed: %v", err)
			}
			if got == nil || got.LatestDataRepositoryName != address.LatestDataRepositoryName {
				t.Fatalf("GetLatestDataRepositoryAddress = %+v, want rep名 %q", got, address.LatestDataRepositoryName)
			}
			all, err := dao.GetAllLatestDataRepositoryAddresses(ctx)
			if err != nil {
				t.Fatalf("GetAllLatestDataRepositoryAddresses failed: %v", err)
			}
			if len(all) != 1 {
				t.Errorf("GetAllLatestDataRepositoryAddresses = %d 件, want 1", len(all))
			}
		})
	}
}

// TestTableNamesAreQuotedBeforeEmbeddingInSQL は dao/reps の本体（テスト以外）をソーススキャンし、
//   - tableName / tableNameAlias へ入れるのが文字列リテラルか sqlite3impl.QuoteIdent(...) だけであること
//     （GenerateFindSQLCommon は受け取った名前をそのまま相関サブクエリへ埋める）
//   - fmt.Sprintf / fmt.Fprintf の引数に dbName（変数・フィールド）を引用せずに渡していないこと
//
// を確かめる。実行のテストは今ある型しか見ないので、新しいキャッシュ rep や新しい読み取り関数で同じ形を書いたときはここで失敗させる。
func TestTableNamesAreQuotedBeforeEmbeddingInSQL(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("Glob failed: %v", err)
	}
	fset := token.NewFileSet()
	isDBName := func(expr ast.Expr) bool {
		switch e := expr.(type) {
		case *ast.Ident:
			return e.Name == "dbName"
		case *ast.SelectorExpr:
			return e.Sel.Name == "dbName"
		}
		return false
	}
	isAllowedTableNameValue := func(expr ast.Expr) bool {
		switch e := expr.(type) {
		case *ast.BasicLit:
			return e.Kind == token.STRING
		case *ast.CallExpr:
			sel, ok := e.Fun.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			pkg, ok := sel.X.(*ast.Ident)
			return ok && pkg.Name == "sqlite3impl" && sel.Sel.Name == "QuoteIdent"
		}
		return false
	}
	scanned := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatalf("ParseFile %s failed: %v", file, err)
		}
		scanned++
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range node.Lhs {
					ident, ok := lhs.(*ast.Ident)
					if !ok || (ident.Name != "tableName" && ident.Name != "tableNameAlias") || i >= len(node.Rhs) {
						continue
					}
					if !isAllowedTableNameValue(node.Rhs[i]) {
						t.Errorf("%s: %s へ引用していない値を入れている（sqlite3impl.QuoteIdent を通すこと）", fset.Position(node.Pos()), ident.Name)
					}
				}
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "fmt" || (sel.Sel.Name != "Sprintf" && sel.Sel.Name != "Fprintf") {
					return true
				}
				for _, arg := range node.Args {
					if isDBName(arg) {
						t.Errorf("%s: fmt.%s へ dbName を引用せずに渡している（SQL へ埋めるなら sqlite3impl.QuoteIdent を通すこと）", fset.Position(node.Pos()), sel.Sel.Name)
					}
				}
			}
			return true
		})
	}
	if scanned == 0 {
		t.Fatal("スキャンしたファイルが0本（作業ディレクトリが dao/reps ではない）")
	}
}
