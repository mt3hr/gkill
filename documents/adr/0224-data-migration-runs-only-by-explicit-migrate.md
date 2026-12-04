# ADR-0224: データ構造の更新は `gkill_server migrate` の明示実行だけが行い、先にバックアップを取る

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-29 |
| Sources | [ADR-0806](0806-fix-spellings-instead-of-freezing.md) / [ADR-0223](0223-never-recreate-a-missing-rep-db.md) / [ADR-0708](0708-local-only-listen-by-default.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/migration/migration.go`（手順の登録・版の照合・バックアップ）/ `src/server/gkill/dao/sqlite3impl/schema_migration.go`（`ErrMigrationRequired`）/ `src/server/gkill/main/common/migrate.go`（サブコマンドと起動時の照合） |

## Context

Windows 用インストーラー（[ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md)）を作り、gkill を他人の PC へ配る。
配った先で gkill を更新すると、古い版で作られたデータ（設定 DB・アカウント DB・各 rep の DB）を新しい版で開くことになる。

今のデータ構造の更新は、次の3つに散らばっている。どれも「配った先で、誰も見ていないときに正しく終わる」ようにはできていない。

| 仕組み | 何をしているか | 問題 |
|---|---|---|
| DAO ごとのスキーマ版 | 各 DB の `GKILL_META_INFO` に `SCHEMA_VERSION_<名前>` を持つ。**DAO を開いた瞬間に**、古い版なら移行し、知らない版なら起動を拒否する | 実際に移行コードがあるのは account（1.0.0→1.1.0）と share_kyou_info（1.0.0→1.1.0）の2つだけで、rep の DAO は空の受け皿しか無い（コード由来）。移行の前にバックアップを取らない。account の移行は全員のパスワードを無効化してリセットトークンを再発行する**不可逆**な変更で、一度走ると旧版のバイナリでは開けない |
| 設定 DB の既定値 | server_config・application_config は「キーが無ければ既定値」を SQL で補う | 新しいキーは足せるが、**既にある行の値**は変えられない。ADR-0708 が既定の待受をループバックへ変えたときも、既存の設定は移行しなかった |
| 一度きりの変換 | ADR-0806 は「旧綴りのデータは一度きりの変換スクリプトで直し、変換コードは製品に残さない」と決めた | 0806 の前提は「クライアント・サーバ・Wear OS・MCP をすべて同じ利用者が同時に更新する」だった。他人の PC に配ると、その変換スクリプトは**配った先に届かない** |

加えて、**足りない rep 種別を既存のアカウントへ補う仕組みが無い**。既定の rep 一式を作るのはアカウント作成時（`initializeNewUserReps`）だけで、
mirekyou のように後から増えた種別は、既存アカウントでは rep が1件も無いままになる。今の対策は「設定不足を入力エラーとして名乗る」までに留まっている（ADR-0504）。

**データ側に「どの版の gkill が最後にこのデータを整えたか」の記録も無い。** 記録されるのは DAO ごとのスキーマ版だけで、
設定値の変換や rep の補完が済んでいるかどうかは、どこにも書かれていない。

## Decision

**データ構造の更新は、版つきの移行手順として製品に持ち、明示実行の `gkill_server migrate` だけがそれを走らせる。走らせる前に、触る DB をバックアップする。**

- 移行手順の対象: DAO のスキーマ版の更新、設定 DB の既存の値の更新、足りない rep 種別の補完、一度きりのデータ変換（綴りの直しなど）。
  どれも「どの版からどの版へ」を持つ手順として登録する
- `migrate` は、手順が触る DB を `$GKILL_HOME` 配下のバックアップへ写してから手順を走らせる
- データ側に**データの版**を記録する。サーバは起動時にバイナリの版と照らし合わせる。
  未移行なら**起動を拒否**し、`migrate`（またはインストーラーの更新）を案内する。データのほうが新しい（ダウングレード）場合も拒否する
- DAO を開いた瞬間に走っている今の自動移行（account・share_kyou_info）も `migrate` の下へ移す。DAO を開いて古い版だったら、移行せずにエラーで止める
- **データの版は整数**で、`configs/server_config.db` の `GKILL_META_INFO` のキー `DATA_VERSION` に置く（最初に開かれ、どのホームにもある DB）。
  バイナリの版の文字列（package.json の値）とは比べない。開発版は `-dev` が付き、`version.json` が埋め込まれないテストや素の `go build` では取れない
- **起動時の照合は「やることがあるか」で判定する。** 記録された版が新しければ拒否する。記録が無い・古いときは、残りの手順に読み取り専用で
  「やることがあるか」を聞き、1つでもあれば拒否する。やることが無ければ記録が無くても起動する（版管理が入る前に作られ、既に移行済みのホームを止めない）。
  記録を書くのは `migrate` と、新規のホーム（`server_config.db` がまだ無い）を作ったときだけ
- `migrate` は、このホームのサーバが待ち受けていれば何もせずに止まる。`--dry_run` は読むだけなので止めない
- **手順の要否は、記録された版に関わらず全手順に毎回聞く。** 記録された版は、ダウングレードの判定と表示にだけ使う。
  記録された版で手順を飛ばすと、古い形の DB だけが（同期や手での書き戻しで）届いたホームで「最新です」と答えたまま、DAO が起動を拒否し続ける
- **DB ごとの判定と移行は「版から版へ」で分ける**（account なら `Account100To110Needed` / `MigrateAccount100To110` と `Account110To120Needed` / `MigrateAccount110To120`）。
  手順が書く版は「次の版」で、現行版（CURRENT）を書かない —— 書くと途中の手順を飛ばした形を現行版と記録してしまう。
  判定は「自分より新しい既知の版」をエラーにせず「やることなし」と答える —— エラーにすると、版の記録の無いホームで古い手順の判定が毎回呼ばれ、起動できなくなる
- 足りない rep 種別の補完は「書き込み rep を初めて置く」経路で行う。ADR-0223（消えた rep の DB を空で作り直さない）とは衝突しない
- **ADR-0806 の「変換コードは製品に残さない」はこの ADR で改める。** 0806 の本体（綴りは直す・互換シムを置かない）は生きているので Supersede はしない。
  0806 が却下理由に挙げた「移行コードを消す条件を誰も決められない」には、データの版を記録したうえで「更新元としてサポートする版の窓」を決め、
  窓より古い版からの手順を消す、で答える

## Rejected alternatives

- **起動時に自動で移行する（先にバックアップを取る）** — Android の APK や手で exe を差し替えた場合も同じ道を通れる利点はあった。
  採らなかったのは利用者が選ばなかったため。移行は不可逆なものを含むので、**いつ走らせるかを人が選べる**ほうを取った。
  起動拒否で案内するので、忘れても黙って古い構造のまま動くことはない。
  却下したのは**サーバ（`gkill_server`）自身**が起動時に移行することで、サーバを包むラッパ（Android の APK・デスクトップアプリ版・インストーラー）が
  起動の前に `migrate` を呼ぶのは「明示実行」の側に数える（下の Consequences）。ラッパの利用者には、起動拒否の文を読んでコマンドを打つ場所が無い

- **DAO を開いた瞬間に暗黙で移行する（今のまま）** — バックアップを取らず、どの DAO がいつ移行したかも残らない。
  account の 1.0.0→1.1.0 は全員のパスワードを無効化する不可逆な移行で、配った先で黙って走らせてよい種類ではない。
  しかも DAO 単位なので、設定値の変換や rep の補完のような「DB をまたぐ手順」を表せない

- **インストーラーのスクリプト（Inno Setup の Pascal）で移行する** — 移行の中身がテストできない場所に置かれる。
  Windows 以外（Linux・Android）や、インストーラーを使わず exe を差し替える更新には届かない（ADR-1004 の「処理は Pascal に書かない」と同じ理由）

- **移行専用の別バイナリを配る** — 移行コードが読む DAO・設定の型は gkill_server 本体と同じもので、別バイナリにすると版ずれの組み合わせが生まれる。
  「どの移行バイナリをどの gkill_server と組み合わせるか」を利用者に選ばせることになる

- **DAO ごとのスキーマ版だけで管理する（データの版を持たない）** — スキーマ版は DB の形しか表せない。
  設定値の変換・rep の補完・綴りの直しのように、DB の形を変えない手順が済んだかどうかを記録する場所が無い

- **一度きりのスクリプトのまま運用する（ADR-0806 のまま）** — 開発者の手元のデータしか直せない。配った先のデータは古い形のまま残り、
  新しい版はそれを読めない（互換シムを置かない方針なので、黙って既定値に戻るか、未知キーとして落ちる）

## Consequences

**起動前に `migrate` を走らせる手順が、更新の道すべてに要る。** インストーラーの更新（ADR-1004）は自動で呼ぶ。
それ以外の道は、それぞれが呼ぶ必要がある。
- Android の APK ラッパ: 同梱サーバの起動前に `migrate` を呼ぶ（呼ばないと更新後に起動しない）
- デスクトップアプリ版（`gkill.exe`）: サーバを組み立てる前に自分で `migrate` を流す（下の 2026-12-04 の段落）
- 手で exe を差し替える配置手順: 起動前に `migrate` を打つ
- E2E・dev 環境の起動手順: 新しいデータで始めるか、起動前に `migrate` を打つ

**忘れたときの壊れ方は「起動しない」でうるさい。** 黙って古い構造のまま動くよりは良い。そのぶん、起動拒否のメッセージで「何を打てばよいか」まで言う必要がある。

**バックアップがディスクを使う。** 手順が触る設定 DB とデータの版を持つ `server_config.db` だけを、`VACUUM INTO` で
`$GKILL_HOME/backups/migrate_<元の版>_to_<新しい版>_<日時>/` へ写す。古いバックアップは自動では消さない。

**rep の DB を変える手順は、端末をまたぐ同期に気をつける。** rep の DB は端末どうしで同期されることがあり、データの版は `server_config.db` に1つしか無い。
ある端末で rep のスキーマを上げると、古いバイナリの端末に届いた rep は「知らない版」として切り離される（ADR-0216）。
rep の手順を足すときは、全端末を同時に更新する前提を ADR に書き、読み取り専用の rep（他の端末の rep の写しなど）には書かないこと。

**移行手順は「更新元としてサポートする版の窓」の中だけで保つ。** 窓より古い版からの更新は、いったん途中の版を経由してもらう。
窓を決めないと、ADR-0806 が恐れたとおり移行コードが消せないまま積もる。

`AGENTS.md`「Frozen spellings」と ADR-0806 の Decision には、この ADR へ向けた注記を足した（どちらも「一度きりの変換で直す」と書いていた）。

**段1（2026-11-30）では、データの形を変える新しい手順は足していない。** 手順 0→1 は、それまで DAO が開いた瞬間に走らせていた2つの移行を
そのまま移したもので、既に移行済みのホームではやることが無い。だから今ある環境（Android・サンプルデータ・手で配置した exe）は、
起動前に `migrate` を呼ばなくてもそのまま起動する。初めて全ホームで `migrate` が要るのは、アカウントに列を足す ADR-0715 の手順から。
Android の APK ラッパが起動前に `migrate` を呼ぶ変更は、その手順と同じ変更で入れる。

**段2（2026-11-30）で手順 1→2（account.db 1.1.0→1.2.0、パスワードなしの印の列）を足した。** これで、どのホームも更新後は起動前に `migrate` が要る。
同じ変更で、起動の経路に `migrate` を足した: Android の APK ラッパ（`MainActivity.kt`。旧データの複製の後・サーバの前。移行中は kill しない）、
配布サンプル（移行済みの configs をコミットし、`LAUNCH_GKILL_SAMPLE_DATA.bat` も起動前に流す。`gkill_sample_data_test.go` が残りの手順0件を固定）、
E2E（`run-e2e.mjs` がサンプル用ホームに流す）。リポジトリの外の起動経路（dev 環境・本番の配置・Termux）も同時に直した。

**2026-12-04、デスクトップアプリ版（`gkill.exe`）の起動経路に `migrate` を足した。** 段2で漏れていた。gkill.exe は `-H windowsgui` でビルドする
コンソールの無いアプリで、未移行のデータで起動を拒否すると、stderr の案内もログファイルの1行も利用者には見えず、「ダブルクリックしても何も起きない」になる。
Windows 向けの zip（`windows_amd64_gkill_<版>.zip`）には gkill.exe しか入っておらず、案内どおり `gkill_server migrate` を打つことすらできない。
そこで Android の APK ラッパと同じく、gkill.exe 自身がサーバを組み立てる前に `migrate` サブコマンドと同じ処理を流す（`main/common/migrate.go` の `MigrateBeforeAppStart`。
バックアップ・稼働中のサーバの確認・やることが無ければ何もしない、は `migrate` と同じ）。移行に失敗したとき、ほかの理由で起動の途中に止まるときは、
理由をメッセージボックスで見せる（`main/gkill/main.go` の `exitWithStartupError`。窓なしの起動用 exe `gkill_launcher` と同じ手段）。
サーバ版（`gkill_server`）は今までどおり起動時に移行しない。

## Evidence

実測なし — 配布を始めるための設計判断（未実装）。

今の移行コードの所在（コード由来）:
- account: `src/server/gkill/dao/account/account_dao_sqlite3_impl.go` の 1.0.0→1.1.0（列の改名と追加、全員のパスワード無効化とリセットトークンの再発行）
- share_kyou_info: `src/server/gkill/dao/share_kyou_info/share_kyou_info_dao_sqlite3_impl.go` の 1.0.0→1.1.0（保存済みの旧形式 FindQuery JSON を `src/server/gkill/api/find/find_query_legacy_json.go` で書き換える）
- 各 rep の DAO: 現行版はすべて 1.0.0 で、移行の受け皿（`switch` の空の case）しか無い
- `user_config.db` の REPOSITORY テーブル（`src/server/gkill/dao/user_config/repository_dao_sqlite3_impl.go`）は版管理自体を持たない
- 既定の rep 一式を作るのは `src/server/gkill/api/gkill_server_api/utils.go` の `initializeNewUserReps`（アカウント作成時）だけ

## Related tests

- `src/server/gkill/dao/migration/migration_test.go` — 手順が版を飛ばさず並ぶこと、新規のホーム・移行済みで記録の無いホームを止めないこと、未移行とダウングレードを拒否すること、バックアップに移行前の形が残ること、2回目は何もしないこと、`--dry_run` は何も書かないこと、手順が失敗したら版を記録しないこと
- `src/server/gkill/dao/account/account_schema_migration_test.go` — DAO が古い版を開いても移行せず `ErrMigrationRequired` で止まり DB を書き換えないこと、移行の中身と冪等性
- `src/server/gkill/dao/share_kyou_info/share_kyou_info_schema_migration_test.go` — 同上（共有設定）
- `src/server/gkill/main/common/migrate_test.go` — サーバの稼働中は移行しないこと、`--dry_run` は稼働中でも動くこと、起動を拒否するとき打つコマンドを stderr に出すこと、デスクトップ版の起動前の移行が `migrate` と同じ入力で未移行のホームを起動できる形にすること
- `src/server/gkill/main/gkill/main_test.go` — デスクトップ版が `InitGkillServerAPI` より先に `migrate` を流すこと、起動の失敗を `gkill_log.Fatal` で黙って終わらせず窓で見せること（ソース走査）
