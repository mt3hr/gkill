# ADR-0119: 画面が作った検索条件は、サーバが読むときに入力した文字を語へ分ける

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-16 |
| Sources | [ADR-0106](0106-find-query-null-semantics.md) / [ADR-0113](0113-word-filter-columns-and-id-prefix.md) / [ADR-0507](0507-kftl-single-implementation-on-server.md) / [ADR-0703](0703-shared-file-authz-by-query.md) / `.claude/skills/gkill-find-query/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/find/client_find_query_json.go`（`ParseClientFindQueryJSON`）/ `src/server/gkill/api/find/testdata/keywords.json`（分け方の表）/ `src/client/classes/api/find_query/find-kyou-query.ts`（`parse_words_and_not_words`） |

## Context

画面のキーワード欄に入れた文字は、検索条件の `keywords` に**入力したまま**入る。検索に使う `words` / `not_words` は、そのとき空の配列（「ワードの条件を使う」という意味）で、
画面は検索を送る直前に `parse_words_and_not_words()` を呼び、`keywords` を語と除外語へ分けて入れる。状況の語（`timeis_keywords` / `timeis_words`）も同じ。

この「直前に分ける」を通らない条件が、いくつもあった。画面の列や設定に置いてある条件を、そのまま別の場所で使うものである。

| 場所 | 起きていたこと |
|---|---|
| ダッシュボード・関連情報（画面） | 設定したワードが使われず、条件の外の記録まで出る |
| 共有ページ・共有したファイル（サーバ） | ワードで絞った一覧を共有すると、**共有した人には見えていなかった記録まで公開される** |
| HTML で出力（サーバ） | ワードで絞った列を出力すると、画面に出ていない記録までファイルに入る |
| メモ帳の打刻の終了（サーバ） | 設定の「実行中」に入れたワードが使われず、条件の外の打刻を終えることがある |

空の配列は「条件を使うが、語は無い」なので、サーバは全件をそのまま返す。エラーも警告も出ない。

## Decision

- サーバが画面の作った条件を読むときは、`json.Unmarshal` ではなく `find.ParseClientFindQueryJSON` を通す。`keywords` / `timeis_keywords` が空でなく、その条件が有効なら（`words` などが null でない）、語へ分けて入れる
- **保存してあるものは書き換えない。読むたびに分ける。** 発行済みの共有リンクと、保存済みの設定にもすぐに効果が出る
- `keywords` の無い条件は書かれたとおりに読む。MCP や API から `words` を直接書いたものが当たる
- 画面の側は、今までどおり検索の直前に分ける。抜けていたダッシュボードと関連情報に、その呼び出しを足す。
  ダッシュボードの集計は、保存した条件の欄を1つずつコピーするのをやめ、丸ごとコピーした上で、日付などダッシュボードが決める値だけを上書きする（コピーし忘れた欄が、ほかに状況・時間帯・場所・画像のみ・ワードの And とあった）
- 分け方は Go と TypeScript の2実装になるので、入力と答えの表（`testdata/keywords.json`）を1つ置き、両方のテストがそれを読む

## Rejected alternatives

- **保存するとき・共有するときに分けて入れる** — これから作るものにしか効果がない。共有リンクはもう配られていて、作り直してもらえない。公開される範囲が広いままのリンクを残すことになる

- **`migrate` や起動時の移行で、保存済みの条件を書き換える** — 今ある分は直るが、次に画面が保存した条件は、また `keywords` だけを持つ。保存する側も直さない限り、移行が終わらない

- **画面が、語まで分けた条件をいつも持つ** — 入力の途中で語の配列が変わり続け、条件が変わったとみなされて、機械的な再検索が起きる（[gkill-client-columns](../../.claude/skills/gkill-client-columns/SKILL.md) が避けている形）。
  保存済みの条件には、どちらにしても効果がない

- **`FindQuery` の JSON の読み方そのものを変える** — 1か所で済むが、検索の API・MCP・プラグインへ渡す条件も同じ型を通る。`keywords` は画面だけの項目なので、そこへ混ぜると、MCP では未定義のキーとして止めているものをエラーを出さずに受け入れることになる

- **`keywords` があるのに `words` が空なら、エラーにする** — 画面は、保存するとき必ずこの形で書く。全部の共有と設定がエラーになる

## Consequences

**発行済みの共有リンクの中身が変わる。** ワードで絞って共有したものは、共有したときに画面で見えていた範囲まで狭まる。共有した人にとっては、これが意図した範囲である。

**以前に HTML で出力したファイルは直らない。** ワードで絞った列を出力したものには、画面に出ていなかった記録が入っている可能性がある。人に渡していたなら、出し直して差し替える。

**ダッシュボードと関連情報は、出る件数が変わることがある。** 今まで無視されていた条件が使われ始めるため。

**サーバで画面の条件を読む場所を足すときは、この関数を通し忘れると同じことが起きる。** 型では止められない（どちらも `FindQuery` になる）ので、`gkill-find-query` スキルに決まりとして書いた。

## Evidence

時間や件数の実測なし — 速さの判断ではなく、条件が使われるかどうかの話のため。

代わりに、下のテストを直す前のコードで動かし、上の表の5か所（ダッシュボード・関連情報・共有ページと共有ファイル・HTML 出力・打刻の終了）が全部失敗することを確かめた。
共有ページのテストでは、ワードに当たらない記録が、認証なしの応答に実際に入っていた。

## Related tests

- `src/server/gkill/api/find/client_find_query_json_test.go` — 表のとおりに分けること、`keywords` の無い条件・空の条件・使っていない条件を変えないこと
- `src/client/__tests__/unit/api/find-kyou-query.test.ts` — 画面の分け方が、同じ表に一致すること
- `src/server/gkill/api/gkill_server_api/handle_get_shared_kyous_test.go` — 共有ページと共有ファイルの許可が、同じようにワードで絞られること
- `src/server/gkill/api/gkill_server_api/handle_export_kyou_html_test.go` — HTML 出力に、ワードから外れた記録が入らないこと
- `src/server/gkill/api/kftl/kftl_analyze_test.go` — 打刻の終了が、設定したワードの外の打刻を選ばないこと
- `src/client/__tests__/unit/composables/dashboard-view-reload.test.ts` / `src/client/__tests__/unit/composables/ryuu-item-view.test.ts` — 設定した条件が全部、送る条件に入ること
- `src/client/__tests__/e2e/stored-query-keywords.spec.ts` — ダッシュボードと共有ページの通し
