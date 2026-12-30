# ADR-0136: 文の検索用データも、その端末で一番速い装置（GPU か CPU）で作る。大量に作るときだけ GPU を使う

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Sources | [ADR-0118](0118-semantic-search-runs-in-process.md) / [ADR-0130](0130-compute-images-on-the-fastest-device.md) / [ADR-0132](0132-prepare-media-while-computing.md) / `.claude/skills/gkill-cli-ops/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/main/common/generate_semantic_text.go`（CPU と GPU の切り替え）/ `src/server/gkill/external_tools/semantic_text_device.go`（装置を選ぶ）/ `src/server/gkill/semantic/gguf.go`（モデルの変換）/ `src/server/gkill/semantic_engine/semantic_engine.go`（番号の列をまとめて計算する）/ `src/server/gkill/external_tools/install.go`（`llama-server` を入れる） |

## Context

ADR-0118 では、文（メモ・文書・プラグインの本文）の計算を gkill の中の Go（CPU だけ）で行うと決めた。GPU を使わない理由は、
別のプログラムの起動と切り替えを受け持つことになるのと、初めての1回も一晩で終わるので得が小さいことだった。

その後、2つの前提が変わった。

- 画像の計算（[ADR-0123](0123-image-search-with-a-second-model.md)・ADR-0130）のために、`llama-server` を入れて起動し、装置を測って選び、GPU が失敗したら CPU で続けるしくみができた
- 文書の中とプラグインの本文も対象になり（[ADR-0125](0125-search-inside-files.md)・[ADR-0133](0133-search-plugin-contents-as-displayed.md)）、長い文が大量に増えた。CPU では、長い文は1秒に1〜2件しか計算できない（ベンチ）

一方で、GPU なら必ず速いわけではない。内蔵 GPU では、CPU とほとんど変わらないか、遅いことがあった（下の表）。

## Decision

ADR-0118 と ADR-0130 のうち、「文は GPU で計算しない」と決めた部分だけを置き換える。ほかの決定はそのまま。

- **画像と同じしくみで、文も一番速い装置を測って選ぶ。** GPU ごとの5通りの方法（`gpuMethods`。コード由来）、途中で止まったときの続き、3回続けて失敗した GPU をやめること、`--remeasure` は、どれも画像と同じコードを使う
  - 比べる相手は、gkill の中の Go の計算。`llama-server` の CPU での計算は候補にしない
  - 結果は、文用のモデルのフォルダーの `text_device.json` に保存する。画像の `image_device.json` の形は変えない（変えると、全部の端末で測り直しになる）
  - CPU で計算した値との近さが 0.999（コードの定数）に届かない方法は使わない。同じ重みを使うので、画像の 0.99 より厳しくできる
- **モデルは、入れてある重みから `llama-server` 用の形式（GGUF）に変換する。** GPU を初めて測るときに Go で書き出す（約 143 MB。ベンチ）。ダウンロードは増えない。CPU が選ばれたら消す
- **文を区切るのは Go の側で行い、`llama-server` には番号の列を渡す。** 区切り方の違いで値がずれることが無い
- **1回の実行で、CPU での計算が合計 30 秒を超えたら GPU を使う**（コードの定数）。毎日の少しの追加分では、測ることも GPU の起動もしない。その回にもう装置が決まっていれば、5 秒で使い始める（コードの定数）
- **GPU が失敗したら、その文を CPU で計算して続ける。** 失敗を文のせいにして「計算できない」と記録しない。プログラムが止まったか、計算できるはずの文でも失敗すれば、その回の残りは CPU で計算し、次の回はまた GPU を試す
- **文用と画像用の `llama-server` を、長く同時には動かさない。** 作る種類が替わるときに、使わないほうを止めて GPU のメモリーを空ける
- **文用のモデルだけを入れる環境にも、`llama-server` を入れる。** `install_tools semantic` が `tools/llama_server/` に入れる。画像用のモデルがあれば、そちらに付いているものを使い、二重には入れない。入れられなくても失敗にしない（CPU で計算できる）。Termux では、画像と同じ `pkg` のパッケージを使う
- **作成済みのデータはそのまま使う。** モデルも値も同じなので、`SemanticModelVersion` は変えない。装置が替わっても作り直さない
- **検索文の計算は、サーバの中の Go（CPU）のまま。** 1文なら十分に短く、サーバがふだんから GPU のメモリーを使わずに済む
- `--text_device cpu` を付けると、いつも CPU で計算する

## Rejected alternatives

- **GPU があれば、測らずに使う** — 内蔵 GPU は、CPU とほとんど速さが変わらないか、遅かった（下の表）。画像と同じで、名前からは速さも値の正しさも分からない

