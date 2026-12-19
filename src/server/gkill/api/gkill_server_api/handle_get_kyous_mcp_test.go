package gkill_server_api

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// HandleGetKyousMCP のペイロード構築テスト。
//
// Mi / MiReKyou / TimeIs のDataTypeはリポジトリのSQLが時刻の種類を付けるため
// (mi_create, mirekyou_limit, timeis_start ...)、型名との完全一致で分岐すると
// 全部がdefaultになりpayloadごと消える。実際にそうなっていた期間があるので、
// 「payloadが存在すること」を型ごとに固定する。

const mcpTestPasswordHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// getKyousMCP は /api/get_kyous_mcp を呼び出してレスポンスを返す。
//
// クエリを find.FindQuery 構造体ではなくmapで組んでいるのは意図的。
// MiCheckState / MiSortType の MarshalJSON が json.Marshal([]byte(s)) になっており
// Goから送るとbase64（"all" → "YWxz"）になってしまうため、構造体経由だと
// filterMiForMi のチェック状態判定に一致せず常に0件になる。
// 実際のクライアント（MCPサーバ）はただの文字列を送るので、ここでも同じ形にする。
func getKyousMCP(t *testing.T, tsURL, sessionID string, query map[string]any, extra map[string]any) req_res.GetKyousMCPResponse {
	t.Helper()

	body := map[string]any{
		"session_id":  sessionID,
		"locale_name": "en",
		"query":       query,
	}
	for k, v := range extra {
		body[k] = v
	}

	resp := postJSON(t, tsURL+"/api/get_kyous_mcp", body)
	defer resp.Body.Close()

	var mcpResp req_res.GetKyousMCPResponse
	if err := json.NewDecoder(resp.Body).Decode(&mcpResp); err != nil {
		t.Fatalf("decode get kyous mcp response: %v", err)
	}
	if len(mcpResp.Errors) > 0 {
		for _, gkillError := range mcpResp.Errors {
			t.Errorf("get kyous mcp error: %s %s", gkillError.ErrorCode, gkillError.ErrorMessage)
		}
		t.FailNow()
	}
	return mcpResp
}

// findMCPKyouByDataType は指定したdata_typeの最初の1件を返す。
func findMCPKyouByDataType(t *testing.T, kyous []req_res.KyouMCPDTO, dataType string) req_res.KyouMCPDTO {
	t.Helper()
	for _, kyou := range kyous {
		if kyou.DataType == dataType {
			return kyou
		}
	}
	gotTypes := make([]string, 0, len(kyous))
	for _, kyou := range kyous {
		gotTypes = append(gotTypes, kyou.DataType)
	}
	t.Fatalf("data_type %q のKyouが無い: got %q", dataType, gotTypes)
	return req_res.KyouMCPDTO{}
}

// mcpPayload はpayloadをmapとして取り出す。payloadが無ければテストを失敗させる。
// json.Decode を通しているのでペイロードは map[string]any になる。
func mcpPayload(t *testing.T, kyou req_res.KyouMCPDTO) map[string]any {
	t.Helper()
	if kyou.Payload == nil {
		t.Fatalf("data_type %q のpayloadが無い（switchの分岐から漏れている）", kyou.DataType)
	}
	payload, ok := kyou.Payload.(map[string]any)
	if !ok {
		t.Fatalf("payloadがオブジェクトでない: %T", kyou.Payload)
	}
	return payload
}

// miQueryForBoard はMi検索用のクエリを組む。
// 5つのinclude_*_miはMiのSELECT そのものを選ぶスイッチで、
// 全falseだとUNIONの元が無くなり0件になるので必ず立てる。
func miQueryForBoard(board, sortType string) map[string]any {
	return map[string]any{
		"for_mi":            true,
		"mi_board_name":     board,
		"mi_check_state":    "all",
		"mi_sort_type":      sortType,
		"include_create_mi": true,
		"include_check_mi":  true,
		"include_limit_mi":  true,
		"include_start_mi":  true,
		"include_end_mi":    true,
		"only_latest_data":  true,
	}
}

