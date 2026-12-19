# ADR-0640: 利用者のスキルを MCP の Skills 拡張でも配り、そのために新しいバージョンのプロトコルを旧バージョンと同じエンドポイントで併存させる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-15 |
| Sources | 利用者の要求「スキルを MCP に載せられると聞いたので、gkill の MCP もその規格に合わせたスキル配信にしたい」「スキルを直に zip に詰めたときも読み取れるように」「md を直接渡した場合も受け取れるように」「データのありかたは既存の zip のままで大丈夫」 / [ADR-0634](0634-per-user-skills-for-mcp.md) / [ADR-0601](0601-mcp-request-context-immutable.md) / [ADR-0639](0639-expired-gkill-session-asks-oauth-client-to-reauthorize.md) / MCP の Skills 拡張（SEP-2640、`io.modelcontextprotocol/skills`）と基本仕様 `2026-07-28` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/mcp/modern_protocol.go`（`IsModernPayload` / `HandleModernMessage`）/ `src/server/gkill/mcp/skill_resources.go`（`buildServedSkill` / `readSkillResource`）/ `src/server/gkill/dao/skills/zip.go`（`parseUpload` / `resolveZipManifest`）/ `src/server/gkill/dao/skills/frontmatter.go`（`ParseFrontmatter`）/ `src/server/gkill/dao/skills/store.go`（`ListDetails` / `overwriteManifest`） |

## Context

ADR-0634 はスキルをツール（`gkill_get_skill_list` / `gkill_get_skill`）で渡している。AI がツールを呼ばないかぎり、スキルがあることに気づけない。

その後 MCP に、サーバがスキルを配る公式の拡張（Skills 拡張）が入った。対応クライアントは `skills/list` で一覧を取り、
自分のスキルと同じ並びに出す。1つのスキルについて、frontmatter の全項目と、全ファイルの SHA-256（`sha256:<64桁の hex>`）とサイズを
サーバが申告し、クライアントは取ってきたファイルをそれと比較して、1つでも違えば読み込まない。
ADR-0634 は「MCP の prompts / resources で渡す」を却下しているが、その前提（AI が自分で取りに行ける経路はツールだけ）が変わった。ツールで渡す決定はそのまま残す。

この拡張は基本プロトコル `2026-07-28` 以降を前提にする。gkill の MCP が話すのは `2024-11-05` だけだった。新しいバージョンには `initialize` が無く、
リクエストごとに `params._meta` でバージョンと能力を申告する。仕様は、同じエンドポイントで新旧を併存させることを認めている。

クライアントの対応はそろっていない（2026-12 の公開資料の時点で、Claude・Claude Code・VS Code は対応、ChatGPT と Codex は未対応）。

あわせて、スキルの取り込みが厳しすぎた。`Skill.md` という綴り、`./SKILL.md` という項目名、`SKILL.md` 以外の名前の md を1つだけ詰めた zip、
md 単体のどれも断っていた。

## Decision

**新旧の併存**

- バージョンの判定は `IsModernPayload` の1箇所。`params._meta` にバージョンの欄がある、`MCP-Protocol-Version` ヘッダが新しいバージョンを示している、`server/discover` である、
  のどれかなら新しい経路。`initialize` は何が付いていても旧バージョン。それ以外は今までの `HandleMessage` がそのまま答える。
- **旧バージョンの応答は1バイトも変えない。** ツールの実行は新旧で同じ関数（`runToolCall`）を通し、新しい経路は外側の項目（`resultType`・`_meta`）を足すだけにする。
- 新しい経路が答えるのは `server/discover`・`tools/list`・`tools/call`・`skills/list`・`skills/get`・`resources/list`・`resources/templates/list`・`resources/read`。
  read / write / readwrite の3サーバとも同じ。
- HTTP のステータスを 400 / 404 にするのは、仕様が決めているもの（`_meta` の欠落・ヘッダと本文の食い違い `-32020`・バージョン違い `-32022`・
  外側の形式が不正 `-32600` が 400、未知のメソッド `-32601` が 404）だけ。外側の形式が正しい「そのスキルは無い」「そのツールは無い」「その cursor は知らない」の
  `-32602` と内部エラー `-32603` は 200 で返す。
- gkill のセッションが切れたときの 401（ADR-0639）は、新しい経路でも同じように返す。

**スキルの配り方**

- digest・size・frontmatter は **gkill_server が保存中のファイルから作り、MCP はそのまま渡すだけ**。frontmatter は書かれた全項目を返し、日付らしい値も
  書かれたままの文字列にする。
- `/api/get_skill_list` と `/api/get_skill` に `include_manifest` を足し、立てたときだけ digest と frontmatter を載せる。一覧は1回の通信で全スキルの
  全ファイルぶんを返す。
- 配らないスキルがある: 読めないもの、frontmatter の `name` がフォルダ名と違うもの、`description` が文字列でないもの、仕様の上限（1スキル 512 ファイル・16 MiB）を
  超えるもの。ログに `skill_not_served` と理由を残す。**既存のツールからは今までどおり見える。**
- 一覧の有効期間（`ttlMs`）はスキルとリソースが 0、`cacheScope` は全部 `private`。
- **既存のスキル用ツールは残す。** 未対応のクライアントと、AI からの作成・更新に要る。

**取り込み**

- アップロードされたものを拡張子でなく中身で見分ける。UTF-8 のテキストなら `SKILL.md` 単体、それ以外は zip。
- zip は、ルート直下の `SKILL.md`（綴りの大文字小文字は問わない）を使う。無ければフォルダ1階層を取り除いて探す。それでも無ければ、直下の md のうち
  frontmatter が正しいものがちょうど1つのときだけ、それを `SKILL.md` とみなす。候補が2つ以上なら断る。
- **md 単体を既存のスキルへ上げたときは `SKILL.md` だけを差し替え、付属ファイルは残す**（計画の `manifest_only`）。zip は今までどおり丸ごと置き換え。
- 保存の形（利用者ごとのフォルダ）と、ダウンロードの形（zip）は変えない。

## Rejected alternatives

- **新しいバージョンだけにする** — ChatGPT をはじめ、旧バージョンでしか話さないクライアントが全部切れる。
- **旧バージョンのエンドポイントにスキルのメソッドだけ足す** — 拡張は `2026-07-28` 以降が前提で、対応クライアントは `server/discover` が無い相手を「配っていない」と見なす。
  足しても誰も呼ばない。
- **既製の MCP SDK へ載せ替える** — 旧バージョンの応答のバイト一致（ADR-0631）を SDK のシリアライズで保てない。足す分は2ファイルで済んだ。
- **frontmatter を `name` と `description` だけ返す** — 仕様は全項目を求め、クライアントは `SKILL.md` の実物と比較する。ほかの項目を書いたスキルだけ
  読み込まれず、gkill の側にはエラーが出ない。
- **frontmatter を YAML ライブラリの型のまま JSON にする** — `2026-12-15` と書いた値が時刻つきの文字列に変わり、比較で不一致になる。
- **digest と frontmatter を `/api/get_skill` にいつも載せる** — `gkill_get_skill` はこの応答をほぼそのまま AI へ渡すので、旧バージョンの応答が変わる。
- **MCP の側で digest を計算する** — 一覧のたびに全ファイルの中身を HTTP で送ることになる。保存層は revision のために既に全ファイルを読んでいる。
- **`-32602` を全部 HTTP 400 にする** — 400 を見たクライアントは、相手が旧バージョンのサーバかを疑って `initialize` からやり直すことがある（仕様の後方互換の節）。
  スキルが1つ消えただけで接続の組み直しになる。
- **スキルのフォルダの中を見るメソッド（`directoryRead`）や変更の通知（`listChanged`）を申告する** — 一覧が全ファイルを載せるので中を見る必要が無く、`ttlMs` 0 なので通知も要らない。
- **md 単体でも丸ごと置き換える** — md には付属ファイルについて何も書かれていないのに、参考資料やスクリプトがエラーを出さずに消える。履歴が無いので戻せない（ADR-0634）。
- **`name` や `description` の無い md を、ファイル名から補って受け取る** — 説明の無いスキルは AI に選ばれず、上げた利用者は「入ったのに使われない」と見える。断って理由を出す。
- **frontmatter が正しい md が2つ以上ある zip で、どれかを選ぶ** — 複数のスキルを1つに混ぜて取り込む。選び間違えても画面では気づきにくい。

## Consequences

**対応クライアントでは、AI がツールを呼ばなくても gkill のスキルがアプリのスキルとして並ぶ。** 2つのサーバ（read と readwrite など）を繋ぐと、同じスキルがサーバの名前違いで2つ並ぶ。

**AI が `gkill_add_skill` / `gkill_update_skill` で書いたスキルも、同じように配られる。** 今までは AI が読みに行って初めて使われたが、対応クライアントでは次の一覧から並ぶ。
書かせる前に内容を合意する（help topic の `skills`）ことの重みが増した。gkill がスクリプトを実行しないのは変わらない。

**気づきにくい不具合**: digest・size・frontmatter のどれかを MCP の側で整形すると、gkill ではエラーにならないまま、クライアントがスキルを捨てる。
前後の空白を削る、改行コードを揃える、日付を直す、のどれでも起きる。

**気づきにくい不具合**: 「アップロードしたのに並ばない」は、配らないスキルの条件に当たっていることがある。MCP のログの `skill_not_served` を見る。

**新しい MCP と古い gkill_server を組み合わせると、スキルは1つも並ばない**（`include_manifest` を知らないサーバは digest を返さない）。既存のツールは動く。
同じ exe のサブコマンドなので、配置をそろえれば起きない。

**今回入れなかったもの**: 仕様は HTTP の `Origin` ヘッダの検証を必須としている。gkill の `/mcp` は旧バージョンの時から Bearer トークンが必須で、ブラウザから別サイトが
トークンなしに呼び出しても 401 になる。新旧共通の変更になるので分けた。OAuth の `iss` と新しいクライアント登録の方式も同じ。

## Evidence

- 旧バージョンが変わっていないこと: ゴールデンと `tool_schema_budget.json` を更新せずに `go test ./gkill/mcp/` が通る。
- クライアントの確認に通ること: 実物の gkill_server のルータと MCP をつなぐテストで、`skills/list` が申告した digest・size・frontmatter と、`resources/read` で
  取った中身を全ファイル比較した。
- 性能は実測なし — 一覧は全スキルの全ファイルを読む。画面と `gkill_get_skill_list` は軽いほうの一覧を使い続ける。

## Related tests

- `src/server/gkill/mcp/modern_protocol_test.go` — バージョンの判定、新旧のツールが同じ結果を返すこと、外側の形式の誤りの番号とステータス、HTTP での一巡、切れたセッションの 401、並行リクエストで利用者が混ざらないこと
- `src/server/gkill/mcp/skill_resources_test.go` — 一覧・単体・中身の形、配らないスキルとその理由、「無い」と「gkill の障害」の区別、mimeType の表
- `src/server/gkill/api/gkill_server_api/handle_skill_mcp_test.go` — 実物どうしをつないだ確認（`TestSkillsOverMCPPassClientVerification`）
- `src/server/gkill/api/gkill_server_api/handle_skill_test.go` — md 単体の差し替えと `include_manifest`
- `src/server/gkill/dao/skills/store_test.go` — 浅い zip、md の見分け、付属ファイルが残ること、frontmatter の全項目が書かれたまま返ること
- `src/server/gkill/mcp/golden_test.go` — 旧バージョンの応答のバイト一致
