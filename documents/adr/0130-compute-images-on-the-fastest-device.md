# ADR-0130: 画像の検索用データは、その PC で一番速い装置（GPU か CPU）で作る。混ざっても作り直さない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-23 |
| Sources | [ADR-0123](0123-image-search-with-a-second-model.md) / [ADR-1009](1009-install-tools-all-installs-everything.md) / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/external_tools/semantic_image_device.go`（装置を選ぶ）/ `src/server/gkill/external_tools/catalog.go`（配布物の表）/ `src/server/gkill/external_tools/install.go`（Termux の GPU の部品）/ `src/server/gkill/external_tools/semantic_image_model.go`（端末のドライバーにつなぐフォルダー）/ `src/server/gkill/semantic_engine/semantic_engine.go`（GPU の一覧と起動）/ `src/server/gkill/main/common/generate_semantic_files.go`（CPU への切り替え） |

## Context

画像用のモデルは CPU では1枚に数秒かかり、写真が多いと、データを作り終えるまで何日もかかる。GPU があれば桁違いに速いが、
使うには GPU 対応の `llama-server` を自分で入れ、`--semantic_gpu_layers` を付ける必要があった。

ADR-1009 では、install_tools が入れる `llama-server` を Vulkan 版に替える案を見送った。同じ画像でも、CPU と GPU のベクトルが
「全部 cos 0.999 以上」という基準を満たさず、混ざったときに検索がどうなるかが分からなかったため。
そこで、ベクトルの近さではなく、検索の当たり方がどれだけ変わるかを測った（下の表）。変わらなかった。

## Decision

- **install_tools が入れる `llama-server` を Vulkan 版にする。** GPU やドライバーが無ければ、同じプログラムが CPU で動く。CPU 版を入れてある環境では、次の `install_tools` でプログラムだけを取り、モデルは使い回す。それまでは今までどおり CPU で動く
- **`generate_semantic_cache` は、画像と録音を計算する装置と計算のしかたを、自分で試して選ぶ。** 計算する画像が初めて出てきたときに、CPU と、GPU ごとの5通りの方法（`gpuMethods`。コード由来）を合成画像で測り、一番速いものを保存して使う
  - GPU の方法は、「そのまま」と、flash attention・行列の命令・16ビットの命令・整数の命令を順に減らしたもの。どの機能でエラーになったり違う値になったりするかは端末ごとに違い、GPU の名前からは分からない。機種ごとの対応表は作らない
  - 後で試した方法は、1割以上速いときだけ選ぶ。速い GPU では、方法による差より測るたびの差のほうが大きく、意味なく機能を減らしてしまう。ほかの GPU より5倍以上遅い GPU では、残りの方法を試さない（どちらもコードの定数）
  - 同じ画像の CPU のベクトルとの近さが 0.99 に届かない方法は使わない（正しく動いた GPU では 0.997 以上。ベンチ）。計算するたびに違う値になる GPU があったので、計算した回数ぶん全部を比べる
  - 初めに測った CPU のほうが速かったときは、GPU を試した後に CPU をもう一度測って比べる。スマホの CPU は、続けて使うと何倍も遅くなることがある
  - 結果はモデルのフォルダーの `image_device.json` に、1つ試すたびに保存する。途中で止めても、次の回は続きから試す。見つかった GPU の名前・プログラム・試す方法のどれかが変わったら測り直す。時間の上限（1つの方法につき5分。コードの定数）まで終わらない GPU は、使わないと覚える
  - どの方法でもエラーになった GPU は、ほかのプログラムがメモリを使っているだけかもしれないので、次の回にも試す。3回続いたら（コードの定数）、使わないと覚える
  - 測っている途中でプロセスごと止まったら、次の回はその方法を飛ばす。2回止まったら（コードの定数）、残りは試さず、それまでに測れた中から選ぶ。スマホでは、メモリが足りないと Android が Termux ごと止める。飛ばさないと毎回同じところで止まり、画像のデータがいつまでも作られない
  - 使う装置は出力に出す。`--image_device cpu` なら、いつも CPU で計算する
- **CPU で作ったデータと GPU で作ったデータは、混ざってよい。** どちらで作ったかは記録せず、装置が変わっても作り直さない。今あるデータもそのまま使う
- **GPU が動かなくなったら、同じ画像から CPU で続ける。** その回の残りは CPU で計算し、出力で知らせる。次の回はまた GPU を試す
  - GPU のメモリが足りないときの失敗は、画像が破損しているときと同じ形で返る。計算できるはずの画像を1枚計算して見分け、GPU の失敗なら、その画像を「開けなかった」と記録しない
- **検索文の計算は CPU のまま。** 1文なら CPU でも短く、サーバがふだんから GPU のメモリを使わずに済む。`--device none` を渡す
- **Termux でも、同じしくみでスマホの GPU を使う。** `install_tools semantic_image` が、`pkg` の `llama-cpp` に加えて、無ければ `llama-cpp-backend-vulkan`（GPU で計算する部品）を入れる。前からモデルを入れてある端末でも、次の `install_tools`（`all` でも、Termux のセットアップで更新したときでも）で足す。入れられなくても失敗にせず、CPU で計算する
  - **端末のドライバーには、パッケージではなく、`llama-server` を動かすときの環境変数でつなぐ。** Android 本体の `/system/lib64/libvulkan.so` を指すリンクだけを置いたフォルダーを `$PREFIX/var/lib/gkill` の中に作り（モデルのフォルダーは共有ストレージにあることが多く、そこにはリンクを作れない）、`LD_LIBRARY_PATH` の先頭に足す。`ffmpeg` と一緒に入る `vulkan-loader-generic` が同じ名前の部品を置いていて、そのままでは端末の GPU が見えない
  - `LD_LIBRARY_PATH` を渡すのは、GPU の一覧を調べるときと GPU で計算するときだけ。CPU で計算するときにも渡すと、端末のドライバーの不具合で CPU でも計算できなくなる
  - `pkg` は、モデルのフォルダーを変えずにプログラムだけを新しくする。測った結果にはプログラムの大きさと日時も残し、変わったら測り直す
- `--semantic_gpu_layers` は廃止した。公開したバージョンには入っていない

## Rejected alternatives

- **1人分のデータは1つの装置だけで作る**（作った装置をサーバが記録し、替わったら画像のデータの作り直しを案内する。GPU が使えない回は画像を休む）—
  混ざっても当たり方が変わらないと分かったので、防ぐ理由が無くなった。サーバの API・消すコマンド・画面の案内が増え、GPU が使えない間は新しい写真が探せない

- **1件ごとに、作った装置を記録する** — 保存の形が変わる。記録しても、検索のときに使い道が無い

- **CPU の2倍以上速い GPU だけを使う**（初めはこうしていた）— スマホの GPU は、CPU より速くて安定していても2倍には届かず、使われなかった（下の表）。CPU が空くので、差が小さくても GPU を使う意味がある

- **CPU と GPU で同時に計算する** — スマホで試すと、GPU だけのときの約 1.3 倍の速さだった（ベンチ）。モデルを2つ読み込むのでメモリが倍要り、GPU も続けるうちに遅くなったので、見送った

- **GPU があれば、測らずに使う** — 内蔵の GPU には、CPU とほとんど速さが変わらないものがあった（下の表）。名前や種類からは、速さも、正しい値になるかも分からない

- **CUDA 版など、メーカーごとの配布物を選んで入れる** — メーカーごとに配布物と確認が増える。Vulkan 版1つで、NVIDIA でも CPU の約 50 倍以上の速さが出た（ベンチ）

- **Termux で、端末のドライバーにつなぐパッケージ（`vulkan-loader-android`）を入れる** — `vulkan-loader-generic` とは一緒に入らず、入れると相手と、相手を必要とするパッケージが消える。`vulkan-loader-generic` があれば入れない形で一度作ったが、`install_tools all` が入れる `ffmpeg` と一緒に必ず入るので、ふつうの端末では GPU が見えなかった

- **Termux では OpenCL の部品（`llama-cpp-backend-opencl`）を使う** — 端末のドライバーにつなぐ設定が機種ごとに要る。Vulkan なら PC と同じ部品とコードで済む

- **文用のモデル（ruri-v3-70m）も GPU で動かす** — gkill の中の Go の実装で動いていて、CPU でも速い

## Consequences

**GPU で作る間は、GPU のメモリを約 1.2 GB 使う（ベンチ）。** 毎日のタスクでも同じ。使われたくなければ `--image_device cpu` を付ける。

**初めての1回は、いろいろな方法を試すので数分かかる。** スマホでは10分ほどかかることがある。どの方法でもエラーになる GPU がある環境では、3回目まで毎回試す（コードの定数）。

**ドライバーを新しくして速さが変わっても、測り直さない。** `--remeasure` を付けると測り直す（2026-12-28 に追加。ADR-0132）。

**llama.cpp のバージョンを上げるときは、CPU と GPU の両方で、今のデータとの近さを確かめる。** データは作り直さないので、値が離れると、古い画像と新しい画像で当たりやすさが変わる。

次のものでは確かめていない: AMD の GPU、ARM64 の Windows と Linux、Linux の実機の GPU。値が違えば使わない仕組みと、CPU への切り替えに任せている。

## Evidence

検索の当たり方（ベンチ。COCO val2017 の200枚に、STAIR Captions の説明文400件で検索。llama.cpp b13505。検索文は CPU で計算）。「混在」は、半分の画像を無作為に NVIDIA のデータに替えた100通り:

| 画像のデータ | 1位 | 5位以内 | 10位以内 | 当たりの中央 | 下限 0.66 以上の当たり |
|---|---|---|---|---|---|
| CPU だけ | 86.00% | 98.50% | 98.75% | 0.728 | 95.50% |
| NVIDIA だけ | 87.00% | 98.25% | 98.75% | 0.728 | 95.75% |
| 混在（100通りの幅） | 85.75〜87.00% | 98.25〜98.50% | 98.75% | — | — |

似た画像を探すとき（同じベンチ）、上位10件のうち CPU だけのときと同じ画像の割合は、NVIDIA だけで 97.1%、混在の一番悪いもので 97.5%。

装置ごとの速さと値（ベンチ。Windows x64。CPU は4スレッド）:

| 装置 | 画像1枚 | CPU のベクトルとの近さ |
|---|---|---|
| CPU | 約 7 秒 | — |
| NVIDIA の GPU | 約 0.13 秒 | 200枚で最小 0.9976・平均 0.9998 |
| Intel の内蔵 GPU | 約 6.5 秒 | 10枚で最小 0.9980 |

録音は、合成した日本語の音声6本で最小 0.9998（NVIDIA。ベンチ）。

Vulkan 版の CPU での計算は、CPU 版で作ったデータと同じ値になった（ベンチ）。Linux x64 の Vulkan 版は、GPU の無い WSL2 で起動し、CPU で計算できることを確かめた。

Termux は x86_64 のエミュレータで確かめた（llama.cpp 1.2.0）。`ffmpeg` と一緒に `vulkan-loader-generic` が入っていて、そのままでは GPU が見えない状態から、`vulkan-loader-generic` を残したまま GPU が見えた。実機2台でも、同じ環境変数で端末の GPU（PowerVR と Mali）が見えた。エミュレータの GPU は必要な機能が足りず、起動して数秒で失敗し、CPU に切り替わった。

スマホの実機2台（ベンチ。Termux。同じ画像を続けて計算したとき。CPU は4スレッドか3スレッド）:

| 装置と方法 | 画像1枚 | CPU のベクトルとの近さ |
|---|---|---|
| Mali の端末の CPU | 約 9 秒。続けると約 30 秒まで遅くなった回もあった（ベンチ） | — |
| Mali、そのまま | 約 6 秒で、続けても変わらない（ベンチ） | 0.9996 |
| Mali、行列の命令なし | 約 10 秒（ベンチ） | 0.9996 |
| PowerVR の端末の CPU | 約 6〜8 秒。続けると約 13〜20 秒（ベンチ） | — |
| PowerVR、そのまま | エラーで止まる | — |
| PowerVR、機能を減らした方法 | 約 9〜14 秒（ベンチ） | 0.48〜0.69 か、読めない値 |

## Related tests

- `src/server/gkill/external_tools/semantic_image_device_test.go` — 装置の選び方と、測った結果を覚えること
- `src/server/gkill/main/common/generate_semantic_files_test.go` — GPU が動かなくなったら CPU で続けること、GPU の失敗を画像のせいにしないこと
- `src/server/gkill/semantic_engine/semantic_engine_test.go` — GPU の一覧の読み取りと、起動の引数
- `src/server/gkill/external_tools/install_all_test.go` — 配布物の表が Vulkan の部品を取り出すこと、Termux で足りない部品だけを入れること（`all` でも）
- `src/tools/__tests__/termux_setup.test.mjs` — Termux のセットアップで更新したとき、足りない GPU の部品を入れること
