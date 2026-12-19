# ADR-0323: プラグインは config.json の language で7言語に訳し、記録の値も訳す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-11 |
| Sources | `.claude/skills/gkill-plugin/SKILL.md` / `.claude/skills/gkill-cli-ops/SKILL.md` / `src/plugins/README.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/i18n.go`（`LanguageOf` / `Catalog` / `CheckCatalog`） / `src/server/gkill/plugin/sdk/sdk.go`（`--gkill-init-config`） / `src/server/gkill/plugin/sdk/configview/form.go`（`LanguageField`） / `src/plugins/gkill_plugin_vrchat/cache.go`（`resetIfLanguageChanged`） / `src/server/gkill/main/common/setup_plugin_language.go` / `src/installer/windows/gkill.iss`（`SetupParams` の `--plugin_language`） |

## Context

gkill 本体の画面は `src/locales/` の7言語（ja・en・zh・ko・es・fr・de）に訳されているが、同梱プラグインは設定画面・本文・記録の値（タイトル・説明・本文）が日本語だけだった。
プラグインは本体とは別のプロセスで、本体の訳（クライアントのバンドルと Go の embed）は届かない。設定の言語も、本体の利用者設定はプラグインへ渡っていない。

インストーラーは7言語に対応している（Inno の `[Languages]`）ので、日本語以外でインストールした利用者には、本体は訳されているのにプラグインだけ日本語という画面になる。

## Decision

- **言語はプラグインごとの config.json の `language`。** 無い・対応外なら OS の言語（Windows は `GetUserPreferredUILanguages`、Android は `getprop persist.sys.locale` / `ro.product.locale`、ほかは `LC_ALL` / `LC_MESSAGES` / `LANG` / `LANGUAGE`）、OS の言語も7言語の外なら英語。設定画面に選択欄（`configview.LanguageField`。先頭は「OS の言語に合わせる」= 空文字）を出す。
- **訳は各プラグインのソースディレクトリの `locales/<言語>.json`**（本体の `src/locales/` と同じ平らなキーと値。差し込みは `{name}`）を `go:embed` で持つ。SDK の固定文言（設定画面の枠・会話表示・ZIP の警告）は SDK の `plugin/sdk/locales/` が持つ。7言語のキーの集合・空値・差し込みは `sdk.CheckCatalog` を各プラグインのテストが呼んで揃える。見つからないキーは `lang → en → ja → キー` の順に探す。
- **記録の値も訳す。** 日本語の出力は今と1文字も変えない（`ja.json` は今の文字列そのまま）。Dnote の集計キーになっている KC のタイトルが変わると、利用者の集計がエラーを出さずに0になるため。
- **Kyou の ID の材料に訳した文字列を混ぜない。** 言語を変えると ID が変わり、付けたタグ・テキストが外れる。タグ名・`data_type`・rep 名・manifest・config のキーは訳さない。
- **言語が変わったら、訳を埋め込んだキャッシュは作り直す。** 構築の最初に `cache_meta` の `language` と比べ、違えば取り込み済みの表を消す（`gkill_plugin_vrchat` の `resetIfLanguageChanged`）。訳を読み出し時（Kyou を作る・本文を描く時）に当て、キャッシュには言語に依らない値だけを持つプラグインは作り直さない（取り込みが重い fitbit などはこちらを選べる）。ワード検索の検索対象のテキストに訳が入るなら、それも読み出し時に訳した値で比べる。
- **インストーラーは自分の言語をプラグインへ渡す。** `gkill_server setup --plugin_language <言語>`（`gkill.iss` が `ActiveLanguage` を渡す。`[Languages]` の名前がそのまま言語コード）。setup は置いた同梱プラグインの config.json に **`language` が無いときだけ**書く（再インストール・修復で、利用者が選んだ言語を戻さない。空文字＝OS に合わせる、も選んだものとして残す）。config.json が無ければ、先にプラグイン自身に雛形を作らせる（`--gkill-init-config`。stdio ループに入らない単独起動で、stdout の全文が `config_ready` のときだけ成功）。雛形の説明（`_comment` など）も同じ言語で書かせる（`--gkill-language`。プラグインは雛形を `Handler.NewDefaultConfig` で渡し、`sdk.TemplateLanguage()` で説明を書く。値の `DefaultConfig` はフラグを読む前に作られるので反映されない）。設定画面は config.json をそのまま見せるので、OS の言語で書かせると、日本語の Windows に英語で入れたとき英語の画面に日本語の説明が混ざる（VM で入れて見つけた）。書けなくても setup は止めない（そのプラグインは OS の言語で出るだけ）。

## Rejected alternatives

- **本体の利用者設定（画面の言語）をプラグインへ渡す** — stdio のプロトコルに項目を足すことになり、gkill の外のプラグイン（uguisu）も含めて全部を上げる必要がある。単独モード（`generate_plugin_cache`）では本体の設定が読めない。プラグインの設定画面で選べば足りる。
- **本体の `src/locales/` に全プラグインの訳を入れる** — プラグインは独立したモジュールで、本体を触らずに足せることが前提（[ADR-0307](0307-skip-plugin-discovery-when-only-idf-is-needed.md) の前提と同じく、本体はプラグインの中身を知らない）。訳はプラグインと一緒に配られる場所に置く。
- **記録の値は日本語のまま、画面だけ訳す** — 利用者の決定で、記録の値も訳す。英語で使う利用者に日本語のタイトルの記録が並ぶことになる。
- **言語が変わっても作り直さず、新しく取り込んだ分から訳す** — 同じ種類の記録が言語の混ざった値で並び、検索も言語ごとに当たったり外れたりする。
- **setup が雛形なしに `{"language": …}` だけの config.json を書く** — ファイルがあるとプラグインは雛形を作らないので、説明（`_comment`）とデフォルト値の入った雛形が二度と置かれない。
- **再インストールのたびにインストーラーの言語で上書きする** — 利用者が設定画面で選んだ言語が、修復のたびに戻る。

## Consequences

- 言語を変えると、訳をキャッシュに埋め込むプラグインは次の構築で全部取り込み直す（初回と同じ時間がかかる）。
- デフォルトの config.json の説明（`_comment`）は OS の言語で書かれる（雛形はプラグインの起動時に作るので、インストーラーの言語ではない）。
- 古い SDK で作った gkill の外のプラグインは `--gkill-init-config` を知らず exit 2 になる。setup はそのプラグインに言語を書かず、理由を出力して続ける。
- SDK の関数のうち文言を返すもの（`OpenSources` / `configview.MissingPatterns` / `configview.SourceDirsNote` / `chatview.RenderNotFound` / `chatview.FormatDuration` / `chatview.SummaryLine`）は言語を引数に取るようになった。gkill の外のプラグインは SDK を上げると、呼び出しを直すまでコンパイルが通らない（訳し忘れをコンパイラが検出する）。

## Evidence

実測なし — 利用者の決定と、コードの読み取りによる判断。

## Related tests

- `src/server/gkill/plugin/sdk/i18n_test.go`（言語の正規化・OS の言語の判定・config の language・訳の欠け）
- `src/server/gkill/plugin/sdk/build_cache_test.go`（`TestRunInitConfig_PrintsReadyOnlyOnSuccess`）
- `src/server/gkill/plugin/sdk/configview/form_test.go`（`TestLanguageFieldRendersSelect`）
- `src/server/gkill/main/common/setup_plugin_language_test.go`（無いときだけ書く・雛形を先に作らせる・失敗で止めない）
- `src/plugins/gkill_plugin_vrchat/i18n_test.go`（訳の欠け・言語を変えると作り直し ID は変わらない）