// addTestMiForMCP はタイトル・ボード名・期限つきのMiを1件作る。
func addTestMiForMCP(t *testing.T, tsURL, sessionID, title, board string, limitTime *time.Time) string {
	t.Helper()
	now := time.Now().Truncate(time.Second)
	miID := GenerateNewID()

	addReq := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         miID,
			Title:      title,
			IsChecked:  false,
			BoardName:  board,
			DataType:   "mi",
			LimitTime:  limitTime,
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_mi", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddMiResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add mi response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add mi errors: %+v", addResp.Errors)
	}
	return miID
}

// TestHandleGetKyousMCP_MiPayload はMiのボード名・タイトルがMCPに届くことを確認する。
// data_type が mi_create なのに switch が "mi" を見ていたため、
// payloadごと（＝ボード名もタイトルも）消えていた。
func TestHandleGetKyousMCP_MiPayload(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	limitTime := time.Now().Truncate(time.Second).Add(24 * time.Hour)
	addTestMiForMCP(t, tsURL, sessionID, "MCPにボード名を返すタスク", "mcp_mi_board", &limitTime)

	mcpResp := getKyousMCP(t, tsURL, sessionID, miQueryForBoard("mcp_mi_board", "create_time"), nil)
	if len(mcpResp.Kyous) == 0 {
		t.Fatal("Miが1件も返っていない")
	}

	kyou := findMCPKyouByDataType(t, mcpResp.Kyous, "mi_create")
	payload := mcpPayload(t, kyou)

	if payload["kind"] != "mi" {
		t.Errorf("kind = %v, want %q", payload["kind"], "mi")
	}
	if payload["title"] != "MCPにボード名を返すタスク" {
		t.Errorf("title = %v, want %q", payload["title"], "MCPにボード名を返すタスク")
	}
	if payload["board_name"] != "mcp_mi_board" {
		t.Errorf("board_name = %v, want %q", payload["board_name"], "mcp_mi_board")
	}
	if payload["is_checked"] != false {
		t.Errorf("is_checked = %v, want false", payload["is_checked"])
	}
	// related_timeはdata_typeで意味が変わるので、作成日時はpayload側で復元できる必要がある
	if _, ok := payload["create_time"]; !ok {
		t.Error("create_time が無い（related_timeはdata_typeで意味が変わるので復元できない）")
	}
	if _, ok := payload["limit_time"]; !ok {
		t.Error("limit_time が無い")
	}
}

// TestHandleGetKyousMCP_MiPayloadOnEveryProjection は
// mi_sort_type を変えて別のdata_typeになってもpayloadが付くことを確認する。
// data_typeは mi_create / mi_check / mi_limit / mi_start / mi_end と分かれるので、
// 1つだけ通しても他が欠けている状態を見逃す。
func TestHandleGetKyousMCP_MiPayloadOnEveryProjection(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	limitTime := time.Now().Truncate(time.Second).Add(24 * time.Hour)
	addTestMiForMCP(t, tsURL, sessionID, "種類ごとのタスク", "inbox", &limitTime)

	tests := []struct {
		sortType     string
		wantDataType string
	}{
		{"create_time", "mi_create"},
		{"limit_time", "mi_limit"},
	}

	for _, tt := range tests {
		t.Run(tt.sortType, func(t *testing.T) {
			mcpResp := getKyousMCP(t, tsURL, sessionID, miQueryForBoard("inbox", tt.sortType), nil)
			kyou := findMCPKyouByDataType(t, mcpResp.Kyous, tt.wantDataType)
			payload := mcpPayload(t, kyou)
			if payload["kind"] != "mi" {
				t.Errorf("kind = %v, want %q", payload["kind"], "mi")
			}
			if payload["title"] != "種類ごとのタスク" {
				t.Errorf("title = %v, want %q", payload["title"], "種類ごとのタスク")
			}
		})
	}
}

