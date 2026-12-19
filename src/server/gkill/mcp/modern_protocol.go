package mcp

// 編集前に読む: .claude/skills/gkill-mcp/SKILL.md
//
// MCP の新しいバージョン（2026-07-28 以降）の入口。バージョン・能力を要求ごとの params._meta で宣言し、initialize が無い。
// Skills 拡張（skill_resources.go）がこのバージョンを前提にしている。
//
// 同じ入口（/mcp と stdio）で旧バージョンと併存する。バージョンの判定は IsModernPayload の1箇所で、当てはまらない要求は
// 今までどおり HandleMessage が答える。**旧バージョンの応答は1バイトも変えない**（golden_test.go が固定する）。
// ツールの実行は旧バージョンと同じ関数（runToolCall）を通すので、2つの実装にはならない（ADR-0640）。

import (
	"context"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// ModernProtocolVersion はこのサーバが話す新しいバージョン。
const ModernProtocolVersion = "2026-07-28"

// 要求・結果の _meta に載る予約キー。
const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo         = "io.modelcontextprotocol/serverInfo"
)

// HTTP で本文の値をコピーして送られてくるヘッダ。
const (
	headerProtocolVersion = "Mcp-Protocol-Version"
	headerMethod          = "Mcp-Method"
	headerName            = "Mcp-Name"
)

// JSON-RPC のエラー番号。-3202x は MCP の仕様が割り当てたもの。
const (
	codeInvalidRequest             = -32600
	codeMethodNotFound             = -32601
	codeInvalidParams              = -32602
	codeInternalError              = -32603
	codeHeaderMismatch             = -32020
	codeUnsupportedProtocolVersion = -32022
)

// 応答をキャッシュしてよい時間（ttlMs）。スキルは AI の書き込みや画面のアップロードがすぐ反映されるよう 0、
// ツール一覧とバージョンの情報はプロセスが入れ替わるまで変わらないので5分。
const (
	ttlMsSkills = 0
	ttlMsStatic = 5 * 60 * 1000
)

// modernVersionPattern はバージョンの形（日付）。比べるのは文字列のままでよい。
var modernVersionPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func isModernVersion(version string) bool {
	return modernVersionPattern.MatchString(version) && version >= ModernProtocolVersion
}

// protocolError は JSON-RPC のエラー。HTTP のときは Status で返す（stdio では使わない）。
//
// 400 / 404 にするのは仕様が決めているもの（メッセージの形式・ヘッダ・バージョンの誤りと、無いメソッド）だけ。
// 中身まで読んだうえでの「そのスキルは無い」「そのツールは無い」は 200 で返す —— クライアントは
// 400 を見ると相手が旧バージョンのサーバかを疑い、initialize からやり直すことがある。
type protocolError struct {
	Status  int
	Code    int
	Message string
	Data    *jsonobj.Object
}

func (e *protocolError) Error() string { return e.Message }

func invalidParams(message string, data *jsonobj.Object) *protocolError {
	return &protocolError{Status: http.StatusOK, Code: codeInvalidParams, Message: message, Data: data}
}

func malformed(code int, message string) *protocolError {
	return &protocolError{Status: http.StatusBadRequest, Code: code, Message: message}
}

// IsModernPayload は新しいバージョンの要求か。protocolHeader は MCP-Protocol-Version ヘッダの値（stdio では空）。
//
// 旧バージョンのクライアントも _meta（progressToken だけ等）や古いバージョン名のヘッダを送るので、
// 「新しいバージョンを宣言したか」だけで決める。initialize は旧バージョンの入口なので、何が付いていても旧バージョン。
func IsModernPayload(payload any, protocolHeader string) bool {
	message, isObject := payload.(*jsonobj.Object)
	if !isObject || message == nil {
		return isModernVersion(protocolHeader)
	}
	method, _ := message.String("method")
	if method == "initialize" {
		return false
	}
	if isModernVersion(protocolHeader) || method == "server/discover" {
		return true
	}
	params, ok := message.Object("params")
	if !ok || params == nil {
		return false
	}
	meta, ok := params.Object("_meta")
	return ok && meta != nil && meta.Has(metaProtocolVersion)
}

