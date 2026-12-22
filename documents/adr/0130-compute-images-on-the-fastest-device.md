# ADR-0130: 画像の検索用データは、その PC で一番速い装置（GPU か CPU）で作る。混ざっても作り直さない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | [ADR-0123](0123-image-search-with-a-second-model.md) / [ADR-1009](1009-install-tools-all-installs-everything.md) / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/external_tools/semantic_image_device.go`（装置を選ぶ）/ `src/server/gkill/external_tools/catalog.go`（配布物の表）/ `src/server/gkill/external_tools/install.go`（Termux の GPU の部品）/ `src/server/gkill/semantic_engine/semantic_engine.go`（GPU の一覧と起動）/ `src/server/gkill/main/common/generate_semantic_files.go`（CPU への切り替え） |

## Context

画像用のモデルは CPU では1枚に数秒かかり、写真が多いと、データを作り終えるまで何日もかかる。GPU があれば桁違いに速いが、
使うには GPU 対応の `llama-server` を自分で入れ、`--semantic_gpu_layers` を付ける必要があった。

ADR-1009 では、install_tools が入れる `llama-server` を Vulkan 版に替える案を見送った。同じ画像でも、CPU と GPU のベクトルが
「全部 cos 0.999 以上」という基準を満たさず、混ざったときに検索がどうなるかが分からなかったため。
そこで、ベクトルの近さではなく、検索の当たり方がどれだけ変わるかを測った（下の表）。変わらなかった。

## Decision

- **install_tools が入れる `llama-server` を Vulkan 版にする。** GPU やドライバーが無ければ、同じプログラムが CPU で動く。CPU 版を入れてある環境では、次の `install_tools` でプログラムだけを取り、モデルは使い回す。それまでは今までどおり CPU で動く
- **`generate_semantic_cache` は、画像と録音を計算する装置を自分で選ぶ。** 計算する画像が初めて出てきたときに CPU と GPU を合成画像で測り、CPU の2倍以上速い GPU のうち一番速いものを使う。無ければ CPU を使う
  - 同じ画像の CPU のベクトルとの近さが 0.99 に届かない GPU は使わない（正しく動いた GPU では 0.997 以上。ベンチ）
  - 結果はモデルのフォルダーの `image_device.json` に置く。見つかった GPU の名前が変わるか、プログラムを新しくしたら測り直す。測っている途中で失敗した GPU があれば、一時的なものかもしれないので覚えない。時間の上限（10分。コードの定数）まで終わらない GPU は、使わないと覚える
  - GPU を先に測り、どれも動かなければ CPU は測らない。動かない GPU のある端末で、毎回 CPU を測る時間がかからないように
  - 測っている途中でプロセスごと止まったことが2回あれば（コードの定数）、プログラムが新しくなるまで GPU を試さない。スマホでは、メモリが足りないと Android が Termux ごと止める。数えないと毎回同じところで止まり、画像のデータがいつまでも作られない
  - 使う装置は出力に出す。`--image_device cpu` なら、いつも CPU で計算する
- **CPU で作ったデータと GPU で作ったデータは、混ざってよい。** どちらで作ったかは記録せず、装置が変わっても作り直さない。今あるデータもそのまま使う
- **GPU が動かなくなったら、同じ画像から CPU で続ける。** その回の残りは CPU で計算し、出力で知らせる。次の回はまた GPU を試す
  - GPU のメモリが足りないときの失敗は、画像が破損しているときと同じ形で返る。計算できるはずの画像を1枚計算して見分け、GPU の失敗なら、その画像を「開けなかった」と記録しない
