# req_res テスト仕様

## 概要

API リクエスト / レスポンス構造体の **JSON の形** を確かめるテスト。
これらの構造体は TypeScript クライアント（`src/client/classes/api/`）と
MCP サーバ（`src/server/gkill/mcp/`）が直接依存している JSON の形そのものなので、
「JSONのフィールド名」と「omitempty の働き方」を確かめる。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル

| ファイル | テスト内容 |
|---------|-----------|
| `req_res_test.go` | JSONフィールド名が変わらないこと、omitempty、`ShouldIncludeTimeIs` の3通りの値の解釈 |
| `response_error_field_type_scan_test.go` | ソーススキャン。全 `*_response.go` の `Errors` / `Messages` が名前付きスライス型 `message.GkillErrors` / `message.GkillMessages`（json タグ `errors` / `messages`）であること |

## テスト内容

- **JSONフィールド名** (`TestRequestResponse_JSONFieldNames` / `TestMCPPayloadDTO_JSONFieldNames`)
  クライアントとMCPが参照するフィールド名をテーブルで固定する。
  フィールドを増やす分には失敗しないが、既存フィールドのリネーム・削除で失敗する。
  MiReKyou のペイロードキーが `mirekyou`（`mi_re_kyou` ではない）といった
  間違えやすい箇所もここに含めている
- **omitempty** (`TestMCPPayloadDTO_OmitsEmptyOptionalFields`)
  MCPのレスポンスは1リクエストで数百件返るため、空フィールドが載ると
  `max_size_mb` の上限にすぐ達してしまう
- **ネストしたペイロード** (`TestKyouMCPDTO_CarriesPluginPayload`)
  `KyouMCPDTO.Payload` は `any` 型。MCPクライアントは `payload.kind` を見て
  分岐するので、具体的なペイロードがそのままネストして出ることを確認する
- **応答の `Errors` / `Messages` の型** (`TestResponseErrorAndMessageFieldsUseNamedSliceTypes`)
  成功時に `errors: []` / `messages: []` を返すのは名前付きスライス型の `MarshalJSON` が nil を `[]` に揃えるからで
  （2026-09-15 まで null だった。ADR-0710・外部レビュー #8）、ただの `[]*message.GkillError` で書いた応答型だけが
  `errors: null` へ気づかないうちに戻る。コンパイルもキー名のテストも通るので、型をソーススキャンで確かめる
- **`ShouldIncludeTimeIs`** — `is_include_timeis` が未指定 / true / false の三値。
  `*bool` にしているのは「未指定なら true」を表すためで、
  省略時にTimeIsが付かないとMCPクライアント側の記録内容が、エラーも出ずに減る

### JSON にして読み戻すだけのテストを置いていない理由

以前このファイルには「構造体 → JSON → 構造体 で値が保持される」ことだけを見る
テストが19本あった。これらの構造体はカスタム Marshaler を持たない普通の
struct なので、元の値に戻ることは `encoding/json` の保証であり、
**json タグ名を書き換えてもテストは常に成功する**（＝実際に問題になるケースを検出できない）。

そのため、値が元に戻ることではなく「出力されたJSONのキー名」を見るテストへ置き換えている。

## 実行方法

```bash
cd src/server && go test ./gkill/api/req_res/...
```

または:

```bash
npm run test_server
```
