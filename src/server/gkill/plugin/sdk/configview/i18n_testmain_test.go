package configview

import (
	"os"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定する。デフォルトの言語の出力（日本語）を見るテストが、
// CI（LANG=C.UTF-8 → 英語）と手元とで結果を変えないため。
func TestMain(m *testing.M) {
	sdk.SetOSLanguageForTesting("ja")
	os.Exit(m.Run())
}
