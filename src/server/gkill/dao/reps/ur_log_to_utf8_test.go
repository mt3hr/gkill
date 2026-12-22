package reps

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

// ブックマークの題名取得で、UTF-8 でないページを読んだときの変換。
// 変換の部品を保守の止まった mahonia から x/text へ替えたので、日本のページで多い文字コードが今までどおり読めることを確かめる。
// ISO-2022-JP は7ビットの文字だけで UTF-8 としても正しいので、toUTF8 はそのまま返す（替える前から同じ）。
func TestToUTF8DecodesJapaneseLegacyEncodings(t *testing.T) {
	// 文字コードの判定は本文の長さで当たりやすさが変わるので、ページらしい長さの本文にする（テスト用の合成文）
	text := "<html><head><title>日本語のページの題名です</title></head><body>" +
		strings.Repeat("これは文字コードを確かめるための本文です。ひらがなとカタカナと漢字を含みます。", 20) +
		"</body></html>"
	cases := []struct {
		name    string
		encoder interface{ String(string) (string, error) }
	}{
		{"Shift_JIS", japanese.ShiftJIS.NewEncoder()},
		{"EUC-JP", japanese.EUCJP.NewEncoder()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			encoded, err := c.encoder.String(text)
			if err != nil {
				t.Fatal(err)
			}
			got, err := toUTF8([]byte(encoded))
			if err != nil {
				t.Fatalf("変換に失敗: %v", err)
			}
			if string(got) != text {
				t.Fatalf("元の文に戻らない: %.80q", string(got))
			}
		})
	}
}

func TestToUTF8KeepsValidUTF8(t *testing.T) {
	text := "<title>そのままの題名</title>"
	got, err := toUTF8([]byte(text))
	if err != nil || string(got) != text {
		t.Fatalf("got %q, %v", got, err)
	}
}
