# ライフログアプリケーション「gkill」

**メモ、いた場所、使ったお金、気分、写真などを都度記録しておくと、後から見返すことができます。**

とりあえず都度記録をしておけば、その日の情景が思い出せるんじゃないですかね。
どうでもいいことも記録しておいて、3ヶ月後、1年後、3年後に見返してみてほしいです。
貯まった記録は、AIに読ませて要約や分析をしてもらうこともできます。

![gkill_sample_view](documents/resources/gkill_sample_view.png)

## お試しと、導入について

### 導入動画

入れ方から使い方までを、3本の短い動画で紹介しています（字幕と読み上げ付き）。

| 動画 | 内容 | 日本語 | English |
|---|---|---|---|
| 1. 導入 | ダウンロードしてインストールし、開くまで。サンプルデータの開き方も | [日本語](documents/video/gkill_intro_1_setup.ja.mp4) | [English](documents/video/gkill_intro_1_setup.en.mp4) |
| 2. できること | サンプルデータの旅行の記録を、状況・場所・期間で絞り込み、集計・カレンダー・地図で見返す | [日本語](documents/video/gkill_intro_2_features.ja.mp4) | [English](documents/video/gkill_intro_2_features.en.mp4) |
| 3. AIとつなぐ | Claude Desktop などの AI アプリから、自分の記録について質問する | [日本語](documents/video/gkill_intro_3_ai.ja.mp4) | [English](documents/video/gkill_intro_3_ai.en.mp4) |

