package gkill_notification

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Web Push の送り先として通すものを確かめる（ADR-0716）。サーバは送り先へ POST するので、
// http・localhost・ループバック・プライベート・リンクローカル（クラウドのメタデータを含む）を通すと、
// ログインできる利用者がサーバに LAN の中や自分自身へ要求を出させられる。
func TestValidateEndpoint(t *testing.T) {
	cases := []struct {
		endpoint string
		ok       bool
	}{
		{"https://fcm.googleapis.com/fcm/send/abc", true},
		{"https://updates.push.services.mozilla.com/wpush/v2/abc", true},
		{"https://203.0.113.7/push", true},
		{"http://fcm.googleapis.com/fcm/send/abc", false},
		{"https://localhost/push", false},
		{"https://LOCALHOST./push", false},
		{"https://app.localhost/push", false},
		{"https://127.0.0.1:9999/api/login", false},
		{"https://[::1]/push", false},
		{"https://192.168.1.1/admin", false},
		{"https://10.0.0.1/push", false},
		{"https://169.254.169.254/latest/meta-data", false},
		{"https://0.0.0.0/push", false},
		{"ftp://example.com/push", false},
		{"", false},
		{"https:///push", false},
	}
	for _, c := range cases {
		err := ValidateEndpoint(c.endpoint)
		if (err == nil) != c.ok {
			t.Errorf("ValidateEndpoint(%q) = %v, want ok=%v", c.endpoint, err, c.ok)
		}
	}
}

func TestEndpointOf(t *testing.T) {
	endpoint, err := EndpointOf(`{"endpoint":"https://push.example.com/abc","keys":{"p256dh":"x","auth":"y"}}`)
	if err != nil || endpoint != "https://push.example.com/abc" {
		t.Fatalf("EndpointOf = %q, %v", endpoint, err)
	}
	if _, err := EndpointOf(`not json`); err == nil {
		t.Fatal("形式の不正な購読情報を読めたことになっている")
	}
}

// 送る側でも、同じ送り先は1つにまとめ（後から登録された行を残す）、数は上限までにする。
// 登録の側が守り始める前に入った行が残っているため。
func TestTargetsToSend(t *testing.T) {
	target := func(id string, endpoint string) *GkillNotificateTarget {
		return &GkillNotificateTarget{ID: id, Subscription: JSONString(`{"endpoint":"` + endpoint + `"}`)}
	}
	ids := func(targets []*GkillNotificateTarget) string {
		out := []string{}
		for _, target := range targets {
			out = append(out, target.ID)
		}
		return strings.Join(out, ",")
	}
	got := TargetsToSend([]*GkillNotificateTarget{
		target("a1", "https://push.example.com/a"),
		target("b", "https://push.example.com/b"),
		{ID: "broken", Subscription: JSONString(`{`)},
		target("a2", "https://push.example.com/a"),
	})
	if ids(got) != "b,a2" {
		t.Errorf("TargetsToSend = %s, want b,a2", ids(got))
	}

	many := []*GkillNotificateTarget{}
	for i := range MaxTargetsPerUser + 3 {
		many = append(many, target(fmt.Sprint(i), fmt.Sprintf("https://push.example.com/%d", i)))
	}
	limited := TargetsToSend(many)
	if len(limited) != MaxTargetsPerUser || limited[0].ID != "3" {
		t.Errorf("上限を超えた宛先が残る、または新しい側を残していない: %d 件, 先頭 %s", len(limited), limited[0].ID)
	}
	if got := TargetsToSend(nil); len(got) != 0 {
		t.Errorf("TargetsToSend(nil) = %v", got)
	}
}

// 送信はリダイレクトに従わない。送り先だけを確かめていて、応答の指す先は確かめていないため。
func TestNewPushClient_DoesNotFollowRedirect(t *testing.T) {
	client := NewPushClient()
	if client.CheckRedirect == nil {
		t.Fatal("CheckRedirect が無い（リダイレクトに従う）")
	}
	if err := client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("CheckRedirect = %v, want ErrUseLastResponse", err)
	}
}
