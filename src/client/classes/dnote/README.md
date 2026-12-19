# dnote - Dynamic Note システム

## 概要

DNote（Dynamic Note）は、Kyou データの動的集計・フィルタリング・グルーピング・可視化を行うシステム。
Predicate パターン（AND/OR/NOT 論理演算）でデータを絞り込み、
KeyGetter でグルーピングし、AggregateTarget で集計値を算出する。

## ディレクトリ構造

```
dnote/
├── (ルートファイル 22個)         # コア型定義 + トレンド／相関集計
├── dnote-aggregate-target/      # 集計対象（22ファイル）
├── dnote-correlation/          # 相関グラフの統計計算（1ファイル）
├── dnote-filter/               # フィルタ（2ファイル）
├── dnote-key-getter/           # グルーピングキー（9ファイル）
├── dnote-predicate/            # 検索条件述語（33ファイル）
│   └── target-kyou-predicate/  # 対象 Kyou 述語（5ファイル）
├── dnote-trend/                # トレンドグラフ型定義（4ファイル）
├── pulldown-menu/              # UI プルダウンメニュー（10ファイル）
└── serialize/                  # シリアライズ辞書（5ファイル）
```

## 設計思想

### 3つの柱

```
1. Predicate（フィルタリング）
   → どのデータを対象とするか
   → AND / OR / NOT の論理演算で組み合わせ可能

2. KeyGetter（グルーピング）
   → データをどの基準でグループ分けするか
   → 日付、曜日、週、月、タグ、データ型、タイトル等

3. AggregateTarget（集計）
   → グループごとにどの値を集計するか
   → 平均、合計、最大、最小、カウント
```

### データフロー

```
全 Kyou データ
  ↓  Predicate (フィルタリング)
対象データ
  ↓  KeyGetter (グルーピング)
グループ別データ
  ↓  AggregateTarget (集計)
集計結果
  ↓  Filter (Top/Bottom)
最終結果
```

## ルートファイル（22ファイル）

| ファイル | 役割 |
|---------|------|
| `dnote-aggregator.ts` | DNote 集計メインロジック |
| `dnote-aggregate-target.ts` | 集計対象の基底インタフェース |
| `dnote-item.ts` | DNote アイテム（集計結果の1行） |
| `dnote-key-getter.ts` | キー取得の基底インタフェース |
| `dnote-kyou-filter.ts` | Kyou フィルタの基底インタフェース |
| `dnote-list-aggregator.ts` | リスト集計ロジック |
| `dnote-list-sort.ts` | 集計リストの並べ替え（集計値 / 集計キー × 降順 / 昇順。「集計リストの並べ替え」節） |
| `dnote-matcher.ts` | データマッチングロジック |
| `dnote-predicate.ts` | 述語の基底インタフェース |
| `dnote-select-item.ts` | 選択アイテム |
| `kyou-loader.ts` | Kyou データローダー |
| `predicate-card.ts` | 述語カード（UI 表示用） |
| `predicate-group-type.ts` | 述語グループ型（AND/OR） |
| `predicate-group.ts` | 述語グループ |
| `predicate.ts` | 述語の基底型 |
| `related-kyou-query.ts` | 関連 Kyou クエリ |
| `related-time-match-type.ts` | 関連時刻マッチ型 |
| `aggregate-grouping-list-result-record.ts` | グルーピング集計結果レコード |
| `dnote-trend-aggregator.ts` | トレンドグラフの時系列バケット集計（詳細は「トレンドグラフ」節） |
| `dnote-correlation.ts` | 相関グラフの設定・結果・シリアライズ型 |
| `dnote-correlation-aggregator.ts` | 指標系列の対応付け（統計計算は `dnote-correlation/` に委譲） |
| `predicate-struct-json.ts` | 条件エディタの構造（メソッドを持たないオブジェクト） ⇔ DnotePredicate の JSON の相互変換（トレンド／相関の両編集画面が使う） |

## `dnote-aggregate-target/`（22ファイル）— 集計対象

グループごとの集計値を算出するクラス群。

### 平均（Average）

