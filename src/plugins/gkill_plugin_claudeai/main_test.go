package main

import (
	"os"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる。
// CI の LANG=C.UTF-8 では英語になり、デフォルトの言語の出力（デフォルトの config.json の説明など）が変わるため。
func TestMain(m *testing.M) {
	sdk.SetOSLanguageForTesting("ja")
	os.Exit(m.Run())
}
