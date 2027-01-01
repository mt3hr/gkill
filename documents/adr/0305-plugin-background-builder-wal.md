# ADR-0305: プラグインの重い構築は常駐ビルダー + WAL + バッチcommit

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-21 |
| Sources | `3c3bfade` / `bb364253`（指摘 M-6） / `documents/reverse/plugin-system.md`「6. SQLite3 キャッシュ」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/plugins/gkill_plugin_codex/builder.go` |

## Context

プラグインのハンドラは**数十msで返す必要がある**。gkill 側の実行デッドラインは30秒、`IsAlive` は5秒（→ ADR-0301）。

ところが取り込みは重い。実データで Fitbit の Takeout（数百MB）が初回 2〜3 分、Codex のロールアウトログ（数百MB / 数十ファイル）が数秒。同期でフル構築すると**デッドラインで強制終了され、次回また最初からやり直して少しも進まないループ**に入る。プラグインは永久に使えるようにならない。

さらに、構築と読み取りを**同じ mutex** で1つずつしか動かないようにしていたため、初回構築のあいだ `find_kyous` が全部詰まっていた。

## Decision

重い構築は**常駐ビルダー**へ移す。`EnsureStarted` / `Kick` / `loop` の形で（2027-01-01 からは SDK の `BackgroundBuilder` が1か所で持つ。
`Kick` しても、前の1周から間隔を空けて動く。[ADR-0330](0330-plugins-rescan-sources-at-intervals.md)）、

- **構築ロックと読み取りロックを分ける**（`mu` はDB初期化、`buildMu` は構築）。読み取りは無待機
- **WAL を自前DSNで有効化**し、**バッチcommit** で進める
- 進捗を `cache_meta` に持つ
- `GetMessages` / `GetMessage` / `GetStats` は refresh を呼ばず、**現キャッシュから即答して `Kick` するだけ**

読み取りは「そこまで取り込めたぶん」を返す。

## Rejected alternatives

- **同期・単一トランザクションで構築する** — デッドライン kill → 次回また最初から、の**進捗ゼロループ**になる。1回も完了しないので、どれだけ待っても使えるようにならない。

- **構築と読み取りで mutex を共有する** — 初回構築（実データで数分）のあいだ全ハンドラが詰まり、結局デッドラインで強制終了される。ロックを分けることが、進捗を保つことと同じくらい重要である。

- **デッドラインを延ばす（30秒 → 数分）** — 画面の1操作が数分固まる。しかもデッドラインは「詰まったプラグインを回収する」ための仕組みなので（→ ADR-0301）、延ばすと本当に詰まったときの回収が働かなくなる。

- **ハンドラの中で少しずつ進める（呼ばれるたびに1歩）** — 呼ばれない限り進まない。利用者が画面を閉じている間に取り込んでおく、ができない。

- **キャッシュを WAL にしない** — バッチcommit のたびにジャーナルの作り直しが走る。キャッシュは端末の間でコピーしない派生データなので WAL の制約（→ ADR-0204）がかからない。

## Consequences

「refresh を呼ばず現キャッシュ即答 ＋ `Kick`」が全ハンドラの形になる。**新しいハンドラで同期 refresh を書かないこと。**

読み取りが部分状態を返すので、利用者から見ると「取り込み中は件数が増えていく」。これは進捗が見えるぶん、無反応より良いという判断。

対象は claudecode / codex / fitbit / locationhistory / chatgpt / claudeai。claudecode も 2026-08-21 に同じ形へ移行済み。

## Evidence

- Fitbit（Takeout 数百MB）: 初回 2〜3分 / 増分 1秒未満
- Codex（数百MB / 数十ファイル → 数百 Kyou）: 初回 数秒 / 増分 1秒未満
- gkill 側のデッドライン: 実行30秒 / `IsAlive` 5秒 / 順番待ち10秒

## Related tests

- `src/plugins/gkill_plugin_claudecode/cache_test.go`
- `src/plugins/gkill_plugin_codex/cache_test.go`
- `src/plugins/gkill_plugin_fitbit/cache_test.go`
- `src/server/gkill/plugin/sdk/cache_path_test.go`
