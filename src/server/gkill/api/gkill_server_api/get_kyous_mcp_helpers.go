package gkill_server_api

// HandleGetKyousMCP (v2) のリクエストレベルの補助群。
// 複合カーソル・data_types/num/idf_kinds フィルタ・group_by バケット化・未知値警告。
// 仕様の全体と却下案: documents/adr/0604-mcp-composite-cursor-strict-limits.md

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/kyou_cursor"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// mcpCursor は get_kyous_mcp のページングカーソルの解釈結果。
// hasID が true なら複合形式（時刻+ID）で、同一時刻のかたまりの途中からでも再開できる。
type mcpCursor struct {
	time  time.Time
	id    string
	hasID bool
	// sorted はデフォルト以外の並び順で作られたカーソル（そのとき上の3つは使わない）
	sorted *kyou_cursor.Cursor
}

// mcpCursorSeparator は複合カーソルの区切り。
// RFC3339Nano にはコロンが2つ続く並びが現れない（コロンは常に数字に挟まれる）ので、
// 左端の "::" で割れば ID 側に "::" が含まれていても（プラグインIDは任意文字列）安全。
const mcpCursorSeparator = "::"

// encodeMCPCursor は複合カーソル文字列を作る。
// 時刻は RFC3339Nano（秒へ切り捨てると同じ秒の内側が漏れるため）。
//
// タイムゾーンはローカルへ揃える。保存層は書いた側のオフセットをそのまま保存して返すので
// (KFTL はローカル、MCP と Web は UTC で書く。localTime のコメント参照)、揃えないと
// 同じ検索の next_cursor が行によって "+09:00::id" と "Z::id" に割れる。
// parseMCPCursor はどちらも同じ瞬間として解釈するので書き出しと読み戻しは前から正しかったが、
// 応答の他の時刻はすべて localTime を通しており、カーソルだけが変換されていなかった
// (実利用レビュー)。
func encodeMCPCursor(t time.Time, id string) string {
	return t.In(time.Local).Format(time.RFC3339Nano) + mcpCursorSeparator + id
}

// encodeSortedMCPCursor は、デフォルト以外の並び順で last まで返したことを表すカーソル文字列を作る。
func encodeSortedMCPCursor(last *reps.Kyou, sortType find.KyouSortType, result *semantic_search.Result) string {
	key := api.KyouSortKeyOf(last, sortType, result)
	return kyou_cursor.Cursor{
		SortType: string(sortType), Conditions: semanticCursorConditions(result),
		Time: key.Time, Score: key.Score, RelatedTime: key.RelatedTime, ID: key.ID, DataType: key.DataType,
	}.Encode()
}

// semanticCursorConditions は、カーソルに入れる意味検索の条件から作ったハッシュ値を返す。意味検索をしていなければ空。
func semanticCursorConditions(result *semantic_search.Result) string {
	if result == nil {
		return ""
	}
	if result.Conditions != nil {
		// 組み合わせた条件は、場所と条件ごとの値を並べる
		others := []string{}
		for _, condition := range result.Conditions {
			others = append(others, condition.Path, semanticCursorConditions(condition.Result))
		}
		return kyou_cursor.ConditionsOf(kyou_cursor.SemanticConditions{Others: others})
	}
	return kyou_cursor.ConditionsOf(kyou_cursor.SemanticConditions{
		Text: result.Options.Text, Model: result.ModelVersion,
		MinScore: result.Options.MinScore, TopK: result.Options.TopK, MaxPerText: result.Options.MaxPerText,
		Others: result.ConditionsForCursor(),
	})
}

// parseMCPCursor はカーソル文字列を解釈する。
// 複合形式 {RFC3339Nano}::{ID} を優先し、旧形式（RFC3339 単独・日付のみ）も受け付ける
// （移行中の in-flight カーソルや、API を直接呼び出すクライアントが動かなくならないように）。
// どの形式でも解釈できないときはエラー（エラーを出さずに1ページ目に戻すとページングが終わらない）。
func parseMCPCursor(cursor string) (mcpCursor, error) {
	if kyou_cursor.IsSortCursor(cursor) {
		sorted, err := kyou_cursor.Parse(cursor)
		if err != nil {
			return mcpCursor{}, err
		}
		return mcpCursor{sorted: &sorted}, nil
	}
	if idx := strings.Index(cursor, mcpCursorSeparator); idx >= 0 {
		t, err := time.Parse(time.RFC3339Nano, cursor[:idx])
		if err != nil {
			return mcpCursor{}, fmt.Errorf("error at parse composite cursor time %q: %w", cursor, err)
		}
		return mcpCursor{time: t, id: cursor[idx+len(mcpCursorSeparator):], hasID: true}, nil
	}
	// 旧形式。Goの time.Parse は layout に小数秒が無くても入力側の小数秒を受け付ける
	if t, err := time.Parse(time.RFC3339, cursor); err == nil {
		return mcpCursor{time: t}, nil
	}
	// 日付のみ(YYYY-MM-DD)も受ける。MCPサーバは正規化してから送るが、
	// APIを直接呼び出すクライアントはそのまま送ってくる
	if t, err := time.ParseInLocation(time.DateOnly, cursor, time.Local); err == nil {
		return mcpCursor{time: t}, nil
	}
	return mcpCursor{}, fmt.Errorf("error at parse cursor %q: unsupported format", cursor)
}

// mcpGroupByValues は group_by が受け付ける値。順序は doc 用。
var mcpGroupByValues = []string{"month", "day", "week_of_day", "hour", "data_type", "rep_name", "create_app", "update_app", "url_domain", "file_extension"}

func isValidMCPGroupBy(groupBy string) bool {
	return slices.Contains(mcpGroupByValues, groupBy)
}

// mcpIDFKindValues は idf_kinds が受け付ける値。
var mcpIDFKindValues = []string{"image", "video", "audio", "zip", "other"}

// mcpBucketLimit は group_by の最大バケット数。超過分は "(other)" へ合算する。
// url_domain のような値が自由なキーで種類が急増し、応答が大きくなりすぎるのを防ぐ（max_size_mb は group_by に適用されないため）。
const mcpBucketLimit = 1000

// isWindowDependentMCPKind は「同じ記録が複数の data_type の行を持ち、検索期間によって代表が変わりうる」
// ペイロード種別か。Mi / MiReKyou がそれで、TimeIs は start / end が別 entry として両方残るので違う。
func isWindowDependentMCPKind(dataType string) bool {
	switch payloadKindOfDataType(dataType) {
	case "mi", "mirekyou":
		return true
	}
	return false
}

// mcpKyouEntryKey は「記録 × data_type」で entry を識別するキー。
type mcpKyouEntryKey struct {
	id       string
	dataType string
}

