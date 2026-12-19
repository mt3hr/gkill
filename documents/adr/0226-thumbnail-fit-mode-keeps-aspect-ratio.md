# ADR-0226: サムネイルに縦横比を保つ fit を足し、デフォルトの中央切り抜きは変えない。MCP は縮めて取るとき fit をデフォルトで明示する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-13 |
| Sources | [ADR-0222](0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md) / [ADR-0606](0606-idf-file-reaches-ai-through-payload.md) / `.claude/skills/gkill-go-backend/SKILL.md`「静止画のサムネイルは vips があれば CLI で作り、無ければ Go → ffmpeg で作る。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/idf_thumb_file_server.go`（`thumbMode` / `parseThumbMode` / `thumbCacheNameFor` / `fitThumbSize`）/ `src/server/gkill/mcp/payload.go`（`DefaultThumbMode`）/ `src/server/gkill/mcp/read_handlers.go`（`handleGetIdfFile`）/ `src/server/gkill/mcp/http_transport.go`（`HandleFileServe`） |

## Context

`/files/...?thumb=WxH` のサムネイルは、3つのバックエンド（vips の `--crop centre`、Go の `cropCenterToAspect`、
ffmpeg の `crop`）のどれでも、箱いっぱいになるよう中央を切り抜いて作っていた。Web の一覧のマスは正方形なので、
これは一覧のための形である。

MCP の `gkill_get_idf_file` は `thumb` をそのまま gkill へ渡していたので、AI が縮めて取った写真はいつも正方形に切られていた。
横長の写真では左右が、縦長の写真では上下が切れる。AI はそれが切り抜きだと知らずに読むので、皿の端の料理・レシートの端の行・
集合写真の端の人を、無いものとして答える。HTTP の `file_url`（`?thumb=1024x1024`）も同じだった。
これを使う周辺アプリも同じ形を受け取っていた: 時計・眼鏡の会話アプリは MCP 経由で `thumb:"768x768"` を渡し、
食事の記録アプリは原本を読めないとき（HEIC・上限超え）だけ `?thumb=` を代わりに使う。VR の展示は、写真を額に収めるときに
テクスチャの縦横比を使うので、どの写真も正方形で飾られていた。

デフォルトを縦横比を保つ形に替えることはできない。一覧のマスは正方形を前提にしているし、ADR-0222 の (4) のとおり、
キャッシュ名を変えると利用者ごとの数十万件を作り直すことになる。

## Decision

- `?thumb=WxH&thumb_mode=fit` を足す。fit は縦横比を保って箱に収め、拡大はしない（vips は `--crop` を外して `--size down`、
  Go は `fitThumbSize` で切り抜かずに寸法を決める、ffmpeg は `force_original_aspect_ratio=decrease` に `min(W,iw)` を添える）。
  動画のポスターにも通す。`thumb_mode` が無いとき・`crop` のときは今までどおり中央で切り抜く。未定義の値は、形の崩れた `thumb` と同じく原本を返す。
- キャッシュ名は fit のときだけ `{sha1}_{サイズ}_{W}x{H}_fit.jpg` にする。切り抜きの名前は1文字も変えない。`.failed` のマークと ETag は名前をもとに決まるので、これで別々になる。
- MCP は縮めて取るとき、いつも `thumb_mode` を明示して gkill へ渡す（デフォルトは `fit`、`thumb_mode:"crop"` で切り抜き）。
  `file_url` の配信も `?thumb=` を転送するときにデフォルトで `fit` を付ける。`file_url` の文字列そのものは変えない。応答には `thumb_mode` を返す。
- 周辺アプリは自分の `?thumb=` に `&thumb_mode=fit` を足す（食事の記録・VR）。MCP 経由の会話アプリは MCP のデフォルトで直るので改修しない。

## Rejected alternatives

- **gkill のデフォルトを fit に替える。** 一覧のマスが正方形でなくなる。キャッシュ名を変えずに中身だけ替えると、古い切り抜きのキャッシュと
  新しい fit のキャッシュが同じ名前で混ざり、どちらが返るかが生成の時期で決まる。名前を変えれば作り直しになる（ADR-0222 の (4)）
- **MCP が原本を取って、MCP の中で縮める。** MCP のプロセスに画像のデコードを入れることになり、Go で読めない HEIC は縮められない。
  サムネイルの3段階（vips → Go → ffmpeg）とキャッシュをもう1つ作ることになる。しかも数十 MB の原本を毎回転送してから捨てる
- **箱の残りを黒で埋めて W×H ちょうどにする（レターボックス）。** AI に余白の部分を読ませることになり、バイトも無駄になる。
  縦横比が欲しい読み手は、画像の寸法そのものから読めばよい
- **fit で拡大も許す。** 小さい画像がぼやけて大きくなるだけで、読める情報は増えない。サイズの上限にも近づく
- **縮め方を `thumb` の値に混ぜる（`1024x1024f` など）。** 古い gkill は形の崩れた `thumb` に原本を返す（`thumbParamRe` に合わない）ので、
  上限超えの原本が周辺アプリへ渡る。別の引数なら、古い gkill はそれを無視して今までどおり切り抜くだけで済む
- **`thumb_mode` を `thumb` なしで渡されたら拒否する。** `is_video` と違い、`thumb` なしで返る原本はもともと切り抜かれていない。
  拒否しても AI に通信を1回増やさせるだけなので、エラーを出さずに捨てる

## Consequences

- 同じ画像に、Web が作る切り抜きと MCP・周辺アプリが作る fit の2つのキャッシュができうる。fit は頼まれたときにしか作らない
  （一括生成の `GenerateThumbCacheFor` は切り抜きのまま）ので、増えるのは AI と周辺アプリが見た分だけ。`clear_cache thumb` は同じフォルダなので両方消す
- 古い gkill は `thumb_mode` を知らないので無視して切り抜く。周辺アプリは正しく動き続け、今の挙動に戻るだけ
- エラーの出ない問題: MCP の `handleGetIdfFile` か `HandleFileServe` から `thumb_mode` を外しても、gkill は切り抜きのサムネイルを
  正常に返すので、エラーは出ない。AI はまた端の欠けた写真を読む。MCP の単体テスト（クエリの文字列）とゴールデンの上流要求で止める
- エラーの出ない問題: 切り抜きのキャッシュ名に `_crop` などを足すと、既存のキャッシュが全部「無い」扱いになり、作り直しが始まる。
  `TestThumbCacheNameKeepsCropNameAndSeparatesFit` がデフォルトの名前を固定する

## Evidence

- テスト由来の寸法: 2000x500 を 400x400 に収めると 400x100、300x100 を 400x400 に収めると拡大せず 300x100、
  向き 5〜8 の 30x10 の画像を 80x30 に収めると 10x30（`idf_thumb_fit_test.go`）
- 合成した 300x100 の PNG を実際のツールに通した確認: ffmpeg・vips とも、fit の 64x64 で 64x21、1000x1000 で拡大せず 300x100。
  切り抜きの 64x64 は 64x64 のまま
- MCP の tools/list は `thumb_mode` の説明のぶん、read と readwrite で数百バイト増えた（`tool_schema_budget.json`。コード由来）

## Related tests

- `src/server/gkill/dao/reps/idf_thumb_fit_test.go`
- `src/server/gkill/mcp/read_handlers_test.go`
- `src/server/gkill/mcp/normalization_test.go`
- `src/server/gkill/mcp/file_link_test.go`
- `src/server/gkill/mcp/golden_test.go`
