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
| `gguf_test.go` | `llama-server` 用の形式（GGUF）への変換（ADR-0136）。書き出した重みと言葉の一覧が元のモデルと一致すること、途中で止めたら何も残らないこと、文を番号の列にした結果が計算のときと同じこと、16ビットの小数への変換 |
| `../api/semantic_search/vector_store_test.go` | データのファイル `vectors.bin`。追記して開き直せること、途中で切れた・先頭の識別用の文字列が違う・モデルのバージョンが違うファイルから作り直せること、30 日使わなかった分だけを片付けること |
| `../api/semantic_search/attached_key_cache_test.go` | 付随テキストの文のキーを文そのもので覚える `userState.attachedKeys`。計算し直した値と同じこと、中身が同じなら別の文字列でも覚えた値を使うこと、覚えた文が多すぎたら忘れること（ADR-0118 の追記） |
| `../api/semantic_search/select_matches_test.go` | 文と画像を一緒に探したときの並べ方。対象の中の順位で合わせ、1つの対象で上位が埋まらないこと |
| `../api/semantic_search/file_index_test.go` | 写真やファイルを調べた結果の索引。追記して開き直せること、同じ ID は後の行を使うこと、末尾が切れた・検査の値が合わないファイルからの回復、使わない行が増えたときの書き直し |
| `../api/semantic_search/cache_status_test.go` | データ作成の進み具合。件数と速さの数え方（同じファイルを二重に数えないこと、止めていた時間を速さに入れないこと）、数えている途中かどうか、今も実行中かの判定、`status.json` が読めないときに空から数え直すこと、サーバを動かしたまま消されたら覚えていた進み具合も捨てること（保存に一度も成功していなければ捨てない） |
| `../api/semantic_search/runs_test.go` | いま動いているデータ作成の一覧（ADR-0137）。報告が途絶えたら終わったとみなすこと、停止が別の利用者と後から始まった実行に効かないこと、二重に始めないこと、失敗を覚えること |
| `../api/semantic_search/semantic_scale_bench_test.go` | 1千・1万・10万件の合成ベクトルで、読み込み・検索・追加の時間とメモリを測るベンチ（`go test -bench Scale`） |
| `../api/gkill_server_api/semantic_files_test.go` | ファイルの中・画像・多様性・関わりのある記録・意味検索の状態の API。隠した記録が返らないこと、同じ PC 以外からの要求にはファイルのパスを返さないこと |
| `../api/gkill_server_api/semantic_plugin_test.go` | プラグインの本文と、本文の画像を意味で探す（ADR-0133・0135）。テストの exe 自身をプラグインとして起動する |
| `../api/gkill_server_api/handle_get_related_kyous_test.go` | 関連する記録（`/api/get_related_kyous`）。意味の近い記録の下限は記録どうし用の値を使い利用者の設定を使わないこと、`total_count` は上限で切る前の件数であること、同じ場所で別のときに付けた記録（ADR-0126） |
| `../api/gkill_server_api/semantic_similar_test.go` | 似た記録を探す条件（`similar_kyou_id`。ADR-0126） |
| `../api/gkill_server_api/semantic_cache_run_test.go` | 画面からのデータ作成の開始・停止と、作成中のプロセスからの報告（ADR-0137） |
| `../semantic_engine/semantic_engine_test.go` | 画像検索のモデルと、GPU で計算するときの文用のモデルを動かす子プロセス。テストの exe 自身を llama-server の代わりに起動する |
| `../content_extractor/content_extractor_test.go` | ファイルの中身の取り出し。形式ごとの場所の形、上限、破損したファイル |
| `../content_extractor/html_test.go` | プラグインの本文の HTML から、開いたときに見えている文字と、埋め込まれた画像・添付の写真を取り出す（ADR-0133・0135・0329）。太字やリンクで文を分けないこと、閉じた `<details>`・`hidden`・`<script>` などの扱い、長い本文の区切り |
| `../main/common/generate_semantic_files_test.go` | ファイルの中・プラグインの本文・画像・録音を作る順、中断と再開、失敗の記録。応答しないプラグインだけを飛ばすこと（ADR-0133）。GPU が動かなくなったら同じ画像から CPU で続け、その画像を「開けなかった」にしないこと（ADR-0130） |
| `../main/common/generate_semantic_prepare_test.go` | 計算している間に次のファイルを準備すること（ADR-0132） |
| `../main/common/generate_semantic_text_test.go` | 文を CPU と GPU のどちらで計算するかの切り替え（ADR-0136） |
| `../main/common/generate_semantic_report_test.go` | 動いていることの報告と、画面から止められたときの終わり方（ADR-0137） |

| 確かめていること（`model_test.go`） | 守られないとどうなるか |
|---|---|
| `testdata/tiny/expected.json`（PyTorch で計算した文の区切りとベクトル）と一致する | エラーにならないまま、無関係な記録が「近い」として出る |
| 検索文と記録の文で、先頭に付ける言葉が違う | 同じく、精度だけが下がる |
| 同じモデルを並行に使っても結果が変わらない | 検索が重なったときだけ結果が変わる |
| 取りやめ（context）で計算が止まる | Ctrl+C や時間切れの後も計算を続ける |
| 形の違う・欠けた・大きさの合わないモデルを読まない | 起動中のサーバが panic する |
| 長い文を切るとき、終わりの記号を残す | 長い文だけ精度が下がる |
| 行列の掛け算（CPU のまとめ計算の命令・分けて掛ける順番・余りの列）と GELU の近似が、高速化していない計算と合う | 計算を速くする変更で、値がずれたことに気づけない |
| まとめ計算の命令が無い CPU 用の計算も、同じ結果になる | 命令のある PC では、無い側の間違いに気付けない |

検索としての動き（ほかの条件が先に適用される・近さの下限・編集が反映されること・利用者ごとの分離・モデルが無いとき）は、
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
`GKILL_TEST_SEMANTIC_MODEL_DIR` に、モデルと `expected.json`（PyTorch の出力）を置いたフォルダーを渡して実行する。

**まとめ計算の命令は CPU の種類ごとに別のコード。** PC で通っても ARM 側（`matrix_arm64.s`）は動いていない。変えたら、
`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c` で作ったものを ARM の端末でも実行する。
