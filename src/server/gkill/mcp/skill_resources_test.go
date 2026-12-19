package mcp

import (
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// Skills 拡張で配る形（ADR-0640）。実際の gkill_server とつないで digest まで比べるテストは
// gkill_server_api の handle_skill_mcp_test.go。ここでは変換の仕方と、何を配らないかを見る。

const testDigest = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func manifestFile(path string, size int, isText bool) *jsonobj.Object {
	return obj("path", path, "size", size, "is_text", isText, "revision", "r", "digest", testDigest)
}

// manifestSkill は include_manifest つきの /api/get_skill_list が返すスキル1つ。
func manifestSkill(name string, frontmatter any, files ...any) *jsonobj.Object {
	all := append(arr(manifestFile("SKILL.md", 120, true)), files...)
	return obj("name", name, "description", "d", "file_count", len(all), "invalid_reason", "", "frontmatter", frontmatter, "files", all)
}

func TestSkillsList(t *testing.T) {
	client := createReadWriteMockClient()
	server := NewWriteServer(client, nil)
	frontmatter := obj("name", "weekly", "description", "  週次  ", "license", "MIT", "metadata", obj("tags", strs("a")))
	tooMany := []any{}
	for i := range maxSkillResources {
		tooMany = append(tooMany, manifestFile("references/"+itoa(i)+".md", 1, true))
	}
	broken := manifestSkill("broken", nil)
	broken.Set("invalid_reason", "SKILL.md is missing")
	client.mockResolvedValue(obj("skills", arr(
		manifestSkill("weekly", frontmatter, manifestFile("assets/logo.png", 8, false), manifestFile("scripts/run.py", 5, true)),
		broken,
		manifestSkill("not-json", nil),
		manifestSkill("renamed", obj("name", "another", "description", "d")),
		manifestSkill("no-description", obj("name", "no-description")),
		manifestSkill("too-many", obj("name", "too-many", "description", "d"), tooMany...),
		manifestSkill("too-large", obj("name", "too-large", "description", "d"), manifestFile("big.bin", maxSkillTotalBytes, false)),
		// include_manifest を知らない古い gkill_server の形
		obj("name", "old-server", "description", "d", "file_count", 1, "invalid_reason", ""),
	)))

	result := objAt(t, modernCall(t, server, modernBody("skills/list", "")), "result")
	expectEqual(t, client.calls[0].Pathname, "/api/get_skill_list")
	expectEqual(t, client.calls[0].Body.Value("include_manifest"), true)
	expectEqual(t, len(client.calls), 1) // スキルごとに聞き直さない
	expectEqual(t, result.Value("ttlMs"), 0)
	expectEqual(t, result.Value("cacheScope"), "private")
	expectEqual(t, result.Value("resultType"), "complete")
	expectEqual(t, result.Value("skills"), arr(obj(
		"uri", "skill://weekly/SKILL.md",
		"frontmatter", frontmatter,
		"resources", arr(
			obj("uri", "skill://weekly/SKILL.md", "digest", testDigest, "size", 120),
			obj("uri", "skill://weekly/assets/logo.png", "digest", testDigest, "size", 8),
			obj("uri", "skill://weekly/scripts/run.py", "digest", testDigest, "size", 5),
		),
	)))

	resources := arrAt(t, modernCall(t, server, modernBody("resources/list", "")), "result", "resources")
	expectEqual(t, resources, arr(
		obj("uri", "skill://weekly/SKILL.md", "name", "weekly", "mimeType", "text/markdown", "size", 120, "description", "  週次  "),
		obj("uri", "skill://weekly/assets/logo.png", "name", "weekly/assets/logo.png", "mimeType", "image/png", "size", 8),
		obj("uri", "skill://weekly/scripts/run.py", "name", "weekly/scripts/run.py", "mimeType", "text/x-python", "size", 5),
	))
	expectEqual(t, arrAt(t, modernCall(t, server, modernBody("resources/templates/list", "")), "result", "resourceTemplates"), arr())
}

func TestSkillsGetAndRead(t *testing.T) {
	notFound := func(code string) error {
		return NewGkillApiError("API error at /api/get_skill", obj("errors", arr(obj("error_code", code, "error_message", "x"))))
	}
	setup := func() (*mockClient, *Server) {
		client := createReadWriteMockClient()
		return client, NewReadServer(client, nil)
	}

	t.Run("skills/get は一覧と同じ形", func(t *testing.T) {
		client, server := setup()
		client.mockResolvedValue(obj("skill", manifestSkill("weekly", obj("name", "weekly", "description", "d")), "file", nil))
		skill := objAt(t, modernCall(t, server, modernBody("skills/get", `"uri":"skill://weekly/SKILL.md"`)), "result", "skill")
		expectEqual(t, client.calls[0].Body.Value("name"), "weekly")
		expectEqual(t, client.calls[0].Body.Value("include_manifest"), true)
		expectEqual(t, skill, obj(
			"uri", "skill://weekly/SKILL.md",
			"frontmatter", obj("name", "weekly", "description", "d"),
			"resources", arr(obj("uri", "skill://weekly/SKILL.md", "digest", testDigest, "size", 120)),
		))
	})

	t.Run("resources/read はテキストを text、ほかを blob で返す", func(t *testing.T) {
		client, server := setup()
		client.mockResolvedValueOnce(skillFileResponse(obj("path", "SKILL.md", "size", 3, "is_text", true, "content", "\ufeffa\n", "content_base64", "", "content_omitted", false)))
		client.mockResolvedValueOnce(skillFileResponse(obj("path", "assets/logo.png", "size", 8, "is_text", false, "content", "", "content_base64", "iVBORw0KGgo=", "content_omitted", false)))
		text := arrAt(t, modernCall(t, server, modernBody("resources/read", `"uri":"skill://weekly/SKILL.md"`)), "result", "contents")
		expectEqual(t, text, arr(obj("uri", "skill://weekly/SKILL.md", "mimeType", "text/markdown", "text", "\ufeffa\n")))
		blob := arrAt(t, modernCall(t, server, modernBody("resources/read", `"uri":"skill://weekly/assets/logo.png"`)), "result", "contents")
		expectEqual(t, blob, arr(obj("uri", "skill://weekly/assets/logo.png", "mimeType", "image/png", "blob", "iVBORw0KGgo=")))
		// デフォルトの max_file_bytes（8 MiB）だと、一覧に載るのに読めないファイルが出る
		expectEqual(t, client.calls[0].Body.Value("max_bytes"), maxSkillTotalBytes)
	})

	t.Run("配っていないものは -32602", func(t *testing.T) {
		for _, tt := range []struct{ method, uri, gkillError string }{
			{"skills/get", "skill://nope/SKILL.md", "ERR000430"},
			{"skills/get", "skill://Bad_Name/SKILL.md", "ERR000432"},
			{"skills/get", "skill://weekly/references/a.md", ""},
			{"skills/get", "https://example.com/SKILL.md", ""},
			{"resources/read", "skill://weekly/nope.md", "ERR000431"},
			{"resources/read", "skill://weekly/../x", "ERR000433"},
			{"resources/read", "skill://weekly", ""},
			{"resources/read", "file:///etc/hosts", ""},
		} {
			client, server := setup()
			if tt.gkillError != "" {
				client.mockRejectedValueOnce(notFound(tt.gkillError))
			}
			response := modernCall(t, server, modernBody(tt.method, `"uri":"`+tt.uri+`"`))
			expectEqual(t, errorCode(t, response), codeInvalidParams)
			expectEqual(t, objAt(t, response, "error", "data").Value("uri"), tt.uri)
			if tt.gkillError == "" {
				expectEqual(t, len(client.calls), 0)
			}
		}
		_, server := setup()
		expectEqual(t, errorCode(t, modernCall(t, server, modernBody("skills/get", ""))), codeInvalidParams)
	})

	t.Run("内容が不正なスキルを名前を指定して聞かれたら理由を返す", func(t *testing.T) {
		client, server := setup()
		broken := manifestSkill("weekly", nil)
		broken.Set("invalid_reason", "description is empty")
		client.mockResolvedValue(obj("skill", broken, "file", nil))
		response := modernCall(t, server, modernBody("skills/get", `"uri":"skill://weekly/SKILL.md"`))
		expectEqual(t, errorCode(t, response), codeInvalidParams)
		mustContain(t, strAt(t, objAt(t, response, "error"), "message"), "description is empty")
	})

	t.Run("gkill の障害は「無い」と区別する", func(t *testing.T) {
		client, server := setup()
		client.mockRejectedValueOnce(notFound("ERR000440"))
		expectEqual(t, errorCode(t, modernCall(t, server, modernBody("resources/read", `"uri":"skill://weekly/SKILL.md"`))), codeInternalError)
	})

	t.Run("上限を超えて中身が省かれたものを空のファイルとして返さない", func(t *testing.T) {
		client, server := setup()
		client.mockResolvedValue(skillFileResponse(obj("path", "big.bin", "size", 20000000, "is_text", false, "content", "", "content_base64", "", "content_omitted", true)))
		expectEqual(t, errorCode(t, modernCall(t, server, modernBody("resources/read", `"uri":"skill://weekly/big.bin"`))), codeInvalidParams)
	})
}

func TestSkillResourceMimeTypes(t *testing.T) {
	for _, tt := range []struct {
		path   string
		isText bool
		want   string
	}{
		{"SKILL.md", true, "text/markdown"},
		{"references/GUIDE.MD", true, "text/markdown"},
		{"data.json", true, "application/json"},
		{"LICENSE", true, "text/plain"},
		{"notes.unknown", true, "text/plain"},
		{"logo.png", false, "image/png"},
		{"broken.md", false, "application/octet-stream"},
	} {
		expectEqual(t, skillResourceMimeType(tt.path, tt.isText), tt.want)
	}
	for ext := range skillTextMimeTypes {
		expectEqual(t, ext, strings.ToLower(ext))
	}
}