// TestHandleGetKyousMCP_MiReKyouPayload は既存Kyouをタスク化したもの（MiReKyou）に
// payloadが付くことを確認する。MiReKyouはタイトルを持たないので、
// 中身を引くための target_id が返ることが要件。
func TestHandleGetKyousMCP_MiReKyouPayload(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	targetID := addTestKmemo(t, tsURL, sessionID, "タスク化されたメモ")
	addTestMiReKyou(t, tsURL, sessionID, targetID, "mcp_mirekyou_board")

	mcpResp := getKyousMCP(t, tsURL, sessionID, miQueryForBoard("mcp_mirekyou_board", "create_time"), nil)
	kyou := findMCPKyouByDataType(t, mcpResp.Kyous, "mirekyou_create")
	payload := mcpPayload(t, kyou)

	if payload["kind"] != "mirekyou" {
		t.Errorf("kind = %v, want %q", payload["kind"], "mirekyou")
	}
	if payload["target_id"] != targetID {
		t.Errorf("target_id = %v, want %q", payload["target_id"], targetID)
	}
	if payload["board_name"] != "mcp_mirekyou_board" {
		t.Errorf("board_name = %v, want %q", payload["board_name"], "mcp_mirekyou_board")
	}
}

// TestHandleGetKyousMCP_TimeIsPayload はTimeIsのタイトル・開始時刻が返ることを確認する。
// data_type が timeis_start / timeis_end なのに switch が "timeis" を見ていたため消えていた。
func TestHandleGetKyousMCP_TimeIsPayload(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	now := time.Now().Truncate(time.Second)
	timeisID := GenerateNewID()
	addReq := &req_res.AddTimeIsRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID:         timeisID,
			Title:      "MCP向けの作業",
			StartTime:  now,
			EndTime:    nil,
			DataType:   "timeis",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_timeis", addReq)
	defer resp.Body.Close()
	var addResp req_res.AddTimeIsResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add timeis response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add timeis errors: %+v", addResp.Errors)
	}

	mcpResp := getKyousMCP(t, tsURL, sessionID, map[string]any{
		"only_latest_data":   true,
		"include_end_timeis": true,
	}, nil)

	kyou := findMCPKyouByDataType(t, mcpResp.Kyous, "timeis_start")
	payload := mcpPayload(t, kyou)

	if payload["kind"] != "timeis" {
		t.Errorf("kind = %v, want %q", payload["kind"], "timeis")
	}
	if payload["title"] != "MCP向けの作業" {
		t.Errorf("title = %v, want %q", payload["title"], "MCP向けの作業")
	}
	if _, ok := payload["start_time"]; !ok {
		t.Error("start_time が無い")
	}
}

// TestHandleGetKyousMCP_ReKyouPayload は再投稿（ReKyou）に
// 元Kyouを引くための target_id が返ることを確認する。
func TestHandleGetKyousMCP_ReKyouPayload(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := addTestKmemo(t, tsURL, sessionID, "再投稿されるメモ")

	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ReKyou: reps.ReKyou{
			ID:          GenerateNewID(),
			TargetID:    kmemoID,
			DataType:    "re_kyou",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	defer resp.Body.Close()
	var addResp req_res.AddReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add rekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add rekyou errors: %+v", addResp.Errors)
	}

	mcpResp := getKyousMCP(t, tsURL, sessionID, map[string]any{"only_latest_data": true}, nil)
	kyou := findMCPKyouByDataType(t, mcpResp.Kyous, "rekyou")
	payload := mcpPayload(t, kyou)

	if payload["kind"] != "rekyou" {
		t.Errorf("kind = %v, want %q", payload["kind"], "rekyou")
	}
	if payload["target_id"] != kmemoID {
		t.Errorf("target_id = %v, want %q", payload["target_id"], kmemoID)
	}
}

