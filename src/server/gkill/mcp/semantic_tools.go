package mcp

// 1つの記録に関わる記録（gkill_get_related_kyous）。
//
// gkill 本体の応答をほとんどそのまま返す。件数も記録も、本体が検索条件に合うものだけから作っている。
// documents/adr/0127-drop-concept-clusters.md

import (
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// argSpec は引数1つの定義。公開するスキーマと入口の検査を、同じ定義から作る。
type argSpec struct {
	name        string
	kind        string // string / integer / number / query
	description string
	min, max    float64 // integer と number だけ
	required    bool
}

type argSpecs []argSpec

const semanticQueryArgDescription = "Conditions records must meet; the same fields as gkill_get_kyous query (calendar_start_time / calendar_end_time, tags, hide_tags, rep_types, words, semantic_text, ...). Omit for everything."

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
		if spec.kind == "query" {
			property.Set("type", "object")
		} else {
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
		properties.Set(spec.name, property)
	}
	return properties
}

// staleSchemaKinds は、古いスキーマを持つクライアントが文字列で送ってきたときに直す型の表（StaleSchemaArgKindsByTool）。
func (specs argSpecs) staleSchemaKinds() []StaleSchemaArgKind {
	list := []StaleSchemaArgKind{}
	for _, spec := range specs {
		if spec.kind == "integer" || spec.kind == "number" {
			list = append(list, StaleSchemaArgKind{Key: spec.name, Kind: "number"})
		}
	}
	return list
}

// normalize は引数を検査し、gkill 本体へ送る形にする（省略したものは載せない。デフォルト値は本体が持つ）。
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
			checked, err = AssertTrimmedString(value, spec.name)
		case "integer":
			checked, err = AssertInteger(value, spec.name, IntRange{Min: I(int64(spec.min)), Max: I(int64(spec.max))})
		case "number":
			checked, err = AssertNumber(value, spec.name, NumberRange{Min: F(spec.min), Max: F(spec.max)})
		}
		if err != nil {
			return nil, err
		}
		normalized.Set(spec.name, checked)
	}
	return normalized, nil
}

func handleGetRelatedKyous(ctx *CallContext, args any) (*jsonobj.Object, error) {
	normalized, err := relatedKyousArgs.normalize(args)
	if err != nil {
		return nil, err
	}
	query, _ := normalized.Object("query")
	isAssumed := assumeForMiProjection(query)
	payload, err := semanticPayload(ctx, "/api/get_related_kyous", normalized)
	if err == nil && isAssumed {
		payload.Set("warnings", jsonobj.Strings(ForMiDefaultProjectionNote))
	}
	return payload, err
}

// semanticStatusHints は、使えないときに利用者へ何を頼めばよいか。
var semanticStatusHints = map[string]string{
	"disabled":          "searching by meaning is turned off on this server",
	"model_unavailable": "the model is not installed; the user can run: gkill_server install_tools semantic",
	"not_indexed":       "the data for searching by meaning has not been made for this record yet; the user can run: gkill_server generate_semantic_cache",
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