// revalidateMiEntriesAgainstOriginalWindow は cursor 頁の batch から、
// 「元の期間で代表に選ばれる data_type と違う data_type で出てきた」Mi / MiReKyou の entry を除外する。
//
// Mi rep の FindKyous は5つの data_type を UNION し、各 SELECT が自分の時刻列（mi_create=CREATE_TIME、
// mi_check=UPDATE_TIME …）で期間フィルタされる。for_mi 無しの検索は replaceLatestKyouInfos が
// newestKyouEntry で代表1件にまとめる（_start 優先 → DataType 辞書順なので mi_check < mi_create）。
// カーソルを CalendarEndTime に設定して期間を狭めると mi_check の SELECT だけが期間外になって除外され、同じ Mi が
// mi_create として**カーソルより後ろに**再出現する。1頁目に返した記録の重複であり、
// remaining_count もそのぶん膨らむ（カーソルが遡るほど該当 Mi が増えるので、減らない・微減する）。
//
// 直し方は「元の期間で同じ検索をこの ID 群だけに掛け直す」。1件にまとめる規則（newestKyouEntry）を
// ここへ複製しないのは ADR-0611（同じ規則を2か所に書かない）。元の期間での代表 (ID, DataType) が
// 狭めた期間での entry と一致すれば代表は同じ（元の代表は期間の中にあり、期間を狭めても
// 優先順位は変わらない）。一致しなければ元の代表はカーソルより上にあった＝返却済みなので除外する。
//
// 却下案（1件にまとめる規則を期間に依存しないものにする・期間を狭めるのをやめる・Node 側で ID の重複除去）は ADR-0621。
// 再検索に失敗しても頁は失敗させず、警告を1行足して batch をそのまま返す
// （重複が出うるだけで、失敗にすると頁送りそのものが止まる）。
func (g *GkillServerAPI) revalidateMiEntriesAgainstOriginalWindow(ctx context.Context, userID string, device string, originalQuery *find.FindQuery, batch []reps.Kyou) ([]reps.Kyou, []string) {
	miIDs := make([]string, 0)
	seen := map[string]struct{}{}
	for _, kyou := range batch {
		if !isWindowDependentMCPKind(kyou.DataType) {
			continue
		}
		if _, ok := seen[kyou.ID]; ok {
			continue
		}
		seen[kyou.ID] = struct{}{}
		miIDs = append(miIDs, kyou.ID)
	}
	if len(miIDs) == 0 {
		return batch, nil
	}

	// IDs は他の条件と AND されるので、元の条件 + この ID 群 = 「1頁目がこの ID 群をどう見たか」。
	// 元の query に IDs があっても batch はその部分集合なので、差し替えて構わない。
	query := *originalQuery
	query.IDs = miIDs
	representatives, gkillErrors, err := g.FindFilter.FindKyous(ctx, userID, device, g.GkillDAOManager, &query)
	if err != nil || len(gkillErrors) != 0 {
		if err == nil {
			err = fmt.Errorf("gkill errors: %d", len(gkillErrors))
		}
		slog.Log(ctx, gkill_log.Debug, "error at revalidate mi entries against original window", "error", fmt.Sprintf("%q", err))
		return batch, []string{fmt.Sprintf(
			"could not re-validate %d task entries against the full query window; remaining_count may be inflated and a task already returned on an earlier page may appear again under another data_type",
			len(miIDs))}
	}

	keep := make(map[mcpKyouEntryKey]struct{}, len(representatives))
	for _, kyou := range representatives {
		keep[mcpKyouEntryKey{id: kyou.ID, dataType: kyou.DataType}] = struct{}{}
	}
	out := make([]reps.Kyou, 0, len(batch))
	for _, kyou := range batch {
		if !isWindowDependentMCPKind(kyou.DataType) {
			out = append(out, kyou)
			continue
		}
		if _, ok := keep[mcpKyouEntryKey{id: kyou.ID, dataType: kyou.DataType}]; ok {
			out = append(out, kyou)
		}
	}
	return out, nil
}

// applyMCPRequestFilters は、リクエスト側の絞り込み（data_types・create_apps・update_apps・num_min / num_max・idf_kinds）を
// 全部掛ける。kyous はその場で書き換える。エラーのときは、失敗した絞り込みの名前も返す。
func applyMCPRequestFilters(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou, request *req_res.GetKyousMCPRequest) (filtered []reps.Kyou, warnings []string, failedFilter string, err error) {
	// data_types のエンティティ名（timeis / mi / mirekyou）は検索結果での data_type 名へ展開してから比較する。
	// 警告側（collectMCPUnknownValueWarnings）には展開前の値を渡す（expandMCPDataTypes のコメント）。
	kyous = applyMCPDataTypesFilter(kyous, expandMCPDataTypes(request.DataTypes))
	kyous = applyMCPCreateAppsFilter(kyous, request.CreateApps)
	kyous = applyMCPUpdateAppsFilter(kyous, request.UpdateApps)
	if request.NumMin != nil || request.NumMax != nil {
		var numWarnings []string
		kyous, numWarnings, err = applyMCPNumFilter(ctx, repositories, kyous, request.NumMin, request.NumMax)
		warnings = append(warnings, numWarnings...)
		if err != nil {
			return nil, warnings, "num filter", err
		}
	}
	if request.IDFKinds != nil {
		var kindWarnings []string
		kyous, kindWarnings, err = applyMCPIDFKindsFilter(ctx, repositories, kyous, request.IDFKinds)
		warnings = append(warnings, kindWarnings...)
		if err != nil {
			return nil, warnings, "idf_kinds filter", err
		}
	}
	return kyous, warnings, "", nil
}

// applyMCPDataTypesFilter は DTO の data_type 文字列（mi_create / claude_conversation 等）の
// 許可リストで結果を絞る。nil=未使用、非nil空=0件（FindQuery の null の扱いに揃える）。
// FindQuery に足さずリクエストレベルなのは、和集合仕様の rep_types（Web の Mi 画面が依存）を
// 触らずに Mi/MiReKyou/プラグインを直接絞る方法を用意するため（指摘 S5/A2）。
func applyMCPDataTypesFilter(kyous []reps.Kyou, dataTypes []string) []reps.Kyou {
	if dataTypes == nil {
		return kyous
	}
	allow := make(map[string]struct{}, len(dataTypes))
	for _, dataType := range dataTypes {
		allow[dataType] = struct{}{}
	}
	out := kyous[:0]
	for _, kyou := range kyous {
		if _, ok := allow[kyou.DataType]; ok {
			out = append(out, kyou)
		}
	}
	return out
}

// applyMCPCreateAppsFilter は「どのアプリが書いた記録か」で絞る。
// nil=未使用、非nil空=0件（FindQuery の null の扱いに揃える）。
//
// gkill_kftl / gkill_wear / gkill_mcp_readwrite / gkill_mcp_write / urlog_bookmarklet / git などの値が
// 全レコードに入っているのに、引く手段だけが無かった（2巡目の指摘）。
//
// **FindQuery に足していないのは意図的**。ReKyou / MiReKyou のワード委譲は
// 利用者のクエリをそのまま下位検索へ渡すので、この条件が SQL まで降りると
// 「MCPで作ったリポストだが、リポスト先の記録はブラウザで作った」が
// エラーも警告も無しに消える。rep名をSQLへ降ろすのを否決したのと同じ失敗クラス。
// data_types が同じ理由でリクエストレベルに居る（指摘 S5/A2）。
func applyMCPCreateAppsFilter(kyous []reps.Kyou, createApps []string) []reps.Kyou {
	if createApps == nil {
		return kyous
	}
	allow := make(map[string]struct{}, len(createApps))
	for _, createApp := range createApps {
		allow[createApp] = struct{}{}
	}
	out := kyous[:0]
	for _, kyou := range kyous {
		if _, ok := allow[kyou.CreateApp]; ok {
			out = append(out, kyou)
		}
	}
	return out
}

// applyMCPUpdateAppsFilter は「どのアプリが最後に更新した記録か」で絞る。
// 動作は applyMCPCreateAppsFilter と同じ。
func applyMCPUpdateAppsFilter(kyous []reps.Kyou, updateApps []string) []reps.Kyou {
	if updateApps == nil {
		return kyous
	}
	allow := make(map[string]struct{}, len(updateApps))
	for _, updateApp := range updateApps {
		allow[updateApp] = struct{}{}
	}
	out := kyous[:0]
	for _, kyou := range kyous {
		if _, ok := allow[kyou.UpdateApp]; ok {
			out = append(out, kyou)
		}
	}
	return out
}

// applyMCPNumFilter は数値ペイロードの範囲絞り込み。
// 対象は kc.num_value / nlog.amount / lantana.mood のみで、有効時は数値を持たない
// 種別の行は結果から外れる（「数値で絞る」という意味）。typed の取得は集約 FindXxx 経由
// なので findChunkedByIDs のバインド上限対策がそのまま適用される。
func applyMCPNumFilter(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou, numMin *float64, numMax *float64) ([]reps.Kyou, []string, error) {
	warnings := []string{}

	kcIDs := []string{}
	nlogIDs := []string{}
	lantanaIDs := []string{}
	for _, kyou := range kyous {
		switch payloadKindOfDataType(kyou.DataType) {
		case "kc":
			kcIDs = append(kcIDs, kyou.ID)
		case "nlog":
			nlogIDs = append(nlogIDs, kyou.ID)
		case "lantana":
			lantanaIDs = append(lantanaIDs, kyou.ID)
		}
	}
	if len(kcIDs)+len(nlogIDs)+len(lantanaIDs) == 0 {
		warnings = append(warnings, "num filter matched no numeric records (it applies to kc / nlog / lantana only); all records were filtered out")
		return kyous[:0], warnings, nil
	}

	valueByID := map[string]float64{}
	unparsableCount := 0
	if len(kcIDs) != 0 {
		kcs, err := repositories.KCReps.FindKC(ctx, &find.FindQuery{IDs: kcIDs, OnlyLatestData: true})
		if err != nil {
			return nil, warnings, fmt.Errorf("error at find kc for num filter: %w", err)
		}
		for _, kc := range kcs {
			value, err := kc.NumValue.Float64()
			if err != nil {
				unparsableCount++
				continue
			}
			valueByID[kc.ID] = value
		}
	}
	if len(nlogIDs) != 0 {
		nlogs, err := repositories.NlogReps.FindNlog(ctx, &find.FindQuery{IDs: nlogIDs, OnlyLatestData: true})
		if err != nil {
			return nil, warnings, fmt.Errorf("error at find nlog for num filter: %w", err)
		}
		for _, nlog := range nlogs {
			value, err := nlog.Amount.Float64()
			if err != nil {
				unparsableCount++
				continue
			}
			valueByID[nlog.ID] = value
		}
	}
	if len(lantanaIDs) != 0 {
		lantanas, err := repositories.LantanaReps.FindLantana(ctx, &find.FindQuery{IDs: lantanaIDs, OnlyLatestData: true})
		if err != nil {
			return nil, warnings, fmt.Errorf("error at find lantana for num filter: %w", err)
		}
		for _, lantana := range lantanas {
			valueByID[lantana.ID] = float64(lantana.Mood)
		}
	}
	if unparsableCount > 0 {
		warnings = append(warnings, fmt.Sprintf("num filter skipped %d record(s) whose numeric value could not be parsed", unparsableCount))
	}

	out := kyous[:0]
	matchedByKind := map[string]int{}
	for _, kyou := range kyous {
		value, ok := valueByID[kyou.ID]
		if !ok {
			continue
		}
		if numMin != nil && value < *numMin {
			continue
		}
		if numMax != nil && value > *numMax {
			continue
		}
		out = append(out, kyou)
		matchedByKind[payloadKindOfDataType(kyou.DataType)]++
	}
	if warning := mixedNumKindsWarning(matchedByKind); warning != "" {
		warnings = append(warnings, warning)
	}
	return out, warnings, nil
}

