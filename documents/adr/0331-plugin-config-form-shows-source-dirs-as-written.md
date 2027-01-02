# ADR-0331: プラグインの設定画面には、取り込み元を書かれたまま出す（展開した場所は一覧に出す）

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-02 |
| Sources | [ADR-0327](0327-plugin-data-folder-per-user.md) / [ADR-0316](0316-plugin-config-screens-render-through-sdk-configview.md) / `.claude/skills/gkill-plugin/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/source.go`（`ConfiguredSourceDirs` / `ParseSourcePatterns`） |

## Context

設定画面の「保存」は、変えた欄だけでなく、全部の欄の値を `config.json` へ書き戻す。
ところが取り込み元の欄には、`~` と環境変数を展開した後の値が入っていた。言語を変えて保存しただけで、
`$GKILL_USER_DATA/…` や `~/…` と書いた取り込み元が絶対パスに変わる。同梱の12本すべてが同じ作りだった。

その場では同じ場所を指すので、何も起きない。後でデータのフォルダを別の場所へ移すと、プラグインは前の場所を読み続け、
新しいファイルを取り込まない。エラーは出ない。

取り込み元が空の設定も変わる。空は「デフォルトの場所を読む」という意味だが、保存するとデフォルトの場所の絶対パスが入り、
後のバージョンでデフォルトの場所が増えても読まれなくなる。

## Decision

**書かれたままの値と、展開した値を分けて持つ。** 言語の設定（`sdk.ConfiguredLanguage` と `sdk.LanguageOf`）と同じ分け方にする。

- `sdk.ConfiguredSourceDirs` は `config.json` の値を1指定ずつに分けるだけで、展開もデフォルトの補いもしない。設定画面の欄にはこれを出す
- `sdk.ParseSourcePatterns` は今までどおり、空ならデフォルトを使い、展開して返す。取り込み・警告・設定画面の一覧にはこれを使う
- 取り込み元が空なら、欄も空のまま出す。実際に読む場所は「設定されている指定」の一覧で確かめられる。一覧の無かった3本（fitbit・位置情報・ヘルスコネクト）にも出す
- すでに絶対パスに変わった設定は、自動では戻さない。戻し方はマニュアルに書く

## Rejected alternatives

- **保存するときに、変えていない欄を送らない** — 取り込み元に1行足しただけで、ほかの行が絶対パスに変わる
- **保存するときに、絶対パスを `$GKILL_USER_DATA` や `~` に縮める** — 利用者が自分で決めて書いた絶対パスまで書き換える
- **起動時に、絶対パスに変わった設定を元に戻す** — 自分で決めた絶対パスと見分けられない。既存の `config.json` は書き換えないと決めている（ADR-0327）
- **空のとき、欄にデフォルトの指定を出す** — 保存しただけで「空＝デフォルトを読む」という意味が失われる

## Consequences

- 前のバージョンで変わった設定は、利用者が書き直すまでそのまま残る
- **プラグインの実行ファイルを作り直して配り直すまで効かない**（SDK は各プラグインに組み込まれる）
- 新しいプラグインも、取り込み元の欄には `ConfiguredSourceDirs` を使う。同梱プラグインは検査が見る

## Evidence

直す前のコードに各プラグインのテストを足すと、12本すべてで、書いた指定が絶対パスに変わり、空の設定にデフォルトの場所が入った（テスト由来）。

## Related tests

- `src/server/gkill/plugin/sdk/source_test.go` — `ConfiguredSourceDirs` が展開もデフォルトの補いもしないこと
- `src/server/gkill/plugin/sdk/user_data_test.go` — 同梱プラグインの欄が全部 `ConfiguredSourceDirs` から作られていること
- 各プラグインの `source_dirs_form_test.go` — 設定画面の欄の値をそのまま保存しても、取り込み元が変わらないこと
