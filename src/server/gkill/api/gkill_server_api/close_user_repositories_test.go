package gkill_server_api

// rep を閉じる2つの経路（reload_repositories と、close_database 付きのログアウト）が
// キャッシュON（本番のデフォルト）でも通ることの確認。
//
// どちらも GkillDAOManager.CloseUserRepositories を通る。以前はファイル監視を外すために
// Reps を UnWrap して leaf ごとに GetPath(ctx, "") を呼び直していたが、キャッシュONの MiReKyou は
// UnWrap が集約を包むキャッシュrep自身を返す（ADR-0210 の例外）ので、その GetPath("") が
// ID 検索になって必ず失敗していた。reload_repositories は ERR000018、ログアウトはエラーで止まり、
// しかも rep は閉じられないままマップからだけ外れていた。
// 既存の TestHandleReloadRepositories_* はキャッシュOFFで回るので気づけなかった。
// 監視の付け外しが対になっていることの固定は dao/gkill_dao_manager_close_user_repositories_test.go。

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

func TestHandleReloadRepositories_CacheOnOff(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)
			kmemoID := addTestKmemo(t, tsURL, sessionID, "組み直しの前に書いたメモ")

			// 2回続けて組み直す（1回目の後始末が半端だと2回目で表に出る）
			for round := range 2 {
				resp := postJSON(t, tsURL+"/api/reload_repositories", &req_res.ReloadRepositoriesRequest{
					SessionID:  sessionID,
					LocaleName: "en",
				})
				var result req_res.ReloadRepositoriesResponse
				err := json.NewDecoder(resp.Body).Decode(&result)
				resp.Body.Close()
				if err != nil {
					t.Fatalf("%d回目: decode reload repositories response: %v", round+1, err)
				}
				if len(result.Errors) > 0 {
					t.Fatalf("%d回目: 組み直しが失敗した: %s", round+1, describeGkillErrors(result.Errors))
				}
				if !hasMessageCode(result.Messages, message.ReloadRepositoriesSuccessMessage) {
					t.Fatalf("%d回目: 成功のメッセージが無い: %+v", round+1, result.Messages)
				}
			}

			// 組み直した rep で読み書きできる
			res := getKyousMCP(t, tsURL, sessionID, map[string]any{"ids": []string{kmemoID}}, nil)
			if len(res.Kyous) != 1 {
				t.Errorf("組み直しの前に書いたメモが読めない: %d件", len(res.Kyous))
			}
			addTestKmemo(t, tsURL, sessionID, "組み直しの後に書いたメモ")
		})
	}
}

func TestHandleLogout_CloseDatabase_CacheOnOff(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)
			// rep を開かせておく（開いていないと閉じる処理が走らない）
			kmemoID := addTestKmemo(t, tsURL, sessionID, "ログアウトの前に書いたメモ")

			resp := postJSON(t, tsURL+"/api/logout", &req_res.LogoutRequest{
				SessionID:     sessionID,
				LocaleName:    "en",
				CloseDatabase: true,
			})
			var result req_res.LogoutResponse
			err := json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			if err != nil {
				t.Fatalf("decode logout response: %v", err)
			}
			if len(result.Errors) > 0 {
				t.Fatalf("データベースを閉じるログアウトが失敗した: %s", describeGkillErrors(result.Errors))
			}
			if !hasMessageCode(result.Messages, message.LogoutSuccessMessage) {
				t.Fatalf("成功のメッセージが無い: %+v", result.Messages)
			}

			// 入り直すと rep が開き直され、閉じる前の記録が読める
			sessionID = loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)
			res := getKyousMCP(t, tsURL, sessionID, map[string]any{"ids": []string{kmemoID}}, nil)
			if len(res.Kyous) != 1 {
				t.Errorf("閉じる前に書いたメモが読めない: %d件", len(res.Kyous))
			}
		})
	}
}

func describeGkillErrors(gkillErrors []*message.GkillError) string {
	descriptions := make([]string, 0, len(gkillErrors))
	for _, gkillError := range gkillErrors {
		descriptions = append(descriptions, gkillError.ErrorCode+" "+gkillError.ErrorMessage)
	}
	return fmt.Sprintf("%q", descriptions)
}

func hasMessageCode(messages []*message.GkillMessage, code string) bool {
	for _, gkillMessage := range messages {
		if gkillMessage.MessageCode == code {
			return true
		}
	}
	return false
}
