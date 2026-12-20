// Package kyou_cursor は、検索結果のページ送り（/api/get_kyous_mcp の cursor）の文字列の形。
//
// 作るのは gkill 本体と MCP の両方（MCP は、プラグインの本文を足してページがあふれたときに切り直す）で、
// MCP は本体の api を import できないので、どちらからも使えるここに1つだけ置く。
//
// 並び順がデフォルト（関連日時の新しい順）のときは今までの `{関連日時}::{ID}`、それ以外は並び順と条件まで入れた Cursor を使う。
// 経緯と却下案: documents/adr/0121-kyou-sort-type-in-find-query.md
package kyou_cursor

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Prefix は Cursor の先頭に付く文字列。デフォルトの並び順のカーソルは日時（数字）で始まるので、混ざらない。
const Prefix = "sort1."

// Cursor は、デフォルト以外の並び順で「どこまで返したか」。並び順を決める値を全部持つので、
// ページの間に記録が増減しても、続きの位置が決まる。
type Cursor struct {
	SortType string `json:"s"`
	// Conditions は意味検索の条件の見分け（ConditionsOf）。意味検索でなければ空
	Conditions string `json:"c,omitempty"`
	// Time は作成日時順・更新日時順・関連日時の古い順のときの値
	Time time.Time `json:"t"`
	// Score は近い順のときの値
	Score       float64   `json:"n"`
	RelatedTime time.Time `json:"r"`
	ID          string    `json:"i"`
	DataType    string    `json:"d"`
}

// Encode は cursor に載せる文字列を返す。
func (c Cursor) Encode() string {
	b, err := json.Marshal(c)
	if err != nil {
		// 西暦9999年より後の日時だけが JSON にできない。使えないカーソルを返すより、次のページで断られるほうがよい
		return Prefix
	}
	return Prefix + base64.RawURLEncoding.EncodeToString(b)
}

// IsSortCursor は、デフォルト以外の並び順で作られたカーソルかを返す（中身が正しいかは Parse で見る）。
func IsSortCursor(cursor string) bool {
	return strings.HasPrefix(cursor, Prefix)
}

// Parse は Encode の逆。
func Parse(cursor string) (Cursor, error) {
	c := Cursor{}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, Prefix))
	if err != nil {
		return c, fmt.Errorf("error at decode cursor: %w", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("error at parse cursor: %w", err)
	}
	return c, nil
}

// SemanticConditions は、変わると「残る記録」や近さが変わる、意味検索の条件。
type SemanticConditions struct {
	Text       string
	Model      string
	MinScore   float64
	TopK       int
	MaxPerText int
	// Others は、足した順に並べたほかの条件（対象・画像のモデルとしきい値・多様性・似た記録の起点）。どれも使っていなければ空
	Others []string
}

// ConditionsOf は条件から作るハッシュ値を返す。ページの途中で条件が変わったことに気付くためのもので、条件そのものは読み出せない。
func ConditionsOf(conditions SemanticConditions) string {
	b := fmt.Appendf(nil, "%q %q %v %d %d", conditions.Text, conditions.Model, conditions.MinScore, conditions.TopK, conditions.MaxPerText)
	if len(conditions.Others) != 0 {
		b = fmt.Appendf(b, " %q", conditions.Others)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}
