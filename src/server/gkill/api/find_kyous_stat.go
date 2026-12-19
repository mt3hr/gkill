package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// searchSlowThreshold はこれ以上かかった検索の内訳を Info で出す下限です。
//
// 検索は Web の一覧を開くたびに何本も走るので、全部を Info にすると行が流れます。
// 速い検索は Debug にだけ残し、遅いものだけ普段のログ（--log info）で見えるようにします。
// 音声アシスタント（gkill_glasses）の目標「話し終わりから2秒」の半分を目安にしています。
const searchSlowThreshold = time.Second

// SearchPhaseTimer は検索1回の処理ごとの所要時間を測ります。
//
// 検索が遅いという申告は「どの処理が遅いか」が分からないと対処できません。
// 実データでしか再現しないので、本番と同じ形のログで切り分けられるようにしてあります
// （dao/reps/update_cache_stat.go と同じ考え方）。nil でも呼べます（テストが FindKyouContext を直に組む経路）。
type SearchPhaseTimer struct {
	start  time.Time
	last   time.Time
	phases []searchPhase
}

type searchPhase struct {
	name    string
	elapsed time.Duration
}

// NewSearchPhaseTimer は今から測り始めるタイマーを作ります。
func NewSearchPhaseTimer() *SearchPhaseTimer {
	now := time.Now()
	return &SearchPhaseTimer{start: now, last: now}
}

// Mark は直前の Mark からここまでを1つの処理として記録します。
// 同じ名前を2回記録したときは足し合わせます（分岐で同じ処理の終わりが2か所にある場合）。
func (t *SearchPhaseTimer) Mark(name string) {
	if t == nil {
		return
	}
	now := time.Now()
	elapsed := now.Sub(t.last)
	t.last = now
	for i := range t.phases {
		if t.phases[i].name == name {
			t.phases[i].elapsed += elapsed
			return
		}
	}
	t.phases = append(t.phases, searchPhase{name: name, elapsed: elapsed})
}

// Record は処理の区切り（Mark）とは別に、裏で並行に動いた処理の時間を1つの項目として記録します。
// Mark の起点は動かしません。同じ名前は足し合わせます。
func (t *SearchPhaseTimer) Record(name string, elapsed time.Duration) {
	if t == nil {
		return
	}
	for i := range t.phases {
		if t.phases[i].name == name {
			t.phases[i].elapsed += elapsed
			return
		}
	}
	t.phases = append(t.phases, searchPhase{name: name, elapsed: elapsed})
}

// Elapsed は測り始めてからの時間です。
func (t *SearchPhaseTimer) Elapsed() time.Duration {
	if t == nil {
		return 0
	}
	return time.Since(t.start)
}

// Log は処理ごとの所要時間を1行で出します。合計が searchSlowThreshold 以上なら Info、未満なら Debug。
// extra は追加の key/value（件数など）。**検索語・タグ名など利用者の入力は載せないこと**（件数だけにする）。
func (t *SearchPhaseTimer) Log(ctx context.Context, msg string, extra ...any) {
	if t == nil {
		return
	}
	elapsed := t.Elapsed()
	level := gkill_log.Debug
	if elapsed >= searchSlowThreshold {
		level = gkill_log.Info
	}
	args := make([]any, 0, len(t.phases)*2+2+len(extra))
	args = append(args, "elapsed", elapsed.Round(time.Millisecond).String())
	for _, phase := range t.phases {
		args = append(args, phase.name, phase.elapsed.Round(time.Millisecond).String())
	}
	args = append(args, extra...)
	slog.Log(ctx, level, msg, args...)
}
