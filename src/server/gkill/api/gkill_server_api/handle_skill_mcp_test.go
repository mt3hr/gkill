package gkill_server_api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/skills"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// アップロードしたスキルが、MCP の Skills 拡張で**受け取った側の照合を通る形**で届くこと（ADR-0640）。
//
// 受け取った側は、一覧の digest・size と届いたバイト列、一覧の frontmatter と SKILL.md を自分で読んだ結果を
// 突き合わせ、1つでも違えば読み込まない。gkill_server と MCP の片側ずつのテストでは、途中の JSON 化で
// 値が変わる（改行・BOM・"<"・日付の書き換え）ことに気づけないので、実物どうしを繋いで全ファイルを照合する。
func TestSkillsOverMCPPassClientVerification(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	tsURL := ts.URL
	sessionID := addZipCacheTestUser(t, gkillAPI, "testuser_skill")

	manifest := "\ufeff---\r\nname: weekly\r\ndescription: \"  a < b & c  \"\r\nreleased: 2024-01-01\r\nmetadata:\r\n  version: 1.5\r\n---\r\n# 手順\r\n"
	contents := map[string][]byte{
		"SKILL.md":           []byte(manifest),
		"references/tags.md": []byte("# タグ\u2028 <b>&amp;</b>\n"),
		"references/empty":   {},
		"assets/logo.png":    {0x89, 'P', 'N', 'G', 0x00, 0xff},
		"assets/not-utf8.md": {'a', 0xff, 0xfe, '\n'},
	}
	archive := &bytes.Buffer{}
	writer := zip.NewWriter(archive)
	for path, content := range contents {
		entry, err := writer.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	uploaded := &req_res.UploadSkillResponse{}
	status := postSkillAPI(t, tsURL+"/api/upload_skill", &req_res.UploadSkillRequest{
		SessionID: sessionID, LocaleName: "en", ZipBase64: base64.StdEncoding.EncodeToString(archive.Bytes()),
	}, uploaded)
	if status != http.StatusOK || !uploaded.Applied {
		t.Fatalf("upload: status=%d res=%+v", status, uploaded)
	}

	client := mcp.NewGkillClient(mcp.ClientConfig{BaseURL: tsURL, SessionID: sessionID, Locale: "en"})
	server := mcp.NewReadServer(client, nil)
	call := func(method string, params string, result any) {
		t.Helper()
		if params != "" {
			params += ","
		}
		request, err := jsonobj.Unmarshal([]byte(`{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{` + params +
			`"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcp.ModernProtocolVersion + `","io.modelcontextprotocol/clientCapabilities":{}}}}`))
		if err != nil {
			t.Fatal(err)
		}
		response := &struct {
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}{}
		if err := json.Unmarshal([]byte(jsonobj.MarshalString(server.HandlePayload(context.Background(), request, nil))), response); err != nil {
			t.Fatal(err)
		}
		if response.Error != nil {
			t.Fatalf("%s: %s", method, response.Error)
		}
		if err := json.Unmarshal(response.Result, result); err != nil {
			t.Fatal(err)
		}
	}

	type skillEntry struct {
		URI         string         `json:"uri"`
		Frontmatter map[string]any `json:"frontmatter"`
		Resources   []struct {
			URI    string `json:"uri"`
			Digest string `json:"digest"`
			Size   int    `json:"size"`
		} `json:"resources"`
	}
	list := &struct {
		Skills []*skillEntry `json:"skills"`
	}{}
	call("skills/list", "", list)
	if len(list.Skills) != 1 || list.Skills[0].URI != "skill://weekly/SKILL.md" {
		t.Fatalf("skills/list = %+v", list.Skills)
	}
	skill := list.Skills[0]
	got := &struct {
		Skill *skillEntry `json:"skill"`
	}{}
	call("skills/get", `"uri":"skill://weekly/SKILL.md"`, got)
	if !reflect.DeepEqual(got.Skill, skill) {
		t.Errorf("skills/get = %+v\nskills/list = %+v", got.Skill, skill)
	}

	want := map[string]any{"name": "weekly", "description": "  a < b & c  ", "released": "2024-01-01", "metadata": map[string]any{"version": 1.5}}
	if !reflect.DeepEqual(skill.Frontmatter, want) {
		t.Errorf("frontmatter = %#v\nwant %#v", skill.Frontmatter, want)
	}

	if len(skill.Resources) != len(contents) {
		t.Fatalf("resources = %+v", skill.Resources)
	}
	for _, resource := range skill.Resources {
		read := &struct {
			Contents []struct {
				URI  string  `json:"uri"`
				Text *string `json:"text"`
				Blob *string `json:"blob"`
			} `json:"contents"`
		}{}
		call("resources/read", `"uri":"`+resource.URI+`"`, read)
		if len(read.Contents) != 1 || read.Contents[0].URI != resource.URI {
			t.Fatalf("%s: %+v", resource.URI, read)
		}
		var body []byte
		switch {
		case read.Contents[0].Text != nil:
			body = []byte(*read.Contents[0].Text)
		case read.Contents[0].Blob != nil:
			decoded, err := base64.StdEncoding.Strict().DecodeString(*read.Contents[0].Blob)
			if err != nil {
				t.Fatal(err)
			}
			body = decoded
		default:
			t.Fatalf("%s: neither text nor blob", resource.URI)
		}
		if skills.DigestOf(body) != resource.Digest || len(body) != resource.Size {
			t.Errorf("%s: the content does not match the listed digest/size", resource.URI)
		}
		if original := contents[strings.TrimPrefix(resource.URI, "skill://weekly/")]; !bytes.Equal(original, body) {
			t.Errorf("%s: %q, uploaded %q", resource.URI, body, original)
		}
	}
}
