# ADR-0201: Append-Only DAO — ID 列に主キー制約を置かず、更新も削除も INSERT で表現する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-21 |
| Sources | `documents/reverse/design-philosophy.md`「3. Append-Only DAO」 / `bb364253`（指摘 H-07） / `.claude/skills/gkill-go-backend/SKILL.md`「型別 GetXxx(id, nil) は最新版を返す」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/repository.go` |

## Context

gkill は**複数端末から同一のDBファイルへ書く**（端末ごとの `.db` を端末の間でコピーして使い、同期ツールでまとめる）。この使い方で、排他制御を前提にした `UPDATE` / `DELETE` を使うと、同期の衝突が「どちらかの編集が消える」形で現れる。

旧システム群は CRUD の U/D が未実装で、そもそも更新も削除もできなかった。gkill はこれを実現するのが目的の1つだった。

## Decision

データの追加・更新・削除を**すべて `INSERT` で表現する**。ID 列に主キー制約を置かず、同一 ID のレコードが複数行共存する。

- 更新 = 同一 ID で新しい `UPDATE_TIME` の行を足す
- 削除 = `IS_DELETED = TRUE` の行を足す（論理削除）
- 有効データ = 同一 ID の中で `UPDATE_TIME` が最新のバージョン

## Rejected alternatives

- **素直に `UPDATE` / `DELETE` を使う** — 複数端末が同一DBを触るので排他制御が要る。ファイルをコピーして同期する使い方では排他制御ができず、衝突が「片方の編集がエラーを出さずに消える」形になる。追記だけなら、同期がファイルをマージし損ねても**最悪でも古いバージョンが残るだけ**で、書いたものは消えない。

- **端末ごとにDBを分け、更新は「所有端末だけができる」ことにする** — 記録は端末をまたいで編集したい（スマホで撮った写真にPCでタグを付ける、が日常操作）。所有権を持ち込むと、この操作が「できない」になる。

- **論理削除ではなく物理削除する** — 削除も同期の衝突対象になる。削除した端末とまだ削除していない端末が同期すると、行が復活する（＝削除が効かない）。`IS_DELETED` のバージョンを足す形なら、削除も「新しいバージョン」として通常の最新版の判定で扱える。

## Consequences

**「最新版を取る」がすべての読み取りの前提になる。** これを外すと、古いバージョンが現在の内容として見える／削除した記録が復活する、という不具合になる。しかも例外は出ない。

- 型別の単体取得 `GetXxx(id, nil)` は `onlyLatestData := query.OnlyLatestData`（`false` 固定にしない）と `slices.MaxFunc(UpdateTime)`（`&xxx[0]` を返さない）で最新版を選ぶ。格納順の先頭は多くの場合いちばん古いバージョンなので、`kyous[0]` を返すと気づかないうちに間違える
- ディスク容量はバージョンの数だけ増える。`optimize` サブコマンドがこれをまとめる
- 「対象が実在しない付随データ」（削除された Kyou に付いたタグなど）が残りうる。物理/論理で別々の掃除ツールを用意してある

削除しても行は残るので、**IDを再利用してはいけない**。かつて auto_tag はタグIDを（対象ID, タグ名）の UUIDv5 にして、この性質を逆手に「再実行で重複させず、**手動で削除したタグは二度と復活しない**」を実現していた（削除された行が同じIDを持つため）。2026-09-11 に後継の `add_tag` はランダムな UUID へ戻した——要件が「付いていなければ付ける」で、消したタグを付け直す必要があったため（[ADR-1002](1002-add-tag-rules-are-find-queries.md)）。

## Evidence

実測なし — 構造からの判断（複数端末の間でコピーして使う同一DBには、排他制御ができない）。

## Related tests

- `src/server/gkill/dao/reps/get_kyou_latest_version_test.go`
- `src/server/gkill/dao/reps/get_typed_latest_version_test.go`
- `src/server/gkill/dao/reps/gkill_repositories_get_kyou_test.go`
- `src/server/gkill/dao/reps/cached_find_only_latest_test.go`
- `src/server/gkill/dao/reps/rows_err_check_test.go`
