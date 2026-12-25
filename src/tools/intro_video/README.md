# intro_video — 導入動画の撮影パイプライン

gkill の導入動画（セットアップ編・できること編・AI 連携編。日本語と英語）を、台本から自動で撮り直すための道具。
撮影はすべて VirtualBox の VM の中で行い、VM の Edge と Windows を**本物のマウスとキーボード**で操作して、
VM の中の ffmpeg で録画する。
`npm test` には入れない（VM と VirtualBox が要るため）。純粋関数のテストだけが `test_tools` に入る
（`src/tools/__tests__/intro_video.test.mjs`）。動画・音声・VM の作業ファイルは `build/video/` に出す（追跡しない）。

3本とも ja / en で撮影と合成まで済んでいる（リポジトリに置いた動画は `documents/video/`）。撮影と読み上げの結果（`build/video/takes/`・
`build/video/tts/`）が残っていれば、撮り直さずに全部の動画と YouTube 用の一式を作り直せる:

```powershell
npm run intro_video_compose -- --all
```

```powershell
npm run intro_video_youtube
```

**gkill を GitHub に公開するたびに、直後に全部を撮り直す**（画面を変えていなくても）。リリース全体の中の位置とチェックリストは
[gkill-release](../../../.claude/skills/gkill-release/SKILL.md)、撮り方は下の「公開したバージョンを撮る」。上の「撮り直さずに作り直せる」は、
字幕や合成だけを直したときのためのもので、リリースの撮り直しの代わりにはならない。

## ファイル

| ファイル | 中身 |
|---|---|
| `create_vm.mjs` | `npm run intro_video_vm -- <サブコマンド>`。VM を作る（`create`）・入力エージェントと設定を入れる（`setup`）・スナップショットを取る（`snapshot`）・画面を保存する（`screenshot`） |
| `capture_vm.mjs` | `npm run intro_video_capture -- --script <名前> --lang ja\|en`。スナップショットを戻して起動し、台本の1テイクを読み上げの長さに合わせて録画して `build/video/takes/<名前>/<lang>/` に `take.mkv`・`timeline.json`・`cursor.json` を置く。`--sample_data <gkill_sample_data_<バージョン>.zip>` を付けると、撮る直前に VM の中のサンプルデータをその zip で入れ替える（スナップショットのサンプルデータは作ったときのバージョンのまま。公開したバージョンを映すときは、公開したリリースからダウンロードした zip を渡す。入ったバージョンは `timeline.json` の `sampleData` に残る） |
| `vm_commands.mjs` | VM のデフォルト値（`VM_DEFAULTS`）・入力エージェントのバージョン（`AGENT_VERSION`）・VBoxManage と VM の中の ffmpeg の引数・入力エージェントを入れ替える PowerShell の組み立て（純粋関数） |
| `vbox.mjs` | VBoxManage を呼ぶ処理・条件を満たすまで待つ `waitFor`・VM の停止と電源断 |
| `file_desk.mjs` | ファイル受け渡しサーバー。VM が NAT のゲートウェイ越しに HTTP で、入力エージェントと ffmpeg を取りに来て、録画を置いていく |
| `agent_client.mjs` | 入力エージェントへの TCP 接続（応答が無ければ時間切れで止める）と、台本から使う入力の道具（`input.click(locator)` など） |
| `motion.mjs` | マウスの軌跡・要素の矩形から画面座標への換算（純粋関数） |
| `tts.mjs` | `npm run intro_video_tts -- --lang ja\|en\|all`。説明文を字幕の区切りごとに読み上げ、`build/video/tts/<lang>/` に場面ごとの WAV と `manifest.json` を置く |
| `narration.mjs` | 声の選定（`VOICES`）・読みの辞書の置き換え・作り直しを判定するキー・場面を待つ長さ・音声と字幕を置く時刻（純粋関数） |
| `wav.mjs` | 16 ビット PCM の WAV の読み書き・間を挟んだ連結・無音の上への配置（純粋関数） |
| `host_hypervisor.mjs` | ホストの Windows のハイパーバイザーの状態を読み、VM を動かすコマンドの前（動いていれば止め方を出して止める）と後（戻し方）に知らせる |
| `compose.mjs` | `npm run intro_video_compose -- --take <名前> --lang ja\|en`。撮影の出力と読み上げの結果から、`build/video/out/<名前>/<lang>/` に字幕を埋め込まない mp4・埋め込んだ mp4・SRT・コンタクトシートを作る。`--join <動画>` で合成済みのテイクを1本につなぎ、末尾のクレジットの画面と、YouTube のチャプターの時刻表（`<動画>.<lang>.chapters.txt`）も付ける。`--all` で全部のテイクの合成とつなぎを ja / en とも行う |
| `credits.mjs` | 動画の末尾に付けるクレジットの画面（作者・リポジトリの URL・読み上げの声の表記）と、つなぐ部品のエンコードの設定の比較（純粋関数） |
| `youtube.mjs` | `npm run intro_video_youtube -- --lang ja\|en\|all`（デフォルトは all）。つないだ動画から、YouTube へ上げる一式（字幕を埋め込まない mp4・SRT・タイトル・概要欄・再生リストの文面）を `build/video/youtube/<lang>/` に書き出す |
| `subtitles.mjs` | 説明文を字幕の区切りに分け、SRT と埋め込み用の ASS に書く（純粋関数） |
| `cursor.mjs` | マウスの記録から各コマのカーソルの位置とクリックのマークを求め、ffmpeg の sendcmd の命令にする（純粋関数） |
| `narration/` | 説明文（`ja.json` / `en.json`。場面 ID → 文。無音の場面は `""`）と読みの辞書（`reading.ja.json` / `reading.en.json`）、チャプターの見出し（`chapters.ja.json` / `chapters.en.json`）、YouTube のタイトル・概要欄・再生リストの文面（`youtube.ja.json` / `youtube.en.json`） |
| `sample_data.mjs` | 台本の前処理から、VM の中でサンプルデータを起動して記録ビューまで開く `openSampleData` |
| `setup_wizard.mjs` | インストーラーの「追加ツール」のページを、出ても出なくても通る `passToolsPage`（1本目と3本目の台本が使う） |
| `timeline.mjs` | 場面の開始・終了時刻の記録・場面を順に実行する `runScenes`・録画の最初のコマにそろえる `alignToRecording` |
| `scripts/` | 台本。1ファイル1テイク（`smoke.mjs` はステップ1の試し撮り、`v1_setup.mjs` は1本目のセットアップ編、`v1_hook.mjs` は1本目の冒頭部分、`v2_tour.mjs` は2本目のできること編、`v3_ai.mjs` は3本目の AI 連携編） |
| `vm/agent.ps1` | VM の中の入力エージェント。サインインのたびに起動し、ホストから 1行1件の JSON を受けてマウス・キーボード・UI Automation・録画（ffmpeg）を扱う |
| `vm/boot.ps1` | VM の起動のたびに SYSTEM で実行される管理者の設定（ファイアウォール・CDP の中継・自動サインイン・入力エージェントのタスク・通知や更新の停止・Edge のポリシー） |
| `vm/setup_user.ps1` | 撮影用の利用者の設定（マウスポインターの大きさ・拡大率 100%・通知とおすすめ・アニメーション） |

