package api

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

// tagCollectionPlan は、1回の検索で記録の絞り込みに使うタグを、いつ・どう読むか。
//
// 「いつ読むか」を決めるのはここだけにする。本検索の前に読む側と後に読む側で別々に条件を書くと、
// 食い違ったときにどちらも読まず、エラーも出ないまま、タグで絞った検索が0件になったり、
// タグの付いた記録が「タグなし」に見えたりする。
type tagCollectionPlan struct {
	needMatchTags     bool // クエリのタグ名に一致するタグ（MatchTags）
	needRelatedTagIDs bool // タグが1つでも付いている ID の集合（RelatedTagIDs）
	needHideTags      bool // 強制非表示タグ（AllHideTagsWhenUnchecked）

	queryTagNames []string
	hideTagNames  []string

	// readsAllTags は、名前で絞らずに全部のタグを読んで Go で比べるか（maxTagNamesForSQLFilter）。
	readsAllTags bool
	// isAfterMainSearch は、本検索の後に、残った記録に付いたタグだけを読むか（ADR-0138）。
	isAfterMainSearch bool
}

// isNeeded は、読むタグがあるかを返す。
func (p tagCollectionPlan) isNeeded() bool {
	return p.needMatchTags || p.needRelatedTagIDs || p.needHideTags
}

func planTagCollection(query *find.FindQuery, tagReps reps.TagRepositories) tagCollectionPlan {
	plan := tagCollectionPlan{
		needMatchTags:     query.Tags != nil,
		needRelatedTagIDs: containsNoTags(query.Tags) || (query.HasTimeIsFilter() && containsNoTags(query.TimeIsTags)),
		// hide_tags はタグ絞り込み(tags/timeis_tags)の有無と独立に働く。
		// 以前は「タグ絞り込みを使うときだけ」収集しており、hide_tags 単独指定が
		// エラーも警告も出さずに無視されていた（指摘 S4）。
		// 経緯と却下案: documents/adr/0109-hide-tags-standalone.md
		needHideTags: len(query.HideTags) != 0,
		// 同じ名前を何度も比べない
		queryTagNames: uniqueStrings(query.Tags),
		hideTagNames:  uniqueStrings(query.HideTags),
	}
	// 「タグなし」のために全部のタグを読むなら、名前の比較もそこからやったほうが安い。
	// 読まないなら、引く名前が少ないうちはSQLに絞らせたほうが安い
	plan.readsAllTags = plan.needRelatedTagIDs || len(plan.queryTagNames)+len(plan.hideTagNames) > maxTagNamesForSQLFilter
	// 打刻の条件があるときは、本検索より前に打刻をタグで絞るので、後に回せない
	plan.isAfterMainSearch = plan.readsAllTags && !query.HasTimeIsFilter() && tagReps.CanLookUpByTarget()
	return plan
}
