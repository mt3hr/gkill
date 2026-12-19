# ADR-1101: ウォッチの気分記録は専用メッセージパスを足さず、KFTL テキストを既存の送信経路で送る

| | |
|---|---|
| Status | Accepted |
| Date | 2026-09-10 |
| Sources | `.claude/skills/gkill-mobile/SKILL.md`「ウォッチの気分記録は KFTL テキストで送り、ASCIIプレフィックスと関連時刻行を省かない」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | なし — 組み立てを `LantanaKftl.kt` の1つの関数にまとめ、そこの KDoc が理由を持っている |

## Context

ウォッチアプリ（`src/wear_os/watch_app/`）に気分（Lantana）の記録を足すことになった。
既存のウォッチ→スマホ→サーバの経路は、KFTL テンプレートの送信（`/gkill/submit`）と
実行中 TimeIs の終了（`/gkill/end_timeis`）の2系統で、どちらも
`WearRequestHandler.handle()` の `when` の枝と `KNOWN_REQUEST_PATHS` の登録が対になっている。

この経路には、目に見えないところで働いている仕組みが2つ乗っている。

1. **サーバ側の再送の重複を防ぐキー** — `GkillWearableListenerService` がメッセージ1件ごとに UUID を発行し、
   WorkRequest の変更されない入力に入れる。ワーカーの再送では同じキーになり、
   `handle_submit_kftl_text.go` の `kftlIdempotencyStore` が二重登録をまとめる。
2. **`WearSubmitLedger`** — 直近成功した KFTL テキストを覚えておき、完全一致・TTL30分で
   重複を検出して「それでも送信しますか」の確認へ回す。結果だけ届かなかった場合の
   二重登録を、利用者に見える形で止める最後の手段。
   （2026-09-21 追記: 本 ADR の時点では TTL 24時間。同じ打刻テンプレートを半日後に押し直すだけで
   毎回確認が出るので 30分へ縮めた。WorkManager の再送が 30分をまたぐことは実用上なく、二重登録を防ぐ目的は果たせる。
   送信記録は同一テキストを差し替えて時刻を更新するので、30分は最後に保存した時刻から数える。）

新しい記録種別を足すたびにメッセージパスを増やすと、この2つを毎回つなぎ直すことになる。
つなぐ処理を1つ忘れても**ビルドは通り、vet も通り、目の前では正常に見える**。
問題が起きるのは「圏外から復帰したときだけ二重に記録される」という再現しにくい場面である。

もう1つの制約は KFTL パーサ側にある。プレフィックスの判定は**完全一致**で、
どのプレフィックスにも一致しない行はデフォルトでテキストメモ（Kmemo）になる。
つまりプレフィックスを1文字間違えた機械生成テキストは、エラーにならずに別種の記録を作る。

## Decision

ウォッチの気分記録は専用のメッセージパスを足さず、`?<日時>` / `/mood` / `<値>` の3行の
KFTL テキストを組み立てて既存の `/gkill/submit` へ送る。
プレフィックスは ASCII（`?` と `/mood`）を使い、関連時刻の行は必ず付ける。
送信中・重複確認の画面状態は「どの画面から来たか」ではなく KFTL テキストだけを持つ形に一般化し、
テンプレート記録と気分記録で送信経路を1本に保つ。

## Rejected alternatives

- **`/gkill/submit_mood` のような専用パスを足す** — ウォッチ側の定数、`WearRequestHandler` の
  `when` の枝、`KNOWN_REQUEST_PATHS`、companion 側の応答パスの4箇所が対になっており、
  1つ忘れると、警告も出ずに通信できない（メッセージパスは `GkillWearClient.kt` と `WearRequestHandler.kt` に
  重複定義されている）。加えて再送の重複を防ぐキーと `WearSubmitLedger` を新しい経路へつなぎ直す必要があり、
  忘れても目の前ではエラーにならない。得られるものは「気分だけ別扱い」でしかない。
- **companion に `/api/add_lantana` を呼ぶメソッドを追加する** — サーバ側の書き込み経路が
  KFTL 一括パスとは別系統になる。`GkillApiClient` は現在ログイン・設定取得・KFTL送信・
  TimeIs の4用途しか持たず、記録種別ごとに増やし始めると Web クライアントの fan-out を
  スマホ側に作り直すことになる。ウォッチが増やしたい記録種別のぶんだけ companion の
  APK を配り直す必要も生む。
- **全角のプレフィックス `ーら` / `？` を使う（コードベースは日本語なので自然に見える）** —
  `ーら` の先頭は長音符 U+30FC で、漢数字の一（U+4E00）や全角ハイフンマイナス（U+FF0D）と
  見分けがつかない。取り違えると完全一致の判定が外れ、`ーら` と値の2行がそのまま本文として扱われて
  **Kmemo が2件書かれる**。エラーも警告も出ない。人が手動で書く画面ではこの危険は
  IME が吸収するが、機械生成テキストで曖昧さを持ち込む理由がない。