`vm/*.ps1` は Windows PowerShell 5.1 で読ませるので、BOM 付きの UTF-8 で保存する（BOM が無いと日本語のコメントを
ANSI として読み、まれに構文エラーになる）。

## 仕組み

```
ホスト                                       VM（Windows 11 評価版・日本語）
capture_vm.mjs ──CDP（127.0.0.1:47012）──→ portproxy :9223 → Edge のリモートデバッグ 127.0.0.1:9222
   │                                          要素の位置と状態を取る（クリックは CDP で送らない）
   ├──TCP（127.0.0.1:47011）──────────────→ agent.ps1（SendInput・UI Automation・Edge の描画領域の矩形・
   │                                          録画の ffmpeg の開始と停止・録画中のマウスの記録）
   └─ file_desk.mjs（127.0.0.1:47013）←HTTP── 10.0.2.2:47013（入力エージェントと ffmpeg を取りに来る・録画を置く）
VBoxManage ── スナップショット・起動・電源断
```

- 要素をクリックするときは、Playwright で要素の矩形（CSS px）を取り、入力エージェントから Edge の描画領域の画面上の矩形を取って
  画面座標に換算し、本物のマウス入力（SendInput）で動かして押す。ホバーなどの反応が利用者の操作と同じに録れる
- 録画は VM の中の ffmpeg（gdigrab）で、可逆の `take.mkv` に録る。圧縮は合成のときにやり直す。VirtualBox の録画は、
  ホストが描くカーソルを映さず、Hyper-V の上では画面の更新も届かなかったので使わない
- **録画にはカーソルを描かない。** gdigrab は Windows 11 のカーソルを細い線のかけらに崩して描き、カーソルを別に
  受け取れる ddagrab は 3D の無い VM で起動しなかった。入力エージェントが録画中のマウスの位置・押下・文字入力の始まりを
  `cursor.json` に記録し、合成のときにカーソルを重ねる（大きさやクリックのマークも選べる）
- 待つのは条件（要素が現れる・入力エージェントが応答する）。場面の長さだけは `holdMs`（読み上げの長さ + 前後の間）まで延ばす。
  入力エージェントへの問い合わせには時間切れがある（VM の中の Windows が固まると応答は二度と来ないので、待ち続けない）
- VM の時計はホストと自動では合わない。撮影スクリプトが、起動した後に今の時刻（`--date` があればその日付）へ合わせる。
  動いたまま取ったスナップショット（`claude_max` など）は時計が取った日に戻り、何日もずれたままだと Claude Desktop が画面を読み込まない。
  時計が進むと Windows Update が動き出して VM が重くなるので、合わせる前に VM の中の Windows Update を更新元へつながらなくする
- 場面の時刻はホストで測る。VM の時計は `--date` で変わることがあるので、時刻としては使わない。
  ただし録画のコマの時刻と入力エージェントのマウスの記録は、どちらも VM の中の同じ時計なので、ホストが最初のコマの時刻を
  読んで差を取り、`timeline.json` と `cursor.json` を「録画の最初のコマ = 0 ms」にそろえる（`alignToRecording`）。
  入力エージェントが録り始めに気づくのはエンコーダーの遅れの分（試し撮りで 0.5 秒前後）だけ遅いので、その分をずらす
- 入力エージェントはバージョン（`AGENT_VERSION`）を持つ。スナップショットの入力エージェントが古ければ、撮影の前にファイル受け渡しサーバーから入れ替える
  （古い入力エージェントの `start_process` で入れ替えの PowerShell を実行する）。`agent.ps1` の命令を変えたらバージョンを上げる
- ffmpeg はホストの PATH にあるもの（または環境変数 `INTRO_VIDEO_FFMPEG_DIR` のフォルダ）を、DLL ごと VM に渡す。
  VM の中で初めて起動したときは、録り始めるまで数十秒かかることがある（置いたばかりの DLL の検査とみられる）
- 入力エージェントと CDP の受信ポートは、ホスト側は `127.0.0.1` だけで受け（NAT のポート転送）、VM の中は NAT のゲートウェイ
  `10.0.2.2` からの接続だけを通す
- 管理者の設定は `boot.ps1`（SYSTEM の起動時タスク）に置く。`guestcontrol` で実行する処理は UAC で権限を下げられるため。
  起動時タスクは無人インストールの後処理（`--post-install-command`）が登録する
