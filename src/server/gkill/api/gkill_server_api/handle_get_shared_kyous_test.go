package gkill_server_api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// HandleGetSharedKyous は wrapNoAuth で登録されている＝セッション無しで呼び出せる公開エンドポイント。
// 共有IDさえ知っていれば誰でも取得できるので、「共有対象として保存した検索条件に
// 一致するKyouだけが返る」ことが唯一の防御になる。これが守られないと共有していない
// ライフログが第三者に漏れるため、漏洩側（余計に返っていないか）を重点的に確認する。

// addSharedKyouList は共有情報を1件登録し、登録した内容を返す。
// 取り消しテストで同じ内容をそのまま削除リクエストに渡せるようにしている。
func addSharedKyouList(t *testing.T, tsURL, sessionID, device, findQueryJSON string) *req_res.ShareKyouListInfo {
	t.Helper()
	return addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON, nil)
}

// addSharedKyouListWith は共有情報を1件登録する。customize で共有範囲のフラグや
// ViewType を変えられる（nil なら addSharedKyouList と同じデフォルト）。
func addSharedKyouListWith(t *testing.T, tsURL, sessionID, device, findQueryJSON string, customize func(*req_res.ShareKyouListInfo)) *req_res.ShareKyouListInfo {
	t.Helper()

	info := &req_res.ShareKyouListInfo{
		ShareID:              GenerateNewID(),
		UserID:               "admin",
		Device:               device,
		ShareTitle:           "共有テスト",
		FindQueryJSON:        share_kyou_info.JSONString(findQueryJSON),
		ViewType:             "kyou",
		IsShareTimeOnly:      false,
		IsShareWithTags:      true,
		IsShareWithTexts:     true,
		IsShareWithTimeIss:   false,
		IsShareWithLocations: false,
	}
	if customize != nil {
		customize(info)
	}
	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:         sessionID,
		LocaleName:        "en",
		ShareKyouListInfo: info,
	}
	resp := postJSON(t, tsURL+"/api/add_share_kyou_list_info", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddShareKyouListInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add share kyou list info response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add share kyou list info errors: %+v", addResp.Errors)
	}
	return info
}

// addSecondAccount は共有の所有者検証テスト用に、adminとは別の一般アカウントを1つ作る。
// prepareLoginReadyAccount は既存アカウントにパスワードを設定するだけなので、
// その準備としてDAOへ直接登録する。
func addSecondAccount(t *testing.T, gkillAPI *GkillServerAPI, userID string) {
	t.Helper()

	ok, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(context.Background(), &account.Account{
		UserID:   userID,
		IsAdmin:  false,
		IsEnable: true,
	})
	if err != nil {
		t.Fatalf("AddAccount(%s) failed: %v", userID, err)
	}
	if !ok {
		t.Fatalf("AddAccount(%s) returned false", userID)
	}
}

// getSharedKyous は共有エンドポイントを「セッションを一切送らずに」呼び出す。
func getSharedKyous(t *testing.T, tsURL, sharedID string) req_res.GetSharedKyousResponse {
	t.Helper()

	req := &req_res.GetSharedKyousRequest{
		SharedID:   sharedID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_shared_kyous", req)
	defer resp.Body.Close()

	var getResp req_res.GetSharedKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get shared kyous response: %v", err)
	}
	return getResp
}

// TestHandleGetSharedKyous_ReturnsOnlySharedKyous は、共有条件に一致するKyouだけが返り、
// 一致しないKyouが混ざらないことを確認する。共有ページからの情報漏洩の回帰テスト。
func TestHandleGetSharedKyous_ReturnsOnlySharedKyous(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	sharedID := addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai の記録")
	secretID := addTestKmemo(t, tsURL, sessionID, "himitsu の記録")

	// 共有する検索条件は「kyoyusuruwadai を含むもの」だけ
	shareInfo := addSharedKyouList(t, tsURL, sessionID, device,
		`{"words":["kyoyusuruwadai"],"words_and":true}`)

	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(getResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
	}
	if getResp.Title != "共有テスト" {
		t.Errorf("Title = %q, want %q", getResp.Title, "共有テスト")
	}

	foundShared := false
	for _, k := range getResp.Kyous {
		if k.ID == sharedID {
			foundShared = true
		}
		if k.ID == secretID {
			t.Error("共有条件に一致しないKyouが共有ページから取得できてしまっている")
		}
	}
	if !foundShared {
		t.Error("共有条件に一致するKyouが取得できていない")
	}
}

