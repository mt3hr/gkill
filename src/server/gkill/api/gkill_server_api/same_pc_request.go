package gkill_server_api

import (
	"net/http"
	"net/url"
	"time"
)

// isSamePCRequest は「gkill を動かしているのと同じ PC のブラウザで、gkill の画面から直接来た」と言い切れる要求かを返す。
// パスワードなしのログイン（ADR-0715）は、これを満たす要求にだけ許す。次のすべてを満たすこと:
//
//   - 接続元がループバックで、転送ヘッダが無い（isTrustedLocalRequest）。同じ PC の上のリバースプロキシや
//     トンネルは外からの要求を 127.0.0.1 から中継するので、転送ヘッダが付いていたら同じ PC とみなさない
//   - Host がループバックの名前（localhost / 127.0.0.1 / [::1]）。DNS リバインディングで外のページが
//     自分のドメイン名のまま 127.0.0.1 へ届いたときを弾く
//   - Sec-Fetch-Site が same-origin。ブラウザが gkill の画面から送ったときだけ付く。無ければ対象外にする ——
//     MCP の HTTP OAuth は 127.0.0.1 から Go の HTTP クライアントで /api/login を中継するが、これを付けない
//   - Origin が付いていれば Host と一致する（別のサイトから送られた要求を弾く）
//
// 「ループバックからの要求なら通す」で作ると、上のどれかの経路で外からパスワードなしログインが通る。
// session_is_local（IsLocalAppUser。ログイン時の接続元がループバックか）とは別物で、こちらのほうが厳しい。
// documents/adr/0715-passwordless-login-from-the-same-pc.md
func isSamePCRequest(r *http.Request) bool {
	if !isTrustedLocalRequest(r) {
		return false
	}
	if !isLoopbackRemoteAddr(r.Host) {
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host != r.Host {
			return false
		}
	}
	return true
}

// newLocalAutoLoginRateLimiter は自動ログインの問い合わせ用の枠。ログイン画面を開くたびに1回走るので、
// ログインと同じ枠（15分に10回）に入れると、ログイン画面を何度か開くだけで手動のログインまで止まる。
func newLocalAutoLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{
		attempts: make(map[string][]time.Time),
		limit:    120,
		window:   15 * time.Minute,
	}
}
