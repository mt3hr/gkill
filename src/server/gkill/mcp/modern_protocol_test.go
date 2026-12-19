package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// 新しいバージョン（2026-07-28）の入口（ADR-0640）。旧バージョンの応答が変わらないことは golden_test.go が見る。

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

// modernBody は新しいバージョンの要求1件。params は "_meta" のほかの欄（`"uri":"…"` など。無ければ空）。
func modernBody(method string, params string) string {
	if params != "" {
		params += ","
	}
	return `{"jsonrpc":"2.0","id":7,"method":"` + method + `","params":{` + params + modernMeta + `}}`
}

func modernHeaders(method string, name string) map[string]string {
	headers := map[string]string{"MCP-Protocol-Version": ModernProtocolVersion, "Mcp-Method": method}
	if name != "" {
		headers["Mcp-Name"] = name
	}
	return headers
}

func modernCall(t *testing.T, server *Server, body string) *jsonobj.Object {
	t.Helper()
	response := server.HandlePayload(context.Background(), parse(t, body), nil)
	if response == nil {
		return nil
	}
	return response.(*jsonobj.Object)
}

func errorCode(t *testing.T, response *jsonobj.Object) int {
	t.Helper()
	return int(floatOf(t, objAt(t, response, "error").Value("code")))
}

func TestIsModernPayload(t *testing.T) {
	for _, tt := range []struct {
		label  string
		body   string
		header string
		want   bool
	}{
		{"_meta names the version", modernBody("tools/list", ""), "", true},
		{"an unsupported version in _meta is still the new style", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`, "", true},
		{"server/discover", `{"jsonrpc":"2.0","id":1,"method":"server/discover"}`, "", true},
		{"the header names the version", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "2026-07-28", true},
		{"plain request", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "", false},
		{"the header of an older revision", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "2025-11-25", false},
		{"a header that is not a version", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "latest", false},
		{"_meta with only a progress token", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":1}}}`, "", false},
		{"initialize is always the old style", modernBody("initialize", ""), "2026-07-28", false},
		{"batch", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, "", false},
	} {
		t.Run(tt.label, func(t *testing.T) {
			expectEqual(t, IsModernPayload(parse(t, tt.body), tt.header), tt.want)
		})
	}
}