// TestHandleGetKyousMCP_IDAndRepNameAlwaysPresent は id / rep_name が常時入ることを固定する。
// 旧v1は include_id / include_rep_name の要求フラグ制だったが、AIクライアントの
// 追撃クエリ(query.ids / query.reps / プラグイン本文取得 / 更新系)は両方を前提とし、
// フラグの立て忘れが通信を1回増やしていたため v2 で常時付与へ変えた（ADR-0604）。
// 旧フラグを送っても無害に無視されることも固定する。
//
// **キャッシュONでも必ず実行すること。**
// leaf repはREP_NAME列を持たず読むときにGo側が自分の名前を入れるので、
// キャッシュOFFではRepNameが空になりようがない。
// 一方キャッシュrepはREP_NAME列を持ち、書き込み時に渡された値をそのままINSERTするので、
// 「追加直後だけrep_nameが空」という不具合はキャッシュONでしか再現しない。
// デフォルト(--cache_in_memory=true)は本番と同じキャッシュONの側なので、
// OFFだけで実行しているとこの回帰を丸ごと見逃す（実際に見逃していた）。
func TestHandleGetKyousMCP_IDAndRepNameAlwaysPresent(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

			addTestKmemo(t, tsURL, sessionID, "rep_nameの確認用メモ")

			query := map[string]any{"only_latest_data": true}

			res := getKyousMCP(t, tsURL, sessionID, query, nil)
			if len(res.Kyous) == 0 {
				t.Fatal("Kyouが1件も返っていない")
			}
			for _, kyou := range res.Kyous {
				if kyou.ID == "" {
					t.Errorf("data_type %q のidが空(常時付与のはず)", kyou.DataType)
				}
				if kyou.RepName == "" {
					t.Errorf("data_type %q のrep_nameが空(常時付与のはず)", kyou.DataType)
				}
			}

			// 旧フラグは未知フィールドとして無害に無視される
			legacy := getKyousMCP(t, tsURL, sessionID, query, map[string]any{"include_rep_name": false, "include_id": false})
			if len(legacy.Kyous) == 0 || legacy.Kyous[0].ID == "" || legacy.Kyous[0].RepName == "" {
				t.Error("旧フラグ(include_id/include_rep_name)を送ると挙動が変わってしまう")
			}
		})
	}
}