- **CPU の計算も `llama-server` に替えて、計算のプログラムを1つにする** — 短い文では Go の計算の半分以下の速さだった（下の表）。Go の計算は検索文のために残るので、減るコードも無い

- **変換済みのモデルを配布元から取る** — ダウンロードが増え、公開されている変換が、今の重みと同じ値になる保証も無い。変換は1秒ほどで終わる（ベンチ）

- **`--image_device` 1つで、文の装置も決める** — 公開済みのフラグの意味が変わる。画像だけ、文だけを CPU にしたい場合にも使えない

- **初めから GPU を使う** — 起動に数秒かかり、初めての端末では測るのに数分かかる。毎日の追加分は CPU だけで先に終わる

- **装置のほかに、まとめる件数も端末ごとに測る** — 8件ずつと16件ずつで、長い文の速さはほとんど変わらなかった（下の表）。測る時間が何倍にもなるので、8件（コードの定数）に決めた

- **文書とプラグインの本文も、計算している間に次の分を1件ずつ準備する**（画像と同じ形。ADR-0132）— 作って、まとまりごとに交互に比べたが、ほとんど速くならなかった。GPU でも、長い文の計算のほうが、ファイルを読む・本文を受け取る時間よりずっと長い。プラグインは1件ずつしか応答できないので、先に受け取ると、画面で記録を開いた人を待たせることにもなる

## Consequences

**GPU を使う端末では、文用のモデルのフォルダーに約 143 MB のファイルが増える（ベンチ）。** 文用のモデルだけを入れる環境では、ダウンロードも約 20〜31 MB 増える（`catalog.go` の値）。

**初めて大量に作るときは、装置を測るので数十秒から数分かかる。**

**llama.cpp のバージョンを上げるときは、文でも CPU の値との近さを確かめる。** 値が違えば使われないので間違ったデータはできないが、気づかないうちに CPU だけの計算に戻る。

次のものでは確かめていない: スマホの実機の GPU、AMD の GPU、ARM64 の Windows と Linux。値が違えば使わないことと、CPU への切り替えに任せている。

## Evidence

計算する場所ごとの速さ（ベンチ。マニュアルの文。4コア8スレッドの PC。llama.cpp b13505。1秒あたりの件数）:

| 計算する場所 | 短い文 | 長い文 |
|---|---|---|
| Go（CPU、8つ同時。ベンチ） | 36 | 1.5 |
| `llama-server` の CPU（ベンチ） | 13 | 1.7 |
| NVIDIA の GPU、1件ずつ（ベンチ） | 53〜103 | 28〜62 |
| NVIDIA の GPU、8件ずつ（ベンチ） | 110〜487 | 65〜89 |
| NVIDIA の GPU、16件ずつ（ベンチ） | 359〜660 | 70〜77 |
| Intel の内蔵 GPU、4件ずつ（ベンチ） | 15〜34 | 1.5〜3.3 |

CPU の値との近さは、どの GPU でも 0.9999 以上だった（ベンチ）。変換は 1.1 秒、`llama-server` の起動は 2.8〜5.6 秒（ベンチ）。

開発用の検証環境の記録で、選ばれた GPU を使って作ると、CPU だけのときの数十倍の速さになった。短い文だけのときは差が小さい。その記録の文を GPU と CPU の両方で計算しても、値は同じだった。計算の途中で `llama-server` を止めると、残りは CPU で計算して終わった。

Termux は x86_64 のエミュレータで確かめた（llama.cpp 1.2.0）。`install_tools semantic` が、足りない GPU の部品だけを入れ、GPU の名前を出した。パッケージが古くて部品を入れられないときも、理由を出して導入は成功した。エミュレータの GPU は必要な機能が足りず、5通りの方法（`gpuMethods`。コード由来）のどれでも動かなかったので、CPU で計算した。

## Related tests

- `src/server/gkill/semantic/gguf_test.go` — 書き出したモデルの中身が元の重みと一致すること、途中で止めたときに何も残らないこと
- `src/server/gkill/semantic_engine/semantic_engine_test.go` — 番号の列をまとめて渡すこと、並び順と長さをそろえること、読めない値をエラーにすること
- `src/server/gkill/external_tools/semantic_text_device_test.go` — 装置の選び方、変換済みのモデルを作る・消す条件、`llama-server` の導入と削除
- `src/server/gkill/main/common/generate_semantic_text_test.go` — 大量に作るときだけ GPU を使うこと、失敗したら CPU で続けること、画像の番で止めること