- 無人インストールの応答ファイルは、VirtualBox 付属のひな形を `customizeUnattendedTemplate`（`vm_commands.mjs`）で書き換えて
  `--script-template` で渡す。ひな形どおりだと後処理（Guest Additions と起動時タスク）を初回サインインで実行するが、
  Windows 11 の新しいバージョンではこれが実行されず、利用者も管理者グループに入らなかった。後処理は specialize フェーズ（SYSTEM）へ移し、
  管理者への追加は `boot.ps1` が起動のたびに確かめる

## Edge の外の画面を操作する

1本目（セットアップ編）は、エクスプローラー・インストーラー・SmartScreen など Edge の外の画面を操作する。

- 入力エージェントの `uia_find` / `uia_list` で UI Automation の要素を探す。ウィンドウは `window`（名前の完全一致）か `windowMatch`（正規表現）、
  要素は `name` か `nameMatch` と `controlType` で指定する。Edge のウィンドウの名前にはゼロ幅の空白が入るので、`'Edge$'` のように末尾で合わせる。
  Inno Setup の部品は種類が `Pane` で見える
- UI Automation から見えないウィンドウ（SmartScreen・「開いているファイル - セキュリティの警告」・Windows ファイアウォールの確認）は、
  言語ごとに決めた画面座標を押す（台本の `FIXED_POINTS`。VM の画面の大きさが決まっているので座標も決まる）。
  これらのウィンドウは出るまでの時間が毎回違う（数秒〜十数秒）ので、決まった時間は待たない。出たかどうかは、前面のウィンドウの名前
  （入力エージェントの `foreground`）か、ウィンドウの中の1点の色（`pixel`。SmartScreen は前面のウィンドウの名前が空になる）で確かめる。
  ファイアウォールの確認が開いている間は、VM の中の PowerShell がファイル受け渡しサーバーへ送れない
- インストーラーの「追加ツール」（ffmpeg・意味検索のモデル）のページは、意味検索のモデルが並ぶバージョンからは必ず出る（v1.1.14 までのリリースでは出ない）。`passToolsPage`（`setup_wizard.mjs`）が、
  ページの見出しと「インストール」ボタンの先に出たほうを見て、ページなら少し見せてから何も選ばずに「次へ」を押す。
  説明文（`narration/`）はこのページに触れていない。触れるように直すと読み上げのキーが変わるので、1本目と3本目は撮り直しになる
- 入力エージェントは管理者の権限で動くので、そこから Edge を起動すると Edge も管理者になる（`--do-not-de-elevate`）。
  `start_edge` は小さな VBScript を書いて explorer.exe に開かせ、利用者の権限で起動する
- Edge はデフォルトのプロファイルではリモートデバッグを受け付けない（ポリシーの `UserDataDir` でデフォルトを差し替えても同じ）。
  撮影用のプロファイルで起動し、利用者の関連付け（`HKCU` の `MSEdgeHTM` の open コマンド）に同じ `--user-data-dir` を足して、
  インストーラーの「gkill を開く」やバッチの `start` も撮影中の Edge で開かせる。このキーは起動後しばらくして消されるので、
  台本は URL を開かせる操作の直前に `edge_url_handler` で書き直す
- Playwright の `connectOverCDP` はダウンロードを横取りする（Edge には GUID の名前で「ダウンロード エラー」と出る）。
  つないだ直後に `Browser.setDownloadBehavior` を `default` に戻す
- CDP のページの一覧には `edge://downloads-hub` なども入るので、操作するタブは URL で選ぶ（台本の `usePage`）
- この VM の Edge では、ダウンロードの吹き出しの「ファイルを開く」・フォルダーのボタンが反応しない。ダウンロードしたファイルは
  エクスプローラーの「ダウンロード」から開く
- 映さないウィンドウ（サンプルデータのサーバのコンソールウィンドウ）は、`start_process` に `windowStyle: 'Minimized'` を付けて最小化で起動する

### Claude Desktop（3本目）

- Claude Desktop（Electron）の中身は UI Automation から見えない（見えるのはウィンドウの枠のボタンと `Pane` の `Claude` だけ）。
  `Pane` の位置をウィンドウの左上とし、そこからの位置（台本の `CLAUDE_POINTS`）で押す。ウィンドウは `claude_max` のまま毎回最大化している。
  バージョンによっては中の項目も見えるが、最初の1回の問い合わせに数十秒かかることがあるので、録画中には使わない
- 起動の途中のウィンドウを UI Automation で探すと、1回の問い合わせが1分以上返らないことがある。入力エージェントの
  `process_count` の `windows`（ウィンドウを出しているプロセスの数）で待ってから探す。起動したウィンドウは前面になるとは限らない
- 「終了」を押してウィンドウが消えた後も、プロセスは少し残る。その間に登録しようとすると gkill が「起動しています」と断るので、
  入力エージェントの `process_count` でプロセスが無くなるまで待つ
- 画面の表示言語は Claude のアカウントの設定で決まり、スナップショットを分けても、起動すると今の設定に変わる。
  英語版の3本目を撮る直前に、利用者がアカウントの表示言語を English に変え、撮り終えたら日本語に戻す（撮影の間は、ほかの端末の Claude の表示も変わる）
- 左の一覧（会話の履歴）は閉じて撮る。開くと下の端にサインインしたアカウントの名前が出る。最大化と一覧を閉じた状態は
  Claude Desktop が覚えていて、終了して起動し直しても戻らないので、スナップショットに保存しておく（台本の中では切り替えない。
  一覧のボタンは押すたびに開閉が入れ替わるので、台本で押すと元の状態しだいで逆になる）
- 許可を求めるウィンドウ（「今回のみ許可」）と、答えている最中か（入力欄の右端が黒い「止める」になる）は、画面の色で見分ける。
  許可のウィンドウは聞くたびに数と出る時刻が違うので、決まった回数・時間では待たない。許可のウィンドウが出ている間も「止める」は黒いままなので、
  毎回両方を見る。縦の線の色は入力エージェントの `pixels` で1回の問い合わせにまとめて読む（画面を1回だけコピーして読む。1点ずつだと答え終わりの判定が遅れ、
  答えが出た後も早送りの表示が残る）
