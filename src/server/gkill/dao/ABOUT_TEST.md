# dao テスト仕様

## 概要

データアクセス層（DAO）全体のテスト。GkillDAOManager、アカウント管理、セッション管理、設定管理、共有情報、通知ターゲット、ファイル非表示、SQLite3ユーティリティ、スキルのファイルストア、リポジトリ実装を網羅する。

## テストフレームワーク

Go `testing` パッケージ（インメモリ SQLite3 使用）

## テストファイル一覧

### DAO マネージャ

| ファイル | テスト内容 |
|---------|-----------|
| `gkill_dao_manager_test.go` | GkillDAOManager のライフサイクルと初期化 |
| `plugin_manager_rep_names_test.go` | `PluginManager.GetPluginByRepName` が manifest の `rep_name` でも `get_rep_name` で申告した `rep_names` でも引けること。manifest 名で引けるときは申告名を取りに行かない（既存プラグインの引き当てで stdio へ行かない） |
| `gkill_dao_manager_git_rep_test.go` | git_commit_log の rep 定義（`$HOME/Git/*` のような glob）の展開先に git リポジトリでないディレクトリやファイルが混ざっていても、`GetRepositories` 全体が失敗せず本物の git リポジトリだけを読み込むこと。**ここが崩れると認証ミドルウェアが ERR000018 を返し、対象利用者はログイン直後から全 API が「内部エラー」になる** |
| `gkill_dao_manager_broken_rep_test.go` | 読み込めない書き込み先以外の rep を1本だけ切り離し、利用可能な rep で継続すること。書き込み先は切り離さず失敗し、設定の `IsEnable` は書き換えない。切り離しの個別行と集約行が Error レベルで出て、正常時には集約行が出ないことも固定する |
| `gkill_dao_manager_close_user_repositories_test.go` | 構築中に登録したファイル監視（`registerWatchFileRep`）が、`CloseUserRepositories` と構築に失敗したときの後始末で登録したとおりに外れ、付いていない監視を外しに行かないこと。閉じた後に組み直すと同じ監視が付き直ること（キャッシュ ON/OFF の両方。MiReKyou を含む）。外し漏れると監視は閉じた rep を指したまま残り、登録は同じファイル・同じ利用者の重複を無視するので、組み直した rep はファイルの変更でキャッシュが更新されなくなる。並列処理の枠が空いていなくても閉じ終えること |
| `gkill_dao_manager_closed_test.go` | `Close` を始めた後に、利用者の DB と通知を開き直さないこと（`ErrGkillDAOManagerClosed`）。組み立てている途中で `Close` が始まったら、中止を伝えて、それまでに開いた DB と監視の後始末を待ってから閉じること（閉じ漏れは、DB のファイルの名前を変えられるかで確かめる。Windows だけで見つかる）。ログアウトや再読込で閉じている途中の DB も待つこと。閉じ終えるまで、同じ利用者の DB を組み立て直さないこと。DB を閉じたら通知も閉じ、開き直した DB で作り直すこと。配信を始めた通知が、閉じた後も異常終了しないこと。通知の追加・更新の途中で再読込に閉じられても、作り直した通知で読み直すこと |
| `gkill_dao_manager_missing_rep_test.go` | 読むだけのディレクトリ rep を ID 表（`.gkill/gkill_id.db`）が無いまま読み込んでも、`.gkill` を作らずにその rep だけを切り離すこと（作ると消えたディレクトリが空の ID 表つきで復活し、同期で全保存側の ID 表を上書きする。ADR-0223） |
| `gkill_dao_manager_quoted_user_id_test.go` | 利用者 ID に `-`・空白・`.`・日本語が入っていても、キャッシュ ON（本番のデフォルト）の `GetRepositories` が通り、書いた記録が最新版だけを引く検索・Mi のボード名一覧・`UpdateCache` 後の検索に出ること。キャッシュ rep の表名は「<利用者ID>_KMEMO」のように利用者 ID を含み、Windows インストーラーのクイックインストールは Windows のユーザー名をそのまま利用者 ID にするので、引用し忘れると構築が SQL の構文エラーで失敗してその利用者の全 API が ERR000018 になる（型ごとの確認は `reps/table_name_quote_test.go`） |
| `gkill_dao_manager_uri_special_home_test.go` | ホームのパスと利用者 ID に `#` や `%41` が入っていても、キャッシュ ON / OFF の両方で設定 DB・rep の DB をちょうどそのパスに作って開き、書いた記録が検索に出ること、`#` より前で切り詰めたパスに何も作らないこと。DB は `file:` で始まる DSN（SQLite の URI）で開くので、連結のままだと `#` から先が捨てられて別のパスの DB を開き（無ければ作り）、`%41` は文字にデコードされて開けない。ホームは Windows ではユーザー名のフォルダで、Windows のユーザー名には `#` と `%` が使える（エスケープの仕方の確認は `sqlite3impl/sqlite_file_uri_test.go`） |
| `plugin_manager_manifest_test.go` | manifest の `data_type` が `provides` の型別の種類のどのプレフィックスとも合わないときだけ1回警告し、代表が種類の1つに合う（複数の種類を返すプラグイン）・型別の種類を宣言していない・GPS だけのときは警告しないこと（ADR-0317） |
| `gkill_dao_manager_load_idf_rep_only_test.go` | `LoadIDFRepOnly` が true のとき IDF の rep だけが読み込まれ、それ以外の rep 定義はパターンの展開もディレクトリ作成もされないこと。**判定を `os.MkdirAll` より後ろへ戻すと、読み込まない rep のパターン展開のためのスキャンがすべて無駄に走る**。構築の最後の UpdateCache（自動 IDF の全フォルダスキャンとメモリ上のキャッシュの作り直し）も走らせないこと（ADR-0228。対照として通常の構築ではスキャンすることも見る） |
| `gkill_notificater_test.go` | 通知を配信したあとのバージョン（`notifiedVersion`）が作成の欄を元のまま持ち、更新の欄に「アプリ gkill_notificator・このサーバの利用者と端末・配信した時刻」を記録すること。あわせて `GkillNotificator.Close` が1時間ごとの定期更新の goroutine を止め、設定 DAO から抜けるまで待ってから返ること（閉じたあとの `UpdateNotificationTargets` も DAO を触らない）。**待たずに返ると、`GkillDAOManager.Close` が設定 DAO を nil にしたあとで定期更新が参照し、goroutine 内の nil ポインタ参照でプロセスごと異常終了する**（`GetRepositories` が通知を作るので、rep を組み立てて閉じるテストのどれでも CI でまれに起きていた） |
| `rep_file_glob_test.go` | REPOSITORY の `FILE` パターンの展開が go-zglob と同じ集合を返すこと（`*` が `/` をまたがない・`?` と `[` はリテラル・`*` も `{` も無いパターンは go-zglob へ渡さず名前そのものとして扱う・無効にした定義の一致判定も同じ判定を使う・`**` は go-zglob へフォールバック・区切りの二連・ファイルシステムのルートをスキャンしない）。**ずれると rep がエラーも出ないまま増減する**（[ADR-0211](../../../../documents/adr/0211-expand-rep-patterns-without-walking.md)） |
| `user_data_dir_test.go` | サーバ設定の `USER_DATA_DIRECTORY` から利用者のデータのフォルダを組み立てること（環境変数の展開、フォルダの外を指す利用者 ID を使わないこと。ADR-0327） |
| `server_config_write_generation_test.go` | サーバ設定の DAO の包みが、インタフェースの書き込みのメソッド全部で世代を進めること（包み忘れてもコンパイルは通るので、メソッドを全部呼んで確かめる。ADR-0726） |
| `unused_cache_remover_test.go` | 使われなくなったキャッシュの整理のうち、設定とプラグインのフォルダを見る部分（[ADR-0232](../../../../documents/adr/0232-remove-unused-caches-after-30-days.md)）。外したプラグインの分だけが消えて `plugins/` 以下が変わらないこと、rep のローカルコピーと設定の対応（無効・パターン・別の利用者・見えない元のフォルダ）、所有者が分からないときに断ること、同時に2つ動かないこと |
| `unused_cache/unused_cache_test.go` | 30日の猶予の規則そのもの。日付の記録・期限・復帰・再起動をまたぐこと・`dry_run` が何も書かないこと・確かめられないときに何も変えないこと・管理ファイルの破損・リンクとジャンクションをたどらないこと・途中で止まった削除の続き・作る処理や `clear_cache` との同時実行 |

