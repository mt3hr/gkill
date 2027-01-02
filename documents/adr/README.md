# gkill Architecture Decision Record（ADR）

## この資料集の位置づけ

gkill には「現在どうなっているか（What）」の資料が `documents/reverse/` に25本ある。
ここに置くのは「**なぜそうなっているか（Why）**」——とくに **採らなかった案とその理由** である。

> Reverse docs = What ／ ADR = Why

狙いは1つ。**決定の理由を知らない者が、一見もっともらしい変更（実際には悪化するもの）を「改善」として提案するのを止めること。**

> 「もっと高速にできそうなので SQL 側に rep 名の条件を入れました！」

このような提案は、実際には十数個のキャッシュrepを数百個の元のrepに変えてしまい、検索の実質CPUの過半を
git に入力として渡す経路への逆戻りになる。同じような注意点が gkill には数十個あり、そのほとんどが
**例外もエラーも出さずに正しく動かなくなる**。

## 資料ごとの分担の規約

同じ「必ず守る条件」を何箇所にも書くと、実測値とテスト一覧が必ずずれる。層ごとに担当を決めてある。

| 層 | 持つもの | 持たないもの |
|---|---|---|
| コードコメント | その場で守る規則と、その場で要る理由 | 事件の経緯、他所の実測値 |
| `AGENTS.md` | 全タスクで要る共通の内容（ビルド・命名・全体に共通する仕様）＋スキルへのルーティング表 | 領域別の禁止文の本文 |
| `.claude/skills/*/SKILL.md` | **領域別の禁止文**＋1行理由＋ADRリンク＋守るテスト名 | 却下案の列挙、実測の内訳、事件の経緯 |
| `CLAUDE.md`・他AI入口ファイル | 導線だけ（Claude Code は `@AGENTS.md` で AGENTS.md を展開） | 規約本文すべて |
| `documents/adr/`（ここ） | **却下案・実測値・事件譚・撤回した決定** | **禁止文の再掲** |
| `ABOUT_TEST.md` | テスト ↔ 規約 ↔ 症状の対応表 | 理由 |

**ADR に禁止文を再掲しない。** これが唯一のドリフト対策である。
「何をしてはいけないか」を知りたいだけの読み手（新しいセッションの AI を含む）は
`AGENTS.md` のルーティング表から該当する `.claude/skills/*/SKILL.md` を読めば足り、
ここへ来るのは「なぜ別の案では駄目なのか」を知りたいときだけでよい。

## 何を ADR にするか

判定基準は1つ。

> **その決定を知らない人が、逆方向の変更を「改善」として提案しうるか。**

しうるなら ADR。しえないならそれは決定ではなく仕様であり、`documents/reverse/` の担当である。

`documents/reverse/design-philosophy.md` との境界も同じ基準で引く。あちらが持つのは
**覆らない大方針**（Append-Only DAO の思想、単一バイナリ配信、KFTL の設計意図など）で、
ここが持つのは**逆方向の変更が提案されうる個別判断**である。

## 書き方

`0000-template.md` をコピーして使う。節構成は固定で、`npm run verify_docs` が自動チェックする。

| 節 | 内容 |
|---|---|
| Context | 何が問題だったか。規則そのものは書かない |
| Decision | 何を決めたか。断定形で1〜3文 |
| Rejected alternatives | **この資料の存在理由。** 採らなかった案と理由。空にできない |
| Consequences | 受け入れる制約。守らないと何が起きるか。**気づきにくい不具合は必ず書く** |
| Evidence | 実測の結果。実環境で測った値は**概数**（十数秒・数百 MB・9 割超）で書き、測った日付は書かない。具体値はコード・テスト・サンプルデータ由来とベンチの比率だけ（同じ行に出所を書く。[ADR-0807](0807-stop-real-data-values-at-write-and-commit.md)）。実測が無いなら「実測なし — 脅威モデルからの判断」のように理由を書く |
| Related tests | 守っているテスト。**実在するパスのみ**（verify_docs が検査する） |

### 検査されること

`src/tools/verify_docs.mjs` の `checkADR()` が以下を見つけると失敗する。

- 6つの必須見出しが揃っているか
- メタ表の `Status`（`Accepted` / `Superseded` / `Deprecated`）・`Date`・`Sources` があるか
- ファイル名の番号と本文 `# ADR-NNNN` が一致し、番号が重複していないか
- `Rejected alternatives` が実質空でないか
- `Evidence` が空でないか（実測が無いなら「実測なし — 理由」）
- `Related tests` のパスが実在するか（`Status: Superseded` は免除）
- `Superseded-by` の指し先が実在し、相手の `Supersedes` も自分を指しているか
- 下の索引表に全 ADR が1行ずつ載っているか

加えて `docMarkdownFiles()` 経由で、リンク切れ・`src/...` 参照パス・**資料に載っているファイル名の実在**も検査される。

### 削除済みファイルの名前を書くとき

ファイル名の実在検査は ADR にも働くが、ADR は過去の経緯を書くものである。
**かつて存在したファイルの名前はコードフェンスで囲むこと。** フェンスの中は実在検査から除外される。

### 図を書かない

`checkMermaid()` は `documents/reverse` をハードコードしており、ADR の Mermaid は検査されない。
表示されない図が検査されずに残るので、ADR に Mermaid を書かない。図が要るなら
`documents/reverse/` 側に置いてリンクする。

## 番号の付け方

`documents/reverse` の分類とは別軸で、**「不具合が起きたときに同じ場所を読み直すことになる範囲」＝サブシステム別**に
100番ずつ番号を割り当てる。幅を取ってあるのは、後から同じ範囲へ足せるようにするため。

| 番号の範囲 | サブシステム |
|---|---|
| 0100-0199 | 検索とフィルタの動作 |
| 0200-0299 | DAO・キャッシュ・並行処理 |
| 0300-0399 | プラグイン |
| 0400-0499 | クライアント（列・入力・状態管理） |
| 0500-0599 | メモ帳（KFTL） |
| 0600-0699 | MCP |
| 0700-0799 | セキュリティ・HTTP の仕様 |
| 0800-0899 | 開発規約と資料 |
| 0900-0999 | ビルド・テスト・CI |
| 1000-1099 | 運用CLI・配布 |
| 1100-1199 | モバイル（Android / Wear OS） |
| 1200-1299 | ポート（rudbeckia）・画面ホスト |

1200番台はまだ ADR が無い予約の範囲で、0件のまま置いてある。新しい領域の決定を書く人が
番号の範囲を自分で決めずに済むようにするため（0900番台は 2026-09-14 の ADR-0901 で使い始めた）。

**この表に件数を書かない。** ADR が増えるたびに古くなる数字を手動で直し続けることになる。
範囲ごとの使用数と残り空きは `npm run verify_docs` の `checkADRBands` が実ファイルから数え、
**残り空きが10を切った範囲があればそこで失敗させる。** 満杯になってから別の範囲へ置くのではなく、
失敗した時点で範囲を広げるか新しい範囲を作る。別の範囲へ置くと何が起きるかは
[ADR-0805](0805-adr-numbering-by-subsystem-hundreds.md) にある。

**番号は一度付けたら変えない。** 撤回した決定も番号を空けず `Superseded` で残す
（「入れて翌日撤去した」という記録そのものが最良の ADR になる）。
例外は 2026-08-30 の全面的な番号の付け直しの1回だけで、旧番号は下の「旧→新 対応表」から引ける。

**ファイル名の slug はリネームしない。** slug は番号を付けた時点の決定内容であって現行規則ではない。
リネームすると索引・リンク・アンカーコメント・規約スキル（`.claude/skills/`）のリンクを一斉に切ってしまうので、
決定が変わったときは Superseded で新しい番号を採る。
（2026-08-30 の番号の付け直しでも slug は1つも変えていない。動いたのは先頭4桁だけ。）