// HandleModernMessage は新しいバージョンのメッセージ1件を処理し、応答と HTTP のステータスを返す。
// header は HTTP のヘッダで、本文と食い違えば断る。stdio では nil。通知には nil と 202。
func (s *Server) HandleModernMessage(goCtx context.Context, payload any, header http.Header, ctx *RequestContext) (*jsonobj.Object, int) {
	rc := s.requestContextOrCurrent(ctx)
	message, isObject := payload.(*jsonobj.Object)
	if !isObject || message == nil {
		// バッチは新しいバージョンで無くなった
		return modernErrorResponse(nil, malformed(codeInvalidRequest, "Invalid Request: the body must be a single JSON-RPC message")), http.StatusBadRequest
	}
	var id any
	if message.Has("id") {
		id = message.Value("id")
	}
	result, protocolErr := s.handleModernRequest(goCtx, message, header, &rc)
	if protocolErr != nil {
		if !message.Has("id") && header == nil {
			// stdio の通知には何も返せない
			return nil, http.StatusAccepted
		}
		return modernErrorResponse(id, protocolErr), protocolErr.Status
	}
	if result == nil {
		return nil, http.StatusAccepted
	}
	return jsonobj.Obj("jsonrpc", "2.0", "id", id, "result", s.completeResult(result)), http.StatusOK
}

func modernErrorResponse(id any, err *protocolError) *jsonobj.Object {
	body := jsonobj.Obj("code", err.Code, "message", err.Message)
	if err.Data != nil {
		body.Set("data", err.Data)
	}
	return jsonobj.Obj("jsonrpc", "2.0", "id", id, "error", body)
}

// completeResult は新しいバージョンの全結果に要る欄（resultType と、サーバの名前を示す serverInfo）を足す。
func (s *Server) completeResult(result *jsonobj.Object) *jsonobj.Object {
	result.Set("resultType", "complete")
	result.Set("_meta", jsonobj.Obj(metaServerInfo, s.serverInfo()))
	return result
}

// cacheable は応答にキャッシュしてよい時間の欄を足す。内容は利用者ごとに違いうるので、共有キャッシュには保存させない。
func cacheable(result *jsonobj.Object, ttlMs int) *jsonobj.Object {
	return result.Set("ttlMs", ttlMs).Set("cacheScope", "private")
}

// handleModernRequest はメッセージの形式を検査してメソッドへ振り分ける。通知なら nil, nil。
func (s *Server) handleModernRequest(goCtx context.Context, message *jsonobj.Object, header http.Header, rc *RequestContext) (*jsonobj.Object, *protocolError) {
	method, _ := message.String("method")
	if message.Value("jsonrpc") != "2.0" || method == "" {
		return nil, malformed(codeInvalidRequest, "Invalid Request")
	}
	if message.Has("id") {
		id := message.Value("id")
		if _, isString := id.(string); !isString && !jsonobj.IsNumber(id) {
			return nil, malformed(codeInvalidRequest, "Invalid Request: id must be a string or a number")
		}
	}
	params, _ := message.Object("params")
	if params == nil {
		params = jsonobj.New()
	}
	version, protocolErr := checkModernMeta(params)
	if protocolErr != nil {
		return nil, protocolErr
	}
	if header != nil {
		if protocolErr := checkModernHeaders(header, version, method, params); protocolErr != nil {
			return nil, protocolErr
		}
	}
	if version != ModernProtocolVersion {
		protocolErr := malformed(codeUnsupportedProtocolVersion, "Unsupported protocol version")
		protocolErr.Data = jsonobj.Obj("supported", jsonobj.Strings(ModernProtocolVersion), "requested", version)
		return nil, protocolErr
	}
	if !message.Has("id") {
		return nil, nil
	}

	switch method {
	case "server/discover":
		return cacheable(s.discoverResult(), ttlMsStatic), nil
	case "tools/list":
		if protocolErr := rejectUnknownCursor(params); protocolErr != nil {
			return nil, protocolErr
		}
		return cacheable(jsonobj.Obj("tools", toolsToAny(s.Tools)), ttlMsStatic), nil
	case "tools/call":
		name, isString := params.String("name")
		if !isString || !s.hasTool(strings.TrimSpace(name)) {
			return nil, invalidParams(UnknownToolMessage(jsString(params.Value("name"))), nil)
		}
		return s.runToolCall(goCtx, params, rc), nil
	case "skills/list", "skills/get", "resources/list", "resources/read":
		return s.handleSkillMethod(goCtx, method, params, rc)
	case "resources/templates/list":
		if protocolErr := rejectUnknownCursor(params); protocolErr != nil {
			return nil, protocolErr
		}
		return cacheable(jsonobj.Obj("resourceTemplates", jsonobj.Arr()), ttlMsStatic), nil
	}
	return nil, &protocolError{Status: http.StatusNotFound, Code: codeMethodNotFound, Message: "Method not found: " + method}
}

