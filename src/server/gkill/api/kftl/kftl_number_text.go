package kftl

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// groupedNumberPattern は、3桁ごとに「,」で区切った数。区切り方が違うもの（1,28 など）は打ち間違いとして通さない。
var groupedNumberPattern = regexp.MustCompile(`^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$`)

// normalizeKFTLNumberText は、数値の行に書かれた文字を、数値として読む形へそろえる。
//
// 日本語入力のまま打った全角の数字（１２８０）と、3桁ごとの区切り（1,000）を受け付ける。
// 数値として正しいかは、このあとの読み取り（strconv / json.Number）が判定する。
// 行ラベルの側の同じ処理は kftl-number-text.ts。
func normalizeKFTLNumberText(text string) string {
	text = strings.TrimSpace(norm.NFKC.String(text))
	text = strings.ReplaceAll(text, "−", "-") // U+2212。日本語入力の「－」の変換候補に出る
	if groupedNumberPattern.MatchString(text) {
		text = strings.ReplaceAll(text, ",", "")
	}
	return text
}

// normalizeKFTLAmountText は金額の行用。数値の形に加えて「480円」「¥480」「-¥480」を受け付ける。
func normalizeKFTLAmountText(text string) string {
	text = strings.TrimSpace(norm.NFKC.String(text))
	text = strings.TrimSpace(strings.TrimSuffix(text, "円"))
	if rest, ok := strings.CutPrefix(text, "¥"); ok {
		text = rest
	} else if len(text) > 0 && strings.HasPrefix(text[1:], "¥") && (text[0] == '-' || text[0] == '+') {
		text = text[:1] + strings.TrimPrefix(text[1:], "¥")
	}
	return normalizeKFTLNumberText(text)
}