## 決定を覆すとき（Supersede 手順）

決定を覆す実体は「**ガードテストを消すこと**」である。順序を守らないと CI が赤いまま作業することになる。

1. 新しい ADR を新しい番号で書く。`Supersedes` に旧番号を書く
2. 旧 ADR の `Status` を `Superseded` に、`Superseded-by` に新番号を書く
3. 旧 ADR の `Related tests` のうち消したテストを `Removed-tests` の行へ移す
   （`Status: Superseded` は `Related tests` の実在検査を免除されるが、消したことは残す）
4. 下の索引表の Status 列を更新する
5. コードのアンカーコメントを新しい ADR へ向け直す
6. 該当する規約スキル（`.claude/skills/*/SKILL.md`。横断規約なら `AGENTS.md`）の禁止文を書き換える
7. ガードテストを消す／書き換える

## 索引

<!-- ADR を追加したらこの表に1行足すこと。verify_docs が網羅を検査する。 -->

| # | タイトル | Status |
|---|---|---|
| [0101](0101-filter-rep-after-cache.md) | rep名の絞り込みは「検索するrep」ではなく「検索結果」で行う | Accepted |
| [0102](0102-no-rep-name-in-sql.md) | SQL の WHERE へ rep名の条件を押し込まない（暫定的な否決） | Accepted |
| [0103](0103-tag-filter-threshold-32.md) | タグ絞り込みの取得は2経路を持ち、切り替えはタグ名の個数（32個が境目）で決める | Accepted |
| [0104](0104-related-tag-ids-only-for-no-tags.md) | 全タグスキャン（RelatedTagIDs）は「タグ無し」仮想タグを使う検索のときだけ実行する | Accepted |
| [0105](0105-chunk-find-query-ids.md) | FindQuery.IDs は分割して渡し、検索が失敗したのに GkillError が空のまま return しない | Accepted |
| [0106](0106-find-query-null-semantics.md) | FindQuery の use_* 有効化フラグを全廃し「値が非nullならフィルタ有効」に一本化する | Accepted |
| [0107](0107-memoize-rekyou-target-resolution.md) | ReKyou / MiReKyou のターゲット解決はリクエスト単位でメモ化する | Accepted |
| [0108](0108-period-of-time-second-of-day.md) | 時間帯フィルタの秒値は「86400未満はその日の0時からの秒数、以上はepoch」の2通りに解釈する | Accepted |
| [0109](0109-hide-tags-standalone.md) | hide_tags はタグ絞り込み(tags)の有無と独立に適用する | Accepted |
| [0110](0110-deleted-data-opens-only-with-include-deleted-data.md) | 削除済みの Kyou は include_deleted_data だけが開ける（is_deleted は使わない） | Accepted |
| [0111](0111-drop-never-implemented-query-fields.md) | 実装されなかった検索条件は消す — 受け付けて無視するより未定義のキーとして拒否する | Accepted |
| [0112](0112-tag-vocabulary-drops-dead-targets.md) | タグ語彙は「生存する対象を持つタグ」だけを返す — カスケード削除はしない | Accepted |
| [0113](0113-word-filter-columns-and-id-prefix.md) | ワード検索は型別の対象列を決め、ID は前方一致だけ、除外語は付随テキストにも適用し、判定は SQL / Go / プラグイン SDK で1つに揃える | Accepted |
| [0114](0114-word-filter-id-prefix-needs-seven-chars.md) | ワード検索の ID 前方一致は7文字以上の語だけにする | Accepted |
| [0115](0115-narrow-repost-word-delegation-to-target-ids.md) | リポストのワード委譲は参照先IDに絞って引く（ReKyou → MiReKyou の委譲は絞らない） | Accepted |
| [0116](0116-prune-reps-by-mcp-data-types.md) | MCP の data_types は、その値を出しえない rep を検索の前に外すのにも使う | Accepted |
| [0117](0117-narrow-reads-without-changing-results.md) | 検索の後半の処理とプラグインの読み取りを、返る記録を変えずに減らす（付随テキストの引き直しに期間・地図の GPS を並行に・GPX の表・AI 会話プラグインの SQL） | Accepted |
| [0118](0118-semantic-search-runs-in-process.md) | 意味検索は gkill の中で計算し、ベクトルは記録ではなく文ごとに持つ（モデルは後から置く・作るのは専用コマンドだけ・ほかの条件で絞った後に選ぶ・add_tag と共有では使わせない。選ぶ件数と並び順は 0120・0121 が置き換え） | Accepted |
| [0119](0119-split-keywords-when-reading-client-query.md) | 画面が作った検索条件は、サーバが読むときに入力した文字を語へ分ける（発行済みの共有リンクにも適用する） | Accepted |
| [0120](0120-semantic-search-threshold-and-visibility.md) | 意味検索は件数で切らず、近さの下限で切る（下限は検索条件 → 利用者の設定 → 標準の値。MCP ではほかの絞り込みの後に選び、近さと検索の状態を返す） | Accepted |
| [0121](0121-kyou-sort-type-in-find-query.md) | 記録の並び順は検索条件（`sort_type`）に持ち、画面のアイコンは検索し直さずに手元で並べ替える | Accepted |
| [0122](0122-semantic-search-can-be-turned-off.md) | 意味検索は、サーバ設定と起動オプションで使わないようにできる（「使わない」で持つ・データは消さない・状態は `disabled`） | Accepted |
| [0123](0123-image-search-with-a-second-model.md) | 画像・動画・録音は2つめのモデル（llama.cpp の子プロセス）で探す。文のモデルは置き換えず、近さも混ぜない | Accepted |
| [0124](0124-concept-clusters.md) | 内容の近い記録を「概念」の1本の木に自動で分ける（文も画像も同じ木。名前は言葉の表から選び、件数と例は、いつも今の検索条件に合う記録だけから作る） | Superseded |
| [0125](0125-search-inside-files.md) | ファイルの中身は、ページ・行・セルなど場所の分かる部分に分けて探し、結果は1ファイル1件にする | Accepted |
| [0126](0126-similar-records-are-a-search-condition.md) | 「似た記録」は、起点の記録の ID を持つ検索条件にし、画面では新しい列で開く | Accepted |
| [0127](0127-drop-concept-clusters.md) | 「概念」の木と絞り込みをやめ、関わりのある記録だけを残す | Accepted |
| [0128](0128-choose-sort-type-automatically.md) | 画面の列の並び順は条件に合わせて自動で決め、利用者が選んだら変えない | Accepted |
| [0129](0129-word-search-like-without-lower.md) | ワード検索の LIKE に LOWER() を付けない | Accepted |
| [0130](0130-compute-images-on-the-fastest-device.md) | 画像の検索用データは、その PC で一番速い装置（GPU か CPU）で作る。混ざっても作り直さない | Accepted |
| [0131](0131-read-only-needed-tag-columns-and-timeis-range.md) | 全タグの読み取りは要る列だけにし、記録に付ける打刻は期間に重なるものだけを読む | Accepted |
| [0132](0132-prepare-media-while-computing.md) | 画像のデータ作りは、計算している間に次のファイルを準備し、一番速い計算のしかたを端末ごとに測って保存する | Accepted |
| [0133](0133-search-plugin-contents-as-displayed.md) | プラグインの本文は、開いたときに見えている文字を意味検索の対象にする | Accepted |
| [0134](0134-combine-find-queries-with-and-or.md) | 検索条件は and / or の入れ子で組み合わせ、条件を1つずつ検索して記録ごとに合わせる | Accepted |
| [0135](0135-search-images-embedded-in-plugin-contents.md) | プラグインの本文に埋め込まれた画像も、意味検索の対象にする（折りたたんだ中も使い、外部の画像は取りに行かない） | Accepted |
| [0136](0136-compute-texts-on-the-fastest-device.md) | 文の検索用データも、その端末で一番速い装置（GPU か CPU）で作る。大量に作るときだけ GPU を使う | Accepted |
| [0137](0137-start-and-stop-semantic-cache-from-screen.md) | 意味検索用のデータの作成は、画面から自分の分だけ始められ、止めるのは強制終了ではなく合図で頼む | Accepted |
| [0138](0138-narrow-tags-and-main-search-by-each-other.md) | タグの読み取りと本検索は、先に範囲が決まるほうの結果で、もう一方を絞る | Accepted |
| [0139](0139-run-heavy-searches-in-turn.md) | 画面から同時に届いた重い検索は、利用者ごとに、届いた順に1本ずつ実行する | Accepted |
| [0201](0201-append-only-dao.md) | Append-Only DAO — ID 列に主キー制約を置かず、更新も削除も INSERT で表現する | Accepted |
| [0202](0202-rebuild-cache-only-on-db-change.md) | キャッシュのフルリビルドは実DBが変わったときだけ | Accepted |
| [0203](0203-write-through-cache-not-reps-count.md) | 書き込み後のキャッシュ反映は要素数ではなく構築時に保存した CachedReps で判定する | Accepted |
| [0204](0204-keep-journal-mode-delete.md) | 実データDBの journal_mode は DELETE のまま変えない | Accepted |
| [0205](0205-unixepoch-expression-index.md) | 時刻列は unixepoch の式インデックスで引く | Accepted |
| [0206](0206-no-nested-threads-go.md) | threads.Go の入れ子は禁止。集約リポジトリには順番に実行する関数を用意する | Accepted |
| [0207](0207-exclude-urlog-thumbnail-from-cache.md) | URLog のサムネイルはインメモリキャッシュに載せない | Accepted |
| [0208](0208-git-repo-detect-by-os-stat.md) | gitリポジトリ判定は PlainOpen のエラー型ではなく os.Stat で行う | Accepted |
| [0209](0209-write-through-normalizes-rep-name.md) | キャッシュへ書き戻す rep 名はクライアントの値を信用せず書き込み側で正規化する | Accepted |
| [0210](0210-latest-data-address-uses-row-rep-name.md) | 最新版アドレス表の rep 名は行ごとの実 rep 名にする（集約名を埋め込まない） | Accepted |
| [0211](0211-expand-rep-patterns-without-walking.md) | リポジトリ定義のパターン展開は対象ツリー全体をたどらない | Accepted |
| [0212](0212-derived-cache-scan-lists-directories.md) | 派生キャッシュの一括生成は1件ずつ stat せずディレクトリを列挙する | Accepted |
| [0213](0213-transcode-only-what-the-browser-cannot-play.md) | 互換動画へ変換するのは、原本のまま再生できると言い切れないものだけ | Accepted |
| [0214](0214-thumbnail-decodes-by-content-not-extension.md) | サムネイルは拡張子ではなく中身で作る | Accepted |
| [0215](0215-data-db-synchronous-full.md) | 実データDB・設定DBの synchronous は FULL にする | Accepted |
| [0216](0216-detach-a-broken-rep-but-never-silently.md) | 読めない rep は切り離して動き続ける。ただし何も知らせずに外すことはしない | Accepted |
| [0217](0217-upload-batch-atomicity-not-guaranteed.md) | アップロードのバッチ原子性は保証しない（ファイル単位の原子性のみ） | Accepted |
| [0218](0218-get-kyou-histories-via-cached-reps.md) | `/api/get_kyou` のバージョン履歴はキャッシュ rep を順に調べて集める（`UnWrap()` は rep 名で絞るときだけ） | Accepted |
| [0219](0219-commit-tx-is-one-sqlite-transaction.md) | commit_tx は書き込み rep のファイルを ATTACH した1接続の SQLite トランザクションで確定する | Accepted |
| [0220](0220-sqlite-localtime-follows-libc-zone.md) | SQLite の 'localtime' は libc のゾーンで決まるので、Android では libc にも端末のゾーンを教える | Accepted |
| [0221](0221-git-cache-miss-does-not-fall-back-to-raw-walk.md) | Git コミットログのキャッシュは、構築済みなら、見つからない ID で元のリポジトリを探しに行かない（元のリポジトリを読む実装は `CommitObject` で存在を引いてから `Log` する） | Accepted |
| [0222](0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md) | 静止画のサムネイルは vips があれば CLI で作り、無ければ Go → ffmpeg で作る（Go で読めて小さい画像は Go から。EXIF 回転は縮小の後ろ、縮小は BiLinear） | Accepted |
| [0223](0223-never-recreate-a-missing-rep-db.md) | 消えた rep のDBファイルを空のDBとして作り直さない（作るのは書き込み rep を初めて置くときだけ） | Accepted |
| [0224](0224-data-migration-runs-only-by-explicit-migrate.md) | データ構造の更新は `gkill_server migrate` の明示実行だけが行い、先にバックアップを取る（未移行なら起動を拒否する） | Accepted |
| [0225](0225-schema-version-row-tolerates-concurrent-open.md) | 新規の DB のバージョンの行は `ON CONFLICT(KEY) DO NOTHING` で書き、同時に開いた別の接続と競合しても失敗しない。setup の起動待ちは server_config.db を読み取り専用で開く | Accepted |
| [0226](0226-thumbnail-fit-mode-keeps-aspect-ratio.md) | サムネイルに縦横比を保つ `thumb_mode=fit` を足し、デフォルトの中央切り抜きとそのキャッシュ名は変えない。MCP は縮めて取るとき fit をデフォルトで明示する | Accepted |
| [0227](0227-persist-no-compat-video-verdict-on-disk.md) | 互換動画の「変換不要」も判定の世代つきのマーク（`.nocompat-g1`）でディスクに残し、一括生成が実行のたびに ffprobe を起動し直さない | Accepted |
| [0228](0228-idf-only-cli-skips-update-cache.md) | IDF だけの CLI（一括生成・clear_cache）では構築時の UpdateCache を実行しない。索引を新しくするのは起動中サーバの update_cache | Accepted |
| [0229](0229-latest-data-address-refresh-skips-by-write-generation.md) | 最新版アドレス表の読み直しは、表への書き込みの世代が変わったときだけ行う（メモリ上のキャッシュ DB のときだけ） | Accepted |
| [0230](0230-cut-search-memory-by-interning-and-in-place-maps.md) | 検索の行の読み出しで同じ値の文字列を1つにまとめ、後処理は入力の map をその場で書き換える | Accepted |
| [0231](0231-word-search-fts5-candidates-by-rowid.md) | ワード検索の候補をキャッシュ表の rowid で結んだ FTS5 の索引で絞る | Accepted |
| [0232](0232-remove-unused-caches-after-30-days.md) | 元データが無くなったキャッシュを、30日の猶予を置いて自動で消す | Accepted |
| [0233](0233-repository-paths-follow-home.md) | ホームの中を指す保存先は `$GKILL_HOME/...` の形で保存する。別の場所へ復元しても元のデータを読み書きしない。外を指す書き込み先は起動時に知らせる | Accepted |
| [0234](0234-new-account-starts-with-dnote-items.md) | 新しく作ったアカウントの集計ビューには、支出・収入・気分の定義を最初から入れる。デフォルト値は変えない | Accepted |
| [0235](0235-collect-latest-data-addresses-only-from-changed-reps.md) | UpdateCache が最新版アドレスを集めるのは、中身が変わった rep だけ | Accepted |
| [0236](0236-reposts-use-the-same-change-detection.md) | リポストとリポストタスクのキャッシュも、DB が変わった回に1度だけ作り直す | Accepted |
| [0237](0237-write-only-different-rows-to-cache.md) | キャッシュ表の更新では、元の DB と違う行だけを書く | Accepted |
| [0238](0238-separate-record-rep-from-file-rep.md) | ファイルの記録では、記録の入っている rep とファイルのある rep を別々に持つ | Accepted |
| [0301](0301-plugin-cancel-vs-kill.md) | プラグインの打ち切りは「待つのをやめる」と「プロセスを強制終了する」を分け、期限はスロットを取ってから計り始める | Accepted |
| [0302](0302-plugin-provides-typed-index.md) | プラグインは provides で型別/付随データを提供でき、アダプタの読み取りは索引から即答する | Accepted |
| [0303](0303-plugin-cache-use-crc32-and-size.md) | Google Takeout は ZIP のまま読み、差分判定は (CRC32, Size)、世代は「フォルダ + 書き出し時刻」 | Accepted |
| [0304](0304-plugin-emits-kyou-false.md) | 記録を返さないプラグインは emits_kyou: false で明示する | Accepted |
| [0305](0305-plugin-background-builder-wal.md) | プラグインの重い構築は常駐ビルダー + WAL + バッチcommit | Accepted |
| [0306](0306-codex-thread-id-from-filename.md) | Codex ロールアウトログのスレッド識別子はファイル名の uuid、会話は event_msg レーンだけ | Accepted |
| [0307](0307-skip-plugin-discovery-when-only-idf-is-needed.md) | IDF のリポジトリしか要らない経路ではプラグインを探索しない | Accepted |
| [0308](0308-plugin-multiple-rep-names.md) | プラグイン1本が複数の rep 名を使える（get_rep_name の rep_names） | Accepted |
| [0309](0309-plugin-provides-git-commit-log.md) | zip の Git リポジトリは provides に git_commit_log を書いて native と同じ経路に載せる | Accepted |
| [0310](0310-chat-export-plugins-read-zip.md) | ChatGPT / Claude.ai の会話履歴はエクスポート ZIP のまま読み、展開済みの JSON は読まない | Accepted |
| [0311](0311-plugin-list-rep-names-are-always-the-query-values.md) | プラグイン一覧の rep_names は常に「query.reps に渡せる値」 | Accepted |
| [0312](0312-fitbit-one-data-source-per-day.md) | fitbit は同じ日に並ぶデータソースを合算せず、時計を優先して1系統だけ使う | Accepted |
| [0313](0313-plugin-logs-through-gkill-log.md) | プラグインのログは gkill_log の別名ファイル（logs/gkill_plugin_<name>*.log）へ出し、stderr には WARN / ERROR のプレフィックス行だけを残す | Accepted |
| [0314](0314-codex-conversation-from-item-completed.md) | Codex 0.151 以降の会話は item_completed から読み、返事は最終回答を本文にして経過をまとめる | Accepted |
| [0315](0315-chat-plugins-render-through-sdk-chatview.md) | AI チャット系プラグインの本文 HTML は SDK の chatview が1か所で描き、プラグインは共通モデルへ変換するだけにする | Accepted |
| [0316](0316-plugin-config-screens-render-through-sdk-configview.md) | 同梱プラグインの設定画面 HTML は SDK の configview が1か所で描き、プラグインは文言と統計を渡すだけにする | Accepted |
| [0317](0317-plugin-mixed-typed-kinds-and-playing-time.md) | 1本のプラグインが複数の型別の種類を返してよく、プラグインの TimeIs も playing_time で絞る | Accepted |
| [0318](0318-pass-find-query-to-plugins.md) | プラグインへ検索条件の全体（FindQuery）を find_query で渡し、旧来の欄も残す | Accepted |
| [0319](0319-plugin-sdk-fixes-android-local-timezone.md) | プラグイン SDK が Android で time.Local を端末のゾーンへ直す | Accepted |
| [0320](0320-antigravity-read-brain-transcript-and-id-from-uuid-dir.md) | Antigravity の会話は brain の transcript_full.jsonl から読み、会話IDは直近の UUID フォルダ名から採る | Accepted |
| [0321](0321-gemini-activity-from-my-activity.md) | Gemini の会話は Takeout の「マイ アクティビティ」から JSON だけを読み、エントリはロケール非依存に選ぶ | Accepted |
| [0322](0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md) | ヘルスコネクトの書き出しは、ZIP の中の SQLite を一時ファイルへ展開して読み、アプリの重なりは優先順位で時間区間ごとにまとめる | Accepted |
| [0323](0323-plugins-translate-by-config-language.md) | プラグインは config.json の language で7言語に訳し、記録の値も訳す | Accepted |
| [0324](0324-plugins-keep-source-logs-in-plugin-folder.md) | ログを読むプラグインは、取り込み元のログを自分のフォルダへコピーして残し、元が消えたらコピーを読む | Accepted |
| [0325](0325-plugins-keep-rows-of-unreachable-sources.md) | プラグインは、取り込み元が今は確かめられないとき、その取り込み元の行をキャッシュから消さない | Accepted |
| [0326](0326-twitter-likes-have-no-liked-time.md) | Twitter の「いいね」は投稿の日時に置き、デフォルトでは取り込まない | Accepted |
| [0327](0327-plugin-data-folder-per-user.md) | 同梱プラグインのデフォルトの取り込み元は、利用者ごとのデータのフォルダの下に置き、無ければ作る（データの入れ方はインストーラーの最後に出す） | Accepted |
| [0328](0328-plugin-attachments-over-stdio.md) | プラグインの写真・動画は、本文に埋め込まずに「添付」として渡す（iframe の外側の画面が取って中へ渡す。AI も見られる） | Accepted |
| [0329](0329-plugin-attachments-use-idf-thumbnails.md) | プラグインの大きな写真は、IDF と同じ処理で縮小して渡す（外部ツールが無いときの動きもそろえる） | Accepted |
| [0330](0330-plugins-rescan-sources-at-intervals.md) | プラグインは、検索のたびではなく、前の取り込みから10秒空けて元データを見に行く（設定を保存したときは待たない） | Accepted |
| [0331](0331-plugin-config-form-shows-source-dirs-as-written.md) | プラグインの設定画面には、取り込み元を書かれたまま出す（展開した場所は一覧に出す） | Accepted |
| [0401](0401-do-not-split-search-window-in-client.md) | クライアント側で検索を期間ごとに分けて複数回 get_kyous を呼び出さない | Accepted |
| [0402](0402-insert-registered-kyou-locally.md) | 記録の追加は列を再検索せず、その1件をクライアントで判定して差し込む | Accepted |
| [0403](0403-add-tag-before-registered-kyou.md) | タグ欄付きの追加/編集画面は add_tag が完了してから registered_kyou を emit する | Accepted |
| [0404](0404-add-unknown-tag-to-column-filter.md) | 利用者がその場で作ったタグだけを、開いている列の検索条件へ足す | Accepted |
| [0405](0405-column-identity-query-id.md) | 列の同一性は query_id、検索は世代番号で最後の1回だけ書き戻す | Accepted |
| [0406](0406-visualize-before-initial-search.md) | rykv/mi/dashboard は初期取得の完了を待たずに画面を可視化する | Accepted |
| [0407](0407-init-on-application-config-loaded.md) | 列ビューの初期化トリガはサイドバーの @inited ではなく ApplicationConfig.is_loaded | Accepted |
| [0408](0408-props-emit-only-no-pinia.md) | フロントエンドの状態管理は Props/Emit と GkillAPI シングルトンのみ | Accepted |
| [0409](0409-context-menu-position-by-vuetify.md) | コンテキストメニューの位置は手計算せず Vuetify の実測配置に任せる | Accepted |
| [0410](0410-bundle-multi-write-operations-in-tx.md) | 複数書き込みになる画面の操作は tx_id でまとめて commit_tx で確定する | Accepted |
| [0411](0411-error-feed-stays-until-closed.md) | エラー表示は1つのフィードに集約し、閉じるまで残す・コピーできる・どこでも処理されなかった例外も同じ場所へ出す | Accepted |
| [0412](0412-apply-only-touched-sections-in-find-query-settings-dialog.md) | 設定の「検索条件」ダイアログは、適用で触ったセクションだけを渡す（旧ダッシュボードダイアログが未設定を空の条件で上書きしていた） | Accepted |
| [0413](0413-rename-calendar-date-to-time.md) | 期間フィルタのフィールドは CalendarStartTime / CalendarEndTime へリネームする（`Date` という名前だったが中身は時刻） | Accepted |
| [0414](0414-period-filter-time-of-day-in-sidebar.md) | サイドバーの「期間」で開始時刻・終了時刻を指定する（通信の形式は変えず、丸めを UI の中だけで解く） | Accepted |
| [0415](0415-exported-view-is-a-separate-flag.md) | 出力モードは共有モードと別のフラグにし、通信は `gkill_fetch` の1点で止める（ビュー分岐は0418・0420で置換） | Superseded |
| [0416](0416-idf-text-body-is-baked-as-bytes.md) | 出力 HTML の IDF 本文はバイト列のまま埋め込み、文字コードの判定はクライアントの1実装に残す | Accepted |
| [0417](0417-exported-sidebar-narrows-only.md) | 出力 HTML のサイドバーは絞り込み専用にし、ワード検索の判定の4つ目の実装を作らない | Accepted |
| [0418](0418-split-rykv-views-by-mode.md) | rykv はモードごとにビューを分け、列の機構を共有の子へ置く（モードのフラグを0にする） | Accepted |
| [0419](0419-clear-date-time-fields-with-in-field-x.md) | 日付・時刻欄を空に戻す手段は欄の中の × ひとつにし、欄ごとに空にする | Accepted |
| [0420](0420-split-mi-views-by-mode.md) | mi もモードごとにビューを分け、列の機構を共有の子へ置く（モードのフラグを0にする） | Accepted |
| [0421](0421-exported-page-picks-view-by-screen-mark.md) | 出力 HTML は埋め込んだ画面種別でマウント先を選び、mi のサイドバーは絞れる節だけ残す | Accepted |
| [0422](0422-exported-html-keeps-only-what-was-chosen.md) | 出力 HTML の中にも閲覧者の手元にも、選んだもの以外を残さない — 地図のキーは保存せず、リポストは列の記録のぶんだけ、警告は埋め込まない | Accepted |
| [0423](0423-simple-record-view-is-a-separate-implementation.md) | 記録ビュー（simple_record_view）は列の機構を使わない別実装として足し、新しいアカウントのデフォルト画面にする | Accepted |
| [0424](0424-do-not-research-columns-on-added-kyou.md) | 記録を追加しても列を再検索しない — 差し込めないときは再読込を促す通知を出す | Accepted |
| [0425](0425-reconcile-saved-column-tags-with-snapshot.md) | 保存済みの列の条件へ、保存した後に増えたタグを足す — 保存時のタグ一覧を隣のキーに持つ | Accepted |
| [0426](0426-gps-heatmap-visits-and-records.md) | 地図のヒートマップはクライアントだけで数えて描く — 訪問は5分以上の滞在、記録は前後15分以内の位置、期間は検索条件 | Accepted |
| [0427](0427-expense-or-income-toggle.md) | 支出の画面では「支出 / 収入」を選び、金額の符号はその選択だけで決める。保存形式とメモ帳・MCP は変えない | Accepted |
| [0428](0428-single-click-opens-markdown-links.md) | 詳細画面の Markdown のリンクは1クリックで開き、一覧の行ではダブルクリックのままにする | Superseded |
| [0429](0429-confirm-before-closing-edited-dialog.md) | 追加・編集のダイアログは、入力した内容があるまま閉じるときに確認する。変わったかは入力欄の値で比べる | Accepted |
| [0430](0430-pwa-manifest-color-follows-theme-cookie.md) | PWA の manifest は URL を変えずに、テーマの Cookie に合った色の中身を返す | Accepted |
| [0431](0431-children-decide-to-keep-click-default.md) | 記録の中のクリックは、ブラウザの動作が要る子だけが「止めない」と決める | Accepted |
| [0432](0432-list-rows-open-their-own-record.md) | 一覧の行では、Markdown のリンクの上でダブルクリックしても、その行の記録を開く | Accepted |
| [0433](0433-route-and-visits-cover-all-positions-without-period.md) | 期間の指定が無いとき、地図の経路と訪問は位置情報の全期間を出し、経路の点はサーバで減らす | Accepted |
| [0434](0434-combine-conditions-in-sidebar.md) | 条件の組み合わせは、サイドバーに条件を1行ずつ並べ、選んだ条件だけを今の各節で編集する | Accepted |
| [0435](0435-restore-past-version-as-is.md) | 履歴の古い行から保存すると、内容も日時もそのバージョンに戻し、更新日時だけを今にする | Accepted |
| [0436](0436-narrow-map-positions-by-find-query.md) | 地図の経路と訪問は、時刻と座標で決まる検索条件でサーバが絞り、条件から外れた所で線を切る | Accepted |
| [0501](0501-save-marker-beforeinput-input-pair.md) | KFTL保存マーカーの判定は beforeinput→input の対で行う | Accepted |
| [0502](0502-kftl-errors-are-per-line.md) | メモ帳（KFTL）の失敗は行ごとに返し、入力ミスとサーバ障害を分ける | Accepted |
| [0503](0503-kftl-prefix-misuse-is-an-input-error.md) | 引数の無い／引数を同じ行に書いたメモ帳のプレフィックスは、ゼロ値を書かずに行別エラーにする | Accepted |
| [0504](0504-kftl-missing-configuration-is-an-input-error.md) | KFTL の実行フェーズの失敗も、設定不足なら行別の入力エラーにする | Accepted |
| [0505](0505-schedule-time-field-rejects-related-time-prefix.md) | Mi / MiReKyou の予定日時欄では関連時刻のプレフィックス「？」を入力エラーにする | Accepted |
| [0506](0506-kftl-repeat-block-expands-into-records.md) | メモ帳の繰り返し「？？」は実体のレコードへ展開し、複製は送信時にだけ作る | Accepted |
| [0507](0507-kftl-single-implementation-on-server.md) | メモ帳の解釈と書き込みはサーバの1実装に寄せ、Web は行ラベルだけを自分で計算して出す | Accepted |
| [0508](0508-kftl-blank-records-are-input-errors.md) | 保存マーカー行は値の行に数えず、内容の無い記録・付け先の無いメタ情報・読めない予定日時は書く前に行別エラーにする | Accepted |
| [0509](0509-kftl-timeis-end-targets-the-latest-running-record.md) | メモ帳の打刻終了は「開始時刻が最新の実行中1件」を終え、削除済みは候補にしない | Accepted |
| [0510](0510-kftl-idempotency-key-carries-fingerprint-and-result.md) | メモ帳の再送キーは本文のハッシュ値と結果を記録し、同じ本文なら元の結果を返し、別の本文は 409 で断る | Accepted |
| [0511](0511-mi-schedule-date-only-fills-time.md) | タスクの予定日時は日付だけでも保存でき、開始は 0:00、終了と期限は 23:59 にする（画面・メモ帳・時計・MCP） | Accepted |
| [0512](0512-kftl-reads-times-in-browser-time-zone.md) | メモ帳に書いた日時は、画面が送った時間帯で読む。送られなければサーバの時間帯 | Accepted |
| [0601](0601-mcp-request-context-immutable.md) | MCP HTTPモードのリクエストごとの情報は、変更できないオブジェクトにして引数で渡す | Accepted |
| [0602](0602-mcp-inline-plugin-content.md) | MCP のプラグイン本文は get_kyous へインライン埋め込みし、同一プラグインへ並列に投げない | Accepted |
| [0603](0603-mcp-cursor-pushes-period-end.md) | MCP のページングはカーソルを期間上限へ押し下げ、同一時刻のかたまりを割らない | Superseded |
| [0604](0604-mcp-composite-cursor-strict-limits.md) | MCPのページングは複合カーソル（時刻+ID）にし、Limit/MaxSizeMBを厳密な上限へ戻す | Accepted |
| [0605](0605-mcp-version-history-is-a-dedicated-tool.md) | 1件のバージョン履歴と削除の取り消しは専用ツールで返す（only_latest_data は開けない） | Accepted |
| [0606](0606-idf-file-reaches-ai-through-payload.md) | IDF ファイルの経路は優劣ではなく用途で分かれる — 到達できないツールは消し、画像を見せる base64 は残す | Accepted |
| [0607](0607-attached-data-reps-are-a-separate-list.md) | タグ・テキスト・通知・GPSログの格納先は別枠で返す — Reps へ混ぜない | Accepted |
| [0608](0608-plugin-role-is-emits-kyou-and-provides.md) | プラグインの役割は emits_kyou / provides をそのまま出して表す — capabilities 語彙を新設しない | Accepted |
| [0609](0609-stale-tool-schema-is-warned-only-when-proven.md) | 古いツールスキーマは「証明できるときだけ」警告する | Accepted |
| [0610](0610-mi-projection-depends-on-for-mi.md) | Mi が検索結果に出るときの data_type が for_mi で変わることは、1件にまとめる処理を外さずに警告と説明で知らせる | Accepted |
| [0611](0611-one-table-not-two-forms.md) | 同じ対応表を「表」と「直書き」の2形態で持たない | Accepted |
| [0612](0612-attached-data-follows-kyou-search-rules.md) | 付随データの「その瞬間に走っていたか」は Kyou 検索と同じ規則で判定する | Accepted |
| [0613](0613-add-and-update-share-one-field-table.md) | 追加と更新は1つのフィールド表から作る | Accepted |
| [0614](0614-filter-by-create-app-at-request-level.md) | 「どのアプリが書いたか」の絞り込みは FindQuery ではなく MCP リクエストに置く | Accepted |
| [0615](0615-write-user-comes-from-the-authenticated-session.md) | 書き込みに記録する user は、そのリクエストを認証したセッションから決める | Accepted |
| [0616](0616-update-rejects-an-empty-patch.md) | 更新は「変わる欄が1つも無い」なら書かずに断る | Accepted |
| [0617](0617-oauth-scope-is-one-value-per-server-kind.md) | OAuth の scope はサーバ種別ごとに1値 | Accepted |
| [0618](0618-urlog-outbound-fetch-is-default-on-with-opt-out.md) | urlog の外部への取得はデフォルトで行い、引数で項目別に抑止する | Accepted |
| [0619](0619-mcp-schema-revision-and-stale-tool-list.md) | ツール一覧がどの時点のものかは gkill_status の schema_revision で見せ、未知の引数名では再接続を案内し、tools/list のバイト量は上限を決めて固定する | Accepted |
| [0620](0620-advertised-schema-omits-deprecated-arguments.md) | 廃止済み引数は公開スキーマに載せず、受け付けと、古い一覧の検出だけ残す | Accepted |
| [0621](0621-cursor-pages-revalidate-mi-against-original-window.md) | カーソルで続きを読むページでは Mi の代表の行を元の期間で選び直す（押し下げで代表が変わり、返却済みの記録が再出現していた） | Accepted |
| [0622](0622-tool-descriptions-are-summaries-details-via-help-tool.md) | ツール説明は要約にとどめ、詳細は gkill_get_mcp_help で取り出す | Accepted |
| [0623](0623-data-types-expands-entity-names-to-projections.md) | data_types はエンティティ名を検索結果の data_type 名へ展開して受け付ける | Accepted |
| [0624](0624-mcp-max-size-is-enforced-after-plugin-inline.md) | max_size_mb はプラグイン本文を埋め込んだ後に Node が守り直す | Accepted |
| [0625](0625-mcp-map-filter-requires-all-three-values.md) | 地図条件は MCP 入口で3値を要求し、Go は欠けを警告する | Accepted |
| [0626](0626-mcp-kyou-history-pages-with-offset.md) | gkill_get_kyou_history は offset で続きを読む | Accepted |
| [0627](0627-mcp-for-mi-defaults-include-create-mi.md) | for_mi だけの検索は MCP の入口で include_create_mi を補う | Accepted |
| [0628](0628-mcp-update-rejects-a-no-op-patch-by-value.md) | 更新は現在値と同じ値だけのパッチも書かずに断る | Accepted |
| [0629](0629-mcp-trims-per-entry-overhead.md) | 応答に毎回付く余分なデータを削る（付随 ID はオプトイン・is_deleted は true のときだけ・重複欄を除く・設定ツリーを圧縮） | Accepted |
| [0630](0630-mcp-file-urls-are-opt-in-with-expiry.md) | 公開ファイルURLは include_file_urls で頼まれたときだけ発行し、期限を添える | Accepted |
| [0631](0631-mcp-lives-in-gkill-server.md) | MCP サーバは gkill_server のサブコマンドとして Go で手書きし、旧 Node 実装とはゴールデン（保存した期待値）でバイト単位まで一致させる | Accepted |
| [0632](0632-config-tree-descriptions-for-mcp.md) | 設定ツリーの全ノードに利用者が書く description を持たせ、MCP は fields:["descriptions"] の階層のない一覧で先に読ませる | Accepted |
| [0633](0633-oauth-redirect-uri-rejects-script-capable-schemes.md) | OAuth の redirect_uri は javascript: などの「移動でスクリプトが走る」scheme を登録でも認可でも拒む | Accepted |
| [0634](0634-per-user-skills-for-mcp.md) | 利用者ごとのスキル（SKILL.md と付属ファイル）を $GKILL_HOME/skills に置き、gkill_server が読み書きし、MCP と設定画面はその API を使う | Accepted |
| [0635](0635-mcp-upload-files.md) | MCP からのファイルのアップロードは画面の「ファイル」タブと同じ動きにし、file_path は stdio だけ受ける | Accepted |
| [0636](0636-cascade-delete-on-the-server.md) | 連鎖削除をサーバの1実装にし、MCP はデフォルトで連鎖させる。MCP にリポスト・タスク化・通知・ファイルの記録の作成と編集を足す | Accepted |
| [0637](0637-mcp-writes-always-record-device-mcp.md) | MCP の書き込みの端末欄は、経路によらず "mcp" にする | Accepted |
| [0638](0638-stdio-mcp-self-issues-a-session-for-passwordless-accounts.md) | stdio の MCP は、パスワードなしで入れる利用者のセッションを手元の configs に自分で書いて入る | Accepted |
| [0639](0639-expired-gkill-session-asks-oauth-client-to-reauthorize.md) | OAuth トークンが持つ gkill のセッションが切れたら、HTTP の MCP は 401 invalid_token で認可のやり直しを求める | Accepted |
| [0640](0640-serve-skills-over-mcp-skills-extension.md) | 利用者のスキルを MCP の Skills 拡張でも配り、そのために新しいバージョンのプロトコルを旧バージョンと同じエンドポイントで併存させる | Accepted |
| [0701](0701-argon2id-password-storage.md) | パスワードは Argon2id で保存し、通信で送る形式（password_sha256）は変えない | Accepted |
| [0702](0702-share-owner-from-session.md) | 共有情報の所有者はリクエスト本文ではなくセッションから決める | Accepted |
| [0703](0703-shared-file-authz-by-query.md) | 共有ページのファイル配信は共有クエリを再評価した許可パス集合にだけ許す | Accepted |
| [0704](0704-safefetch-for-user-urls.md) | 利用者入力URLと og:image の取得は必ず api/safefetch を通す | Accepted |
| [0705](0705-per-user-derived-cache-dir.md) | 派生キャッシュは利用者IDでディレクトリを分ける | Accepted |
| [0706](0706-http-status-from-error-code.md) | HTTP ステータスはエラーコードから一元表で決める | Accepted |
| [0707](0707-redact-environment-specific-strings.md) | 端末固有の文字列は応答に載せる直前に伏せ、プラグインの診断文はAIへ返さない | Accepted |
| [0708](0708-local-only-listen-by-default.md) | 待受のデフォルトはループバック限定 — LAN 公開は設定画面での明示操作にし、既存の設定は移行も拒否もしない | Accepted |
| [0709](0709-api-route-table-single-source.md) | HTTP API のルート表は Go 側の1つの表を基準にし、OpenAPI からの生成は採らない | Accepted |
| [0710](0710-error-kind-and-reason-on-the-wire.md) | `errors` / `messages` は成功時も `[]`、エラーには機械語の `error_kind` と `reason` を載せる | Accepted |
| [0711](0711-user-html-runs-scripts-in-opaque-origin.md) | 利用者の HTML ファイルは opaque origin のままスクリプトだけ許す — `allow-same-origin` は付けず、別ポート配信もダウンロード強制も採らない | Accepted |
| [0712](0712-export-delivery-is-base64-json.md) | 出力した HTML は JSON に載せて返し、ファイルそのものを body で返さない | Accepted |
| [0713](0713-sidecar-file-names-are-content-hashes.md) | 同名フォルダの中のファイル名は内容ハッシュにし、元のファイル名を使わない | Accepted |
| [0714](0714-plugin-config-is-admin-only.md) | プラグイン設定は管理者だけが開け、入口はアカウント管理画面の利用者の行 | Accepted |
| [0715](0715-passwordless-login-from-the-same-pc.md) | 同じ PC からのアクセスは、許可のフラグがあるアカウントに限りパスワードなしでログインできる（「同じ PC」は転送ヘッダ・Host・同一オリジンまで見る） | Accepted |
| [0716](0716-close-local-trust-gaps-and-user-controlled-destinations.md) | 「この PC の利用者」のフラグは転送ヘッダも見て付け、利用者が決められる送り先・URL・待受はデフォルトで制限する（「ローカルアクセスのみ許可」の判定と ffmpeg の入力は0717で置換） | Superseded |
| [0717](0717-local-only-rejects-relayed-requests-except-login.md) | 「ローカルアクセスのみ許可」も転送ヘッダを見て拒み、例外は HTTP の MCP のログインの中継だけにする | Accepted |
| [0718](0718-remember-session-lookups-until-auth-dbs-change.md) | 認証のセッションとアカウントの引き当ては、このプロセスの書き込みの世代と DB ファイルの状態が変わるまで覚えて使い回す（最長 30 秒）。設定 DB の接続は返却後も CPU 数まで残す | Accepted |
| [0719](0719-time-only-share-is-redacted-on-server.md) | 「タスク時間のみ」の共有は、画面で隠さずサーバでタスクの日時だけの応答を作る。題名とボード名は「予定あり」、済みかどうかは返さない | Accepted |
| [0720](0720-shared-locations-follow-record-period.md) | 共有と HTML 出力の位置情報は、期間の指定が無ければ渡す記録の期間（日単位）に絞る。HTML 出力では最初はオフ | Accepted |
| [0721](0721-list-cascade-targets-before-delete.md) | 削除の確認画面は、いっしょに消えるものを専用の読み取り API で調べて見せる。削除 API に「調べるだけ」の引数は足さない | Accepted |
| [0722](0722-upload-body-reads-past-32mb-only-after-login.md) | アップロードの本文は、32MB を超える分をログインを確かめてから読む。セッション ID は本文の先頭か MCP のヘッダから取る | Accepted |
| [0723](0723-password-length-cert-names-and-push-key.md) | 新しく決めるパスワードは 8 文字以上、自己署名の証明書は名前の制約付き、通知の登録は今の公開鍵だけ | Accepted |
| [0724](0724-share-target-saves-only-after-confirmation.md) | 共有の入口は、ページ遷移では保存せず、画面で確認してから保存する（ほかのサイトのフォームと見分けられないため） | Accepted |
| [0725](0725-renew-expired-first-registration-token-on-open.md) | 初回登録のリセットトークンが期限切れなら、同じ端末からトップを開いたときに出し直す | Accepted |
| [0726](0726-remember-local-only-setting-until-server-config-changes.md) | 「ローカルアクセスのみ許可」の値は、このプロセスの書き込みの世代と `server_config.db` の状態が変わるまで覚えて使い回す（最長 30 秒）。覚えるのは真偽値だけ | Accepted |
| [0727](0727-attached-timeis-only-what-the-page-shows.md) | 共有と HTML 出力に付ける打刻は、条件のタグに合い、一覧の記録と時刻が重なるものだけにする。検索条件のまま打刻を引くと、タグを見ないので、非表示の打刻の題名まで応答に入る | Accepted |
| [0728](0728-never-read-files-outside-the-rep-folder.md) | ファイルの記録の名前が rep のフォルダの外を指していたら、そのファイルを読まない。絶対パスは `idfContentPath` だけで組み立て、外を指すなら空にする。空の記録は本文なしとして扱い、全体をエラーにしない | Accepted |
| [0801](0801-perf-judge-by-allocs-not-ns-op.md) | 性能判断は ns/op ではなく allocs/op・B/op・EXPLAIN QUERY PLAN で行う | Accepted |
| [0802](0802-freeze-plaing-spelling.md) | 綴りは「保存データに含まれるか」で決める — plaing は直さず、agregate はリネームして読み込み互換を残す | Superseded |
| [0803](0803-verify-docs-checks-filenames.md) | 資料は件数だけでなく「資料に載っているファイル名の実在」も自動チェックする | Accepted |
| [0804](0804-split-claude-md-into-skills.md) | AI向け規約は AGENTS.md（共通の部分）と規約スキルへ分割し、最初に読む資料が大きくなりすぎるのを自動チェックで防ぐ | Accepted |
| [0805](0805-adr-numbering-by-subsystem-hundreds.md) | ADR の番号はサブシステムごとに100番ずつ割り当て、空きの残りを自動チェックする | Accepted |
| [0806](0806-fix-spellings-instead-of-freezing.md) | 綴りは直す — 互換を残さず、旧綴りのデータは一度だけの変換で直す | Accepted |
| [0807](0807-stop-real-data-values-at-write-and-commit.md) | 実データ由来の値は、書く瞬間とコミットの瞬間に「形」で止める | Accepted |
| [0808](0808-export-names-drop-rykv.md) | 「HTML で出力」の名前から rykv を外す —— 互換は残さない | Accepted |

