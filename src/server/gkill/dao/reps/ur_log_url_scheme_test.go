package reps

import "testing"

// TestIsAllowedURLogURL は、ブックマークの URL として保存してよいかの判定を固定する。
// 画面はこの URL をリンクにして開くので、javascript: / data: などが通ると、押した利用者のセッションで
// スクリプトが動く。ブラウザは先頭の空白・制御文字やスキームの中のタブを取り除いて解釈するので、
// その形も通さないこと。
func TestIsAllowedURLogURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"   ", true},
		{"https://example.com/page", true},
		{"http://example.com", true},
		{"HTTPS://EXAMPLE.COM", true},
		{" https://example.com ", true},
		{"example.com/page", true},
		{"javascript:alert(1)", false},
		{"JavaScript:alert(1)", false},
		{" javascript:alert(1)", false},
		{"java\tscript:alert(1)", false},
		{"\x01javascript:alert(1)", false},
		{"data:text/html,<script>alert(1)</script>", false},
		{"vbscript:msgbox(1)", false},
		{"file:///etc/passwd", false},
		{"ftp://example.com/file", false},
	}
	for _, c := range cases {
		if got := IsAllowedURLogURL(c.url); got != c.want {
			t.Errorf("IsAllowedURLogURL(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}