// mixedNumKindsWarning は num_min / num_max の結果に2種類以上の数値種別が混ざったときの案内。
//
// 3種の値は単位を無視して1本の数直線で比べられる（歩数の kc、円の nlog、0〜10 の lantana）。
// スキーマの説明文には書いてあるが実行時には何も言わず、「気分が7以上の日」を数えたつもりで
// 歩数7歩以上まで数えていた（実利用報告: num_min:7 だけで数万件）。
// 結果が1種類だけなら曖昧さは無いので警告しない（data_types で絞った呼び出しを毎回うるさくしない）。
func mixedNumKindsWarning(matchedByKind map[string]int) string {
	parts := make([]string, 0, 3)
	for _, kind := range []string{"kc", "nlog", "lantana"} {
		if count := matchedByKind[kind]; count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, kind))
		}
	}
	if len(parts) < 2 {
		return ""
	}
	return fmt.Sprintf(
		"num_min/num_max compared %s records on one unit-less axis (kc values, nlog amounts and a 0-10 lantana mood are not comparable); "+
			"add data_types:[\"lantana\"] (or [\"kc\"] / [\"nlog\"]) so the bound means one thing",
		strings.Join(parts, ", "))
}

// classifyIDFKind は IDF の種別を image/video/audio/zip/other のどれかに分類する。
func classifyIDFKind(idfKyou reps.IDFKyou) string {
	switch {
	case idfKyou.IsImage:
		return "image"
	case idfKyou.IsVideo:
		return "video"
	case idfKyou.IsAudio:
		return "audio"
	case idfKyou.IsZip:
		return "zip"
	}
	return "other"
}

// applyMCPIDFKindsFilter は idf(ファイル)の種別絞り込み。
// nil=未使用、非nil空=0件。有効時は idf 以外の行は結果から外れる。
// 未知の種別値は警告に積む（エラーを出さずに0件にすると綴り違いに気付けない）。
func applyMCPIDFKindsFilter(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou, idfKinds []string) ([]reps.Kyou, []string, error) {
	warnings := []string{}
	allow := make(map[string]struct{}, len(idfKinds))
	for _, kind := range idfKinds {
		if !slices.Contains(mcpIDFKindValues, kind) {
			warnings = append(warnings, fmt.Sprintf("unknown idf_kind %q (valid: %s)", kind, strings.Join(mcpIDFKindValues, ", ")))
			continue
		}
		allow[kind] = struct{}{}
	}

	idfIDs := []string{}
	for _, kyou := range kyous {
		if payloadKindOfDataType(kyou.DataType) == "idf" {
			idfIDs = append(idfIDs, kyou.ID)
		}
	}
	kindByID := map[string]string{}
	if len(idfIDs) != 0 {
		idfKyous, err := repositories.IDFKyouReps.FindIDFKyou(ctx, &find.FindQuery{IDs: idfIDs, OnlyLatestData: true})
		if err != nil {
			return nil, warnings, fmt.Errorf("error at find idf kyou for idf_kinds filter: %w", err)
		}
		for _, idfKyou := range idfKyous {
			kindByID[idfKyou.ID] = classifyIDFKind(idfKyou)
		}
	}

	out := kyous[:0]
	for _, kyou := range kyous {
		kind, ok := kindByID[kyou.ID]
		if !ok {
			continue
		}
		if _, allowed := allow[kind]; allowed {
			out = append(out, kyou)
		}
	}
	return out, warnings, nil
}

// mcpWeekOfDayKeys は group_by:"week_of_day" のバケットキー（time.Weekday の並び）。
var mcpWeekOfDayKeys = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// bucketizeMCPKyous は group_by の集計本体。
// 時刻系のキーはサーバのローカルタイムゾーンで作る（related_time の表示と揃える）。
// url_domain / file_extension は typed の一括取得を伴い、対象種別の行だけを数える
// （それ以外の行が混ざっていた場合は除外し、その旨を警告で返す）。
func bucketizeMCPKyous(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou, groupBy string) ([]req_res.KyouCountBucketMCPDTO, []string, error) {
	warnings := []string{}
	counts := map[string]int{}
	timeKeyed := false

	switch groupBy {
	case "month":
		timeKeyed = true
		for _, kyou := range kyous {
			counts[kyou.RelatedTime.In(time.Local).Format("2006-01")]++
		}
	case "day":
		timeKeyed = true
		for _, kyou := range kyous {
			counts[kyou.RelatedTime.In(time.Local).Format("2006-01-02")]++
		}
	case "hour":
		timeKeyed = true
		// 定義域が有限（24）なので 0 件の時間も並べる。空の時間が消えると「その時間の記録は無い」と
		// 「バケットが出ていない」を呼び出し側が区別できない（実利用報告）。
		for hour := range 24 {
			counts[fmt.Sprintf("%02d", hour)] = 0
		}
		for _, kyou := range kyous {
			counts[kyou.RelatedTime.In(time.Local).Format("15")]++
		}
	case "week_of_day":
		timeKeyed = true
		// 曜日も同じく7つ全部を並べる（0 件の曜日を省略しない）。
		for _, key := range mcpWeekOfDayKeys {
			counts[key] = 0
		}
		for _, kyou := range kyous {
			counts[mcpWeekOfDayKeys[int(kyou.RelatedTime.In(time.Local).Weekday())]]++
		}
	case "data_type":
		for _, kyou := range kyous {
			counts[kyou.DataType]++
		}
	case "rep_name":
		for _, kyou := range kyous {
			key := kyou.RepName
			if key == "" {
				// 追加直後の行はキャッシュ表の REP_NAME が空のことがある
				key = "(unknown)"
			}
			counts[key]++
		}
	case "create_app", "update_app":
		// create_apps / update_apps で絞れるのに、**有効値を知る手段が無かった**。
		// ツール説明にベタ書きした一覧しか手掛かりが無く、0件のときに
		// 「存在しない」のか「名前違い」のかを呼び出し側が判別できない
		// （実利用レビュー）。
		for _, kyou := range kyous {
			key := kyou.CreateApp
			if groupBy == "update_app" {
				key = kyou.UpdateApp
			}
			if key == "" {
				key = "(unknown)"
			}
			counts[key]++
		}
	case "url_domain":
		urlogIDs := []string{}
		for _, kyou := range kyous {
			if payloadKindOfDataType(kyou.DataType) == "urlog" {
				urlogIDs = append(urlogIDs, kyou.ID)
			}
		}
		if excluded := len(kyous) - len(urlogIDs); excluded > 0 {
			warnings = append(warnings, fmt.Sprintf("group_by url_domain covers only urlog records; %d non-urlog record(s) were excluded from buckets", excluded))
		}
		if len(urlogIDs) != 0 {
			findQuery := &find.FindQuery{IDs: urlogIDs, OnlyLatestData: true, ExcludeURLogThumbnailImage: true}
			urlogs, err := repositories.URLogReps.FindURLog(ctx, findQuery)
			if err != nil {
				return nil, warnings, fmt.Errorf("error at find urlog for group_by url_domain: %w", err)
			}
			for _, urlog := range urlogs {
				parsed, err := url.Parse(urlog.URL)
				if err != nil || parsed.Hostname() == "" {
					counts["(invalid)"]++
					continue
				}
				counts[strings.ToLower(parsed.Hostname())]++
			}
		}
	case "file_extension":
		idfIDs := []string{}
		for _, kyou := range kyous {
			if payloadKindOfDataType(kyou.DataType) == "idf" {
				idfIDs = append(idfIDs, kyou.ID)
			}
		}
		if excluded := len(kyous) - len(idfIDs); excluded > 0 {
			warnings = append(warnings, fmt.Sprintf("group_by file_extension covers only idf records; %d non-idf record(s) were excluded from buckets", excluded))
		}
		if len(idfIDs) != 0 {
			idfKyous, err := repositories.IDFKyouReps.FindIDFKyou(ctx, &find.FindQuery{IDs: idfIDs, OnlyLatestData: true})
			if err != nil {
				return nil, warnings, fmt.Errorf("error at find idf kyou for group_by file_extension: %w", err)
			}
			for _, idfKyou := range idfKyous {
				ext := strings.ToLower(filepath.Ext(idfKyou.TargetFile))
				if ext == "" {
					ext = "(none)"
				}
				counts[ext]++
			}
		}
	default:
		return nil, warnings, fmt.Errorf("unknown group_by %q", groupBy)
	}

	buckets := make([]req_res.KyouCountBucketMCPDTO, 0, len(counts))
	for key, count := range counts {
		buckets = append(buckets, req_res.KyouCountBucketMCPDTO{Key: key, Count: count})
	}
	if timeKeyed {
		if groupBy == "week_of_day" {
			// 曜日は日〜土の固定順（辞書順に並べると曜日順にならない）
			order := map[string]int{}
			for i, key := range mcpWeekOfDayKeys {
				order[key] = i
			}
			slices.SortFunc(buckets, func(a, b req_res.KyouCountBucketMCPDTO) int {
				return order[a.Key] - order[b.Key]
			})
		} else {
			slices.SortFunc(buckets, func(a, b req_res.KyouCountBucketMCPDTO) int {
				return strings.Compare(a.Key, b.Key)
			})
		}
	} else {
		// カテゴリ系は件数降順・同数はキー昇順
		slices.SortFunc(buckets, func(a, b req_res.KyouCountBucketMCPDTO) int {
			if a.Count != b.Count {
				return b.Count - a.Count
			}
			return strings.Compare(a.Key, b.Key)
		})
	}

	// バケット爆発から応答サイズを守る（url_domain は自由値キーのため）
	if len(buckets) > mcpBucketLimit {
		otherCount := 0
		for _, bucket := range buckets[mcpBucketLimit-1:] {
			otherCount += bucket.Count
		}
		folded := len(buckets) - (mcpBucketLimit - 1)
		buckets = append(buckets[:mcpBucketLimit-1], req_res.KyouCountBucketMCPDTO{Key: "(other)", Count: otherCount})
		warnings = append(warnings, fmt.Sprintf("group_by produced more than %d buckets; %d bucket(s) were folded into \"(other)\"", mcpBucketLimit, folded))
	}

	return buckets, warnings, nil
}

