package api

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

// 期間の端で実行中だった打刻を、一覧の記録に付けてよいかを決める。共有ページと HTML 出力が使う。
//
// この打刻は期間より前に始まっているので、検索条件のまま探すと期間に合わず1件も見つからない。そこで、
// 期間と時間帯は**付ける先の記録の時刻**で、タグは打刻そのもので見る。期間ごとにタグの違う条件を or でつないだときも、
// その記録の期間の条件だけが効く。
//
// 仕様と却下案: documents/adr/0727-attached-timeis-only-what-the-page-shows.md

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
)

// PlayingTimeIsFilter は、打刻 id を、時刻 at の記録に付けてよいかを返す。
type PlayingTimeIsFilter func(id string, at time.Time) bool

type playingTimeIsFilterBuilder struct {
	findFilter      *FindFilter
	userID          string
	device          string
	gkillDAOManager *dao.GkillDAOManager
	ids             []string
}

// NewPlayingTimeIsFilter は、ids の打刻を findQuery で選ぶ PlayingTimeIsFilter を作る。
//
// Not の外の条件は、タグと非表示のタグだけを見る。語や記録保管場所は「一覧に出す記録」を選ぶ条件で、効かせると、
// メモだけを選んだ共有に打刻が1件も付かなくなる。Not を付けた条件は「除く」という指定なので、全部の欄を見る。
func (f *FindFilter) NewPlayingTimeIsFilter(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findQuery *find.FindQuery, ids []string) (PlayingTimeIsFilter, error) {
	builder := &playingTimeIsFilterBuilder{findFilter: f, userID: userID, device: device, gkillDAOManager: gkillDAOManager, ids: ids}
	filter, err := builder.build(ctx, findQuery.WithNormalizedWords(), false)
	if err != nil {
		return nil, fmt.Errorf("error at build playing timeis filter: %w", err)
	}
	return filter, nil
}

func (b *playingTimeIsFilterBuilder) build(ctx context.Context, query *find.FindQuery, isNegated bool) (PlayingTimeIsFilter, error) {
	own := tagConditionOf(query)
	if isNegated {
		own = conditionOfTimeIsItself(query)
	}
	matchesOwn, err := b.findIDs(ctx, own)
	if err != nil {
		return nil, err
	}
	passesTime := newTimeFilter(query)

	buildAll := func(children []find.FindQuery) ([]PlayingTimeIsFilter, error) {
		filters := make([]PlayingTimeIsFilter, 0, len(children))
		for i := range children {
			filter, err := b.buildChild(ctx, query, &children[i], isNegated)
			if err != nil {
				return nil, err
			}
			filters = append(filters, filter)
		}
		return filters, nil
	}
	ands, err := buildAll(query.And)
	if err != nil {
		return nil, err
	}
	ors, err := buildAll(query.Or)
	if err != nil {
		return nil, err
	}
	return func(id string, at time.Time) bool {
		matches := func(filter PlayingTimeIsFilter) bool { return filter(id, at) }
		return passesTime(at) && matchesOwn(id) &&
			!slices.ContainsFunc(ands, func(filter PlayingTimeIsFilter) bool { return !matches(filter) }) &&
			(len(ors) == 0 || slices.ContainsFunc(ors, matches))
	}, nil
}

func (b *playingTimeIsFilterBuilder) buildChild(ctx context.Context, parent *find.FindQuery, child *find.FindQuery, isNegated bool) (PlayingTimeIsFilter, error) {
	if !child.Not {
		return b.build(ctx, parent.ConditionInside(child), isNegated)
	}
	excluded, err := b.build(ctx, parent.ConditionInside(child.PositiveCondition()), true)
	if err != nil {
		return nil, err
	}
	// 非表示のタグは、検索（combinationSearch.exclude）と同じく裏返さない
	isVisible, err := b.findIDs(ctx, &find.FindQuery{HideTags: child.HideTagsInAny()})
	if err != nil {
		return nil, err
	}
	return func(id string, at time.Time) bool { return isVisible(id) && !excluded(id, at) }, nil
}

// findIDs は、condition に合う打刻かどうかを返す関数を作る。nil は、どの打刻も合わない条件。
func (b *playingTimeIsFilterBuilder) findIDs(ctx context.Context, condition *find.FindQuery) (func(id string) bool, error) {
	if condition == nil {
		return func(string) bool { return false }, nil
	}
	if !condition.HasOwnFilter() && condition.IDs == nil && !condition.IsImageOnly {
		return func(string) bool { return true }, nil
	}
	query := *condition
	query.IDs = find.IntersectIDs(condition.IDs, b.ids)
	query.OnlyLatestData = true
	kyous, _, err := b.findFilter.FindKyous(ctx, b.userID, b.device, b.gkillDAOManager, &query)
	if err != nil {
		return nil, err
	}
	found := make(map[string]struct{}, len(kyous))
	for i := range kyous {
		found[kyous[i].ID] = struct{}{}
	}
	return func(id string) bool {
		_, exist := found[id]
		return exist
	}, nil
}

func tagConditionOf(query *find.FindQuery) *find.FindQuery {
	return &find.FindQuery{Tags: query.Tags, TagsAnd: query.TagsAnd, HideTags: query.HideTags}
}

// conditionOfTimeIsItself は、Not の中の条件から、打刻そのものを調べる欄だけを取り出す。期間と時間帯は記録の時刻で見るので外す。
// 打刻には当てはまらない条件なら nil を返す。
func conditionOfTimeIsItself(query *find.FindQuery) *find.FindQuery {
	if query.ForMi && (query.MiBoardName != nil || query.MiCheckState != "" && query.MiCheckState != find.All) {
		return nil
	}
	own := query.OwnCondition()
	own.ForMi = false
	own.CalendarStartTime, own.CalendarEndTime = nil, nil
	own.PeriodOfTimeStartTimeSecond, own.PeriodOfTimeEndTimeSecond, own.PeriodOfTimeWeekOfDays = nil, nil, nil
	if query.HasSemanticFilter() && !own.HasOwnFilter() {
		// 意味検索だけの条件は、打刻では調べない。外したまま使うと「全部を除く」になる
		return nil
	}
	return own
}