| ファイル | 集計対象 |
|---------|---------|
| `aggregate-average-kc-num-value.ts` | KC 数値の平均 |
| `aggregate-average-lantana-mood.ts` | Lantana 気分値の平均 |
| `aggregate-average-nlog-amount.ts` | Nlog 金額の平均 |
| `aggregate-average-timeis-time.ts` | TimeIs 経過時間の平均 |
| `aggregate-average-timeis-start-time.ts` | TimeIs 開始時刻の平均 |
| `aggregate-average-timeis-end-time.ts` | TimeIs 終了時刻の平均 |
| `aggregate-average-git-commit-log-code-addition-count.ts` | Git コミット追加行数の平均 |
| `aggregate-average-git-commit-log-code-deletion-count.ts` | Git コミット削除行数の平均 |
| `aggregate-average-git-commit-log-code-count.ts` | Git コミット差分行数の平均 |

### 合計（Sum）

| ファイル | 集計対象 |
|---------|---------|
| `aggregate-sum-kc-num-value.ts` | KC 数値の合計 |
| `aggregate-sum-lantana-mood.ts` | Lantana 気分値の合計 |
| `aggregate-sum-nlog-amount.ts` | Nlog 金額の合計 |
| `aggregate-sum-timeis-time.ts` | TimeIs 経過時間の合計 |
| `aggregate-sum-git-commit-log-code-addition-count.ts` | Git コミット追加行数の合計 |
| `aggregate-sum-git-commit-log-code-deletion-count.ts` | Git コミット削除行数の合計 |
| `aggregate-sum-git-commit-log-code-count.ts` | Git コミット差分行数の合計 |

### 最大/最小/カウント

| ファイル | 集計対象 |
|---------|---------|
| `aggregate-max-kc-num-value.ts` | KC 数値の最大 |
| `aggregate-min-kc-num-value.ts` | KC 数値の最小 |
| `aggregate-count-kyou.ts` | Kyou の件数カウント |

### ユーティリティ

| ファイル | 説明 |
|---------|------|
| `average-info.ts` | 平均値計算の補助情報 |
| `time-of-day-average-info.ts` | 時刻（TimeIs 開始/終了時刻）の平均計算の補助情報 |
| `format-aggregated-number.ts` | 集計結果の数値を表示用文字列にする（小数2桁に丸める） |

## `dnote-filter/`（2ファイル）— データフィルタ

集計結果の上位/下位を絞り込むフィルタ。

| ファイル | 説明 |
|---------|------|
| `filter-top-kyous.ts` | 上位 N 件を取得 |
| `filter-bottom-kyous.ts` | 下位 N 件を取得 |

## `dnote-key-getter/`（9ファイル）— グルーピングキー

データをグループ分けする基準を定義。

| ファイル | グルーピング基準 |
|---------|----------------|
| `related-date-getter.ts` | 関連日付 |
| `related-week-getter.ts` | 関連週 |
| `related-week-day-getter.ts` | 関連曜日 |
| `related-month-getter.ts` | 関連月 |
| `tag-getter.ts` | タグ名 |
| `data-type-getter.ts` | データ型 |
| `title-getter.ts` | タイトル |
| `lantana-mood-getter.ts` | Lantana 気分値 |
| `nlog-shop-name-getter.ts` | Nlog 店名 |

## `dnote-predicate/`（31ファイル）— 検索条件述語

AND / OR / NOT の論理演算で組み合わせ可能な述語群（33 .ts ファイル + 1 サブディレクトリ）。

### 論理演算子

| ファイル | 説明 |
|---------|------|
| `and-predicate.ts` | AND 結合 |
| `or-predicate.ts` | OR 結合 |
| `not-predicate.ts` | NOT 否定 |

### データ型フィルタ

| ファイル | 条件 |
|---------|------|
| `data-type-prefix-predicate.ts` | データ型プレフィックス一致 |

### Kmemo 述語

| ファイル | 条件 |
|---------|------|
| `kmemo-content-contains-predicate.ts` | 内容に文字列を含む |
| `kmemo-content-equal-predicate.ts` | 内容が一致 |

### KC 述語

| ファイル | 条件 |
|---------|------|
| `kc-title-contains-predicate.ts` | タイトルに文字列を含む |
| `kc-title-equal-predicate.ts` | タイトルが一致 |

### Lantana 述語

| ファイル | 条件 |
|---------|------|
| `lantana-mood-greater-than-predicate.ts` | 気分値が指定値より大きい |
| `lantana-mood-less-than-predicate.ts` | 気分値が指定値より小さい |
| `lantana-mood-equal-predicate.ts` | 気分値が一致 |

### Mi 述語

| ファイル | 条件 |
|---------|------|
| `mi-title-contains-predicate.ts` | タイトルに文字列を含む |
| `mi-title-equal-predicate.ts` | タイトルが一致 |

### Nlog 述語

