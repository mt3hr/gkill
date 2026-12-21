package gkill_server_api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 「タスク時間のみ共有に含める」をオンにした共有は、タスクの日時だけを返す。
// 画面で隠すのではなくサーバの応答に入れない（/api/get_shared_kyous は共有IDだけで誰でも呼べるので、
// 応答に入っていれば画面に出していなくても読める）。
// documents/adr/0719-time-only-share-is-redacted-on-server.md

// getSharedKyousRawBody は共有の応答を、型に直さず文字列のまま返す。
// 型に直すと、受け取る側の型に無い欄へ入った題名を見落とす。
func getSharedKyousRawBody(t *testing.T, tsURL string, sharedID string) string {
	t.Helper()
	resp := postJSON(t, tsURL+"/api/get_shared_kyous", &req_res.GetSharedKyousRequest{SharedID: sharedID, LocaleName: "en"})
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read shared kyous response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	return string(body)
}

func TestHandleGetSharedKyous_TimeOnlyReturnsOnlyTaskTimes(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		for _, viewType := range []string{"rykv", "mi"} {
			name := viewType + "/cache_off"
			if cacheInMemory {
				name = viewType + "/cache_on"
			}
			t.Run(name, func(t *testing.T) {
				if cacheInMemory {
					useCacheInMemory(t)
				}
				tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
				defer cleanup()
				sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
				device, err := gkillAPI.GetDevice()
				if err != nil {
					t.Fatalf("GetDevice failed: %v", err)
				}

				limitTime := time.Date(2026, 9, 1, 18, 0, 0, 0, time.Local)
				miID := addTestMiForMCP(t, tsURL, sessionID, "himitsu-title", "himitsu-board", &limitTime)
				kmemoID := addTestKmemo(t, tsURL, sessionID, "himitsu-kmemo")
				miReKyouID := addTestMiReKyou(t, tsURL, sessionID, kmemoID, "himitsu-rekyou-board")
				addTestReKyou(t, tsURL, sessionID, kmemoID)
				addTestNlog(t, tsURL, sessionID, "himitsu-nlog", "himitsu-shop", "480")
				addTestTimeIsWithPeriod(t, tsURL, sessionID, "himitsu-timeis", limitTime.Add(-time.Hour), nil)
				addTestTagTo(t, tsURL, sessionID, miID, "himitsu-tag")
				addTestTextTo(t, tsURL, sessionID, miID, "himitsu-text")
				writeMapFilterTestGPX(t, []mapFilterTestPoint{{at: limitTime, latitude: 35.5, longitude: 139.5}})

				// ほかの「含める」もすべてオンにした共有。オンでも送らない
				shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, `{}`, func(info *req_res.ShareKyouListInfo) {
					info.ViewType = viewType
					info.IsShareTimeOnly = true
					info.IsShareWithTags = true
					info.IsShareWithTexts = true
					info.IsShareWithTimeIss = true
					info.IsShareWithLocations = true
				})

				body := getSharedKyousRawBody(t, tsURL, shareInfo.ShareID)
				if strings.Contains(body, "himitsu") {
					t.Errorf("題名・ボード名・ほかの記録・タグ・テキストのどれかが応答に入っている: %s", body)
				}
				if strings.Contains(body, kmemoID) {
					t.Error("リポストタスクが指している記録の ID が応答に入っている")
				}

				getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
				if len(getResp.Errors) != 0 {
					t.Fatalf("get shared kyous errors: %+v", getResp.Errors)
				}
				rows := map[string]int{}
				for _, kyou := range getResp.Kyous {
					rows[kyou.ID]++
					if !strings.HasPrefix(kyou.DataType, "mi_") {
						t.Errorf("DataType = %q の行が入っている, want タスクの行だけ", kyou.DataType)
					}
					if kyou.RepName != "" || kyou.CreateUser != "" || kyou.CreateDevice != "" || kyou.CreateApp != "" {
						t.Errorf("保管場所・利用者・端末・アプリの名前が入っている: %+v", kyou)
					}
				}
				if rows[miID] == 0 || rows[miReKyouID] == 0 || len(rows) != 2 {
					t.Errorf("行の ID = %v, want タスクとリポストタスクの2つだけ", rows)
				}
				mis := map[string]reps.Mi{}
				for _, mi := range getResp.Mis {
					mis[mi.ID] = mi
				}
				if len(getResp.Mis) != 2 {
					t.Errorf("Mis = %d 件, want 2", len(getResp.Mis))
				}
				for id, mi := range mis {
					if mi.Title != "Scheduled" || mi.BoardName != "Scheduled" {
						t.Errorf("id = %s の題名 = %q ボード = %q, want どちらも予定ありの文言", id, mi.Title, mi.BoardName)
					}
				}
				if got := mis[miID].LimitTime; got == nil || !got.Equal(limitTime) {
					t.Errorf("期限 = %v, want %v（日時は残す）", got, limitTime)
				}
				for typeName, count := range map[string]int{
					"Kmemos": len(getResp.Kmemos), "Nlogs": len(getResp.Nlogs), "TimeIss": len(getResp.TimeIss),
					"ReKyous": len(getResp.ReKyous), "MiReKyous": len(getResp.MiReKyous), "GPSLogs": len(getResp.GPSLogs),
					"AttachedTags": len(getResp.AttachedTags), "AttachedTexts": len(getResp.AttachedTexts),
					"AttachedTimeIss": len(getResp.AttachedTimeIss), "AttachedTimeIsKyous": len(getResp.AttachedTimeIsKyous),
				} {
					if count != 0 {
						t.Errorf("%s が %d 件入っている, want 0", typeName, count)
					}
				}
			})
		}
	}
}

