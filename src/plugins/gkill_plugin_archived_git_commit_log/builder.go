package main

// 同期・単一tx構築を書かない理由（進捗ゼロループ）と却下案:
// documents/adr/0305-plugin-background-builder-wal.md

import (
	"context"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// ビルダはプロセス内に1本だけ常駐する goroutine。
// ハンドラは kick を投げて、即座に「今キャッシュにあるもの」を返す。
//
// gkillのハンドラ期限は「30秒以内なら良い」ではなく「数十ミリ秒で返れ」を意味する。
//   - IsAlive の期限は5秒で、超えるとプロセスが強制終了される
//   - 一覧は find_kyous 1回のあとに行数ぶんの呼び出しが1本のスロットに並ぶ
//
// 実データ（数十 zip・数千コミット）の初回構築は go-git の行数集計を含めて約 1 分かかり、
// 同期でやると必ず強制終了される。codex / fitbit と同じ常駐ビルダにする。

// builderIdleInterval は何も無くても様子を見に行く間隔。
// アーカイブの中身はふつう変わらないので、2回目以降はハッシュ値の比較だけで終わる。
const builderIdleInterval = 5 * time.Minute

type builder struct {
	// kick はバッファ1。ノンブロッキング送信で「作り直して」と伝える。
	kick      chan struct{}
	startOnce sync.Once
}

var globalBuilder = &builder{kick: make(chan struct{}, 1)}

// EnsureStarted はビルダを起動する。何度呼んでも1本しか起きない。
func (b *builder) EnsureStarted(pluginDir string, configOf func() pluginConfig) {
	b.startOnce.Do(func() {
		go b.loop(pluginDir, configOf)
	})
}

// Kick は作り直しを促す。待たない。
func (b *builder) Kick() {
	select {
	case b.kick <- struct{}{}:
	default:
	}
}

func (b *builder) loop(pluginDir string, configOf func() pluginConfig) {
	ticker := time.NewTicker(builderIdleInterval)
	defer ticker.Stop()

	// 起動直後に1回走らせる
	b.runOnce(pluginDir, configOf())

	for {
		select {
		case <-b.kick:
		case <-ticker.C:
		}
		b.runOnce(pluginDir, configOf())
	}
}

// runOnce はスキャン→取り込みを1周する。
//
// os.Stdout には絶対に書かない。あれはプロトコルのチャネルで、
// 1行でも混ざるとJSONストリームが正しく読めなくなる。ログは sdk.LogXxx（stderr + $GKILL_HOME/logs の gkill_log）に出す。
func (b *builder) runOnce(pluginDir string, config pluginConfig) {
	_ = buildOnce(context.Background(), pluginDir, config)
}

// buildOnce はスキャン→取り込みを1周し、失敗を cache_meta に残してから返す。
// 常駐ビルダ（runOnce）と単独モード（Handler.BuildCache。gkill_server generate_plugin_cache）の
// 両方がここを通るので、どちらで失敗しても設定画面の build_state は同じ見え方になる。
// buildCacheFn は buildOnce が呼ぶ本体。テストが差し替えて失敗経路（cache_meta への記録と ERROR 行）を見る。
var buildCacheFn = func(ctx context.Context, pluginDir string, config pluginConfig) error {
	return globalCache.build(ctx, pluginDir, config)
}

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

// startBuilder はハンドラの先頭から呼ぶ。起動していなければ起動し、
// 起動済みなら作り直しを促すだけで、待たずに戻る。
func startBuilder(pluginDir string, configOf func() pluginConfig) {
	globalBuilder.EnsureStarted(pluginDir, configOf)
	globalBuilder.Kick()
}