// TestHandleGetKyousMCP_MixedPagePayloads は型の混ざった頁で、全件に payload が付くことを固定する。
// 型別の詳細は「そのページに出た型だけ」取得する（payloadKindOfDataType でまとめた集合）。
// まとめ方が DTO の分岐とずれると、その型の記録だけ payload が、エラーも出ずに消える。
func TestHandleGetKyousMCP_MixedPagePayloads(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := addTestKmemo(t, tsURL, sessionID, "混在頁のメモ")
	addTimeIsReq := &req_res.AddTimeIsRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID: GenerateNewID(), Title: "混在頁の作業", StartTime: now, DataType: "timeis",
			CreateTime: now, CreateApp: "test", CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	timeisResp := postJSON(t, tsURL+"/api/add_timeis", addTimeIsReq)
	timeisResp.Body.Close()
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ReKyou: reps.ReKyou{
			ID: GenerateNewID(), TargetID: kmemoID, DataType: "re_kyou", RelatedTime: now,
			CreateTime: now, CreateApp: "test", CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	reKyouResp := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	reKyouResp.Body.Close()

	mcpResp := getKyousMCP(t, tsURL, sessionID, map[string]any{"only_latest_data": true, "include_end_timeis": true}, nil)
	for _, dataType := range []string{"kmemo", "timeis_start", "rekyou"} {
		mcpPayload(t, findMCPKyouByDataType(t, mcpResp.Kyous, dataType))
	}
	for _, kyou := range mcpResp.Kyous {
		if kyou.Payload == nil {
			t.Errorf("data_type %q の payload が無い（その型の詳細を引き損ねた）", kyou.DataType)
		}
	}
}

// TestPayloadKindOfDataType は検索結果での data_type 名からペイロード種別への変換を確かめる。
// mirekyou_ を mi_ より先に判定しないと、MiReKyouがMiのペイロードとして扱われる。
func TestPayloadKindOfDataType(t *testing.T) {
	tests := []struct {
		dataType string
		want     string
	}{
		{"mi_create", "mi"},
		{"mi_check", "mi"},
		{"mi_limit", "mi"},
		{"mi_start", "mi"},
		{"mi_end", "mi"},
		{"mi", "mi"},
		{"mirekyou_create", "mirekyou"},
		{"mirekyou_check", "mirekyou"},
		{"mirekyou_limit", "mirekyou"},
		{"mirekyou_start", "mirekyou"},
		{"mirekyou_end", "mirekyou"},
		{"timeis_start", "timeis"},
		{"timeis_end", "timeis"},
		{"timeis", "timeis"},
		{"rekyou", "rekyou"},
		{"kmemo", "kmemo"},
		{"kc", "kc"},
		{"nlog", "nlog"},
		{"lantana", "lantana"},
		{"urlog", "urlog"},
		{"idf", "idf"},
		{"git_commit_log", "git_commit_log"},
		// プラグインのdata_typeはそのまま返し、呼び出し側のdefaultでrep_nameで判定する
		{"claude_conversation", "claude_conversation"},
	}

	for _, tt := range tests {
		t.Run(tt.dataType, func(t *testing.T) {
			if got := payloadKindOfDataType(tt.dataType); got != tt.want {
				t.Errorf("payloadKindOfDataType(%q) = %q, want %q", tt.dataType, got, tt.want)
			}
		})
	}
}

// TestHandleGetKyousMCP_PagingDoesNotDropSameRelatedTime は、同一RelatedTimeのかたまりが
// ページ境界で取りこぼされないことを固定する。
//
// v2の複合カーソル({RFC3339Nano}::{ID})は同一時刻のかたまりの途中からでも正確に
// 再開できるため、Limitは厳密な上限（旧v1はかたまりの終わりまで伸ばしていた。ADR-0604）。
// limit=1で全ページを回し、「全件がちょうど1回ずつ」「毎ページreturned<=limit」を見る。
// 一括取り込みのIDFやFitbitの日次指標のように同時刻が並ぶデータで現実に起きる形。
func TestHandleGetKyousMCP_PagingDoesNotDropSameRelatedTime(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	sameTime := time.Now().Truncate(time.Second).Add(-1 * time.Hour)
	wantContents := []string{}
	for i := range 3 {
		content := fmt.Sprintf("同時刻のメモ%d", i)
		addTestKmemoWithRelatedTime(t, tsURL, sessionID, content, sameTime)
		wantContents = append(wantContents, content)
	}
	// かたまりより古い時刻にも1件置いて、ページが2枚以上になるようにする
	olderContent := "ひとつ前の時刻のメモ"
	addTestKmemoWithRelatedTime(t, tsURL, sessionID, olderContent, sameTime.Add(-1*time.Minute))
	wantContents = append(wantContents, olderContent)

	// limit=1 で回す。複合カーソルが無い実装だと同時刻3件の2件目以降へ戻れず取りこぼす。
	seen := map[string]int{}
	cursor := ""
	for range 10 {
		extra := map[string]any{"limit": 1}
		if cursor != "" {
			extra["cursor"] = cursor
		}
		mcpResp := getKyousMCP(t, tsURL, sessionID, map[string]any{}, extra)
		if len(mcpResp.Kyous) > 1 {
			t.Errorf("limit=1なのに%d件返った(v2ではLimitは厳密な上限)", len(mcpResp.Kyous))
		}
		for _, kyou := range mcpResp.Kyous {
			payload, ok := kyou.Payload.(map[string]any)
			if !ok {
				continue
			}
			if content, ok := payload["content"].(string); ok {
				seen[content]++
			}
		}
		if !mcpResp.HasMore || mcpResp.NextCursor == "" {
			break
		}
		cursor = mcpResp.NextCursor
	}

	for _, content := range wantContents {
		if seen[content] == 0 {
			t.Errorf("%q がページングで取りこぼされた (取得できたもの: %v)", content, seen)
		}
		if seen[content] > 1 {
			t.Errorf("%q が%d回返った(複合カーソルの再開位置がずれている)", content, seen[content])
		}
	}
}

// TestHandleGetKyousMCP_InvalidCursorIsError は、解釈できないカーソルを、エラーも出さずに無視して
// 1ページ目に戻さないことを固定する。無視すると呼び出し側は同じページを受け取り続け、
// ページングが永久に終わらない。
func TestHandleGetKyousMCP_InvalidCursorIsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	resp := postJSON(t, tsURL+"/api/get_kyous_mcp", map[string]any{
		"session_id":  sessionID,
		"locale_name": "en",
		"query":       map[string]any{},
		"cursor":      "not-a-time",
	})
	defer resp.Body.Close()

	var mcpResp req_res.GetKyousMCPResponse
	if err := json.NewDecoder(resp.Body).Decode(&mcpResp); err != nil {
		t.Fatalf("decode get kyous mcp response: %v", err)
	}
	if len(mcpResp.Errors) == 0 {
		t.Error("解釈できないカーソルなのにエラーが返っていない（エラーを出さずに1ページ目に戻すとページングが終わらない）")
	}
	if len(mcpResp.Kyous) != 0 {
		t.Errorf("エラーなのにKyouを返している: %d件", len(mcpResp.Kyous))
	}
}

