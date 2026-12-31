# find - 検索クエリ型定義

## 概要

Kyou 検索に使用するクエリ構造体と列挙型を定義する。
`FindQuery` は API のデータ取得系エンドポイントで検索条件を指定するために使用される。

## ファイル一覧（16ファイル）

| ファイル | 説明 |
|---------|------|
| `find_query.go` | `FindQuery` 構造体 — 54 フィールドの検索条件とゲート判定ヘルパー |
| `find_query_combination.go` | 条件の組み合わせ（`And` / `Or` / `Not`）の検査と、中の条件をたどる `Walk()`、全体の期間 `OverallCalendarRange()`、中の条件も見る判定（ADR-0134） |
| `find_query_legacy_json.go` | 旧形式（`use_*` フラグ入り）JSON を新形式へ書き換える移行ウォーカー |
| `client_find_query_json.go` | `ParseClientFindQueryJSON` — 画面の列や設定に保存された条件を読む。入力した文字（`keywords` / `timeis_keywords`）を語と除外語へ分けて入れる（ADR-0119） |
| `period_of_time.go` | 時間帯フィルタの秒値正規化（`NormalizeSecondOfDay` で 0..86399 のその日の何秒目かへ、`SecondOfDayToHHMMSS` 等） |
| `rep_types.go` | `KyouRepTypes` — `RepTypes` が受け付ける値の一覧（`selectMatchRepsFromQuery` との集合一致をテストで固定） |
| `data_types.go` | `EntityDataTypeProjections` — エンティティ名（timeis / mi / mirekyou）→ 検索結果での data_type 名の対応表（定義はここだけ）と `DataTypesOfEntity`（MCP の data_types と 検索する rep の絞り込みが参照する）、組み込みの種類かどうかの判定 `IsBuiltinKyouDataType` |
| `mi_check_state.go` | `MiCheckState` 列挙型 — Mi タスクのチェック状態フィルタ |
| `mi_sort_type.go` | `MiSortType` 列挙型 — Mi タスクのソート順 |
| `kyou_sort_type.go` | 記録の並び順 enum と、実際に使う並び順を決める `EffectiveSortType()`、値の検査、検索文・絞り方・並び順をまとめて外す `ClearResultOptions()`（ADR-0121） |
| `week_of_days.go` | `WeekOfDays` 列挙型 — 曜日フィルタ |
| `find_query_test.go` | JSON シリアライズ・デシリアライズテスト |
| `find_query_combination_test.go` | 条件の組み合わせの検査・全体の期間・中の条件へ渡す指定のテスト |
| `find_query_legacy_json_test.go` | 旧形式 JSON 移行（`MigrateLegacyFindQueryJSON`）のテスト |
| `client_find_query_json_test.go` | `ParseClientFindQueryJSON` のテスト。分け方は `testdata/keywords.json` の表で、画面側のテストと共用する |
| `period_of_time_test.go` | 時間帯フィルタの秒値正規化のテスト |

## FindQuery 構造体

54 フィールドの検索条件構造体。フィルタグループの有効/無効は **値の null 判定** で表す:

- `nil`（JSON では `null` またはキー欠落）= フィルタ未使用
- 非nilの空スライス（JSON では `[]`）= フィルタ有効だが空指定
  （`Tags`/`Reps`/`IDs`/`RepTypes`/`TimeIsTags` は0件、`TimeIsWords` は「任意のTimeIsに覆われたKyouのみ」）

### フィルタグループとゲート判定

