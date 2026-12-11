package main

import (
	"embed"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 訳は locales/<言語>.json（gkill 本体の src/locales と同じ形）。7言語そろっていることは i18n_test.go が見る。
//
//go:embed locales/*.json
var localeFiles embed.FS

var catalog = sdk.MustLoadCatalog(localeFiles, "locales")

// tr は key の訳を lang で返す。params は名前と値の組で、{name} に差し込む。
func tr(lang, key string, params ...any) string {
	return catalog.T(lang, key, params...)
}