### アカウント / セッション

| ファイル | テスト内容 |
|---------|-----------|
| `account/account_dao_sqlite3_impl_test.go` | ユーザアカウント CRUD |
| `account/password_hash_test.go` | Argon2id のラウンドトリップ、誤った資格情報の否認、ソルトが毎回変わること、改竄・不正な PHC 文字列の拒否、パスワード未設定アカウントが常に不一致になること（fail-closed）、資格情報とユーザIDの形式検証 |
| `account/account_schema_migration_test.go` | スキーマ 1.0.0 → 1.1.0 の移行（`migrate` の手順から呼ぶ `MigrateAccountSchemaToCurrent`）。**DAO を開いただけでは移行せず `ErrMigrationRequired` で止まり、DB を書き換えないこと**（ADR-0224）、移行の要否の判定。**全アカウントのパスワードが無効化されリセットトークンが再発行されること**、カラムのリネームと追加、バージョンの更新、2回目の移行で何もしない（リセットトークンを発行し直さない）こと。**バージョンを記録する行そのものが無い旧DB（バージョン管理の仕組みが入る前のもの）を新規DBと誤認せず移行すること**と、本当の新規DBは移行しないことも含む。インストーラーが移行の前に使う `ListEnabledGeneralUserIDs` が、古い DB も書き換えずに読め、ファイルや表が無ければ空を返して何も作らないこと。`setup` のやり直しが使う `IsPasswordlessFlaggedWithoutPassword` も、古い DB とファイルの無いホームでは false を返し何も書かないこと |
| `account_state/login_session_dao_sqlite3_impl_test.go` | ログインセッション管理 |
| `account_state/file_upload_history_dao_sqlite3_impl_test.go` | ファイルアップロード履歴 |

