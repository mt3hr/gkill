package main

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// globalBuilder は取り込みを裏で1本だけ動かす。ハンドラは待たずに、今キャッシュにあるものを返す（理由は sdk.BackgroundBuilder）。
// 百MBを超えるログの初回の取り込みは数十秒かかる。
var globalBuilder = sdk.NewBackgroundBuilder()

// buildCacheFn は buildOnce が呼ぶ本体。テストが差し替えて失敗経路（cache_meta への記録と ERROR 行）を見る。
//
// config の Patterns を毎回展開し、取り込み元のログを保管してから（ADR-0324）、Language で記録の値（注記の文言）を作る。
var buildCacheFn = func(pluginDir string, config pluginConfig) error {
	src := globalCache.prepareSources(pluginDir, expandSourcePatterns(config.Patterns), config.ArchiveSources)
	return globalCache.build(pluginDir, src, config.Language)
}

// buildOnce はスキャン→取り込み→再集計を1周し、失敗を cache_meta に残してから返す。
// 裏の取り込み（startBuilder）と単独モード（Handler.BuildCache。gkill_server generate_plugin_cache）の
// 両方がここを通るので、どちらで失敗しても設定画面の build_state は同じ見え方になる。
//
// os.Stdout には絶対に書かない。あれはプロトコルのチャネルで、1行でも混ざると JSON ストリームが正しく読めなくなる。
// ログは sdk.LogXxx（stderr + $GKILL_HOME/logs の gkill_log）に出す。
func buildOnce(pluginDir string, config pluginConfig) error {
	started := time.Now()
	if err := buildCacheFn(pluginDir, config); err != nil {
		globalCache.setMeta("build_state", "error")
		globalCache.setMeta("build_error", err.Error())
		sdk.LogError("%s: build error: %v", appName, err)
		return err
	}
	// 構築完了は節目（ADR-1001 の Info）。ログファイルにだけ残り、stderr の last_error は汚さない。
	sdk.LogInfo("%s: build done in %s", appName, time.Since(started).Round(time.Millisecond))
	return nil
}

// startBuilder はハンドラの先頭から呼ぶ。起動していなければ起動し、起動済みなら元データを見に行くように頼む。待たない。
func startBuilder(pluginDir string, configOf func() pluginConfig) {
	globalBuilder.EnsureStarted(func() { _ = buildOnce(pluginDir, configOf()) })
	globalBuilder.Kick()
}
