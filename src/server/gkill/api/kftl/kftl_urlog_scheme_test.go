package kftl

import (
	"errors"
	"testing"
)

// メモ帳のブックマーク（ーう）も、javascript: などの URL は入力エラーにして保存しない（ADR-0716）。
// Web・MCP の追加（usecase）とは別の経路なので、ここでエラーにしないと抜け道になる。
func TestKFTLURLogValidateContentRejectsNonHTTPScheme(t *testing.T) {
	rejected := &kftlURLogRequest{url: "javascript:alert(1)", title: "テストブックマーク"}
	var inputErr *KFTLInputError
	if err := rejected.ValidateContent(); !errors.As(err, &inputErr) || inputErr.MessageID != "URLOG_URL_SCHEME_NOT_ALLOWED_MESSAGE" {
		t.Fatalf("javascript: の URL が入力エラーにならない: %v", err)
	}
	for _, url := range []string{"https://example.com", ""} {
		ok := &kftlURLogRequest{url: url, title: "テストブックマーク"}
		if err := ok.ValidateContent(); err != nil {
			t.Errorf("URL %q が拒まれた: %v", url, err)
		}
	}
}
