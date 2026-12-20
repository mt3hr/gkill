package mcp

import (
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

func TestSemanticTools(t *testing.T) {
	calls := []*jsonobj.Object{}
	paths := []string{}
	response := obj("messages", arr(), "errors", arr(), "status", "cluster_not_found", "clusters", arr())
	ctx := makeCtx(func(path string, body *jsonobj.Object) (*jsonobj.Object, error) {
		paths, calls = append(paths, path), append(calls, body)
		return response, nil
	})

	got, err := HandleReadToolCall(ctx, "gkill_get_semantic_clusters", obj("query", obj("tags", strs("a")), "sort", "newest", "limit", 5))
	expectNoError(t, err)
	expectEqual(t, paths, []string{"/api/get_semantic_clusters"})
	expectEqual(t, calls[0].Value("sort"), "newest")
	expectTrue(t, !calls[0].Has("offset"), "an omitted argument was sent")
	expectTrue(t, !got.Has("messages") && !got.Has("errors"), "the envelope was returned")
	mustContain(t, jsString(got.Value("hint")), "replaced")
	mustContain(t, summarizeSemanticClusters(got), "cluster_not_found")

	_, err = HandleReadToolCall(ctx, "gkill_get_related_kyous", obj("id", "k1", "radius_meters", 0, "window_minutes", "30"))
	expectNoError(t, err)
	expectEqual(t, calls[1].Value("radius_meters"), 0)
	expectEqual(t, calls[1].Value("window_minutes"), 30)

	for name, invalid := range map[string]struct {
		tool string
		args *jsonobj.Object
	}{
		"id 無し":          {"gkill_get_related_kyous", obj()},
		"related_to 無し":  {"gkill_get_semantic_clusters", obj("sort", "related")},
		"知らない並び順":        {"gkill_get_semantic_clusters", obj("sort", "random")},
		"知らない引数":         {"gkill_get_semantic_clusters", obj("cluster", "x")},
		"知らない検索条件":       {"gkill_get_semantic_clusters", obj("query", obj("wordz", strs("a")))},
		"多すぎる limit":     {"gkill_get_related_kyous", obj("id", "k1", "limit", 1000)},
		"query が文字列のまま":  {"gkill_get_semantic_clusters", obj("query", "sea")},
		"cluster_ids が数": {"gkill_get_semantic_clusters", obj("cluster_ids", arr(1))},
	} {
		if _, err := HandleReadToolCall(ctx, invalid.tool, invalid.args); err == nil {
			t.Errorf("%s: 受け付けている", name)
		}
	}
	expectEqual(t, len(calls), 2)
}

func TestRenameSemanticCluster(t *testing.T) {
	var sent *jsonobj.Object
	ctx := makeCtx(func(path string, body *jsonobj.Object) (*jsonobj.Object, error) {
		expectEqual(t, path, "/api/rename_semantic_cluster")
		sent = body
		return obj("messages", arr(), "errors", arr()), nil
	})
	for given, want := range map[string]string{" weekend walks ": "weekend walks", "-": ""} {
		got, err := HandleWriteToolCall(ctx, "gkill_rename_semantic_cluster", obj("id", "c0123456789ab", "name", given))
		expectNoError(t, err)
		expectEqual(t, sent.Value("name"), want)
		expectEqual(t, got.Value("name"), want)
		mustContain(t, summarizeRenameSemanticCluster(got), "c0123456789ab")
	}
	if _, err := HandleWriteToolCall(ctx, "gkill_rename_semantic_cluster", obj("id", "c0123456789ab")); err == nil {
		t.Error("name が無いのに受け付けている")
	}
}

// TestGetKyousUsesEntryCursors は、対象を合わせた順位や概念の中心からの遠さで並べた頁を切り直すとき、本体が作ったカーソルを使うことを見る。
func TestGetKyousUsesEntryCursors(t *testing.T) {
	payload := obj("kyous", arr(obj("id", "1", "text", strings.Repeat("a", 300)), obj("id", "2", "text", strings.Repeat("a", 300))), "returned_count", 2, "remaining_count", 0, "has_more", false)
	payload.SetMeta(entryCursorsMark, arr("cursor-1", "cursor-2"))
	EnforceKyousSizeBudget(payload, 400.0/(1024*1024), obj("semantic_cluster_ids", strs("c0123456789ab"), "sort_type", "cluster_center_far"))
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