// clientQueryJSON は画面が保存する形の検索条件。入力した語は keywords にだけ入っていて、
// words / not_words は「ワードを使う」ことを表す空配列になっている。
const clientQueryJSON = `{"query_id":"column-1","keywords":"kyoyusuruwadai -jogai","words":[],"not_words":[],"words_and":false}`

// TestHandleGetSharedKyous_AppliesKeywordsOfClientQuery は、画面でワードで絞った一覧を共有したとき、
// 共有ページも同じワードで絞られることを確認する。
// 画面の条件をそのまま読むと「ワードの条件なし」になり、見えていなかった記録まで公開される。
func TestHandleGetSharedKyous_AppliesKeywordsOfClientQuery(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	sharedID := addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai の記録")
	addTestKmemo(t, tsURL, sessionID, "himitsu の記録")
	addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai だが jogai の記録")

	shareInfo := addSharedKyouList(t, tsURL, sessionID, device, clientQueryJSON)
	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(getResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
	}
	if len(getResp.Kyous) != 1 || getResp.Kyous[0].ID != sharedID {
		t.Errorf("共有ページの記録が %d 件, want 条件に合う1件だけ（ワードの条件が外れている）", len(getResp.Kyous))
	}
	if len(getResp.Kmemos) != 1 {
		t.Errorf("共有ページの本文が %d 件, want 1", len(getResp.Kmemos))
	}
}

// TestCollectSharedIDFFilePaths_AppliesKeywordsOfClientQuery は、共有ページのファイル配信が
// 一覧と同じワードで絞られることを確認する。一覧だけ直すと、一覧に出ない記録のファイルを取れてしまう。
func TestCollectSharedIDFFilePaths_AppliesKeywordsOfClientQuery(t *testing.T) {
	_, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	ctx := context.Background()
	repositories, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	contentDir := filepath.Join(gkill_options.GkillHomeDir, "datas", "directory_dir")
	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.Local)
	for _, fileName := range []string{"kyoyusuruwadai.txt", "himitsu.txt", "kyoyusuruwadai_jogai.txt"} {
		if err := os.WriteFile(filepath.Join(contentDir, fileName), []byte("sample"), 0o644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
		if err := repositories.WriteIDFKyouRep.AddIDFKyouInfo(ctx, reps.IDFKyou{
			ID: GenerateNewID(), TargetFile: fileName, RelatedTime: now,
			CreateTime: now, CreateApp: "test", CreateDevice: device, CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateDevice: device, UpdateUser: "admin",
		}); err != nil {
			t.Fatalf("AddIDFKyouInfo failed: %v", err)
		}
	}
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	collect := func(findQueryJSON string) []string {
		t.Helper()
		allowed, err := gkillAPI.collectSharedIDFFilePaths(ctx, &share_kyou_info.ShareKyouInfo{
			UserID: "admin", Device: device, ViewType: "kyou",
			FindQueryJSON: share_kyou_info.JSONString(findQueryJSON),
		}, repositories)
		if err != nil {
			t.Fatalf("collectSharedIDFFilePaths failed: %v", err)
		}
		files := []string{}
		for _, paths := range allowed {
			for relPath := range paths {
				files = append(files, relPath)
			}
		}
		slices.Sort(files)
		return files
	}

	// 条件なしで3件とも見えていることを先に確かめる（記録が足せていないのに「絞れた」と見えるのを防ぐ）
	if got := collect(`{}`); len(got) != 3 {
		t.Fatalf("条件なしの共有で許可されるファイル = %v, want 3件", got)
	}
	if got, want := collect(clientQueryJSON), []string{"kyoyusuruwadai.txt"}; !slices.Equal(got, want) {
		t.Errorf("許可されるファイル = %v, want %v（一覧に出ない記録のファイルまで配っている）", got, want)
	}
}