| ファイル | 条件 |
|---------|------|
| `nlog-amount-greater-than-predicate.ts` | 金額が指定値より大きい |
| `nlog-amount-less-than-predicate.ts` | 金額が指定値より小さい |
| `nlog-shop-contains-predicate.ts` | 店名に文字列を含む |
| `nlog-shop-equal-predicate.ts` | 店名が一致 |
| `nlog-title-contains-predicate.ts` | タイトルに文字列を含む |
| `nlog-title-equal-predicate.ts` | タイトルが一致 |

### TimeIs 述語

| ファイル | 条件 |
|---------|------|
| `timeis-title-contains-predicate.ts` | タイトルに文字列を含む |
| `timeis-title-equal-predicate.ts` | タイトルが一致 |

### Text 述語

| ファイル | 条件 |
|---------|------|

### Git Commit Log 述語

| ファイル | 条件 |
|---------|------|
| `git-commit-log-code-addition-greater-than-predicate.ts` | 追加行数が指定値より大きい |
| `git-commit-log-code-addition-less-than-predicate.ts` | 追加行数が指定値より小さい |
| `git-commit-log-code-deletion-greater-than-predicate.ts` | 削除行数が指定値より大きい |
| `git-commit-log-code-deletion-less-than-predicate.ts` | 削除行数が指定値より小さい |
| `git-commit-log-code-greater-than-predicate.ts` | 差分行数が指定値より大きい |
| `git-commit-log-code-less-than-predicate.ts` | 差分行数が指定値より小さい |

### 関連時刻述語

| ファイル | 条件 |
|---------|------|
| `related-time-after-predicate.ts` | 関連時刻が指定時刻より後 |
| `related-time-before-predicate.ts` | 関連時刻が指定時刻より前 |
| `related-time-week-predicate.ts` | 関連時刻の曜日一致 |

### タグ述語

| ファイル | 条件 |
|---------|------|
| `tag-equal-predicate.ts` | タグが一致 |

### 対象 Kyou 述語（`target-kyou-predicate/` 5ファイル）

| ファイル | 条件 |
|---------|------|
| `equal-id-target-kyou-predicate.ts` | ID一致 |
| `equal-rep-data-type-target-kyou-predicate.ts` | リポジトリデータ型一致 |
| `equal-tags-and-target-kyou-predicate.ts` | タグがすべて対象と等しい |
| `equal-tags-or-target-kyou-predicate.ts` | タグが一部対象と等しい |
| `equal-title-target-kyou-predicate.ts` | タイトル一致 |

## `pulldown-menu/`（10ファイル）— UI プルダウンメニュー

DNote 設定 UI 用のプルダウンメニューアイテム定義。

| ファイル | 説明 |
|---------|------|
| `aggregate-target-menu-items.ts` | 集計対象の選択肢 |
| `kyou-getter-menu-items.ts` | Kyou 取得方法の選択肢 |
| `predicate-menu-items.ts` | 述語の選択肢 |
| `rep-type-menu-items.ts` | リポジトリ型の選択肢 |
| `trend-granularity-menu-items.ts` | トレンドグラフ集計粒度（日/週/月）の選択肢。相関グラフも同じものを使う |
| `trend-chart-type-menu-items.ts` | トレンドグラフ種別（折れ線/棒）の選択肢 |
| `correlation-method-menu-items.ts` | 相関の手法（Pearson/Spearman）の選択肢 |
| `timeis-span-policy-menu-items.ts` | 相関グラフの指標ごとの「日をまたぐ打刻の計上先」（分割/開始/終了）の選択肢 |
| `list-sort-target-menu-items.ts` | 集計リストの並べ替えの基準（集計値/集計キー）の選択肢 |
| `list-sort-order-menu-items.ts` | 集計リストの並び順（降順/昇順）の選択肢 |

## `serialize/`（5ファイル）— シリアライズ辞書

DNote 設定の JSON シリアライズ/デシリアライズ用辞書。

| ファイル | 説明 |
|---------|------|
| `dnote-aggregate-target-dictionary.ts` | 集計対象の型辞書 |
| `dnote-key-getter-dictionary.ts` | キー取得の型辞書 |
| `dnote-kyou-filter-dictionary.ts` | フィルタの型辞書 |
| `dnote-predicate-dictionary.ts` | 述語の型辞書 |
| `register-dictionary.ts` | 辞書登録ユーティリティ |

### 型判別文字列は保存されるデータ

