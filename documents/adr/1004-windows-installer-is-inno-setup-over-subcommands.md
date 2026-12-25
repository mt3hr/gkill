# ADR-1004: Windows インストーラーは Inno Setup の画面だけを持ち、処理は gkill_server のサブコマンドに置く

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-29 |
| Sources | [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md) / [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / [ADR-0714](0714-plugin-config-is-admin-only.md) / [ADR-0904](0904-release-builds-plugins-and-installer.md) / `.claude/skills/gkill-cli-ops/SKILL.md`「Two Deployment Modes」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/installer/windows/gkill.iss`（画面と呼び出し・7言語の文言）/ `src/server/gkill/main/common/setup.go`（インストール後の手順と順序）/ `src/server/gkill/main/common/autostart.go` / `src/server/gkill/main/common/plugin_install.go` / `src/server/gkill/main/gkill_launcher/`（窓なしの起動用 exe）/ `src/tools/build_windows_installer.mjs`（ビルド） |

## Context

gkill を友人に試してもらうとき、今の配布物は exe を zip に入れただけで、次をすべて手動でやってもらうことになる。
- インストール先を決める
- 起動のしかたを覚える
- 初回登録画面で管理者とユーザーを作る
- プラグインを利用者ごとのフォルダへ置く
- 自動起動を設定する

「初回の導線を良くしたい」が目的で、優先するのは**利用者にとっての馴染み深さ**と**保守性**（実装は AI に任せるので学習コストは考えない）。

インストーラーが受け持つ流れ:
1. 「クイックインストール」か「詳細設定」かを選ぶ
2. アカウントを作る
   - クイック: デフォルトの利用者と管理者を作り、同じ PC からだけ使える形ですぐ立ち上げる
   - 詳細: アカウント名とパスワード、管理者名とパスワード、入れるプラグインを選ぶ
3. 自動起動を登録する
4. インストール済みならバージョンを比べ、修復・更新・プラグインの追加削除・アンインストールを選ばせる
5. 完了後に gkill を開く

## Decision

**画面は Inno Setup、処理はすべて gkill_server のサブコマンドに置く。インストーラーのスクリプト（Pascal）には処理を書かない。**

- **利用者単位でインストールする**: インストール先は `%LOCALAPPDATA%\Programs\gkill`。UAC の確認は出さず、アンインストールの登録は HKCU に置く
- **自動起動はログイン中の Windows 利用者で、ログオン時タスクにする**: Windows サービスにはしない。タスクの登録・解除は `schtasks /Create /XML` で、管理者権限は要らない
- **処理はサブコマンドにする**。インストーラーは呼んで結果を見せるだけ
  - `setup`: アカウントの作成（クイック／詳細）と、パスワードなしのフラグ（ADR-0715）を付ける
    - 起動中のサーバの既存 API（`set_new_password` / `login` / `add_user` ほか）を呼び出す HTTP クライアントにする
    - `update_cache` / `add_tag` と同じ型で、DB を直接書かない
    - クイックではパスワードを乱数で設定して捨てる（未設定のままにしない。理由は ADR-0715 の Consequences）
  - `plugin`: 選んだプラグインを利用者ごとのフォルダ（`$GKILL_HOME/plugins/<利用者>/<名前>/`）へ置く・外す
  - `autostart`: ログオン時タスクの登録・解除
  - `migrate`: データ構造の更新（ADR-0224）。**DB を直接扱う唯一の例外。** サーバを止めた状態で動く（稼働中なら止まる）ので、HTTP クライアントにはできない
  - `version`: バージョンを返す。既存
- **プラグインの細かい設定（読み込み元のパスなど）はインストーラーに持たない。** gkill の既存のプラグイン設定画面（管理者だけ。ADR-0714）に任せる。
  ログイン中の利用者として動くので、`~` から始まるデフォルトの読み込み元はそのまま使える
- **2回目以降の起動**: `gkill_server version` でバージョンを比べ、修復（同じバージョン）・更新（違うバージョン。更新では `migrate` を呼ぶ）・プラグインの追加削除・アンインストールを選ばせる
  - アンインストールでは、記録データ（`$HOME/gkill` 配下）を消すかどうかを選ばせる。デフォルトは消さない
- **完了後はデフォルトのブラウザで gkill を開く**

### 実装で決めたこと（2026-11-30、段階3）

上の決定から、実装の段階で次のように具体化した。

- **`setup` は、ファイルをコピーしたあとの手順を全部まとめて行う。** 決定ではアカウントの作成だけだったが、
  「止める → migrate → タスクの登録 → プラグインを揃える → 起動 → 応答を待つ → アカウント」の順序そのものが処理なので、
  Pascal に持たせず Go に置いてテストで固めた（`setup_test.go`）。`plugin` と `autostart` は単独のサブコマンドとしても残す（保守とアンインストール）
- **インストーラーの呼び出しは3つだけ**: ファイルをコピーする前の `autostart stop`、コピーした後の `setup` 1回、アンインストール時の `autostart unregister`
- **起動はランチャ `gkill_launcher.exe` 経由**（ウィンドウを出さない。利用者の決定）。同じフォルダの `gkill_server.exe` をウィンドウを出さずに起動し、
  標準出力と標準エラーを `$GKILL_HOME/logs/gkill_server_console.log` へ書く（起動拒否の理由が残る）。起動直後に失敗で終わったら、ログの末尾をメッセージボックスで見せる。
  サーバはジョブオブジェクト（最後のハンドルが閉じたら中を止める）に入れるので、`schtasks /End` でランチャが止まると、サーバとプラグインもまとめて止まる
- **入っているバージョンは、Inno のアンインストール情報（HKCU の `DisplayVersion`）から読む。** `gkill_server version` の出力を Pascal で解析するより問題が起きる所が少ない
- **プラグインの選択は Inno 標準の「コンポーネントの選択」画面**（種類は「クイック」と「カスタム」）。独自の画面はアカウントの1枚だけ。
  選ばれたコンポーネントは `setup --components` へそのまま渡し、名前を取り出すのは Go 側
- **クイックの利用者 ID は Windows の利用者名**（小文字。使えない形や `admin` と重なるときは `user`）。**クイックはプラグインを入れない**（利用者の決定）
- **カスタムのパスワードはコマンドラインに載せない。** インストーラーの一時フォルダの入力ファイル（`key=value`）で渡し、`setup` が読んだら消す
- **フラグ（ADR-0715）は、その実行で用意したアカウント（作ったもの・パスワードが未設定だったもの）にだけ付ける。** 修復で、管理者が後から外したフラグを戻さない
- 管理者のセッションは、既存の自己発行セッション（`issueLocalAdminSession`。`update_cache` と同じ）で取る。クイックは admin のパスワードを乱数にして捨てるので、修復で入り直す手段はこれしかない。
  パスワードの設定はその利用者のセッションを全部消すので、admin のパスワードを設定した後に作り直す
- インストーラーの文言は gkill と同じ 7言語（ja・en・zh・ko・es・fr・de）。画面の部品の訳は Inno 同梱の公式訳を使い、同梱の無い中国語（簡体）だけは Inno の元リポジトリの非公式訳を `src/installer/windows/languages/` にコピーして使う（翻訳者の連絡先のメールアドレスだけ除く）。gkill が足した文言は、どの言語にも全部そろっていることをテストで確かめる（欠けると Inno は何も知らせずに英語のデフォルトで出す）
- 試験用の隠し引数（`/GKILLHOME=` `/GKILLADDRESS=` `/GKILLTASK=` `/GKILLACCOUNTFILE=` `/GKILLMAINT=` `/GKILLAI=` `/GKILLTOOLS=` `/GKILLSEMANTICTASK=`）で、ホーム・ポート・タスクを分けて同じ PC で試せる。
  ただしアンインストールの登録（AppId）とスタートメニューのショートカットは分かれない。gkill を使っている PC で通しを確かめるなら VM で行う

## Rejected alternatives

- **Go 製のセットアップ exe がブラウザでウィザードを出す** — ビルドが WSL で完結し、完了時にもうブラウザが開いている利点はあった。
  採らなかったのは、利用者から見て「インストーラー」に見えないため。VS Code や Git for Windows と同じ Inno Setup の画面のほうが、初めての人にも何が起きているか分かる

- **WiX（MSI）** — 修復・更新が OS の標準どおりになる利点はあった。採らなかったのは、アカウント入力やプラグイン選択のような独自の画面を作るのが苦手なため

- **NSIS** — Linux でもビルドでき、見た目は Inno Setup と同程度。採らなかったのは、独自の画面とスクリプトの保守性で Inno Setup に劣るため

- **アカウント作成や移行の処理を Inno Setup の Pascal で書く** — JSON と HTTP を Pascal で扱うことになり、テストできない場所に処理が増える。
  Windows 以外へ同じ処理を届けることもできない

- **Windows サービス（LocalSystem）として動かす** — 自分の本番がサービスで動いている前例はある。採らなかったのは次の理由。
  - `$HOME` がシステム用のプロファイルを指すので、プラグインのデフォルトの読み込み元（`~/.claude/projects`、`~/.codex/sessions`、VRChat の `AppData` など）がすべて見つからなくなる
  - 利用者の PATH が見えないので、ffmpeg などの外部コマンドも見つからない
  - 登録に管理者権限が要る

- **サブコマンドが DB を直接書く** — API が持つ検証（管理者権限、利用者 ID の重複、データの保存先の初期化）を通らず、同じ処理を2か所に持つことになる。
  例外は、起動中のサーバへログインする前に要るもの（初回の管理者のリセットトークン）を読むところだけで、これは既存の `reset_password` と同じ扱いにする

- **プラグインの設定画面をインストーラーにも持つ** — プラグインを足すたびに、gkill の設定画面とインストーラーの両方を直すことになる

## Consequences

**サブコマンドは、何度実行しても同じ結果になるようにする。** 修復はインストールと同じ手順をもう一度実行するので、既にあるアカウント・プラグイン・タスクで失敗してはいけない。

**Windows の利用者ごとにインストールが要る。** 同じ PC の別の Windows 利用者は、自分でもう一度インストールする（データの保存先も利用者ごとに分かれる）。

**署名の無い exe には SmartScreen の警告が出る。** 方式によらない。コード署名は別途の判断。

**ffmpeg は当面入れない。** 動画の変換と一部のサムネイルが使えないまま配る。
2026-12-16 追記: 配布物に入れないのは変えずに、後から `install_tools` で入れられるようにした（[ADR-1006](1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。

**追加ツール（ffmpeg）で、呼び出しが3つ増えた（2026-12-16 追記、[ADR-1006](1006-install-tools-puts-ffmpeg-under-gkill-home.md)）。**
- 「追加ツール」のページを出す直前の `install_tools --list`、`setup` が成功した後の `install_tools <名前> --ignore_path`（外すときは `--remove`）、アンインストールの最後の `install_tools all --remove`
- `setup` の中では呼ばない。ダウンロードが長いので、その間 gkill が止まったままになるため。失敗しても gkill のインストールは成功のままにし、理由とやり直し方を画面に出す
- 更新・修復と無人実行では触らない。保守では「追加ツールを入れる・外す」を選んだときだけ
- 新しく入れるときのページには、PC で使える ffmpeg がもうあれば ffmpeg を出さない
- （2026-12-22 追記、[ADR-1009](1009-install-tools-all-installs-everything.md)）vips も選べるようにした。`install_tools all` が全部を指すようになり、アンインストールの `install_tools all --remove` で画像用のモデルも消える（前は残っていた）

**意味検索のモデルと、そのデータを毎日作るタスクも同じページで選ぶ（2026-12-16 追記、[ADR-1006](1006-install-tools-puts-ffmpeg-under-gkill-home.md)・[ADR-1007](1007-daily-task-prepares-semantic-cache.md)）。** 呼び出しが2つ増えた。
- ページを出す直前の `autostart status`（毎日のタスクが登録済みかを見る）と、モデルを入れた後の `autostart register_semantic_cache`（外すときは、モデルを外す前に `unregister_semantic_cache`）
- 「毎日作る」はモデルの下の子のチェック。モデルを選ぶと一緒にオンになり、子だけを外せる。モデルを外すと子も外れる（Inno のチェックの親子関係だけで、Pascal に条件を書かない）
- 無人実行は `/GKILLTOOLS=ffmpeg|vips|semantic|semantic_image|all|none` と `/GKILLSEMANTICTASK=on|off`。どちらも渡さなければ触らない
- 止める・消すのは増やしていない。`autostart stop` と `autostart unregister` が両方のタスクを対象にする

**AI アプリへの MCP 登録で、呼び出しが3つ増えた（[ADR-1005](1005-installer-registers-gkill-to-ai-clients.md)）。** AI 連携のページを出す直前の `ai_clients detect`、上書きとアンインストールの前の `ai_clients stop`（AI アプリが起動した gkill を止める。2026-12-10 追記）、アンインストール時の `ai_clients remove --managed`。判定は Go 側に置き、この ADR の決め方を守っている。

**クイックは、もう一般の利用者がいればアカウントを作らない（2026-12-23 追記）。**
- 初めは、入っているバージョンがアンインストール情報に無ければ、いつも新規としてアカウントを作っていた。zip 版や gkill.exe から移る人もここに当たる。
  Windows の利用者名と今の利用者 ID が違うと別のアカウントができ、フラグ（ADR-0715）が付くのはそちらだけなので、gkill を開くたびに記録の無いアカウントへ自動でログインしていた
- `setup --account quick` は、有効な一般の利用者がいれば、アカウント・パスワード・フラグ・管理者のどれも変えない。1人ならプラグインの入れ替え先もその人にし、2人以上ならプラグインに触らない
- 今いる利用者は移行の前に読む（何かを変える前に決めるため）。古い形の account.db も読めるように、どのバージョンにもある列だけを読み取り専用で読む
- 今いる利用者が相手のときは、選ばれなかった同梱プラグインを外さない（カスタムも同じ）。選択の画面は何が入っているかを知らず、外すと設定ごと消えるため
- 呼び出しが1つ増えた。最初のページを出す直前の `setup detect` で、今のアカウントをそのまま使うことを知らせ、カスタムの入力欄に今の利用者 ID を入れておく
- 採らなかった案: 今あるアカウントが1人ならフラグを付けて自動でログインさせる — パスワードで守っていた人の設定を、聞かずに弱めることになる。
  マニュアルで「カスタムで同じ ID を入れる」と案内するだけにする — おすすめと書いてあるほうを選ぶと問題が起きるままになる
- フラグの無いアカウントでは、AI アプリからの stdio の MCP（ADR-0638）は資格情報なしで使えない。管理者がアカウント管理でフラグを付けると使える

**アカウントの用意は、作成 → フラグ → パスワードの順で行う（2026-12-24 追記）。**
- 初めは 作成 → パスワード → フラグ の順だった。途中で失敗してやり直すと、作成済みのアカウントを「前からある利用者」と見なしてフラグを付けず、乱数のパスワードだけが残って誰も入れなかった
- パスワードを最後にすると、「パスワードが未設定」が「まだ用意が終わっていない」の意味になり、やり直しで続きから用意できる。用意が終わったアカウントの設定は、やり直しても変えない
- 採らなかった案: 作った利用者の名前を別のファイルに書いて覚える — account.db だけで分かることを2か所に持つと、食い違ったときにどちらが正しいか決められない

**インストーラーのスクリプトは画面と呼び出しだけを持つ。** 処理を足したくなったら、サブコマンド側へ足してテストで固める。
Pascal に分岐が増えていたら、この ADR に反している。

**配るのは `npm run release` が作ったものだけ（ADR-0904）。** `npm run build_windows_installer` を単独で実行したものはテスト済みゲートを通らないので配らない（`build/installer/` に置くだけ）。

## Evidence

実測なし — 配布形態の判断。

決めたときの配布物と初回の流れ（コード由来）:
- `npm run release` の出力は、`gkill.exe` / `gkill_server.exe` を zip に入れたものと APK だけ。インストーラーもプラグインも含まない（`package.json`）
- アカウントが0件で起動すると、パスワード未設定の `admin` が自動で作られ、同じ PC からの最初のアクセスは初回登録画面へ誘導される（`src/server/gkill/api/gkill_server_api/gkill_server_api.go`・`src/server/gkill/api/gkill_server_api/utils.go`）
- `update_cache` / `add_tag` は起動中サーバの HTTP クライアントとして作られている（`.claude/skills/gkill-cli-ops/SKILL.md`）
- サブコマンドの登録は `src/server/gkill/main/gkill_server/main.go`、パスワードの再発行（`reset_password`）は `src/server/gkill/main/common/password_admin.go`

## Related tests

- `src/server/gkill/main/common/setup_test.go` — 新規のクイックの手順の順序（止める→移行→登録→起動→待つ→admin のフラグ→admin のパスワード→利用者の作成→フラグ→パスワード）、途中で失敗したあとのやり直しで続きから用意できること、2回目はアカウントへの書き込みが1本も無く外したフラグを戻さないこと、カスタムで admin が設定済みなら管理者パスワードを無視すること、保守（keep）はアカウントに触らないこと、入力の誤りでは何も変えずに入力ファイルも消すこと、利用者 ID の整え方、一般の利用者がもういればクイックが何も作らず変えないことと、その人のプラグインを消さないこと
- `src/server/gkill/dao/account/account_schema_migration_test.go` — 移行の前の account.db からも、書き換えずに今いる利用者を読めること
- `src/server/gkill/main/common/plugin_install_test.go` — 入れ替えで利用者の設定（config.json）を残すこと、選択に揃える・同梱でないものに触らない・keep は入っているものだけ、一覧に無い名前では何も入れないこと、コンポーネントの並びから名前を取り出すこと
- `src/server/gkill/main/common/autostart_test.go` — タスクの XML の要点（ログオン時・対話トークン・最小権限・時間の上限なし・電池の条件なし）、UTF-16 の XML を書いて消すこと、無いタスクの解除が成功すること、止めてから消す順序、待ち受けたままなら失敗すること
- `src/server/gkill/main/gkill_launcher/launcher_args_test.go` — ログの保存先をサーバと同じホームにすること
- `src/tools/__tests__/windows_installer.test.mjs` — 言語が gkill と同じ 7言語で、どの言語にも全部の文言と同じ数の差し込みがあること、`gkill.iss` が呼ぶサブコマンドがすべて登録済みであること、`[Code]` に処理が無いこと、追加ツールを入れる・外すのは選んだときだけで `setup` が成功した後であること、`--task_name` をそれに対応していないサブコマンドへ渡さないこと、パスワードをコマンドラインに載せないこと、生成するプラグインの一覧
