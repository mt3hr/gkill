package semantic_search

import (
	"cmp"
	"fmt"
	"slices"
	"testing"
)

func hitsOf(target Target, prefix string, count int, score float64) []hit {
	hits := []hit{}
	for i := range count {
		id := fmt.Sprintf("%s%02d", prefix, i)
		hits = append(hits, hit{id: id, target: target, key: keyOfText(id), score: roundScore(float32(score - 0.001*float64(i)))})
	}
	return hits
}

// 文の近さは、画像の近さより目盛りが高い。そのまま比べると画像が1件も上に出ないので、対象の中の順位で並べる。
func TestSelectMatchesFusesTargetsByRank(t *testing.T) {
	state := &userState{}
	result := &Result{Matches: map[string]Match{}}
	hits := map[Target][]hit{TargetText: hitsOf(TargetText, "text", 30, 0.95), TargetImage: hitsOf(TargetImage, "image", 30, 0.70)}
	// 文でも画像でも上のほうにある記録は、いちばん上になる
	hits[TargetText][1].id, hits[TargetImage][1].id = "both", "both"
	if err := state.selectMatches(hits, map[string]candidate{}, result); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(result.Matches))
	for id := range result.Matches {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int { return cmp.Compare(result.Matches[b].SortScore, result.Matches[a].SortScore) })
	if ids[0] != "both" {
		t.Errorf("両方で見つかった記録が先頭に来ない: %v", ids[:5])
	}
	counts := map[Target]int{}
	for _, id := range ids[1:11] {
		counts[result.Matches[id].Target]++
	}
	if counts[TargetText] != 5 || counts[TargetImage] != 5 {
		t.Errorf("上の10件の内訳 = %v", counts)
	}
	// 元の近さと、対象の中での順位は、そのまま残す
	if m := result.Matches["image00"]; !result.IsFused || m.Score != 0.7 || m.Rank != 1 || m.SortScore >= m.Score {
		t.Errorf("image00 = %+v", m)
	}
}

func TestSelectMatchesKeepsScoreForSingleTarget(t *testing.T) {
	state := &userState{}
	result := &Result{Matches: map[string]Match{}, Options: Options{TopK: 3}}
	if err := state.selectMatches(map[Target][]hit{TargetText: hitsOf(TargetText, "text", 5, 0.9)}, map[string]candidate{}, result); err != nil {
		t.Fatal(err)
	}
	if m := result.Matches["text00"]; result.IsFused || len(result.Matches) != 3 || m.SortScore != m.Score {
		t.Errorf("1つの対象だけのとき = %+v（%d 件）", m, len(result.Matches))
	}
}
