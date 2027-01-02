# api テスト仕様

## 概要

Go バックエンドの API 共通基盤層のテスト。検索フィルタ、サブパッケージ（find, gpslogs, message, kftl, req_res）のテストを含む。HTTP API ハンドラのテストは `gkill_server_api/` サブパッケージに移動済み。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル一覧

### api パッケージ直下テスト

| ファイル | テスト内容 |
|---------|-----------|
| `find_filter_test.go` | 検索フィルタのテスト（最新版への差し替え、リネーム済みタグの除外、並行取得のエラー回収、曜日フィルタの nil ガード） |
| `find_filter_helpers_test.go` | 複数リポジトリからの収集ヘルパ。1つが失敗しても他のエラーを取りこぼさず `errors.Join` でまとめること |
| `find_filter_location_test.go` | 地図検索（同一座標での NaN 回避、区間の端点、`map_radius <= 0` なら絞り込まないこと、3値そろわなければ絞り込まないこと） |
| `find_filter_location_parallel_test.go` | 地図条件の GPS を本検索と並行に読むこと（ADR-0117）。GPS の rep と本検索の rep が互いの合図を待ち合うスタブで、毎回同じ結果になるように確かめる（順番に読む実装なら時間切れで失敗する）。読み込みを始めるのは半径が正のときだけ、読む期間の規則（開始だけ・開始と終了・それ以外は全日） |
| `find_filter_text_id_calendar_test.go` | 付随テキストの ID 引き直しに利用者が指定した期間を引き継ぐこと（ADR-0117）。`PeriodOfTime` は引き継がず ForMi・playing_time では何も引き継がないこと、除外語 (B) にも引き継ぐこと、引き継いでも結果が変わらないこと（期間を無視するスタブと秒切り捨てで期間を掛けるスタブを比べる。秒未満の境界・data_type ごとの行が複数バージョンあるとき・削除済み） |
| `find_filter_mi_test.go` | Mi 抽出（チェック状態が空文字・未知値のときのデフォルト、`_create` へのフォールバック、時刻が同じときの優先順位、非 Mi の列では Mi を代表の1行にまとめることとその選び方。クライアントの「1件だけ差し込む処理」も同じ選び方をしている） |
| `find_filter_sort_trim_test.go` | 並べ替えと重複排除。同一IDでもバージョン・データ型・関連日時が違えば別entryとして扱うこと |
| `find_filter_tags_test.go` | タグ絞り込みの動作（AND/OR、存在しないタグ名、大小無視、「タグなし」の扱い、空指定） |
| `find_filter_tag_ref_test.go` | 全タグを読む経路（「タグなし」を含む・33個以上の名前）で、キャッシュの有無、ほかの rep での名前の変更と削除によらず、一致するタグ・付け先・タグの付いた記録の集合・強制非表示タグが正しいこと。打刻のタグも同じで、渡された読み取りを使うこと（ADR-0131・0138） |
| `tag_collection_plan_test.go` | タグをいつ・どう読むかの判断（ADR-0138）。条件ごとに、名前で絞るか全部読むか、本検索の前か後か。残った記録が少なければ全部のタグを読まず、多ければ1回だけ読み、どちらでも残った記録のタグが同じこと。名前で絞ったタグの付け先だけに本検索を狭める条件と、もとの条件を書き換えないこと |
| `find_filter_timeis_test.go` | 打刻タグでの絞り込みと、打刻検索が最新版だけを見ること。期間に重なる打刻を全部選ぶこと（期間の前から後まで続く打刻・まだ終わっていない打刻・期間の外へ動かした打刻・削除した打刻） |
| `tag_name_matcher_test.go` | タグ名の比較が `strings.EqualFold` と同じ結果になること（全部の文字・正しくない UTF-8・`ToLower` と食い違う文字）。ベンチマークは名前を1つずつ比べる前の方法と並べて測る |
| `filter_tags_kyous_test.go` | タグ AND 検索を map 参照へ置き換えた性能改善で結果が変わらないこと（`find_filter_tags_test.go` と同じ関数を別観点で検査） |
| `select_match_reps_cache_test.go` | 検索対象リポジトリの選定。種別フィルタとの和集合、非nil空指定（＝候補0件）の扱い、そして**rep名を指定してもキャッシュrepを取り除かない**こと（`UnWrap()` は対象外の rep を除く判定にだけ使う。取り除くとGUIの検索が毎回キャッシュをバイパスする）。配下の一部だけが指定された部分一致も見る。リーフが `RepNamesProvider`（複数の rep 名を返すプラグイン）なら、返した名前のどれか1つが `Reps` にあれば選ばれ、manifest の代表名では選ばれないこと |
| `find_kyou_rep_name_filter_test.go` | rep名での**結果側**の絞り込み（`filterKyousByRepName`）。指定repだけ残る／全部除外されたIDはキーごと消える（空スライスを残すとあとの処理が `kyous[0]` で panic）／`Reps == nil` は未指定／`RepName` が空の行は残す（追加直後の行がこれ）／本文ヒット由来の2回目の検索にも適用される |
| `sort_result_kyous_test.go` | 検索結果の並べ替え |
| `kyou_sort_test.go` | 並び順（`sort_type`）ごとの並べ替えが、画面と共通の表 `testdata/kyou_sort.json` と一致すること（ADR-0121。画面の側は `kyou-sort.test.ts`） |
| `find_filter_pipeline_bench_test.go` | 検索パイプラインのベンチマーク（`go test` のデフォルトでは走らない） |
| `gkill_sample_data_test.go` | 配布サンプル `resources/gkill_sample_data` が現行コードで動くこと（account.db のスキーマと Argon2id 認証、パスワードなしのフラグが gkill_sample_data にだけ付いていて自動ログインの対象がちょうど1人であること（ADR-0715）、REPOSITORY 14件の `$GKILL_HOME` 展開後パス実在と種別が既知集合に含まれること、`FindKyous` で主要repから記録が返ること、Web Push の鍵が空で配布されていること、待受が 127.0.0.1 だけであること（全インターフェースで待つと初回起動でファイアウォールの確認が出る）、設定の6ツリーのルート以外の全ノードに説明（description）があること（ADR-0632。AI が MCP で読む運用メモ）、集計ビューの全リストが並べ替えの欄（`sort_target` / `sort_order`）を持ち、1つのタブのリストが3本まで・集計項目のタイトルが4文字まで（どちらも折り返さずに並ぶので、増やす・長くすると画面からはみ出す）で、最初のタブに導入動画の台本が探すリスト「支出」があること）。**コミット済みDBを直接開かず、必ずテンポラリへコピーしてから検証する**（DAOは開くだけでスキーマ移行・IDFスキャンによりDBを変異させる） |
| `embed_mime_test.go` | `embed.go` の `init()` が登録する MIME 型の固定。登録行を消しても build / vet は通り、manifest が text/plain で配られても気づけない |
| `rep_types_coverage_test.go` | rep_types に使える値の一覧（`find.KyouRepTypes`）と実装の switch 群の対応。どちらかに値を足し忘れると「その rep 種別だけ検索から気づかないうちに消える」 |
| `find_filter_data_types_test.go` | MCP の data_types による 検索する rep の絞り込み（ADR-0116）。要求した値を1つも出しえない rep だけを外すこと、迷ったら外さない規則（nil は何もしない・予測できない値が混ざれば外さない・表に無い rep と manifest の data_type が空のプラグインは残す・rep 名が取れなければ外さない）、同名 rep は出しうる値を合わせて判定すること、rep 種別の表が `find.KyouRepTypes` を網羅すること |
| `api/find_kyous_stat_test.go` | 検索の処理ごとの所要時間（`SearchPhaseTimer`）。同じ処理名の時間は合算して最初の位置に出すこと、nil でも呼べること |