// knownMCPDataTypes は data_types の検証に使う既知集合。
// 組み込みの型名 + mi_create などの名前 + プラグイン manifest の DataType。
//
// Kyouを1件も出さないプラグイン（emits_kyou=false）のDataTypeは**入れない**。
// manifestの必須項目なので値は存在するが、そのdata_typeを持つKyouは存在しないので、
// 既知として通すと「警告も出ないのに必ず0件」になる（実利用報告）。
func knownMCPDataTypes(repositories *reps.GkillRepositories) map[string]struct{} {
	known := map[string]struct{}{}
	for _, dataType := range []string{
		"kmemo", "kc", "urlog", "nlog", "lantana", "rekyou", "idf", "git_commit_log",
	} {
		known[dataType] = struct{}{}
	}
	// エンティティ名（timeis / mi / mirekyou）と、検索結果での data_type 名。エンティティ名は
	// expandMCPDataTypes が検索結果での名前へ展開するので、既知として通してよい（以前は既知なのに
	// 完全一致する DataType が存在せず、警告ゼロで必ず0件だった）。
	for entity, projections := range mcpEntityDataTypeProjections {
		known[entity] = struct{}{}
		for _, projection := range projections {
			known[projection] = struct{}{}
		}
	}
	for _, pluginRep := range repositories.PluginReps {
		manifest := pluginRep.GetManifest()
		if !manifest.EmitsKyouOrDefault() {
			continue
		}
		known[manifest.DataType] = struct{}{}
	}
	return known
}

// emptyPluginIndexHint は「登録済みプラグインの data_type だが索引が空」のときの案内を返す。
// 該当しなければ空文字。
//
// 索引の状態は非ブロッキングで読める（プラグインへは行かない）。
// **失敗理由の本文は返さない** —— プラグインの生 stderr と索引構築のエラー文は
// 利用者の端末のディレクトリ構成を含むため（ADR-0707）。
// 「何か書かれている」ことと読む先だけ伝えれば、診断としては足りる。
func emptyPluginIndexHint(repositories *reps.GkillRepositories, dataType string) string {
	for _, pluginRep := range repositories.PluginReps {
		manifest := pluginRep.GetManifest()
		if manifest.DataType != dataType || !manifest.EmitsKyouOrDefault() {
			continue
		}
		typedIndex := pluginRep.TypedIndex()
		if typedIndex == nil {
			// provides を宣言していないプラグインは索引を持たない。
			// 取り込み状況を知る手段が無いので、断定しない。
			return ""
		}
		stats := typedIndex.Stats()
		if stats.State == reps.PluginTypedIndexStateOK && stats.RecordCount > 0 {
			return ""
		}
		hint := fmt.Sprintf("data_type %q belongs to plugin %q, whose index is %s with %d record(s), so this filter matches nothing",
			dataType, manifest.Name, stats.State, stats.RecordCount)
		if stats.LastBuildError != "" {
			hint += "; the last index build failed (the reason is withheld because it describes the user's own machine — read it from gkill_get_plugin_list on the server console)"
		}
		return hint + ". Check gkill_get_plugin_list"
	}
	return ""
}

// nonKyouPluginHint は「Kyouを出さないプラグイン」の rep名 / data_type に一致したときの
// 案内文を返します。一致しなければ空文字を返します。
//
// 汎用の「綴りを確かめろ」では直しようがない ―― 綴りは合っており、
// そのプラグインが原理的にKyouを出さないことが原因なので、どこを読めばよいかを具体的に示す。
func nonKyouPluginHint(repositories *reps.GkillRepositories, value string) string {
	for _, pluginRep := range repositories.PluginReps {
		manifest := pluginRep.GetManifest()
		if manifest.EmitsKyouOrDefault() {
			continue
		}
		if manifest.RepName != value && manifest.DataType != value {
			continue
		}
		provides := make([]string, 0, len(manifest.Provides))
		for _, kind := range manifest.Provides {
			provides = append(provides, string(kind))
		}
		hint := fmt.Sprintf("plugin %q emits no kyou", manifest.Name)
		if len(provides) != 0 {
			hint += fmt.Sprintf(" (provides: %s)", strings.Join(provides, ", "))
		}
		if manifest.ProvidesKind(gkill_plugin.PluginProvidesGPSLog) {
			hint += "; read its data with gkill_get_gps_log"
		}
		return hint
	}
	return ""
}

// localTime / localTimePtr は応答へ載せる時刻をサーバのローカルタイムゾーンへ揃える。
//
// 保存層は "2006-01-02T15:04:05-07:00" で読み書きするので、**書いた側のタイムゾーンが
// そのまま保存され、そのまま返る**。KFTL(Go)はローカルで書き、MCP と Web は new Date().toISOString()
// なので UTC で書く。その結果 Mi の create_time は +09:00、MiReKyou の create_time は
// 同じ瞬間なのに Z、というように**同じ1レコードの中で上位フィールドと payload の
// オフセットが食い違って**いた（実利用レビュー）。
// RelatedTime / UpdateTime は既に揃えてあるので、payload 側も同じ扱いにする。DBは触らない。
func localTime(t time.Time) time.Time {
	return t.In(time.Local)
}

func localTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	local := t.In(time.Local)
	return &local
}

