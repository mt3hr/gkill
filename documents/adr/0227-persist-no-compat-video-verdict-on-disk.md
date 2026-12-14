# ADR-0227: 互換動画の「変換不要」も、判定の世代つきでディスクに印を残す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-14 |
| Sources | [ADR-0213](0213-transcode-only-what-the-browser-cannot-play.md) / `.claude/skills/gkill-go-backend/SKILL.md`「互換動画の「変換不要」の印は、判定の世代つきでディスクにも残す。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/idf_video_file_server.go`（`noCompatMarkerSuffix` / `markNoCompatOnDisk` / `ensureServePath`）/ `src/server/gkill/dao/reps/idf_kyou_repository_sqlite3_impl.go`（`GenerateVideoCache`） |

## Context

[ADR-0213](0213-transcode-only-what-the-browser-cannot-play.md) は、原本のまま再生できると言い切れる動画を変換しないことにした。
その「変換しなくてよい」という判定は、プロセス内のメモリ（`noCompatVideos`）にだけ覚え、ディスクには印を残さなかった。
理由は「判定のやり直しは ffprobe 1回で済み、起動直後の1リクエストぶんで元が取れる」で、
一括生成については「毎回 probe し直すが、並列に走るので短い」と見込んでいた。

この見込みは、サーバという長生きするプロセスを前提にしていた。`generate_video_cache` は実行のたびに新しいプロセスで走るので、
メモリの判定はいつも空から始まる。互換キャッシュを作らない動画（判定が当たって変換を省いた動画、つまり大多数）には
ディスクに何も残っていないので、一括生成は**実行のたびに、再生できる動画すべてへ ffprobe を起動し直していた**。
同期スクリプトの最後で全保存の外付けストレージに流すと、ここが長い無言の待ちになっていた。

## Decision

- probe が成功し「変換不要」と判定したら、互換キャッシュと同じディレクトリに `<互換キャッシュ名>` + `noCompatMarkerSuffix` の空ファイルを置く。
  `.failed`（変換失敗の印）と同じ置き場・同じ名前の付け方にする。
- `ensureServePath` は「互換キャッシュ → `.failed` → メモリの判定 → **ディスクの印** → probe」の順に見る。
  ディスクの印に当たったらメモリにも載せる（Range リクエストのたびに stat しないため）。
- 一括生成は `CachedCompatNames` の1回の列挙から `.failed` と印の名前も引き、当たった対象を goroutine へ入れない
  （サムネイルの `failedNames` と同じ形）。
- **接尾辞に判定の世代を入れる（`.nocompat-g1`）。** 判定を変えたら世代を上げ、古い印を名前ごと無効にする。
  4つの表（`browserPlayableVideoCodecs` / `browserPlayableAudioCodecs` / `browserPlayablePixFmts` / `browserPlayableH264Profiles`）は
  テストが指紋を取って固定し、変わったら世代を上げるよう落とす。

## Rejected alternatives

- **印を残さない（現状維持）** — サーバでは正しい判断だが、一括生成は毎回新しいプロセスなので、判定の費用を毎回まるごと払う。
  動画の本数に比例し、外付けストレージでは ffprobe 1回ごとの読み出しも遅い。
- **世代を持たない印** — 判定を「変換する側」へ厳しくしたとき（ADR-0213 の言う安全な向き）、古い印が新しい判定を素通りさせる。
  その動画は原本のまま配信され続け、再生できなければエラーも出ずに無音の黒枠になる。しかも印は `clear_cache video` するまで消えない。
  安全な向きの変更を、黙って危険な向きの変更にしてしまう。
- **印の中身に判定の版を書き、読むときに照合する** — 一括生成は名前の集合（ディレクトリ1回の列挙）で判定しているので、
  中身を読むと1件ずつの open が要る。[ADR-0212](0212-derived-cache-scan-lists-directories.md) が消した費用を戻すことになる。名前に入れれば列挙だけで済む。
- **サムネイルと動画の一括生成を1プロセスにまとめる** — 1回の実行の中ではメモリの判定が共有されるが、次の実行ではまた空から始まる。
  毎回 probe する問題は消えない。

## Consequences

- 2回目以降の一括生成は、新しく増えた動画とサイズの変わった動画にだけ ffprobe を起動する。
  サーバも、再起動後の初回の配信で probe し直さない。
- キャッシュ名にファイルサイズが入っているので、差し替えた原本は別の名前になり、もう一度判定される（互換キャッシュと同じ扱い）。
  同じサイズで中身だけ差し替えた原本には古い判定が残る。これは互換キャッシュでも同じで、新しく増えた弱点ではない。
- 印は互換キャッシュと同じディレクトリにあるので、`clear_cache video <利用者ID>` で一緒に消える。判定をやり直す手段はそれ。
- probe が失敗したとき（ctx 切れを含む）は書かない。`needCompat` が false になるのは probe が成功したときだけなので、構造で守られる。
- 書けなかったときは Warn を1行出して続ける。次のプロセスがもう一度 probe するだけで、配信も生成も止めない。
- **判定の関数本体（表以外）を変えたときは、テストが気付かない。** 世代は自分で上げる。`noCompatMarkerSuffix` の注記と規約スキルに書いた。

## Evidence

実測は無い。ADR-0213 の Consequences にある「一括生成は毎回、変換しない動画を probe し直す」が、
一括生成のプロセスの寿命（1回の実行）と組み合わさると、毎回全件になることをコードから読み取った。
ffprobe 1回の費用そのものは ADR-0213 のとおり小さいが、本数に比例して毎回払う点が問題だった。

## Related tests

- `src/server/gkill/dao/reps/idf_video_nocompat_marker_test.go`
