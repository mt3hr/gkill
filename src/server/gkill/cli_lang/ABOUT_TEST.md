# cli_lang テスト仕様

## 概要

CLI の利用者向けの文言を、OS の表示言語に合わせて日本語か英語から選ぶパッケージのテスト。
画面（7言語の `src/locales/`）とは別で、CLI は日本語と英語の2つだけを持つ（理由はパッケージの doc コメント）。

## テストフレームワーク

Go `testing` パッケージ

## テストファイル一覧

| ファイル | テスト内容 |
|---------|-----------|
| `cli_lang_test.go` | 表示言語の判定（いちばん好む言語だけを見る・`ja-JP` / `ja_JP.UTF-8` は日本語・`ja` で始まるだけの別の名前は日本語にしない）、判定は最初の1回だけ、判定用のエラーが `Error()` を呼んだときの言語で出て `errors.Is` で比べられること |

## 実行方法

```bash
cd src/server && go test ./gkill/cli_lang/...
```

または:

```bash
npm run test_server
```

文言を使う側のテスト（`main/common`・`dao/migration`）は `TestMain` で日本語に固定する。英語の文言は各パッケージの `...FollowUILanguage` テストが英語に切り替えて確かめる。
