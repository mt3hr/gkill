package api

import (
	"maps"
	"slices"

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
	// isForTimeIs は、記録ではなく、見つけた打刻を絞るためのタグか（forTimeIs）。
	isForTimeIs bool
	// canNarrowMainSearch は、名前が一致したタグの付いた記録だけを本検索で調べてよいか（ADR-0138）。
	canNarrowMainSearch bool
}

// maxTagTargetsToNarrowMainSearch は、本検索で調べる記録をタグの付け先に狭めるときの、記録の数の上限。
// 1回の SQL で渡せる ID の数（reps の maxIDsPerFindQuery）と同じ。超えると、全部の rep へ何度も問い合わせることになる。
const maxTagTargetsToNarrowMainSearch = 4000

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
	// 語・期間・時間帯で絞る検索は、本検索がもう索引で絞れている。
	// 「タグなし」は、タグの付いていない記録も探すので狭められない。mi と「その時刻に動いていた打刻」は、代表の行の選び方が別なので狭めない
	plan.canNarrowMainSearch = plan.needMatchTags && !plan.isAfterMainSearch && !containsNoTags(query.Tags) &&
		!query.HasWordFilter() && !query.HasCalendarFilter() && !query.HasPeriodOfTimeFilter() &&
		!query.ForMi && query.PlayingTime == nil
	return plan
}

// forTimeIs は、打刻だけを選ぶとき（位置情報の絞り込み）の読み方を返す。findTimeIs の後に読む。
// 記録を選ばないので、見つけた打刻に付いたタグだけで足りる。全部のタグを読むと、地図の表示のたびに（「訪問」では月ごとに）数秒かかる。
//
// 付け先から引けるなら、比べる名前が少なくても SQL に名前を渡さない。記録の検索は、画面の条件のタグの数も足して
// 読み方を決めるので、ほとんどの場合に Go で比べる。プラグインのタグの名前を gkill で変えたとき、SQL だけは変える前の名前で当てる。
func (p tagCollectionPlan) forTimeIs(tagReps reps.TagRepositories) tagCollectionPlan {
	p.isForTimeIs = true
	p.isAfterMainSearch = tagReps.CanLookUpByTarget()
	p.readsAllTags = p.readsAllTags || p.isAfterMainSearch
	return p
}

// narrowMainQuery は、本検索へ渡す条件を返す。狭められるときは、IDs を matchTags の付け先だけにしたコピーを返す。
//
// AND でも OR でも、返す記録には matchTags のどれかが付いている（名前が一致したタグの無い記録は filterTagsKyous が必ず除く）ので、
// 先に狭めても結果は変わらない。
func (p tagCollectionPlan) narrowMainQuery(query *find.FindQuery, matchTags map[string]reps.Tag) *find.FindQuery {
	if !p.canNarrowMainSearch {
		return query
	}
	targetIDs := make(map[string]struct{}, len(matchTags))
	for _, tag := range matchTags {
		targetIDs[tag.TargetID] = struct{}{}
	}
	if len(targetIDs) > maxTagTargetsToNarrowMainSearch {
		return query
	}
	narrowed := *query
	// 付け先が無いときも、nil（指定なし）ではなく空（0件）を渡す
	narrowed.IDs = find.IntersectIDs(query.IDs, slices.AppendSeq([]string{}, maps.Keys(targetIDs)))
	// もとから1件だけを指定していたら、狭めても ID の指定のまま
	narrowed.IsIDsNarrowedByTags = len(query.IDs) != 1
	return &narrowed
}
