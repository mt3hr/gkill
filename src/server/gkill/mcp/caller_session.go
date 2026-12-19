package mcp

import (
	"context"
	"sync"
)

// 呼び出し側（HTTP/OAuth では利用者）のセッションを gkill が拒否したことを、1リクエストの間だけ記録しておく変数。
//
// OAuth のトークンは、認可したときの gkill のセッションを持っている。gkill のセッションはログインから
// 30日で切れるが、更新トークンは使うたびに30日延びるので、トークンだけが生き残る。そのまま
// ツールの結果（HTTP 200 の isError）で失敗を返し続けると、クライアントは認証が切れたことに気づかず、
// 再ログインの画面を出さない —— 利用者からは「繋がらない」としか見えない。
// GkillClient は呼び出し側のセッションでは入り直さない（別アカウントへすり替わるため）ので、
// 直す手段はクライアントに認可をやり直させることだけ。HTTP トランスポートはこの記録を見て、
// 応答を 401 invalid_token にし、そのセッションに紐づくトークンを破棄する（ADR-0639）。
//
// この変数は context に載せる。RequestContext は不変の値として引数で渡す決まり（ADR-0601）なので、
// あとから書き込む欄を足さない。stdio と、トランスポートを通らない呼び出し（テスト・ゴールデン）は
// この変数を持たないので、記録しようとしても何も起きない。

type callerSessionWatchKey struct{}

// CallerSessionWatch は1リクエストの間、呼び出し側のセッションが拒否されたかを記録する。
type CallerSessionWatch struct {
	mu       sync.Mutex
	rejected bool
	reason   string
}

// WithCallerSessionWatch は ctx に新しい記録用の変数を載せる。1リクエストに1つ。
func WithCallerSessionWatch(ctx context.Context) (context.Context, *CallerSessionWatch) {
	watch := &CallerSessionWatch{}
	return context.WithValue(ctx, callerSessionWatchKey{}, watch), watch
}

// Rejected は拒否されたかと、最初に拒否された理由（gkill のエラーコードか "HTTP 401"）を返す。
func (w *CallerSessionWatch) Rejected() (bool, string) {
	if w == nil {
		return false, ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rejected, w.reason
}

// markCallerSessionRejected は ctx の記録用の変数に「呼び出し側のセッションが拒否された」と記録する。
// 記録用の変数が無ければ何もしない。プラグイン本文の並列取得から同時に呼ばれうるのでロックを取る。
func markCallerSessionRejected(ctx context.Context, reason string) {
	if ctx == nil {
		return
	}
	watch, ok := ctx.Value(callerSessionWatchKey{}).(*CallerSessionWatch)
	if !ok || watch == nil {
		return
	}
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if !watch.rejected {
		watch.rejected = true
		watch.reason = reason
	}
}
