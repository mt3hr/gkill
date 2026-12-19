# ADR-0204: 実データDBの journal_mode は DELETE のまま変えない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-04 |
| Sources | `ca5ef610` / `src/server/gkill/dao/sqlite3impl/` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/sqlite3impl/sqlite_connection_test.go` |

## Context

SQLite の性能改善を検討すると **WAL 化がほぼ必ず候補に挙がる**。実際 gkill でも `cache_size` / `temp_store` / `mmap_size` が未設定で、接続プールも実データDB側は全部デフォルトのままだったので、まとめて見直す機会があった。

## Decision

実データDBの `journal_mode` は **DELETE のまま変えない**。代わりに PRAGMA と接続プールだけ調整する。

- `cache_size` … デフォルト -2000（2MB）。接続ごとの上限で実体ファイル数ぶん積み上がりうるので、控えめに 8MB
- `temp_store` … デフォルト FILE。`ORDER BY` の一時ソートがディスクに書き出されていたので MEMORY へ
- `mmap_size` … 256MB
- 接続プール … デフォルトの `MaxIdleConns` は2しかなく、超えた接続は使い終わると即閉じられて SQLite のページキャッシュが毎回捨てられていた。`MaxOpenConns` と同数を保持させる

**キャッシュ側は従来どおり WAL のまま。**

## Rejected alternatives

- **実データDBを WAL にする** — **`-wal` / `-shm` のサイドカーができる。** gkill は rep を**端末ごとの `.db` ファイルとして端末の間でコピーして使う**作りで、バックアップも単純なファイルコピーで済ませたい（→ ADR-0201 の前提そのもの）。`.db` 単体をコピーすると未チェックポイントの内容が抜けるので、**利用者が気付かないうちにデータを失う**。速さと引き換えにしてよい性質ではない。

- **WAL にしたうえで、コピー前に必ずチェックポイントさせる** — ファイルのコピーは gkill の外（同期ツール・USBメモリ・手動コピー）で起きるので、gkill からは強制できない。

- **`mmap_size` を増やさない** — 大きいDBで効果が大きい。数十MBの `URLog.db` の全件スキャンが実測 **100ms台 → 数ms**。実行順を入れ替えても同じなのでOSキャッシュに載った影響ではない。小さいDBでは差が出ないので害もない。

## Consequences

**この方針が将来ひっくり返らないよう、PRAGMA の実値を検査する回帰テストを置いた**（とくに `journal_mode = delete`）。文書だけだと「速くなるから」で戻される。

キャッシュ側と実データ側で `journal_mode` が違う、という非対称が残る。キャッシュは端末の間でコピーしない派生データなので WAL でよい。

**この決定は `journal_mode` だけのもので、`synchronous` は当時扱っていなかった。**
耐久性は2つの組み合わせで決まり、DELETE を選んだ以上 `synchronous` は FULL でなければ
電源断・I/O断でDBそのものが破損しうる（実際に破損した）。その続きは [ADR-0215](0215-data-db-synchronous-full.md)。

## Evidence

- `mmap_size` 256MB: 数十MBの `URLog.db` の全件スキャンが **100ms台 → 数ms**（実行順を入れ替えても同じ）
- `MaxIdleConns` デフォルト2: 超過分の接続が返却のたびに閉じられ、SQLite のページキャッシュが毎回捨てられていた

## Related tests

- `src/server/gkill/dao/sqlite3impl/sqlite_connection_test.go`（PRAGMA の実値を検査。とくに `journal_mode = delete`）