// 同じツールを新旧どちらで呼んでも、AI へ渡る中身は同じ。
func TestModernToolsMatchLegacy(t *testing.T) {
	client := createTransportMockClient()
	client.callApi = func(string, *jsonobj.Object, bool, string) (*jsonobj.Object, error) {
		return obj("errors", arr(), "messages", arr(), "tag_names", strs("TagA")), nil
	}
	server := NewReadServer(client, nil)

	list := objAt(t, modernCall(t, server, modernBody("tools/list", "")), "result")
	expectEqual(t, list.Value("tools"), toolsToAny(server.Tools))
	expectEqual(t, list.Value("resultType"), "complete")
	expectEqual(t, list.Value("cacheScope"), "private")
	expectTrue(t, floatOf(t, list.Value("ttlMs")) >= 0, "ttlMs must be a non-negative number")

	result := objAt(t, modernCall(t, server, modernBody("tools/call", `"name":"gkill_get_all_tag_names","arguments":{}`)), "result")
	legacy := objAt(t, server.HandleMessage(context.Background(), parse(t,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"gkill_get_all_tag_names","arguments":{}}}`), nil), "result")
	expectEqual(t, result.Value("resultType"), "complete")
	expectEqual(t, objAt(t, result, "_meta", metaServerInfo).Value("name"), server.ServerName)
	result.Delete("resultType")
	result.Delete("_meta")
	expectEqual(t, result, legacy)

	// 引数の誤りは新しいバージョンでも「ツールの失敗」で返す（AI が読んで直せる）。ツールが無いのは要求の誤り
	badArgument := objAt(t, modernCall(t, server, modernBody("tools/call", `"name":"gkill_get_all_tag_names","arguments":{"nope":1}`)), "result")
	expectEqual(t, badArgument.Value("isError"), true)
	expectEqual(t, errorCode(t, modernCall(t, server, modernBody("tools/call", `"name":"gkill_add_tag","arguments":{}`))), codeInvalidParams)
	expectEqual(t, errorCode(t, modernCall(t, server, modernBody("tools/call", `"arguments":{}`))), codeInvalidParams)
}

func TestModernDiscover(t *testing.T) {
	for _, variant := range serverVariants {
		server := variant.make(createTransportMockClient(), nil)
		result := objAt(t, modernCall(t, server, modernBody("server/discover", "")), "result")
		expectEqual(t, result.Value("supportedVersions"), strs(ModernProtocolVersion))
		capabilities := objAt(t, result, "capabilities")
		// 使えないものを宣言しない（listChanged・subscribe・directoryRead）
		expectEqual(t, capabilities, obj("tools", obj(), "resources", obj(), "extensions", obj("io.modelcontextprotocol/skills", obj())))
		expectEqual(t, objAt(t, result, "_meta", metaServerInfo).Value("name"), server.ServerName)
	}
}

// メッセージの形式の誤り。stdio にはステータスが無いので番号だけを見る（HTTP のステータスは次のテスト）。
func TestModernEnvelopeErrors(t *testing.T) {
	server := NewReadServer(createTransportMockClient(), nil)
	withMeta := func(meta string) string {
		return `{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{"_meta":{` + meta + `}}}`
	}
	for _, tt := range []struct {
		label string
		body  string
		code  int
	}{
		{"no _meta", `{"jsonrpc":"2.0","id":7,"method":"server/discover"}`, codeInvalidParams},
		{"no capabilities", withMeta(`"io.modelcontextprotocol/protocolVersion":"2026-07-28"`), codeInvalidParams},
		{"version is not a string", withMeta(`"io.modelcontextprotocol/protocolVersion":1,"io.modelcontextprotocol/clientCapabilities":{}`), codeInvalidParams},
		{"unsupported version", withMeta(`"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}`), codeUnsupportedProtocolVersion},
		{"unknown method", modernBody("resources/directory/read", ""), codeMethodNotFound},
		{"ping was removed", modernBody("ping", ""), codeMethodNotFound},
		{"null id", `{"jsonrpc":"2.0","id":null,"method":"tools/list","params":{` + modernMeta + `}}`, codeInvalidRequest},
		{"a cursor this server never issued", modernBody("tools/list", `"cursor":"x"`), codeInvalidParams},
	} {
		t.Run(tt.label, func(t *testing.T) {
			expectEqual(t, errorCode(t, modernCall(t, server, tt.body)), tt.code)
		})
	}
	data := objAt(t, modernCall(t, server, withMeta(`"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}`)), "error", "data")
	expectEqual(t, data, obj("supported", strs(ModernProtocolVersion), "requested", "1900-01-01"))

	// 通知には、正しくても誤っていても何も返さない
	expectTrue(t, modernCall(t, server, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{`+modernMeta+`}}`) == nil, "a notification must not be answered")
	expectTrue(t, modernCall(t, server, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`) == nil, "a malformed notification must not be answered")
}