// TestHandleGetSharedKyous_UnknownShareIDReturnsError は、存在しない共有IDが
// 総当たりされても何も返らないことを確認する。
func TestHandleGetSharedKyous_UnknownShareIDReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	addTestKmemo(t, tsURL, sessionID, "誰にも共有していない記録")

	for _, sharedID := range []string{"", "not-a-real-share-id", GenerateNewID()} {
		t.Run("shared_id="+sharedID, func(t *testing.T) {
			getResp := getSharedKyous(t, tsURL, sharedID)
			if len(getResp.Errors) == 0 {
				t.Error("未知の共有IDでエラーにならなかった")
			}
			if len(getResp.Kyous) != 0 {
				t.Errorf("未知の共有IDでKyouが %d 件返っている", len(getResp.Kyous))
			}
		})
	}
}

// TestHandleGetSharedKyous_RevokedShareIsNotAccessible は、共有を取り消したあと
// 同じURLで取得できなくなることを確認する。
func TestHandleGetSharedKyous_RevokedShareIsNotAccessible(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai の記録")
	shareInfo := addSharedKyouList(t, tsURL, sessionID, device,
		`{"words":["kyoyusuruwadai"],"words_and":true}`)

	// 取り消し前は取得できる
	before := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(before.Errors) > 0 {
		t.Fatalf("取り消し前の取得でエラー: %+v", before.Errors)
	}

	deleteReq := &req_res.DeleteShareKyouListInfoRequest{
		SessionID:         sessionID,
		LocaleName:        "en",
		ShareKyouListInfo: shareInfo,
	}
	resp := postJSON(t, tsURL+"/api/delete_share_kyou_list_infos", deleteReq)
	defer resp.Body.Close()

	var deleteResp req_res.DeleteShareKyouListInfosResponse
	if err := json.NewDecoder(resp.Body).Decode(&deleteResp); err != nil {
		t.Fatalf("decode delete share kyou list infos response: %v", err)
	}
	if len(deleteResp.Errors) > 0 {
		t.Fatalf("delete share kyou list infos errors: %+v", deleteResp.Errors)
	}

	after := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(after.Errors) == 0 {
		t.Error("共有を取り消したあとも共有ページから取得できてしまっている")
	}
	if len(after.Kyous) != 0 {
		t.Errorf("共有取り消し後にKyouが %d 件返っている", len(after.Kyous))
	}
}

// TestHandleGetSharedKyous_ZeroMatchDoesNotReturnEverything は、共有条件に一致するKyouが
// 1件も無いとき、共有ページが利用者の記録を丸ごと返してしまわないことを確認する。
//
// ハンドラは Kyou 本体を検索したあと、型ごとの実体（Kmemo/TimeIs/…）を引き直すために
// 検索結果のIDでもう一度絞り込む。0件のときは IDs に nil（＝ID絞り込みなし）を入れており、
// 非nilの空スライス [] を入れた場合の「明示的に0件」とは意味が違う。
// つまり0件時の実体取得は共有条件そのもの（ここではキーワード）だけが防御になるので、
// 公開エンドポイントから記録が漏れないことをここで固定する。
func TestHandleGetSharedKyous_ZeroMatchDoesNotReturnEverything(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	secretIDs := []string{
		addTestKmemo(t, tsURL, sessionID, "himitsu1 の記録"),
		addTestKmemo(t, tsURL, sessionID, "himitsu2 の記録"),
	}

	// どの記録にも含まれない語を共有条件にする＝共有対象0件
	shareInfo := addSharedKyouList(t, tsURL, sessionID, device,
		`{"words":["zettainihittoshinaigo"],"words_and":true}`)

	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(getResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
	}

	if len(getResp.Kyous) != 0 {
		t.Errorf("共有条件に一致するKyouが無いのに %d 件返っている", len(getResp.Kyous))
	}
	if len(getResp.Kmemos) != 0 {
		t.Errorf("共有対象0件なのにKmemoの実体が %d 件返っている（ID絞り込みが外れて全件取得になっている）", len(getResp.Kmemos))
	}
	for _, kmemo := range getResp.Kmemos {
		for _, secretID := range secretIDs {
			if kmemo.ID == secretID {
				t.Errorf("共有していない記録 %s が公開エンドポイントから取得できてしまっている", secretID)
			}
		}
	}
	// 他の型の実体も同様に空でなければならない
	if len(getResp.KCs) != 0 || len(getResp.TimeIss) != 0 || len(getResp.Mis) != 0 ||
		len(getResp.Nlogs) != 0 || len(getResp.Lantanas) != 0 || len(getResp.URLogs) != 0 ||
		len(getResp.IDFKyous) != 0 || len(getResp.ReKyous) != 0 || len(getResp.GitCommitLogs) != 0 {
		t.Errorf("共有対象0件なのに実体データが返っている: kcs=%d timeiss=%d mis=%d nlogs=%d lantanas=%d urlogs=%d idf_kyous=%d rekyous=%d git_commit_logs=%d",
			len(getResp.KCs), len(getResp.TimeIss), len(getResp.Mis), len(getResp.Nlogs),
			len(getResp.Lantanas), len(getResp.URLogs), len(getResp.IDFKyous),
			len(getResp.ReKyous), len(getResp.GitCommitLogs))
	}
}

