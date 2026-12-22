# api テスト仕様

## 概要

`GkillAPI` シングルトンクラスの全メソッドをテストする。全11データ型に対する CRUD 操作、設定管理、共有機能、アップロード、トランザクション、通知、エラーハンドリング、セッション管理、エンドポイントアドレス検証をカバーしている。

## テストフレームワーク

Vitest

## テストファイル

| ファイル | 内容 |
|---------|------|
| `src/client/__tests__/unit/api/gkill-api.test.ts` | GkillAPI の全メソッドテスト、Go とのエンドポイント整合 |
| `src/client/__tests__/unit/api/find-kyou-query.test.ts` | `FindKyouQuery`（rykv / mi / playing の検索条件）。入力した文字を語と除外語へ分ける処理は、サーバと同じ表（`src/server/gkill/api/find/testdata/keywords.json`）で検査する（ADR-0119） |
| `src/client/__tests__/unit/api/exported-kyou-api.test.ts` | `GkillAPIForExportedKyou`（「HTML で出力」したファイルの中で使う、通信をしない API）。共有用の API から変えた点を1つずつ確かめる: `query_id` で列を引くこと（共有用の API はクエリを見ずに全件返すので、そのままだと全列が同じ中身になる）、埋め込んだ設定を返すこと（集計の定義が入っている）、通知を埋め込みから引くこと、プラグイン本文を `fetch` で取りに行かないこと、閲覧者が入れた地図の API キーをメモリだけに持ち、localStorage にも Cookie にも書かないこと（ADR-0422）、サイズの上限を超えた `dropped_media` プレースホルダ判定、Mi 用の列条件復元（`get_saved_mi_find_kyou_querys`）とボード名一覧（`get_mi_board_list`） |
| `src/client/__tests__/unit/api/generate-playing-timeis-query.test.ts` | `generate_playing_timeis_query()`（playing検索クエリの共通の生成処理。カスタム条件の6フィールドコピー・未設定時のデフォルト動作・共有ページでの不適用・rep名絞り込みを常に切ること・記録タイプのTimeIs固定） |
| `src/client/__tests__/unit/api/hydrate.test.ts` | `hydrate()` / `hydrate_all()` — 生JSONからクラスインスタンスへの詰め替え（`gkill-api.ts` / `datas/kyou.ts` のファイル全体 eslint-disable を解消したヘルパー） |
| `src/client/__tests__/unit/api/delete-updated-gkill-caches.test.ts` | `delete_updated_gkill_caches()` — 検索直前の差分キャッシュ削除。ウォーターマーク（`last_cache_update_time`）を進めてよい条件 |
| `src/client/__tests__/unit/api/normalize-legacy-find-kyou-query-json.test.ts` | 旧形式の検索条件JSON（`use_*` 有効化フラグ）の移行。Go / クライアント / MCP の3実装が**同じ16キー**を扱う必要がある |
| `src/client/__tests__/unit/api/collect-inited-tag-names.test.ts` | デフォルトでチェックされるタグ名の収集。ツリーのまとめ用の項目（フォルダ・ルート）を混ぜないこと（混ぜるとAND検索が必ず0件になる） |
| `src/client/__tests__/unit/api/yield-to-main.test.ts` | 大量応答の処理をメインスレッドへ譲る分割（数十万件でUIが固まらないようにするための分割実行。テストではダミーのチャンクを使う） |
| `src/client/__tests__/unit/api/gkill-api-bad-response.test.ts` | `gkill_fetch()` が JSON 以外の応答（プロキシの HTML エラーページ等）を `bad_response`（ERR900100）の合成応答にすること。JSON なら 500 でも本文を読むこと・Content-Type の無いモックはそのまま通すこと |
| `src/client/__tests__/unit/api/upload-request-session-first.test.ts` | アップロードの3つの要求で、`JSON.stringify` した本文の `session_id` がファイルの中身より前に並ぶこと（ADR-0722。サーバは 32MB を超える本文の先頭でログインを確かめる） |
| `src/client/__tests__/unit/api/get-typed-kyou-dtos.test.ts` | `get_typed_kyou_dtos()`（カレンダー表示が型付きデータをまとめて取得する関数）。ID を `/api/get_kyous_mcp` の上限件数ずつに分けること（`FindQuery.IDs` の上限を超えるとエラーを出さずに0件になる）、同時に送る要求数の上限、同じ記録の複数の行（開始・終了など）を1回だけ問い合わせること、列の検索条件を送信データに含めないこと、`next_cursor` で続きのページを取ること、エラーで残りを送らないこと。通信しない派生（共有・HTML 出力）は `get_kyous_mcp` を呼ばず埋め込みの型付きデータから組み立て、一覧の行を書き換えないこと |

