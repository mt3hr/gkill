# gkill_plugin_twitter

X（Twitter）の「データのアーカイブ」の ZIP を**解凍せずに**読み、自分の投稿・Grok との会話・DM・「いいね」を gkill の記録として表示するプラグイン。

| 何を | `data_type` | 時刻 | 表示 | タグ |
| --- | --- | --- | --- | --- |
| 投稿・返信・リポスト | `twitter_tweet` | 投稿した日時 | カード（本文・写真・返信先・リポスト数・いいね数） | `Twitter_tweet` |
| Grok との会話 | `twitter_grok` | 発言の日時 | 会話の吹き出し | `Twitter_grok` |
| DM | `twitter_dm` | 送受信の日時 | 会話の吹き出し（相手は ID で出る。書き出しに名前が無い） | `Twitter_dm` |
| 「いいね」（デフォルトはオフ） | `urlog` | **相手が投稿した日時** | 標準のブックマーク | `Twitter_like` |

**「いいね」には、いいねした日時が書き出されない。** そのため相手が投稿した日時に並べ、説明の先頭にそのことを書く。
数が多くなりやすいので、使うときだけ設定画面でオンにする（[ADR-0326](../../../documents/adr/0326-twitter-likes-have-no-liked-time.md)）。

## セットアップ

### 1. ビルド

```bash
cd src/plugins/gkill_plugin_twitter
go build .

# Windows 向けにクロスコンパイルする場合
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_twitter.exe .
```

### 2. 配置

```
$GKILL_HOME/plugins/{userID}/gkill_plugin_twitter/
    manifest.json             # 必須。--gkill-print-manifest で出せる
    gkill_plugin_twitter.exe  # Windows
    config.json               # 初回起動時に自動生成される。既存のものは上書きされない
```

ディレクトリ名・`manifest.json` の `name`・`executable` は**すべて `gkill_plugin_twitter`** で一致させること。
置いたら gkill を再起動する。

### 3. データを置く

1. X の「設定とプライバシー」→「アカウント」→「データのアーカイブをダウンロード」で申し込む
2. 用意ができたという連絡が来たら（1日ほどかかる）、ZIP をダウンロードする
3. 届いた ZIP を、**解凍せずに** `$GKILL_USER_DATA/Twitter` へ置く（フォルダはプラグインが作る）

`$GKILL_USER_DATA` は、その利用者のデータのフォルダ（デフォルトでは `$GKILL_HOME/datas/{userID}`）。
日付などを付けて `Twitter_〈端末〉_〈日付〉` のように分けたフォルダも読む。

書き出しは毎回その時点の全部が入る。新しい ZIP を足しても、同じ記録は新しい書き出しのほうを1件だけ採り、古い書き出しにしか無い記録（後で消した投稿など）は残る。
複数の ZIP に分かれて届いたときは、同じフォルダに並べて置く。

## 設定（config.json）

設定画面からも編集できる。保存すると次の検索から反映される。

```json
{
  "source_dirs": ["$GKILL_USER_DATA/Twitter", "$GKILL_USER_DATA/Twitter_*"],
  "include_likes": false,
  "include_grok": true,
  "include_direct_messages": true
}
```

| キー | 説明 |
| --- | --- |
| `source_dirs` | ZIP を置いたフォルダか、ZIP そのもの。空にすると、デフォルトの場所とプラグインのフォルダを見る |
| `include_likes` | 「いいね」を取り込むか。デフォルトは `false` |
| `include_grok` / `include_direct_messages` | Grok との会話・DM を取り込むか。デフォルトは `true` |
| `language` | 表示の言語（`ja` / `en` / `zh` / `ko` / `es` / `fr` / `de`）。無ければ OS の言語 |

オフにした種類はファイルを開かず、キャッシュにも入れない。切り替えると、次の構築で作り直す。

## 動作の要点

### 読むファイル

`data/` の下の `account.js`・`manifest.js`・`tweets.js`（旧名 `tweet.js`）・`note-tweet.js`・`like.js`・`grok-chat-item.js`・
`direct-messages.js`・`direct-messages-group.js` と、分割された `-part1.js` など、それに投稿・Grok・DM の写真だけ。
**それ以外は開かない**（同じ ZIP に、メールアドレス・電話番号・IP の履歴・広告の記録が入っている）。

### 本文

- 短縮 URL（`t.co`）は、書き出しに元の URL があれば戻す。「いいね」には元の URL が無いので、短縮 URL のまま出る
- 長文の投稿は、`note-tweet.js` の全文に差し替える。ID が書き出されないので、時刻と書き出しの文で探す。見つからなければ途中で切れたまま出る

### 写真と動画

- 写真と動画は、gkill が見せるときに ZIP から読む（[ADR-0328](../../../documents/adr/0328-plugin-attachments-over-stdio.md)）。**外部（twimg.com）へは取りに行かない**。動画は再生を押したときに読む
- **センシティブの印が付いた投稿と、Grok・DM の写真は折りたたむ**（Grok と DM には印の項目が無いので、いつも折りたたむ）
- 1つ 256MiB を超えるものは、名前だけを出す
- 写真は AI（MCP の `gkill_get_plugin_attachment`）からも見られる。動画は、静止画を1枚取れる（ffmpeg が要る）
- HTML で出力したファイルには、1枚 4MiB・1件で合わせて 8MiB までの写真が入る。それを超える写真と動画は、名前だけになる
- 写真（1枚 64MiB・1件で合わせて 512MiB まで。コードの定数）は、折りたたんだものも含めて、gkill の意味検索（画像）で探せる（[ADR-0135](../../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)）

### 取り込めないもの

- 投稿の日時が分からない古い「いいね」。件数を設定画面に出す
- 一覧の応答が 28MiB を超えるぶんの、古い「いいね」（gkill が一度に受け取れるのは 32MiB まで）。省いた件数を設定画面に出す

### Kyou の ID

種類・アカウント ID・元の ID から作る UUIDv5。書き出し直しても、言語を変えても変わらないので、付けたタグやテキストが外れない。
Grok の発言には ID が書き出されないので、会話の ID・時刻・送り手・同じ時刻の中の順番から作る。

## プラグイン情報

| 項目 | 値 |
| --- | --- |
| `rep_name` | `Twitter` |
| `data_type`（manifest） | `urlog`（標準の種類で返すのは「いいね」だけなので、その種類を書く） |
| `provides` | `urlog` / `tag` |
| キャッシュ | `$GKILL_HOME/caches/plugin_cache/{userID}/gkill_plugin_twitter/cache.db` |

## テスト

```bash
cd src/plugins/gkill_plugin_twitter
go test ./...
```

ZIP はテストの中で組む（`fixture_test.go`）。値はすべて合成値。実際の書き出しの ZIP をコミットしないこと。
