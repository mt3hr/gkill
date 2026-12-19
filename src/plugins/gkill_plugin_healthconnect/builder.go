package main

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// ビルダはプロセス内に1本だけ常駐する goroutine（fitbit と同じ作り）。
// ハンドラは kick を投げて、即座に「今キャッシュにあるもの」を返す。
//
// gkill のハンドラ期限は「数十ミリ秒で返れ」を意味する（IsAlive の期限は5秒で、超えるとプロセスが強制終了される）。
// 書き出し1つは数百 MB あり、展開と読み取りに環境によって数十秒〜数分かかる。同期でやると必ず強制終了される。

const (
	// foldBatchKeys は1回の再集計で処理する (系列, 日) の数。
	foldBatchKeys = 2000

	// builderIdleInterval は何も無くても様子を見に行く間隔。
	builderIdleInterval = 5 * time.Minute
)

// builder はバックグラウンドでキャッシュを作り続ける常駐 goroutine。
type builder struct {
	// kick はバッファ1。ノンブロッキング送信で「作り直して」と伝える。
	kick chan struct{}

	startOnce sync.Once
}

var globalBuilder = &builder{kick: make(chan struct{}, 1)}

// retryErrorsRequested が true なら、次の構築で読めなかった書き出しをもう一度読む。設定の保存で立てる。
var retryErrorsRequested atomic.Bool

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

// ingestSnapshotFn は書き出し1つを読む本体。テストが差し替えて、読んだ回数（2回目の構築で展開し直さないこと）を見る。
var ingestSnapshotFn = ingestSnapshot

// buildCacheFn は runOnce が呼ぶ本体。テストが差し替えて失敗経路（ERROR 行・完了の Info を出さない）を見る。
var buildCacheFn = func(pluginDir string, config pluginConfig) error {
	return globalCache.build(pluginDir, config, retryErrorsRequested.Swap(false))
}

// runOnce はスキャン→取り込み→再集計→不要な行の削除を1周する。
//
// os.Stdout には絶対に書かない。あれはプロトコルのチャネルで、1行でも混ざると JSON ストリームが正しく読めなくなる。
// ログは sdk.LogXxx（stderr + $GKILL_HOME/logs の gkill_log）に出す。
func (b *builder) runOnce(pluginDir string, config pluginConfig) {
	started := time.Now()
	if err := buildCacheFn(pluginDir, config); err != nil {
		sdk.LogError("gkill_plugin_healthconnect: build error: %v", err)
		return
	}
	// 構築完了は節目（ADR-1001 の Info）。ログファイルにだけ残り、stderr の last_error は汚さない。
	sdk.LogInfo("gkill_plugin_healthconnect: build done in %s", time.Since(started).Round(time.Millisecond))
}

// build はキャッシュを最新にする。
//
// 読めなかった書き出しがあれば、ほかの書き出しを全部取り込んで再集計したあとでエラーを返す
// （generate_plugin_cache を exit 1 にして気づけるようにする。キャッシュ自体は使える）。
func (c *cache) build(pluginDir string, config pluginConfig, retryErrors bool) (buildErr error) {
	// 構築どうしだけを1つずつ順に実行する。読み取りは待たせない。
	c.buildMu.Lock()
	defer c.buildMu.Unlock()

	if err := c.openDB(pluginDir); err != nil {
		return err
	}
	// 失敗は設定画面に出す。途中で止まったときは状態も error にする（進捗の表示が「取り込み中」のまま残らないように）
	defer func() {
		if buildErr == nil {
			return
		}
		c.setMeta("build_error", buildErr.Error())
		if c.meta("build_state") != "idle" {
			c.setMeta("build_state", "error")
		}
	}()
	cleanupExtractDirs(pluginDir, time.Now())
	if err := c.resetIfIngestVersionChanged(); err != nil {
		return err
	}
	if err := c.refoldIfRegistryChanged(); err != nil {
		return err
	}

	c.setMeta("build_state", "scanning")
	c.setMeta("build_error", "")

	// ZIP は読み終わるまで開いたままにする必要がある。
	// スキャンの警告は設定の言語の文で返るので、言語と一緒に保存する（設定画面は言語が違えば構築を促す。cache.Stats）。
	// 記録の名前はキャッシュに日本語で入れ、読み出し時に訳す（i18n.go）ので、言語が変わっても作り直さない。
	lang := config.Language
	if lang == "" {
		lang = sdk.OSLanguage()
	}
	sources, scanErr := openSources(lang, config.Patterns)
	defer func() { _ = sources.Close() }()
	c.storeSourceProblems(lang, sources.Problems())

	snapshots := groupSnapshots(sources.Entries())
	allowRemoval := scanErr == nil && (len(snapshots) != 0 || !hasMissingPattern(sources.Problems()))
	if err := c.syncSnapshots(snapshots, retryErrors, allowRemoval); err != nil {
		return err
	}
	if err := c.updateRanks(); err != nil {
		return err
	}
	pending, err := c.pendingSnapshotIDs()
	if err != nil {
		return err
	}
	byID := map[string]snapshotSource{}
	for _, snapshot := range snapshots {
		byID[snapshot.ID] = snapshot
	}

	c.setMeta("build_total_files", strconv.Itoa(len(pending)))
	c.setMeta("build_done_files", "0")
	if len(pending) != 0 {
		c.setMeta("build_state", "ingesting")
	}

	ingestErrors := []error{}
	dir := ownExtractDir(pluginDir)
	for done, id := range pending {
		snapshot, ok := byID[id]
		if !ok || len(snapshot.Entries) == 0 {
			continue
		}
		entry := snapshot.Entries[0]
		result, err := ingestSnapshotFn(entry, dir)
		if err != nil {
			sdk.LogWarn("gkill_plugin_healthconnect: ingest %s: %v", entry.Path, err)
			c.markSnapshotError(id, err)
			ingestErrors = append(ingestErrors, fmt.Errorf("%s: %w", entry.Path, err))
		} else {
			if err := c.storeIngest(id, result); err != nil {
				return err
			}
			// 取り込んだ書き出しから順に見えるようにする（新しい書き出しから読むので、直近の値が先に出る）
			if err := c.updateRanks(); err != nil {
				return err
			}
			if err := c.foldAll(); err != nil {
				return err
			}
		}
		c.setMeta("build_done_files", strconv.Itoa(done+1))
	}

	c.setMeta("build_state", "folding")
	if err := c.foldAll(); err != nil {
		return err
	}
	if err := c.prune(); err != nil {
		return err
	}

	c.setMeta("build_state", "idle")
	c.setMeta("last_scan_unix", strconv.FormatInt(time.Now().Unix(), 10))
	return errors.Join(scanErr, errors.Join(ingestErrors...))
}

// foldAll は再集計の待ちが無くなるまで再集計する。
func (c *cache) foldAll() error {
	for {
		processed, err := c.foldDirty(foldBatchKeys)
		if err != nil {
			return err
		}
		if processed == 0 {
			return nil
		}
	}
}

// hasMissingPattern は何にもマッチしなかった指定があるか。
func hasMissingPattern(problems []sdk.SourceProblem) bool {
	for _, problem := range problems {
		if problem.Kind == sdk.ProblemMissingPattern {
			return true
		}
	}
	return false
}