### 0900番台 ビルド・テスト・CI

| 番号 | 決定 | Status |
|---|---|---|
| [0901](0901-release-requires-tested-attestation.md) | リリースはテスト済み attestation と CI / Nightly の成功を自動チェックで必須にする（人の記憶に頼らない） | Accepted |
| [0902](0902-npm-audit-allowlist-for-unfixed-dev-dependencies.md) | Nightly の npm audit は、修正版の無い開発用依存の advisory だけを、ID を指定した例外リストで条件付きに通す | Accepted |
| [0903](0903-export-shell-is-a-second-vite-build.md) | 「HTML で出力」の外枠の HTML は2つ目の Vite ビルドにし、1つのファイルだけで表示できることを自動チェックする | Accepted |
| [0904](0904-release-builds-plugins-and-installer.md) | リリースはプラグインとインストーラーも、テスト済みゲートの中で同じ tree からビルドする | Accepted |
| [0905](0905-web-assets-lazy-pages-and-cache-headers.md) | 画面は開いたときに読み込み、mermaid だけが使うチャンクは precache から外し、embed のファイルにはキャッシュ用のヘッダと圧縮を付ける | Accepted |
| [0906](0906-build-amd64-with-goamd64-v3.md) | amd64 の配布物とテスト用の exe は GOAMD64=v3 でビルドする | Accepted |
| [0907](0907-setup-command-installs-everything.md) | 開発ツールの導入コマンドは、引数なしでリリース用まで全部入れる。今ある node_modules は変えない | Accepted |

