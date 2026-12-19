package main

import (
	"cmp"
	"slices"
)

// 累積する値（歩数・距離・消費カロリー・階数・標高・活動の強さ）のまとめ方。
//
// 同じ時間帯に、スマホ本体の歩数計・Fitbit・Google Fit などの複数のアプリが同じ値を書いている。
// 単純に足すと2〜3倍になる。かといって「1日1アプリだけ採る」と、アプリが書いていない時間帯のぶんが
// 足りなくなる。ヘルスコネクト自身の集計（AOSP の PriorityRecordsAggregator）と同じく、
// 全記録の境界で時間を細かく区切り、区間ごとに記録を1つだけ採って、重なった長さで按分して足す。
//
// 採る順はヘルスコネクトと同じ:
//  1. カテゴリの優先順位（health_data_category_priority_table。先頭が最優先）
//  2. last_modified_time が新しい方
//  3. 開始が遅い方、終了が遅い方（最後は uuid で決める。同じ入力なら必ず同じ結果にする）
//
// **優先順位の表に載っていないアプリの記録は数えない**（ヘルスコネクトと同じ。表に無いアプリは集計に
// 参加しない）。カテゴリの行そのものが無い（または空の）ときだけ、全アプリを同じ順位で扱う。

// priorityOrder はカテゴリ1つの優先順位。
type priorityOrder struct {
	rank map[int64]int
	// all は「表が無いので全アプリを同じ順位で扱う」。
	all bool
	// size は表に載っているアプリの数。表に無いアプリの「最下位」の順位に使う。
	size int
}

// newPriorityOrder は優先順のアプリ ID の列から作る。
func newPriorityOrder(appIDs []int64) priorityOrder {
	order := priorityOrder{rank: map[int64]int{}, all: len(appIDs) == 0, size: len(appIDs)}
	for index, id := range appIDs {
		if _, exist := order.rank[id]; !exist {
			order.rank[id] = index
		}
	}
	return order
}

// strictRank は累積値の集計での順位（小さいほど優先）。表に無いアプリは ok=false（数えない）。
func (p priorityOrder) strictRank(app int64) (int, bool) {
	if p.all {
		return 0, true
	}
	rank, ok := p.rank[app]
	return rank, ok
}

// looseRank はセッション・測定の重複除去での順位。表に無いアプリは最下位（捨てはしない）。
//
// こちらは「同じものが2つある」ときにどちらを残すかを決めるだけなので、表に無いアプリの記録も、
// 重ならなければそのまま出す。
func (p priorityOrder) looseRank(app int64) int {
	if p.all {
		return 0
	}
	if rank, ok := p.rank[app]; ok {
		return rank
	}
	return p.size
}

// dayKey は (種類, 現地の日)。
type dayKey struct {
	Bucket int
	Day    int64
}

// dayAccumulator は1日ぶんの集計。
type dayAccumulator struct {
	Value float64
	// Records は寄与した記録の数（区間が細切れになっても1件と数える）。
	Records      int
	Apps         map[int64]struct{}
	LastModified int64 // ミリ秒
	lastRecord   *intervalRecord
}

func (a *dayAccumulator) add(value float64, record *intervalRecord) {
	a.Value += value
	if a.lastRecord != record {
		a.Records++
		a.lastRecord = record
	}
	if a.Apps == nil {
		a.Apps = map[int64]struct{}{}
	}
	a.Apps[record.App] = struct{}{}
	a.LastModified = max(a.LastModified, record.LastModified)
}

// betterRecord は x が y より優先されるか。
func betterRecord(x, y *intervalRecord) bool {
	if x.Rank != y.Rank {
		return x.Rank < y.Rank
	}
	if x.LastModified != y.LastModified {
		return x.LastModified > y.LastModified
	}
	if x.Start != y.Start {
		return x.Start > y.Start
	}
	if x.End != y.End {
		return x.End > y.End
	}
	return x.UUID > y.UUID
}

// foldByPriority は区間の記録を優先順位でまとめ、(種類, 現地の日) ごとの合計を返す。
//
// 区間は、採った記録の開始時のオフセットで見た現地の0時でさらに切り、日に振る。
// 長さ0の記録（開始＝終了）は、その時点で開いている記録のどれよりも優先順位が低くなければ、値をそのまま足す。
func foldByPriority(records []intervalRecord, order priorityOrder) map[dayKey]*dayAccumulator {
	result := map[dayKey]*dayAccumulator{}
	credit := func(record *intervalRecord, from, to int64) {
		offset := int64(record.Offset) * 1000
		duration := float64(record.End - record.Start)
		for from < to {
			day := floorDiv(from+offset, dayMillis)
			dayEnd := (day+1)*dayMillis - offset
			end := min(to, dayEnd)
			key := dayKey{Bucket: record.Bucket, Day: day}
			accumulator, ok := result[key]
			if !ok {
				accumulator = &dayAccumulator{}
				result[key] = accumulator
			}
			accumulator.add(record.Value*float64(end-from)/duration, record)
			from = end
		}
	}
	creditWhole := func(record *intervalRecord) {
		key := dayKey{Bucket: record.Bucket, Day: epochDayOf(record.Start, record.Offset)}
		accumulator, ok := result[key]
		if !ok {
			accumulator = &dayAccumulator{}
			result[key] = accumulator
		}
		accumulator.add(record.Value, record)
	}

	positive := []intervalRecord{}
	zero := []intervalRecord{}
	for _, record := range records {
		rank, ok := order.strictRank(record.App)
		if !ok {
			continue
		}
		record.Rank = rank
		switch {
		case record.End > record.Start:
			positive = append(positive, record)
		case record.End == record.Start:
			zero = append(zero, record)
		}
	}
	slices.SortFunc(positive, func(a, b intervalRecord) int {
		if c := cmp.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return cmp.Compare(a.End, b.End)
	})
	slices.SortFunc(zero, func(a, b intervalRecord) int { return cmp.Compare(a.Start, b.Start) })

	points := make([]int64, 0, len(positive)*2)
	for _, record := range positive {
		points = append(points, record.Start, record.End)
	}
	slices.Sort(points)
	points = slices.Compact(points)

	best := func(active []*intervalRecord) *intervalRecord {
		winner := active[0]
		for _, candidate := range active[1:] {
			if betterRecord(candidate, winner) {
				winner = candidate
			}
		}
		return winner
	}

	zeroIndex := 0
	// 最初の境界より前の長さ0の記録は、開いている記録が無いのでそのまま足す
	for zeroIndex < len(zero) && (len(points) == 0 || zero[zeroIndex].Start < points[0]) {
		creditWhole(&zero[zeroIndex])
		zeroIndex++
	}

	active := []*intervalRecord{}
	next := 0
	for i := 0; i+1 < len(points); i++ {
		from, to := points[i], points[i+1]
		active = slices.DeleteFunc(active, func(record *intervalRecord) bool { return record.End <= from })
		for next < len(positive) && positive[next].Start <= from {
			if positive[next].End > from {
				active = append(active, &positive[next])
			}
			next++
		}
		var winner *intervalRecord
		if len(active) != 0 {
			winner = best(active)
			credit(winner, from, to)
		}
		for zeroIndex < len(zero) && zero[zeroIndex].Start < to {
			if winner == nil || betterRecord(&zero[zeroIndex], winner) {
				creditWhole(&zero[zeroIndex])
			}
			zeroIndex++
		}
	}
	for ; zeroIndex < len(zero); zeroIndex++ {
		creditWhole(&zero[zeroIndex])
	}
	return result
}