// TestHandleGetSharedKyous_TimeOnlyHidesCompletion は、済ませたタスクが「済み」だと分からないことと、
// 済ませた時刻の行のせいで同じタスクが作成の行を2つ持たないことを確認する。
func TestHandleGetSharedKyous_TimeOnlyHidesCompletion(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	createTime := time.Date(2026, 9, 1, 9, 0, 0, 0, time.Local)
	miID := addTestCheckedMiWithTimes(t, tsURL, sessionID, "himitsu", createTime, createTime.Add(5*time.Hour))

	for _, findQueryJSON := range []string{
		`{"include_create_mi":true,"include_check_mi":true}`,
		`{"include_check_mi":true}`,
	} {
		shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON, func(info *req_res.ShareKyouListInfo) {
			info.IsShareTimeOnly = true
		})
		getResp := getSharedKyous(t, tsURL, shareInfo.ShareID)
		if len(getResp.Kyous) != 1 {
			t.Fatalf("%s: 行 = %d 件, want 1: %+v", findQueryJSON, len(getResp.Kyous), getResp.Kyous)
		}
		if row := getResp.Kyous[0]; row.ID != miID || row.DataType != "mi_create" || !row.RelatedTime.Equal(createTime) {
			t.Errorf("%s: 行 = %+v, want 作成の行（済ませた時刻を出さない）", findQueryJSON, row)
		}
		for _, mi := range getResp.Mis {
			if mi.IsChecked {
				t.Errorf("%s: 済みかどうかが応答に入っている", findQueryJSON)
			}
		}
	}
}