集計対象の型判別文字列（`{ "type": "AggregateCountKyou" }` など19種）は
**ユーザの集計定義として保存される**（`user_config` の `APPLICATION_CONFIG` /
`KEY='DNOTE_JSON_DATA'` に JSON で入り、`/api/get_application_config` と
`/api/update_application_config` で送受信する）。

辞書に無い `type` を読むと `build_dnote_aggregate_target_from_json` が
`Unknown aggregate type` を投げ、`use-dnote-view.ts` の `from_json()` は
これを捕捉しないため **Dnote 画面全体が描画不能になる**。
したがって型判別文字列のリネームは、辞書のキーを差し替えるだけでは済まず、
保存済みデータ（サンプルデータ `resources/gkill_sample_data/configs/user_config.db` を含む）の
移行が必須。かつての `Agregate*` → `Aggregate*` のリネームは移行済み。

かつて `TextContentContainsPredicate` → `KmemoContentContainsPredicate` の旧名エイリアスを
述語辞書へ登録して互換を取っていたが、使っている保存データが0件だったので削除した
（互換を残さず、旧綴りのデータは一度きりの変換で直す方針。[ADR-0806](../../../../documents/adr/0806-fix-spellings-instead-of-freezing.md)）。

## 集計リストの並べ替え（`dnote-list-sort.ts`）

集計リスト（`DnoteListQuery`）は2つの欄で並びを決める。どちらも JSON にキーが無い・未定義の値ならデフォルトとして扱う
（並べ替えを足す前に保存した定義は、以前と同じ「集計値の降順」で読める）。

| キー | デフォルト | 値 |
|---|---|---|
| `sort_target` | `"value"` | `value` = 集計値、`key` = 集計キー（グループの見出し） |
| `sort_order` | `"desc"` | `desc` = 降順、`asc` = 昇順 |

- 集計値は `dnote-trend/aggregated-value-to-number.ts` で数値にそろえ、**絶対値**で比べる（支出の負の金額が「金額の大きい順」に並ぶように）。
  以前は平均（`AverageInfo`）を引き算して NaN になり、平均のリストだけ並びが不定だった
- 集計キーは数字の大小込みの文字列順（`Intl.Collator` の `numeric`）。気分の `10` が `9` の後に、日付・週・月の見出しが時系列に並ぶ。
  文字列の順が意味の順と違うキー（曜日名）は、`DnoteKeyGetter.key_sort_value` を持たせて序数で並べる（曜日は月曜始まり）
- 同じ集計値どうしはキーの昇順で並べ、読み込みのたびに順番が揺れないようにする
- 並べ替えは `result_to_string` の前に行う（文字列にした後では平均も時間も比べられない）

`__tests__/unit/dnote/dnote-list-sort.test.ts` が4通りの並びと、平均・気分・曜日、旧 JSON のデフォルト、保存と読み戻しを確かめている。

## トレンドグラフ（`dnote-trend/` + `dnote-trend-aggregator.ts`）

集計項目・集計リストに続く第3の DNote エンティティ。既存 DNote と同じく**親から渡された kyous**を対象に、
Predicate と AggregateTarget を流用して `related_time` を日/週/月単位のバケットに区切って時系列集計する。
結果は VSparkline で描画される（ビュー幅いっぱいで縦積み）。
バケット期間はクエリの calendar 範囲から、範囲がない場合は kyous の related_time の min/max から導出する。

| ファイル | 説明 |
|---------|------|
| `dnote-trend-aggregator.ts` | 時系列バケット集計ロジック（ゼロ埋め・昇順保証。400バケット上限、超過時は新しい側優先） |
| `dnote-trend/dnote-trend-types.ts` | 粒度（day/week/month）とグラフ種別（line/bar）の型 |
| `dnote-trend/dnote-trend-point.ts` | バケット1点分の集計結果 |
| `dnote-trend/aggregated-value-to-number.ts` | 累積値（number / AverageInfo）の数値化 |
| `dnote-trend/time-of-day-deviation.ts` | 時刻平均（開始時刻・終了時刻）を系列全体の平均時刻からのずれ（−12h〜+12h）に直す純関数。0 時からのミリ秒のままだと 23:30 と 00:30 が両端に割れて折れ線が急に上下し相関も正しく出ないので、集計の最後にバケット全体を見て一括で直す。表示文字列は時刻のまま |

定義は `dnote_json_data` の各定義オブジェクト内 `dnote_trend_graph_view_data` に保存される（キー欠落時は空扱い＝後方互換）。

