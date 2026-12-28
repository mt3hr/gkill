# ADR-1009: install_tools all は gkill が使うものを全部入れ、その環境で入れられないものだけを飛ばす

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | [ADR-1006](1006-install-tools-puts-ffmpeg-under-gkill-home.md) / [ADR-0123](0123-image-search-with-a-second-model.md) / [ADR-0222](0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/external_tools/catalog.go`（対象の一覧と配布物の表）/ `src/server/gkill/external_tools/install.go`（飛ばす・使い回す・確かめる）/ `src/server/gkill/main/common/install_tools.go`（サブコマンド）/ `src/server/gkill/dao/reps/idf_external_tools.go`（失敗のマークの期限）/ `src/installer/windows/gkill.iss`（「追加ツール」のページ） |

## Context

`install_tools all`（引数なしも同じ）が入れるのは ffmpeg と文用のモデルだけで、画像用のモデル（`semantic_image`）と vips は入らなかった。

- 名前は「全部」なのに、入らないものがあることが画面から分からない。画像の検索は、別の名前を知っている人だけが使えた
- アンインストールは `install_tools all --remove` を呼ぶ。`all` に画像用のモデルが無いので、約 890 MB（`catalog.go` の値）のモデルが残った。無人実行の `none` だけは名指しで足していて、2つの消し方で結果が違った
- vips は「無くても遅くなるだけ」として対象にしていなかった（ADR-1006）。Windows では zip を展開して PATH を通す手順が要り、サーバをサービスで動かすと利用者の PATH が見えないという、ffmpeg で解決したのと同じ問題が残っていた

一方、`all` を増やすだけだと、配布スクリプトのように毎回 `all` を呼ぶ使い方が、Linux（vips の公式の実行ファイルが無い）や 32 ビット ARM（画像用のモデルを動かすプログラムが無い）で毎回失敗になる。

## Decision

- **`all` は、扱うもの全部（ffmpeg・vips・semantic・semantic_image）。** 入れるときも、状態を見るときも、消すときも同じ一覧を使う
- **`all` から来たもののうち、その環境向けの配布物が無いものと、glibc が古くて動かないものは、理由と手動で入れる方法を出して飛ばし、成功（終了コード 0）で終わる。** 名前を書いて指定したもの（`all vips` のように並べて書いたものも）は、これまでどおり失敗にする
  - （2026-12-28 追記）画像用のモデルは、配布物が無い環境でも、利用者が用意した `llama-server` が PATH にあれば、それを使ってモデルだけを入れる。32 ビット ARM 向けは、llama.cpp の公式にも Termux と Ubuntu のパッケージにも無く、gkill で作って配ると、確かめる環境と更新の手間が増えるため。モデルを取る前に起動するかを確かめ、取った後に計算まで確かめる。配布物が動く環境では、PATH にあっても配布物を使う
- **ダウンロードの失敗・ハッシュの不一致・入れたのに動かない場合は、`all` でも失敗にする。** 1つ失敗しても残りは続ける
- **`--remove` は、その環境で入れられるかどうかを調べない。** `install_tools` が置いたものは全部消し、PATH や `pkg` のものには触らない
- **vips も「install_tools が入れたもの → PATH」の順に探す。** 小さい画像では使わない振り分け（ADR-0222）は変えない
  - Windows は libvips の公式ビルドの **web 版**。Termux は `pkg` の `libvips`。Linux と macOS は、OS のパッケージで入れるコマンドを案内するだけにする（`sudo` は gkill から実行しない）
  - vips を入れる前に付いたサムネイルの「作れない」のマークは、ffmpeg と同じく1回だけやり直す。互換動画は vips を使わないので、やり直さない
- **モデルのファイルは使い回す。** 今入っているバージョンに、大きさと SHA-256 が表と同じファイルがあれば、ダウンロードせずにハードリンクを作る（作れなければコピーする）。動かすプログラムだけを新しくするときに、約 860 MB（`catalog.go` の値）のモデルを取り直さないため
- **画像用のモデルを動かす `llama-server` は、CPU 版のまま。** Vulkan 版への切り替えは、先に決めた基準の1つを満たさなかった（下の表）
  - （2026-12-22 追記、[ADR-0130](0130-compute-images-on-the-fastest-device.md)）検索の当たり方で測り直したところ、CPU と GPU のデータが混ざっても変わらなかったので、Vulkan 版に替えた

変わるのは、ADR-1006・ADR-0123・ADR-0222 のうち `all` の中身と vips の扱いだけで、残りの決定はそのまま使う。
インストーラーの「追加ツール」は、初めて入れるときはどれもチェックなしのまま。配布物に同梱しない方針（ADR-1006）も変えない。

## Rejected alternatives

- **`all` に画像用のモデルを入れないままにする（ADR-0123 の決定）** — 理由は「使わない人に約 890 MB（`catalog.go` の値）を取らせない」だった。
  取る量は増えるが、`all` を選んだ人が使えるものがそろうことと、消し残しが出ないことを優先した。少しだけ欲しい人は、名前を指定するか、インストーラーで選べる

- **消すときだけ別の一覧を使う** — 入れる側の `all` と消す側の `all` が別の意味になり、対象を足すたびに片方を忘れる。今回の消し残しは、まさにこの形で起きた

- **入れられないものは、`all` でも失敗にする** — 毎回 `all` を呼ぶスクリプトが、直しようのない理由で毎回失敗し、本物の失敗（ダウンロードできないなど）に気付けなくなる

- **失敗は全部飛ばして、`all` は常に成功にする** — ダウンロードの失敗まで成功に見える。もう一度実行すれば直るものは、失敗として知らせる

- **vips の all 版を使う** — ADR-0222 の測定に使ったのは all 版だが、web 版との違いは、gkill が安全のために読ませない形式（`VIPS_BLOCK_UNTRUSTED`）と GPL の部品がほとんどだった。
  gkill が渡す引数のままで、読める形式・出力の寸法は同じで、速さの差も誤差の範囲（下の表）。大きさは約半分になる

- **vips の 8.19 系を使う** — 結果は 8.18 系と同じだった。8.18 系は ADR-0222 で測った系列なので、その中で修正の入った最新にした

- **HEIC を vips に読ませる** — 公式の Windows の配布物は、特許のため HEVC の部品を含まない。all 版も web 版も、HEVC で圧縮された HEIC を読めない。今までどおり ffmpeg で作る

- **`llama-server` を Vulkan 版に替える** — GPU があれば画像1枚の計算が桁違いに速くなるが、CPU で作ったデータと GPU で作ったデータが十分に一致しなかった（下の表の (d)）。
  データは少しずつ作り足すので、GPU の有無や `--semantic_gpu_layers` を変えたときに、2種類の値が1つのファイルに混ざる。替えるなら、基準をどこに置くかを先に決め直す必要がある

- **モデルとプログラムを別の対象に分ける** — 使い回しは簡単になるが、`--list` の行とインストーラーの選択肢が増え、片方だけ入った状態を扱うことになる

## Consequences

**Windows の `all` のダウンロードは約 1.3 GB になる**（`catalog.go` の値。前は約 400 MB）。配布スクリプトが `all` を呼んでいれば、次の実行で画像用のモデルも入り、その後の `generate_semantic_cache` は画像と録音のデータも作り始める。要らなければ `ffmpeg vips semantic` と名前を書く。

**飛ばしたことは、終了コードからは分からない。** 出力の「飛ばしました」の行と `--list` の `installable=0` で分かる。必ず要るものは名前を指定して呼ぶ。

**対象を足すときは、`PackageNames` に足すだけで `all` にも `--remove` にも入る。** インストーラーの文言が無いと内部の名前がそのまま出るので、`windows_installer.test.mjs` が一覧と文言を比べる。

**配布物のファイル名は、環境で違う。** Windows の ARM64 だけ CPU の部品が `ggml-cpu.dll` の1つで、取り出すファイルの正規表現が対象にしていなかった。Linux の ARM64 が必要とする glibc も、x64 の 2.34 より新しい 2.38 だった。どちらも約 890 MB（`catalog.go` の値）を取った後の確認で初めて失敗する形だったので、この変更で直し、表のテストに実際のファイル名を載せた。どちらも実機では確かめていない。

**使い回したファイルも、毎回 SHA-256 を確かめる。** モデルの大きさの分だけ読む時間がかかるが、中身の変わったファイルを引き継がない。

## Evidence

vips の配布物（ベンチ。Windows x64。gkill がサムネイルを作るときと同じ引数。大きい JPEG は合成した 4000×3000）:

| 配布物 | ダウンロード | JPEG・PNG・WebP・TIFF・GIF・AVIF | HEIC（HEVC） | 大きい JPEG |
|---|---|---|---|---|
| 8.18.8 の web 版（採用） | 約 11 MB | 作れる | 読めない | 基準 |
| 8.18.8 の all 版 | 約 20 MB | 作れる（同じ寸法） | 読めない | 基準の約 1.1 倍 |
| 8.19.0 の web 版 | 約 11 MB | 作れる（同じ寸法） | 読めない | ほぼ同じ |

`llama-server` の Vulkan 版（llama.cpp b13505。ベンチ。Windows x64。基準は測る前に決めたもの）:

| 確かめたこと | 基準 | 結果 |
|---|---|---|
| (a) Vulkan の使えない PC で動くか | 起動し、CPU で計算できる | 満たした。Vulkan 本体を読み込めない場合も起動し、ベクトルは CPU 版と同じ |
| (b) GPU を使わない指定で、GPU に何も載らないか | 載らない引数がある | 満たした。`-ngl 0` だけでは画像の部品が載って約 1.1 GB の GPU のメモリを使うが、`--device none` を付けると使わない |
| (c) CPU で計算したときの速さとメモリ | CPU 版との差が1割以内 | 満たした。時間の差は約 1%、メモリの差は約 5% |
| (d) CPU と GPU のベクトルの近さ | 全部 cos 0.999 以上で、近い順が入れ替わらない | **満たさなかった。** 22枚で最小 0.9976（NVIDIA）・0.9986（Intel の内蔵）。近い順は、組み合わせの約 1% で入れ替わった |
| (e) GPU を使ったときの速さ | 記録だけ | 1枚あたり、NVIDIA で CPU の約 90 倍。Intel の内蔵ではほぼ同じ |

Linux の Vulkan 版は動かしていない（(d) で見送ったため）。

## Related tests

- `src/server/gkill/external_tools/install_all_test.go` — `all` で全部入って2回目は通信しないこと、入れられないものを飛ばして成功すること、名前を指定すると失敗すること、ダウンロードの失敗などは `all` でも失敗で残りは続くこと、`all --remove` で全部消えること、vips を gkill・PATH の順で探すこと、Termux で `pkg` を使うこと、モデルを使い回すこと、vips と画像用のモデルの配布物の表の形
- `src/server/gkill/external_tools/external_tools_test.go` — 名前の指定の読み取り、動作確認の出力の形（ffmpeg と vips で違う）
- `src/server/gkill/dao/reps/idf_external_tools_test.go` — vips を入れるとサムネイルの「作れない」のマークだけをやり直すこと
- `src/tools/__tests__/windows_installer.test.mjs` — 追加ツールの全部に画面の文言があること、全部外すときに `all` だけを渡すこと
