package mcp

// 意味でまとめた概念の一覧（gkill_get_semantic_clusters）と、1つの記録に関わる記録（gkill_get_related_kyous）。
//
// どちらも gkill 本体の応答をほとんどそのまま返す。件数・語・例は、本体が検索条件に合う記録だけから作っている。
// documents/adr/0124-concept-clusters.md

import (
	"fmt"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// argSpec は引数1つの定義。公開するスキーマと入口の検査を、同じ定義から作る。
type argSpec struct {
	name        string
	kind        string // string / boolean / integer / number / string_array / query
	description string
	min, max    float64 // integer と number だけ
	enum        []string
	required    bool
}

type argSpecs []argSpec

const semanticQueryArgDescription = "Conditions records must meet; the same fields as gkill_get_kyous query (calendar_start_time / calendar_end_time, tags, hide_tags, rep_types, words, semantic_text, ...). Omit for everything."

var semanticClustersArgs = argSpecs{
	{name: "query", kind: "query", description: semanticQueryArgDescription + " The tree stays; only counts change."},
	{name: "parent_id", kind: "string", description: "List the concepts inside this one. Omit for the top."},
	{name: "depth", kind: "integer", min: 0, max: 5, description: "Levels of children to include in each concept. Default: 0 (child_count only)."},
	{name: "flat", kind: "boolean", description: "List all the smallest concepts without the tree."},
	{name: "detail", kind: "boolean", description: "Add terms, tags, period, more counts and examples. Default: names and record counts only."},
	{name: "sort", kind: "string", enum: SemanticClusterSorts.Values(), description: "count_desc (default); count_asc = easily missed ones first; size = same order for any query; newest = appeared recently; faded = ended long ago; distinctive = typical of the calendar range (lift); related = needs related_to, the default with it."},
	{name: "contains", kind: "string", description: "Only concepts, at any level, whose name, terms or tags contain this."},
	{name: "related_to", kind: "string", description: "A concept id. Adds relation to each concept: semantic_similarity, shared_records, and how often its records fall within 1 hour (nearby_*; nearby_lift 1 = chance)."},
	{name: "cluster_ids", kind: "string_array", description: "Only these concepts."},
	{name: "limit", kind: "integer", min: 1, max: 500, description: "Concepts to return. Default: 50."},
	{name: "offset", kind: "integer", min: 0, max: 100000, description: "Concepts to skip."},
	{name: "representatives", kind: "integer", min: 0, max: 20, description: "Typical, mutually different example records per concept. Default: 2 with detail, else 0."},
	{name: "peripherals", kind: "integer", min: 0, max: 20, description: "Example records least typical of the concept. Default: 0."},
	{name: "terms", kind: "integer", min: 0, max: 20, description: "Words per concept; needs detail. Default: 8."},
	{name: "locale_name", kind: "string", description: localeNameDesc},
}

var renameSemanticClusterArgs = argSpecs{
	{name: "id", kind: "string", required: true, description: "Concept id (gkill_get_semantic_clusters on the read / readwrite servers)."},
	{name: "name", kind: "string", required: true, description: "Short everyday name, up to 30 characters. \"-\" brings the automatic name back."},
	{name: "locale_name", kind: "string", description: localeNameDesc},
}

var relatedKyousArgs = argSpecs{
	{name: "id", kind: "string", required: true, description: "Record id."},
	{name: "query", kind: "query", description: semanticQueryArgDescription + " Applies to the records found, not to the record itself."},
	{name: "window_minutes", kind: "integer", min: 0, max: 10080, description: "How close in time, before and after. Default: 60."},
	{name: "radius_meters", kind: "number", min: 0, max: 50000, description: "How close in place, from the GPS log. Default: 150; 0 = skip."},
	{name: "location_days", kind: "integer", min: 0, max: 366, description: "Days before and after to look for the same place. Default: 30."},
	{name: "limit", kind: "integer", min: 1, max: 100, description: "Records per way of being related. Default: 10."},
	{name: "locale_name", kind: "string", description: localeNameDesc},
}

func (specs argSpecs) properties() *jsonobj.Object {
	properties := jsonobj.New()
	for _, spec := range specs {
		property := jsonobj.New()
		switch spec.kind {
		case "query":
			property.Set("type", "object")
		case "string_array":
			property.Set("type", "array")
		default:
			property.Set("type", spec.kind)
		}
		if spec.kind == "integer" {
			property.Set("minimum", int64(spec.min))
			property.Set("maximum", int64(spec.max))
		} else if spec.kind == "number" {
			property.Set("minimum", spec.min)
			property.Set("maximum", spec.max)
		}
		property.Set("description", spec.description)
		if spec.enum != nil {
			property.Set("enum", jsonobj.Strings(spec.enum...))
		}
		if spec.kind == "string_array" {
			property.Set("items", jsonobj.Obj("type", "string"))
		}
		properties.Set(spec.name, property)
	}
	return properties
}

// staleSchemaKinds は、古いスキーマを持つクライアントが文字列で送ってきたときに直す型の表（StaleSchemaArgKindsByTool）。
func (specs argSpecs) staleSchemaKinds() []StaleSchemaArgKind {
	list := []StaleSchemaArgKind{}
	for _, spec := range specs {
		switch spec.kind {
		case "integer", "number":
			list = append(list, StaleSchemaArgKind{Key: spec.name, Kind: "number"})
		case "boolean", "string_array":
			list = append(list, StaleSchemaArgKind{Key: spec.name, Kind: spec.kind})
		}
	}
	return list
}

// normalize は引数を検査し、gkill 本体へ送る形にする（省略したものは載せない。既定値は本体が持つ）。
func (specs argSpecs) normalize(args any) (*jsonobj.Object, error) {
	source, err := AssertObjectAllowUndefined(args, "arguments")
	if err != nil {
		return nil, err
	}
	if source == nil {
		source = jsonobj.New()
	}
	source = reviveStaleSchemaArgs(source, specs.staleSchemaKinds())
	names := NewStringSet()
	for _, spec := range specs {
		names.Add(spec.name)
	}
	if err := AssertKnownKeys(source, names, "arguments", noHiddenKeys); err != nil {
		return nil, err
	}
	normalized := jsonobj.New()
	for _, spec := range specs {
		value := source.Value(spec.name)
		if !source.Defined(spec.name) || value == nil {
			if spec.required {
				return nil, InvalidArgument(spec.name, "is required", value)
			}
			continue
		}
		var checked any
		switch spec.kind {
		case "query":
			checked, err = NormalizeKyouQuery(value)
		case "string":
			var text string
			if text, err = AssertTrimmedString(value, spec.name); err == nil && spec.enum != nil && !containsStringItem(spec.enum, text) {
				err = InvalidArgument(spec.name, "must be one of: "+strings.Join(spec.enum, ", "), value)
			}
			checked = text
		case "boolean":
			checked, err = AssertBoolean(value, spec.name)
		case "integer":
			checked, err = AssertInteger(value, spec.name, IntRange{Min: I(int64(spec.min)), Max: I(int64(spec.max))})
		case "number":
			checked, err = AssertNumber(value, spec.name, NumberRange{Min: F(spec.min), Max: F(spec.max)})
		case "string_array":
			var items []string
			items, err = AssertStringArray(value, spec.name)
			checked = jsonobj.Strings(items...)
		}
		if err != nil {
			return nil, err
		}
		normalized.Set(spec.name, checked)
	}
	return normalized, nil
}

func handleGetSemanticClusters(ctx *CallContext, args any) (*jsonobj.Object, error) {
	normalized, err := semanticClustersArgs.normalize(args)
	if err != nil {
		return nil, err
	}
	if normalized.Value("sort") == "related" && !normalized.Has("related_to") {
		return nil, InvalidArgument("sort", "related requires related_to", "related")
	}
	return semanticPayload(ctx, "/api/get_semantic_clusters", normalized)
}

// handleRenameSemanticCluster は概念に名前を付ける。記録やタグは変わらない。
func handleRenameSemanticCluster(ctx *CallContext, args any) (*jsonobj.Object, error) {
	normalized, err := renameSemanticClusterArgs.normalize(args)
	if err != nil {
		return nil, err
	}
	// 空の文字列は引数の渡し忘れと見分けられないので、外すときは "-" を受け取る
	name := definedString(normalized, "name")
	if name == "-" {
		name = ""
	}
	normalized.Set("name", name)
	if _, err := semanticPayload(ctx, "/api/rename_semantic_cluster", normalized); err != nil {
		return nil, err
	}
	return jsonobj.Obj("id", normalized.Value("id"), "name", name), nil
}

func summarizeRenameSemanticCluster(payload *jsonobj.Object) string {
	if name := definedString(payload, "name"); name != "" {
		return "Named concept " + definedString(payload, "id") + ": " + name
	}
	return "Concept " + definedString(payload, "id") + " has its automatic name again."
}

func handleGetRelatedKyous(ctx *CallContext, args any) (*jsonobj.Object, error) {
	normalized, err := relatedKyousArgs.normalize(args)
	if err != nil {
		return nil, err
	}
	return semanticPayload(ctx, "/api/get_related_kyous", normalized)
}

// semanticStatusHints は、使えないときに利用者へ何を頼めばよいか。
var semanticStatusHints = map[string]string{
	"disabled":           "searching by meaning is turned off on this server",
	"model_unavailable":  "the model is not installed; the user can run: gkill_server install_tools semantic",
	"clusters_not_built": "concepts have not been made yet; the user can run: gkill_server generate_semantic_cache all",
	"cluster_not_found":  "these concepts no longer exist; replaced lists the concepts their records went to",
	"no_cluster_member":  "no record matching query belongs to a concept; loosen query",
}

// semanticPayload は gkill 本体へ送り、応答から封筒（messages / errors）を除いたものを返す。
func semanticPayload(ctx *CallContext, path string, body *jsonobj.Object) (*jsonobj.Object, error) {
	response, err := ctx.callApi(path, body)
	if err != nil {
		return nil, err
	}
	payload := jsonobj.New()
	for _, key := range response.Keys() {
		if key != "messages" && key != "errors" {
			payload.Set(key, response.Value(key))
		}
	}
	for _, key := range []string{"status", "semantic_status"} {
		if hint, exist := semanticStatusHints[definedString(payload, key)]; exist {
			payload.Set("hint", hint)
		}
	}
	return payload, nil
}

func summarizeSemanticClusters(payload *jsonobj.Object) string {
	if status := definedString(payload, "status"); status != "ok" {
		return "No concepts (" + status + "): " + definedString(payload, "hint")
	}
	return fmt.Sprintf("Returned %d of %s concepts covering %s of %s matching records.", lengthOfArray(payload.Value("clusters")),
		jsString(nullish(payload.Value("total_clusters"), int64(0))), jsString(nullish(payload.Value("assigned_records"), int64(0))), jsString(nullish(payload.Value("candidate_records"), int64(0))))
}

func summarizeRelatedKyous(payload *jsonobj.Object) string {
	parts := []string{}
	for _, key := range []string{"explicit", "nearby_in_time", "nearby_in_place", "similar_in_meaning"} {
		count := "0"
		if group, ok := payload.Object(key); ok && group != nil {
			count = jsString(nullish(group.Value("total_count"), int64(0)))
		}
		parts = append(parts, count+" "+key)
	}
	return "Found " + strings.Join(parts, ", ") + "."
}
