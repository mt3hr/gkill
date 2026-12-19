package gkill_server_api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 支出の金額は整数だけが仕様（DB の AMOUNT・MCP のスキーマ・メモ帳の支出がすべて整数）。
// 書き込み（insertNlogRow）は Int64 で読むので、小数はそこで失敗して AddNlogError / UpdateNlogError の
// 500 になり、利用者の入力の不備が「内部エラー」に見えていた。書き込みより手前で 400 の入力エラーとして返す。

func nlogAmountTestNlog(id string, amount string, now time.Time) reps.Nlog {
	return reps.Nlog{
		ID:          id,
		Shop:        "テスト店",
		Title:       "テスト品",
		Amount:      json.Number(amount),
		RelatedTime: now,
		DataType:    "nlog",
		CreateTime:  now,
		CreateApp:   "test",
		CreateUser:  "admin",
		UpdateTime:  now,
		UpdateApp:   "test",
		UpdateUser:  "admin",
	}
}

func getNlogHistoriesForAmountTest(t *testing.T, tsURL, sessionID, id string) []reps.Nlog {
	t.Helper()
	resp := postJSON(t, tsURL+"/api/get_nlog", &req_res.GetNlogRequest{SessionID: sessionID, ID: id, LocaleName: "en"})
	defer resp.Body.Close()
	var getResp req_res.GetNlogResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get nlog response: %v", err)
	}
	return getResp.NlogHistories
}

func TestHandleAddNlog_DecimalAmountIsBadRequest(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	now := time.Now().Truncate(time.Second)

	for _, amount := range []string{"1.5", "-2.5", "1e3"} {
		t.Run(amount, func(t *testing.T) {
			nlogID := GenerateNewID()
			resp := postJSON(t, tsURL+"/api/add_nlog", &req_res.AddNlogRequest{
				SessionID:  sessionID,
				LocaleName: "en",
				Nlog:       nlogAmountTestNlog(nlogID, amount, now),
			})
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", resp.StatusCode)
			}
			var addResp req_res.AddNlogResponse
			if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
				t.Fatalf("decode add nlog response: %v", err)
			}
			if len(addResp.Errors) != 1 || addResp.Errors[0].ErrorCode != message.InvalidAddNlogRequestDataError {
				t.Fatalf("errors = %+v, want one %s", addResp.Errors, message.InvalidAddNlogRequestDataError)
			}
			if got := getNlogHistoriesForAmountTest(t, tsURL, sessionID, nlogID); len(got) != 0 {
				t.Errorf("小数の金額の支出が書かれている: %+v", got)
			}
		})
	}
}

// 負の金額（返金・払い戻し）は従来どおり書ける。整数の検査で負数まで弾かないこと
func TestHandleAddNlog_NegativeIntegerAmountIsAccepted(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	now := time.Now().Truncate(time.Second)
	nlogID := GenerateNewID()

	resp := postJSON(t, tsURL+"/api/add_nlog", &req_res.AddNlogRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Nlog:       nlogAmountTestNlog(nlogID, "-300", now),
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	var addResp req_res.AddNlogResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add nlog response: %v", err)
	}
	if len(addResp.Errors) != 0 {
		t.Fatalf("add nlog errors: %+v", addResp.Errors)
	}
	got := getNlogHistoriesForAmountTest(t, tsURL, sessionID, nlogID)
	if len(got) == 0 || got[0].Amount.String() != "-300" {
		t.Fatalf("NlogHistories = %+v, want amount -300", got)
	}
}

func TestHandleUpdateNlog_DecimalAmountIsBadRequest(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	now := time.Now().Truncate(time.Second)
	nlogID := GenerateNewID()

	addResp := postJSON(t, tsURL+"/api/add_nlog", &req_res.AddNlogRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Nlog:       nlogAmountTestNlog(nlogID, "100", now),
	})
	addResp.Body.Close()
	if addResp.StatusCode != http.StatusOK {
		t.Fatalf("add status = %d, want 200", addResp.StatusCode)
	}

	updated := nlogAmountTestNlog(nlogID, "1.5", now)
	updated.UpdateTime = now.Add(time.Second)
	resp := postJSON(t, tsURL+"/api/update_nlog", &req_res.UpdateNlogRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Nlog:       updated,
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
	var updateResp req_res.UpdateNlogResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update nlog response: %v", err)
	}
	if len(updateResp.Errors) != 1 || updateResp.Errors[0].ErrorCode != message.InvalidUpdateNlogRequestDataError {
		t.Fatalf("errors = %+v, want one %s", updateResp.Errors, message.InvalidUpdateNlogRequestDataError)
	}

	// バージョンは増えず、金額は元のまま
	got := getNlogHistoriesForAmountTest(t, tsURL, sessionID, nlogID)
	if len(got) != 1 || got[0].Amount.String() != "100" {
		t.Fatalf("NlogHistories = %+v, want one version with amount 100", got)
	}
}