- 後半はインストーラーの「AI 連携」でつなぐ。インストーラーは作業ツリーからビルドしたもの（`npm run build_windows_installer` が
  `build/installer/out/` に作る）を、台本の前処理が `ctx.provideDownload` で VM の利用者の「ダウンロード」へ置く
  （ファイル受け渡しサーバーから入力エージェントの `fetch` でダウンロードするので Web から入手したことを示すマークが付かず、SmartScreen は出ない）。
  AI アプリの一覧と完了のページの「gkill を開く」は UI Automation から見えないので、ページの見出しからの位置で押す
- つながったことは、入力欄の「+」→「プラグイン」→「コネクタ」の一覧で見せる。「プラグイン」から右のサブメニューへは横にまっすぐ動かす
  （斜めに動かすと、ほかの行に触れてサブメニューが閉じる）。入力欄の高さは起動のたびに変わることがあるので、「+」は画面の色で探す。
  Claude Desktop の更新で項目が増えると別の項目が開くので、一覧の1行目のスイッチが青いことを確かめ、違えば失敗にする
- 起動中の Claude Desktop は設定ファイルを書き戻すので、`CONNECT_AI_SAMPLE_DATA.bat` の前に ≡ →「ファイル」→「終了」で止める
- 答えの中身は毎回変わるので、説明文は中身に触れない。聞く文は、サンプルデータの旅行の年まで書く（月だけだと、ほかの年も探しに行く）

## 読み上げ

```powershell
node src/tools/intro_video/tts.mjs --lang all
```

| 言語 | エンジン | 声 | ライセンス |
|---|---|---|---|
| ja | VOICEVOX エンジン（CPU 版・HTTP） | 春日部つむぎ（ノーマル） | VOICEVOX エンジンの利用規約と「春日部つむぎ」の利用規約。商用・非商用とも可。動画内か概要欄に `VOICEVOX:春日部つむぎ` と書く。誹謗中傷・特定の思想や団体に関係するもの・二次配布などは禁止 |
| en | Piper（piper-tts の CLI） | `en_GB-alba-medium` | 学習データは CC BY 4.0（Hi-Fi TTS の基のモデルから alba へ追加学習）。動画内と概要欄にクレジットを書く |

声の表記は `narration.mjs` の `VOICES` の `credit` に置き、動画の末尾の画面と概要欄はそこから引く（声を替えたら `credit` も替える）。

英語の声は学習データのライセンスで選んだ。Piper の定番の `en_US-lessac` は研究向けのデータ、`en_US-ryan`・`en_US-hfc_female` は
CC BY-NC-SA なので使わない。声を足すときは、声のモデルの MODEL_CARD にあるデータセットのライセンスを先に見る。

- 場所は環境変数で渡す（どれもリポジトリの外）:
  - `INTRO_VIDEO_VOICEVOX_URL`: VOICEVOX エンジンの URL（デフォルト `http://127.0.0.1:50021`）
  - `INTRO_VIDEO_VOICEVOX_RUN`: エンジンの `run.exe`。エンジンが応答しなければ `tts.mjs` が起動し、終わったら止める
  - `INTRO_VIDEO_PIPER_PYTHON`: piper-tts を入れた Python（`〈インストール先〉\.venv\Scripts\python.exe`）
  - `INTRO_VIDEO_PIPER_VOICES`: 声のモデル（`<名前>.onnx` と `<名前>.onnx.json`）を置いたフォルダ
- 説明文は字幕と同じ区切り（`subtitles.mjs` の `splitNarration`）ごとに読み上げ、間（`CUE_GAP_MS`）を挟んでつなぐ。
  字幕の区切りの時刻は区切りごとの音声の長さで決まるので、声と字幕がずれない
- 読みの辞書（`narration/reading.<lang>.json`）は読み上げの文面だけを置き換え、字幕には使わない。英数字だけの語は
  大文字小文字を問わず、英数字に挟まれていないところだけに適用する
- 英語の字幕は、冠詞・前置詞・接続詞で終わらないように分ける（`subtitles.mjs` の `DANGLING_WORDS`）
- 区切りごとの音声は `build/video/cache/tts/` にキャッシュする（キーは声の合成に影響する値と読み上げの文面）。`--fresh` で作り直す
- `manifest.json` には場面ごとに、説明文・読みの辞書・声から作ったキーを残す。撮影と合成は今の説明文からキーを作り直して比べ、
  合わなければ止める（古い読み上げの長さで撮ったり、別の説明文の字幕を埋め込んだりしない）

## 撮影と読み上げの長さ

- 撮影（`capture_vm.mjs`）は言語ごとに撮る（`--lang`）。場面ごとに「前の間（`NARRATION_LEAD_MS`）+ 読み上げ + 後の間
  （`NARRATION_TAIL_MS`）」と台本の `holdMs` の長いほうまで待つ。操作のほうが長ければ、読み上げの後は操作が終わるまで無音になる
- 撮影は `timeline.json` の場面ごとに、撮ったときの読み上げのキー（`narrationDigest`）を残す
- 合成は、場面の始まりから前の間の後に、その場面の読み上げを置く。撮ったときと今の読み上げのキーが違う、または場面が読み上げより短ければ
  （説明文・読みの辞書・声を直して撮り直していない）止める

## 早送り

- インストールの進み・ダウンロード・展開・サーバの起動のように待つだけの区間は、台本で `ctx.fastForward(倍率, () => 待つ処理)` と
  囲む（倍率は台本の `FAST`）。撮影は普通の速さで録り、区間を `timeline.json` の `fast` に残す。決まった時間を待って切り詰めるのではないので、
  待ちが毎回違っても撮り直しにならない
- 合成は、コマ数を直す前に `setpts` で区間を倍率の速さに短縮し、場面・字幕・読み上げ・カーソルの時刻も同じ式（`compressTime`）で短縮する。
  区間の間は右上に「早送り ×倍率」の表示を出す（字幕とは別の ASS で、字幕の埋め込みあり・なしの両方に重ねる）
