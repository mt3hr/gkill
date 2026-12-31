---
name: gkill-client-tags
description: "Kyou の追加/編集画面のタグ欄（18本共通の edit-kyou-tags-view.vue）の約束。add_tag が完了してから registered_kyou を emit する順序が不具合を防ぐ唯一の手段で、逆にするとタグ付きで追加した記録がエラーも警告も出ないまま一覧に現れない。tx_id を使わない理由、同名重複のクライアント側排除、タグ→ボード名の確認順、⊗ の遅延削除も扱う。edit-kyou-tags-view.vue・kyou-tags.ts・use-add-*.ts・use-edit-*.ts・use-confirm-unknown-tag.ts・add-*.vue・edit-*.vue を編集するとき必読。「タグだけ変えたのに更新なしエラー」「同じ名前のタグが増える」の調査でも必読。"
---

# 追加/編集画面のタグ欄で必ず守る条件

対象: `src/client/pages/views/edit-kyou-tags-view.vue` / `src/client/classes/kyou-tags.ts` / `use-add-*.ts` / `use-edit-*.ts` / `use-confirm-unknown-tag.ts` / `pages/dialogs/add-*.vue` / `edit-*.vue`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

**Kyou の追加/編集画面のタグ欄**（2026-08-17）。タグが付く追加/編集画面 **18本すべて**（追加7 = kc/lantana/nlog/time-is/ur-log/mi/mi-re-kyou、編集10 = 前記＋kmemo/idf-kyou/re-kyou、ReKyou作成の `confirm-re-kyou-view`）に共通の子ビュー `pages/views/edit-kyou-tags-view.vue` を1行置くだけで、保存の一度の操作で Kyou とタグをまとめて登録できる。子は値を集めるだけで、実際の登録は親の `save()` が `classes/kyou-tags.ts` 経由で行う（`add-notification-for-add-mi-view.vue` と同じ形）。守るべき約束:
- **`add_tag` が完了してから `registered_kyou` を emit する。** 一覧への差し込み（`use-registered-kyou-local-insert.ts`）は渡された Kyou をそのまま使わず `refresh_kyou` で取得し直すので、その時点でサーバにタグが入っていれば `attached_tags` 込みで差し込まれる。逆に先に emit すると `kyou-local-insert.ts` の `matches_tags()` が空のタグ一覧を見て「一致しない」と判定し、**エラーも警告も出ないまま行が現れない**。これを防ぐ手段は順序だけ
- **編集画面の「更新がなかったらエラー」ガードはタグの変更でも通す**（10本すべて、エラーコードは `*_is_no_update`）。ただし**本体が無変更なら `update_*` を呼ばない** —— 呼ぶと中身の同じ新しいバージョンが1つ増える。判定は各コンポーザブルの `is_body_changed()` に切り出してある。例外は履歴の古い行から開いたとき（`is_past_version`）で、何も変えていなくても保存し、`is_deleted` は false にする。この1行を落とすと、履歴から前の内容に戻せなくなる（[ADR-0435](../../../documents/adr/0435-restore-past-version-as-is.md)）
- **タグの変更は `updated_kyou` を出さない。** 反映の合図は `requested_reload_kyou` だけなので、タグだけ変えたときも必ず出す
- **本体とタグ（Mi は通知も）は1つの `tx_id` でまとめて `commit_tx` で確定する**（2026-09-15、[ADR-0410](../../../documents/adr/0410-bundle-multi-write-operations-in-tx.md)）。共通ヘルパは `classes/gkill-tx.ts` の `run_in_tx`（work が失敗／throw → `discard_tx`、成功すれば `commit_tx`、commit が失敗しても `discard_tx`）。`commit_tx` は1つの SQLite トランザクション（ADR-0219）なので「全部書くか、何も書かないか」になる。18画面は書き込みが1件でも常に tx を通す（経路を2本にしない）。単発の1 API 操作（コンテキストメニューのタグ追加等）は tx にしない。**tx 中の `add_*` / `update_*` / `add_tag` は応答に実体を載せられない**（一時リポジトリにしか無い。`want_response_kyou` も送らない）ので、タグは `kyou-tags.ts` が**クライアントで組み立てた Tag** を `added_tags` / `removed_tags` に積み、Kyou は commit 後に `fetch_committed_kyou`（SW キャッシュ削除 → `get_kyou`）で取得し直す。タグ履歴（`record_added_tag_history`）は commit 成功後に呼ぶ。上の「`add_tag` が完了してから `registered_kyou`」は「**commit が終わってから**」と読む。単体テストの gkill_api モックには `generate_uuid` / `commit_tx` / `discard_tx` / `get_kyou`（`kyou_histories`）が要る（無いと `run_in_tx` が throw して「保存に失敗」の処理に入り、テストの確かめたい所まで進まない）
- **タグ名の区切りは「、」「,」「，」のどれでもよい**（2026-12-13。`kyou-tags.ts` の `tag_name_separators`。サーバのメモ帳 `kftl_tag_statement_line.go` の `splitTagNames` も同じ3文字。片方だけ変えない）。それまでは「、」だけで、英語などで `Work, Reading` と書くと1つのタグになっていた。入力欄とタグ履歴でつなぐときは `tag_name_join_separator()`（日本語・中国語は「、」、ほかは「, 」）。区切り文字を含む名前のタグはタグ欄からは付けられない
- **同じ名前の重複はクライアントで取り除く。** サーバの重複チェックはタグIDだけを見る（`usecase/tag.go`）ので、入力欄の中の重複も、削除マークの付いていない既存タグと同名のものも `get_tag_names()` が取り除く（メモ帳はサーバの `kftl_request.go` の `AddTag` が、1つの記録の中の重複を同じ決まりで取り除く）。すでにある記録へ付ける操作（タグの追加画面・12種の右クリックメニューの「履歴のタグ」）は `add_unattached_tags_to_target` を使う（付いているタグを取得して除き、全部付いていれば知らせる）。`add_tags_to_target` を直接呼ぶのは、新しく作る記録か、すでに除いてあるときだけ
- **既存タグは `get_tags_by_target_id` で子ビューが自分で取得する。** 編集ビューの `load()` が呼ぶのは `load_typed_datas()` だけで `props.kyou.attached_tags` は空のまま
- **⊗ を押した既存タグは保存を押すまで消さない**（押し間違えを戻せるように）。実削除は `is_deleted=true` のバージョンを足す `update_tag`
- **確認はタグ → ボード名の順に1つずつ**（`use-kftl-view.ts` の `do_submit` と同じ）。mi / mi-re-kyou の4画面は `do_save(skip_unknown_tag_check, skip_unknown_mi_board_check)` の再入フラグで表現する。確認ダイアログは非モーダルなので、再入のたびに子ビューから値を取り直すこと
- **タグ欄は既存フィールドより後ろ（アクション行の直前）に置く。** E2E ヘルパ `fillDialogField(dialog, N, ...)` は入力欄の位置インデックスで特定するので、前に挿すと既存の spec がまとめて失敗する
- 未知タグ確認は共有部品 `pages/dialogs/confirm-unknown-tag-dialog.vue` + `classes/use-confirm-unknown-tag.ts`（ボード名用のものと対になる）。`add-tag-view` / KFTL に手動で複製されていたマークアップと、`add_tag` の手順を12本のコンテキストメニュー・削除確認からここに統一した
- **「確認が開いているか」を呼び出し元が持つときは `closed` イベントで false に戻す。** `unknown_tags` の空判定で代用すると、ブラウザバックで閉じたときに空にならないので開きっぱなし扱いになる（KFTLのタブ操作が永久ロックされる）。ただし **`closed` は `requested_confirm` より先に来る**（ダイアログが `hide()` してから emit するため）ので、確認の続行で読む値（KFTLの `submit_target_tab_id` 等）を `closed` で消してはいけない
- 守るテスト: `kyou-tags.test.ts` / `edit-kyou-tags-view.test.ts` / `gkill-tx.test.ts` / `add-views.test.ts` の「registered_kyou は add_tag と commit_tx が終わってから emit される」「タグの追加が失敗したら discard_tx して…」/ `edit-views.test.ts` の「タグ欄」節 / `e2e/add-dialog-crud.spec.ts` の「URLogを本文とタグ入りで一度に追加できる」 順序でしか防げない理由は [ADR-0403](../../../documents/adr/0403-add-tag-before-registered-kyou.md)、tx でまとめる理由と却下案は [ADR-0410](../../../documents/adr/0410-bundle-multi-write-operations-in-tx.md)。

## 関連スキル

- [gkill-client-foundation](../gkill-client-foundation/SKILL.md) — 必ず併読（中継ハンドラのまとまり・Kyou の再読込）
- [gkill-client-columns](../gkill-client-columns/SKILL.md) — 一覧への差し込みと「その場で作ったタグを列条件へ足す」
- [gkill-client-kftl](../gkill-client-kftl/SKILL.md) — KFTL 側の未知タグ確認（`do_submit` の再入）

## 詳しい設計と却下案（ADR）

- [ADR-0403 add_tag が終わってから registered_kyou](../../../documents/adr/0403-add-tag-before-registered-kyou.md)
- [ADR-0410 複数書き込みの操作は tx_id でまとめて commit_tx で確定する](../../../documents/adr/0410-bundle-multi-write-operations-in-tx.md)
- [ADR-0435 履歴の古い行から保存すると、そのバージョンに戻す](../../../documents/adr/0435-restore-past-version-as-is.md)
