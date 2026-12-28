package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Manifest は SKILL.md の frontmatter のうち gkill が使う項目。
// ほかの項目（license など Agent Skills の任意項目）は読み飛ばす。全項目が要るときは ParseFrontmatter。
type Manifest struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// splitFrontmatter は SKILL.md の先頭の "---" で挟まれた YAML を切り出す。
func splitFrontmatter(content []byte) ([]byte, error) {
	text := string(bytes.TrimPrefix(content, utf8BOM))
	lines := strings.SplitAfter(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return nil, detailError(ErrInvalidFrontmatter, `SKILL.md must start with a "---" line followed by YAML (name, description) and another "---" line`)
	}
	closing := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r\n") == "---" {
			closing = i
			break
		}
	}
	if closing < 0 {
		return nil, detailError(ErrInvalidFrontmatter, `the closing "---" line of the frontmatter is missing`)
	}
	return []byte(strings.Join(lines[1:closing], "")), nil
}

// ParseFrontmatter は SKILL.md の frontmatter の全項目を、JSON にできる形で返す。
//
// MCP の Skills 拡張に渡す値で、受け取った側は SKILL.md を自分で読んだ結果と比べる。
// gkill の都合で値を変えない（前後の空白も削らない）。日付に見える値は YAML のライブラリが時刻へ
// 変えてしまうので、書かれたとおりの文字列で返す。JSON で表せない値（文字列でないキー・.inf 等）はエラー。
func ParseFrontmatter(content []byte) (map[string]any, error) {
	source, err := splitFrontmatter(content)
	if err != nil {
		return nil, err
	}
	document := &yaml.Node{}
	if err := yaml.Unmarshal(source, document); err != nil {
		return nil, detailError(ErrInvalidFrontmatter, fmt.Sprintf("YAML could not be parsed: %v", err))
	}
	keepScalarsAsWritten(document)
	fields := map[string]any{}
	if err := document.Decode(&fields); err != nil {
		return nil, detailError(ErrInvalidFrontmatter, fmt.Sprintf("YAML could not be parsed: %v", err))
	}
	if hasNonStringKey(fields) {
		return nil, detailError(ErrInvalidFrontmatter, "the frontmatter cannot be represented as JSON: a mapping has a key that is not a string")
	}
	if _, err := json.Marshal(fields); err != nil {
		return nil, detailError(ErrInvalidFrontmatter, fmt.Sprintf("the frontmatter cannot be represented as JSON: %v", err))
	}
	return fields, nil
}

// hasNonStringKey は、文字列でないキーを持つ対応表が中にあるかを返す（YAML のライブラリは、そういう表だけを
// map[any]any で返す）。json.Marshal のエラーに任せると、Go 1.27 からはキーを文字列に変えて通してしまい、
// 書かれたものと違う値を渡すことになる。
func hasNonStringKey(value any) bool {
	switch value := value.(type) {
	case map[any]any:
		return true
	case map[string]any:
		for _, child := range value {
			if hasNonStringKey(child) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(value, hasNonStringKey)
	}
	return false
}

// keepScalarsAsWritten は、JSON に対応する型が無い値（日付・バイナリ）を、書かれたとおりの文字列として読ませる。
// 別名（*alias）の先は元の場所でたどるので、ここでは Content だけを見る。
func keepScalarsAsWritten(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode {
		switch node.ShortTag() {
		case "!!timestamp", "!!binary":
			node.Tag = "!!str"
		}
	}
	for _, child := range node.Content {
		keepScalarsAsWritten(child)
	}
}

// ParseManifest は SKILL.md の先頭の frontmatter（"---" で挟んだ YAML）を読む。
// name と description の両方が必要で、expectedName が空でなければ name と一致しなければならない。
func ParseManifest(content []byte, expectedName string) (*Manifest, error) {
	source, err := splitFrontmatter(content)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{}
	if err := yaml.Unmarshal(source, manifest); err != nil {
		return nil, detailError(ErrInvalidFrontmatter, fmt.Sprintf("YAML could not be parsed: %v", err))
	}
	manifest.Name = strings.TrimSpace(manifest.Name)
	manifest.Description = strings.TrimSpace(manifest.Description)
	if manifest.Name == "" {
		return nil, detailError(ErrInvalidFrontmatter, "name is empty")
	}
	if err := ValidateSkillName(manifest.Name); err != nil {
		return nil, detailError(ErrInvalidFrontmatter, DescribeError(err))
	}
	if expectedName != "" && manifest.Name != expectedName {
		return nil, detailError(ErrInvalidFrontmatter, fmt.Sprintf("name %q does not match the skill directory %q", manifest.Name, expectedName))
	}
	if manifest.Description == "" {
		return nil, detailError(ErrInvalidFrontmatter, "description is empty")
	}
	return manifest, nil
}