- 場面の長さ（`holdMs`）は短縮した後の長さで数える。早送りで読み上げより短くなる場面は、そのぶん撮影で待つ
- 画面が出るのを待つところ（ウィンドウ・ページ・メニュー）はすべて囲む。`FAST_MIN_MS`（1.5 秒、仕様値）より早く済んだ待ちは区間に残さない
  （一瞬だけ表示が出てちらつかないように）
- 説明は場面の先頭から流れるので、次の場面の画面（SmartScreen・インストーラー・ブラウザ）が出るのを待つ処理は、場面の `act` ではなく
  `settle` に書く。`settle` は読み上げの長さまで待った後に、同じ場面の中で実行される（`act` に入れると、次の画面の説明が画面より先に流れる）
- 見せたくない操作（サンプルデータの地図を開くと出る読み込みのエラーのウィンドウを閉じるところ）は `ctx.cut(() => 操作)` で囲む。
  同じ仕組みで `CUT_FACTOR`（1000 倍、仕様値）で短縮し、この表示は出さない（`timeline.json` の区間に `badge: false` が付く）

## 合成

```powershell
node src/tools/intro_video/compose.mjs --take smoke --lang ja
```

- 録画はコマの間隔が一定でない（gdigrab が指定のコマ数に届かない）ので、`fps` フィルターで一定のコマ数（`OUTPUT_FPS`）に直してから重ねる
- カーソルは `cursor.json` の記録から、コマごとの位置を直線で補って求め、`sendcmd` で `overlay@cursor` の x / y を書き換えて動かす。
  クリックすると押した位置にマーク（`overlay@ring`）を少しの間だけ出す。カーソルとマークの画像は HTML を Playwright で透過 PNG に描く
- 字幕は説明文（`narration/<lang>.json`）を文の終わり → 読点 → 空白の順で分けたもので、区切りごとの読み上げの始まりから
  次の区切りの始まりまで出す。字幕の埋め込みは画面の大きさを動画にそろえた ASS を libass で描く
  （SRT をそのまま使って埋め込むと libass のデフォルトの画面の高さで大きさが決まる）。SRT は YouTube へ別に上げる用
- 読み上げは場面ごとの音声を場面の時刻に置いた1本の WAV（`work/narration.wav`）にし、いちばん大きいところを `NARRATION_PEAK_DB` に
  そろえてから（VOICEVOX は Piper より 8 dB 前後小さかった）、48 kHz のステレオにして入れる
