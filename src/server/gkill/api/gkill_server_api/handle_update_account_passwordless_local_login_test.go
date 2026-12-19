package gkill_server_api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
)

func updateAccountPasswordlessLocalLogin(t *testing.T, tsURL string, sessionID string, targetUserID string, allow bool) req_res.UpdateAccountPasswordlessLocalLoginResponse {
	t.Helper()
	req := &req_res.UpdateAccountPasswordlessLocalLoginRequest{
		SessionID:    sessionID,
		TargetUserID: targetUserID,
		Allow:        allow,
		LocaleName:   "en",
	}
	resp := postJSON(t, tsURL+"/api/update_account_passwordless_local_login", req)
	defer resp.Body.Close()
	var updateResp req_res.UpdateAccountPasswordlessLocalLoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update account passwordless local login response: %v", err)
	}
	return updateResp
}

// 管理者はフラグを付け外しでき、付けたフラグは有効・無効の切り替え（update_account_status）でも消えない（ADR-0715）。
func TestHandleUpdateAccountPasswordlessLocalLogin_SetsFlagAndStatusUpdateKeepsIt(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	adminSession := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)
	ctx := context.Background()

	if resp := updateAccountPasswordlessLocalLogin(t, ts.URL, adminSession, "admin", true); len(resp.Errors) != 0 {
		t.Fatalf("フラグを付けられない: %+v", resp.Errors)
	}
	got, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
	if err != nil || got == nil || !got.AllowPasswordlessLocalLogin {
		t.Fatalf("GetAccount = %+v, %v; want フラグあり", got, err)
	}

	if resp := updateAccountStatus(t, ts.URL, adminSession, "admin", true); len(resp.Errors) != 0 {
		t.Fatalf("update_account_status failed: %+v", resp.Errors)
	}
	got, err = gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
	if err != nil || got == nil || !got.AllowPasswordlessLocalLogin {
		t.Fatalf("有効・無効の切り替えでフラグが消えた: %+v, %v", got, err)
	}

	if resp := updateAccountPasswordlessLocalLogin(t, ts.URL, adminSession, "admin", false); len(resp.Errors) != 0 {
		t.Fatalf("フラグを外せない: %+v", resp.Errors)
	}
	got, err = gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
	if err != nil || got == nil || got.AllowPasswordlessLocalLogin {
		t.Fatalf("GetAccount = %+v, %v; want フラグなし", got, err)
	}
}

// 管理者でなければフラグを変えられない。
func TestHandleUpdateAccountPasswordlessLocalLogin_RejectsNonAdmin(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	ctx := context.Background()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	hashed, err := account.HashPassword(passwordHash)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(ctx, &account.Account{UserID: "testuser", PasswordHash: &hashed, IsEnable: true}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
	userSession := loginAndGetSession(t, ts.URL, gkillAPI, "testuser", passwordHash)

	resp := updateAccountPasswordlessLocalLogin(t, ts.URL, userSession, "testuser", true)
	if len(resp.Errors) == 0 || resp.Errors[0].ErrorCode != message.AccountNotHasAdminError {
		t.Fatalf("errors = %+v, want AccountNotHasAdminError", resp.Errors)
	}
	got, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "testuser")
	if err != nil || got == nil || got.AllowPasswordlessLocalLogin {
		t.Fatalf("管理者でないのにフラグが付いた: %+v, %v", got, err)
	}
}

func TestHandleUpdateAccountPasswordlessLocalLogin_TargetNotFound(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	adminSession := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	resp := updateAccountPasswordlessLocalLogin(t, ts.URL, adminSession, "no_such_user", true)
	if len(resp.Errors) == 0 || resp.Errors[0].ErrorCode != message.TargetAccountNotFoundError {
		t.Fatalf("errors = %+v, want TargetAccountNotFoundError", resp.Errors)
	}
}