### 設定

| ファイル | テスト内容 |
|---------|-----------|
| `server_config/server_config_dao_sqlite3_impl_test.go` | サーバ設定（アドレス、TLS、デバイス名）。`GetDefaultServerConfig` と行が無い端末の `GetServerConfig` がデフォルトの定数（`DefaultListenAddress` = `127.0.0.1:9999`、`DefaultIsLocalOnlyAccess` = true）を返すこと。バージョンの行を「読んだら無かった」直後に別の接続が同じ行を書いても開けること（INSERT の直前に同じ行を書くトリガーで割り込みを毎回確実に起こす）、setup の起動待ちが使う読み取り専用の関数 `OpenServerConfigDAOReadOnly` がファイルを作らず何も書かないこと（[ADR-0225](../../../../documents/adr/0225-schema-version-row-tolerates-concurrent-open.md)）。`AddServerConfig` が全項目を1つのトランザクションで書いて確定し、接続を返すこと（途中で失敗したら1行も残さない。失敗は6行目の INSERT を止めるトリガーで起こす）。値の形が違う行があるとき、`GetServerConfig` が読めたところまでの設定を返さずエラーにすること（返すと「ローカルのみ許可」が false のまま残り、外からの要求を通す） |
| `server_config/open_command_test.go` | 「フォルダを開く」「ファイルを開く」のコマンドの初期値が OS ごとに決まること、Windows 以外で Windows の初期値のまま残っているときはその OS の初期値を使うこと |
| `user_config/application_config_dao_sqlite3_impl_test.go` | アプリケーション設定 |
| `user_config/repository_dao_sqlite3_impl_test.go` | リポジトリ定義 |

