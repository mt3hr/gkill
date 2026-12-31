package gkill_server_api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
)

// failingWriteServerConfigDAO は設定の書き込みだけが失敗する ServerConfigDAO。
type failingWriteServerConfigDAO struct {
	server_config.ServerConfigDAO
}

func (f *failingWriteServerConfigDAO) DeleteWriteServerConfigs(context.Context, []*server_config.ServerConfig) (bool, error) {
	return false, errors.New("write failed for test")
}

// watchShutdown は HTTP サーバのシャットダウンを受け取るチャネルを返す。
func watchShutdown(gkillAPI *GkillServerAPI) <-chan struct{} {
	shutdown := make(chan struct{}, 8)
	gkillAPI.server = &http.Server{}
	gkillAPI.server.RegisterOnShutdown(func() { shutdown <- struct{}{} })
	return shutdown
}

// サーバ設定の更新でサーバを止める（＝起動し直す）のは、設定を書き込めたときだけ。
//
// 以前は要求を読む前に停止を予約していたので、管理者でない利用者が失敗する要求を送るだけで、
// 全員の接続が切れてサーバが起動し直していた。
func TestHandleUpdateServerConfigs_RestartsOnlyAfterWrite(t *testing.T) {
	const passwordHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	type fixture struct {
		tsURL        string
		gkillAPI     *GkillServerAPI
		adminSession string
		configs      []*server_config.ServerConfig
	}
	post := func(t *testing.T, f *fixture, sessionID string, configs []*server_config.ServerConfig) *http.Response {
		return postJSON(t, f.tsURL+"/api/update_server_configs", &req_res.UpdateServerConfigsRequest{
			SessionID: sessionID, ServerConfigs: configs, LocaleName: "en",
		})
	}

	tests := []struct {
		name          string
		send          func(t *testing.T, f *fixture) *http.Response
		wantErrorCode string
		wantShutdown  bool
	}{
		{
			name: "管理者でない利用者",
			send: func(t *testing.T, f *fixture) *http.Response {
				return post(t, f, createNonAdminSessionForPluginTest(t, f.tsURL, f.gkillAPI, "testuser_config"), f.configs)
			},
			wantErrorCode: message.AccountNotHasAdminError,
		},
		{
			name: "設定の形が違うJSON",
			send: func(t *testing.T, f *fixture) *http.Response {
				body := `{"session_id":"` + f.adminSession + `","locale_name":"en","server_configs":"not an array"}`
				resp, err := http.Post(f.tsURL+"/api/update_server_configs", "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatalf("POST failed: %v", err)
				}
				return resp
			},
			wantErrorCode: message.InvalidUpdateServerConfigRequestDataError,
		},
		{
			name: "TLSの証明書が無い",
			send: func(t *testing.T, f *fixture) *http.Response {
				missing := filepath.Join(t.TempDir(), "missing.pem")
				for _, config := range f.configs {
					config.EnableTLS, config.TLSCertFile, config.TLSKeyFile = true, missing, missing
				}
				return post(t, f, f.adminSession, f.configs)
			},
			wantErrorCode: message.NotFoundTLSCertFileError,
		},
		{
			name: "書き込みの失敗",
			send: func(t *testing.T, f *fixture) *http.Response {
				configDAOs := f.gkillAPI.GkillDAOManager.ConfigDAOs
				original := configDAOs.ServerConfigDAO
				configDAOs.ServerConfigDAO = &failingWriteServerConfigDAO{ServerConfigDAO: original}
				t.Cleanup(func() { configDAOs.ServerConfigDAO = original })
				return post(t, f, f.adminSession, f.configs)
			},
			wantErrorCode: message.UpdateServerConfigError,
		},
		{
			name: "書き込みの成功",
			send: func(t *testing.T, f *fixture) *http.Response {
				return post(t, f, f.adminSession, f.configs)
			},
			wantShutdown: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tsServer, gkillAPI, cleanup := setupTestRouter(t)
			defer cleanup()
			f := &fixture{tsURL: tsServer.URL, gkillAPI: gkillAPI}
			f.adminSession = loginAndGetSession(t, f.tsURL, gkillAPI, "admin", passwordHash)
			configs, err := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(context.Background())
			if err != nil {
				t.Fatalf("GetAllServerConfigs failed: %v", err)
			}
			f.configs = configs
			shutdown := watchShutdown(gkillAPI)

			resp := tt.send(t, f)
			defer resp.Body.Close()
			response := &req_res.UpdateServerConfigsResponse{}
			if err := json.NewDecoder(resp.Body).Decode(response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if tt.wantErrorCode == "" && len(response.Errors) != 0 {
				t.Fatalf("errors = %+v, want none", response.Errors)
			}
			if tt.wantErrorCode != "" && (len(response.Errors) != 1 || response.Errors[0].ErrorCode != tt.wantErrorCode) {
				t.Fatalf("errors = %+v, want %s", response.Errors, tt.wantErrorCode)
			}

			if tt.wantShutdown {
				select {
				case <-shutdown:
				case <-time.After(10 * time.Second):
					t.Fatal("設定を書き込んだのに、サーバが止まらない")
				}
				return
			}
			select {
			case <-shutdown:
				t.Fatal("設定を書き込んでいないのに、サーバが止まった")
			case <-time.After(300 * time.Millisecond):
			}
		})
	}
}
