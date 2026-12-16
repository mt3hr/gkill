# ADR-1006: ffmpeg は install_tools が配布元から取って $GKILL_HOME/tools に置き、gkill は使うたびに探す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-16 |
| Sources | [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / [ADR-0213](0213-transcode-only-what-the-browser-cannot-play.md) / [ADR-0214](0214-thumbnail-decodes-by-content-not-extension.md) / [ADR-0222](0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md) / [ADR-0717](0717-local-only-rejects-relayed-requests-except-login.md) / [ADR-0118](0118-semantic-search-runs-in-process.md) / [ADR-1007](1007-daily-task-prepares-semantic-cache.md) / `.claude/skills/gkill-cli-ops/SKILL.md` / `.claude/skills/gkill-go-backend/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/external_tools/external_tools.go`（探す）/ `src/server/gkill/external_tools/install.go`（入れる・外す・状態）/ `src/server/gkill/external_tools/download.go`（取得と照合）/ `src/server/gkill/external_tools/catalog.go`（配布物の表）/ `src/server/gkill/external_tools/semantic_model.go`（意味検索のモデル）/ `src/server/gkill/main/common/install_tools.go`（サブコマンド）/ `src/server/gkill/dao/reps/idf_external_tools.go`（サムネイルと互換動画の側の入口・失敗の印の期限）/ `src/installer/windows/gkill.iss`（「追加ツール」のページと保守） |

## Context

動画のサムネイルと、ブラウザで再生できない動画の変換には ffmpeg / ffprobe が要る。HEIC・BMP・TIFF のサムネイルも、vips が無ければ ffmpeg で作る。ところが、入れるのは利用者まかせだった。

- マニュアルに案内が無く、入れていない人の画面では、動画のサムネイルが出ないだけで理由がどこにも出ない
- 配布物は「ffmpeg は入れずに配る」と決めていた（ADR-1004）。初めて使う人ほど、足りないことに気付けない
- gkill は起動時に1回だけ PATH を見て覚えていたので、後から入れてもサーバを再起動するまで使われない
- サーバをサービス（LocalSystem）で動かすと、利用者の PATH に入れた ffmpeg が見えない
- ffmpeg が無い間に一覧を開くと、HEIC・BMP・TIFF に「作れない」の印（`.failed`）が付いていた。後から ffmpeg を入れても、その画像だけサムネイルが作られないまま残る

この後に足す意味検索のモデルも「本体には同梱せず、後から1つのコマンドで入れる」形にするので、入れる仕組みを先に1つ作る（モデルの分は、下の「意味検索のモデル」に追記した）。

## Decision

**`install_tools` サブコマンドが、版を固定した配布物を配布元から直接取り、照合して `$GKILL_HOME/tools/ffmpeg/` に置く。gkill は ffmpeg / ffprobe を「そこ → PATH」の順で、使うたびに探す。**

- **探す・入れるは1つのパッケージ `external_tools` に置く。** サムネイル側（`dao/reps`）とコマンド側（`main/common`）が同じ実装を見る
  - 探した結果は2秒だけ使い回す（一括生成は1件ごとにここを通るため）。サーバの再起動は要らない
  - 「このエンコーダは使えるか」などの覚え込みは、ツールの実体（場所・大きさ・更新時刻）を鍵にする。入れ替わったら調べ直す
- **配布元**: Windows は GyanD/codexffmpeg、64 ビットの Linux（Intel・ARM）は ffmpeg.martin-riedl.de。どちらも版を固定した URL と SHA-256 を公開していて、zip なので標準ライブラリだけで開ける
  - https だけ。大きさと SHA-256 が表と違えば使わない。通信が止まったら打ち切り、やり直す
  - zip の中の名前は表と完全一致のものだけを取り出し、置く名前は表の側が持つ（zip の中身で置き場所の外へ書けない）
- **Termux では `pkg install -y ffmpeg` を代わりに実行する**（Termux 向けに作られたものでないと動かない）。入れた日時だけを残す
- **表に無い環境（macOS・32 ビット ARM の Linux など）は、手で入れる方法を出して失敗にする**
  - Linux の配布物は glibc 2.35 以降（Ubuntu 22.04・Debian 12 以降）でしか動かない。端末の glibc がそれより古ければ、表に無い環境と同じに扱い、**取る前に**やめる。`--list` の `installable` も 0 になる
- **置き方**: 新しい版のフォルダーへ置く → `-version` が動くことを確かめる → 目印のファイル（`installed.json`）を差し替える
  - 途中で失敗しても、今まで使っていた版がそのまま残る
  - 前の版のフォルダーは、動いている ffmpeg が掴んでいることがあるので、その場では消さない。次の実行のとき、24 時間より古ければ消す（同時に走っている別の `install_tools` が置いている途中のフォルダーを消さないため）
- **何度呼んでもよい**: 入っていれば（PATH にあるものも含む）通信せずに成功する。配布スクリプトとインストーラーが毎回呼べる
  - `--ignore_path` を付けると、PATH にあるものを「入っている」と数えない。サーバをサービスで動かしていて、自分からは見えるのにサーバからは見えないときに使う
- **状態は `--list` が1行1件で出す**（`ai_clients detect` と同じ形。ホームには何も作らない）。`--remove` は install_tools が置いたものだけを消す
- **失敗の印には期限を付ける**
  - ffmpeg が無くて作れなかったときは、動画だけでなく静止画にも印を付けない。探した直後に消えていたときも付けない
  - すでに付いている印は、install_tools で ffmpeg を入れた日時より古ければ効かない。今の ffmpeg では試していないため
- **サーバには触らない**。動いていてもいなくてもよく、DB もログも開かない
- **Windows のインストーラーからも入れられる**（新規と、保守の「追加ツールを入れる・外す」。既定は選ばない）。インストーラーはこのコマンドを呼ぶだけ（ADR-1004）
  - いつも `--ignore_path` を付ける。画面で「入れる」と選んだのに、PATH にあるからと何も起きないのを避けるため
  - 進み具合は1割ごとに改行つきの1行で出す。インストーラーは1行ずつ受け取って画面に流すので、行を書き換える形だと固まって見える
  - 失敗の理由は `install_tools` で始まる1行で出す。インストーラーがその1行を知らせの窓に載せる
  - 消すのはアンインストールのとき（記録を残すときも）と、保守でチェックを外したとき
- vips は対象にしない。無くても遅くなるだけで、作れないものは増えない

### 意味検索のモデル（2026-12-16 追記）

`install_tools semantic` で、意味検索のモデル（[ADR-0118](0118-semantic-search-runs-in-process.md)）を `$GKILL_HOME/tools/semantic/` に置く。照合・置き方・失敗したときの扱い・`--list`・`--remove` は ffmpeg と同じ。違うのは次だけ。

- **配布元は Hugging Face の `cl-nagoya/ruri-v3-70m`**（Apache-2.0）。URL はコミットで固定する。ファイル3つを zip ではなくそのまま取る（合わせて約 282 MB。コード由来: `catalog.go` の表）
- **どの環境でも同じものを使う。** 実行ファイルではなく gkill が自分で読むデータなので、OS・CPU・glibc の条件が無い。Termux でも `pkg` ではなく同じものを取る
- **動くことの確かめは、モデルを読み、短い文を1つ計算すること。** `-version` にあたるものが無いため
- PATH にあたるものが無いので、`--ignore_path` を付けても付けなくても同じ
- **`all`（引数を付けないとき）に含める。** 配布スクリプトが1つの行で両方を揃えられる。ffmpeg だけでよい人のために、案内には `install_tools ffmpeg` と名前を付けて書く
- 入れた後に、データの作成（`generate_semantic_cache`）が要ることを出す。モデルだけでは検索結果が出ない
- 版の名前（`SemanticModelVersion`）は、作ったデータと一緒に保存される。変えると全員のデータが作り直しになるので、モデルを本当に替えるときだけ変える

## Rejected alternatives

- **gkill の配布物に ffmpeg を同梱する** — libx264 入りの ffmpeg は GPL で、同梱すると gkill の配布物に GPL の条件（対応するソースの提供など）が付く。
  配布物も1つあたり百 MB 以上増える。利用者の端末が配布元から直接取る形なら、どちらも起きない

- **libx264 の無い LGPL 版を同梱する** — 互換動画の変換は H.264 で書き出すので、ハードウェアのエンコーダが無い端末では変換できない。
  「入っているのに変換されない」が端末ごとに起き、今より分かりにくい

- **「最新版」の URL から取る** — 中身が変わるので SHA-256 を持てず、照合できない。配布元の都合である日から動かなくなっても、gkill 側では気付けない

- **自動更新が続く配布元（BtbN/FFmpeg-Builds など）** — 版を固定したつもりのファイルが、一定の期間で消える。古い版の gkill で `install_tools` が動かなくなる

- **OS のパッケージ管理（winget・apt・brew）に任せる** — winget で入るのは利用者の PATH で、サービスで動かすサーバから見えない。apt は管理者権限が要る。
  入った後に gkill から見えるかが環境で変わる。案内には使うが、コマンドの中では Termux だけにした（Termux は利用者の権限で入り、PATH も1つしか無い）

- **サーバが起動時に自動で取る** — 断りなく百 MB 級の通信をする。社内のネットワークや従量課金の回線で起動しただけで始まる。
  利用者の判断は「設定画面にもボタンは付けない。コマンドとインストーラーから入れる」

- **起動時に1回だけ探す作りのまま、入れた後に再起動を案内する** — インストーラー・配布スクリプト・手で打つ人の全部に「その後に再起動」が要る。
  忘れると、入れたのに使われないまま理由がどこにも出ない

- **見つかるまで PATH を毎回見ない代わりに、ファイルの監視で気付く** — 監視の外し忘れと、置き場所がまだ無いときの扱いが増える。2秒の使い回しで、一括生成の負荷も足りる

- **入れたときに `.failed` の印を全部消して回る** — 印は利用者・rep ごとのキャッシュに散っていて、外付けストレージの走査が要る。サーバが同時に書いている最中でもある。
  日時を比べるだけなら、見たときに1回やり直すだけで済む

- **古い Linux でも動く静的リンクの配布物（johnvansickle.com など）を使う** — 公開しているのは MD5 だけで、版を固定した https の URL と SHA-256 の組にできない

- **意味検索のモデルを、別のサブコマンドで入れる** — 配布スクリプト・インストーラー・Termux の案内の全部で、呼ぶものが2つになる。取得・照合・切り替えは同じなので、表に1つ足すほうが小さい

- **モデルを配布元の main ブランチの URL から取る** — 配布元が差し替えた日から照合に落ち、誰も入れられなくなる。コミットを指す URL なら変わらない

- **PATH にあるものより install_tools のものを後に見る** — PATH に古い ffmpeg があると、入れても使われない。「入れたのに変わらない」になる

## Consequences

**PATH に ffmpeg があっても、install_tools で入れたものがあればそちらを使う。** 戻すには `install_tools ffmpeg --remove`。

**サーバから見える場所は、`install_tools` を実行した人とサーバとで違うことがある。** PATH にあるので「入っている」と答えたのに、サービスで動くサーバからは見えない、が起こりうる。
サーバから見えているかは、`gkill_info.log` の `thumbnail backends detected`（`ffmpeg_source` が `gkill` か `system`）で確かめる。見えていなければ `--ignore_path` を付けて入れ直す。

**手で PATH に置いた ffmpeg は、入れた日時が分からない。** その場合、以前に付いた印はこれまでどおり効く。HEIC などに古い印が残っているときは `clear_cache thumb` が要る。

**環境変数 `GKILL_HOME` は採らない。** サーバも採らないので、採るとサーバの見ない場所へ入れてしまう。ホームを変えて動かしているときは `--gkill_home_dir` を付ける。

**ffmpeg の版は、gkill の版と一緒に上がる。** 表の版を上げると、次の `install_tools` で入れ替わる。上げるときは URL・大きさ・SHA-256（Linux は要る glibc の版も）を揃えて直し、実際に入れて**動画の変換まで**確かめる。
9.1 を入れて初めて、gkill が変換に渡していた `-vsync` が ffmpeg 9 で無くなっていると分かった。サムネイルは作れるのに、変換だけが全部失敗していた。mp4 では書かなくても結果が同じなので外した（PATH に新しい ffmpeg を入れている人にも効く）。

**署名の無い exe が、別のプログラムを取ってきて動かす。** ウイルス対策ソフトに止められることがある。止められたときは今までの状態のまま理由を出し、手で入れる方法を案内する。

**入れると、互換動画のキャッシュでディスクを使う。** これまで作られていなかった変換が動き出すため。入れたときに知らせる。

**動いている gkill が読み込んでいるモデルは、すぐには消せない（Windows）。** gkill は 10 分使わなければ手放す。`--remove` は「使うのはやめた」状態にしてから、消せなかったことと、もう一度実行する時期を出す。

**`install_tools` を引数なしで実行すると、モデルの約 282 MB（コード由来）も取る。** ffmpeg だけを案内する資料・画面では、必ず `ffmpeg` と名前を付ける。

## Evidence

配布物の大きさ（コード由来: `catalog.go` の表。配布元が公開している値）:

| 環境 | 取得量 |
|---|---|
| Windows 64 ビット | 約 119 MB（1本） |
| Linux 64 ビット（Intel） | 約 67 MB（2本） |
| Linux 64 ビット（ARM） | 約 58 MB（2本） |

表の URL から取った zip 5本で、大きさ・SHA-256・zip の中の名前が表と一致することを確かめた（`catalog.go` の値との突き合わせ）。

モデルは、配布元から実際に入れて意味検索が使えること、2回目の実行が通信しないことを確かめた（Windows）。

Windows では、ffmpeg も vips も無い状態で起動したサーバに合成の素材（BMP・TIFF・mp4・AVI）を置き、`install_tools` の後に再起動なしでサムネイルと変換ができることを通しで確かめた。
Linux は glibc が古い環境で、取る前に止まって案内が出ることを確かめた。glibc 2.35 以降の Linux での通しは、まだ確かめていない。

`-vsync vfr` を外しても結果が変わらないことは、コマ間隔がばらばらの合成素材で、外した場合と付けた場合のコマの時刻が全部一致することで確かめた（`-vsync` がまだ使える版と 9.1 の両方）。

## Related tests

- `src/server/gkill/external_tools/external_tools_test.go` — 偽の https の配布サーバを相手に、入れた後はその場で使われ2回目は通信しないこと、中身の違い・大きすぎる・途中で切れる・止まる・404・https でない・動かない版ではどれも今までの版が残ること、壊れた版を入れ直すこと、PATH にあれば入れないこと（`--ignore_path` で変わること）、ffmpeg か ffprobe の片方だけでは足りないと見ること、版上げと前の版の後片付け、中止したら何も残らないこと、Termux では pkg を使うこと、glibc の古い Linux では取る前にやめること、目印のファイルが壊れていても置き場所の外を起動しないこと、別のプロセスが入れたことに気付くこと、配布物の表の形
- `src/server/gkill/external_tools/semantic_model_test.go` — モデルを入れたらその場で見つかり2回目は通信しないこと、読めないモデルでは今までの版が残ること、どの環境でも同じものを入れること（Termux でも `pkg` を使わない）、`--remove` と `--list`、表が版を固定した URL と読み込みに要るファイルの組になっていること
- `src/server/gkill/main/common/install_tools_test.go` — ホームがサーバと同じ決まり方をすること、`--list` がホームに何も作らないこと、知らない名前を拒むこと、`--list` / `--remove` / `--ignore_path` を同時に指定できないこと
- `src/server/gkill/dao/reps/idf_external_tools_test.go` — ffmpeg が無い間に印を付けず、入れたら再起動なしでサムネイルができること、入れた日時より古い印を無視して1回だけやり直すこと、互換動画の印も同じであること、探した直後に消えた ffmpeg で印を付けないこと、ffmpeg が入れ替わったら能力を調べ直すこと、変換の引数に ffmpeg 9 で無くなったオプションが無いこと
- `src/tools/__tests__/windows_installer.test.mjs` — インストーラーが読む `--list` の項目の名前と、失敗の行の書き出しが Go の側と合っていること、入れる・外すのは選んだときだけで `setup` が成功した後であること、アンインストールではサーバを止めた後に消すこと
- `src/server/gkill/dao/reps/idf_ffmpeg_input_formats_test.go` — 外部ツールを `external_tools` の返した場所からだけ起動し、入力のある呼び出しに形式の制限（ADR-0717）が付いたままであること