### 共有・通知

| ファイル | テスト内容 |
|---------|-----------|
| `share_kyou_info/share_kyou_info_dao_sqlite3_impl_test.go` | Kyou 共有設定 CRUD |
| `share_kyou_info/share_kyou_info_schema_migration_test.go` | スキーマ 1.0.0 → 1.1.0 の移行（`MigrateShareKyouInfoSchemaToCurrent`）。DAO を開いただけでは移行せず `ErrMigrationRequired` で止まること。保存済み検索条件JSONを新形式へ書き換えること、再実行してもデータが変わらないこと。共有URLは配布済みで再発行できないため、読み出し時の変換処理ではなく保存データ自体を移行する |
| `gkill_notification/gkill_notificate_target_dao_sqlite3_impl_test.go` | プッシュ通知ターゲット DAO |
| `gkill_notification/web_push_endpoint_test.go` | Web Push の送り先の検査（`ValidateEndpoint`。https で、localhost・ループバック・プライベート・リンクローカル・未指定の IP でないものだけ通す）と、購読（プッシュ通知の登録）の JSON から送り先を取り出す `EndpointOf`（ADR-0716）。送るときに重複を除いて上限までにすること（`TargetsToSend`）、リダイレクトに従わないこと（ADR-0717） |

### スキルのファイルストア

| ファイル | テスト内容 |
|---------|-----------|
| `skills/store_test.go` | 利用者が AI 向けに書くスキルのファイルストア（`skills.Store`。rep ではない、ただのファイルの保存先。ADR-0634）。**名前の検証**（`TestValidateSkillName`: 英小文字・数字・ハイフンで先頭と末尾は英数字）、**パスの正規化**（`TestNormalizeFilePath`: ASCII のみ、ドット始まり・`..` 要素・絶対パス・空要素・Windows の予約名を拒否し、`a..b.txt` のような正しい名前は通す）、**`joinWithin`**（ルートの下だけを許し、`..` を含む正しい名前を別名にしない。`../evil` や絶対パスは `ErrInvalidPath`）、**frontmatter**（`TestParseManifest`: `name` / `description` の両方が必要で `name` はディレクトリ名と一致すること。食い違うスキルは一覧から消さず `InvalidReason` 付きで出す）、テキスト判定が 64KiB のチャンク境界でマルチバイト文字を途中で切らないこと、書き込みの作成・更新・衝突（スキルが無ければ `SKILL.md` 以外は書けない、revision 省略は新規作成だけ、食い違う revision は拒否して今の revision を伝える、大小だけ違うパスとファイル/フォルダの衝突は重複、改行コードはそのまま、一時ファイルを残さない）、一覧・取得・読み出し（規則外のディレクトリ・予約名・ドット始まりは一覧に出ない、上限ちょうどのサイズは省かない、大小だけ違うパスでは読めない）、`..` を含む正しいファイル名が書き込みでも zip の置き換えでも同じ名前のまま保存されること、ファイルとスキルの削除（空になったフォルダも消える）、**zip の検査**（`TestParseUploadedZip`: 1 階層の包みフォルダを取り除き不要物を無視する、ルートに `SKILL.md` があれば取り除かない、トップレベルが 2 つなら取り除かない。項目の中身がヘッダの CRC と食い違う zip は `SKILL.md` でも付属ファイルでも `ErrInvalidZip`。読み出しの戻り値を見落とすと破損した中身が revision を持って取り込まれる）、**浅い zip**（包まずに直接詰めた zip・`Skill.md` の綴り・`./SKILL.md`・ほかの名前の md が1つだけ、を取り込み、候補が2つ以上なら断る）、**md 単体**（`TestParseUploadTellsManifestFromZip` / `TestReplaceWithManifestOnlyKeepsAttachedFiles`: 拡張子でなく中身で見分け、既存のスキルでは付属ファイルを残して `SKILL.md` だけ差し替える）、frontmatter の全項目が書かれたまま返ること（`TestParseFrontmatterKeepsEveryFieldAsWritten`。日付を時刻に直さない）、`ListDetails` が `Get` と同じ中身を返すこと（ADR-0640）、置き換えの計画と実行（計画だけでは何も書かない、手動で置いたドットファイルも消える、前回の中断で残った `_tmp-*` / `_old-*` を掃除する）、ダウンロードした zip をそのまま上げ直しても何も変わらないこと、**利用者の分離**（`TestUsersAreIsolated`: 他の利用者からは見えず、`..` や区切り・`:` を含む利用者 ID は `ErrInvalidUserID`）、**大小だけ違う利用者 ID の拒否**（`TestUserDirCaseConflictIsRejected`: 読み取り系も書き込み系も `ErrInvalidName` で止まり、元の利用者のスキルは 1 バイトも変わらず、ルートの直下に別名のディレクトリも作業用の一時フォルダも残らない。Windows のファイルシステムは大小を区別しないので、`exactChildDir` の名前の確認を外すと `WriteFile` と `Replace` が他人のスキルを書き換える）、**`Replace` の元に戻す処理**（`TestReplaceKeepsExistingSkillWhenSwapFails`: 誰かがファイルを開いていて rename が失敗しても既存のスキルは変わらず、`_tmp-*` / `_old-*` を残さない。Windows 専用）、後始末ログのパスが `%q` で 1 行に収まること |