func TestModernOverHTTP(t *testing.T) {
	client := createTransportMockClient()
	oauth := makeOAuth(t, "gkill:read")
	transport := mustTransport(t, NewReadServer(client, nil), 0, oauth, HttpTransportOptions{})
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", startTransport(t, transport))
	token := mintAccessToken(t, oauth, "testuser", "gkill:read", registerClient(t, oauth))
	post := func(t *testing.T, body string, headers map[string]string) *http.Response {
		t.Helper()
		merged := map[string]string{"Authorization": "Bearer " + token}
		for key, value := range headers {
			merged[key] = value
		}
		return postJSON(t, endpoint, body, merged)
	}

	without := func(headers map[string]string, key string) map[string]string {
		delete(headers, key)
		return headers
	}
	replaced := func(headers map[string]string, key string, value string) map[string]string {
		headers[key] = value
		return headers
	}
	toolCall := modernBody("tools/call", `"name":"gkill_get_all_tag_names","arguments":{}`)
	encodedName := "=?base64?" + base64.StdEncoding.EncodeToString([]byte("gkill_get_all_tag_names")) + "?="

	for _, tt := range []struct {
		label   string
		body    string
		headers map[string]string
		status  int
		code    int // 0 は成功
	}{
		{"tools/list", modernBody("tools/list", ""), modernHeaders("tools/list", ""), 200, 0},
		{"tools/call", toolCall, modernHeaders("tools/call", "gkill_get_all_tag_names"), 200, 0},
		{"Base64 name", toolCall, modernHeaders("tools/call", encodedName), 200, 0},
		{"broken Base64 name", toolCall, modernHeaders("tools/call", "=?base64?***?="), 400, codeHeaderMismatch},
		{"no version header", modernBody("tools/list", ""), without(modernHeaders("tools/list", ""), "MCP-Protocol-Version"), 400, codeHeaderMismatch},
		{"another version in the header", modernBody("tools/list", ""), replaced(modernHeaders("tools/list", ""), "MCP-Protocol-Version", "2025-11-25"), 400, codeHeaderMismatch},
		{"no method header", modernBody("tools/list", ""), without(modernHeaders("tools/list", ""), "Mcp-Method"), 400, codeHeaderMismatch},
		{"another method in the header", modernBody("tools/list", ""), modernHeaders("skills/list", ""), 400, codeHeaderMismatch},
		{"no name header", toolCall, modernHeaders("tools/call", ""), 400, codeHeaderMismatch},
		{"another tool in the header", toolCall, modernHeaders("tools/call", "gkill_status"), 400, codeHeaderMismatch},
		{"no _meta in the body", `{"jsonrpc":"2.0","id":7,"method":"tools/list"}`, modernHeaders("tools/list", ""), 400, codeInvalidParams},
		{"batch", "[" + modernBody("tools/list", "") + "]", modernHeaders("tools/list", ""), 400, codeInvalidRequest},
		{"unsupported version",
			`{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`,
			replaced(modernHeaders("tools/list", ""), "MCP-Protocol-Version", "2099-01-01"), 400, codeUnsupportedProtocolVersion},
		{"unknown method", modernBody("prompts/list", ""), modernHeaders("prompts/list", ""), 404, codeMethodNotFound},
		// メッセージの形式は正しいので 200。400 にすると、相手が旧バージョンのサーバかを疑って initialize からやり直すクライアントがある
		{"unknown tool", modernBody("tools/call", `"name":"nope","arguments":{}`), modernHeaders("tools/call", "nope"), 200, codeInvalidParams},
	} {
		t.Run(tt.label, func(t *testing.T) {
			res := post(t, tt.body, tt.headers)
			body := httpJSONBody(t, res)
			expectEqual(t, res.StatusCode, tt.status)
			if tt.code == 0 {
				expectEqual(t, objAt(t, body, "result").Value("resultType"), "complete")
				return
			}
			expectEqual(t, errorCode(t, body), tt.code)
		})
	}

	t.Run("a notification is accepted without a body", func(t *testing.T) {
		res := post(t, `{"jsonrpc":"2.0","method":"notifications/x","params":{`+modernMeta+`}}`, modernHeaders("notifications/x", ""))
		defer res.Body.Close()
		expectEqual(t, res.StatusCode, 202)
	})

	// 同じ入口で旧バージョンのクライアントが今までどおり動く（バージョンのヘッダが付いていても）
	t.Run("legacy clients on the same endpoint", func(t *testing.T) {
		body := httpJSONBody(t, post(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, nil))
		expectEqual(t, objAt(t, body, "result").Value("protocolVersion"), "2024-11-05")
		res := post(t, `{"jsonrpc":"2.0","id":2,"method":"nope"}`, map[string]string{"MCP-Protocol-Version": "2024-11-05"})
		expectEqual(t, res.StatusCode, 200)
		expectEqual(t, errorCode(t, httpJSONBody(t, res)), codeMethodNotFound)
	})
}