// discoverResult は server/discover の中身。Skills 拡張を宣言するには resources も要る（仕様の MUST）。
// directoryRead は宣言しない（skills/list が全ファイルを載せるので、フォルダの一覧は要らない）。
func (s *Server) discoverResult() *jsonobj.Object {
	return jsonobj.Obj(
		"supportedVersions", jsonobj.Strings(ModernProtocolVersion),
		"capabilities", jsonobj.Obj(
			"tools", jsonobj.New(),
			"resources", jsonobj.New(),
			"extensions", jsonobj.Obj(skillsExtensionID, jsonobj.New()),
		),
	)
}

func (s *Server) hasTool(name string) bool {
	for _, tool := range s.Tools {
		if toolName, _ := tool.String("name"); toolName == name {
			return true
		}
	}
	return false
}

// rejectUnknownCursor は、一覧を1頁で返しきるメソッドに渡された cursor を断る（こちらが発行した値ではない）。
func rejectUnknownCursor(params *jsonobj.Object) *protocolError {
	if params.Defined("cursor") && params.Value("cursor") != nil {
		return invalidParams("Invalid cursor: this server returns the whole list in one page", nil)
	}
	return nil
}

// checkModernMeta は params._meta の必須欄を検査し、宣言されたバージョンを返す。
func checkModernMeta(params *jsonobj.Object) (string, *protocolError) {
	meta, _ := params.Object("_meta")
	if meta == nil {
		return "", malformed(codeInvalidParams, "Invalid params: _meta must carry "+metaProtocolVersion+" and "+metaClientCapabilities)
	}
	version, isString := meta.String(metaProtocolVersion)
	if !isString || version == "" {
		return "", malformed(codeInvalidParams, "Invalid params: _meta is missing "+metaProtocolVersion)
	}
	if !IsPlainObject(meta.Value(metaClientCapabilities)) {
		return "", malformed(codeInvalidParams, "Invalid params: _meta is missing "+metaClientCapabilities)
	}
	return version, nil
}

// checkModernHeaders は HTTP のヘッダが本文のコピーになっているかを見る。
// 途中の中継がヘッダで振り分け、こちらが本文で動くと、別の要求として通ってしまうため（仕様の MUST）。
func checkModernHeaders(header http.Header, version string, method string, params *jsonobj.Object) *protocolError {
	if protocolErr := matchHeader(header, headerProtocolVersion, version, false); protocolErr != nil {
		return protocolErr
	}
	if protocolErr := matchHeader(header, headerMethod, method, false); protocolErr != nil {
		return protocolErr
	}
	source := ""
	switch method {
	case "tools/call", "prompts/get":
		source = "name"
	case "resources/read":
		source = "uri"
	default:
		return nil
	}
	name, isString := params.String(source)
	if !isString {
		return malformed(codeInvalidParams, "Invalid params: "+source+" must be a string")
	}
	return matchHeader(header, headerName, name, true)
}

func matchHeader(header http.Header, key string, want string, encoded bool) *protocolError {
	values := header.Values(key)
	if len(values) == 0 {
		return malformed(codeHeaderMismatch, "Header mismatch: the "+key+" header is required")
	}
	got := strings.TrimSpace(values[0])
	if encoded {
		decoded, ok := decodeHeaderValue(got)
		if !ok {
			return malformed(codeHeaderMismatch, "Header mismatch: the "+key+" header is not valid Base64")
		}
		got = decoded
	}
	if len(values) > 1 || got != want {
		return malformed(codeHeaderMismatch, "Header mismatch: the "+key+" header does not match the request body")
	}
	return nil
}

// decodeHeaderValue は "=?base64?…?=" の形ならデコードする。それ以外はそのまま。
func decodeHeaderValue(value string) (string, bool) {
	const prefix, suffix = "=?base64?", "?="
	if len(value) < len(prefix)+len(suffix) || !strings.HasPrefix(value, prefix) || !strings.HasSuffix(value, suffix) {
		return value, true
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(value[len(prefix) : len(value)-len(suffix)])
	if err != nil {
		return "", false
	}
	return string(decoded), true
}