// TestHandleGetSharedKyous_ZeroMatchByTagDoesNotLeakEntities は、共有条件が
// キーワード以外（タグ）で0件になったときも実体データが漏れないことを確認する。
//
// 実体取得（FindKmemo 等）はタグ・打刻・実行中といった条件を解釈しないため、
// Kyou の検索が0件でも「ID絞り込みが無い」状態で実体を引くと全件返ってしまう。
// キーワード条件のときは実体取得側も同じ語で絞られるので偶然0件になり、
// この問題は表に出ない。/api/get_shared_kyous は認証不要なので、
// 共有IDを知っているだけの第三者に共有していない記録の本文が渡ることになる。
func TestHandleGetSharedKyous_ZeroMatchByTagDoesNotLeakEntities(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	addTestKmemo(t, tsURL, sessionID, "himitsu1 の記録")
	addTestKmemo(t, tsURL, sessionID, "himitsu2 の記録")

	for _, testCase := range []struct {
		name          string
		findQueryJSON string
	}{
		{
			// どの記録にも付いていないタグ。Kyou検索は0件になるが、
			// 実体取得はタグ条件を解釈しないので絞り込めない
			name:          "存在しないタグ",
			findQueryJSON: `{"tags":["zettainitsuitenaitag"],"tags_and":true}`,
		},
		{
			// 非nilの空配列は「明示的に0件指定」。ID絞り込みで上書きされてはいけない
			name:          "IDを空配列で明示指定",
			findQueryJSON: `{"ids":[]}`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			shareInfo := addSharedKyouList(t, tsURL, sessionID, device, testCase.findQueryJSON)

			getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
			if len(getResp.Errors) > 0 {
				t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
			}

			if len(getResp.Kyous) != 0 {
				t.Errorf("共有条件に一致するKyouが無いのに %d 件返っている", len(getResp.Kyous))
			}
			if len(getResp.Kmemos) != 0 {
				t.Errorf("共有対象0件なのにKmemoの実体が %d 件返っている（認証不要の公開エンドポイントからの漏洩）", len(getResp.Kmemos))
			}
		})
	}
}

// 以下3本は共有情報の「所有者」の扱いを固定する。
// 共有の閲覧側 /api/get_shared_kyous は認証不要で、保存されたレコードの user_id を
// そのまま使って対象ユーザーのリポジトリを開く。つまり誰の共有として保存されるかが
// そのままアクセス範囲になるため、作成・更新・削除の3経路すべてで
// 「セッションの利用者以外の共有には触れない」ことを担保する必要がある。