// TestHandleGetKyousMCP_DateOnlyCursorIsAccepted は日付のみ(YYYY-MM-DD)のカーソルを
// 受け付けることを固定する。MCPサーバは日付のみを日時へ正規化してから送るが、
// APIを直接呼び出すクライアントはそのまま送ってくる。
func TestHandleGetKyousMCP_DateOnlyCursorIsAccepted(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)
	olderID := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "日付カーソルの手前のメモ", time.Now().Add(-48*time.Hour))
	addTestKmemoWithRelatedTime(t, tsURL, sessionID, "日付カーソルより後のメモ", time.Now().Add(time.Hour))

	// 日付のみのカーソルはその日の 00:00（ローカル）として解釈され、それより前の記録だけが続きになる
	res := getKyousMCP(t, tsURL, sessionID, map[string]any{}, map[string]any{
		"cursor": time.Now().Format(time.DateOnly),
	})
	if res.ReturnedCount != 1 || len(res.Kyous) != 1 || res.Kyous[0].ID != olderID {
		t.Fatalf("日付カーソルの続き = %d件 %+v, want 2日前のメモ %s の1件だけ", res.ReturnedCount, res.Kyous, olderID)
	}
	if res.TotalCount != nil {
		t.Errorf("カーソル付きの応答に total_count が載っている: %d（2ページ目以降は全件数を知らない仕様）", *res.TotalCount)
	}
}

// TestHandleGetKyousMCP_ManyIDs は query.ids を大量に渡しても検索が成立することを固定する。
//
// IDリストは各repのSQLへ ID IN (?, ?, ...) として展開され、Miは5つのSELECTのUNIONで
// 5本それぞれに丸ごと展開するので、バインド変数は 5N+5 になる。
// SQLiteの上限(32766)をN=6553で超えるため、分割しないとPrepareが失敗する。
//
// しかも当時は失敗がGkillErrorにならず、HTTP 200 + errors:null + 0件で返っていた。
// 呼び出し側からは「成功・該当0件」と区別が付かない。
// (getKyousMCP はエラーが載っていればテストを失敗させるので、両方をここで見ている)
func TestHandleGetKyousMCP_ManyIDs(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	miID := addTestMiForMCP(t, tsURL, sessionID, "IDを大量に渡しても見つかるタスク", "mcp_many_ids_board", nil)

	// SQLiteのバインド変数の上限を確実に超える数を渡す。
	ids := make([]any, 0, 7001)
	ids = append(ids, miID)
	for i := range 7000 {
		ids = append(ids, fmt.Sprintf("dummy-target-%05d", i))
	}

	query := miQueryForBoard("mcp_many_ids_board", "create_time")
	query["ids"] = ids

	mcpResp := getKyousMCP(t, tsURL, sessionID, query, nil)
	if len(mcpResp.Kyous) == 0 {
		t.Fatalf("IDを%d件渡すと検索結果が空になる（IDリストが分割されていない）", len(ids))
	}

	found := false
	for _, kyou := range mcpResp.Kyous {
		if kyou.DataType == "mi_create" {
			found = true
		}
	}
	if !found {
		t.Error("渡したIDのMiが結果に無い")
	}
}