### ユーティリティ

| ファイル | テスト内容 |
|---------|-----------|
| `sqlite3impl/sqlite3impl_util_test.go` | 検索SQLの組み立て。LIKE のエスケープ、列をまたぐAND、検索対象列を持たないリポジトリ、曜日フィルタの nil ガード。ID の一致判定は肯定語の前方一致だけで、**7文字未満の語には ID の `LIKE` を付けない**（`TestGenerateFindSQLCommon_ShortWordDoesNotMatchID`。気分の `8` で git のコミットが出ていた件の再発防止。見る列が無い内部クエリでも短い語は何にも一致せず、完全一致の経路は語の長さを問わず ID を見る）。語長の境界は `TestGenerateFindSQLCommon_IDPrefixMatchWordLengthBoundary` が確かめる（6文字は ID を見ずバインド値は対象列の数だけ、7文字ちょうどで ID の `LIKE` が出る。`%` のエスケープで LIKE パターンが伸びても語そのものの長さで数える。Go 側の `find_word.MinIDPrefixMatchLength` と対。[ADR-0114](../../../../documents/adr/0114-word-filter-id-prefix-needs-seven-chars.md)）。除外語は ID を見ず、`WordsSkipIDMatch` なら肯定語でも見ない |
| `sqlite3impl/like_without_lower_test.go` | ワード検索の LIKE から LOWER() を外しても一致する行が変わらないこと（全角・アクセント・合字・ギリシャ文字・ワイルドカード・数値・NULL の総当たり）、LOWER は完全一致にだけ付くこと、`case_sensitive_like` を使っていないこと。交互に流した時間の比のベンチ（ADR-0129） |
| `sqlite3impl/index_usage_test.go` | 主要クエリがインデックスを使うこと（EXPLAIN QUERY PLAN で確認） |
| `sqlite3impl/unixepoch_index_test.go` | 時刻比較を `unixepoch()` に統一してもインデックスが使われること |
| `sqlite3impl/sqlite_connection_test.go` | SQLite3 接続の設定（PRAGMA 等） |
| `sqlite3impl/sqlite_connection_missing_test.go` | **無いDBファイルを作らない**こと。`GetSQLiteDBConnection` / `OpenSQLiteDBConnectionForTx` は無いファイルで `os.ErrNotExist` を包んだエラーを返して作らず、`OpenRepositoryDBConnection` は `allowCreate` のときだけ作る。作ると、利用者が消した rep のファイルが空のDBとして復活し、同期で全保存側の中身のあるファイルを上書きする（[ADR-0223](../../../../documents/adr/0223-never-recreate-a-missing-rep-db.md)） |
| `sqlite3impl/config_db_connections_scan_test.go` | 設定DBを `ConfigDBDSNParams` で開くファイルが、同じ数だけ `KeepConfigDBConnections`（返却後も接続を CPU 数まで残す）を呼んでいること。呼び忘れても動きは変わらず、並行の要求のたびに接続を開き直すだけなのでソースで確かめる（ADR-0718） |
| `sqlite3impl/sqlite_file_uri_test.go` | DB のパスを SQLite の `file:` URI へ埋めるとき `SQLiteFileURI` を通すこと。エスケープするのは `%`・`#`・`?` だけで二重にエスケープしないこと、`#`・`%41`・`%25`・`%zz`・空白・`&`・日本語を含むフォルダでデータ用と設定用の DSN がちょうどそのパスに DB を作って開き直せること、名前の `#` から先だけが違うメモリ DB（`gkill_memory_db_<利用者ID>`）が混ざらないこと、本体（`src/server/gkill`）とプラグイン（`src/plugins`）のソースに `"file:" + パス` の連結や `fmt.Sprintf("file:...")` が無いこと（ソーススキャン。プラグインは `sdk.SQLiteFileURI`） |
| `sqlite3impl/meta_info_insert_scan_test.go` | dao 配下で `GKILL_META_INFO` へ行を書く SQL が、すべて衝突時の扱い（`ON CONFLICT` / `INSERT OR ...`）を持つこと（ソーススキャン）。各 DAO のコンストラクタは「バージョンの行を読む → 無ければ書く」の順で、同じ新規の DB を別の接続が同時に開くと、後から書いた側が UNIQUE 違反で失敗する。新規のホームで、起動中のサーバが起動を待つ setup と競合して失敗していた（[ADR-0225](../../../../documents/adr/0225-schema-version-row-tolerates-concurrent-open.md)） |
| `sqlite3impl/localtime_check_test.go` | SQLite の `'localtime'` と Go の `time.Local` が同じ現地時刻を返すかの自己検査（4テスト + 子プロセス用の `TestMain`。中核の3本は Linux 専用で、Windows の開発機では `t.Skip` になり CI の Linux でだけ走る）。実行環境で一致すること、Linux では Go 側だけ Asia/Tokyo に固定し `TZ=:/nonexistent` の子プロセスで libc が UTC になってしまう Android の状態を再現して「不一致」と言えること、`TZ=:<TZif ファイル>` と POSIX 文字列（`JST-9` / `<+09>-9`）のどちらでも一致に戻ること、`TZ=:<相対名>` は CWD にそのファイルが実在しても musl が zoneinfo ディレクトリでしか探さず UTC になること（同じファイルの絶対パスなら一致。Termux で `TZ=:$HOME/...` のリテラルになっていた事故の再現）。食い違うと時間帯フィルタの SQL の絞り込みと Go の絞り込みが別の現地時刻で判定し、検索がエラーも警告も出ないまま0件になる |
| `sqlite3impl/latest_data_index_test.go` | 最新版判定の相関サブクエリ（`UPDATE_TIME_UNIX = (SELECT MAX(...) WHERE ID = T.ID)`）が ID の索引で引けていること（EXPLAIN QUERY PLAN）。索引が使われなくなっても1行ごとの全表スキャンになって「ただ遅い」だけでエラーは出ない |
| `sqlite3impl/timeis_range_index_test.go` | TIMEIS キャッシュ表の `START_TIME_UNIX` / `END_TIME_UNIX` 索引を採る判断の根拠。期間絞り込み（全検索で走る）が索引の無いときは全表スキャンで、索引を付けると `START_TIME_UNIX` の索引を使い全表スキャンが残らないことをクエリプランで確かめる（実行時間は計測環境でぶれるのでプランで確かめる）。実行中判定の経路は開いた範囲なので索引が不利になるが、それを承知で採った理由は冒頭コメントに残してあるだけで、この経路のプランは確かめていない |
| `sqlite3impl/bulk_insert_bench_test.go` | キャッシュ再構築の INSERT を1行ずつ実行するのと multi-row にまとめるのの比較ベンチ。**multi-row にしてはいけない**根拠（modernc.org/sqlite はプレースホルダを数千個持つ文の準備とバインドが高くつく）。`go test` のデフォルトでは走らない |
| `sqlite3impl/synchronous_bench_test.go` | `synchronous` を NORMAL から FULL へ上げたときの書き込みコストの実測（ADR-0215 の根拠。実ファイルを開いて fsync のコストを測る）。`go test` のデフォルトでは走らない |
| `hide_files/file_hider_test.go` | ファイル非表示ロジック |