| グループ | ゲート判定 | 関連フィールド | `[]`（非nil空）の意味 |
|---------|-----------|---------------|---------------------|
| キーワード検索 | `HasWordFilter()` = `Words`≠nil ∨ `NotWords`≠nil | `Words`, `NotWords`, `WordsAnd` | 両方空→SQL条件なし=絞り込まない |
| 意味検索 | `HasSemanticText()` = `SemanticText`≠nil かつ空白だけでない | `SemanticText`（`*string`）、絞り方の `SemanticMinScore` / `SemanticImageMinScore` / `SemanticTopK` / `SemanticMaxPerText` / `SemanticDiversity`、対象の `SemanticTargets` | —（空文字は「条件なし」。**検索条件を内部で使い回す処理では `ClearResultOptions()` で外す**。ADR-0118・0120） |
| 似た記録 | `SimilarKyouID != nil`（`HasSemanticFilter()` にも含まれる） | `SimilarKyouID`（`*string`。起点の記録の ID）。絞り方は意味検索と同じ欄を使う。`SemanticText` と同時には使えない | 空文字は0件（「条件なし」ではない。ADR-0126） |
| タグフィルタ | `Tags != nil` | `Tags`, `HideTags`, `TagsAnd` | 0件 |
| リポジトリフィルタ | `Reps != nil` | `Reps` | 0件 |
| リポジトリ種別フィルタ | `RepTypes != nil` | `RepTypes` | タイプ候補0件 |
| ID フィルタ | `IDs != nil` | `IDs` | 0件（SQL `0 = 1`） |
| カレンダー | `HasCalendarFilter()` = start≠nil ∨ end≠nil | `CalendarStartTime`, `CalendarEndTime`（`*time.Time`） | — |
| 地図 | `HasMapFilter()` = 3値すべて非nil | `MapLatitude`, `MapLongitude`, `MapRadius`（`*float64`） | — |
| TimeIs 検索 | `HasTimeIsFilter()` = `TimeIsWords`≠nil ∨ `TimeIsNotWords`≠nil | `TimeIsWords`, `TimeIsNotWords`, `TimeIsWordsAnd` | `TimeIsWords=[]`→「任意のTimeIsに覆われたKyou」 |
| TimeIs タグ | `HasTimeIsFilter() && TimeIsTags != nil` | `TimeIsTags`, `TimeIsTagsAnd` | 0件 |
| 時間帯 | `HasPeriodOfTimeFilter()` = 3値いずれか非nil | `PeriodOfTimeStartTimeSecond`, `PeriodOfTimeEndTimeSecond`（`*int64`）, `PeriodOfTimeWeekOfDays` | WeekOfDays: nil=曜日制限なし / `[]`=0件 / 全7曜日=制限なし |
| 更新時刻 | `UpdateTime != nil` | `UpdateTime`（`*time.Time`） | — |
| Mi タスク | `ForMi` / `MiBoardName != nil` | `MiBoardName`（`*string`）, `MiCheckState`, `MiSortType`, `IncludeCreateMi` 等 | — |
| Playing | `PlayingTime != nil` | `PlayingTime`（`*time.Time`） | — |
| 組み合わせ | `HasCombination()` = `And`≠nil ∨ `Or`≠nil | `And`, `Or`（`[]FindQuery`）。結果は「自分の欄 かつ `And` の全部 かつ `Or` のどれか」。中の条件の `Not` は、合わない記録にする | エラー（400）。ADR-0134 |

`MiCheckState` / `MiSortType` は常時有効（ゲートなし。サーバが値を無条件に読む）。

### 共通フラグ

| フィールド | 型 | 説明 |
|-----------|-----|------|
| `OnlyLatestData` | `bool` | 最新データのみ取得（履歴を含めない） |
| `IncludeDeletedData` | `bool` | 論理削除済みデータを含める。Kyou検索（`FindFilter`）とTag/Text/Notificationの集約が参照する。デフォルト false で従来どおり除外 |
| `IsImageOnly` | `bool` | 画像ファイルのみ取得 |
| `UpdateCache` | `bool` | キャッシュを更新してから検索 |

### 削除済みデータ

削除済みを含めたいときは `IncludeDeletedData` を使う。
`IsDeleted` / `HideTimeIsTags` というフィールドは無い。MCP から送ると未知キーとしてエラーになる
（エラーを出さずに無視されるより気付ける。[ADR-0111](../../../../../documents/adr/0111-drop-never-implemented-query-fields.md)）。

### 旧形式からの移行

旧形式の JSON は、`use_*` フラグでフィルタグループを有効化する。
`MigrateLegacyFindQueryJSON`（`find_query_legacy_json.go`）が旧形式 JSON を新形式へ書き換える
（`use_X=false`→値をnull化、`use_X=true`→値維持・null/欠落配列は `[]` を補う、最後に `use_*` キー除去。何度かけても同じ結果になる）。
`share_kyou_info.db` の共有クエリは、`migrate` サブコマンドのスキーマ移行（1.0.0→1.1.0。`dao/migration` の最初の手順）がこれを適用する（ADR-0224）。

### 画面が保存した条件を読む

画面の条件では、入力した文字は `keywords` / `timeis_keywords` にだけ入り、`Words` / `TimeIsWords` は「条件を使う」ことを表す `[]` になっている。
共有・HTML 出力・設定から読むときは、`json.Unmarshal` ではなく `ParseClientFindQueryJSON` を通す。そのまま読むと、ワードの条件がエラーも出ずに外れる（ADR-0119）。

## 列挙型

### MiCheckState

| 値 | 定数名 | 説明 |
|----|--------|------|
| `"all"` | `All` | 全状態 |
| `"checked"` | `Checked` | チェック済み |
| `"uncheck"` | `UncCheck` | 未チェック |

### MiSortType

| 値 | 定数名 | 説明 |
|----|--------|------|
| `"create_time"` | `CreateTime` | 作成日時順 |
| `"estimate_start_time"` | `EstimateStartTime` | 見積開始日時順 |
| `"estimate_end_time"` | `EstimateEndTime` | 見積終了日時順 |
| `"limit_time"` | `LimitTime` | 期限日時順 |

### WeekOfDays

| 値 | 定数名 |
|----|--------|
| `0` | `SunDay` |
| `1` | `MonDay` |
| `2` | `TuesDay` |
| `3` | `WednesDay` |
| `4` | `ThursDay` |
| `5` | `FriDay` |
| `6` | `SaturDay` |

## 関連ドキュメント

- [api/README.md](../README.md) — API 共通基盤（FindFilter がこの型を使用）
- [usecase/README.md](../../usecase/README.md) — ユースケース層（`GetKyous` で使用）
