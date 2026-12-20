package semantic_search

import (
	"errors"
	"sync/atomic"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// ErrDisabled は、意味検索を使わない設定になっていることを表す。
var ErrDisabled = errors.New("semantic search is disabled")

// disabledByConfig はサーバ設定の「意味検索を使わない」。設定を読み直すたびに SetDisabledByConfig で入れる。
var disabledByConfig atomic.Bool

// SetDisabledByConfig は、サーバ設定の「意味検索を使わない」を反映する。
// 使わなくなったときは、持っていたモデルとベクトルを手放す。作ったデータ（ファイル）は消さない。
func SetDisabledByConfig(isDisabled bool) {
	disabledByConfig.Store(isDisabled)
	if !IsEnabled() {
		ReleaseMemory()
	}
}

// IsEnabled は、意味検索を使う設定かを返す。モデルが置いてあるかは見ない（IsAvailable）。
// 起動オプション --disable_semantic は、サーバ設定より優先する。
//
// 検索・データの作成・画面へ「使える」と伝える所は、全部これ（または IsAvailable・ModelVersion）を通すこと。
func IsEnabled() bool {
	return !gkill_options.DisableSemantic && !disabledByConfig.Load()
}