// forMiWithoutProjectionWarning は「for_mi を立てたのに include_*_mi を1つも立てていない」
// ときの案内を返す。該当しなければ空文字。
//
// この形は **0件が返るのに警告が1行も出ない**。filterMiForMi は MiReps.FindMi /
// MiReKyouReps.FindMiReKyou の結果に含まれる ID しか残さないが、5フラグが全て false だと
// SQL の SELECT が1つも組み立てられず空になるため（mi_repository_sqlite3_impl.go の
// sqlSegments が空）。スキーマには「最低1つ立てろ」と書いてあるが、
// 実利用の AI は 0件を「先週はタスクが無かった」と読んだ（実利用のレビュー）。
//
// rep_types の綴り違いには有効値つきの警告が出るのに、こちらだけ何も出ないのは不ぞろいでもある。
func forMiWithoutProjectionWarning(query *find.FindQuery) string {
	if !query.ForMi {
		return ""
	}
	if query.IncludeCreateMi || query.IncludeCheckMi || query.IncludeLimitMi ||
		query.IncludeStartMi || query.IncludeEndMi {
		return ""
	}
	return "query.for_mi is set but none of include_create_mi / include_check_mi / include_limit_mi / " +
		"include_start_mi / include_end_mi is true, so this search can only return zero entries. " +
		"The five flags choose which time projection supplies rows; they do not narrow an existing result set. " +
		"Set at least one (include_create_mi:true is the usual starting point). " +
		"A zero count from this query means nothing about whether tasks exist"
}

// miSortTypeIgnoredWarning は「mi_sort_type を指定したのに、それに対応する行を
// 立てていない」ときの案内を返す。該当しなければ空文字。
//
// mi_sort_type は並び順の名前をしているが、実際は **カレンダー範囲・時間帯・曜日を
// どの時刻で判定するか** も決める(find_filter.go の refilterOverriddenKyousForMi)。
// 対応する include_*_mi が立っていないとその時刻には切り替わらず、指定はエラーを出さずに無視され、
// **件数だけが変わる**。実測では同じ1週間が limit_time 指定と
// estimate_start_time 指定で別の件数になった(実利用のレビュー)。
// 週次の集計をこれで作ると、間違いに気づく手がかりが一つも無い。
func miSortTypeIgnoredWarning(query *find.FindQuery) string {
	if !query.ForMi || query.MiSortType == "" {
		return ""
	}
	// mi_sort_type が必要とする行と、その行を出すフラグの対応。
	required := map[string]struct {
		flag  bool
		field string
	}{
		"create_time":         {query.IncludeCreateMi, "include_create_mi"},
		"estimate_start_time": {query.IncludeStartMi, "include_start_mi"},
		"estimate_end_time":   {query.IncludeEndMi, "include_end_mi"},
		"limit_time":          {query.IncludeLimitMi, "include_limit_mi"},
	}
	needed, ok := required[string(query.MiSortType)]
	if !ok || needed.flag {
		return ""
	}
	return fmt.Sprintf(
		"query.mi_sort_type is %q but query.%s is not true, so the sort type is ignored. mi_sort_type also decides which timestamp the calendar range, the time-of-day window and the weekday filter are matched against, so ignoring it changes the number of entries returned, not just their order. Set %s:true to use that axis",
		string(query.MiSortType), needed.field, needed.field)
}

// miProjectionDataTypes は Mi / MiReKyou の、検索結果での data_type 名の全部。
// knownMCPDataTypes が既知として通す値のうち、for_mi を立てないと出てこないもの。
var miProjectionDataTypes = slices.Concat(
	mcpEntityDataTypeProjections["mi"],
	mcpEntityDataTypeProjections["mirekyou"],
)

// mcpEntityDataTypeProjections は「エンティティ名 → その記録が検索結果に出るときの data_type 名」の表
// find.EntityDataTypeProjections の別名（同じ map。表を2つ持たない。ADR-0611 / ADR-0623）。
// 経緯と値の説明は定義元のコメント。data_types による rep の絞り込みも同じ表を参照するので、
// 下の層（api/find）へ移した。
var mcpEntityDataTypeProjections = find.EntityDataTypeProjections

// expandMCPDataTypes は data_types の各値のうちエンティティ名（timeis / mi / mirekyou）を
// 対応する全部の data_type へ展開する。nil は nil（未使用）、空は空（0件指定）のまま。重複は除き、順序は保つ。
//
// 警告側（collectMCPUnknownValueWarnings）には展開前の値を渡すこと。miProjectionWarning は
// 「mi_create などを明示したのに for_mi が無い」を見るもので、mi だけの指定は全部を含むので
// 1件にまとめた後も「タスク1件 = 1行」になり、その警告は当てはまらない。
func expandMCPDataTypes(dataTypes []string) []string {
	if dataTypes == nil {
		return nil
	}
	expanded := make([]string, 0, len(dataTypes))
	seen := make(map[string]struct{}, len(dataTypes))
	appendUnique := func(dataType string) {
		if _, ok := seen[dataType]; ok {
			return
		}
		seen[dataType] = struct{}{}
		expanded = append(expanded, dataType)
	}
	for _, dataType := range dataTypes {
		projections, isEntity := mcpEntityDataTypeProjections[dataType]
		if !isEntity {
			appendUnique(dataType)
			continue
		}
		for _, projection := range projections {
			appendUnique(projection)
		}
	}
	return expanded
}

// collectMCPUnmatchedIDWarnings は query.ids のうち検索結果に1件も現れなかった ID を警告にする。
//
// tags / reps / rep_types / data_types は比較用の一覧があるので綴り違いを具体的に指摘できるが、
// ID には「全 ID 一覧」が無い（数十万件の主キーを毎リクエスト集めることになる）。代わりに
// 「要求した ID − 結果に出た ID」を取る。存在しないのか、最新版が削除済みなのか、
// 他の条件（期間・タグ）で除外されたのかは検索からは区別できないので、**区別できないことを言う**
// （entityNotFoundMessage と同じ判断。ADR-0611）。列挙は20件で打ち切る。
//
// 渡す kyous はリクエストレベル絞り込み（data_types / num / idf_kinds）の**前**の結果。
// 絞り込みで除外された ID まで「一致なし」と言うと、data_types を付けた瞬間に大量の誤警告になる。
//
// 組み合わせた条件の ids も、条件ごとに見る。foundIDs は、kyous のほかに見つかっていた記録の ID
// （意味検索で除外されたもの。それは「一致なし」ではない）。
func collectMCPUnmatchedIDWarnings(query *find.FindQuery, kyous []reps.Kyou, foundIDs map[string]struct{}) []string {
	if query == nil || !query.HasIDsInAny() {
		return nil
	}
	found := make(map[string]struct{}, len(kyous)+len(foundIDs))
	maps.Copy(found, foundIDs)
	for _, kyou := range kyous {
		found[kyou.ID] = struct{}{}
	}
	warnings := []string{}
	// Not を付けた条件の ID は、除いたので結果に無いのが正しい
	query.WalkPositive(func(path string, condition *find.FindQuery) {
		warnings = append(warnings, unmatchedIDWarnings(mcpQueryPath(path), condition, found)...)
	})
	return warnings
}

// mcpQueryPath は、組み合わせた条件の場所（find.FindQuery.Walk の path）を、利用者が書いた引数の名前にする。
func mcpQueryPath(path string) string {
	if path == "" {
		return "query"
	}
	return "query." + path
}