// TestHandleAddShareKyouListInfo_IgnoresRequestUserID は、リクエスト本文で
// 他人のuser_idを指定しても、その人のライフログを共有できないことを確認する。
func TestHandleAddShareKyouListInfo_IgnoresRequestUserID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	adminSession := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	// adminのライフログを1件用意する
	secretID := addTestKmemo(t, tsURL, adminSession, "himitsu の記録")

	// 別の一般ユーザーでログインし、user_id に admin を詐称した共有を作る
	addSecondAccount(t, gkillAPI, "attacker")
	attackerSession := loginAndGetSession(t, tsURL, gkillAPI, "attacker", passwordHash)

	shareID := GenerateNewID()
	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:  attackerSession,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:          shareID,
			UserID:           "admin", // ← 詐称。セッションはattacker
			Device:           device,
			ShareTitle:       "詐称共有",
			FindQueryJSON:    share_kyou_info.JSONString(`{}`),
			ViewType:         "kyou",
			IsShareWithTags:  true,
			IsShareWithTexts: true,
		},
	}
	resp := postJSON(t, tsURL+"/api/add_share_kyou_list_info", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddShareKyouListInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add share kyou list info response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add share kyou list info errors: %+v", addResp.Errors)
	}

	// 保存された所有者がセッション側になっていること
	stored, err := gkillAPI.GkillDAOManager.ConfigDAOs.ShareKyouInfoDAO.GetKyouShareInfo(context.Background(), shareID)
	if err != nil {
		t.Fatalf("GetKyouShareInfo failed: %v", err)
	}
	if stored == nil {
		t.Fatal("共有情報が保存されていない")
	}
	if stored.UserID != "attacker" {
		t.Errorf("保存された共有の UserID = %q, want %q（リクエスト本文のuser_idが採用されている）", stored.UserID, "attacker")
	}

	// 共有ページから他ユーザーのKyouが取得できないこと。
	// attackerにリポジトリが無くエラーになる場合もあるので、漏洩の有無だけを見る。
	getResp := getSharedKyous(t, tsURL, shareID)
	for _, k := range getResp.Kyous {
		if k.ID == secretID {
			t.Fatal("他ユーザーのKyouが共有ページから取得できてしまっている")
		}
	}
}

// TestHandleUpdateShareKyouListInfo_OtherUsersShareIsRejected は、共有IDを知っているだけの
// 別ユーザーが共有条件を書き換えられないことを確認する。
func TestHandleUpdateShareKyouListInfo_OtherUsersShareIsRejected(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	adminSession := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	secretID := addTestKmemo(t, tsURL, adminSession, "himitsu の記録")
	addTestKmemo(t, tsURL, adminSession, "kyoyusuruwadai の記録")

	// admin が「kyoyusuruwadai を含むもの」だけを共有する
	shareInfo := addSharedKyouList(t, tsURL, adminSession, device,
		`{"words":["kyoyusuruwadai"],"words_and":true}`)

	// 別ユーザーが同じ共有IDに対して、全件が返る条件へ広げようとする
	addSecondAccount(t, gkillAPI, "attacker")
	attackerSession := loginAndGetSession(t, tsURL, gkillAPI, "attacker", passwordHash)

	widened := *shareInfo
	widened.FindQueryJSON = share_kyou_info.JSONString(`{}`)
	updateReq := &req_res.UpdateShareKyouListInfoRequest{
		SessionID:         attackerSession,
		LocaleName:        "en",
		ShareKyouListInfo: &widened,
	}
	resp := postJSON(t, tsURL+"/api/update_share_kyou_list_info", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateShareKyouListInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update share kyou list info response: %v", err)
	}
	if len(updateResp.Errors) == 0 {
		t.Error("他ユーザーの共有を更新できてしまっている")
	}

	// 共有条件が広がっていないこと
	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	for _, k := range getResp.Kyous {
		if k.ID == secretID {
			t.Fatal("共有条件が第三者に書き換えられ、共有対象外のKyouが漏れている")
		}
	}
}

