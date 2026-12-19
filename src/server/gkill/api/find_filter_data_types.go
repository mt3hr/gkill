package api

// data_types による検索対象 rep の絞り込み（MCP の gkill_get_kyous だけが使う）。
//
// MCP の data_types は検索結果に後から掛ける絞り込み（applyMCPDataTypesFilter）で、
// 以前は git の記録だけ欲しくても kmemo・IDF・ReKyou（→実データrepへのワード委譲）・
// プラグイン（stdio）まで全部検索してから捨てていた。ここでは「その data_type を
// 1件も出しえない rep」を検索の前に MatchReps から外す。あとの絞り込みは残すので、
// 返る記録は変わらない（外した rep の結果は、どのみちあとの処理で全部捨てられていた）。
//
// 迷ったら外さない規則（どれかに当たれば外さない）:
//   - FindQuery.RepSelectionDataTypes が nil（MCP 以外・data_types 未指定）
//   - 要求に、どの rep も出すと予測できない値が混ざる（綴り違い・manifest に無いプラグインの値）
//   - rep 名がこの表に無い rep（新しい種類の rep を足して表を直し忘れても、検索から消えない）
//   - manifest の data_type が空のプラグイン（出す値が分からない）
//
// rep_types（Web の Mi 画面が頼る和集合の指定）の意味は変えない。絞り込むのは選択の後の MatchReps だけ。
//
// 経緯・却下案: documents/adr/0116-prune-reps-by-mcp-data-types.md

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// repTypeEmittableEntities は rep 種別（find.KyouRepTypes。RepsOfKyouRepType の振り分け）ごとに、
// その種別の rep が検索結果に出す記録のエンティティ名。data_type への展開は find.DataTypesOfEntity。
//
// find.KyouRepTypes の全値がここにあることを TestRepTypeEmittableEntitiesCoversKyouRepTypes が固定する
// （種別を足したらここにも足すこと。足し忘れは「表に無い rep は外さない」ので結果は正しいままだが、絞り込みの効果が無くなる）。
// 型別アダプタ（プラグインの kmemo 等）も各種別の一覧に入るので、ここでその種別として扱われる。
var repTypeEmittableEntities = map[string]string{
	"kmemo":          "kmemo",
	"kc":             "kc",
	"urlog":          "urlog",
	"timeis":         "timeis",
	"mi":             "mi",
	"nlog":           "nlog",
	"lantana":        "lantana",
	"rekyou":         "rekyou",
	"mirekyou":       "mirekyou",
	"directory":      "idf",
	"git_commit_log": "git_commit_log",
}

// repEmittableDataTypes は「rep 名 → その名前の rep が検索結果に出しうる data_type の集合」を返す。
// 値が nil の rep 名は「出しうる値が分からない」（外さない）。
//
// MatchReps のキーは各 rep の GetRepName なので、同じ値で引く。同名の rep が複数あれば出しうる値を合わせる
// （合わせても「出しうる」が広がるだけなので、外しすぎにはならない）。
func repEmittableDataTypes(ctx context.Context, repositories *reps.GkillRepositories) (map[string]map[string]struct{}, error) {
	byRepName := map[string]map[string]struct{}{}
	unknownRepNames := map[string]struct{}{}
	add := func(rep reps.Repository, dataTypes []string) error {
		repName, err := rep.GetRepName(ctx)
		if err != nil {
			return err
		}
		set, exist := byRepName[repName]
		if !exist {
			set = map[string]struct{}{}
			byRepName[repName] = set
		}
		for _, dataType := range dataTypes {
			set[dataType] = struct{}{}
		}
		return nil
	}

	for _, repType := range find.KyouRepTypes {
		entity, ok := repTypeEmittableEntities[repType]
		if !ok {
			continue
		}
		dataTypes := find.DataTypesOfEntity(entity)
		for _, rep := range RepsOfKyouRepType(repositories, repType) {
			if err := add(rep, dataTypes); err != nil {
				return nil, fmt.Errorf("error at get rep name of %s rep: %w", repType, err)
			}
		}
	}

	// プラグイン本体の rep（Reps に入るもの）。出す記録の data_type は manifest の仕様で決まっていて、
	// 型別データを出さないものは data_type、出すものは provides の各種類の値
	// （PluginManifest.DataType / Provides の説明）。両方を足しておく。
	for _, pluginRep := range repositories.PluginReps {
		manifest := pluginRep.GetManifest()
		if !manifest.EmitsKyouOrDefault() {
			continue
		}
		dataTypes := []string{}
		if manifest.DataType != "" {
			dataTypes = append(dataTypes, manifest.DataType)
		}
		for _, kind := range manifest.Provides {
			if kind.IsTyped() {
				dataTypes = append(dataTypes, find.DataTypesOfEntity(string(kind))...)
			}
		}
		if err := add(pluginRep, dataTypes); err != nil {
			return nil, fmt.Errorf("error at get rep name of plugin rep %q: %w", manifest.Name, err)
		}
		if manifest.DataType == "" {
			repName, _ := pluginRep.GetRepName(ctx)
			unknownRepNames[repName] = struct{}{}
		}
	}

	for repName := range unknownRepNames {
		byRepName[repName] = nil
	}
	return byRepName, nil
}

// pruneMatchRepsByDataTypes は FindQuery.RepSelectionDataTypes に1つも当たらない rep を MatchReps から外す。
// 何を外さないかはファイル冒頭。外した rep の数を返す（ログ用）。
//
// 判定に失敗したら（rep 名が取れない）外さずに検索を続ける。この絞り込みは速さのためだけのもので、
// 結果はあとの data_types の絞り込みが決めるので、ここで検索を失敗させる理由が無い。
func pruneMatchRepsByDataTypes(ctx context.Context, findCtx *FindKyouContext) int {
	requested := findCtx.ParsedFindQuery.RepSelectionDataTypes
	if requested == nil {
		return 0
	}
	emittable, err := repEmittableDataTypes(ctx, findCtx.Repositories)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "skip pruning reps by data types", "error", err)
		return 0
	}

	known := map[string]struct{}{}
	for _, dataTypes := range emittable {
		for dataType := range dataTypes {
			known[dataType] = struct{}{}
		}
	}
	for _, dataType := range requested {
		if _, ok := known[dataType]; !ok {
			return 0
		}
	}

	pruned := 0
	for repName := range findCtx.MatchReps {
		dataTypes, classified := emittable[repName]
		if !classified || dataTypes == nil {
			continue
		}
		if emitsAny(dataTypes, requested) {
			continue
		}
		delete(findCtx.MatchReps, repName)
		pruned++
	}
	return pruned
}

func emitsAny(dataTypes map[string]struct{}, requested []string) bool {
	for _, dataType := range requested {
		if _, ok := dataTypes[dataType]; ok {
			return true
		}
	}
	return false
}
