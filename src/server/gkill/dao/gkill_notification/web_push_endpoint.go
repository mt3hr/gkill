package gkill_notification

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/safefetch"
)

// MaxTargetsPerUser は、1人の利用者が登録できる Web Push の宛先（ブラウザ）の数の上限。
// 宛先は送信のたびに全部へ POST するので、上限が無いと、ログインできる利用者が登録を繰り返すだけで
// サーバに任意の数の宛先へ送らせられる。同じ宛先の登録し直しは置き換えるので（画面を開くたびに登録が走る）、
// 数えるのは異なる宛先の数。ブラウザ1つで1つなので、ふつうの使い方では届かない（ADR-0716）
const MaxTargetsPerUser = 20

// EndpointOf は購読情報（PushSubscription の JSON）から送り先の URL を取り出す。
func EndpointOf(subscriptionJSON string) (string, error) {
	subscription := struct {
		Endpoint string `json:"endpoint"`
	}{}
	if err := json.Unmarshal([]byte(subscriptionJSON), &subscription); err != nil {
		return "", fmt.Errorf("error at parse web push subscription: %w", err)
	}
	return subscription.Endpoint, nil
}

// TargetsToSend は、読み出した宛先のうち実際に送るものを返す。送信の経路は必ずこれを通す。
//
// 同じ送り先は1つにまとめ、数は MaxTargetsPerUser までにする。どちらも登録のときに守っているが、
// 守り始める前に入った行が残っているので、送る側でも同じ規則を掛ける（しないと、同じブラウザへ
// 同じ通知が何度も届き続ける）。あとから登録された行のほうが購読情報の鍵が新しいので、後ろの行を残す。
func TargetsToSend(targets []*GkillNotificateTarget) []*GkillNotificateTarget {
	seenEndpoints := map[string]struct{}{}
	targetsToSend := []*GkillNotificateTarget{}
	for _, target := range slices.Backward(targets) {
		if len(targetsToSend) >= MaxTargetsPerUser {
			break
		}
		endpoint, err := EndpointOf(string(target.Subscription))
		if err != nil {
			continue
		}
		if _, isSeen := seenEndpoints[endpoint]; isSeen {
			continue
		}
		seenEndpoints[endpoint] = struct{}{}
		targetsToSend = append(targetsToSend, target)
	}
	slices.Reverse(targetsToSend)
	return targetsToSend
}

// NewPushClient は Web Push を送る HTTP クライアントを返す。
//
// 接続先の IP は safefetch が接続の直前に見る。リダイレクトには従わない —— 送り先は ValidateEndpoint で
// 確かめたものだけで、応答の指す先は確かめていない（http:// へも移れてしまう）。
// プッシュサービスは送信の要求をリダイレクトしない。
func NewPushClient() *http.Client {
	client := safefetch.NewClient(30*time.Second, false)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

// ValidateEndpoint は Web Push の送り先として使ってよい URL かを確かめる。
//
// 送り先はブラウザが決めるもので、gkill のサーバはそこへ POST する。登録の API は送り先を検査して
// いなかったので、ログインできる利用者がサーバの PC の中や LAN（ルーターの管理画面など）を送り先に
// 登録すれば、通知のたびにサーバからそこへ要求を出させられた。プッシュサービス（FCM・Mozilla・Apple）は
// どれも https の公開されたホストなので、https で、ループバック・プライベート・リンクローカルの IP や
// localhost でないものだけを通す。名前の解決先は送信のときに safefetch.NewClient が接続の直前に見る
// （登録のときに解決しても、あとで向き先を変えられるため）。
func ValidateEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("error at parse web push endpoint: %w", err)
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("web push endpoint scheme must be https: %q", parsed.Scheme)
	}
	hostname := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if hostname == "" {
		return fmt.Errorf("web push endpoint has no host")
	}
	if hostname == "localhost" || strings.HasSuffix(hostname, ".localhost") {
		return fmt.Errorf("web push endpoint must not be localhost: %q", hostname)
	}
	if ip := net.ParseIP(hostname); ip != nil && safefetch.IsDisallowedFetchIP(ip, false) {
		return fmt.Errorf("web push endpoint must not be a private address: %q", hostname)
	}
	return nil
}