#### `find_filter_test.go` の内容

- **最新版への差し替え** (`TestReplaceLatestKyouInfos_ExcludeStaleKeepLatest`):
  全 rep を通して最新でないバージョンを除外し、最新バージョンのentryだけ残すこと。
  最新バージョンのアドレス表に載らない種別（プラグイン・GPS 由来）は除外せずそのまま残すこと。
  `DisableLatestDataRepositoryCache` では分岐しないので、キャッシュ設定は1通りだけ実行する
- **リネーム済みタグの除外** (`TestFindTags_ExcludeRenamedAwayVersion`):
  TAGテーブルはappend-onlyなので旧名のバージョンが残る。旧名で検索してもヒットしないこと
- **並行取得のエラー回収** (`TestDrainFindErrors_*`):
  `FindKyous` はタグ取得・非表示タグ・タグ検索・テキスト検索・TimeIsテキスト・
  TimeIsタグの6経路をgoroutineで並行実行する。`drainFindErrors` が
  goroutineの完了を待ってからエラーを回収すること、エラーが無ければ nil を返すこと。
  待ち合わせより前に吸い出すと6経路のエラーが常に捨てられ、
  検索が成功扱いで不完全な結果を返す。待ち合わせは関数の内側にあるので、
  呼び出し順を誤っても起きない

### サブパッケージテスト