## テスト内容

- **データ型別 CRUD**: Kmemo, Mi, TimeIs, URLog, Nlog, Lantana, KC, Tag, Text, Notification, ReKyou の追加・更新・削除・取得
- **ZIPブラウズ**: `browse_zip_contents()` メソッドのテスト（BrowseZipContentsRequest/Response の送受信）
- **設定操作**: アプリケーション設定、サーバ設定の読み書き
- **共有機能**: Kyou の共有設定 CRUD
- **アップロード**: ファイルアップロード処理
- **トランザクション**: 複数操作のトランザクション処理
- **通知**: プッシュ通知ターゲットの管理
- **エラーハンドリング**: API エラーレスポンスの処理
- **セッション管理**: ログイン・ログアウト・セッション検証

### Go とのエンドポイント整合

エンドポイントのURLは TypeScript 側（`gkill-api.ts`）と Go 側
（`gkill_server_api_address.go`）で独立に書かれている。片方だけリネームしても
ビルドも type-check も通り、実行して404になって初めて気付く。

`endpoint address parity with Go` が Go のソースからアドレス一覧を読み取り、
クライアント側の `*_address` プロパティと両方向で比較する。
以下は許容リストに入れてあり、いずれも理由をコード内のコメントに書いている。

- **クライアント専用**: 0件（未使用定義は削除済み）
- **サーバにしか無い4件（`NON_WEB_CLIENT_ADDRESSES`）** — MCP サーバ専用
  (`/api/get_kyous_mcp`, `/api/get_rep_infos_mcp`, `/api/write_skill_file`)、
  保守用 CLI (`/api/update_cache`)

> 以前は「`login_address` は `/api/login` である」といった個別テストが3本あったが、
> これは定数を言い換えているだけでズレを検出できないため置き換えた。

### `FindKyouQuery`（検索条件）

rykv / mi の検索条件そのもの。ここに誤りがあると検索条件がエラーも出ずに失われ、
画面上は正常に見えたまま結果だけが変わるため気付きにくい。

- **`parse_words_and_not_words`** — `-` 前置の除外語、半角・全角スペースの混在分割、
  単独の `-`、語中のハイフン、`timeis_keywords` 側も同じルールで分解されること
- **`apply_rep_summary_to_detaul` / `rep_to_struct`** — dvnf形式 `type_device_time`
  の3分割、非dvnf名のフォールバック（`device: 'なし'`）、
  type と device の両方がチェックされている Rep だけが選ばれること、
  `ignore_check_rep_rykv` の除外
- **`apply_hide_tags`** — `is_force_hide` を木構造から再帰収集し、呼び直しで累積しないこと
- **`generate_default_query_for_rykv` / `_for_mi`** — mi 側は Rep を絞らず
  カレンダー条件も付けない、といった差分
- **`clone` / `parse_find_kyou_query` のフィールド網羅** — 全57フィールドに
  非デフォルト値を入れたインスタンスを JSON に変換して読み戻し、欠けたフィールドが無いことを確認する。
  両者のコピー対象が一致することも見る（片方だけに足すと
  「保存はできるのに復元できない」非対称なバグになる）

### `delete_updated_gkill_caches`（検索直前の差分キャッシュ削除）

別のブラウザが付けたタグを反映する唯一の経路。検索直前にサーバへ
「前回以降に更新されたID」を問い合わせ、そのIDのSWキャッシュを捨てる。

- 更新IDのぶんだけ `delete_gkill_kyou_cache(id)` を呼び、ウォーターマークを進めること
- 件数が `cache_clear_count_limit` を超えたら個別削除ではなく全消し（`null`）に切り替えること
- **エラー応答・`updated_ids` 未返却ではウォーターマークを進めないこと**。
  進めるとその時間帯の更新は二度と通知されず、消し損ねた古い応答がずっと残り続ける
- キャッシュが空なら問い合わせすらしないこと

## テストヘルパー

- `src/client/__tests__/helpers/mock-api.ts` — API モックユーティリティ
- `src/client/__tests__/helpers/factory.ts` — テストデータファクトリ（`makeKmemo`, `makeMi`, `makeApplicationConfig` 等）
- `src/client/__tests__/helpers/clone-parity.ts` — `clone()` のフィールド網羅チェック

## 実行方法

```bash
npm run test_client_unit
```
