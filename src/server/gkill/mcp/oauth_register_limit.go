package mcp

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// 動的登録（DCR）の回数の上限。登録は認証なしで誰でも呼べるので、続けて呼ぶだけで登録の表を埋められる。
// 表が満杯になると古い登録から消えるので、埋められると、つなぎ始めたばかりのアプリの登録が認可の途中で消える。
//
// 全体の上限は MaxOAuthClients より小さくする。registerGracePeriod の間は消さない登録が、
// それだけで表を埋めて誰も登録できなくなることを防ぐため（ADR-0717）。
const (
	registerLimitWindow    = 10 * time.Minute
	registerLimitPerSource = 30
	registerLimitTotal     = 300
)

// registerLimiter は動的登録の回数を、接続元ごとと全体で数える。
type registerLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

// allow は source からの登録を受けてよいかを返し、受けるなら1回と数える。
func (l *registerLimiter) allow(source string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.attempts == nil {
		l.attempts = map[string][]time.Time{}
	}
	now := timeNow()
	cutoff := now.Add(-registerLimitWindow)
	total := 0
	for key, times := range l.attempts {
		recent := times[:0]
		for _, at := range times {
			if at.After(cutoff) {
				recent = append(recent, at)
			}
		}
		if len(recent) == 0 {
			delete(l.attempts, key)
			continue
		}
		l.attempts[key] = recent
		total += len(recent)
	}
	if total >= registerLimitTotal || len(l.attempts[source]) >= registerLimitPerSource {
		return false
	}
	l.attempts[source] = append(l.attempts[source], now)
	return true
}

// registerSourceOf は登録の回数を数える単位（接続元）を返す。
//
// HTTP の MCP はトンネルやリバースプロキシの後ろに置くことが多く、そのときの接続元はどれもループバックになる。
// 接続元だけで数えると、1人が使い切っただけで全員が登録できなくなるので、ループバックからの要求は
// X-Forwarded-For の最後の値（いちばん近いプロキシが書き足したもの。それより前は要求した側が好きに書ける）で分ける。
// 値を偽って多数の接続元に見せかけられても、全体の上限で止まる。
func registerSourceOf(r *http.Request) string {
	remoteAddr, _ := remoteAddrOf(r).(string)
	if !isLoopbackHost(remoteAddr) {
		return remoteAddr
	}
	forwardedFor := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	last := strings.TrimSpace(forwardedFor[strings.LastIndex(forwardedFor, ",")+1:])
	if last == "" {
		return remoteAddr
	}
	return remoteAddr + " " + last
}