// TestHandleDeleteShareKyouListInfos_OtherUsersShareIsRejected は、共有IDを知っているだけの
// 別ユーザーが共有を取り消せないことを確認する。
func TestHandleDeleteShareKyouListInfos_OtherUsersShareIsRejected(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	adminSession := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	addTestKmemo(t, tsURL, adminSession, "kyoyusuruwadai の記録")
	shareInfo := addSharedKyouList(t, tsURL, adminSession, device,
		`{"words":["kyoyusuruwadai"],"words_and":true}`)

	addSecondAccount(t, gkillAPI, "attacker")
	attackerSession := loginAndGetSession(t, tsURL, gkillAPI, "attacker", passwordHash)

	deleteReq := &req_res.DeleteShareKyouListInfoRequest{
		SessionID:         attackerSession,
		LocaleName:        "en",
		ShareKyouListInfo: shareInfo,
	}
	resp := postJSON(t, tsURL+"/api/delete_share_kyou_list_infos", deleteReq)
	defer resp.Body.Close()

	var deleteResp req_res.DeleteShareKyouListInfosResponse
	if err := json.NewDecoder(resp.Body).Decode(&deleteResp); err != nil {
		t.Fatalf("decode delete share kyou list infos response: %v", err)
	}
	if len(deleteResp.Errors) == 0 {
		t.Error("他ユーザーの共有を取り消せてしまっている")
	}

	// 共有が残っていること（所有者本人からは引き続き見える）
	after := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(after.Errors) > 0 {
		t.Errorf("第三者の削除要求で共有が消えている: %+v", after.Errors)
	}
}

// ここから下は、共有の収集を kyou_bundle_collector.go へ切り出して
// 「HTML で出力」と共用するための準備。切り出すときに書き漏らしてもエラーが出ないもの
// （共有範囲のフラグ・ViewType の分岐）を、切り出す前に固定しておく。

// TestHandleGetSharedKyous_AttachedDatasFollowShareFlags は、付随データが
// 共有範囲のフラグに従うことを確認する。false にしたのに返ると、共有していない
// タグ名や本文がそのまま第三者へ出る。
func TestHandleGetSharedKyous_AttachedDatasFollowShareFlags(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	kyouID := addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai の記録")
	addTestTagTo(t, tsURL, sessionID, kyouID, "TagA")
	addTestTextTo(t, tsURL, sessionID, kyouID, "hunzuidenotekisuto")

	const findQueryJSON = `{"words":["kyoyusuruwadai"],"words_and":true}`

	shareOn := addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON,
		func(info *req_res.ShareKyouListInfo) {
			info.IsShareWithTags = true
			info.IsShareWithTexts = true
		})
	onResp := getSharedKyous(t, tsURL, shareOn.ShareID)
	if len(onResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", onResp.Errors)
	}
	if len(onResp.AttachedTags) == 0 {
		t.Error("共有するはずのタグが返っていない")
	}
	if len(onResp.AttachedTexts) == 0 {
		t.Error("共有するはずの付随テキストが返っていない")
	}

	shareOff := addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON,
		func(info *req_res.ShareKyouListInfo) {
			info.IsShareWithTags = false
			info.IsShareWithTexts = false
		})
	offResp := getSharedKyous(t, tsURL, shareOff.ShareID)
	if len(offResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", offResp.Errors)
	}
	if len(offResp.AttachedTags) != 0 {
		t.Errorf("共有しない設定なのにタグが %d 件返っている", len(offResp.AttachedTags))
	}
	if len(offResp.AttachedTexts) != 0 {
		t.Errorf("共有しない設定なのに付随テキストが %d 件返っている", len(offResp.AttachedTexts))
	}
	if len(offResp.Kyous) == 0 {
		t.Error("付随データを共有しない設定で、記録まで消えている")
	}
}

// TestHandleGetSharedKyous_MiViewDoesNotReturnOtherTypedDatas は、ViewType が "mi" の
// 共有で Mi 以外の型別データを引かないことを確認する。
func TestHandleGetSharedKyous_MiViewDoesNotReturnOtherTypedDatas(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	addTestKmemo(t, tsURL, sessionID, "kyoyusuruwadai の記録")

	shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device,
		`{"words":["kyoyusuruwadai"],"words_and":true}`,
		func(info *req_res.ShareKyouListInfo) {
			info.ViewType = "mi"
		})

	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(getResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
	}
	if getResp.ViewType != "mi" {
		t.Errorf("ViewType = %q, want %q", getResp.ViewType, "mi")
	}
	if len(getResp.Kmemos) != 0 {
		t.Errorf("mi の共有で Kmemo が %d 件返っている", len(getResp.Kmemos))
	}
}