- ffmpeg のフィルターの引数にはファイルを作業フォルダからの相対で渡す（Windows のパスの `:` と `\` をフィルターの中で
  エスケープしなくて済むように、ffmpeg は作業フォルダで動かす）
- コンタクトシートは字幕を埋め込んだ動画から数秒おきにコマを取り出して並べる。公開の前に、映ってはいけないものが無いかを見る

### テイクをつなぐ

```powershell
node src/tools/intro_video/compose.mjs --join v1 --lang ja
```

- 1本の動画が VM の状態の違うテイクからなるとき（1本目の冒頭部分はサンプルデータの入った `sample_ready`、本編は `clean`）は、
  テイクごとに合成してから `compose.mjs` の `VIDEOS` の順につなぎ、`build/video/out/<動画>/<lang>/` に置く
- 1テイクだけの動画（2本目の `v2_tour`）も `VIDEOS` に載せて `--join` を通し、公開する一式の保存先を `build/video/out/<動画>/<lang>/` にそろえる
  （テイクの名前は動画の名前と変える。同じだと、テイクの合成とつないだ結果が同じフォルダに書かれる）
- つないだ動画には、YouTube の説明欄に貼るチャプターの時刻表 `<動画>.<lang>.chapters.txt` を作る。見出しは `narration/chapters.<lang>.json`
  （場面の ID → 見出し）で、見出しのある場面の最初の字幕の時刻から始まる（最初は 0:00）。YouTube の条件（3つ以上・どれも 10 秒以上。
  守らないと YouTube は警告を出さずにチャプターを付けない）を守れないときは止まるので、短いチャプターは前の場面へまとめる
- 最後に、クレジットの画面（`credits.mjs`。作者・リポジトリの URL・声の表記を `CREDITS_MS` の間だけ出す、無音の静止画）を、字幕の埋め込みあり・なしの両方に付ける。
  チャプターの下限より短いので、クレジットだけのチャプターは作らない（最後のチャプターが延びる）
- どの部品も同じ設定（`encodeArgs`）でエンコードしているので、作り直さずに ffmpeg の concat でつなぐ（`-c copy`）。設定の違う部品を混ぜると、
  ffmpeg は成功したまま途中から映像が崩れるので、つなぐ前に ffprobe の値（`extradata_hash` まで）を比べ、違えば止める。字幕は各テイクの合成が残す
  `work/cues.json` を、前のテイクの実際の長さの分だけずらしてつなぐ

## 公開の前に、台本を下見する

画面が変わったリリースでは、公開した後の撮影が止まらないように、公開の前に開発版で台本を通しておく。撮ったものは動画に使わない。

- 台本が探す文言（gkill・Vuetify・インストーラー）が今のものと同じかは、`npm run test_tools` が確かめる。押す位置と画面の順は VM で確かめる
- 2本目と1本目の冒頭部分は、`--sample_data release/gkill_sample_data_<バージョン>-dev.zip` を付けて撮る
- 3本目は `build/installer/out/` の開発版のインストーラーも使える（`v3_ai.mjs` の `installerFile`）
- 1本目の本編（`v1_setup`）は GitHub で公開済みの最新版を VM の中でダウンロードするので、公開の前は1つ前のバージョンでしか通せない
- VM を動かすので、下の「リリース前の AI 連携の検証」と同じ再起動のうちに、検証より先に行う（台本を直すと追跡するファイルが変わり、検証とテストの記録が使えなくなる）

## 公開したバージョンを撮る

GitHub に公開した後に、公開したものだけを使って撮る。撮るテイクは `compose.mjs` の `VIDEOS`、言語は `tts.mjs` の `TTS_LANGS` の全部。
`<バージョン>` は公開したバージョン（`v` を付けない）。コマンドは PowerShell で、npm に引数を解釈されないように `node` で直接実行する。

**1. 公開したものをダウンロードし、チェックサムを確かめる。** リリース作業の中でダウンロードしてチェックサムを確かめてあれば、そのフォルダを使い、ここは飛ばす。`releases/latest` が今回のタグであることも見る（1本目の本編は VM の中でこの URL を開く）。

```powershell
gh api repos/mt3hr/gkill/releases/latest --jq .tag_name
gh release download v<バージョン> --dir build/video/release_v<バージョン>
```

ダウンロードしたフォルダで `sha256sum -c SHA256SUMS_<バージョン>.txt` を実行し（Git Bash か WSL2）、全部 `OK` になることを確かめる。

**2. 3本目が使うインストーラーを、公開したものに替える。** `v3_ai.mjs` は `build/installer/out/` の `gkill_setup_<数字と点>.exe` のうち
更新日時がいちばん新しいものを使い、どれを使ったかを残さない。手元でビルドしたものが残っているので、ほかのバージョンを別の場所へ退けて、上書きする:

```powershell
Copy-Item build/video/release_v<バージョン>/gkill_setup_<バージョン>.exe build/installer/out/ -Force
Get-FileHash build/installer/out/gkill_setup_*.exe   # 1つだけ出て、SHA256SUMS の値と同じこと
```

**3. VM と説明文を確かめる。**

- VM の Windows の評価期間が残っている（VM の中で `slmgr /xpr`）。過ぎていたら、新しい ISO で VM を作り直す（下の「映る画面の決まり」）
- ホストのハイパーバイザーが止まっている（下の「Hyper-V の上では撮れない」。利用者が切り替える）
- 説明文（`narration/`）と台本が、公開した画面と合っている。直したら読み上げのキーが変わるので、そのテイクは両方とも作り直す
- 読み上げを作る: `node src/tools/intro_video/tts.mjs --lang all`

**4. 撮る。** 始める前に、時刻をリリースのチェックリストへ記録する。`ja` と `en` のそれぞれで、次の4つ（`VIDEOS` に足したら、それも）:

```powershell
node src/tools/intro_video/capture_vm.mjs --script v1_setup --lang ja
node src/tools/intro_video/capture_vm.mjs --script v1_hook --lang ja --sample_data build/video/release_v<バージョン>/gkill_sample_data_<バージョン>.zip
node src/tools/intro_video/capture_vm.mjs --script v2_tour --lang ja --sample_data build/video/release_v<バージョン>/gkill_sample_data_<バージョン>.zip
node src/tools/intro_video/capture_vm.mjs --script v3_ai --lang ja --sample_data build/video/release_v<バージョン>/gkill_sample_data_<バージョン>.zip
```

- **サンプルデータを映すテイクには、必ず `--sample_data` を付ける。** 付けないと、スナップショットを作ったときの古いサンプルデータと exe が映る。
  `v1_setup` は何も入っていない `clean` から撮り、VM の中で公開したものをダウンロードするので付けない
- `sample_ready --replace` でのスナップショットの作り直しに頼らない。VirtualBox は子が2つ以上あるスナップショットを消せず（`sample_ready` には `claude_ready` や
  英語用がぶら下がる）、作り直せたとしても英語の `sample_ready_en` は古いまま。`--sample_data` なら日英とも使え、入ったバージョンも残る
- 戻した直後の Windows が更新の後始末を続けていて操作が間に合わないときは、落ち着かせてから取り直したスナップショットを `--snapshot <名前>` で渡す

**5. 撮れたものを確かめる。** 前のバージョンのテイクが残っていても、説明文が同じなら合成は通ってしまう。

```powershell
Get-ChildItem build/video/takes/*/*/timeline.json | Where-Object LastWriteTime -lt ([datetime]'<撮り始めた時刻 yyyy-MM-dd HH:mm>')   # リリースの動画に使うテイクが出てはいけない
Select-String -Path build/video/takes/*/*/timeline.json -Pattern '"sampleData"'            # バージョンが公開したものと同じこと
```

`v1_setup` の `timeline.json` にはバージョンが残らない。映った画面（ダウンロードしたファイルの名前）で確かめる。

**6. 合成して見る。**

```powershell
node src/tools/intro_video/compose.mjs --all
node src/tools/intro_video/youtube.mjs
```

- `youtube.mjs` はアップロードをしない。テイクの間でバージョンがそろっているかの検査を兼ねるので実行する。記録の無いテイク（`v1_setup`）は飛ばされ、
  公開したバージョンとの比較もしないので、5 の確認の代わりにはならない
- 合成した動画を全言語とも最初から最後まで再生し、音も聞く。見るところは gkill-release の「導入動画を撮り直す」

**7. リポジトリに入れる。** 字幕を埋め込んだ `build/video/out/<v1|v2|v3>/<言語>/<v1|v2|v3>.<言語>.subbed.mp4` を、`documents/video/` の
`gkill_intro_1_setup`・`gkill_intro_2_features`・`gkill_intro_3_ai`（`.<言語>.mp4`）に上書きし、次の `-dev` の準備コミットに載せる。リリースの資産には付けない。

## YouTube へ上げる

**リリース作業では上げない。** ここは、利用者に YouTube へ上げることを別に頼まれたときの手順。撮り直しの依頼だけで、上げる・公開する・既存の動画を消すところまで頼まれたとは解釈しない。

```powershell
npm run intro_video_youtube
```

- `build/video/youtube/<lang>/` に、字幕を埋め込まない mp4・SRT・タイトル・概要欄と、再生リストの文面（`playlist.txt`）ができる。文面は
  `narration/youtube.<lang>.json`。バージョン（撮影の `timeline.json`）・チャプター・声の表記はスクリプトが入れる。YouTube の上限を越える文面と、
  使えない文字（`<` と `>`）は書き出す前に止める
- 上げるのは利用者がブラウザで行う。6本を別々に上げ、再生リストは ja と en で分ける。1本ごとの設定:
  - 先に「限定公開」で上げ、処理が終わってから画質・字幕・チャプター・概要欄のリンクを確かめて「公開」にする
  - 視聴者は「子ども向けではない」、カテゴリは「科学と技術」、ライセンスは「標準の YouTube ライセンス」
  - 動画の言語と SRT の言語を合わせる（ja の動画に日本語の SRT、en の動画に英語の SRT）。自動吹き替えは切る
  - 収益化はしない（下の評価版の条件）
- YouTube は上げた動画を差し替えられない。画面が大きく変わったときだけ新しい動画として上げ直し、README のリンクも替える

### 映る画面の決まり

- **Windows 評価版**: VM の Windows に付くライセンス条項（`C:\Windows\System32\ja-jp\Licenses\Eval\EnterpriseEval\license.rtf`）の 14.d は、評価
  （テスト・デモンストレーション）版を、販売・実際の運用環境・評価期間の後・収益が発生する活動に使うことを禁じている。だから動画は収益化せず、
  評価期間の過ぎた VM では撮らない（`--date` で時計を戻して延ばすこともしない。新しい ISO で VM を作り直す）
- **Microsoft の画面**: 「Use of Microsoft copyrighted content」は動画での画面の利用を認め、`Used with permission from Microsoft.` の表記
  （概要欄に入れてある）と、切り抜かない・改変しない・第三者の内容や個人の写真を含めないことを求めている。撮るときは、ニュースやおすすめの出る画面
  （検索・ウィジェット・スタートメニューのおすすめ）をなるべく開かない

## VM の用意

利用者にお願いする作業（Claude が行えないもの・大きなダウンロード）:

1. VirtualBox 7.2 以降を入れる。読み上げの VOICEVOX エンジンと Piper（と英語の声のモデル）を入れ、話者と声を選ぶ
2. Windows 11 Enterprise の評価版 ISO（日本語・64 bit）を Microsoft Evaluation Center から入手する
3. （3本目を撮るときに）動画用の Claude アカウントで、VM の Claude Desktop にサインインする
4. 撮影の間だけ、ホストの Windows のハイパーバイザーを止める（下の「Hyper-V の上では撮れない」）

### Hyper-V の上では撮れない

WSL2・メモリ整合性・VBS（仮想化ベースのセキュリティ）のどれかが有効な PC では Windows のハイパーバイザーが動き、
VirtualBox はその上で動く（`VBox.log` に `Attempting fall back to NEM: VT-x is not available` と出る）。この形では
VM が起動の途中・サインインの後・ファイルを渡している途中などで固まり（VM の時計が止まり CPU の1コアを使い切ったままになる）、
VM の中でコマンドを実行する `guestcontrol` も「starting」のまま始まらなかった。撮影の間だけ次の3つを止めて再起動する
（どれもセキュリティや WSL2 に関わる設定なので、利用者が自分で切り替え、撮り終えたら戻す）:

- 管理者の PowerShell で `bcdedit /set hypervisorlaunchtype off`（戻すときは `auto`）
- Windows セキュリティ > デバイス セキュリティ > コア分離 > メモリ整合性 をオフ
- VBS: `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard` の `EnableVirtualizationBasedSecurity` を 0（戻すときは 1）。
  bcdedit とメモリ整合性を切っても、これが 1 のままだとハイパーバイザーが立ち上がった

VM を動かすコマンド（`intro_video_vm` の `create`・`setup`・`snapshot`・`sample_ready` と `intro_video_capture`）は、
切り替えはせず、前後で実行者に知らせる（`host_hypervisor.mjs`）:

- 前: ホストのハイパーバイザーが動いていれば、上の3つの止め方（メモリ整合性と VBS はいまの値つき）を出し、VM を起動せずに止める。
  止まっていれば、そのことと、最後に戻し方を出すことを1行で知らせる
- 後: 成功でも失敗でも、撮影をすべて終えたら戻す3つの手順を出す（前で止めたときは出さない）

止まったかは `VBox.log` に `HM: Using VT-x` と出るか、PowerShell の `(Get-CimInstance Win32_ComputerSystem).HypervisorPresent`
が `False` かで確かめる。あわせて、ホストの空きメモリが VM に渡す量（`VM_DEFAULTS.memoryMb`）より十分あることも確かめる
（足りないとホストがページングを続け、VM の時計が遅れてディスクのタイムアウトが起きた）。

そのあとの流れ:

```powershell
npm run intro_video_vm -- create --iso <ISO のパス>
```

無人インストールが終わってデスクトップが出たら:

```powershell
npm run intro_video_vm -- setup
```

入力エージェントの応答と画面の大きさ（`VM_DEFAULTS` の仕様値）を確かめたら、何も入れていない状態を `clean` として取る:

```powershell
npm run intro_video_vm -- snapshot clean
```

1本目の冒頭部分と2本目が使う `sample_ready` は、`clean` から起動して GitHub の最新リリースのサンプルデータを
`C:\gkill_intro_video\sample\gkill_sample_data` へ展開したもの。公開したバージョンを撮るときは作り直さず、撮影に `--sample_data` を付ける
（上の「公開したバージョンを撮る」）。`--replace` での作り直しは、子のスナップショットが無いときだけ使える:

```powershell
npm run intro_video_vm -- sample_ready
```

3本目が使う `claude_max` は、`claude_ready`（`sample_ready` から起動して Claude Desktop を入れ、利用者がサインインしたもの。
アカウントは撮影の外で作る。サインインは自動にしない）から起動して、Claude Desktop のウィンドウを最大化し、左の一覧を閉じて終了したもの。
台本は `shell:AppsFolder` のパッケージ名で Claude Desktop を起動する。

サンプルデータのサーバは台本の前処理（`v1_hook.mjs`・`v2_tour.mjs`・`v3_ai.mjs` の `prepare`。`sample_data.mjs` の `openSampleData`）が `--address 127.0.0.1:8888` を付けて起動する
（v1.1.12 までのサンプルデータは全インターフェースで待ち、初回起動でファイアウォールの確認が出る）。

試し撮り（Edge の試しのページで、ボタンを押して文字を打つ）:

```powershell
npm run intro_video_tts -- --lang all
npm run intro_video_capture -- --script smoke --lang ja
```

PowerShell から npm を呼ぶと、`--` の後ろの引数が npm に解釈されて届かないことがある。そのときは
`node src/tools/intro_video/capture_vm.mjs --script smoke --lang ja` を直接実行する。VM はウィンドウを出さずに起動する（`--gui` でウィンドウを出す。
ウィンドウを出すとウィンドウの大きさが VM の画面の大きさとして送られ、画面が仕様値の大きさにならない）。

- 撮影用の利用者は `gkill-demo`。パスワードは `create` が作って `build/video/vm/guest_password.local.txt` に置く
  （使い捨ての VM の中だけで使う。自動サインインのため VM の中のレジストリにも入る）
- VM の名前・メモリ・ポートは `vm_commands.mjs` の `VM_DEFAULTS`
- スナップショット: `clean`（何も入れていない）・`sample_ready`（サンプルデータを展開済み）・`claude_ready`（Claude Desktop にサインイン済み）・
  `claude_max`（そのウィンドウを最大化し、左の一覧を閉じたもの）・`ai_apps`（clean に AI アプリを入れてサインインしたもの。下の「リリース前の AI 連携の検証」）。
  英語の撮影は、言語パックを足して表示言語を切り替えたスナップショットを、台本の名前に `_en` を付けて別に取る
  （`sample_ready_en` など。`capture_vm.mjs` は `--lang en` のとき `snapshotForLang` でその名前を戻す）

## リリース前の AI 連携の検証（`ai_apps`）

リリースの前に `npm run test_ai_clients_vm`（`src/tools/ai_clients_vm/`）が、この VM の `ai_apps` でインストーラーの AI 連携を確かめる
（中身は gkill-build-test スキルの「リリース前の AI 連携の検証」）。`ai_apps` は次で作る:

```powershell
npm run intro_video_vm -- ai_apps
```

clean からウィンドウを出して起動し、AI アプリ（Claude Desktop・ChatGPT・Antigravity・Antigravity IDE・Claude Code・Codex CLI）を公式の入手元から入れる
（`vm_commands.mjs` の `AI_APPS`。ダウンロードする exe は署名の発行先を確かめる）。インストーラーの画面が出たら VM のウィンドウで進め、入れ終わったら
各アプリにサインインして Enter を押すと、VM を止めて `ai_apps` を取る。作り直すときは `--replace`。gkill はここでは入れない
（検証のたびに、いまのツリーのインストーラーで入れる）。Antigravity は最新版を指す URL が無いので、ダウンロードできなくなったら配布ページのリンクに差し替える。

## ステップ1で確かめたこと

- 後処理を specialize フェーズへ移した応答ファイルで、Guest Additions と起動時タスクが入る
- コンピューター名を利用者名と同じにすると、管理者グループへの追加と入力エージェントのタスクの登録が名前の解決で失敗した
  （`VM_DEFAULTS.hostname` を別にし、`boot.ps1` は利用者を SID・「コンピューター名\利用者名」で渡す）
- 画面の大きさの指示を受ける VBoxTray はサインインから数分遅れて起動するので、`capture_vm.mjs` は大きさが変わるまで指示を送り直す
- 試し撮りで、録画（可逆・yuv444p）の文字はにじまない。マウスがボタンに入った記録の時刻と、録画でボタンの色が変わった
  コマの時刻の差は1コマ以内
- 電源ボタン（ACPI）では VM が止まらなかった。撮影はスナップショットへ戻すので電源断で止める

## ステップ2で確かめたこと

- 試し撮りのテイクから、ja / en の字幕あり・なしの mp4・SRT・コンタクトシートができる。カーソルはボタンを押したコマで
  ボタンの上にあり、クリックのマークも押した位置に出る
- ホストの ffmpeg の libass で、日本語の字幕（Yu Gothic UI）が描ける

## ステップ3で確かめたこと

- 試し撮りの説明文を ja（VOICEVOX）・en（Piper）で読み上げ、読み上げの長さに合わせて VM で撮り直し、音声付きの mp4 ができる。
  字幕の区切りは区切りごとの音声の始まりで切り替わる
- 2回目の読み上げは、変えていない区切りをキャッシュから使う
- 読み上げを作り直した後、古いテイクの合成は「撮ったときと読み上げが違います」で止まる
- `tts.mjs` が起動した VOICEVOX エンジンは、読み上げの後に止まる

## 確かめていないこと

- インストーラーの「追加ツール」のページを VM で通すところ（純粋関数のテストと、ホストで出した画面の見た目まで）
- gdigrab の実際のコマの数は VM の設定値の 1920x1080 で1秒あたり 20 コマ台だった（指定は 30）。動きの速い場面で目立つかはステップ4以降の
  本番の台本で見る。カーソルは合成で重ねるので、カーソルの動きは指定のコマ数でなめらかに描ける
- `setup`（`create_vm.mjs`）は今も `guestcontrol` で入力エージェントを置く。Hyper-V の上では使えなかったが、ハイパーバイザーを
  止めた状態ではまだ実行していない。使えなければファイル受け渡しサーバーへ置き換える
- Edge のポリシーを置くと設定メニューに「組織が管理」と出る。映る場面ができたら見直す