// unmatchedIDWarnings は、1つの条件の ids のうち found に無いものを警告にする。
func unmatchedIDWarnings(queryPath string, query *find.FindQuery, found map[string]struct{}) []string {
	requested := uniqueStringsInOrder(query.IDs)
	missing := make([]string, 0)
	for _, id := range requested {
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	const listLimit = 20
	listed := missing
	suffix := ""
	if len(missing) > listLimit {
		listed = missing[:listLimit]
		suffix = fmt.Sprintf(" (and %d more)", len(missing)-listLimit)
	}
	return []string{fmt.Sprintf(
		"%s.ids: %d of %d requested id(s) matched nothing: %s%s. "+
			"An id matches nothing when it does not exist, when its latest version is deleted "+
			"(query.include_deleted_data opens those), or when the other query conditions exclude it — "+
			"the search cannot tell these apart",
		queryPath, len(missing), len(requested), strings.Join(listed, ", "), suffix)}
}

// semanticSearchWarnings は、意味検索で探せなかった・探し切れなかったことを伝える文を返す。
// どちらも結果だけでは「近い記録が無い」と区別が付かない。
func semanticSearchWarnings(result *semantic_search.Result) []string {
	warnings := []string{}
	for _, condition := range result.EachCondition() {
		warnings = append(warnings, semanticConditionWarnings(mcpQueryPath(condition.Path), condition.Result)...)
	}
	return warnings
}

// semanticConditionWarnings は、1つの条件の semanticSearchWarnings。
func semanticConditionWarnings(queryPath string, result *semantic_search.Result) []string {
	condition := queryPath + ".semantic_text"
	if result.Options.SimilarKyouID != nil {
		condition = queryPath + ".similar_kyou_id"
	}
	switch result.Status {
	case semantic_search.StatusDisabled:
		return []string{condition + ": nothing was searched because searching by meaning is turned off on this gkill server " +
			"(the server config or the --disable_semantic option). Use query.words instead"}
	case semantic_search.StatusModelUnavailable:
		return []string{condition + ": nothing was searched because the model for searching by meaning is not installed " +
			"on this gkill server or could not be loaded. Use query.words instead"}
	case semantic_search.StatusSimilarKyouNotFound:
		return []string{condition + ": nothing was searched because no such record was found (it does not exist or was deleted). This does not mean that nothing is similar"}
	case semantic_search.StatusSimilarKyouNotIndexed:
		return []string{condition + ": nothing was searched because that record is not prepared for searching by meaning yet. " +
			"The user can prepare it with the gkill_server generate_semantic_cache command"}
	case semantic_search.StatusSimilarKyouNotSearchable:
		return []string{condition + ": nothing was searched because that record has no text, file or image to compare (for example a mood value), or not for " + queryPath + ".semantic_targets"}
	}
	warnings := []string{}
	if result.PendingRecords != 0 {
		warnings = append(warnings, fmt.Sprintf("%s: %d record(s) that match the other conditions are not prepared for searching by meaning yet, "+
			"so part or all of their text was not searched. The user can prepare them with the gkill_server generate_semantic_cache command", condition, result.PendingRecords))
	}
	if result.Status == semantic_search.StatusBelowMinScore && result.BestScore != nil {
		warnings = append(warnings, fmt.Sprintf("%s: no record reached the score threshold %v; the closest one scored %v. "+
			"Nothing close enough was found - pass a lower %s.semantic_min_score only to look at what was nearest", condition, result.Options.MinScore, *result.BestScore, queryPath))
	}
	for _, target := range result.Targets {
		if target.Status == semantic_search.StatusModelUnavailable && slices.Contains(result.Options.Targets, target.Target) {
			warnings = append(warnings, fmt.Sprintf("%s.semantic_targets: %q was not searched because its model is not installed on this gkill server", queryPath, target.Target))
		}
	}
	return warnings
}

// semanticSearchMCPDTO は応答の semantic_search を作る。
func semanticSearchMCPDTO(result *semantic_search.Result) *req_res.SemanticSearchMCPDTO {
	dto := &req_res.SemanticSearchMCPDTO{
		Status:           string(result.Status),
		Model:            result.ModelVersion,
		CandidateRecords: result.CandidateRecords,
		PreparedRecords:  result.PreparedRecords,
		PendingRecords:   result.PendingRecords,
		NoTextRecords:    result.NoTextRecords,
		MatchedTexts:     result.MatchedTexts,
		MatchedRecords:   len(result.Matches),
		BestScore:        result.BestScore,
		MinScore:         &result.Options.MinScore,
		TopK:             result.Options.TopK,
		MaxPerText:       result.Options.MaxPerText,
		Diversity:        result.Options.Diversity,
		IsFused:          result.IsFused,
	}
	if result.Conditions != nil {
		// 絞り方は条件ごとに違うので、まとめたほうには載せない
		dto.MinScore = nil
		for _, condition := range result.Conditions {
			conditionDTO := semanticSearchMCPDTO(condition.Result)
			// 組み合わせた後に残った記録の数。Status は、組み合わせる前のその条件の様子
			conditionDTO.MatchedRecords = len(condition.Matches)
			dto.Conditions = append(dto.Conditions, req_res.SemanticConditionMCPDTO{Path: mcpQueryPath(condition.Path), SemanticSearchMCPDTO: *conditionDTO})
		}
		return dto
	}
	// 文しか探していないときは、上の数と同じなので載せない
	hasOthers := slices.ContainsFunc(result.Targets, func(t semantic_search.TargetResult) bool {
		return t.Target != semantic_search.TargetText && (result.Options.Targets != nil || t.PreparedRecords+t.PendingRecords != 0)
	})
	if hasOthers {
		for _, t := range result.Targets {
			dto.Targets = append(dto.Targets, req_res.SemanticTargetMCPDTO{
				Target: string(t.Target), Status: string(t.Status), Model: t.ModelVersion, MinScore: t.MinScore,
				PreparedRecords: t.PreparedRecords, PendingRecords: t.PendingRecords, MatchedRecords: t.MatchedRecords, BestScore: t.BestScore,
			})
		}
	}
	return dto
}

// maxSemanticMatchedTextRunes は semantic_matched_text に載せる文字数。全文は payload / texts にあるので、
// どの部分で当たったかが分かる長さでよい（応答を大きくしない）。
const maxSemanticMatchedTextRunes = 120

// clipSemanticText は、応答に載せる長さまで文を切る。
func clipSemanticText(text string) string {
	if runes := []rune(text); len(runes) > maxSemanticMatchedTextRunes {
		return string(runes[:maxSemanticMatchedTextRunes]) + "…"
	}
	return text
}

// setSemanticMatch は1件の近さ・順位・当たった文を DTO に入れる。
// 組み合わせた条件で、意味検索ではない条件だけに合った記録には、何も入れない。
func setSemanticMatch(dto *req_res.KyouMCPDTO, result *semantic_search.Result, matchedText semantic_search.MatchedText) {
	match, isMatch := result.Matches[dto.ID]
	if !isMatch {
		return
	}
	score := match.Score
	dto.SemanticScore = &score
	dto.SemanticRank = match.Rank
	dto.SemanticMatchedField = matchedText.Field
	dto.SemanticMatchedText = clipSemanticText(matchedText.Text)
	dto.SemanticLocator = matchedText.Locator
	if match.Target != semantic_search.TargetText {
		dto.SemanticTarget = string(match.Target)
	}
	if result.IsFused {
		dto.SemanticFusedRank = match.FusedRank
	}
}

// uniqueStringsInOrder は順序を保って重複を除く。
func uniqueStringsInOrder(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// miProjectionWarning は「mi_create などの名前で絞ったのに for_mi を立てていない」ときの案内を返す。
// 該当しなければ空文字。
//
// Mi の5つの行（mi_create など）は for_mi を立てたときだけ残る（find_filter.go の
// `isMiData := strings.HasPrefix(DataType, "mi") && ForMi`）。立てないと
// compareKyouEntryPriority が代表1件にまとめ、_start 優先→DataType辞書昇順なので
// mi_check < mi_create。しかも MI.IS_CHECKED は NOT NULL で mi_check 行は全 Mi に
// 必ず存在するため、**mi_create はめったに生き残らない**。
// ただし「絶対に出ない」ではない —— CREATE_TIME が期間の中で UPDATE_TIME が期間の外にある Mi
// （作ったあと期間の外で更新したもの）は mi_create が代表として残る。実測でも日付だけの検索に
// mi_create が出る（ある日の本番で、1週間の期間にせいぜい数件）。**「0件だから作っていない」と読ませないこと。**
// data_types は検索のあとに掛けるフィルタなので、既知の値なのに警告ゼロで件数が激減していた
// （実利用レビュー）。
//
// 1件にまとめる処理自体は外さない（外すと通常の検索で1つの Mi が最大5件に増え、
// 全クライアントの件数とページングが変わる）。ForMi を勝手に立てることもしない
// （ForMi は検索対象を Mi/MiReKyou へ**限定**するので、
// data_types:["mi_create","kmemo"] のような指定の kmemo がエラーも出ずに消える）。
func miProjectionWarning(query *find.FindQuery, dataTypes []string) string {
	if query.ForMi {
		return ""
	}
	// 既知の名前（mi_create など）だけを見る。プレフィックスで判定すると、プラグインが使う
	// "mi" 始まりの data_type まで対象になってしまう。
	projections := []string{}
	for _, dataType := range dataTypes {
		if slices.Contains(miProjectionDataTypes, dataType) {
			projections = append(projections, dataType)
		}
	}
	if len(projections) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"data_types has Mi projection(s) %s but query.for_mi is not set. "+
			"Without for_mi the five Mi projections collapse to a single representative per record "+
			"(mi_start wins, then mi_check), so mi_create rarely survives and this filter returns far fewer rows "+
			"than the number of tasks that actually match — a low count here does NOT mean no tasks. "+
			"Set query.for_mi=true together with at least one of include_create_mi / include_check_mi / "+
			"include_limit_mi / include_start_mi / include_end_mi. "+
			"Note for_mi also restricts the search to Mi and MiReKyou, so query it separately from other data_types",
		strings.Join(projections, ", "))
}

// collectMCPUnknownValueWarnings は「綴り違いのフィルタ値が、エラーも出ずに0件になる」問題（指摘 S7）への
// 対策。rep_types / tags / hide_tags / timeis_tags / reps / data_types の各値を既知の値の一覧と比較し、
// 見つからなかった値を警告として列挙する。エラーにはしない（実在するが期間内に該当が無い、
// という正当な0件と同じ場合まで失敗にしないため）。比較用の一覧の取得に失敗したときも
// リクエストは失敗させず、検証をスキップした旨だけ警告する。
func collectMCPUnknownValueWarnings(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery, dataTypes []string) []string {
	warnings := []string{}

	if warning := miProjectionWarning(query, dataTypes); warning != "" {
		warnings = append(warnings, warning)
	}

	if warning := miSortTypeIgnoredWarning(query); warning != "" {
		warnings = append(warnings, warning)
	}
	if warning := forMiWithoutProjectionWarning(query); warning != "" {
		warnings = append(warnings, warning)
	}
	// 一覧は、必要になったときに1回だけ読む
	lists := &mcpKnownNames{
		areAllTagNamesKnown: sync.OnceValue(func() bool { return areAllTagNamesKnown(ctx, repositories, query) }),
		// 検証には対象の生死を問わない一覧を使う。GetAllTagNames は対象が削除済みの
		// タグを除外するので、include_deleted_data で削除済みを開いた検索に
		// 「未知のタグ」という誤った警告が出てしまう。
		tagNames:   sync.OnceValues(func() ([]string, error) { return repositories.GetAllTagNamesIncludingDeletedTargets(ctx) }),
		repNames:   sync.OnceValues(func() ([]string, error) { return repositories.GetAllRepNames(ctx) }),
		boardNames: sync.OnceValues(func() ([]string, error) { return repositories.MiReps.GetBoardNames(ctx) }),
	}
	query.Walk(func(path string, condition *find.FindQuery) {
		for _, warning := range unknownValuesInCondition(ctx, repositories, mcpQueryPath(path), condition, lists) {
			// 一覧を読めなかったことは、条件の数だけ繰り返さない
			if !slices.Contains(warnings, warning) {
				warnings = append(warnings, warning)
			}
		}
	})

	return append(warnings, unknownDataTypeWarnings(repositories, dataTypes)...)
}

// mcpKnownNames は、綴り違いを見分けるための名前の一覧。
type mcpKnownNames struct {
	// areAllTagNamesKnown は、検索全体に書かれたタグ名が全部実在すると、tagNames を読まずに分かったか。
	// tagNames は全部の名前を1つずつ調べるので、先にこちらを見る。
	areAllTagNamesKnown func() bool
	tagNames            func() ([]string, error)
	repNames            func() ([]string, error)
	boardNames          func() ([]string, error)
}

// mcpTagField は、タグ名を書く欄の名前と、そこに書かれたうち実在するかを確かめる名前。
type mcpTagField struct {
	name     string
	tagNames []string
}

// mcpTagFieldsOf は、1つの条件（and / or の中は見ない）の、タグ名を書く欄を返す。
// 「タグなし」（api.NoTags）は tags と timeis_tags でだけ特別な意味を持つので、その2つからは除く。
func mcpTagFieldsOf(query *find.FindQuery) []mcpTagField {
	withoutNoTags := func(tagNames []string) []string {
		return slices.DeleteFunc(slices.Clone(tagNames), func(tagName string) bool { return tagName == api.NoTags })
	}
	return []mcpTagField{
		{"tags", withoutNoTags(query.Tags)},
		{"hide_tags", query.HideTags},
		{"timeis_tags", withoutNoTags(query.TimeIsTags)},
	}
}

// maxMCPTagNamesForIndexLookup は、タグ名を1つずつ索引で引いて確かめる名前の数の上限（1リクエストの合計）。
// 超えたら一覧を1回読むほうに任せる。
//
// 値も考え方も検索のタグの絞り込みの上限（api の maxTagNamesForSQLFilter）と同じだが、別の定数にしてある。
// あちらは超えると名前の比べ方が変わるので動かせない（ADR-0103）。こちらはどちらで確かめても同じ警告になる。
const maxMCPTagNamesForIndexLookup = 32

// areAllTagNamesKnown は、query（and / or の中も含む）に書かれたタグ名が全部実在することを、名前ごとに索引で引いて確かめる。
//
// false は「実在しない」ではなく「ここでは確かめられなかった」（TagRepositories.HasLiveTagNamed）。
// 呼び出し側は、今までどおりタグ名の一覧（GetAllTagNamesIncludingDeletedTargets）と比べる。
// 警告を出すかどうかも文も、一覧と比べる側だけで決める。
func areAllTagNamesKnown(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) bool {
	// 同じ名前は、いくつの条件に書かれていても1回だけ引く。一覧と比べるときと同じく、大文字と小文字は区別しない
	seen := map[string]struct{}{}
	tagNames := []string{}
	query.Walk(func(_ string, condition *find.FindQuery) {
		for _, field := range mcpTagFieldsOf(condition) {
			for _, tagName := range field.tagNames {
				lowerName := strings.ToLower(tagName)
				if _, ok := seen[lowerName]; ok {
					continue
				}
				seen[lowerName] = struct{}{}
				tagNames = append(tagNames, tagName)
			}
		}
	})
	if len(tagNames) == 0 {
		return true
	}
	// 名前の索引があるのはキャッシュ rep だけ（--cache_in_memory=false では、名前1つごとに全行を調べることになる）
	if repositories.CachedReps.Tag == nil || len(tagNames) > maxMCPTagNamesForIndexLookup {
		return false
	}
	for _, tagName := range tagNames {
		isKnown, err := repositories.TagReps.HasLiveTagNamed(ctx, tagName)
		if err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at find tag by name, checking against all tag names instead", "error", fmt.Sprintf("%q", err))
			return false
		}
		if !isKnown {
			return false
		}
	}
	return true
}

