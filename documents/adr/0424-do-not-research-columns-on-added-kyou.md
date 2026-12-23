# ADR-0424: 記録を追加しても列を再検索しない — 差し込めないときは再読込を促す通知を出す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-13 |
| Sources | `.claude/skills/gkill-client-columns/SKILL.md`「記録の追加は再検索せず、その1件を列へ差し込む」 / [ADR-0402](0402-insert-registered-kyou-locally.md)（その場で差し込む処理） / [ADR-0404](0404-add-unknown-tag-to-column-filter.md)（新しいタグを列の条件へ足す） / [ADR-0411](0411-error-feed-stays-until-closed.md)（通知のフィード） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/reload-needed-notice.ts` / `src/client/classes/use-registered-kyou-local-insert.ts` の doc コメント / `src/client/classes/use-registered-tag-column-filter.ts` の doc コメント / `src/client/classes/use-dashboard-view.ts` の `insert_registered_kyou` |

## Context

[ADR-0402](0402-insert-registered-kyou-locally.md) で、記録を追加したときは列を再検索せず、その1件を列へ差し込むようにした。
ただし次の場合は、従来どおり列を再検索していた。

- 列の条件をクライアントで判定できない（本文検索・地図・画像のみなど）
- 追加した記録がどの行として出るか（何行で出るか）を判定できない（非 Mi の列の Mi・打刻）
- 追加した記録を引き直せなかった（`requested_reload_list`）
- 新しいタグを列の条件へ足した（[ADR-0404](0404-add-unknown-tag-to-column-filter.md)）

ダッシュボードは、追加のたびに Dnote（その日の記録）を取り直し、Mi リストへ差し込めなければ画面全体を取り直していた。

記録が数十万件ある利用者では、1件足すたびに列の数だけフル検索が実行され、一覧が空になって待たされる。
本文検索で絞った列や打刻を並べた列は普段使いでよく開いているので、「再検索するのは例外のときだけ」が実際には頻繁に起きていた。
利用者の判断で、追加による自動の再検索をやめ、再読込が要るときは通知で促すことにした。

ADR-0402 の「判定できない列は再検索する」部分と、ADR-0404 の「条件を足した列を引き直し、保存は search() に任せる」部分を改める。
どちらも本体（その場で差し込む処理・新しいタグを列の条件へ足すこと）はそのまま有効なので、置き換えにはせず両方へ追記した。

## Decision

**rykv・mi の列、記録ビュー、ダッシュボードでは、記録を追加しても再検索しない。**
差し込めるものは差し込み、差し込めない（判定できない・引き直せない）ときは、info の通知 `MSG9000029`
「追加した記録を画面に出すには、再読込してください」を出す。通知は他の info と同じく 2.5 秒で消える。

- **通知は表示中1件までに絞る**（`reload-needed-notice.ts`）。列が複数ある・ポートで画面を並べている・KFTL で複数行を保存した、の
  どれでも同じ通知が同時に届く。フィードは info をまとめない（[ADR-0411](0411-error-feed-stays-until-closed.md)）ので、出す側で絞る。
  状態はモジュールに1つ置く（フィードもモジュール単位で1つなので、画面をまたいで1つでよい）
- **判定できる範囲を広げる**（`kyou-local-insert.ts`）
  - 打刻は、開始の1行で済むときに差し込む。列が終了の行を出さない（`include_end_timeis` が false）か、終了時刻が無い（実行中）とき。
    サーバが返す行（`time_is_repository_sqlite3_impl.go`）では、終了の行は `include_end_timeis` かつ終了時刻があるときだけ出る
  - どの行として出るかを判定できない記録でも、削除済み・rep・タグで外れると分かれば「対象外」にする（どちらも記録ごとの条件で、どの行かによらない）。
    外れると分かっている記録で通知を出さない
- **新しいタグを列の条件へ足したあとも再検索しない**（`use-registered-tag-column-filter.ts`）。目当ての記録は、このあと届く
  `registered_kyou` を受けて差し込む処理が扱う（`add_tag` が終わってから `registered_kyou` を出す順序なので、条件を足すほうが先に済む）。
  再検索が副作用で担っていた2つは、条件の書き換えと**同じ抑止の中で**ビューが行う（`onColumnsPatched`）
  - 書き換えた列がフォーカス列なら、サイドバーの `focused_query` をその列の条件へ差し替える
  - 列の条件を保存する（`set_saved_rykv_find_kyou_querys` / `set_saved_mi_find_kyou_querys`）
- **ダッシュボード**は、追加した記録を Mi リストと Dnote の記録（`dnote_kyous`）の両方へ差し込み、Dnote は手元の記録で集計し直す
  （300ms まとめる）。どちらかへ差し込めなければ通知を出す。Mi リストのフッタの再読込ボタン（以前は処理がつながっておらず押しても何も起きなかった）を
  全体の取り直しにつなぐ
- `requested_reload_list`（追加した記録を引けなかったときに使うもの）と、変更バスの `reload_list` を受けたときも、列は再検索せず通知を出す。
  **変更バスへの `reload_list` の発行は残す。** 実行中（playing）と打刻メモ帳は今までどおり自分で取り直す

残すもの: 利用者が明示した検索（検索ボタン・列のフッタの再読込・列の追加・初期化の復元・ホットリロード）、
playing と打刻メモ帳の自動の取り直し、rykv の列に出す Dnote の手元での集計し直し（再検索ではない）。

## Rejected alternatives

- **判定できない列だけ再検索する（ADR-0402 のまま）** — 本文検索で絞った列や打刻を並べた列は普段使いでよく開いているので、待たされる場面が残る。
- **裏で再検索し、終わるまで一覧を空にしない** — 1件足すたびにフル検索がサーバへ飛ぶのは同じ。結果が届いた時点で並びとスクロール位置も変わる。
  利用者の判断で、通知で促す形にした。
- **列ごとに「再読込が要る」というマークを残し続ける** — 列の見た目に新しい状態が増える。利用者の判断で、他の通知と同じく時間で消す形にした。
- **フィードで info もまとめる（×N）** — フィードは info をまとめない設計で、まとめ方を変えると他の info（保存しました、など）の出方も変わる。
  この通知だけを出す側で絞る。
- **非 Mi の列へ Mi を1行として差し込む** — サーバは完了の行も必ず出す（`IS_CHECKED` は NOT NULL なので、完了の行の条件が常に true）。
  1行だけ差し込むと再検索した結果と行の数が食い違い、エラーも出ずに表示がずれる。Mi は判定できないままにする。
  ダッシュボードで Mi を足すと、Dnote 側が判定できないので通知が出る。
- **ADR-0404 の「localStorage へは自分で書かない。保存は search() に任せる」を守る** — 再検索しなくなったので、search() に任せると保存されない。
  ADR-0404 が避けたかった「条件だけ変わって引き直さない」経路そのものになり、次回起動時だけ列の条件が古く戻る。
  保存と `focused_query` の差し替えを、条件の書き換えと同じ抑止の中で行う。
- **ダッシュボードでは Dnote だけ取り直す** — その日の記録を全部取る検索が、追加のたびに走るのは同じ。

## Consequences

- 本文検索で絞った列などには、追加した記録が再読込するまで出ない。通知がそれを伝える。記録そのものは保存されている
- 新しいタグを付けて追加した記録は、条件を足した列へその場で差し込まれて出る。条件は保存され、サイドバーの条件もそろうので、次の検索や次回起動でも消えない
- 通知は 2.5 秒に1件までなので、続けて追加すると2件目以降の通知は出ないことがある（1件目が表示中のとき）
- rykv と mi はコピー由来の対称実装なので、この変更も両方へ入れてある。片方だけ直すと「rykv では通知、mi では再検索」のずれが残る

**2026-12-14 追記:** 非 Mi の列の Mi（MiReKyou も）は、型付きデータ（`typed_mi` / `typed_mirekyou`）が読めていれば判定できるものに移した。
きっかけは、記録ビューでタスクを足すと、メモやブックマークは即座に出るのにタスクだけ再読込の通知が出るという指摘。
上の却下案「1行として差し込む」の前提（完了の行も必ず出るので行の数が食い違う）は、リポジトリの出力までの話だった。
リポジトリは時刻の種類ごとの行（作成・完了・時刻があれば期限・開始・終了）を返すが、非 Mi の列（playing でない）では
`find_filter.go` の `replaceLatestKyouInfos` が「複数の行を持たない型」と同じく `newestKyouEntry` で代表の1行にまとめる
（順位は `compareKyouEntryPriority`: `_start` の行 → `data_type` の辞書順 → 表示時刻の降順。未完了のタスクなら `mi_check`）。
クライアントは同じ種類の行を組み立て、列の条件（カレンダー・時間帯）に合う行から同じ順位で1行を選んで差し込む
（`kyou-local-insert.ts` の `pick_mi_row_for_non_mi_column`）。合う行をすべて差し込む形で一度実装したが、
dev で未完了のタスクを足すと差し込み直後は2行、再検索すると1行になり、却下案が心配した食い違いそのものになったので改めた。
型付きデータが読めないときは、従来どおり判定できないものとして通知を出す。

**2026-12-22 追記:** 終了済みの打刻も、終了の行を出す列へ差し込むようにした。
「開始の1行で済むときだけ」に絞っていたため、終了まで入れた打刻を過去の時刻で足すと、再読込するまで一覧に出なかった。
終了の行を出す列では、サーバは開始の行（`timeis_start`）と終了の行（`timeis_end`）の2行を返す。クライアントも同じ2行を組み立て、
列の条件（カレンダー・時間帯）に合う行だけを、それぞれの時刻の位置へ差し込む（`kyou-local-insert.ts` の `build_timeis_rows`・`insert_kyou_rows_sorted`）。
Mi と違って代表の1行にまとめないのは、サーバの検索結果でも2行のまま出るため。
終了時刻が分からない（型付きデータが読めない）ときは、従来どおり判定できないものとして通知を出す。

**2026-12-24 追記:** 記録を**更新**したときも、打刻とタスク（MiReKyou も）は追加と同じ組み立て方で行を作り直すようにした（`kyou-local-insert.ts` の `replace_kyou_rows`）。
それまでは、取り直した記録で今ある行をそのまま置き換えていた。1件が複数の行になる種類では、これで3つの食い違いが起きていた。

- 打刻の取り直しは常に開始の行（`timeis_start`）を返すので、別の記録を足しただけで「終了」の行が「開始」に変わる
- 実行中の打刻を終了しても、終了の行は再読込するまで出ない
- 予定のない未完了のタスクは、編集の直後だけ作成日時で出て、再読込すると更新日時に変わる

更新では、列の条件に合わなくなった行や、条件を判定できない列の行を**消さない**。種類を保ったまま中身だけ差し替える
（編集した記録が目の前から消えると、消えた理由が分からない）。再検索も通知もしない。行の数か位置が変わったときは、件数カレンダーと Dnote を手元の記録で更新し直す。
編集したタスクは、非 Mi の列では更新日時の位置へ動く。再読込したあとの位置と同じ。

## Evidence

実測なし — 利用者の判断と、構造からの判断（追加1件ごとのフル検索を、1件の判定と通知に置き換える）。

## Related tests

- `src/client/__tests__/unit/classes/reload-needed-notice.test.ts`
- `src/client/__tests__/unit/classes/kyou-row-refresh.test.ts`（更新したときの行の作り直し）
- `src/client/__tests__/unit/classes/kyou-local-insert.test.ts`（打刻がどの行として出るか・rep とタグで外れる記録・非 Mi の列へ Mi を代表の1行で差し込む）
- `src/server/gkill/api/find_filter_mi_test.go`（`TestReplaceLatestKyouInfos_NonMiColumnCollapsesMiToRepresentative`。サーバ側の代表の選び方）
- `src/client/__tests__/unit/composables/registered-kyou-local-insert.test.ts`（rykv・mi 両方。再検索しない・通知は1回の追加につき1件）
- `src/client/__tests__/unit/composables/registered-tag-column-filter.test.ts`
- `src/client/__tests__/unit/composables/new-tag-column-search.test.ts`（rykv・mi 両方。保存と `focused_query`）
- `src/client/__tests__/unit/composables/dashboard-view-reload.test.ts`
- `src/client/__tests__/unit/composables/simple-record-view.test.ts`
- `src/client/__tests__/e2e/regression-fixes.spec.ts`（新しいタグを付けて追加した記録が、画面遷移せずに一覧へ残る）