// TestHandleGetKyousMCP_IncludeDeletedData は削除済みの列挙を固定する。
//
// gkill は追記型で、削除は is_deleted=true のバージョンを追加するだけ。
// FindFilter は最新バージョンが削除済みのIDを無条件に除外しており、
// 「消したものを検索で数える」手段がまったく無かった（指摘S判定）。
// IncludeDeletedData を立てたときだけ残すようにしたので、
//   - デフォルトでは従来どおり出ないこと
//   - フラグを立てると出て、is_deleted で見分けられること
//
// の両方を固定する。デフォルトで出てしまうと全画面（rykv / mi / dashboard / Web UI）に波及する。
//
// キャッシュON/OFFの両方で実行する。削除の判定はキャッシュrepとleaf repの
// どちらの経路でも同じでなければならない。
func TestHandleGetKyousMCP_IncludeDeletedData(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

			keptID := addTestKmemo(t, tsURL, sessionID, "生きているメモ")
			deletedID := addTestKmemo(t, tsURL, sessionID, "消したメモ")
			softDeleteTestKmemo(t, tsURL, sessionID, deletedID)

			// デフォルト: 削除済みは出ない
			def := getKyousMCP(t, tsURL, sessionID, map[string]any{}, nil)
			for _, kyou := range def.Kyous {
				if kyou.ID == deletedID {
					t.Fatal("デフォルトの検索に削除済みのKyouが出ている")
				}
			}
			if !containsKyouID(def.Kyous, keptID) {
				t.Fatal("削除されていないKyouがデフォルトの検索に出ていない")
			}

			// include_deleted_data: 削除済みも出て、is_deleted で見分けられる
			withDeleted := getKyousMCP(t, tsURL, sessionID, map[string]any{"include_deleted_data": true}, nil)
			var found *req_res.KyouMCPDTO
			for i := range withDeleted.Kyous {
				if withDeleted.Kyous[i].ID == deletedID {
					found = &withDeleted.Kyous[i]
					break
				}
			}
			if found == nil {
				t.Fatal("include_deleted_data を立てても削除済みのKyouが出ない")
			}
			if !found.IsDeleted {
				t.Error("削除済みのKyouの is_deleted が false。生きているものと区別が付かない")
			}
			if found.UpdateTime.IsZero() {
				t.Error("update_time が空。どちらのバージョンが新しいか判別できない")
			}
			if !containsKyouID(withDeleted.Kyous, keptID) {
				t.Error("include_deleted_data を立てると生きているKyouが消えてしまう")
			}
		})
	}
}

func containsKyouID(kyous []req_res.KyouMCPDTO, id string) bool {
	for _, kyou := range kyous {
		if kyou.ID == id {
			return true
		}
	}
	return false
}

// softDeleteTestKmemo は MCP の gkill_delete_kyou と同じ patch 方式で論理削除する。
// 現在値を取り、is_deleted を立てて update へ送り直す（専用の削除APIは無い）。
func softDeleteTestKmemo(t *testing.T, tsURL, sessionID, id string) {
	t.Helper()

	getResp := postJSON(t, tsURL+"/api/get_kmemo", &req_res.GetKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ID:         id,
	})
	defer getResp.Body.Close()

	var got req_res.GetKmemoResponse
	if err := json.NewDecoder(getResp.Body).Decode(&got); err != nil {
		t.Fatalf("decode get kmemo response: %v", err)
	}
	if len(got.KmemoHistories) == 0 {
		t.Fatalf("kmemo %s の履歴が空", id)
	}

	current := got.KmemoHistories[0]
	current.IsDeleted = true
	current.UpdateTime = current.UpdateTime.Add(time.Second)

	updateResp := postJSON(t, tsURL+"/api/update_kmemo", &req_res.UpdateKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo:      current,
	})
	defer updateResp.Body.Close()

	var updated req_res.UpdateKmemoResponse
	if err := json.NewDecoder(updateResp.Body).Decode(&updated); err != nil {
		t.Fatalf("decode update kmemo response: %v", err)
	}
	if len(updated.Errors) > 0 {
		t.Fatalf("update kmemo errors: %+v", updated.Errors)
	}
}