- **検索文の計算は CPU のまま。** 1文なら CPU でも短く、サーバがふだんから GPU のメモリを使わずに済む。`--device none` を渡す
- **Termux でも、同じしくみでスマホの GPU を使う。** `install_tools semantic_image` が、`pkg` の `llama-cpp` に加えて、足りなければ次の2つを入れる
  - `llama-cpp-backend-vulkan`（GPU で計算する部品）と `vulkan-loader-android`（端末のドライバーにつなぐもの）。前からモデルを入れてある端末でも、次の `install_tools` で足す
  - `vulkan-loader-android` は、`vulkan-loader-generic` とは一緒に入らず、`pkg install -y` で入れると相手が消える。画面を出すために入れている人がいるので、どちらかがあれば触らない
  - 入れられなくても失敗にせず、CPU で計算する。入れた部品のせいで `llama-server` が動かなくなったら外す（CPU で計算するときにも読み込まれるため）
  - `pkg` は、モデルのフォルダーを変えずにプログラムだけを新しくする。測った結果にはプログラムの大きさと日時も残し、変わったら測り直す
- `--semantic_gpu_layers` は廃止した。公開したバージョンには入っていない

## Rejected alternatives

- **1人分のデータは1つの装置だけで作る**（作った装置をサーバが記録し、替わったら画像のデータの作り直しを案内する。GPU が使えない回は画像を休む）—
  混ざっても当たり方が変わらないと分かったので、防ぐ理由が無くなった。サーバの API・消すコマンド・画面の案内が増え、GPU が使えない間は新しい写真が探せない

- **1件ごとに、作った装置を記録する** — 保存の形が変わる。記録しても、検索のときに使い道が無い

- **GPU があれば、測らずに使う** — 内蔵の GPU には、CPU とほとんど速さが変わらないものがあった（下の表）。名前や種類からは、速さも、正しい値になるかも分からない

- **CUDA 版など、メーカーごとの配布物を選んで入れる** — メーカーごとに配布物と確認が増える。Vulkan 版1つで、NVIDIA でも CPU の約 50 倍以上の速さが出た（ベンチ）

- **Termux では OpenCL の部品（`llama-cpp-backend-opencl`）を使う** — 端末のドライバーにつなぐ設定が機種ごとに要る。Vulkan なら PC と同じ部品とコードで済む

- **文用のモデル（ruri-v3-70m）も GPU で動かす** — gkill の中の Go の実装で動いていて、CPU でも速い

## Consequences

**GPU で作る間は、GPU のメモリを約 1.2 GB 使う（ベンチ）。** 毎日のタスクでも同じ。使われたくなければ `--image_device cpu` を付ける。

**初めての1回は、測るのに1〜2分かかる。** スマホでは数分かかることがある。失敗する GPU がある環境では、覚えないので毎回試す。

**ドライバーを新しくして速さが変わっても、測り直さない。** `image_device.json` を消すと測り直す。

**llama.cpp のバージョンを上げるときは、CPU と GPU の両方で、今のデータとの近さを確かめる。** データは作り直さないので、値が離れると、古い画像と新しい画像で当たりやすさが変わる。

次のものでは確かめていない: AMD の GPU、ARM64 の Windows と Linux、Linux の実機の GPU、スマホの実機の GPU。値が違えば使わない仕組みと、CPU への切り替えに任せている。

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

Termux は x86_64 のエミュレータで確かめた（llama.cpp 1.2.0）。上の2つのパッケージが入り、`llama-server` から GPU が見えた。エミュレータの GPU は必要な機能が足りず、起動して数秒で失敗し、CPU に切り替わった。

## Related tests

- `src/server/gkill/external_tools/semantic_image_device_test.go` — 装置の選び方と、測った結果を覚えること
- `src/server/gkill/main/common/generate_semantic_files_test.go` — GPU が動かなくなったら CPU で続けること、GPU の失敗を画像のせいにしないこと
- `src/server/gkill/semantic_engine/semantic_engine_test.go` — GPU の一覧の読み取りと、起動の引数
- `src/server/gkill/external_tools/install_all_test.go` — 配布物の表が Vulkan の部品を取り出すこと、Termux で足りない部品だけを入れること
