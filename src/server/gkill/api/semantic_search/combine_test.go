package semantic_search

import (
	"testing"
)

func resultOf(t *testing.T, hits map[Target][]hit, states map[string]recordState) *Result {
	t.Helper()
	result := &Result{Status: StatusOK, Matches: map[string]Match{}, recordStates: states}
	if err := (&userState{}).selectMatches(hits, map[string]candidate{}, result); err != nil {
		t.Fatal(err)
	}
	return result
}

func hitOf(id string, text string, target Target, score float64) hit {
	return hit{id: id, target: target, key: keyOfText(text), score: score}
}

func TestCombineTakesHigherScore(t *testing.T) {
	a := resultOf(t, map[Target][]hit{TargetText: {hitOf("both", "a1", TargetText, 0.9), hitOf("onlyA", "a2", TargetText, 0.85)}},
		map[string]recordState{"both": recordStatePrepared, "onlyA": recordStatePrepared | recordStatePending, "pending": recordStatePending, "mood": recordStateNoText})
	b := resultOf(t, map[Target][]hit{TargetText: {hitOf("both", "b1", TargetText, 0.95), hitOf("removed", "b2", TargetText, 0.99)}},
		map[string]recordState{"both": recordStatePrepared, "removed": recordStatePrepared, "pending": recordStatePending})
	conditions := []Condition{NewCondition("or[1]", b).Restrict(func(id string) bool { return id != "removed" }), NewCondition("or[0]", a)}

	combined := Combine(conditions)
	if combined.IsFused || combined.Status != StatusOK || len(combined.Matches) != 2 {
		t.Fatalf("= %+v", combined)
	}
	if m := combined.Matches["both"]; m.Score != 0.95 || m.SortScore != 0.95 || m.key != keyOfText("b1") || m.Rank != 1 {
		t.Errorf("両方の条件に近い記録 = %+v", m)
	}
	if m := combined.Matches["onlyA"]; m.Rank != 2 {
		t.Errorf("片方だけに近い記録 = %+v", m)
	}
	if combined.CandidateRecords != 5 || combined.PreparedRecords != 3 || combined.PendingRecords != 2 || combined.NoTextRecords != 1 {
		t.Errorf("件数 = 候補 %d・比べた %d・未作成 %d・文なし %d（同じ記録を重ねて数えていないか）",
			combined.CandidateRecords, combined.PreparedRecords, combined.PendingRecords, combined.NoTextRecords)
	}
	if combined.Conditions[0].Path != "or[0]" || len(b.Matches) != 2 {
		t.Error("条件が場所の順に並ばないか、元の結果を書き換えている")
	}
	if Combine(nil) != nil {
		t.Error("意味検索の条件が無いのに結果を作っている")
	}
}

// 画像と文は近さの目盛りが違う。高いほうを選ぶと画像の条件に当てはまった記録がどれも後ろになるので、順位でそろえる。
func TestCombineFusesDifferentModels(t *testing.T) {
	texts := resultOf(t, map[Target][]hit{TargetText: hitsOf(TargetText, "text", 3, 0.95)}, nil)
	images := resultOf(t, map[Target][]hit{TargetImage: hitsOf(TargetImage, "image", 3, 0.70)}, nil)
	combined := Combine([]Condition{NewCondition("or[0]", texts), NewCondition("or[1]", images)})
	if !combined.IsFused || combined.Matches["image00"].SortScore != combined.Matches["text00"].SortScore {
		t.Errorf("1位どうしが並ばない: %+v", combined.Matches)
	}
	if combined.Matches["image00"].Score != 0.7 || combined.Matches["image02"].SortScore >= combined.Matches["text01"].SortScore {
		t.Errorf("= %+v", combined.Matches)
	}

	// 順位を合わせた条件と、近さのままの条件が混ざるときも、同じ値にそろえる
	fused := resultOf(t, map[Target][]hit{TargetText: hitsOf(TargetText, "x", 2, 0.9), TargetImage: hitsOf(TargetImage, "y", 2, 0.7)}, nil)
	mixed := Combine([]Condition{NewCondition("or[0]", texts), NewCondition("or[1]", fused)})
	if !mixed.IsFused || mixed.Matches["text00"].SortScore >= 0.1 {
		t.Errorf("近さのままの値が残っている: %+v", mixed.Matches["text00"])
	}
}

func TestCombinedStatus(t *testing.T) {
	statusOf := func(statuses ...Status) Status {
		conditions := []Condition{}
		for _, status := range statuses {
			conditions = append(conditions, NewCondition("", &Result{Status: status}))
		}
		return Combine(conditions).Status
	}
	if got := statusOf(StatusBelowMinScore, StatusSimilarKyouNotFound); got != StatusSimilarKyouNotFound {
		t.Errorf("探せなかった条件があるとき = %s", got)
	}
	if got := statusOf(StatusNoCandidates, StatusBelowMinScore); got != StatusBelowMinScore {
		t.Errorf("近くなかった条件があるとき = %s", got)
	}
	if got := statusOf(StatusOK); got != StatusNoCandidates {
		t.Errorf("近い記録がほかの条件で全部外れたとき = %s", got)
	}

	negated := func(status Status) Condition {
		return NewCondition("and[0]", &Result{Status: status, Matches: map[string]Match{"a": {SortScore: 0.9}}}).Negate()
	}
	if got := Combine([]Condition{negated(StatusBelowMinScore)}); got.Status != StatusOK || len(got.Matches) != 0 {
		t.Errorf("Not を付けた条件だけのとき = %s（近さ %d 件）。近い記録が無くても、結果が無いわけではない", got.Status, len(got.Matches))
	}
	if got := Combine([]Condition{negated(StatusModelUnavailable)}).Status; got != StatusModelUnavailable {
		t.Errorf("Not を付けた条件を探せなかったとき = %s", got)
	}
}
