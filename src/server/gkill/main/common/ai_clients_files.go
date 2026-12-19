package common

// AI アプリの設定ファイル（JSON の mcpServers・TOML の [mcp_servers.<名前>]）を、gkill の項目だけ足す・消す。
// 利用者が書いたほかの項目・キーの並び・値は変えない。書く前にバックアップを取り、一時ファイルから差し替え、読み直して確かめる。
// documents/adr/1005-installer-registers-gkill-to-ai-clients.md

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// aiClientBackupSuffix は書き換える前のコピーのサフィックス（毎回、書き換える直前の内容で上書きする）。
const aiClientBackupSuffix = ".gkill-backup"

// utf8BOM は先頭の BOM。読むときに取り除き、元にあれば書くときに戻す。
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// aiClientEntry は AI アプリに書く項目1件（stdio の MCP サーバ）。
type aiClientEntry struct {
	Name    string
	Command string
	Args    []string
	// Env は空でなければ書く（デフォルトと違う接続先だけ）
	Env map[string]string
}

// object は設定ファイルに書く形。env は空なら書かない。
func (e aiClientEntry) object() map[string]any {
	args := make([]any, 0, len(e.Args))
	for _, arg := range e.Args {
		args = append(args, arg)
	}
	object := map[string]any{"command": e.Command, "args": args}
	if len(e.Env) != 0 {
		env := map[string]any{}
		for key, value := range e.Env {
			env[key] = value
		}
		object["env"] = env
	}
	return object
}