// TestHandleFileServe_TimeOnlyShareServesNoFiles は、時間のみの共有の ID でファイルを取れないことを確認する。
// 一覧から外しても、ファイルの配信が検索条件だけを見ていれば、場所を知っている人は取れてしまう。
func TestHandleFileServe_TimeOnlyShareServesNoFiles(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	repositories, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	contentDir := filepath.Join(gkill_options.GkillHomeDir, "datas", "directory_dir")
	if err := os.WriteFile(filepath.Join(contentDir, "himitsu.txt"), []byte("himitsu"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	now := time.Date(2026, 9, 1, 10, 0, 0, 0, time.Local)
	if err := repositories.WriteIDFKyouRep.AddIDFKyouInfo(t.Context(), reps.IDFKyou{
		ID: GenerateNewID(), TargetFile: "himitsu.txt", RelatedTime: now,
		CreateTime: now, CreateApp: "test", CreateDevice: device, CreateUser: "admin",
		UpdateTime: now, UpdateApp: "test", UpdateDevice: device, UpdateUser: "admin",
	}); err != nil {
		t.Fatalf("AddIDFKyouInfo failed: %v", err)
	}
	if err := repositories.UpdateCache(t.Context()); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	const repName = "directory_dir"

	// setupTestRouter は /api/* しか登録しないので、serve.go と同じ形でファイルの配信を足す
	gkillAPI.GkillDAOManager.GetRouter().PathPrefix("/files/").HandlerFunc(
		withUserContentSecurityHeaders(gkillAPI.wrapNoAuth(gkillAPI.HandleFileServe)))

	fetch := func(isTimeOnly bool) (int, []byte) {
		t.Helper()
		shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, `{}`, func(info *req_res.ShareKyouListInfo) {
			info.IsShareTimeOnly = isTimeOnly
		})
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tsURL+"/files/"+repName+"/himitsu.txt", nil)
		if err != nil {
			t.Fatalf("NewRequest failed: %v", err)
		}
		req.AddCookie(&http.Cookie{Name: "gkill_shared_id", Value: shareInfo.ShareID})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET file failed: %v", err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read file response: %v", err)
		}
		return resp.StatusCode, body
	}
	if status, body := fetch(false); status != http.StatusOK || !bytes.Contains(body, []byte("himitsu")) {
		t.Fatalf("ふつうの共有でファイルを取れない（このテストの前提）: status = %d", status)
	}
	if status, body := fetch(true); status != http.StatusForbidden || bytes.Contains(body, []byte("himitsu")) {
		t.Errorf("時間のみの共有でファイルが返っている: status = %d", status)
	}
}

// TestHandleGetSharedKyous_LocationsWithoutPeriodStayInKyouPeriod は、期間の無い共有で、
// 位置情報が共有する記録の期間だけに絞られることを確認する。
// 絞らないと、記録を数件だけ共有したつもりでも、GPS の全期間分が相手に渡る。
func TestHandleGetSharedKyous_LocationsWithoutPeriodStayInKyouPeriod(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	day := func(d int) time.Time { return time.Date(2026, 9, d, 12, 0, 0, 0, time.Local) }
	for _, d := range []int{1, 10, 12, 20} {
		writeMapFilterTestGPX(t, []mapFilterTestPoint{{at: day(d), latitude: 35, longitude: 139}})
	}
	addTestKmemoWithRelatedTime(t, tsURL, sessionID, "kyoyusuruwadai 1", day(10).Add(3*time.Hour))
	addTestKmemoWithRelatedTime(t, tsURL, sessionID, "kyoyusuruwadai 2", day(12).Add(-3*time.Hour))

	gpsDays := func(findQueryJSON string) []int {
		t.Helper()
		shareInfo := addSharedKyouListWith(t, tsURL, sessionID, device, findQueryJSON, func(info *req_res.ShareKyouListInfo) {
			info.IsShareWithLocations = true
		})
		days := []int{}
		for _, gpsLog := range getSharedKyous(t, tsURL, shareInfo.ShareID).GPSLogs {
			days = append(days, gpsLog.RelatedTime.In(time.Local).Day())
		}
		return days
	}
	// 同じ日の別の時刻の点は入れる（記録の時刻ちょうどで切ると、その日の移動が途中で切れる）
	if got := gpsDays(`{"words":["kyoyusuruwadai"],"words_and":true}`); len(got) != 2 || got[0]+got[1] != 22 {
		t.Errorf("位置情報の日 = %v, want 10日と12日だけ", got)
	}
	if got := gpsDays(`{"words":["zettainihittoshinai"],"words_and":true}`); len(got) != 0 {
		t.Errorf("共有する記録が無いのに位置情報の日 = %v, want 無し", got)
	}
}