### データの移行（migrate）

| ファイル | テスト内容 |
|---------|-----------|
| `migration/migration_test.go` | `migrate` の手順と起動時の確認（ADR-0224）。手順が 0 からバージョンを飛ばさずに並ぶこと、`server_config.db` の無いホームは新規とみなして何も作らないこと、移行済みでバージョンの記録が無いホームは起動させ、確認だけでは記録を書かないこと、未移行（ErrMigrationPending）とダウングレード（ErrDowngrade）で拒否すること、バックアップ（`VACUUM INTO`）に移行前の形が残ってから移行され、バージョンが記録されること、2回目は何もせずバックアップも増やさないこと、`--dry_run` は何も書かないこと、手順が失敗したらバージョンを記録せず失敗のメッセージにバックアップの場所を出すこと、拒否のメッセージに、実行すべきコマンドがあること |
| `migration/step_0003_home_relative_paths_test.go` | 移行の手順 2→3（ADR-0233）。ホームの中を絶対パスで指す保存先だけを `$GKILL_HOME/...` に直し、外を指すものとほかの端末の設定は変えないこと、元のホームを指したまま復元した設定でも起動できること、移行後に利用者が絶対パスを書いても起動を拒否しないこと |
| `migration/write_files_outside_home_test.go` | `migrate` が知らせる「ホームの外を指す書き込み先」の選び方（ADR-0233）。この端末の有効な書き込み先だけを、重複なしで名前順に返すこと、新しいホームでは空を返して何も作らないこと |