// gkill のセッション切れは、新しいバージョンでも 401 で認可のやり直しを求める（ADR-0639）。
// エラーの結果で返すと、クライアントは再ログインを求めないまま全部失敗し続ける。
func TestModernExpiredGkillSessionReturns401(t *testing.T) {
	for _, tt := range []struct{ method, params, name string }{
		{"tools/call", `"name":"gkill_status","arguments":{}`, "gkill_status"},
		{"skills/list", "", ""},
		{"skills/get", `"uri":"skill://weekly/SKILL.md"`, ""},
		{"resources/read", `"uri":"skill://weekly/SKILL.md"`, "skill://weekly/SKILL.md"},
	} {
		t.Run(tt.method, func(t *testing.T) {
			gkill := expiredSessionGkill(t)
			client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
			oauth := makeOAuth(t, "gkill:read")
			transport := mustTransport(t, NewReadServer(client, nil), 0, oauth, HttpTransportOptions{})
			endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", startTransport(t, transport))
			access, _ := mintTokenPair(t, oauth, "expired", registerClient(t, oauth))

			headers := modernHeaders(tt.method, tt.name)
			headers["Authorization"] = "Bearer " + access
			res := postJSON(t, endpoint, modernBody(tt.method, tt.params), headers)
			defer res.Body.Close()
			expectEqual(t, res.StatusCode, 401)
			mustContain(t, res.Header.Get("Www-Authenticate"), `error="invalid_token"`)
			_, ok := oauth.ValidateAccessToken(access)
			expectTrue(t, !ok, "the token of the expired session must be revoked")
		})
	}
}

// 並行する2人の skills/list が、それぞれ自分のセッションで gkill を呼び出す（ADR-0601）。
func TestModernConcurrentSkillListsKeepSessionsSeparate(t *testing.T) {
	var mu sync.Mutex
	inFlight := 0
	barrier := make(chan struct{})
	client := &syncMockClient{mockClient: createTransportMockClient(), callApi: func(sid string) *jsonobj.Object {
		mu.Lock()
		inFlight++
		if inFlight == 2 {
			close(barrier)
		}
		mu.Unlock()
		<-barrier
		name := sid[len("sess-"):]
		return obj("errors", arr(), "messages", arr(), "skills", arr(manifestSkill(name, obj("name", name, "description", "d"))))
	}}
	oauth := makeOAuth(t, "gkill:read")
	transport := mustTransport(t, NewReadServer(client, nil), 0, oauth, HttpTransportOptions{})
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", startTransport(t, transport))
	clientID := registerClient(t, oauth)

	var wg sync.WaitGroup
	got := map[string]string{}
	for _, user := range []string{"testuser-a", "testuser-b"} {
		headers := modernHeaders("skills/list", "")
		headers["Authorization"] = "Bearer " + mintAccessToken(t, oauth, user, "gkill:read", clientID)
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := httpJSONBody(t, postJSON(t, endpoint, modernBody("skills/list", ""), headers))
			skill := objAt(t, arrAt(t, body, "result", "skills")[0])
			mu.Lock()
			defer mu.Unlock()
			got[user] = strAt(t, skill, "uri")
		}()
	}
	wg.Wait()
	for _, user := range []string{"testuser-a", "testuser-b"} {
		expectEqual(t, got[user], "skill://"+user+"/SKILL.md")
	}
}

// syncMockClient は並行に呼ばれる CallApi 用（mockClient は呼び出しの記録でロックを取らない）。
type syncMockClient struct {
	*mockClient
	callApi func(sid string) *jsonobj.Object
}

func (c *syncMockClient) CallApi(_ context.Context, _ string, _ *jsonobj.Object, _ bool, sid string) (*jsonobj.Object, error) {
	return c.callApi(sid), nil
}
