package main

import (
	"strings"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// messageQuery は GetMessages の SQL に渡す絞り込み。ゼロ値は「全件・本文も読む」（以前の GetMessages と同じ）。
//
// SQL は読む量を減らすだけで、最終の判定は kyousOfMessages（Go）が今までどおり同じ式で行う。
// 以前は検索のたびに全メッセージの本文を読んでから Go で絞っていて、語の無い検索（地図・期間だけ）でも
// 本文を全部読んでいた。どの条件も、Go の判定が残すものを SQL が除外しない（上位集合になる）ように作る:
//   - 期間は秒の整数で比べる。開始は秒未満を切り捨てるので、境界では多めに読むだけ
//   - 関連時刻 0 の行を Go は西暦1年として扱う（unixToTimeFromCache）。終了が1970年より前だと
//     SQL では 0 の行が除外されてしまうので、そのときは終了の条件を SQL に載せない
//   - ID は gkill の FindQuery.IDs（ADR-0318）。nil は指定なし、[] は0件。maxSQLIDs を超える指定は SQL に載せない
//   - 語（肯定語・除外語）が無ければ本文とタイトルを読まない。語が無ければ MatchText は常に true で、
//     Kyou を作るのに本文は使わない。除外語だけの検索は本文が要るので読む
type messageQuery struct {
	start    *time.Time
	end      *time.Time
	ids      []string
	skipText bool
}

// messageQueryOf は gkill から来た検索条件を、GetMessages の絞り込みにする。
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

// matchesNothing は SQL を投げるまでもなく0件のとき真（IDs が []）。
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
	if mq.end != nil && mq.end.Unix() >= 0 {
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
