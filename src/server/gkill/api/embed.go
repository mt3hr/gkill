// Package api はHTTP APIの共通基盤。埋め込みフロントエンドの配信、Kyou検索フィルタ、バージョン情報を提供する。
package api

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"mime"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

var (
	//go:embed embed
	EmbedFS embed.FS // htmlファイル郡

	localizers map[string]*i18n.Localizer = map[string]*i18n.Localizer{}
)

func GetLocalizer(localeName string) *i18n.Localizer {
	localizer, exist := localizers[localeName]
	if !exist {
		return localizers["ja"] // nil回避 デフォはja
	}
	return localizer
}

// HasLocalizer は localeName の訳が埋め込まれているかを返す。
// GetLocalizer は無い言語を黙って ja へ落とすので、利用者の言語の候補を順に試すときはこちらで見分ける。
func HasLocalizer(localeName string) bool {
	_, exist := localizers[localeName]
	return exist
}

func init() {
	ctx := context.Background()

	// .webmanifest はGoの既定のMIME表に無いため、http.FileServer が中身を見て
	// text/plain と判定してしまう。PWAのmanifestの正しいMIMEは
	// application/manifest+json (W3C Web App Manifest)。
	// ここで一度登録すれば embed/html を配る全 FileServer に効く。
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		slog.Log(ctx, gkill_log.Error, "error at add extension type", "error", fmt.Sprintf("%q", err))
		panic(err)
	}

	jsonFileNames := []string{}
	locales, err := EmbedFS.ReadDir("embed/i18n/locales")
	if err != nil {
		slog.Log(ctx, gkill_log.Error, "error at read dir", "error", fmt.Sprintf("%q", err))
		panic(err)
	}
	for _, locale := range locales {
		info, err := locale.Info()
		if err != nil {
			slog.Log(ctx, gkill_log.Error, "error at info", "error", fmt.Sprintf("%q", err))
			panic(err)
		}
		jsonFileNames = append(jsonFileNames, info.Name())
	}

	bundle := i18n.NewBundle(language.English)
	for _, jsonFileName := range jsonFileNames {
		base := filepath.Base(jsonFileName)
		fullPath := filepath.ToSlash(filepath.Join("embed/i18n/locales", base))
		localeName := strings.ReplaceAll(jsonFileName, ".json", "")

		jsonFile, err := EmbedFS.ReadFile(fullPath)
		if err != nil {
			slog.Log(ctx, gkill_log.Error, "error at read file", "error", fmt.Sprintf("%q", err))
			panic(err)
		}
		bundle.MustParseMessageFileBytes(jsonFile, base)

		localizers[localeName] = i18n.NewLocalizer(bundle, localeName)
	}
}