## 相関グラフ（`dnote-correlation.ts` + `dnote-correlation-aggregator.ts` + `dnote-correlation/`）

第4の DNote エンティティ。2～10個のPredicate＋AggregateTargetを既存のトレンド集計へ渡し、同じ粒度の系列を作って相関行列と散布図を表示する。正のlagは行系列より列系列が後の期間になる方向付き比較で、片方に観測がないバケットはペアごとに除外する。

PearsonとSpearmanに対応し、係数、比較期間数、p値、Fisher変換による95%信頼区間を計算する。Spearmanのp値と信頼区間は解析的近似であり、因果関係の判定には使わない。定義は `dnote_correlation_graph_view_data` に保存し、キー欠落時は空配列として読む。

| ファイル | 役割 |
|---------|------|
| `dnote-correlation.ts` | 設定・結果の型とJSON との相互変換（`parse` / `serialize` / `clone`） |
| `dnote-correlation-aggregator.ts` | 指標ごとの時系列集計とバケット対応付け（`build_correlation_cell`） |
| `dnote-correlation/correlation-statistics.ts` | 相関係数・p値・信頼区間の純粋関数。Kyou にも Vue にも依存しない |

ヒートマップのトラック幅は `src/client/classes/dnote-correlation-matrix-layout.ts`（dnote/ の外）に
定数として置いてある。グリッドの `gap` とセルの `padding` / `border` が同じ計算に乗っているので、
どれかを変えるときは定数側のコメントと `dnote-correlation-graph-view.vue` の CSS を必ず同時に直すこと。
`__tests__/unit/classes/dnote-correlation-matrix-layout.test.ts` が
「7指標が400px列に収まる」ことと CSS の実値を自動チェックしている。

統計関数を別ファイルに分けてあるのは、`dnote-trend/aggregated-value-to-number.ts` と同じ理由で、
Kyou の絡まない計算だけを単体で読めて単体で試せるようにするため。
外部の統計ライブラリは使っておらず、log Γ のLanczos近似と正則化不完全ベータ関数を自前で持つ。

### 指標ごとのオプション（2026-09 追加）

`DnoteCorrelationMetric` は条件・集計対象に加えて2つのオプションを持つ。どちらも JSON にキーが無ければデフォルトとして扱う。

| キー | デフォルト | 意味 |
|---|---|---|
| `missing_as_zero` | `false` | 記録が無いバケットを「0 の観測」として相関へ含める。デフォルトではペアごとに除外されるため、購入や打刻のような疎なイベントは「あった日どうし」しか比べられず、「無かった日」との対比が消える（実データでは、疎なイベントと翌日の指標の相関が、除外と 0 埋めで倍近く変わる）。件数・合計の集計対象でだけ有効で（`is_zero_based_aggregate_type`）、平均・時刻では保存時に外す。今日より後のバケットは 0 にしない（未来の日が両側とも 0 の観測になって相関を薄める） |
| `timeis_span_policy` | `"split"` | 日をまたぐ TimeIs の計上先。`split` は 0:00 で区切って両側へ（トレンドグラフと同じ）。`start` / `end` は分割せず開始した／終了した側のバケットへ丸ごと入れ、経過時間もバケット境界で切り詰めない。睡眠を「起床した朝の指標」と比べるときは `end` にする（実データでは、split だと相関がほぼ消え、end にすると出てくる） |

**TimeIs の分割について**: トレンドグラフと `split` の相関指標では、複数バケットをまたぐ TimeIs は期間が重なる全バケットへ振り分けられ、
各バケット内の経過時間はバケット境界（0:00）で切り詰められる。`dnote-trend-aggregator.ts` の TimeIs 分岐がその実装で、
`trend-aggregator.test.ts` の「0:00区切り」が守る。

## 開発ガイドライン

### 新しい集計対象を追加する場合

1. `dnote-aggregate-target/` に `aggregate-xxx-yyy.ts` を作成
2. `dnote-aggregate-target.ts` の基底インタフェースを実装
3. `pulldown-menu/aggregate-target-menu-items.ts` に選択肢を追加
4. `serialize/dnote-aggregate-target-dictionary.ts` に型を登録

### 新しい述語を追加する場合

1. `dnote-predicate/` に `xxx-predicate.ts` を作成
2. `dnote-predicate.ts` の基底インタフェースを実装
3. `pulldown-menu/predicate-menu-items.ts` に選択肢を追加
4. `serialize/dnote-predicate-dictionary.ts` に型を登録
