package main

import (
	"cmp"
	"math"
	"slices"
)

// 測定（体重・体脂肪率・血圧）の重複除去。
//
// 体重計のアプリが書いた値を、別のアプリが転記して2件になることがある。違うアプリどうしで
// 次の条件を全部満たすときだけ同じ測定とみなし、優先順位の高い方だけを残す。
//   - 時刻の差が measurementWindowMillis 以内
//   - 値の差が許容幅（表示桁の半分）以内。血圧は上と下の組で比べる
//
// 同じアプリの記録どうしは除かない。手動で直した記録を書き足している可能性があり、どちらが正しいかは
// 決められないため。

// measurementWindowMillis は同じ測定とみなす時刻の差。
const measurementWindowMillis = 60 * 1000

// measurementTolerance は同じ測定とみなす値の差（ヘルスコネクトの単位）。
type measurementTolerance struct {
	Value  float64
	Value2 float64
	// Pair が true なら Value2 も比べる（血圧の上と下）。
	Pair bool
}

var (
	// 体重は g で入っている。表示は kg の小数2桁なので、その半分の 5 g ではなく、
	// 転記で丸められうる 50 g（小数1桁の kg の半分）まで同じとみなす。
	toleranceWeight        = measurementTolerance{Value: 50}
	toleranceBodyFat       = measurementTolerance{Value: 0.05}
	toleranceBloodPressure = measurementTolerance{Value: 0.5, Value2: 0.5, Pair: true}
)

// betterInstant は x が y より優先されるか。
func betterInstant(x, y instantRecord) bool {
	if x.Rank != y.Rank {
		return x.Rank < y.Rank
	}
	if x.LastModified != y.LastModified {
		return x.LastModified > y.LastModified
	}
	if x.Time != y.Time {
		return x.Time > y.Time
	}
	return x.UUID > y.UUID
}

// dedupeMeasurements は違うアプリの同じ測定を除く。返す順は時刻の早い順。
func dedupeMeasurements(records []instantRecord, order priorityOrder, tolerance measurementTolerance) []instantRecord {
	candidates := make([]instantRecord, len(records))
	copy(candidates, records)
	for i := range candidates {
		candidates[i].Rank = order.looseRank(candidates[i].App)
	}
	slices.SortFunc(candidates, func(a, b instantRecord) int {
		switch {
		case betterInstant(a, b):
			return -1
		case betterInstant(b, a):
			return 1
		}
		return 0
	})
	accepted := []instantRecord{}
	for _, candidate := range candidates {
		duplicate := false
		for _, kept := range accepted {
			if kept.App == candidate.App {
				continue
			}
			if absInt64(kept.Time-candidate.Time) > measurementWindowMillis {
				continue
			}
			if math.Abs(kept.Value-candidate.Value) > tolerance.Value {
				continue
			}
			if tolerance.Pair && math.Abs(kept.Value2-candidate.Value2) > tolerance.Value2 {
				continue
			}
			duplicate = true
			break
		}
		if !duplicate {
			accepted = append(accepted, candidate)
		}
	}
	slices.SortFunc(accepted, func(a, b instantRecord) int {
		if c := cmp.Compare(a.Time, b.Time); c != 0 {
			return c
		}
		return cmp.Compare(a.UUID, b.UUID)
	})
	return accepted
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
