package sdk

import (
	"sync"
	"time"
)

// 裏で1本だけ動かす理由と却下案は ADR-0305、間隔を空ける理由は ADR-0330。

const (
	// builderRescanInterval は、1周が終わってから、Kick で頼まれた次の1周を始めるまでに空ける時間。
	builderRescanInterval = 10 * time.Second

	// builderIdleInterval は、Kick が無くても元データを見に行く間隔。
	builderIdleInterval = 5 * time.Minute
)

// BackgroundBuilder は、元データを探して取り込む処理（1周）を、裏で1本だけ動かす。
//
// gkill のハンドラは数十ミリ秒で返す必要がある（IsAlive の期限は5秒で、超えるとプロセスが強制終了される。
// 一覧は find_kyous の後に行数ぶんの呼び出しが並ぶ）。ハンドラは Kick だけをして、今キャッシュにあるものを返す。
// 取り込みをハンドラの中で同期に実行しないこと。期限で終了させられ、次もまた最初からになる（ADR-0305）。
type BackgroundBuilder struct {
	startOnce sync.Once
	// kicked と runNow はバッファ1。頼みが重なっても1回にまとまり、最後の頼みは失われない。
	kicked chan struct{}
	runNow chan struct{}
}

// NewBackgroundBuilder は BackgroundBuilder を作る。EnsureStarted を呼ぶまで何も動かない。
func NewBackgroundBuilder() *BackgroundBuilder {
	return &BackgroundBuilder{kicked: make(chan struct{}, 1), runNow: make(chan struct{}, 1)}
}

// EnsureStarted は runOnce（1周）を裏で動かし始める。何度呼んでも1本で、最初の1周はすぐに始まる。
func (b *BackgroundBuilder) EnsureStarted(runOnce func()) {
	b.startOnce.Do(func() { go b.loop(runOnce) })
}

// Kick は元データを見に行くように頼む。待たない。検索のハンドラから呼ぶ。
//
// 前の1周が終わってから builderRescanInterval がたつまでは始まらない。何も変わっていなくても、
// 1周はフォルダと ZIP の目次を全部読むので、検索のたびに動かすと検索そのものが遅くなる。
func (b *BackgroundBuilder) Kick() { requestRun(b.kicked) }

// RunNow は間隔を待たずに1周させる。待たない。設定を保存したとき（Handler.ConfigSaved）に使う。
func (b *BackgroundBuilder) RunNow() { requestRun(b.runNow) }

func requestRun(requests chan struct{}) {
	select {
	case requests <- struct{}{}:
	default: // もう頼んである
	}
}

func (b *BackgroundBuilder) loop(runOnce func()) {
	idle := time.NewTicker(builderIdleInterval)
	defer idle.Stop()
	for {
		runOnce()
		// 間隔は1周の終わりから数える。始まりから数えると、1周が間隔より長いときに続けて動く
		select {
		case <-b.runNow:
			continue
		case <-time.After(builderRescanInterval):
		}
		select {
		case <-b.runNow:
		case <-b.kicked:
		case <-idle.C:
		}
	}
}
