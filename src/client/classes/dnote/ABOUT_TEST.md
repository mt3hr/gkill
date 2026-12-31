# dnote テスト仕様

## 概要

Dynamic Note (D-note) モジュールのテスト。Kyou データに対する集計・フィルタリング・シリアライゼーション機能を検証する。

## テストフレームワーク

Vitest

## テストファイル一覧

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/dnote/predicates.test.ts` | フィルタ述語関数（36種すべて） |
| `src/client/__tests__/unit/dnote/key-getters.test.ts` | 9種のキー取得関数 |
| `src/client/__tests__/unit/dnote/aggregate-targets.test.ts` | 集計ターゲット（実装は19種） |
| `src/client/__tests__/unit/dnote/aggregators.test.ts` | DnoteAgregator / DnoteListAggregator |
| `src/client/__tests__/unit/dnote/dnote-definition-defaults.test.ts` | 集計の定義のデフォルト値と空の判定。定義の無い利用者に古い形のデフォルト値を入れないこと（「デフォルト」のタブが2つ並んだ）、保存済みの古い形も1つの空の定義として読むこと、足した定義の名前が残っている定義と重ならないこと、空のときの案内を出す判定 |
| `src/client/__tests__/unit/dnote/dnote-list-sort.test.ts` | 集計リストの並べ替え（`dnote-list-sort.ts`）。集計値／集計キー × 降順／昇順の4通り、デフォルト（欄の無い旧 JSON）は集計値の降順、平均（`AverageInfo`）でも NaN にならず並ぶこと、気分の `10` が `9` の後・曜日は月曜始まりの序数、同じ値はキーの昇順、未定義の値はデフォルトとして扱うこと、`DNOTE_JSON_DATA` の読み込みと「適用」で保存して読み戻すこと |
| `src/client/__tests__/unit/dnote/serialization.test.ts` | 辞書データのシリアライゼーション |
| `src/client/__tests__/unit/dnote/trend-aggregator.test.ts` | DnoteTrendAggregator（トレンドグラフの時系列バケット集計: 日/週/月粒度、ゼロ埋め、バケット上限、TimeIs の 0:00 区切りと計上先 `timeis_span_policy`、時刻平均の 0 時またぎ） |
| `src/client/__tests__/unit/dnote/correlation-aggregator.test.ts` | Pearson／Spearman、p値、信頼区間、lag、欠損除外と `missing_as_zero`（未来のバケットは 0 にしない・件数／合計でだけ有効）、設定を保存して読み戻すこと（指標オプションのデフォルト値） |
| `src/client/__tests__/unit/dnote/kyou-loader.test.ts` | Dnote 用 Kyou ローダ（対象 Kyou の読み込み。並列に読むこと、付いているテキストは読まないこと） |
| `src/client/__tests__/unit/dnote/correlation-graph-editor-view.test.ts` | 相関グラフの編集画面（`use-dnote-correlation-graph-editor-view.ts`）。`missing_as_zero` は件数・合計の集計対象でだけ選べ、平均のまま残ったチェックは保存時に外すこと、指標2〜10本・名前の空/重複・lag の非整数の入力検査、`initial_query` の差し替えで読み直すこと |
| `src/client/__tests__/unit/dnote/pulldown-menu-locale.test.ts` | 編集画面の選択肢（`pulldown-menu/` の10種）が、言語を英語へ切り替えたあとに英語の文字で出て、保存する値は変わらないこと（読み込んだ時点で訳した配列にすると、アプリは日本語で起動してから切り替えるので、どの言語でも日本語のまま出る） |
| `src/client/__tests__/unit/dnote/dnote-item-table-columns.test.ts` | 集計ビューの編集画面の「列」（集計項目を縦に並べる枠）の追加・削除（末尾に空の列を足す、中の項目ごと消す、最後の1列は消えない、閲覧画面では何もしない）、ダブルクリックが閲覧画面では集計に使った記録の一覧を開き、編集画面では一覧を開かず項目の編集ダイアログを開くこと、集計項目の並べ替えの挿入位置（列の空いた所にドロップすると上半分は先頭・下半分は末尾） |
| `src/client/__tests__/unit/dnote/dnote-list-opened-kyous.test.ts` | 集計リストの行から開いた記録の一覧。集計し直しても閉じず、同じ集計キーの行の記録に入れ替わること（行が無くなれば0件）。編集画面では題名の右クリックでもメニューが出ること |

## テスト内容

- **Predicates**: データ型判定、日付範囲フィルタ、タグマッチ、テキスト検索など。`dnote-predicate/` に31種 + `target-kyou-predicate/` に5種＝36種あり、すべて `predicates.test.ts` で見る。値が 0 の記録も条件で比べ、値の無い記録だけを外すことも見る
- **Key Getters**: 日付、タグ名、リポジトリ名など9種のグルーピングキー取得
- **Aggregate Targets**: カウント、合計、平均、最小、最大など。`dnote-aggregate-target/` の22ファイルのうち19種が集計対象（残り3つは `average-info.ts` / `time-of-day-average-info.ts` / `format-aggregated-number.ts` のヘルパ）。表示用の丸め（`format-aggregated-number.ts`）もここでテストする。丸めを通すのは平均系と浮動小数の合計系のみで、整数しか出ない集計と時刻整形の集計は対象外
- **Aggregators**: `DnoteAgregator`（単一集計）と `DnoteListAggregator`（リスト集計）の動作検証。リストの並べ替えは `dnote-list-sort.test.ts`
- **Serialization**: D-note 設定辞書の JSON シリアライゼーション / デシリアライゼーション
- **Correlation**: 相関統計、方向付きlag、欠損のペアワイズ除外と `missing_as_zero` による 0 埋め、相関グラフ設定のシリアライズ、編集画面の保存時の正規化（集計対象に合わない `missing_as_zero` を外す）

## 対象ディレクトリと対応表

`src/client/classes/dnote/` のサブディレクトリと、それを検証しているテストの対応。

| ディレクトリ | ファイル数 | 検証しているテスト |
|-------------|-----------|------------------|
| （ルート） | 22 | `aggregators.test.ts` / `dnote-list-sort.test.ts` / `trend-aggregator.test.ts` / `correlation-aggregator.test.ts` |
| `dnote-predicate/` | 31 | `predicates.test.ts` |
| `dnote-predicate/target-kyou-predicate/` | 5 | `predicates.test.ts` |
| `dnote-aggregate-target/` | 22 | `aggregate-targets.test.ts` |
| `dnote-key-getter/` | 9 | `key-getters.test.ts` |
| `dnote-trend/` | 4 | `trend-aggregator.test.ts` |
| `dnote-correlation/` | 1 | `correlation-aggregator.test.ts` |
| `serialize/` | 5 | `serialization.test.ts` |
| `dnote-filter/` | 2 | 専用テストなし（`aggregators.test.ts` から間接的に通る） |
| `pulldown-menu/` | 10 | `pulldown-menu-locale.test.ts`（選択肢の文字がいまの言語で出ること） |

## 実行方法

```bash
npm run test_client_unit
```
