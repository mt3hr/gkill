package gkill_notification

import "testing"

// Web Push の送り先として通すものを固定する（ADR-0716）。サーバは送り先へ POST するので、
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
		t.Fatal("壊れた購読を読めたことになっている")
	}
}
