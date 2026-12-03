package api

import (
	"context"
	"testing"
)

// 同じ名前の段を2か所から閉じたときは足し合わせ、段の数は増やさないこと。
func TestSearchPhaseTimerMarkSumsSameName(t *testing.T) {
	timer := NewSearchPhaseTimer()
	timer.Mark("a")
	timer.Mark("b")
	timer.Mark("a")
	if len(timer.phases) != 2 {
		t.Fatalf("段の数 = %d, want 2 (%v)", len(timer.phases), timer.phases)
	}
	if timer.phases[0].name != "a" || timer.phases[1].name != "b" {
		t.Fatalf("段の順序が崩れた: %v", timer.phases)
	}
}

// テストが FindKyouContext を直に組む経路では phaseTimer が nil のまま呼ばれる。
func TestSearchPhaseTimerNilIsNoop(t *testing.T) {
	var timer *SearchPhaseTimer
	timer.Mark("a")
	timer.Log(context.Background(), "nil timer")
	if got := timer.Elapsed(); got != 0 {
		t.Fatalf("nil の Elapsed = %v", got)
	}
}
