package reps

import (
	"context"
	"testing"
	"time"
)

// 入れ子の検索（ReKyou のワード委譲など）も外側と同じ1行へ集まること。
// 内側で新しいコレクタを作ると、遅い委譲がログから消えて原因が追えなくなる。
func TestWithFindKyousStatReusesOuterCollector(t *testing.T) {
	ctx, outer := WithFindKyousStat(context.Background())
	_, inner := WithFindKyousStat(ctx)
	if outer != inner {
		t.Fatalf("入れ子の WithFindKyousStat が別のコレクタを作った")
	}
}

func TestSlowRepsSummaryOrdersBySlowestAndCaps(t *testing.T) {
	stat := &FindKyousStat{}
	// 値はテスト用の合成値
	for i := range findKyousStatSlowRepsInSummary + 2 {
		stat.slow = append(stat.slow, repFindKyousStat{
			repName: "rep_" + string(rune('a'+i)),
			elapsed: time.Duration(i+1) * 100 * time.Millisecond,
		})
	}
	stat.slow = append(stat.slow, repFindKyousStat{repName: "rep_seq", elapsed: 5 * time.Second, sequential: true})

	got := stat.SlowRepsSummary()
	want := `"rep_seq"=5s(seq),"rep_j"=1s,"rep_i"=900ms,"rep_h"=800ms,"rep_g"=700ms,"rep_f"=600ms,"rep_e"=500ms,"rep_d"=400ms,+3 more`
	if got != want {
		t.Fatalf("SlowRepsSummary()\n got: %s\nwant: %s", got, want)
	}
}

func TestSlowRepsSummaryEmptyAndNil(t *testing.T) {
	var nilStat *FindKyousStat
	if got := nilStat.SlowRepsSummary(); got != "" {
		t.Fatalf("nil のコレクタで %q", got)
	}
	if got := (&FindKyousStat{}).SlowRepsSummary(); got != "" {
		t.Fatalf("空のコレクタで %q", got)
	}
}

// コレクタが無い context（rep を直接呼ぶ場合・単体テスト）では何もしないこと（rep 名も引かない）。
func TestRecordRepFindKyousWithoutCollectorIsNoop(t *testing.T) {
	// rep が nil でも異常終了しない＝rep 名を引きに行っていない
	recordRepFindKyous(context.Background(), nil, time.Hour, false)
}

// しきい値未満では rep 名を引かない（数百 rep ぶんの GetRepName を毎検索で呼ばない）。
func TestRecordRepFindKyousBelowThresholdIsNoop(t *testing.T) {
	ctx, stat := WithFindKyousStat(context.Background())
	recordRepFindKyous(ctx, nil, findKyousSlowRepThreshold-time.Millisecond, false)
	if len(stat.slow) != 0 {
		t.Fatalf("しきい値未満が記録された: %v", stat.slow)
	}
}