// unknownValuesInCondition は、1つの条件（and / or の中は見ない）の collectMCPUnknownValueWarnings。
// queryPath は条件の場所（"query" や "query.or[0]"）。
func unknownValuesInCondition(ctx context.Context, repositories *reps.GkillRepositories, queryPath string, query *find.FindQuery, lists *mcpKnownNames) []string {
	warnings := []string{}
	if warning := partialMapFilterWarning(queryPath, query); warning != "" {
		warnings = append(warnings, warning)
	}
	warnings = append(warnings, unknownMiBoardNameWarnings(queryPath, query, lists)...)

	for _, repType := range query.RepTypes {
		if !find.IsKyouRepType(repType) {
			warnings = append(warnings, fmt.Sprintf("unknown rep_type %q%s (valid values: %s; plugin records are matched via query.reps or data_types, not rep_types)", repType, inCondition(queryPath), strings.Join(find.KyouRepTypes, ", ")))
		}
	}

	tagFields := mcpTagFieldsOf(query)
	hasTagNames := slices.ContainsFunc(tagFields, func(field mcpTagField) bool { return len(field.tagNames) != 0 })
	if hasTagNames && !lists.areAllTagNamesKnown() {
		allTagNames, err := lists.tagNames()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("could not validate tag names against the tag list: %v", err))
		} else {
			knownTags := make(map[string]struct{}, len(allTagNames))
			for _, tagName := range allTagNames {
				knownTags[strings.ToLower(tagName)] = struct{}{}
			}
			for _, field := range tagFields {
				for _, tagName := range field.tagNames {
					if _, ok := knownTags[strings.ToLower(tagName)]; !ok {
						warnings = append(warnings, fmt.Sprintf("unknown tag %q in %s.%s (no tag with this name exists)", tagName, queryPath, field.name))
					}
				}
			}
		}
	}

	if len(query.Reps) > 0 {
		allRepNames, err := lists.repNames()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("could not validate rep names against the rep list: %v", err))
		} else {
			knownReps := make(map[string]struct{}, len(allRepNames))
			for _, repName := range allRepNames {
				knownReps[repName] = struct{}{}
			}
			for _, repName := range query.Reps {
				if _, ok := knownReps[repName]; ok {
					continue
				}
				if hint := nonKyouPluginHint(repositories, repName); hint != "" {
					warnings = append(warnings, fmt.Sprintf("unknown rep %q in %s.reps: %s", repName, queryPath, hint))
					continue
				}
				if hint := pluginManifestRepNameHint(ctx, repositories, repName); hint != "" {
					warnings = append(warnings, fmt.Sprintf("unknown rep %q in %s.reps: %s", repName, queryPath, hint))
					continue
				}
				warnings = append(warnings, fmt.Sprintf("unknown rep %q in %s.reps (rep names are case-sensitive; list them with gkill_get_rep_infos)", repName, queryPath))
			}
		}
	}

	return warnings
}