- **関連時刻の行を省き、サーバの受信時刻に任せる** — `WearSubmitLedger` はテキスト完全一致で
  重複を見るので、`/mood` と値だけだと「同じ日の2回目の同じ気分値」が毎回 `DUPLICATE` になり、
  確認画面を挟まないと記録できない。気分値は語彙が10通りしかなく、テンプレート名と違って
  衝突が例外ではなく常態である。さらに送信は WorkManager 経由なので、圏外なら復帰後に届く。
  受信時刻に任せると「朝つけた気分が夕方の記録になる」。
  秒まで入れておくと、意図的な2回は別テキスト・同一メッセージの再配送は同一テキストのままなので、
  送信記録による二重登録の防止は、むしろ本来の精度で働く。
- **`？2025-06-01T10:00:00+09:00` のようにオフセット付き ISO8601 で書く（既存テストがその形）** —
  `kftl_related_time_statement_line.go` の `dateFormats` にオフセット付きの書式は無い。
  `TestStatement_LantanaWithRelatedTime` はラベル名しか検査していないためこの形で通っているが、
  実際に値を取ろうとすると `KFTL_INVALID_PARSE_RELATED_TIME_ERROR_MESSAGE` で行エラーになり、
  送信全体が失敗する。`yyyy-MM-dd HH:mm:ss` を使う。
- **末尾に保存文字 `！` を付ける（ウォッチのテンプレート絞り込みが `endsWith("！")` なので必要に見える）** —
  `！` は「以降の行を打ち切る」マーカーであって保存トリガではない（`kftl_statement.go` の
  save character の分岐）。テンプレート側の `endsWith` は「そのまま送れるテンプレートだけ一覧に出す」
  ためのウォッチ側の都合で、サーバの要件ではない。付けても害はないが、
  送信記録が見るテキストに意味の無い1行を混ぜることになる。
- **星を5段階（値 2/4/6/8/10）にしてタップ目標を倍にする** — 丸い画面で半分の当たり判定は
  約16dp しかなく、押しやすさの理由はある。ただし Web 版は左半分/右半分で 1〜10 を全部選べるので、
  ウォッチからつけた記録だけ奇数値を持てなくなる。同じ人が同じ尺度で続ける記録なので、
  入力チャネルによって値域が変わるほうが害が大きい（縦方向の当たり判定を広げて補う）。

## Consequences

- 気分記録は `create_app="gkill_kftl"` になり、メモ帳から手動で書いた記録と**区別する欄が無い**。
  「ウォッチからつけた気分」を後から検索で絞ることはできない。
  → **2026-09-11 に解消。** `SubmitKFTLTextRequest` に任意の `create_app` を足し、companion が
  `gkill_wear`（`GkillApiClient.APP_NAME`。打刻終了の `update_app` と同じ値）を送るようにした。
  無指定は従来どおり `gkill_kftl`（MCP と旧 companion）。それ以前にウォッチから書いた記録は
  `create_device` もサーバ名で Web と同じなので識別できず、遡って直す手段は無い。
- 送信画面の状態が KFTL テキストを持つようになったので、テンプレート記録側も
  `TemplateNode` ではなくテキストを持つ。テンプレートの表示名を送信中・重複確認の画面に
  出したくなったら、状態にラベルを足し直す必要がある。
- プレフィックスと日時書式は Kotlin 側の文字列とサーバ側のパーサに二重に存在する。
  どちらかだけを変えると**サーバは 200 を返し、記録だけがエラーも出ずに別の記録になる**。
  これは `LantanaKftlTest.kt`（文字列の完全一致）と
  `kftl_statement_test.go` の `TestStatement_LantanaFromWearOS`（同じ文字列からの解釈結果）を
  対で置くことでしか守れない。片方だけ残すと守れていないので、消すときは両方消すこと。
- ウォッチの時刻とサーバのローカルタイムゾーンが違う環境では、related_time がずれる
  （`parseDateTime` はサーバの `time.Local` で解釈する）。Web のメモ帳も同じ性質なので
  新しい制約ではないが、ウォッチを旅行先の時刻に合わせると差が出る。

## Evidence

- `WearSubmitLedger` の重複判定は「テキスト完全一致・上限100件・TTL 30分」（2026-09-21 まで 24時間。
  `WearSubmitLedger.kt` の `DEFAULT_TTL_MILLIS`。`isDuplicate` は `it.at >= threshold && it.text == kftlText`）。
  気分値の語彙は10通りなので、時刻を含めない場合の衝突は日常的に起きる。
- `dateFormats` は12個の書式を順に試すが、いずれもタイムゾーンオフセットを持たない
  （`kftl_related_time_statement_line.go`）。
- プレフィックス判定が完全一致であることと、外れた行が Kmemo になることは
  `kftl_factory.go` の `generateDefaultConstructor` と `kftl_none_statement_line.go`。
  同種の事故（`/mood 8` と1行に書いて本文になる）は `prefixWrittenWithArgument` の
  コメントに実利用報告として残っている。
- 経路の再利用によって、この機能で追加・変更したファイルは watch_app の5ファイルのみ。
  companion（10ファイル）とサーバの本番コードは1行も変えていない。

## Related tests

- `src/wear_os/watch_app/src/test/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/wear/watch/data/LantanaKftlTest.kt`
- `src/server/gkill/api/kftl/kftl_statement_test.go`
- `src/wear_os/watch_app/src/test/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/wear/watch/MainActivityTest.kt`