| ファイル | テスト内容 |
|---------|-----------|
| `find/find_query_test.go` | FindQuery ビルダー（ゲートヘルパ、`null` とキー欠落と `[]` の復元差、MiCheckState/MiSortType enum を JSON にして読み戻せること、nil日付、データ型フィルタ） |
| `find/find_query_combination_test.go` | 条件の組み合わせ（`and` / `or` / `not`）の検査（空の配列・深さ・数）、中の条件へ渡す指定、全体の期間、期間の端（ADR-0134） |
| `semantic_search/combine_test.go` | 条件ごとの意味検索の結果を合わせる（近さは高いほう・未作成は記録の重複を除く・目盛りの違う近さは順位にそろえる。ADR-0134） |
| `find/find_query_legacy_json_test.go` | 旧形式（`use_*` フラグ入り）JSON の新形式への変換。無効化・有効化・打刻グループの従属、ネスト構造、何度変換しても同じ結果になること、数値精度、不正なJSON |
| `find/client_find_query_json_test.go` | 画面が保存した条件を読む `ParseClientFindQueryJSON`。`testdata/keywords.json` の表のとおりに語と除外語へ分けること（画面側の `find-kyou-query.test.ts` と同じ表）、`keywords` の無い条件・空の条件・使っていない条件を変えないこと（ADR-0119） |
| `find/period_of_time_test.go` | 時間帯フィルタの秒を2通りに解釈する境界（0..86399 はその日の何秒目か、86400以上は絶対epoch秒としてローカル時分秒へ変換） |
| `gpslogs/gpslogs_test.go` | GPS ログファイル解析 |
| `gpslogs/thin_gps_logs_test.go` | 地図の経路のために点を減らす処理。上限以下ならそのまま、上限を超えたら順序と両端を保って減らすこと、長くいた場所の点から先に減ること、座標が不正でも終わること（ADR-0433） |
| `message/message_test.go` | GkillMessage / GkillError フォーマット |
| `message/gkill_error_test.go` | `EnsureNotEmpty`（失敗したのに GkillError が1つも無い応答を防ぐ。内部 error だけで返すと HTTP 200 + 0件になり「成功・該当0件」と見分けが付かない）と、応答の JSON の形: 成功時の `errors` / `messages` が `null` でなく `[]`、`error_kind` / `reason` の付与（分類できないときは `reason` を省く）、`Cause` の端末固有情報が `MarshalJSON` で伏せられること、`warning` レベルが残ること |
| `message/error_kind_test.go` | エラーコード→`error_kind`（クライアントがヒント文を引くキー）。全コードに kind が決まり`errorKinds` にある値だけが使われること、上書き表のコードが実在すること、既知の割り当てと分布 |
| `message/error_reason_test.go` | Go の error→`reason` の分類（`ReasonOf`）。modernc.org/sqlite が実際に返す CANTOPEN / NOTADB / READONLY / BUSY で確認、分類できないときのエラーコードからのデフォルト、値の一覧 `reasonTokens` |
| `message/http_status_test.go` | エラーコード→HTTP ステータスの対応表。全コードが分類されていること（漏れると `HTTPStatusOf` が 0 を返して 500 扱いになるだけで、目の前ではエラーにならない）、既知の割り当てと分布、`HTTPStatusForErrors`（errors 配列からの決定） |
| `message/redact_test.go` | `RedactEnvironmentSpecific` が端末のローカル絶対パス・メールアドレスを伏せること、何度かけても同じ結果になること（伏せ忘れるとプラグインの診断文に載ったパスが API 経由で AI へ届き、資料へ書き写される。ADR-0707） |
| `safefetch/safefetch_test.go` | SSRF 対策の共有フェッチ。接続直前の実 IP 検査（ループバック・私有アドレスはデフォルトで拒否、許可フラグで通す。予約済みの範囲と、IPv4 を埋め込んだ IPv6 の中身も見る。ADR-0717）、スキームとサイズ上限、2xx 以外の拒否、画像の寸法と種別の判定 |
| `gkill_plugin/plugin_manifest_test.go` | manifest の `emits_kyou` のデフォルト。書いていない既存プラグインは従来どおり Kyou を返す扱いであること（false として扱うと manifest を書き換えていない全プラグインが記録保管場所の一覧から消える）、未設定なら JSON に出さないこと |
| `kftl/*_test.go` | メモ帳構文のパーサ。詳細は [kftl/ABOUT_TEST.md](kftl/ABOUT_TEST.md) |
| `req_res/req_res_test.go` | 入出力構造体。詳細は [req_res/ABOUT_TEST.md](req_res/ABOUT_TEST.md) |

## 実行方法

```bash
cd src/server && go test ./gkill/api/...
```

または:

```bash
npm run test_server
```

## 関連ドキュメント

| サブディレクトリ | テスト仕様 |
|----------------|-----------|
| `gkill_server_api/` | [gkill_server_api/ABOUT_TEST.md](gkill_server_api/ABOUT_TEST.md) |
| `kftl/` | [kftl/ABOUT_TEST.md](kftl/ABOUT_TEST.md) |
| `req_res/` | [req_res/ABOUT_TEST.md](req_res/ABOUT_TEST.md) |
