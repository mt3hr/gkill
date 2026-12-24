package mcp

import (
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

func TestSemanticTools(t *testing.T) {
	calls := []*jsonobj.Object{}
	paths := []string{}
	response := obj("messages", arr(), "errors", arr(), "semantic_status", "disabled")
	ctx := makeCtx(func(path string, body *jsonobj.Object) (*jsonobj.Object, error) {
		paths, calls = append(paths, path), append(calls, body)
		return response, nil
	})

	got, err := HandleReadToolCall(ctx, "gkill_get_related_kyous", obj("id", "k1", "query", obj("tags", strs("a")), "limit", 5))
	expectNoError(t, err)
	expectEqual(t, paths, []string{"/api/get_related_kyous"})
	expectEqual(t, calls[0].Value("limit"), 5)
	expectTrue(t, !calls[0].Has("window_minutes"), "an omitted argument was sent")
	expectTrue(t, !got.Has("messages") && !got.Has("errors"), "the envelope was returned")
	mustContain(t, jsString(got.Value("hint")), "turned off")
	mustContain(t, summarizeRelatedKyous(got), "0 similar_in_meaning")

	_, err = HandleReadToolCall(ctx, "gkill_get_related_kyous", obj("id", "k1", "radius_meters", 0, "window_minutes", "30"))
	expectNoError(t, err)
	expectEqual(t, calls[1].Value("radius_meters"), 0)
	expectEqual(t, calls[1].Value("window_minutes"), 30)

	for name, invalid := range map[string]struct {
		tool string
		args *jsonobj.Object
	}{
		"id 無し":         {"gkill_get_related_kyous", obj()},
		"知らない引数":        {"gkill_get_related_kyous", obj("id", "k1", "cluster", "x")},
		"知らない検索条件":      {"gkill_get_related_kyous", obj("id", "k1", "query", obj("wordz", strs("a")))},
		"多すぎる limit":    {"gkill_get_related_kyous", obj("id", "k1", "limit", 1000)},
		"query が文字列のまま": {"gkill_get_related_kyous", obj("id", "k1", "query", "sea")},
	} {
		if _, err := HandleReadToolCall(ctx, invalid.tool, invalid.args); err == nil {
			t.Errorf("%s: 受け付けている", name)
		}
	}
	expectEqual(t, len(calls), 2)
}

// TestRelatedKyousAssumesCreateRowsForMi は、gkill_get_kyous と同じく、for_mi だけの条件に include_create_mi を補って知らせることを見る。
// 補わないと、タスクが何件あっても必ず0件になる。
func TestRelatedKyousAssumesCreateRowsForMi(t *testing.T) {
	var sent *jsonobj.Object
	ctx := makeCtx(func(_ string, body *jsonobj.Object) (*jsonobj.Object, error) {
		sent = body
		return obj("semantic_status", "ok"), nil
	})
	got, err := HandleReadToolCall(ctx, "gkill_get_related_kyous", obj("id", "k1", "query", obj("for_mi", true)))
	expectNoError(t, err)
	expectEqual(t, objAt(t, sent, "query").Value("include_create_mi"), true)
	mustContain(t, jsString(arrAt(t, got, "warnings")[0]), "include_create_mi:true was assumed")

	got, err = HandleReadToolCall(ctx, "gkill_get_related_kyous", obj("id", "k1", "query", obj("for_mi", true, "include_limit_mi", true)))
	expectNoError(t, err)
	expectTrue(t, !objAt(t, sent, "query").Has("include_create_mi") && !got.Has("warnings"), "include_create_mi was assumed over an explicit flag")
}

// TestGetKyousUsesEntryCursors は、対象を合わせた順位で並べたページを切り直すとき、本体が作ったカーソルを使うことを見る。
func TestGetKyousUsesEntryCursors(t *testing.T) {
	payload := obj("kyous", arr(obj("id", "1", "text", strings.Repeat("a", 300)), obj("id", "2", "text", strings.Repeat("a", 300))), "returned_count", 2, "remaining_count", 0, "has_more", false)
	payload.SetMeta(entryCursorsMark, arr("cursor-1", "cursor-2"))
	EnforceKyousSizeBudget(payload, 400.0/(1024*1024), obj("semantic_text", "a", "sort_type", "semantic_score"))
	expectEqual(t, payload.Value("next_cursor"), "cursor-1")
	expectTrue(t, !payload.Has(entryCursorsMark), "the internal cursors are in the response")

	var sent *jsonobj.Object
	ctx := makeCtx(func(_ string, body *jsonobj.Object) (*jsonobj.Object, error) {
		sent = body
		return obj("kyous", arr()), nil
	})
	for _, tt := range []struct {
		args *jsonobj.Object
		want bool
	}{
		{obj("query", obj("words", strs("a")), "include_plugin_content", true), false},
		{obj("query", obj("semantic_text", "a")), false},
		{obj("query", obj("semantic_text", "a"), "include_plugin_content", true), true},
	} {
		_, err := HandleReadToolCall(ctx, "gkill_get_kyous", tt.args)
		expectNoError(t, err)
		expectEqual(t, sent.Has("include_entry_cursors"), tt.want)
	}
}