// aiClientEntryHash は項目の中身のハッシュ値。キーの順と、アプリが足すデフォルト値（"type": "stdio"・空の env）には左右されない。
// gkill が書いたままかどうかは、記録したハッシュ値と今のハッシュ値が一致するかで決める。
// tools（ツールごとの許可）も見ない。ChatGPT・Codex は利用者がツールの使用を許可すると、gkill のブロックの中に
// [mcp_servers.<名前>.tools.<ツール>] approval_mode = "approve" を書き足す。これを書き換えと見ると、
// 一度でも許可した利用者の項目は保守でもアンインストールでも消せなくなる（ブロックごと消せば許可も一緒に消える）
func aiClientEntryHash(object map[string]any) (string, error) {
	normalized := map[string]any{}
	for key, value := range object {
		normalized[key] = value
	}
	if value, ok := normalized["type"].(string); ok && value == "stdio" {
		delete(normalized, "type")
	}
	if env, ok := normalized["env"].(map[string]any); ok && len(env) == 0 {
		delete(normalized, "env")
	}
	if _, ok := normalized["tools"].(map[string]any); ok {
		delete(normalized, "tools")
	}
	encoded, err := json.Marshal(normalized) // map のキーは並べ替えて書かれる
	if err != nil {
		return "", fmt.Errorf("error at encode ai client entry: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// readConfigFile は設定ファイルを読む。無ければ空（exists=false）。先頭の BOM は取り除いて、あったかを返す。
func readConfigFile(path string) (content []byte, hadBOM bool, exists bool, err error) {
	content, err = os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, fmt.Errorf(cli_lang.Text("%s を読めません: %w", "cannot read %s: %w"), path, err)
	}
	if bytes.HasPrefix(content, utf8BOM) {
		return content[len(utf8BOM):], true, true, nil
	}
	return content, false, true, nil
}

// writeConfigFileSafely はバックアップを取り、一時ファイルへ書いてから差し替える。
func writeConfigFileSafely(path string, content []byte, hadBOM bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf(cli_lang.Text("%s を作れません: %w", "cannot create %s: %w"), filepath.Dir(path), err)
	}
	if original, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+aiClientBackupSuffix, original, 0o600); err != nil {
			return fmt.Errorf(cli_lang.Text("%s のバックアップを書けません: %w", "cannot write the backup of %s: %w"), path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(cli_lang.Text("%s を読めません: %w", "cannot read %s: %w"), path, err)
	}
	if hadBOM {
		content = append(append([]byte{}, utf8BOM...), content...)
	}
	temp := path + ".gkill-tmp"
	if err := os.WriteFile(temp, content, 0o600); err != nil {
		return fmt.Errorf(cli_lang.Text("%s を書けません: %w", "cannot write %s: %w"), temp, err)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf(cli_lang.Text("%s を差し替えられません: %w", "cannot replace %s: %w"), path, err)
	}
	return nil
}

// ── JSON（mcpServers）────────────────────────────────────────────────

// orderedJSONObject は JSON のオブジェクトを、キーの並びを保ったまま持つ（値は元の文字列のまま）。
type orderedJSONObject struct {
	Keys   []string
	Values map[string]json.RawMessage
}

func parseOrderedJSONObject(content []byte) (*orderedJSONObject, error) {
	object := &orderedJSONObject{Values: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(content)) == 0 {
		return object, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, errors.New(cli_lang.Text("先頭がオブジェクトではありません", "the top level is not an object"))
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, errors.New(cli_lang.Text("キーが文字列ではありません", "a key is not a string"))
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		if _, dup := object.Values[key]; !dup {
			object.Keys = append(object.Keys, key)
		}
		object.Values[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New(cli_lang.Text("オブジェクトの後ろに余計なものがあります", "there is extra content after the object"))
	}
	return object, nil
}

func (o *orderedJSONObject) set(key string, value json.RawMessage) {
	if _, ok := o.Values[key]; !ok {
		o.Keys = append(o.Keys, key)
	}
	o.Values[key] = value
}

func (o *orderedJSONObject) remove(key string) {
	if _, ok := o.Values[key]; !ok {
		return
	}
	delete(o.Values, key)
	keys := o.Keys[:0]
	for _, k := range o.Keys {
		if k != key {
			keys = append(keys, k)
		}
	}
	o.Keys = keys
}

// compact はキーの並びのまま1行に書く。
func (o *orderedJSONObject) compact() (json.RawMessage, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for index, key := range o.Keys {
		if index > 0 {
			buffer.WriteByte(',')
		}
		encodedKey, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		buffer.Write(encodedKey)
		buffer.WriteByte(':')
		if err := json.Compact(&buffer, o.Values[key]); err != nil {
			return nil, err
		}
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

// indented は2字下げで整形する（空白だけが変わり、キーの並びと値は変わらない）。
func (o *orderedJSONObject) indented() ([]byte, error) {
	compacted, err := o.compact()
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := json.Indent(&buffer, compacted, "", "  "); err != nil {
		return nil, err
	}
	buffer.WriteByte('\n')
	return buffer.Bytes(), nil
}

// jsonMCPServers は設定の mcpServers を取り出す（無ければ空）。
func jsonMCPServers(root *orderedJSONObject) (*orderedJSONObject, error) {
	raw, ok := root.Values["mcpServers"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return &orderedJSONObject{Values: map[string]json.RawMessage{}}, nil
	}
	servers, err := parseOrderedJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf(cli_lang.Text("mcpServers がオブジェクトではありません: %w", "mcpServers is not an object: %w"), err)
	}
	return servers, nil
}

// readJSONEntry は JSON の設定ファイルから mcpServers.<名前> を読む。無ければ nil。
func readJSONEntry(path string, name string) (map[string]any, error) {
	content, _, exists, err := readConfigFile(path)
	if err != nil || !exists {
		return nil, err
	}
	root, err := parseOrderedJSONObject(content)
	if err != nil {
		return nil, fmt.Errorf(cli_lang.Text("%s が JSON として読めません: %w", "%s cannot be read as JSON: %w"), path, err)
	}
	servers, err := jsonMCPServers(root)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	raw, ok := servers.Values[name]
	if !ok {
		return nil, nil
	}
	entry := map[string]any{}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, fmt.Errorf(cli_lang.Text("%s の mcpServers.%s がオブジェクトではありません: %w", "%s: mcpServers.%s is not an object: %w"), path, name, err)
	}
	return entry, nil
}

// writeJSONEntry は mcpServers.<名前> を置く（entry が nil なら消す）。ほかの項目とキーの並びはそのまま。
func writeJSONEntry(path string, name string, entry map[string]any) error {
	content, hadBOM, _, err := readConfigFile(path)
	if err != nil {
		return err
	}
	root, err := parseOrderedJSONObject(content)
	if err != nil {
		return fmt.Errorf(cli_lang.Text("%s が JSON として読めません（書き換えません）: %w", "%s cannot be read as JSON (it is left unchanged): %w"), path, err)
	}
	servers, err := jsonMCPServers(root)
	if err != nil {
		return fmt.Errorf(cli_lang.Text("%s: %w（書き換えません）", "%s: %w (it is left unchanged)"), path, err)
	}
	if entry == nil {
		servers.remove(name)
	} else {
		encoded, err := json.Marshal(entry)
		if err != nil {
			return fmt.Errorf("error at encode mcp entry: %w", err)
		}
		servers.set(name, encoded)
	}
	encodedServers, err := servers.compact()
	if err != nil {
		return err
	}
	root.set("mcpServers", encodedServers)
	output, err := root.indented()
	if err != nil {
		return err
	}
	return writeConfigFileSafely(path, output, hadBOM)
}

// ── TOML（[mcp_servers.<名前>]。ChatGPT デスクトップと Codex）──────────────────

// tomlBlockBegin / tomlBlockEnd は gkill が書いたブロックの始まりと終わりを示す行。消すときはこの間だけを消す。
func tomlBlockBegin(name string) string {
	return "# >>> gkill ai_clients: " + name + " (written by gkill_server ai_clients; edits keep it on uninstall)"
}

func tomlBlockEnd(name string) string { return "# <<< gkill ai_clients: " + name }

// tomlString は TOML の文字列にする。Windows のパスの \ をエスケープせずに済むよう、書ける限りリテラル文字列（'…'）にする。
func tomlString(value string) string {
	literalOK := !strings.ContainsAny(value, "'\r\n")
	for _, r := range value {
		if r < 0x20 && r != '\t' || r == 0x7f {
			literalOK = false
		}
	}
	if literalOK {
		return "'" + value + "'"
	}
	encoded, _ := json.Marshal(value) // JSON の文字列は TOML の基本文字列としても正しい（\uXXXX も読める）
	return string(encoded)
}

// tomlKey は表の名前・キーの1階層を書く（引用符なしのキーにできなければ引用符で囲む）。
func tomlKey(key string) string {
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return tomlString(key)
		}
	}
	if key == "" {
		return "''"
	}
	return key
}

