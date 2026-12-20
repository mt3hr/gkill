package kyou_cursor

import (
	"testing"
	"time"
)

func TestCursorRoundTrip(t *testing.T) {
	now := time.Date(2024, 1, 1, 12, 0, 0, 1, time.UTC)
	want := Cursor{SortType: "semantic_score", Conditions: ConditionsOf(SemanticConditions{Text: "検索文", MinScore: 0.8}), Time: now, Score: 0.8123, RelatedTime: now, ID: "id", DataType: "kmemo"}
	encoded := want.Encode()
	if !IsSortCursor(encoded) {
		t.Errorf("IsSortCursor(%q) = false", encoded)
	}
	if len(encoded) > 512 { // MCP が受け取る長さの上限（mcp/constants.go の MaxCursorLength）
		t.Errorf("長すぎる: %d 文字", len(encoded))
	}
	if got, err := Parse(encoded); err != nil || got != want {
		t.Errorf("Parse = %+v, %v, want %+v", got, err, want)
	}
	for _, broken := range []string{Prefix, Prefix + "!", Prefix + "e30x", encoded[:len(encoded)-4]} {
		if _, err := Parse(broken); err == nil {
			t.Errorf("Parse(%q) がエラーにならない", broken)
		}
	}
	if IsSortCursor("2024-01-01T12:00:00Z::id") {
		t.Error("デフォルトの並び順のカーソルを取り違えている")
	}
}

func TestConditionsOfChangesWithEachCondition(t *testing.T) {
	base := SemanticConditions{Text: "検索文", Model: "m", MinScore: 0.8, TopK: 1, MaxPerText: 1}
	seen := map[string]bool{ConditionsOf(base): true}
	for _, change := range []func(c *SemanticConditions){
		func(c *SemanticConditions) { c.Text = "別" },
		func(c *SemanticConditions) { c.Model = "m2" },
		func(c *SemanticConditions) { c.MinScore = 0.81 },
		func(c *SemanticConditions) { c.TopK = 2 },
		func(c *SemanticConditions) { c.MaxPerText = 2 },
	} {
		changed := base
		change(&changed)
		if seen[ConditionsOf(changed)] {
			t.Errorf("条件を変えても同じ値になる: %+v", changed)
		}
		seen[ConditionsOf(changed)] = true
	}
}
