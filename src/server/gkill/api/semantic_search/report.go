package semantic_search

import (
	"context"
	"sync"
)

type reportHolder struct {
	mu     sync.Mutex
	result *Result
}

type reportContextKey struct{}

// WithReport は、意味検索の結果（近さ・件数・探せなかった理由）を記録する ctx を作る。検索の後に ReportOf で読む。
// 検索は何段階も下の関数で起きるので、戻り値を増やさず ctx で渡す（reps.WithFindWarnings と同じ）。
func WithReport(ctx context.Context) context.Context {
	return context.WithValue(ctx, reportContextKey{}, &reportHolder{})
}

// ReportOf は記録した結果を返す。意味検索をしていない・WithReport していない ctx では nil。
func ReportOf(ctx context.Context) *Result {
	holder, ok := ctx.Value(reportContextKey{}).(*reportHolder)
	if !ok {
		return nil
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	return holder.result
}

// Report は検索の結果を ctx に記録する。
func Report(ctx context.Context, result *Result) {
	holder, ok := ctx.Value(reportContextKey{}).(*reportHolder)
	if !ok {
		return
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	holder.result = result
}
