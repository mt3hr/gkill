package reps

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// findKyousSlowRepThreshold は検索でrep単位の所要時間を記録する下限です。
//
// 1回の検索は数十〜数百のrepに配られるので、全部を記録すると行が多すぎて読めません。
// 音声アシスタント（gkill_glasses）の目標が「話し終わりから2秒」なので、
// その1割を超えたものだけ残します。
const findKyousSlowRepThreshold = 200 * time.Millisecond

// findKyousStatSlowRepsInSummary は1行に載せる遅いrepの上限です。
const findKyousStatSlowRepsInSummary = 8

type findKyousStatKeyType struct{}

var findKyousStatContextKey = findKyousStatKeyType{}

// FindKyousStat は1検索ぶんの「遅かったrep」を集めます。
//
// 検索が遅いという申告は「どのrepのどの経路が遅いか」が分からないと手の付けようがありません。
// 実データ（数百rep・数十万件・プラグインのサブプロセス）でしか再現しないので、
// 合成データのベンチではなく実環境のログで切り分けられるようにしてあります（update_cache_stat.go と同じ考え方）。
// 集計は api.FindFilter.FindKyous が1行にまとめて出します。
type FindKyousStat struct {
	m    sync.Mutex
	slow []repFindKyousStat
}

// repFindKyousStat はrep1回ぶんの検索の所要時間です。
// sequential は FindKyousSequential（ReKyou / MiReKyou のワード委譲など入れ子の検索）から呼ばれたか。
type repFindKyousStat struct {
	repName    string
	elapsed    time.Duration
	sequential bool
}

// WithFindKyousStat は1検索ぶんのコレクタをcontextに載せます。
// すでに載っている場合はそれを返します（入れ子の検索も同じ1行へ集める）。
func WithFindKyousStat(ctx context.Context) (context.Context, *FindKyousStat) {
	if stat, ok := ctx.Value(findKyousStatContextKey).(*FindKyousStat); ok {
		return ctx, stat
	}
	stat := &FindKyousStat{}
	return context.WithValue(ctx, findKyousStatContextKey, stat), stat
}

// recordRepFindKyous はrep1回ぶんの検索時間を記録します。
// コレクタが無いcontext（repを直接呼ぶ場合・単体テスト）と、しきい値未満では何もしません。
// rep名はしきい値を超えたときだけ引きます。
func recordRepFindKyous(ctx context.Context, rep Repository, elapsed time.Duration, sequential bool) {
	if elapsed < findKyousSlowRepThreshold {
		return
	}
	stat, ok := ctx.Value(findKyousStatContextKey).(*FindKyousStat)
	if !ok {
		return
	}
	repName, err := rep.GetRepName(ctx)
	if err != nil || repName == "" {
		repName = fmt.Sprintf("%T", rep)
	}
	stat.m.Lock()
	defer stat.m.Unlock()
	stat.slow = append(stat.slow, repFindKyousStat{repName: repName, elapsed: elapsed, sequential: sequential})
}

// SlowRepsSummary は遅かったrepを遅い順に「"名前"=1.2s」の形で並べます（入れ子の検索は "(seq)" 付き）。
// 上限を超えたぶんは件数だけ添えます。遅いrepが無ければ空文字です。
func (s *FindKyousStat) SlowRepsSummary() string {
	if s == nil {
		return ""
	}
	s.m.Lock()
	slow := slices.Clone(s.slow)
	s.m.Unlock()
	if len(slow) == 0 {
		return ""
	}
	slices.SortFunc(slow, func(a, b repFindKyousStat) int {
		return cmp.Compare(b.elapsed, a.elapsed)
	})
	parts := make([]string, 0, min(len(slow), findKyousStatSlowRepsInSummary)+1)
	for i, stat := range slow {
		if i == findKyousStatSlowRepsInSummary {
			parts = append(parts, fmt.Sprintf("+%d more", len(slow)-i))
			break
		}
		suffix := ""
		if stat.sequential {
			suffix = "(seq)"
		}
		parts = append(parts, fmt.Sprintf("%q=%s%s", stat.repName, stat.elapsed.Round(time.Millisecond), suffix))
	}
	return strings.Join(parts, ",")
}