### 1000番台 運用CLI・配布

| 番号 | 決定 | Status |
|---|---|---|
| [1001](1001-log-level-by-severity.md) | ログレベルは事象の重さで決める。デフォルトでエラーだけは必ず残す | Accepted |
| [1002](1002-add-tag-rules-are-find-queries.md) | add_tag のルールは検索条件 JSON そのもの。プレフィックスは画面の「記録種別」で表し、曖昧な指定はサーバに接続する前にエラーにする | Accepted |
| [1003](1003-generate-plugin-cache-runs-plugin-standalone.md) | generate_plugin_cache はプラグインを単独モードで直接起動して同期構築する。稼働中サーバにも stdio プロトコルにも足さない | Accepted |
| [1004](1004-windows-installer-is-inno-setup-over-subcommands.md) | Windows インストーラーは Inno Setup の画面だけを持ち、処理は gkill_server のサブコマンドに置く（利用者単位・ログオン時タスク） | Accepted |
| [1005](1005-installer-registers-gkill-to-ai-clients.md) | AI アプリへの MCP 登録は gkill_server ai_clients が行い、gkill が書いたままの項目だけを外す（インストーラーの「AI 連携」ページ） | Accepted |
| [1006](1006-install-tools-puts-ffmpeg-under-gkill-home.md) | ffmpeg は install_tools が配布元から取って $GKILL_HOME/tools に置き、gkill は使うたびに探す（同梱しない・再起動が要らない・ffmpeg が無い間の失敗を示すファイルは入れたら無効・意味検索のモデルも同じ仕組みで入れる） | Accepted |
| [1007](1007-daily-task-prepares-semantic-cache.md) | 意味検索用のデータは、別の毎日のタスクが起動用 exe ごしに作り、止める・消すは自動起動のタスクと一緒に行う（午前3時・電池では動かさない・失敗してもウィンドウを出さない） | Accepted |
| [1008](1008-remove-desktop-app-gkill-exe.md) | デスクトップアプリ版（gkill.exe）を廃止し、Windows はインストーラーと gkill_server だけにする（移る人への案内はマニュアルと README） | Accepted |
| [1009](1009-install-tools-all-installs-everything.md) | install_tools all は gkill が使うものを全部入れ、その環境で入れられないものだけを飛ばす（vips を対象に加える・消すときも同じ一覧・llama-server は CPU 版のまま） | Accepted |
| [1101](1101-wear-mood-goes-through-kftl-text.md) | ウォッチの気分記録は専用メッセージパスを足さず、KFTL テキストを既存の送信経路で送る | Accepted |
| [1102](1102-wear-ui-strings-in-android-resources-with-ja-default.md) | Wear OS の UI 文字列は Android リソースの7言語セット（デフォルト ja）で持ち、時計へ渡すエラー文言はスマホ側で訳す | Accepted |
| [1103](1103-wear-app-chips-match-tile.md) | ウォッチアプリのチップはタイルと同じ見た目にし、確認画面は ScalingLazyColumn で収める | Accepted |
| [1104](1104-android-server-follows-server-config.md) | Android 同梱サーバの待受・TLS・画面のアドレスは上書きせず ServerConfig に従わせる | Accepted |
| [1105](1105-android-home-back-to-sdcard-and-gate-on-storage-access.md) | Android の $GKILL_HOME を /sdcard/gkill に戻し、共有ストレージの権限が許可されるまでサーバを起動しない | Accepted |
| [1106](1106-android-password-setup-dialog-from-server-output.md) | Android は同梱サーバの標準出力からパスワードが未設定の利用者を読み取り、決め直す画面をアプリが開く | Accepted |

