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
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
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

// TestNotificationsWorkAfterReload は、再読込の後も通知が働くことを見る。
// 再読込は利用者の DB を閉じて開き直すので、閉じた DB を使い続ける通知は、配信済みの記録を書けず、送られない。
// 通知を足す操作も、保存した後でエラーを返す。
func TestNotificationsWorkAfterReload(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)
			device, err := gkillAPI.GetDevice()
			if err != nil {
				t.Fatal(err)
			}
			kmemoID := addTestKmemo(t, tsURL, sessionID, "通知を付けるメモ")

			addNotification := func(content string, after time.Duration) string {
				t.Helper()
				now := time.Now().Truncate(time.Second)
				// 作った時刻と配信した時刻が同じ秒だと、どちらのバージョンが新しいか決まらない
				created := now.Add(-time.Minute)
				notification := reps.Notification{
					ID: GenerateNewID(), TargetID: kmemoID, Content: content, NotificationTime: now.Add(after),
					CreateTime: created, CreateApp: "test", CreateUser: "admin", UpdateTime: created, UpdateApp: "test", UpdateUser: "admin",
				}
				resp := postJSON(t, tsURL+"/api/add_gkill_notification", &req_res.AddNotificationRequest{SessionID: sessionID, LocaleName: "en", Notification: notification})
				defer resp.Body.Close()
				result := &req_res.AddNotificationResponse{}
				if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
					t.Fatalf("decode add notification response: %v", err)
				}
				if len(result.Errors) != 0 {
					t.Errorf("%s: 通知を足せない: %s", content, describeGkillErrors(result.Errors))
				}
				return notification.ID
			}
			// waitDelivered は、配信済みの記録が書かれるまで待つ
			waitDelivered := func(name string, id string) {
				t.Helper()
				for range 100 {
					repositories, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device)
					if err != nil {
						t.Fatal(err)
					}
					notification, err := repositories.NotificationReps.GetNotification(t.Context(), id, nil)
					if err != nil {
						t.Fatal(err)
					}
					if notification != nil && notification.IsNotificated {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
				t.Errorf("%s: 時刻を過ぎても配信されない", name)
			}

			waitDelivered("再読込の前", addNotification("再読込の前に足して、前に鳴る", 0))
			waiting := addNotification("再読込の前に足して、後に鳴る", 5*time.Second)
			for range 2 {
				resp := postJSON(t, tsURL+"/api/reload_repositories", &req_res.ReloadRepositoriesRequest{SessionID: sessionID, LocaleName: "en"})
				resp.Body.Close()
			}
			waitDelivered("再読込の前に足した通知", waiting)
			waitDelivered("再読込の後に足した通知", addNotification("再読込の後に足す", 0))
		})
	}
}
