package mcp

import (
	"context"
	"sync"
)

// 呼び出し側（HTTP/OAuth では利用者）のセッションを gkill が拒んだことを、1リクエストの間だけ控える入れ物。
//
// OAuth のトークンは、認可したときの gkill のセッションを抱えている。gkill のセッションはログインから
// 30日で切れるが、更新トークンは使うたびに30日延びるので、トークンだけが生き残る。そのまま
// ツールの結果（HTTP 200 の isError）で失敗を返し続けると、クライアントは認証が切れたことに気づかず、
// 再ログインの画面を出さない —— 利用者からは「繋がらない」としか見えない。
// GkillClient は呼び出し側のセッションでは入り直さない（別アカウントへすり替わるため）ので、
// 直す手段はクライアントに認可をやり直させることだけ。HTTP トランスポートはこの印を見て、
// 応答を 401 invalid_token にし、そのセッションに紐づくトークンを破棄する（ADR-0639）。
//
// 入れ物は context に載せる。RequestContext は不変の値として引数で流す約束（ADR-0601）なので、
// あとから書き込む欄を足さない。stdio と、トランスポートを通らない呼び出し（テスト・ゴールデン）は
// 入れ物を持たないので、印を付けても何も起きない。

type callerSessionWatchKey struct{}

// CallerSessionWatch は1リクエストの間、呼び出し側のセッションが拒まれたかを控える。
type CallerSessionWatch struct {
	mu       sync.Mutex
	rejected bool
	reason   string
}

// WithCallerSessionWatch は ctx に新しい入れ物を載せる。1リクエストに1つ。
func WithCallerSessionWatch(ctx context.Context) (context.Context, *CallerSessionWatch) {
	watch := &CallerSessionWatch{}
	return context.WithValue(ctx, callerSessionWatchKey{}, watch), watch
}

// Rejected は拒まれたかと、最初に拒まれた理由（gkill のエラーコードか "HTTP 401"）を返す。
func (w *CallerSessionWatch) Rejected() (bool, string) {
	if w == nil {
		return false, ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rejected, w.reason
}

// markCallerSessionRejected は ctx の入れ物に「呼び出し側のセッションが拒まれた」を付ける。
// 入れ物が無ければ何もしない。プラグイン本文の並列取得から同時に呼ばれうるので鍵を取る。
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