## 旧→新 対応表

2026-08-30 の全面的な番号の付け直し（[ADR-0805](0805-adr-numbering-by-subsystem-hundreds.md)）の前後の対応。
過去のコミットメッセージ・レビュー記録・外部のメモが旧番号で書かれているので、ここから引き直す。
slug は変えていないので、新番号から現物へは上の索引でたどれる。

- **0100番台 検索とフィルタの動作** — 0001→0101, 0002→0102, 0003→0103, 0004→0104, 0005→0105, 0006→0106, 0007→0107, 0009→0108, 0070→0109, 0071→0110, 0072→0111, 0073→0112
- **0200番台 DAO・キャッシュ・並行処理** — 0010→0201, 0011→0202, 0012→0203, 0013→0204, 0014→0205, 0015→0206, 0016→0207, 0017→0208, 0018→0209, 0019→0210, 0100→0211, 0101→0212, 0102→0213, 0104→0214
- **0300番台 プラグイン** — 0020→0301, 0021→0302, 0022→0303, 0023→0304, 0024→0305, 0025→0306, 0103→0307
- **0400番台 クライアント** — 0030→0401, 0031→0402, 0032→0403, 0033→0404, 0034→0405, 0035→0406, 0036→0407, 0038→0408, 0039→0409
- **0500番台 メモ帳（KFTL）** — 0037→0501, 0080→0502, 0081→0503, 0082→0504
- **0600番台 MCP** — 0050→0601, 0051→0602, 0052→0603, 0053→0604, 0054→0605, 0055→0606, 0056→0607, 0057→0608, 0058→0609, 0059→0610, 0063→0611, 0064→0612, 0065→0613, 0074→0614, 0090→0615, 0091→0616
- **0700番台 セキュリティ・HTTP の仕様** — 0040→0701, 0041→0702, 0042→0703, 0043→0704, 0044→0705, 0045→0706, 0046→0707
- **0800番台 開発規約と資料** — 0008→0801, 0060→0802, 0061→0803, 0062→0804

このうち7本は、番号だけでなく**属する番号の範囲そのものが変わっている**。
当時その範囲が満杯で、空いている別の範囲へ置かれていたぶんである。

| 旧 | 新 | 旧の範囲 | 新の範囲 |
|---|---|---|---|
| 0008 | 0801 | 検索とフィルタの動作 | 開発規約と資料 |
| 0037 | 0501 | クライアント | メモ帳（KFTL） |
| 0063 | 0611 | 開発規約と資料 | MCP |
| 0064 | 0612 | 開発規約と資料 | MCP |
| 0065 | 0613 | 開発規約と資料 | MCP |
| 0074 | 0614 | 検索とフィルタの動作 | MCP |
| 0103 | 0307 | DAO・キャッシュ | プラグイン |

あわせて範囲の名前も2つ広げた。`0206`（threads.Go の入れ子禁止）を含む範囲を
「DAO・キャッシュ・SQLite」から「DAO・キャッシュ・並行処理」へ、`0706`（HTTP ステータスの一元表）を
含む範囲を「セキュリティ」から「セキュリティ・HTTP の仕様」へ。番号は動かしていない。
