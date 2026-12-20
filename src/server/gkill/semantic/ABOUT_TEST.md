# semantic テスト仕様

## 概要

意味検索のモデルを Go だけで動かすパッケージ `semantic` と、計算したベクトルを保存する `api/semantic_search` のテスト。
設計と却下案は [ADR-0118](../../../../documents/adr/0118-semantic-search-runs-in-process.md)。

## テストフレームワーク

Go `testing` パッケージ。本物のモデル（数百 MB）は使わず、`testdata/tiny/` の小さなモデル（乱数の重み・2層）で計算の正しさだけを見る。
このモデルの近さに意味は無い。

## テストファイル一覧

| ファイル | テスト内容 |
|---------|-----------|
| `model_test.go` | 下の表 |
| `../api/semantic_search/vector_store_test.go` | データのファイル `vectors.bin`。追記して開き直せること、途中で切れた・目印が違う・モデルの版が違うファイルから作り直せること、30 日使わなかった分だけを片付けること |
| `../api/semantic_search/cluster_tree_test.go` | 概念の分け方。大きさの違う話題が別々になること、同じ入力から同じ結果になること、どの話題とも違うものを未分類にすること、似たものを避けて選ぶこと |
| `../api/semantic_search/cluster_build_test.go` | 概念の木の作り方。広い概念へのまとめ方と名前、作り直しても ID・場所・名前が変わらないこと、画像を文の概念へ入れること、2つの概念に入ること、And で「残りにも近い」とみなす差 |
| `../api/semantic_search/cluster_vocabulary_test.go` | 名前に使う言葉の表と、前もって計算した値（`text.bin`・`image.bin`）が合っていること（表だけを直すと失敗する）。計算し直すのは同じファイルの `TestWriteClusterVocabulary` で、環境変数を付けたときだけ動く |
| `../api/semantic_search/select_matches_test.go` | 文と画像を一緒に探したときの並べ方。対象の中の順位で合わせ、1つの対象で上位が埋まらないこと |
| `../api/semantic_search/semantic_scale_bench_test.go` | 1千・1万・10万件の合成ベクトルで、読み込み・検索・概念の作成・追加の時間とメモリを測るベンチ（`go test -bench Scale`） |
| `../api/gkill_server_api/semantic_clusters_test.go` | 概念・ファイルの中・画像・多様性・周辺の記録の API。隠した記録が件数・言葉・例に出ないこと、And / Or、名前を付けること、無くなった ID が 0 件と理由になること |
| `../semantic_engine/semantic_engine_test.go` | 画像検索のモデルを動かす子プロセス。テストの exe 自身を llama-server の代わりに起動する |
| `../content_extractor/content_extractor_test.go` | ファイルの中身の取り出し。形式ごとの場所の形、上限、壊れたファイル |
| `../main/common/generate_semantic_files_test.go` | ファイルの中・画像・録音を作る順、中断と再開、失敗の記録 |

| 見張っていること（`model_test.go`） | 外れるとどうなるか |
|---|---|
| `testdata/tiny/expected.json`（PyTorch で計算した文の区切りとベクトル）と一致する | エラーにならないまま、無関係な記録が「近い」として出る |
| 検索文と記録の文で、頭に付ける言葉が違う | 同じく、精度だけが落ちる |
| 同じモデルを並行に使っても結果が変わらない | 検索が重なったときだけ結果が変わる |
| 取りやめ（context）で計算が止まる | Ctrl+C や時間切れの後も計算を続ける |
| 形の違う・欠けた・大きさの合わないモデルを読まない | 起動中のサーバが panic する |
| 長い文を切るとき、終わりの印を残す | 長い文だけ精度が落ちる |
| 行列の掛け算（CPU のまとめ計算の命令・分けて掛ける順番・余りの列）と GELU の近似が、素朴な計算と合う | 計算を速くする変更で、静かに値がずれる |
| まとめ計算の命令が無い CPU 用の計算も、同じ結果になる | 命令のある PC では、無い側の間違いに気付けない |

検索としての動き（ほかの条件が先に効く・近さの下限・編集への追随・利用者ごとの分離・モデルが無いとき）は、
[`gkill_server_api/semantic_search_test.go`](../api/gkill_server_api/semantic_search_test.go) が HTTP で見る。

## 実行方法

```bash
cd src/server && go test ./gkill/semantic/ ./gkill/semantic_engine/ ./gkill/content_extractor/ ./gkill/api/semantic_search/
```

または:

```bash
npm run test_server
```

**本物のモデルで動くかは、ふだんのテストでは見ていない**（モデルが大きく、リポジトリに入れていない）。モデルや計算を変えたら、環境変数
`GKILL_TEST_SEMANTIC_MODEL_DIR` に、モデルと `expected.json`（PyTorch の出力）を置いたフォルダーを渡して流す。

**まとめ計算の命令は CPU の種類ごとに別のコード。** PC で通っても ARM 側（`matrix_arm64.s`）は動いていない。変えたら、
`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c` で作ったものを ARM の端末でも流す。
