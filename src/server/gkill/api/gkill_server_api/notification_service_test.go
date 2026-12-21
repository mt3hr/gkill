package gkill_server_api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

// 新しいホームでは通知サービスがオンで、公開鍵が返ること。
// サーバ設定でオフにしたら公開鍵は空になり、画面はブラウザの通知の許可を求めない。
func TestNotificationService_OnByDefaultAndNoPublicKeyWhenOff(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	ctx := context.Background()
	serverConfigDAO := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO

	serverConfigs, err := serverConfigDAO.GetAllServerConfigs(ctx)
	if err != nil || len(serverConfigs) != 1 {
		t.Fatalf("GetAllServerConfigs: len=%d err=%v", len(serverConfigs), err)
	}
	serverConfig := serverConfigs[0]
	if !serverConfig.UseGkillNotification {
		t.Error("新しいホームの通知サービスがオフになっている（記録に付けた通知が送られない）")
	}

	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	getPublicKey := func() string {
		t.Helper()
		resp := postJSON(t, ts.URL+"/api/get_gkill_notification_public_key", &req_res.GetGkillNotificationPublicKeyRequest{SessionID: sessionID, LocaleName: "ja"})
		var response req_res.GetGkillNotificationPublicKeyResponse
		defer resp.Body.Close()
		if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if len(response.Errors) != 0 {
			t.Fatalf("errors: %v", response.Errors[0].ErrorCode)
		}
		return response.GkillNotificationPublicKey
	}
	if got := getPublicKey(); got == "" || got != serverConfig.GkillNotificationPublicKey {
		t.Errorf("オンのときの公開鍵 = %q, want サーバ設定の値", got)
	}

	serverConfig.UseGkillNotification = false
	if ok, err := serverConfigDAO.UpdateServerConfig(ctx, serverConfig); err != nil || !ok {
		t.Fatalf("UpdateServerConfig failed: ok=%v err=%v", ok, err)
	}
	if got := getPublicKey(); got != "" {
		t.Errorf("オフなのに公開鍵を返した: %q", got)
	}
}