読み上げ: 日本語は VOICEVOX:春日部つむぎ、英語は [Piper](https://github.com/OHF-Voice/piper1-gpl) の `en_GB-alba-medium`（学習データは Alba speech corpus（エディンバラ大学）と Hi-Fi TTS（NVIDIA）、[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)）

### サンプルデータ（お試し）

Windows用の利用例サンプルデータがあります。
[gkillダウンロード](https://github.com/mt3hr/gkill/releases/latest) から
「gkill_sample_data_&lt;バージョン&gt;.zip」をダウンロードし、展開して
LAUNCH_GKILL_SAMPLE_DATA.bat を起動すると、
ブラウザが開き、ログインの入力なしでサンプルの記録が表示されます。
自分のデータを入れる前に、記録が貯まった状態を眺めることができます。

### Windowsインストーラー（導入）

同じく[ダウンロードページ](https://github.com/mt3hr/gkill/releases/latest) から
「gkill_setup_&lt;バージョン&gt;.exe」をダウンロードして実行すると、インストールできます（管理者の権限は不要です）。
「クイックインストール」では、この PC からはパスワードなしで入れるアカウントが作られ、
終わるとブラウザで gkill が開きます。次からは Windows にサインインすると自動で起動します。
画面の文言は7言語対応です。

### Android（Termux）で1行セットアップ

[Termux](https://f-droid.org/packages/com.termux/)（F-Droid 版）に次の1行を貼ると、最新版を入れて起動し、ブラウザで開きます。
**更新も同じ1行です**（入っていなければ入れ、入っていれば新しいバージョンへ入れ替えます）。

```sh
curl -fsSL https://raw.githubusercontent.com/mt3hr/gkill/main/src/installer/termux/gkill_termux_setup.sh | bash
```

Android（APK）・腕時計・サーバ版については、後半の「ダウンロード・インストール」の中に手順があります。

## サンプルデータの中身

上のスクリーンショットは、サンプルデータに入っている、2025年お盆の3泊4日の旅行の記録を表示したものです。

最初のメモは、旅行の5ヶ月前に書かれた計画のメモです。
タスクボードには、合流やチェックイン、店の営業時間の確認といった行程が並んでいて、
当日はそれが打刻やメモ、支出の記録になっています。

集計では、出費の合計や睡眠・覚醒の合計時間、気分の推移、場所別・人別の滞在時間などを出すことができます。
地図の上にGPSの軌跡を表示することもできます。

## 記録できるもの

| 記録種別 | 用途 |
| --------------- | ----------------------------------------------------------- |
| 📝テキストメモ | テキストメモ |
| ⌚打刻 | いつからいつまで、何をしていたか（状況） |
| ⭐️気分 | 今の気分を10段階評価 |
| 🔢数値 | 腹筋した回数や、体重など |
| 💰️支出 | お金の出入り |
| 🔗ブックマーク | ウェブサイトメモ |
| ✅️タスク | 軽量TODO（すでにある記録をそのままタスクにすることもできます） |
| 📁ファイル | 画像や動画など、ファイル（ZIPファイルの中身をブラウズ可能。Markdownファイルはリッチ表示・Mermaid図描画対応） |
| 📋️クリップボード | クリップボードの内容を貼り付けて保存 |
| 📍位置情報 | GPSログ（GPXファイル）を取り込んで地図に表示 |
| 🌀Gitコミット | ローカルGitリポジトリのコミット履歴を自動収集 |

| その他補佐機能 | 用途 |
| -------------- | --------------------------------------------------------------------------------- |
| 🏷️タグ | タグによる情報整理、検索補助 |
| ✍テキスト | テキストメモによる検索補助 |
| 📊集計 | 数値や支出、件数や気分などの集計（カスタマイズ可能。トレンドグラフで時系列推移も表示） |
| 🌕️関連情報 | 関連情報（直近の記録。カスタマイズ可能） |
| ⏺️定型文 | 定型文メモをボタンに登録可能。よく吸う煙草を予め登録して、最短操作で記録！ |
| 📤HTML出力 | 今の検索結果を、gkill が無くても開ける1つのHTMLファイルに書き出して渡せます |

書くときは、右下の+ボタンやメモ帳の構文で都度細切れに。
よくやる記録は定型文ボタンに登録しておけば、最短操作で打てます。

### 「状況」で掘り返す

gkillは、打刻記録を用いて「状況」から検索することができます！
「友人Aと東京のカラオケに居た時の写真」のように情報を掘り返すことができます。
「会社にいる時の平均気分」を出すこともできますよ。

時系列に並んだ記録を眺めるほかに、
「あの場所にいた時間帯」から写真・支出・メモをまとめて引き出すこともできます。

## AIに、自分の記録を読ませる

貯まった記録は、AIに渡して要約や分析をしてもらうことができます。

たとえば、こんなことができます。

- **「先週の自分」を要約させる**：睡眠、歩数、出かけた日、使ったお金。記録から先週のあらすじを作らせる
- **AIとの会話自体も記録に残る**：ChatGPT・Claude.ai・Claude Code・Codex・Gemini・Antigravity との会話履歴をプラグインで取り込んで、他の記録と同じ一覧に並べられます。「あの相談、どのAIに何て聞いたっけ」も掘り返せます
- **健康や習慣の変化を見る**：Fitbit・ヘルスコネクトの歩数や睡眠、VRChatの滞在ログなども取り込んで並べられます

AIに聞いてみると（イメージ）：

> **あなた**：先週の私、どんな週でしたか？
> **AI**：睡眠は平均10時間で、先々週より就寝時刻が1時間ほど早まっています。歩数は1日平均20000歩で、外出は3日ありました。……

仕組みとしては、分析用データをダウンロードしてAIに添付する方法と、
**MCP**（AIアシスタントが外部のデータに接続するための仕組み）で
gkill の読み取り／書き込み用サーバにAIを繋ぐ方法があります。
MCPで繋ぐと、AIがあなたの記録を直接検索して答えてくれます。

<details>
<summary>はじめに</summary>

あなたが記録したいものをgkillに記録してください。
欲を言えば、もっともっといいライフログアプリケーションを作って世に放ってください。お待ちしております。
（gkillはスタンドアロンで動きます。あなたの記録が勝手に外へ送られることはありません。
外部と通信するのは、地図の表示・ブックマーク登録時のページ取得・自分で設定したときのMCP接続・
通知(Web Push)を設定したときの配送・`install_tools` を実行したときの ffmpeg・vips・意味検索のモデルの取得に限られます）

</details>

<details>
<summary>ダウンロード・インストール</summary>

[gkillダウンロード](https://github.com/mt3hr/gkill/releases/latest)

以下のファイル名の `<バージョン>` は、リリースページに並んでいる最新の番号（例: `1.1.14`）に読み替えてください。
形式ごとの手順を置きます。

### ⭐️gkill体験（サンプルデータ）
Windows用の利用例サンプルデータがあります。
「gkill_sample_data_&lt;バージョン&gt;.zip」をダウンロード/展開後、LAUNCH_GKILL_SAMPLE_DATA.batを起動してください。ブラウザが開き、ログインの入力なしでサンプルの記録が表示されます。
[説明書](documents/gkill_user_document.pdf)に利用イメージのドキュメントがあります。

### 💻️Windowsユーザ向け
**インストーラーで入れる場合**
①Assetsから「gkill_setup_&lt;バージョン&gt;.exe」をダウンロードして実行（管理者の権限は不要）
②「クイックインストール」を選ぶと、この PC からはパスワードなしで入れるアカウントが作られます
③終わるとブラウザで gkill が開きます。次からは Windows にサインインすると自動で起動します

**zip で使う場合**
①Assetsから「windows_amd64_gkill_server_&lt;バージョン&gt;.zip」をダウンロード
②zipを解凍して「gkill_server.exe」を実行
③表示された URL（最初は http://localhost:9999 ）をブラウザで開く。専用のウィンドウで使いたいときは、ブラウザのメニューの「アプリとしてインストール」を使う
※初回起動には時間がかかることがあります。

**デスクトップ版（gkill.exe）を使っていた場合**
gkill.exe は廃止しました。同じデータのまま、インストーラーか gkill_server.exe へ移れます。
1. メモ帳に書きかけの内容があれば保存してから、gkill.exe を閉じる（書きかけと列の検索条件はブラウザへ引き継がれません）
2. インストーラーで入れるときは「カスタム」を選び、今と同じユーザ ID を入れる（違う ID だと空のアカウントで開きます）。zip の gkill_server.exe を使うときは、起動する前に `gkill_server migrate` を実行する（gkill.exe は起動のたびに自動で行っていました）
3. 専用のウィンドウの代わりは、ブラウザの「アプリとしてインストール」
4. 古い gkill.exe と、ホームフォルダの `gkill/lib/base_directory`（gkill.exe が使っていたウィンドウの部品）は手動で消してかまいません

### 📱Androidユーザ向け
①Assetsから「gkill_&lt;バージョン&gt;.apk」をダウンロード
②インストール
③ホーム画面から起動
※初回起動時に「すべてのファイルへのアクセス」の許可を求められます

### 📱Android（Termux）ユーザ向け
APK の代わりに、[Termux](https://f-droid.org/packages/com.termux/)（F-Droid 版）の中で動かすこともできます。インストールも更新も次の1行です。
```sh
curl -fsSL https://raw.githubusercontent.com/mt3hr/gkill/main/src/installer/termux/gkill_termux_setup.sh | bash
```
①最新版を取得し、配布しているハッシュ（SHA256SUMS）と一致するか確かめます
②記録を共有ストレージ（`/storage/emulated/0/gkill`）に置くため、ストレージへのアクセスの許可を求めます
③起動してブラウザで開きます。初回はアカウント登録の画面が出ます。Chrome の「ホーム画面に追加」でアプリのように使えます

- 起動は `gkill-start`、停止は `gkill-stop`
- 更新は同じ1行をもう一度実行するだけです（動いている gkill を止めて入れ替え、次の起動でデータを移行します。最新が入っていれば起動するだけ）。新しいバージョンが出ると `gkill-start` で通知します
- スマホの起動時に自動で起動します（F-Droid から [Termux:Boot](https://f-droid.org/packages/com.termux.boot/) を入れて一度開いてください）。要らなければ `| bash -s -- --no-boot` を付けて実行します
- データの保存先は APK 版と同じなので、APK 版と同じ記録を使えます。**APK 版と同時に起動しないでください**
- データの保存先を変えるときは `| bash -s -- --home <絶対パス>`。`--no-boot` と `--home` は次の更新でも引き継ぎます

### ⌚Wear OS（Pixel Watch等）ユーザ向け
腕時計からメモ帳構文で記録できます。スマホ側とウォッチ側の2つをインストールしてください。
①Assetsから「gkill_wear_companion_&lt;バージョン&gt;.apk」（スマホ側）と「gkill_wear_watch_&lt;バージョン&gt;.apk」（ウォッチ側）をダウンロード
②それぞれインストール
③スマホ側でgkillサーバのアドレスとアカウントを設定

### その他の環境・上級者向け

#### 😎上級者・サーバ構築派向け
①あなたの環境の「&lt;プラットフォーム&gt;_gkill_server_&lt;バージョン&gt;.zip」をダウンロード
　（windows_amd64 / linux_amd64 / linux_arm64 / linux_arm / android_arm / android_arm64 を配布しています。macOS版はありません）
②適当な場所に展開して「gkill_server」を実行
③その後「[http://localhost:9999](http://localhost:9999)」にアクセス
④ブラウザからインストール（PWA）
（環境のzipがリリースされていなかったら[自分でビルド](./documents/reverse/dev-setup.md)してください。）

#### 🎞️動画のサムネイルと変換（ffmpeg）
動画のサムネイル、ブラウザで再生できない動画の変換、iPhone などの写真（HEIC）のサムネイルには ffmpeg を使います。gkill には入っていないので、次のコマンドで入れてください。gkill が動いたままで構いません。
```sh
gkill_server install_tools ffmpeg
```
Windows のインストーラーで入れるときは、途中の「追加ツール」のページで選ぶだけです。あとからは、インストーラーをもう一度実行して「追加ツールを入れる・外す」を選びます。

配布元（Windows は [GyanD/codexffmpeg](https://github.com/GyanD/codexffmpeg)、Linux は [ffmpeg.martin-riedl.de](https://ffmpeg.martin-riedl.de)）から取り、ハッシュが一致するか確かめて、ホームフォルダの `gkill/tools` に置きます。Termux では `pkg install ffmpeg` を代わりに実行します。すでに入っていれば、それを使います。Ubuntu 22.04・Debian 12 より古い Linux では動かないので、`sudo apt install ffmpeg` で入れてください。

名前を付けずに `gkill_server install_tools` を実行すると、gkill が使うものを全部入れます（ffmpeg、大きい写真のサムネイルを速く作る vips、文用と画像用の意味検索のモデル。Windows で合わせて約1.3 GB。大きさはソースの配布物の表による）。その環境で使えないものは、理由を出して飛ばします。

#### 💡意味の近い記録を探す（意味検索）
同じ言葉が入っていなくても、内容の近い記録を探せます。計算はすべて gkill を動かしている端末の中で行い、記録を外へ送りません。GPU は無くても使えます（画像用のデータを作るときだけ、速い GPU があれば自動で使います）。日本語で書いた記録に向いています。
```sh
gkill_server install_tools semantic
gkill_server generate_semantic_cache all
```
1つ目でモデル（約282 MB。大きさはソースの配布物の表による）を [Hugging Face の cl-nagoya/ruri-v3-70m](https://huggingface.co/cl-nagoya/ruri-v3-70m) から取り、2つ目で検索用のデータを作ります（gkill を起動した状態で実行）。そのあと画面を再読込すると、検索条件の「キーワード」で「意味」を選べます。記録を足したら、2つ目をもう一度実行してください（増えた分だけ作ります）。

Windows のインストーラーで入れるときは、「追加ツール」のページで「意味検索のモデル」を選べます。「意味検索用のデータを毎日作る」も選んでおくと、2つ目は自動で実行されます。

#### 🔌プラグイン
gkill以外に残った記録を取り込んで、同じ一覧に並べるための仕組みです。同梱プラグインは以下です。

- ChatGPT / Claude.ai / Claude Code / Codex / Gemini / Antigravity の会話履歴
- VRChat のログ（ワールドの滞在・同じ部屋にいた人など）
- Fitbit / ヘルスコネクト（歩数・睡眠・体重など）
- Google ロケーション履歴
- アーカイブ済み Git コミットログ

プラグインの設定は、アカウント管理画面から行います（開けるのは管理者に限られます）。

</details>

<details>
<summary>初回起動</summary>

初回起動すると、アカウント登録画面が表示されます。
管理用アカウント（admin）はサーバ初回起動時に自動作成されます。
この画面では、普段使うアカウントのユーザーID・パスワードと、管理用パスワードを設定してください。
登録が完了するとログインページに遷移します。
ログインすると、右下の+ボタンから記録を始められます。
各画面右上の「？」ボタンからヘルプを参照できます。

</details>

<details>
<summary>更新するとき</summary>

新しいバージョンは、記録データの形をそのバージョンに合わせてから（移行してから）起動します。移行の前に、設定のデータをホームフォルダの `gkill/backups` へコピーします。移行したデータは古いバージョンでは開けなくなります。

- **インストーラー**: 新しい「gkill_setup_&lt;バージョン&gt;.exe」を実行して「更新」を選ぶ（移行も自動）
- **Android**: 新しい APK をインストールして起動する（起動時に自動で移行）
- **Termux**: セットアップと同じ1行をもう一度実行する（止める → 入れ替え → 移行 → 起動まで自動。古いバージョンへは戻しません）
- **gkill_server**: サーバを止めて `gkill_server migrate` を実行してから起動する。移行しないまま起動すると、打つコマンドを表示して起動しません

くわしくは [運用ガイド](documents/reverse/operations-guide.md) の「データの移行」を見てください。

</details>

<details>
<summary>運用・安全</summary>

記録を貯め始めたら、まず以下に目を通してください。

- **バックアップ・復旧**: 手順は [運用ガイド](documents/reverse/operations-guide.md) の「バックアップ・リストア」章にあります。スナップショット方式と停止方式の2通り、復元の検証手順まで載っています。
- **外部との通信**: 上記のとおり、地図・ブックマーク登録時のページ取得・自分で設定したMCP接続・通知(Web Push)の配送・`install_tools` を実行したときの ffmpeg・vips・意味検索のモデルの取得に限られます。記録本文が勝手に外へ送られることはありません。
- **スマホ・ウォッチの接続**: Wear OSコンパニオンからサーバへ繋ぐ場合、ローカル(localhost)以外へは HTTPS が必須です（平文HTTPでは資格情報が漏れるため保存時に拒否されます）。
- **脆弱性の報告**: [SECURITY.md](SECURITY.md) を参照してください。公開Issueには書かないでください。

</details>

<details>
<summary>資料</summary>

[利用説明書](documents/gkill_user_document.pdf)
アプリ内ヘルプ（各画面右上の「？」ボタンから開けます。原稿は [resources/manual_src/](resources/manual_src/ja/getting-started.html)）
[開発者向け起点要件書・設計書](documents/gkill_develop_document.xlsx)
[開発者向けリバース資料（ソース対応済）](documents/reverse/README.md)
[開発者向け実装資料（ソース対応済）](src/README.md)
[AIエージェント向け規約（AGENTS.md）](AGENTS.md)

| 資料 | 対象読者 | 内容 |
| --------------------------------- | ---------------- | ------------------------- |
| アプリ内ヘルプ（getting-started） | 初めてのユーザー | 最短の導入手順 |
| アプリ内チュートリアル | 全ユーザー | 段階的な学習ガイド |
| 利用説明書（PDF） | 全ユーザー | 機能の説明 |
| リバース資料 | 開発者 | アーキテクチャ・設計・API |
| 実装資料（src/README.md） | 開発者 | ソースの歩き方・ビルド手順 |
| AIエージェント向け規約（AGENTS.md） | AIコーディングエージェント | 全領域の核と、触る場所ごとの必読資料へのルーティング表 |

</details>

<details>
<summary>ライセンス</summary>

MIT License です。詳細は [LICENSE](LICENSE) を参照してください。
依存パッケージのライセンス一覧は [LICENSES_DEPENDENCE](LICENSES_DEPENDENCE) にあります。

</details>
