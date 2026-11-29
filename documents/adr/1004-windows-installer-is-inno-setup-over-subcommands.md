# ADR-1004: Windows インストーラーは Inno Setup の画面だけを持ち、処理は gkill_server のサブコマンドに置く

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-29 |
| Sources | [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md) / [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / [ADR-0714](0714-plugin-config-is-admin-only.md) / [ADR-0904](0904-release-builds-plugins-and-installer.md) / `.claude/skills/gkill-cli-ops/SKILL.md`「Two Deployment Modes」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | なし — 未実装。実装時にインストーラーのスクリプトとサブコマンドの登録場所に置く |

## Context

gkill を友人に試してもらうとき、今の配布物は exe を zip に入れただけで、次をすべて手でやってもらうことになる。
- 置き場所を決める
- 起動のしかたを覚える
- 初回登録画面で管理者とユーザーを作る
- プラグインを利用者ごとのフォルダへ置く
- 自動起動を仕込む

「初回の導線を良くしたい」が目的で、優先するのは**利用者にとっての馴染み深さ**と**保守性**（実装は AI に任せるので学習コストは考えない）。

インストーラーが受け持つ流れ:
1. 「クイックインストール」か「詳細設定」かを選ぶ
2. アカウントを作る
   - クイック: 既定の利用者と管理者を作り、同じ PC からだけ使える形ですぐ立ち上げる
   - 詳細: アカウント名とパスワード、管理者名とパスワード、入れるプラグインを選ぶ
3. 自動起動を登録する
4. インストール済みなら版を比べ、修復・更新・プラグインの追加削除・アンインストールを選ばせる
5. 完了後に gkill を開く

## Decision

**画面は Inno Setup、処理はすべて gkill_server のサブコマンドに置く。インストーラーのスクリプト（Pascal）には処理を書かない。**

- **利用者単位でインストールする**: 置き場所は `%LOCALAPPDATA%\Programs\gkill`。UAC の確認は出さず、アンインストールの登録は HKCU に置く
- **自動起動はログイン中の Windows 利用者で、ログオン時タスクにする**: Windows サービスにはしない。タスクの登録・解除は `schtasks /Create /XML` で、管理者権限は要らない
- **処理はサブコマンドにする**。インストーラーは呼んで結果を見せるだけ
  - `setup`: アカウントの作成（クイック／詳細）と、パスワードなしの印（ADR-0715）を付ける
    - 起動中のサーバの既存 API（`set_new_password` / `login` / `add_user` ほか）を叩く HTTP クライアントにする
    - `update_cache` / `add_tag` と同じ型で、DB を直接書かない
    - クイックではパスワードを乱数で設定して捨てる（未設定のままにしない。理由は ADR-0715 の Consequences）
  - `plugin`: 選んだプラグインを利用者ごとのフォルダ（`$GKILL_HOME/plugins/<利用者>/<名前>/`）へ置く・外す
  - `autostart`: ログオン時タスクの登録・解除
  - `migrate`: データ構造の更新（ADR-0224）。**DB を直接扱う唯一の例外。** サーバを止めた状態で動く（稼働中なら止まる）ので、HTTP クライアントにはできない
  - `version`: 版を返す。既存
- **プラグインの細かい設定（読み込み元のパスなど）はインストーラーに持たない。** gkill の既存のプラグイン設定画面（管理者だけ。ADR-0714）に任せる。
  ログイン中の利用者として動くので、`~` から始まる既定の読み込み元はそのまま効く
- **2回目以降の起動**: `gkill_server version` で版を比べ、修復（同じ版）・更新（違う版。更新では `migrate` を呼ぶ）・プラグインの追加削除・アンインストールを選ばせる
  - アンインストールでは、記録データ（`$HOME/gkill` 配下）を消すかどうかを選ばせる。既定は消さない
- **完了後は既定のブラウザで gkill を開く**

## Rejected alternatives

- **Go 製のセットアップ exe がブラウザでウィザードを出す** — ビルドが WSL で完結し、完了時にもうブラウザが開いている利点はあった。
  採らなかったのは、利用者から見て「インストーラー」に見えないため。VS Code や Git for Windows と同じ Inno Setup の画面のほうが、初めての人にも何が起きているか分かる

- **WiX（MSI）** — 修復・更新が OS の作法どおりになる利点はあった。採らなかったのは、アカウント入力やプラグイン選択のような独自の画面を作るのが苦手なため

- **NSIS** — Linux でもビルドでき、見た目は Inno Setup と同程度。採らなかったのは、独自の画面とスクリプトの保守性で Inno Setup に劣るため

- **アカウント作成や移行の処理を Inno Setup の Pascal で書く** — JSON と HTTP を Pascal で扱うことになり、テストできない場所に処理が増える。
  Windows 以外へ同じ処理を届けることもできない

- **Windows サービス（LocalSystem）として動かす** — 自分の本番がサービスで動いている前例はある。採らなかったのは次の理由。
  - `$HOME` がシステム用のプロファイルを指すので、プラグインの既定の読み込み元（`~/.claude/projects`、`~/.codex/sessions`、VRChat の `AppData` など）がすべて空振りする
  - 利用者の PATH が見えないので、ffmpeg などの外部コマンドも見つからない
  - 登録に管理者権限が要る

- **サブコマンドが DB を直接書く** — API が持つ検証（管理者権限、利用者 ID の重複、データ置き場の初期化）を迂回し、同じ処理を2か所に持つことになる。
  例外は、起動中のサーバへ入る前の鍵（初回の管理者のリセットトークン）を読むところだけで、これは既存の `reset_password` と同じ扱いにする

- **プラグインの設定画面をインストーラーにも持つ** — プラグインを足すたびに、gkill の設定画面とインストーラーの両方を直すことになる

## Consequences

**サブコマンドは冪等にする。** 修復はインストールと同じ手順をもう一度走らせるので、既にあるアカウント・プラグイン・タスクで失敗してはいけない。

**Windows の利用者ごとにインストールが要る。** 同じ PC の別の Windows 利用者は、自分でもう一度インストールする（データ置き場も利用者ごとに分かれる）。

**署名の無い exe には SmartScreen の警告が出る。** 方式によらない。コード署名は別途の判断。

**ffmpeg は当面入れない。** 動画の変換と一部のサムネイルが効かないまま配る。

**インストーラーのスクリプトは画面と呼び出しだけを持つ。** 処理を足したくなったら、サブコマンド側へ足してテストで固める。
Pascal に分岐が増えていたら、この ADR に反している。

**この ADR はまだテストで守られていない（未実装）。** 実装時に、サブコマンドの冪等性と、既存 API の呼び出し順をテストで固定し、Related tests へ足す。

## Evidence

実測なし — 配布形態の判断（未実装）。

今の配布物と初回の流れ（コード由来）:
- `npm run release` の出力は、`gkill.exe` / `gkill_server.exe` を zip に入れたものと APK だけ。インストーラーもプラグインも含まない（`package.json`）
- アカウントが0件で起動すると、パスワード未設定の `admin` が自動で作られ、同じ PC からの最初のアクセスは初回登録画面へ誘導される（`src/server/gkill/api/gkill_server_api/gkill_server_api.go`・`src/server/gkill/api/gkill_server_api/utils.go`）
- `update_cache` / `add_tag` は起動中サーバの HTTP クライアントとして作られている（`.claude/skills/gkill-cli-ops/SKILL.md`）
- サブコマンドの登録は `src/server/gkill/main/gkill_server/main.go`、パスワードの再発行（`reset_password`）は `src/server/gkill/main/common/password_admin.go`

## Related tests

なし — 未実装。実装時に足す。
