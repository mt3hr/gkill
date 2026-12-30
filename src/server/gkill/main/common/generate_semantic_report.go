package common

// generate_semantic_cache のうち、動いていることをサーバへ報告し、画面から止められたら受け取る部分。
//
// サーバは報告で「作成中」かどうかを知り、返事で止めるよう頼む。強制終了にしないのは、計算し終えた分を送ってから終わるためと、
// GPU を測っている途中で強制終了されると「その方法は使えない」と記録されるため。
//
// documents/adr/0137-start-and-stop-semantic-cache-from-screen.md

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// semanticReportTimeout は報告1回の時間切れ
	semanticReportTimeout = 15 * time.Second
	// semanticExtendInterval は、報告のついでにセッションの期限を延ばす間隔。1件の計算が長いと、ほかの API をしばらく呼ばない
	semanticExtendInterval = time.Minute
)

// errSemanticStopRequested は、画面から止められたことを表す（失敗ではない）。
var errSemanticStopRequested = errors.New("stop is requested from the screen")

// semanticRun は、サーバへの報告に使う、この実行の情報。
type semanticRun struct {
	id string
	// isExclusive なら、同じ利用者の分をほかで作っているときは始めない
	isExclusive bool
	// interval は報告の間隔
	interval time.Duration
}

// runReported は、動いていることをサーバへ報告しながら run を動かす。
// 画面から止められたときと、同じ利用者の分をほかで作っているときは、そのことを出して nil を返す。
func (g *semanticCacheGenerator) runReported(ctx context.Context, rules []addTagRule, thisRun semanticRun) error {
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	first, err := g.report(ctx, &req_res.ReportSemanticCacheRunRequest{RunID: thisRun.id, IsExclusive: thisRun.isExclusive})
	switch {
	case errors.Is(err, errSemanticDisabled):
		printSemanticDisabled(g.out)
		return nil
	case err != nil:
		g.logReportError(ctx, err) // 報告できなくても、データは作れる
	case first.IsAnotherRunActive:
		fmt.Fprintf(g.out, cli_lang.Text("%s: ほかで作成中なので、飛ばします\n", "%s: skipped because its data is already being prepared\n"), g.userID)
		return nil
	case first.IsStopRequested:
		g.printStopped()
		return nil
	}

	reporting := sync.WaitGroup{}
	reporting.Go(func() { g.keepReporting(runCtx, thisRun, func() { cancel(errSemanticStopRequested) }) })
	err = g.run(runCtx, rules)
	isStopped := errors.Is(context.Cause(runCtx), errSemanticStopRequested)
	cancel(nil)
	reporting.Wait()
	// Ctrl+C で止めたときも、終わったことは報告する（報告しないと、画面にしばらく「作成中」と出る）
	if _, reportErr := g.report(context.WithoutCancel(ctx), &req_res.ReportSemanticCacheRunRequest{RunID: thisRun.id, IsFinished: true}); reportErr != nil {
		g.logReportError(ctx, reportErr)
	}
	if err == nil || !isStopped {
		return err // 止められるのと同時に作り終えたときは、もう「終わりました」と出ている
	}
	if !errors.Is(err, context.Canceled) {
		slog.Log(ctx, gkill_log.Warn, "error at stop generating semantic cache", "user_id", fmt.Sprintf("%q", g.userID), "error", fmt.Sprintf("%q", err))
	}
	g.printStopped()
	g.printFileSummary()
	return nil
}

// keepReporting は、ctx が終わるまで報告を続け、止めるよう頼まれたら onStop を呼んで戻る。
func (g *semanticCacheGenerator) keepReporting(ctx context.Context, thisRun semanticRun, onStop func()) {
	ticker := time.NewTicker(thisRun.interval)
	defer ticker.Stop()
	extendedAt := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if time.Since(extendedAt) >= semanticExtendInterval {
			g.extendSession(ctx)
			extendedAt = time.Now()
		}
		// 最初の報告で二重でないことは確かめてある。gkill が再起動しても続けられるよう、ここではもう聞かない
		reply, err := g.report(ctx, &req_res.ReportSemanticCacheRunRequest{RunID: thisRun.id})
		if err != nil {
			if ctx.Err() == nil {
				g.logReportError(ctx, err)
			}
			continue
		}
		if reply.IsStopRequested {
			onStop()
			return
		}
	}
}

func (g *semanticCacheGenerator) report(ctx context.Context, request *req_res.ReportSemanticCacheRunRequest) (*req_res.ReportSemanticCacheRunResponse, error) {
	const path = "/api/report_semantic_cache_run"
	ctx, cancel := context.WithTimeout(ctx, semanticReportTimeout)
	defer cancel()
	request.SessionID, request.LocaleName = g.client.SessionID, addTagLocaleName
	response := &req_res.ReportSemanticCacheRunResponse{}
	if err := g.client.post(ctx, path, request, response); err != nil {
		return nil, err
	}
	return response, semanticResponseError(path, response.Errors)
}

func (g *semanticCacheGenerator) logReportError(ctx context.Context, err error) {
	slog.Log(ctx, gkill_log.Warn, "error at report semantic cache run", "user_id", fmt.Sprintf("%q", g.userID), "error", fmt.Sprintf("%q", err))
}

func (g *semanticCacheGenerator) printStopped() {
	fmt.Fprintf(g.out, cli_lang.Text("%s: 画面から止められました。作った文 %d 件（次は続きから作ります）\n", "%s: stopped from the screen. prepared %d texts (the next run continues from here)\n"), g.userID, g.computedCount)
}

// newSemanticRun は、コマンドの引数から、この実行の情報を作る。
// 作る対象を選んだ手動の実行は、ほかと並べて動かせる（全部を作る実行どうしだけが、同じものを二重に計算する）。
func newSemanticRun() semanticRun {
	thisRun := semanticRun{
		id: semanticCacheScreenRunID, interval: semantic_search.RunReportInterval,
		isExclusive: len(semanticCacheKinds) == 0 && len(semanticCacheRulesFileArgs) == 0 && !semanticCacheRetryFailed,
	}
	if thisRun.id == "" {
		thisRun.id = sqlite3impl.GenerateNewID()
	}
	return thisRun
}
