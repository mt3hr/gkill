package mcp

// 編集前に読む: .claude/skills/gkill-mcp/SKILL.md
//
// 利用者のスキルを MCP の Skills 拡張（io.modelcontextprotocol/skills、SEP-2640）で配る。
// 対応クライアントでは、AI がツールを呼ばなくても gkill のスキルがアプリのスキルとして並ぶ。
// 未対応のクライアントには、今までどおり gkill_get_skill_list / gkill_get_skill が渡す（skill_handlers.go）。
//
// 受け取った側は、届いたファイルを digest・size と、SKILL.md の frontmatter を一覧の値と比べ、
// 1つでも違えば読み込まない。**値はどれも gkill_server が保存中のファイルから作ったものをそのままコピーする**
// （ここで整形・補完・省略をしない。ADR-0640）。

import (
	"context"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// skillsExtensionID は Skills 拡張の識別子。
const skillsExtensionID = "io.modelcontextprotocol/skills"

const skillURIScheme = "skill://"

// 仕様が決めたスキル1つの上限。超えるものはどのクライアントも読み込むとは限らないので配らない。
const (
	maxSkillResources  = 512
	maxSkillTotalBytes = 16 * 1024 * 1024
)

// gkill が「そのスキル（ファイル）は無い・名前やパスが規則に合わない」で返すエラーコード。
var skillNotServedErrorCodes = NewStringSet(
	"ERR000430", // SkillNotFoundError
	"ERR000431", // SkillFileNotFoundError
	"ERR000432", // InvalidSkillNameError
	"ERR000433", // InvalidSkillFilePathError
)

// skillTextMimeTypes はテキストの拡張子から mimeType を決める表（バイナリは skillMimeType）。
// OS の登録内容を読むと端末ごとに変わるので、固定の表で決める。載っていないテキストは text/plain。
var skillTextMimeTypes = map[string]string{
	".md":   "text/markdown",
	".json": "application/json",
	".yaml": "application/yaml",
	".yml":  "application/yaml",
	".csv":  "text/csv",
	".html": "text/html",
	".css":  "text/css",
	".js":   "text/javascript",
	".mjs":  "text/javascript",
	".py":   "text/x-python",
	".svg":  "image/svg+xml",
}

func skillResourceMimeType(path string, isText bool) string {
	if !isText {
		return skillMimeType(path)
	}
	lower := strings.ToLower(path)
	if dot := strings.LastIndexByte(lower, '.'); dot >= 0 {
		if mimeType, ok := skillTextMimeTypes[lower[dot:]]; ok {
			return mimeType
		}
	}
	return "text/plain"
}

// skillURI はスキルのファイルの URI。名前とパスは gkill_server の規則で URI に使える文字だけになっている。
func skillURI(name string, path string) string {
	return skillURIScheme + name + "/" + path
}

// parseSkillURI は skill://<名前>/<パス> を分ける。
func parseSkillURI(uri string) (name string, path string, ok bool) {
	rest, hasScheme := strings.CutPrefix(uri, skillURIScheme)
	if !hasScheme {
		return "", "", false
	}
	name, path, ok = strings.Cut(rest, "/")
	return name, path, ok && name != "" && path != ""
}

// servedSkill は配ることにしたスキル1つ。entry は skills/* が返す形、files は resources/list 用。
type servedSkill struct {
	entry *jsonobj.Object
	files []any
}

// buildServedSkill は gkill の SkillInfo / SkillDetail（include_manifest つき）を配る形にする。
// 配らないものは理由を返す。
func buildServedSkill(skill *jsonobj.Object) (*servedSkill, string) {
	name, _ := skill.String("name")
	if reason, _ := skill.String("invalid_reason"); reason != "" {
		return nil, reason
	}
	frontmatter, _ := skill.Object("frontmatter")
	if frontmatter == nil {
		return nil, "the frontmatter cannot be represented as JSON (or gkill_server is older than this MCP server)"
	}
	if declared, _ := frontmatter.String("name"); declared != name {
		return nil, "the frontmatter name differs from the skill name"
	}
	description, isString := frontmatter.String("description")
	if !isString || description == "" {
		return nil, "the frontmatter description is not a string"
	}
	files := arrayOrEmpty(skill.Value("files"))
	if len(files) > maxSkillResources {
		return nil, "more than " + itoa(maxSkillResources) + " files"
	}

	served := &servedSkill{}
	resources := []any{}
	var total int64
	for _, item := range files {
		file, ok := item.(*jsonobj.Object)
		if !ok || file == nil {
			return nil, "gkill returned a malformed file entry"
		}
		path, _ := file.String("path")
		digest, _ := file.String("digest")
		size, hasSize := file.Int("size")
		if path == "" || digest == "" || !hasSize {
			return nil, "gkill returned a file without path, digest or size"
		}
		total += size
		uri := skillURI(name, path)
		resources = append(resources, jsonobj.Obj("uri", uri, "digest", digest, "size", size))
		listed := jsonobj.Obj(
			"uri", uri,
			"name", name+"/"+path,
			"mimeType", skillResourceMimeType(path, jsTruthy(file.Value("is_text"))),
			"size", size,
		)
		if path == skillManifestPath {
			listed.Set("name", name).Set("description", description)
		}
		served.files = append(served.files, listed)
	}
	if total > maxSkillTotalBytes {
		return nil, "larger than " + itoa(maxSkillTotalBytes) + " bytes in total"
	}
	served.entry = jsonobj.Obj(
		"uri", skillURI(name, skillManifestPath),
		"frontmatter", frontmatter,
		"resources", resources,
	)
	return served, ""
}

// handleSkillMethod は skills/* と resources/list・read を処理し、アクセスログへ1行残す。
func (s *Server) handleSkillMethod(goCtx context.Context, method string, params *jsonobj.Object, rc *RequestContext) (*jsonobj.Object, *protocolError) {
	start := timeNow()
	call := &CallContext{Ctx: goCtx, Client: s.Client, SID: rc.SessionID, Log: s.Log, Server: s}
	result, err := s.dispatchSkillMethod(call, method, params)
	kv := []any{
		"method", method,
		"user_id", nullIfEmpty(rc.UserID),
		"remote_addr", nullIfEmpty(rc.RemoteAddr),
		"duration", durationString(start),
	}
	if uri, ok := params.String("uri"); ok {
		kv = append(kv, "uri", uri)
	}
	if err == nil {
		s.Log.Access("skill_request", kv...)
		return cacheable(result, ttlMsSkills), nil
	}
	kv = append(kv, "error", err.Error())
	if protocolErr, ok := err.(*protocolError); ok {
		s.Log.Warn("skill_request_error", kv...)
		return nil, protocolErr
	}
	s.Log.Error("skill_request_error", kv...)
	return nil, &protocolError{Status: 200, Code: codeInternalError, Message: err.Error()}
}

func (s *Server) dispatchSkillMethod(call *CallContext, method string, params *jsonobj.Object) (*jsonobj.Object, error) {
	switch method {
	case "skills/list", "resources/list":
		if protocolErr := rejectUnknownCursor(params); protocolErr != nil {
			return nil, protocolErr
		}
		served, err := listServedSkills(call)
		if err != nil {
			return nil, err
		}
		items := []any{}
		for _, skill := range served {
			if method == "skills/list" {
				items = append(items, skill.entry)
			} else {
				items = append(items, skill.files...)
			}
		}
		if method == "skills/list" {
			return jsonobj.Obj("skills", items), nil
		}
		return jsonobj.Obj("resources", items), nil
	}

	uri, isString := params.String("uri")
	if !isString || uri == "" {
		return nil, invalidParams("Invalid params: uri must be a non-empty string", nil)
	}
	if method == "skills/get" {
		return getServedSkill(call, uri)
	}
	return readSkillResource(call, uri)
}

// listServedSkills は配るスキルの一覧。1回の通信で全スキルのファイル一覧まで受け取る。
func listServedSkills(call *CallContext) ([]*servedSkill, error) {
	response, err := call.callApi("/api/get_skill_list", jsonobj.Obj("include_manifest", true))
	if err != nil {
		return nil, err
	}
	served := []*servedSkill{}
	for _, item := range arrayOrEmpty(response.Value("skills")) {
		skill, ok := item.(*jsonobj.Object)
		if !ok || skill == nil {
			continue
		}
		built, reason := buildServedSkill(skill)
		if built == nil {
			// 何も言わずに除外すると「アップロードしたのに並ばない」の原因が分からない
			call.Log.Warn("skill_not_served", "skill", skill.Value("name"), "reason", reason)
			continue
		}
		served = append(served, built)
	}
	return served, nil
}

func notServed(uri string, reason string) *protocolError {
	message := "Not served by this server: " + uri
	if reason != "" {
		message += " (" + reason + ")"
	}
	return invalidParams(message, jsonobj.Obj("uri", uri))
}

// skillAPIError は gkill の「無い・名前が規則に合わない」を -32602 に変換する。ほかはそのまま（内部エラーになる）。
func skillAPIError(err error, uri string) error {
	apiErr, ok := AsGkillApiError(err)
	if !ok || apiErr.Detail == nil {
		return err
	}
	for _, item := range arrayOrEmpty(apiErr.Detail.Value("errors")) {
		entry, isObject := item.(*jsonobj.Object)
		if !isObject || entry == nil {
			continue
		}
		if code, _ := entry.String("error_code"); skillNotServedErrorCodes.Has(code) {
			return notServed(uri, "")
		}
	}
	return err
}

func getServedSkill(call *CallContext, uri string) (*jsonobj.Object, error) {
	name, path, ok := parseSkillURI(uri)
	if !ok || path != skillManifestPath {
		return nil, notServed(uri, "expected skill://<name>/"+skillManifestPath)
	}
	response, err := call.callApi("/api/get_skill", jsonobj.Obj("name", name, "include_manifest", true))
	if err != nil {
		return nil, skillAPIError(err, uri)
	}
	skill, _ := response.Object("skill")
	if skill == nil {
		return nil, Errorf("gkill returned no skill for %s.", name)
	}
	served, reason := buildServedSkill(skill)
	if served == nil {
		return nil, notServed(uri, reason)
	}
	return jsonobj.Obj("skill", served.entry), nil
}

func readSkillResource(call *CallContext, uri string) (*jsonobj.Object, error) {
	name, path, ok := parseSkillURI(uri)
	if !ok {
		return nil, notServed(uri, "expected skill://<name>/<path>")
	}
	// 上限はスキル1つの総量と同じ値にする。デフォルトの max_file_bytes だと、一覧に載るのに読めないファイルが出る。
	response, err := call.callApi("/api/get_skill", jsonobj.Obj("name", name, "path", path, "max_bytes", maxSkillTotalBytes))
	if err != nil {
		return nil, skillAPIError(err, uri)
	}
	file, _ := response.Object("file")
	if file == nil {
		return nil, Errorf("gkill returned no file for %s/%s.", name, path)
	}
	if jsTruthy(file.Value("content_omitted")) {
		return nil, notServed(uri, "larger than "+itoa(maxSkillTotalBytes)+" bytes")
	}
	isText := jsTruthy(file.Value("is_text"))
	content := jsonobj.Obj("uri", uri, "mimeType", skillResourceMimeType(path, isText))
	if isText {
		content.Set("text", nullish(file.Value("content"), ""))
	} else {
		content.Set("blob", nullish(file.Value("content_base64"), ""))
	}
	return jsonobj.Obj("contents", jsonobj.Arr(content)), nil
}
