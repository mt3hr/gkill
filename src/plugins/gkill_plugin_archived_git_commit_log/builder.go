package main

// 同期・単一tx構築を書かない理由（進捗ゼロループ）と却下案:
// documents/adr/0305-plugin-background-builder-wal.md

import (
	"context"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// globalBuilder は取り込みを裏で1本だけ動かす。ハンドラは待たずに、今キャッシュにあるものを返す（理由は sdk.BackgroundBuilder）。
// 初回は go-git で行数を数えるので1分ほどかかる。中身が変わらなければ、2回目からはハッシュ値の比較だけで終わる。
var globalBuilder = sdk.NewBackgroundBuilder()

// buildCacheFn は buildOnce が呼ぶ本体。テストが差し替えて失敗経路（cache_meta への記録と ERROR 行）を見る。
var buildCacheFn = func(ctx context.Context, pluginDir string, config pluginConfig) error {
	return globalCache.build(ctx, pluginDir, config)
}

// buildOnce はスキャン→取り込みを1周し、失敗を cache_meta に残してから返す。
// 裏の取り込み（startBuilder）と単独モード（Handler.BuildCache。gkill_server generate_plugin_cache）の
// 両方がここを通るので、どちらで失敗しても設定画面の build_state は同じ見え方になる。
//
// os.Stdout には絶対に書かない。あれはプロトコルのチャネルで、1行でも混ざると JSON ストリームが正しく読めなくなる。
// ログは sdk.LogXxx（stderr + $GKILL_HOME/logs の gkill_log）に出す。
func buildOnce(ctx context.Context, pluginDir string, config pluginConfig) error {
	started := time.Now()
	if err := buildCacheFn(ctx, pluginDir, config); err != nil {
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
	globalBuilder.EnsureStarted(func() { _ = buildOnce(context.Background(), pluginDir, configOf()) })
	globalBuilder.Kick()
}