// TestHandleGetSharedKyous_ReturnsMiReKyou は、「タスクにする」で作った記録の中身
// （ボード名・日時）が、どちらの画面の共有でも返ることを確認する。
// 行（Kyous）だけ返して中身を返さないと、共有ページにはその行が空のまま表示される。
func TestHandleGetSharedKyous_ReturnsMiReKyou(t *testing.T) {
	for _, viewType := range []string{"rykv", "mi"} {
		t.Run(viewType, func(t *testing.T) {
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
			device, err := gkillAPI.GetDevice()
			if err != nil {
				t.Fatalf("GetDevice failed: %v", err)
			}

			kmemoID := addTestKmemo(t, tsURL, sessionID, "sansyousaki の記録")
			mirekyouID := addTestMiReKyou(t, tsURL, sessionID, kmemoID, "TestBoard")

			shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, `{"for_mi":true,"include_create_mi":true}`,
				func(info *req_res.ShareKyouListInfo) { info.ViewType = viewType })

			getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
			if len(getResp.Errors) > 0 {
				t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
			}
			if !slices.ContainsFunc(getResp.Kyous, func(kyou reps.Kyou) bool { return kyou.ID == mirekyouID }) {
				t.Fatal("リポストタスクの行が共有に入っていない（テストの前提）")
			}
			if len(getResp.MiReKyous) != 1 || getResp.MiReKyous[0].ID != mirekyouID || getResp.MiReKyous[0].BoardName != "TestBoard" {
				t.Errorf("MiReKyous = %+v, want 作ったリポストタスク1件", getResp.MiReKyous)
			}
			// 参照先は条件に合っていないので、中身を渡さない
			if len(getResp.Kmemos) != 0 {
				t.Errorf("共有の条件に合わない参照先の本文が %d 件返っている", len(getResp.Kmemos))
			}
		})
	}
}

// TestHandleGetSharedKyous_AttachedTimeIssAreNotDuplicated は、実行中だった打刻が
// 重複して返らないことを確認する。
//
// 期間を指定した共有では収集クエリが3本走る（期間そのもの・開始時刻に実行中・
// 終了時刻に実行中）。積む場所がそのループの内側にあると、同じ打刻が最大3回返る。
func TestHandleGetSharedKyous_AttachedTimeIssAreNotDuplicated(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	start := time.Date(2024, 1, 15, 10, 0, 0, 0, time.Local)
	end := time.Date(2024, 1, 15, 11, 0, 0, 0, time.Local)
	addTestTimeIsWithPeriod(t, tsURL, sessionID, "uchiawase", start, &end)
	addTestKmemoWithRelatedTime(t, tsURL, sessionID, "kyoyusuruwadai の記録",
		time.Date(2024, 1, 15, 10, 30, 0, 0, time.Local))

	findQueryJSON := `{"calendar_start_time":"` + start.Format(time.RFC3339Nano) +
		`","calendar_end_time":"` + end.Format(time.RFC3339Nano) + `"}`
	shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON,
		func(info *req_res.ShareKyouListInfo) {
			info.IsShareWithTimeIss = true
		})

	getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
	if len(getResp.Errors) > 0 {
		t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
	}

	seenKyou := map[string]int{}
	for _, kyou := range getResp.AttachedTimeIsKyous {
		seenKyou[kyou.ID]++
	}
	for id, count := range seenKyou {
		if count != 1 {
			t.Errorf("実行中の打刻の記録が %d 回返っている（id = %s）", count, id)
		}
	}

	seenTimeIs := map[string]int{}
	for _, timeis := range getResp.AttachedTimeIss {
		seenTimeIs[timeis.ID]++
	}
	for id, count := range seenTimeIs {
		if count != 1 {
			t.Errorf("実行中の打刻が %d 回返っている（id = %s）", count, id)
		}
	}
}
