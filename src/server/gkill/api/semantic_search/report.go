package semantic_search

import (
	"context"
	"sync"
)

// Report は、検索結果と一緒に利用者へ伝えること。
type Report struct {
	// IsUnavailable は、モデルが無い・読めないので探せなかった
	IsUnavailable bool
	// PendingRecords は、まだベクトルが無くて比べられなかった文を持つ記録の数
	PendingRecords int
}

type reportHolder struct {
	mu     sync.Mutex
	report Report
}

type reportContextKey struct{}

// WithReport は、意味検索の様子を記録する ctx を作る。検索の後に ReportOf で読む。
// 検索は何段階も下の関数で起きるので、戻り値を増やさず ctx で渡す（reps.WithFindWarnings と同じ）。
func WithReport(ctx context.Context) context.Context {
	return context.WithValue(ctx, reportContextKey{}, &reportHolder{})
}

// ReportOf は記録を返す。WithReport していない ctx では空。
func ReportOf(ctx context.Context) Report {
	holder, ok := ctx.Value(reportContextKey{}).(*reportHolder)
	if !ok {
		return Report{}
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	return holder.report
}

func updateReport(ctx context.Context, update func(*Report)) {
	holder, ok := ctx.Value(reportContextKey{}).(*reportHolder)
	if !ok {
		return
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	update(&holder.report)
}

func reportUnavailable(ctx context.Context) {
	updateReport(ctx, func(r *Report) { r.IsUnavailable = true })
}

func reportPendingRecords(ctx context.Context, count int) {
	updateReport(ctx, func(r *Report) { r.PendingRecords = count })
}