## テスト内容

- **GkillDAOManager**: 全 DAO の初期化・接続管理・ライフサイクル
- **部分的な保管場所障害**: 利用可能な rep だけでの継続、書き込み先の fail-closed、個別/集約 Error ログ、正常時の無用な集約ログ抑止
- **アカウント**: ユーザ作成、パスワードハッシュ検証、アカウント更新・削除
- **セッション**: セッション発行、有効期限検証、セッション破棄
- **設定管理**: サーバ設定・ユーザ設定・リポジトリ定義の CRUD
- **共有**: Kyou 共有情報の作成・更新・削除・取得
- **通知**: VAPID プッシュ通知ターゲットの管理
- **スキルのファイルストア**: 名前・パスの規則、frontmatter、zip の検査、一時ファイル + rename の書き込みと置き換えの巻き戻し、利用者の分離（大小だけ違う利用者 ID の拒否）
- **SQLite3**: 接続ユーティリティ、テーブル存在確認、マイグレーション

## 実行方法

```bash
cd src/server && go test ./gkill/dao/...
```

または:

```bash
npm run test_server
```

## 関連ドキュメント

| サブディレクトリ | テスト仕様 |
|----------------|-----------|
| `reps/` | [reps/ABOUT_TEST.md](reps/ABOUT_TEST.md) |
