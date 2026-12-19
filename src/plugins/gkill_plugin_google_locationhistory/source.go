package main

import (
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// defaultSourcePattern は設定が空のときに使うデフォルトのデータソース。
const defaultSourcePattern = "~/Kyou/GoogleTakeout_*"

// parseSourcePatterns は設定値をパターンのリストにする。
// 展開の実体はSDKにある（fitbitプラグインと共通）。
func parseSourcePatterns(value any) []string {
	return sdk.ParseSourcePatterns(value, defaultSourcePattern)
}

// openSources は取り込み元のZIPを開き、位置情報でありうるエントリだけを列挙する。
//
// ZIPしか読まない。展開済みのフォルダは対象外。
//
// 形式の判定はここではしない（中身を読む必要があるため）。
// ここでやるのは拡張子による事前の絞り込みだけで、実際の判定は detectFormat が行う。
// Takeout のルートを指定すれば、その下の タイムライン/ や
// Google Health/Physical Activity_GoogleData/ を再帰スキャンで自然に見つけられる。
//
// lang はスキャンの警告（SourceProblem.Message）の言語。
//
// 返した *sdk.SourceSet は必ず Close すること。
func openSources(lang string, patterns []string) (*sdk.SourceSet, error) {
	return sdk.OpenSources(lang, patterns, func(entryName string) bool {
		lowerName := strings.ToLower(pathBase(entryName))
		if strings.HasSuffix(lowerName, ".json") {
			return true
		}
		// CSVはワークアウトのトラックだけ。Takeoutには無関係なCSVが千本余りある
		return strings.HasSuffix(lowerName, ".csv") && strings.HasPrefix(lowerName, "gps_location")
	})
}

// pathBase はZIP内のパス（区切りは常に "/"）からベース名を取り出す。
func pathBase(entryName string) string {
	if index := strings.LastIndexByte(entryName, '/'); index >= 0 {
		return entryName[index+1:]
	}
	return entryName
}

// scannedFileOf は取り込み元のエントリを差分判定用の形に変換する。
// 形式は呼び出し側が入れる。
func scannedFileOf(entry sdk.SourceEntry, formatID string) scannedFile {
	return scannedFile{
		Path:      entry.Path,
		MtimeUnix: entry.MtimeUnix,
		Size:      entry.Size,
		CRC32:     entry.CRC32,
		Format:    formatID,
	}
}