// tomlBlock は gkill の項目を、始まりと終わりを示す行で囲んだブロックにする。
func tomlBlock(entry aiClientEntry) string {
	var builder strings.Builder
	builder.WriteString(tomlBlockBegin(entry.Name) + "\n")
	builder.WriteString("[mcp_servers." + tomlKey(entry.Name) + "]\n")
	builder.WriteString("command = " + tomlString(entry.Command) + "\n")
	args := make([]string, 0, len(entry.Args))
	for _, arg := range entry.Args {
		args = append(args, tomlString(arg))
	}
	builder.WriteString("args = [" + strings.Join(args, ", ") + "]\n")
	if len(entry.Env) != 0 {
		builder.WriteString("\n[mcp_servers." + tomlKey(entry.Name) + ".env]\n")
		for _, key := range sortedKeys(entry.Env) {
			builder.WriteString(tomlKey(key) + " = " + tomlString(entry.Env[key]) + "\n")
		}
	}
	builder.WriteString(tomlBlockEnd(entry.Name) + "\n")
	return builder.String()
}

// splitTOMLBlock は gkill のブロックを取り除いた残りと、ブロックがあったかを返す。始まりの行しか無ければ正しい形ではないので止める。
func splitTOMLBlock(content string, name string) (rest string, found bool, err error) {
	begin, end := tomlBlockBegin(name), tomlBlockEnd(name)
	lines := strings.SplitAfter(content, "\n")
	kept := make([]string, 0, len(lines))
	inside := false
	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r\n")
		switch {
		case !inside && trimmed == begin:
			inside, found = true, true
		case inside && trimmed == end:
			inside = false
		case !inside:
			kept = append(kept, line)
		}
	}
	if inside {
		return "", false, fmt.Errorf(cli_lang.Text("gkill の設定ブロックの終わりを示す行（%s）がありません（書き換えません）", "the end marker of the gkill block (%s) is missing (it is left unchanged)"), end)
	}
	return strings.Join(kept, ""), found, nil
}

// parseTOMLEntry は TOML 全体を解析し、[mcp_servers.<名前>] を返す（無ければ nil）。
func parseTOMLEntry(content string, name string) (map[string]any, error) {
	document := map[string]any{}
	if err := toml.Unmarshal([]byte(content), &document); err != nil {
		return nil, err
	}
	servers, ok := document["mcp_servers"].(map[string]any)
	if !ok {
		return nil, nil
	}
	entry, ok := servers[name].(map[string]any)
	if !ok {
		return nil, nil
	}
	return entry, nil
}

// readTOMLEntry は設定ファイルの [mcp_servers.<名前>] と、それが gkill のブロックの中にあるかを返す。
func readTOMLEntry(path string, name string) (entry map[string]any, inBlock bool, err error) {
	content, _, exists, err := readConfigFile(path)
	if err != nil || !exists {
		return nil, false, err
	}
	entry, err = parseTOMLEntry(string(content), name)
	if err != nil {
		return nil, false, fmt.Errorf(cli_lang.Text("%s が TOML として読めません: %w", "%s cannot be read as TOML: %w"), path, err)
	}
	if entry == nil {
		return nil, false, nil
	}
	rest, found, err := splitTOMLBlock(string(content), name)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	if !found {
		return entry, false, nil
	}
	// ブロックを取り除いても同じ名前の項目が残るなら、ブロックの外にもう1つある（ブロックの中の項目とは見なさない）
	outside, err := parseTOMLEntry(rest, name)
	if err != nil {
		return entry, false, nil
	}
	return entry, outside == nil, nil
}

// writeTOMLEntry は gkill のブロックを取り除き、entry があれば末尾に足す。書く前に全体を解析し、TOML として読めなくなるなら書かない。
func writeTOMLEntry(path string, entry *aiClientEntry, name string) error {
	content, hadBOM, _, err := readConfigFile(path)
	if err != nil {
		return err
	}
	rest, _, err := splitTOMLBlock(string(content), name)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	output := rest
	if entry != nil {
		if output != "" && !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
		if strings.TrimSpace(output) != "" {
			output += "\n"
		}
		output += tomlBlock(*entry)
	} else {
		output = strings.TrimRight(output, "\r\n")
		if output != "" {
			output += "\n"
		}
	}
	document := map[string]any{}
	if err := toml.Unmarshal([]byte(output), &document); err != nil {
		return fmt.Errorf(cli_lang.Text("%s に gkill の設定項目を追加すると TOML として読めなくなるため書きません: %w", "%s would not be readable as TOML after adding the gkill entry, so it is not written: %w"), path, err)
	}
	return writeConfigFileSafely(path, []byte(output), hadBOM)
}

func sortedKeys(m map[string]string) []string {
	return slices.Sorted(maps.Keys(m))
}