// TestShareFlagsSurviveSaveAndLoad は、共有の「含める」の設定が、保存して取り直しても残ることを確かめる。
// 時間のみの設定は、保存だけされて読む処理が無いまま気づかれずにいた。
func TestShareFlagsSurviveSaveAndLoad(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	setters := map[string]func(*req_res.ShareKyouListInfo){
		"時間のみ": func(info *req_res.ShareKyouListInfo) { info.IsShareTimeOnly = true },
		"タグ":   func(info *req_res.ShareKyouListInfo) { info.IsShareWithTags = true },
		"テキスト": func(info *req_res.ShareKyouListInfo) { info.IsShareWithTexts = true },
		"打刻":   func(info *req_res.ShareKyouListInfo) { info.IsShareWithTimeIss = true },
		"位置情報": func(info *req_res.ShareKyouListInfo) { info.IsShareWithLocations = true },
	}
	flagsOf := func(info *req_res.ShareKyouListInfo) [5]bool {
		return [5]bool{info.IsShareTimeOnly, info.IsShareWithTags, info.IsShareWithTexts, info.IsShareWithTimeIss, info.IsShareWithLocations}
	}
	for name, set := range setters {
		want := &req_res.ShareKyouListInfo{}
		set(want)
		added := addSharedKyouListWith(t, tsURL, sessionID, device, `{}`, func(info *req_res.ShareKyouListInfo) {
			info.IsShareTimeOnly, info.IsShareWithTags, info.IsShareWithTexts = false, false, false
			info.IsShareWithTimeIss, info.IsShareWithLocations = false, false
			set(info)
		})

		resp := postJSON(t, tsURL+"/api/get_share_kyou_list_infos", &req_res.GetShareKyouListInfosRequest{SessionID: sessionID, LocaleName: "en"})
		var listed req_res.GetShareKyouListInfosResponse
		err := json.NewDecoder(resp.Body).Decode(&listed)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		found := false
		for _, info := range listed.ShareKyouListInfos {
			if info.ShareID != added.ShareID {
				continue
			}
			found = true
			got := [5]bool{info.IsShareTimeOnly, info.IsShareWithTags, info.IsShareWithTexts, info.IsShareWithTimeIss, info.IsShareWithLocations}
			if got != flagsOf(want) {
				t.Errorf("%sだけをオンにした共有 = %v, want %v", name, got, flagsOf(want))
			}
		}
		if !found {
			t.Errorf("%sだけをオンにした共有が一覧に無い", name)
		}
	}
}

// TestHandleGetApplicationConfig_ReturnsPortForShareLinks は、共有リンクに付けるポートと TLS の有無が
// アプリケーション設定の応答に入ることを確かめる。無いと、LAN内のリンクが開けないアドレスになる。
func TestHandleGetApplicationConfig_ReturnsPortForShareLinks(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", regressionTestPasswordHash)

	resp := postJSON(t, ts.URL+"/api/get_application_config", &req_res.GetApplicationConfigRequest{SessionID: sessionID, LocaleName: "en"})
	defer resp.Body.Close()
	var got req_res.GetApplicationConfigResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ApplicationConfig == nil {
		t.Fatalf("ApplicationConfig が無い: %+v", got.Errors)
	}
	if port := got.ApplicationConfig.ServerPortSuffix; !strings.HasPrefix(port, ":") || strings.Count(port, ":") != 1 {
		t.Errorf("ServerPortSuffix = %q, want \":ポート\" の形", port)
	}
	if got.ApplicationConfig.ServerEnableTLS {
		t.Error("ServerEnableTLS = true, want false（テストの設定は TLS なし）")
	}
}