// inCondition は、文の中で条件の場所を示す言葉を返す。いちばん外側なら空。
func inCondition(queryPath string) string {
	if queryPath == "query" {
		return ""
	}
	return " in " + queryPath
}

// unknownDataTypeWarnings は、data_types のうち、どの記録にも無い値を警告にする。
func unknownDataTypeWarnings(repositories *reps.GkillRepositories, dataTypes []string) []string {
	warnings := []string{}
	if len(dataTypes) > 0 {
		known := knownMCPDataTypes(repositories)
		for _, dataType := range dataTypes {
			if _, ok := known[dataType]; ok {
				// 既知でも、そのプラグインがまだ1件も取り込めていなければ0件は確定する。
				// 「該当なし」と「プラグインが動いていない」が区別できないままだった
				// （Claude.ai プラグインがデータソース欠如で失敗中に、
				// data_types:["claude_conversation"] が0件・警告なしで返っていた。
				// 実利用レビュー）。
				if hint := emptyPluginIndexHint(repositories, dataType); hint != "" {
					warnings = append(warnings, hint)
				}
				continue
			}
			if hint := nonKyouPluginHint(repositories, dataType); hint != "" {
				warnings = append(warnings, fmt.Sprintf("unknown data_type %q: %s", dataType, hint))
				continue
			}
			warnings = append(warnings, fmt.Sprintf("unknown data_type %q (built-in projections plus plugin data types; list plugin types with gkill_get_plugin_list)", dataType))
		}
	}

	return warnings
}

// livePlayingTimeIsCandidates は付随 TimeIs の候補から削除済みを除外する。
//
// **削除済みの除外はここでしか行われない。** FindLatestTimeIsOverlapping は削除済みの打刻も返す。
// gkill で削除済みを除外しているのは find_filter.go の Kyou 集約だけで、
// 付随 TimeIs の経路はそこを通らない（Web はクライアントが playing_time 検索を投げ、
// 共有ページは FindFilter.FindKyous を通るので、どちらも除外されている。独自スキャンはMCPだけ）。
//
// 除外しないと「終了記録ごと消した未終了の打刻」が、開始時刻以降のあらゆる記録へ
// 永久に付く。timeIsCoversMoment が EndTime==nil を「まだ走っている」と扱うためで、
// 削除されたことは EndTime には現れない。
//
// find_filter.go の「IsDeleted は使わないこと」は *FindQuery のフラグとして* 使うなという意味
// （git_commit_log が IsDeleted=true を「削除済みのみ検索」の逆の意味で読むため）。
// レコードの .IsDeleted を読むのは同ファイルの削除済み除外が現にやっていること。
// 受け取るのは、ID ごとに最新バージョン1件へまとめた後のもの。
func livePlayingTimeIsCandidates(found []reps.TimeIs) []reps.TimeIs {
	live := make([]reps.TimeIs, 0, len(found))
	for _, timeis := range found {
		if timeis.IsDeleted {
			continue
		}
		live = append(live, timeis)
	}
	return live
}

// relatedTimeRange は記録の関連時刻の最小と最大を返す。1件以上渡すこと。
// 並び順は sort_type で変わるので、先頭と末尾では決められない。
func relatedTimeRange(kyous []reps.Kyou) (from time.Time, to time.Time) {
	from, to = kyous[0].RelatedTime, kyous[0].RelatedTime
	for _, kyou := range kyous[1:] {
		if kyou.RelatedTime.Before(from) {
			from = kyou.RelatedTime
		}
		if kyou.RelatedTime.After(to) {
			to = kyou.RelatedTime
		}
	}
	return from, to
}

// timeIsCoversMoment は、その瞬間にこの打刻が走っていたかを返す。
// EndTime が nil の打刻は「まだ終わっていない」ので開始時刻より後をすべて覆う。
// 判定の意味は playing_time の SQL（START_TIME <= ? AND (? <= END_TIME OR END_TIME IS NULL)）
// と揃えてある。違うのは削除済みの扱いだけで、それは呼び出し前に
// livePlayingTimeIsCandidates が除外する。
func timeIsCoversMoment(timeis reps.TimeIs, moment time.Time) bool {
	// SQL は両端を含む(>= と <=)ので、ここも含める。排他にすると、
	// 打刻と同じ時刻に書かれた記録(KFTL で打刻と本文を一度に書いたときなど)が
	// playing_time では出るのにここでは付かない、という食い違いになる。
	if moment.Before(timeis.StartTime) {
		return false
	}
	if timeis.EndTime == nil {
		return true
	}
	return !moment.After(*timeis.EndTime)
}

// partialMapFilterWarning は地図条件の3値（map_latitude / map_longitude / map_radius）が揃っていない
// ときの案内を返す。該当しなければ空文字。
//
// FindQuery.HasMapFilter は3値が全部非 nil のときだけ true で、欠けると地図条件ごと**エラーを出さずに無視**される
// （map_latitude だけ渡しても通常検索と同じ件数が返る。実利用報告）。MCP（Node）は入口で
// 拒否するので、ここは API を直接呼び出す経路のための確認。単位（メートル）もここで言う。
func partialMapFilterWarning(queryPath string, query *find.FindQuery) string {
	if query == nil || query.HasMapFilter() {
		return ""
	}
	present := []string{}
	missing := []string{}
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{"map_latitude", query.MapLatitude},
		{"map_longitude", query.MapLongitude},
		{"map_radius", query.MapRadius},
	} {
		if field.value != nil {
			present = append(present, field.name)
		} else {
			missing = append(missing, field.name)
		}
	}
	if len(present) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"%s.%s is set but %s.%s is missing, so the map filter is NOT applied (it activates only with all three of "+
			"map_latitude, map_longitude and map_radius; map_radius is in meters). The result is the search without the location condition",
		queryPath, strings.Join(present, " / "), queryPath, strings.Join(missing, " / "))
}

// unknownMiBoardNameWarnings は query.mi_board_name がボード一覧に無いときの案内を返す。
//
// tags / reps / rep_types / data_types には未知値の警告があるのにボード名だけ無く、綴り違いが
// 警告ゼロで 0 件になっていた（実利用報告）。比較は完全一致（ボード名は大文字小文字を区別する）。
// 一覧の取得に失敗したときはリクエストを失敗させず、検証を飛ばした旨だけ返す。
func unknownMiBoardNameWarnings(queryPath string, query *find.FindQuery, lists *mcpKnownNames) []string {
	if query == nil || query.MiBoardName == nil || *query.MiBoardName == "" {
		return nil
	}
	boardNames, err := lists.boardNames()
	if err != nil {
		return []string{fmt.Sprintf("could not validate mi_board_name against the board list: %v", err)}
	}
	if slices.Contains(boardNames, *query.MiBoardName) {
		return nil
	}
	return []string{fmt.Sprintf("unknown mi_board_name %q%s (no board with this name exists; board names are case-sensitive — list them with gkill_get_mi_board_list)", *query.MiBoardName, inCondition(queryPath))}
}

// pluginManifestRepNameHint は query.reps の値が「プラグインの manifest の rep_name」に一致するが、
// そのプラグインの記録が別の rep 名（get_rep_name が返す値）を使っているときの案内を返す。
// 一致しなければ空文字。
//
// zip の Git リポジトリをまとめるプラグインは manifest に "ArchivedGit" と書きつつ、Kyou の rep_name は
// リポジトリ名。gkill_get_plugin_list の rep_name をそのまま query.reps へ渡すと必ず 0 件だった（実利用報告）。
// 綴りは合っているので「綴りを確かめろ」では直せない —— 使う値がどこにあるかを具体的に示す。
func pluginManifestRepNameHint(ctx context.Context, repositories *reps.GkillRepositories, value string) string {
	for _, pluginRep := range repositories.PluginReps {
		manifest := pluginRep.GetManifest()
		if manifest.RepName != value || !manifest.EmitsKyouOrDefault() {
			continue
		}
		repNames, err := pluginRep.GetRepNames(ctx)
		if err != nil {
			return fmt.Sprintf("%q is the manifest name of plugin %q, not a searchable rep name; its records use the rep names listed in gkill_get_plugin_list rep_names[] (gkill_get_rep_infos plugins[] lists them too)", value, manifest.Name)
		}
		if len(repNames) == 0 {
			return fmt.Sprintf("%q is the manifest name of plugin %q, not a searchable rep name; the plugin has declared no rep names yet (its index is probably not built), so it currently matches nothing", value, manifest.Name)
		}
		return fmt.Sprintf("%q is the manifest name of plugin %q, not a searchable rep name; its records use %d rep name(s) listed in gkill_get_plugin_list rep_names[] (e.g. %q)", value, manifest.Name, len(repNames), repNames[0])
	}
	return ""
}
