package main

import (
	"strings"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// messageQuery は GetRecords の SQL に渡す絞り込み。ゼロ値は「全件・本文も読む」。
//
// SQL は読む量を減らすだけで、最終の判定は kyousOfRecords（Go）が行う（ADR-0117）。
// どの条件も、Go の判定が残すものを SQL が除外しないように作る:
//   - 期間は秒の整数で比べる。開始は秒未満を切り捨てるので、境界では多めに読むだけ
//   - ID は gkill の FindQuery.IDs（ADR-0318）。nil は指定なし、[] は0件。maxSQLIDs を超える指定は SQL に載せない
//   - 語（肯定語・除外語）が無ければ、「いいね」以外の本文を読まない。語が無ければ MatchText は常に true で、
//     Kyou を作るのに本文は使わない。除外語だけの検索は本文が要るので読む
type messageQuery struct {
	start    *time.Time
	end      *time.Time
	ids      []string
	skipText bool
}

// messageQueryOf は gkill から来た検索条件を、GetRecords の絞り込みにする。
func messageQueryOf(q sdk.Query) messageQuery {
	return messageQuery{
		start:    q.CalendarStartTime,
		end:      q.CalendarEndTime,
		ids:      q.IDs,
		skipText: !q.Matcher().HasWords(),
	}
}

// maxSQLIDs は ID を IN 句に載せる上限。gkill は IDs を4000件ずつに分けて送る
// （dao/reps/repositories.go の maxIDsPerFindQuery。コード由来）。それを超える指定が来たら
// SQL には載せず Go の判定だけで絞る（SQLite の変数の数の上限に当てないため）。
const maxSQLIDs = 4000

// matchesNothing は SQL を実行しなくても0件と分かるとき true（IDs が []）。
func (mq messageQuery) matchesNothing() bool {
	return mq.ids != nil && len(mq.ids) == 0
}

// where は " WHERE ..." の句（条件が無ければ空）とその引数を返す。
func (mq messageQuery) where(timeColumn string, idColumn string) (string, []any) {
	conditions := []string{}
	args := []any{}
	if mq.start != nil {
		conditions = append(conditions, timeColumn+" >= ?")
		args = append(args, mq.start.Unix())
	}
	if mq.end != nil {
		conditions = append(conditions, timeColumn+" <= ?")
		args = append(args, mq.end.Unix())
	}
	if mq.ids != nil && len(mq.ids) <= maxSQLIDs {
		conditions = append(conditions, idColumn+" IN ("+inPlaceholders(len(mq.ids))+")")
		for _, id := range mq.ids {
			args = append(args, id)
		}
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

// inPlaceholders は SQL の IN 句の "?, ?, ?" を n 個ぶん作る。
func inPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
