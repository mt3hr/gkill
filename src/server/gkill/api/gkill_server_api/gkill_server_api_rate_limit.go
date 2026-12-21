package gkill_server_api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
)

type loginRateLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	limit    int
	window   time.Duration
}

func newLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{
		attempts: make(map[string][]time.Time),
		limit:    10,
		window:   15 * time.Minute,
	}
}

func (rl *loginRateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-rl.window)
	existing := rl.attempts[ip]
	var recent []time.Time
	for _, t := range existing {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= rl.limit {
		rl.attempts[ip] = recent
		return false
	}
	rl.attempts[ip] = append(recent, now)
	return true
}

// refund は直前に数えた1回を取り消す。ログインに成功したときに呼び、正しいログインを失敗と同じ回数に入れない。
// 取り消すのは自分が使った1回だけなので、正しいパスワードを1つ知っていても、ほかの利用者への総当たりの回数は増えない。
func (rl *loginRateLimiter) refund(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	attempts := rl.attempts[key]
	if len(attempts) <= 1 {
		delete(rl.attempts, key)
		return
	}
	rl.attempts[key] = attempts[:len(attempts)-1]
}

// loginRateLimitKey はログインの回数制限で数える単位を返す。
//
// 中継されたログイン（HTTP の MCP のログイン画面・リバースプロキシ）は、中継する側のアドレスごとに別の枠で数える。
// 直接のログインと同じ枠にすると、外からの間違いで、同じ PC の本人までログインできなくなる。
// 転送ヘッダの値は送る側が好きに書けるので、枠の名前には使わない（値を変えるだけで制限を避けられてしまう）。
func loginRateLimitKey(r *http.Request) string {
	ip := extractIP(r.RemoteAddr)
	if hasForwardingHeader(r) {
		return "forwarded:" + ip
	}
	return ip
}

func extractIP(remoteAddr string) string {
	spl := strings.Split(remoteAddr, ":")
	if len(spl) > 1 {
		return strings.Join(spl[:len(spl)-1], ":")
	}
	return remoteAddr
}

// isLoopbackRemoteAddr は接続元がループバックかを返す。
// 同一マシンからのアクセスにだけ許す処理 (初回セットアップのリセットトークン受け渡しなど) の判定に使う。
func isLoopbackRemoteAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// forwardingHeaders はリバースプロキシが付ける転送ヘッダ。
// これらが付いている時点で接続元はプロキシであり、r.RemoteAddr がループバックでも
// 実際の要求元は別のどこかなので、ループバック限定の処理を通してはいけない。
// Cloudflare（CF-Connecting-IP）・Akamai などの CDN（True-Client-IP）・RFC 9110 の経由の記録（Via）も
// プロキシが付けるものなので、同じく見る。ブラウザも gkill のクライアント（CLI・Wear OS）も付けない。
// 付けるのは OAuth のログインを中継する HTTP の MCP だけで、それは filterLocalOnly が別に通す。
//
// 一覧に無いヘッダしか付けない中継や、ヘッダを付けない TCP の中継（ssh -L・socat など）は見分けられない。
// 「同じ PC の上で外へ開く中継を動かさない」ことが、ループバック限定の処理の前提になっている（ADR-0717）。
var forwardingHeaders = []string{
	"X-Forwarded-For",
	"X-Real-Ip",
	"Forwarded",
	"X-Forwarded-Host",
	"X-Forwarded-Proto",
	"X-Forwarded-Port",
	"X-Forwarded-Server",
	"X-Client-Ip",
	"Cf-Connecting-Ip",
	"Cf-Ray",
	"Cf-Visitor",
	"True-Client-Ip",
	"Fastly-Client-Ip",
	"Cloudfront-Viewer-Address",
	"Via",
}

// hasForwardingHeader はリクエストにリバースプロキシ由来の転送ヘッダが付いているかを返す。
// 値ではなく「ヘッダがあるか」で見る。Header.Get は先頭の値しか返さないので、空の値が先に並ぶと
// （プロキシが重なったとき・わざと空の値を付けて送られたとき）付いていないことになってしまう。
func hasForwardingHeader(r *http.Request) bool {
	for _, headerName := range forwardingHeaders {
		if len(r.Header.Values(headerName)) != 0 {
			return true
		}
	}
	return false
}

// isTrustedLocalRequest は「同一マシンから直接来た」と言い切れるリクエストかを返す。
func isTrustedLocalRequest(r *http.Request) bool {
	return isLoopbackRemoteAddr(r.RemoteAddr) && !hasForwardingHeader(r)
}

// isLocalAppRequest は「この PC の利用者」にだけ許す操作（open_file / open_directory）を通してよいかを返す。
//
// セッションのフラグだけで決めない。フラグはログインしたときの経路で付くので、同じ PC で取ったセッションを
// トンネル越しに使うと、外からサーバの PC のファイルを開けてしまう。操作のたびに、その要求の経路も見る。
func isLocalAppRequest(session *account_state.LoginSession, r *http.Request) bool {
	return session.IsLocalAppUser && isTrustedLocalRequest(r)
}
