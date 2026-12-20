package gkill_server_api

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 「この記録に似た記録」（FindQuery.SimilarKyouID）を API 越しに確かめる。
//
// 記録のベクトルは1つの平面の上に角度で置く。2つの記録の近さは、角度の差の cos になる。

// addAngleVectors は、未作成の文へ、angleOf の角度（度）のベクトルを入れる。angleOf に無い文は未作成のまま残す。
func (s semanticTestServer) addAngleVectors(angleOf map[string]float64) {
	s.t.Helper()
	dim := len(s.embedQuery("x"))
	vectors := []req_res.SemanticVector{}
	for _, text := range s.pending(nil, 0).Texts {
		if angle, exist := angleOf[text.Text]; exist {
			vectors = append(vectors, req_res.SemanticVector{Key: text.Key, Vector: semantic_search.EncodeVector(angleVector(dim, angle))})
		}
	}
	if len(vectors) != len(angleOf) {
		s.t.Fatalf("文 = %d 件, want %d 件", len(vectors), len(angleOf))
	}
	response := req_res.AddSemanticVectorsResponse{}
	if status := s.post("/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion, Vectors: vectors}, &response); status != http.StatusOK {
		s.t.Fatalf("add semantic vectors: status = %d errors = %+v", status, response.Errors)
	}
}

func angleVector(dim int, degrees float64) []float32 {
	vector := make([]float32, dim)
	vector[0], vector[1] = float32(math.Cos(degrees*math.Pi/180)), float32(math.Sin(degrees*math.Pi/180))
	return vector
}

// similarQuery は、id に似た記録を近い順に返す条件。cos(angle) が近さの下限。
func similarQuery(id string, angle float64) *find.FindQuery {
	minScore := math.Cos(angle * math.Pi / 180)
	return &find.FindQuery{
		SimilarKyouID: &id, SemanticMinScore: &minScore, SemanticImageMinScore: &minScore,
		SortType: find.KyouSortSemanticScore, OnlyLatestData: true, IncludeCreateMi: true,
	}
}

func kyouIDsInOrder(kyous []reps.Kyou) []string {
	ids := make([]string, len(kyous))
	for i := range kyous {
		ids[i] = kyous[i].ID
	}
	return ids
}

func warningCodes(messages message.GkillMessages) []string {
	codes := []string{}
	for _, m := range messages {
		if m.Level == message.MessageLevelWarning {
			codes = append(codes, m.MessageCode)
		}
	}
	return codes
}

// TestSimilarKyous は、起点だけを除いて近い順に返すこと、同じ文の別の記録は残すこと、
// 探す側の条件を起点には使わず、結果には先に適用することを見る。
func TestSimilarKyous(t *testing.T) {
	s := newSemanticTestServer(t, true)
	add := func(text string, days int) string {
		return addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(0, 0, days))
	}
	origin, sameText := add("元の文", 0), add("元の文", -400)
	near, middle, far := add("近い文", -800), add("やや近い文", -10), add("遠い文", -20)
	addTestLantana(t, s.tsURL, s.sessionID, 5)
	s.addAngleVectors(map[string]float64{"元の文": 0, "近い文": 10, "やや近い文": 20, "遠い文": 80})

	response := s.find(similarQuery(origin, 30))
	if got := kyouIDsInOrder(response.Kyous); !slices.Equal(got, []string{sameText, near, middle}) {
		t.Errorf("近い順 = %d 件、並びか中身が違う", len(got))
	}
	if len(response.SemanticScores) != 3 || math.Abs(response.SemanticScores[near]-math.Cos(10*math.Pi/180)) > 0.01 {
		t.Errorf("近さ = %v", response.SemanticScores)
	}
	if codes := warningCodes(response.Messages); len(codes) != 0 {
		t.Errorf("警告 = %v", codes)
	}
	if got := s.find(similarQuery(origin, 90)).Kyous; !slices.Contains(kyouIDsInOrder(got), far) {
		t.Error("近さの下限を下げても遠い記録が出ない")
	}

	// 起点は期間の外でも使え、結果は期間の中だけになる。件数で切るのは、期間で絞った後
	query := similarQuery(origin, 30)
	start, end, topK := semanticTestNow.AddDate(-3, 0, 0), semanticTestNow.AddDate(-2, 0, 0), 1
	query.CalendarStartTime, query.CalendarEndTime, query.SemanticTopK = &start, &end, &topK
	if got := kyouIDsInOrder(s.find(query).Kyous); !slices.Equal(got, []string{near}) {
		t.Errorf("期間つき = %v 件", len(got))
	}
	// 保存した条件の前後の空白は無視する
	if got := s.find(similarQuery("  "+origin+"\n", 30)).Kyous; len(got) != 3 {
		t.Errorf("空白つきの ID = %d 件", len(got))
	}
	// 似た記録が無いだけのときは、警告を出さない
	if got := s.find(similarQuery(far, 30)); len(got.Kyous) != 0 || len(warningCodes(got.Messages)) != 0 {
		t.Errorf("似た記録が無い = %d 件 %v", len(got.Kyous), warningCodes(got.Messages))
	}
}

// TestSimilarKyousSameTextLimit は、同じ文の記録が結果を占めないように件数を絞れることを見る。
func TestSimilarKyousSameTextLimit(t *testing.T) {
	s := newSemanticTestServer(t, true)
	origin := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "定型の文", semanticTestNow)
	for i := range 6 {
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "定型の文", semanticTestNow.AddDate(0, 0, -i-1))
	}
	other := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "別の文", semanticTestNow)
	s.addAngleVectors(map[string]float64{"定型の文": 0, "別の文": 10})
	query := similarQuery(origin, 30)
	if got := s.find(query).Kyous; len(got) != 7 {
		t.Errorf("絞らないとき = %d 件", len(got))
	}
	maxPerText := 2
	query.SemanticMaxPerText = &maxPerText
	if got := kyouIDsInOrder(s.find(query).Kyous); len(got) != 3 || got[2] != other {
		t.Errorf("同じ文は2件まで = %d 件", len(got))
	}
}

// TestSimilarKyousOfEachKind は、どの種類の記録も起点になり、付けたテキストどうしでも比べることを見る。
func TestSimilarKyousOfEachKind(t *testing.T) {
	s := newSemanticTestServer(t, true)
	memo := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "無関係な本文", semanticTestNow)
	addTestTextTo(t, s.tsURL, s.sessionID, memo, "付けた文")
	nlog := addTestNlog(t, s.tsURL, s.sessionID, "昼食", "店の名前", "1000")
	end := semanticTestNow.Add(2 * time.Hour)
	timeIs := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "打刻の題", semanticTestNow, &end)
	repost := addTestReKyouTo(t, s.tsURL, s.sessionID, nlog, semanticTestNow)
	s.addAngleVectors(map[string]float64{"無関係な本文": 90, "付けた文": 0, "昼食 店の名前": 5, "打刻の題": 10})
	for name, tt := range map[string]struct {
		origin string
		want   []string
	}{
		"付けたテキスト": {memo, []string{nlog, repost, timeIs}},
		"支出":      {nlog, []string{memo, repost, timeIs}},
		"打刻":      {timeIs, []string{memo, nlog, repost}},
		"リポスト":    {repost, []string{memo, nlog, timeIs}},
	} {
		got := kyouIDsInOrder(s.find(similarQuery(tt.origin, 30)).Kyous)
		slices.Sort(got)
		want := slices.Sorted(slices.Values(tt.want))
		if !slices.Equal(got, want) {
			t.Errorf("%s を起点にしたとき = %d 件", name, len(got))
		}
	}
}

// TestSimilarKyouCannotSearch は、起点が使えないときに全件を返さず、「似た記録が無い」と区別できることを見る。
func TestSimilarKyouCannotSearch(t *testing.T) {
	s := newSemanticTestServer(t, true)
	prepared := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "データのある文", semanticTestNow)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "データのある別の文", semanticTestNow)
	s.addAngleVectors(map[string]float64{"データのある文": 0, "データのある別の文": 5})
	pending := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "まだ無い文", semanticTestNow)
	lantana := addTestLantana(t, s.tsURL, s.sessionID, 5)

	for _, tt := range []struct {
		name, id, status string
		warnings         []string
	}{
		{"空", "", "similar_kyou_not_found", []string{}},
		{"空白だけ", "  ", "similar_kyou_not_found", []string{}},
		{"ID でない文字", "%' OR 1=1 --", "similar_kyou_not_found", []string{message.FindKyousSimilarKyouNotFoundWarningMessage}},
		{"ID の先頭だけ", prepared[:8], "similar_kyou_not_found", []string{message.FindKyousSimilarKyouNotFoundWarningMessage}},
		{"無い ID", "00000000-0000-0000-0000-000000000000", "similar_kyou_not_found", []string{message.FindKyousSimilarKyouNotFoundWarningMessage}},
		{"未作成", pending, "similar_kyou_not_indexed", []string{message.FindKyousSimilarKyouNotIndexedWarningMessage}},
		{"比べるものが無い", lantana, "similar_kyou_not_searchable", []string{message.FindKyousSimilarKyouNotSearchableWarningMessage}},
	} {
		response := s.find(similarQuery(tt.id, 30))
		if codes := warningCodes(response.Messages); len(response.Kyous) != 0 || !slices.Equal(codes, tt.warnings) {
			t.Errorf("%s: %d 件 警告 = %v, want %v", tt.name, len(response.Kyous), codes, tt.warnings)
		}
		if strings.TrimSpace(tt.id) == "" {
			continue // MCP は空の文字列を先に断る
		}
		mcp := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"similar_kyou_id": tt.id}, nil)
		if len(mcp.Kyous) != 0 || mcp.SemanticSearch == nil || mcp.SemanticSearch.Status != tt.status || len(mcp.Warnings) == 0 {
			t.Errorf("%s（MCP）: %d 件 %+v %v", tt.name, len(mcp.Kyous), mcp.SemanticSearch, mcp.Warnings)
		}
	}

	// 消した記録は、無い記録と同じ答えにする
	deleteTestKmemo(t, s, prepared)
	response := s.find(similarQuery(prepared, 30))
	if codes := warningCodes(response.Messages); len(response.Kyous) != 0 || !slices.Equal(codes, []string{message.FindKyousSimilarKyouNotFoundWarningMessage}) {
		t.Errorf("消した記録: %d 件 %v", len(response.Kyous), codes)
	}

	// 検索文と一緒には使えない
	query := similarQuery(pending, 30)
	query.SemanticText = new("文")
	if got := getKyousWithQuery(t, s.tsURL, s.sessionID, query); len(got.Errors) != 1 || got.Errors[0].ErrorCode != message.InvalidKyouResultOptionsError {
		t.Errorf("検索文と一緒 = %+v", got.Errors)
	}
}

func deleteTestKmemo(t *testing.T, s semanticTestServer, id string) {
	t.Helper()
	histories := req_res.GetKmemoResponse{}
	s.postOK("/api/get_kmemo", map[string]any{"id": id}, &histories)
	kmemo := histories.KmemoHistories[0]
	kmemo.IsDeleted = true
	kmemo.UpdateTime = kmemo.UpdateTime.Add(time.Minute)
	s.postOK("/api/update_kmemo", map[string]any{"kmemo": kmemo}, &req_res.UpdateKmemoResponse{})
}

// TestSimilarKyousWithoutModel は、モデルを外してもデータがあれば探せ（計算し直さないので）、
// 使わない設定のときと、データが1件も無いときは使えないと分かることを見る。
func TestSimilarKyousWithoutModel(t *testing.T) {
	s := newSemanticTestServer(t, true)
	isAvailable := func() bool {
		response := req_res.GetApplicationConfigResponse{}
		s.postOK("/api/get_application_config", map[string]any{}, &response)
		return response.ApplicationConfig.IsSimilarSearchAvailable
	}
	origin := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "元の文", semanticTestNow)
	near := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "近い文", semanticTestNow)
	if isAvailable() {
		t.Error("データが無いのに使えることになっている")
	}
	s.addAngleVectors(map[string]float64{"元の文": 0, "近い文": 10})
	if !isAvailable() {
		t.Error("データがあるのに使えないことになっている")
	}
	semantic_search.ReleaseMemory()
	if err := os.Remove(filepath.Join(gkill_options.ToolsDir, "semantic", "installed.json")); err != nil {
		t.Fatal(err)
	}
	if semantic_search.IsAvailable() {
		t.Fatal("モデルが外れていない")
	}
	if got := kyouIDsInOrder(s.find(similarQuery(origin, 30)).Kyous); !isAvailable() || !slices.Equal(got, []string{near}) {
		t.Errorf("モデルを外した後 = %d 件", len(got))
	}
	// 別のモデルを入れたら、そのモデルのデータができるまで比べない
	installTinySemanticModel(t, "tiny-2")
	if response := s.find(similarQuery(origin, 30)); isAvailable() || !slices.Equal(warningCodes(response.Messages), []string{message.FindKyousSimilarKyouNotIndexedWarningMessage}) {
		t.Errorf("モデルを替えた後 = %d 件 %v", len(response.Kyous), warningCodes(response.Messages))
	}

	isDisabled := gkill_options.DisableSemantic
	gkill_options.DisableSemantic = true
	t.Cleanup(func() { gkill_options.DisableSemantic = isDisabled })
	if response := s.find(similarQuery(origin, 30)); isAvailable() || len(response.Kyous) != 0 || !slices.Equal(warningCodes(response.Messages), []string{message.FindKyousSemanticDisabledWarningMessage}) {
		t.Errorf("使わない設定 = %d 件 %v", len(response.Kyous), warningCodes(response.Messages))
	}
}

// addSemanticTestUser は、admin と同じ種類の空の保管場所を持つ利用者を作り、そのセッションを返す。
func addSemanticTestUser(t *testing.T, gkillAPI *GkillServerAPI, userID string) string {
	t.Helper()
	sessionID := addZipCacheTestUser(t, gkillAPI, userID)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	dao := gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO
	repositories, err := dao.GetRepositories(t.Context(), "admin", device)
	if err != nil {
		t.Fatal(err)
	}
	for _, repository := range repositories {
		repository.ID, repository.UserID = GenerateNewID(), userID
		if filepath.Ext(repository.File) != ".db" {
			repository.File += "_" + userID
			if err := os.MkdirAll(repository.File, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		repository.File = strings.TrimSuffix(repository.File, ".db") + "_" + userID + ".db"
		if err := os.WriteFile(repository.File, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := dao.AddRepositories(t.Context(), repositories); err != nil {
		t.Fatal(err)
	}
	return sessionID
}

// TestSimilarKyousAcrossUsers は、ほかの利用者の記録を起点にできず、あるかどうかも分からないことを見る。
func TestSimilarKyousAcrossUsers(t *testing.T) {
	s := newSemanticTestServer(t, true)
	origin := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "元の文", semanticTestNow)
	other := s
	other.sessionID = addSemanticTestUser(t, s.gkillAPI, "testuser")
	addTestKmemoWithRelatedTime(t, other.tsURL, other.sessionID, "ほかの利用者の文", semanticTestNow)
	s.addAngleVectors(map[string]float64{"元の文": 0})
	other.addAngleVectors(map[string]float64{"ほかの利用者の文": 0})
	response := other.find(similarQuery(origin, 30))
	missing := other.find(similarQuery("00000000-0000-0000-0000-000000000000", 30))
	if len(response.Kyous) != 0 || !slices.Equal(warningCodes(response.Messages), warningCodes(missing.Messages)) {
		t.Errorf("ほかの利用者の記録 = %d 件 %v", len(response.Kyous), warningCodes(response.Messages))
	}
}

// TestSimilarImages は、画像が画像どうしで比べられ、文と混ざらず、探す対象を絞れることを見る。
func TestSimilarImages(t *testing.T) {
	s := newSemanticTestServer(t, true)
	version := installFakeSemanticImageModel(t)
	ids, vectors, files := []string{}, []req_res.SemanticVector{}, []map[string]any{}
	angles := []float64{0, 10, 80}
	for i := range angles {
		ids = append(ids, s.upload(fmt.Sprintf("photo%d.png", i), append(tinyPNGBytes(t), byte(i))))
	}
	memo := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "説明に近い文", semanticTestNow)
	for _, file := range s.pendingFiles(map[string]any{"kind": "image"}).Files {
		i := slices.Index(ids, file.ID)
		key := semantic_search.KeyOfContent([]byte{byte(i)})
		files = append(files, map[string]any{"id": file.ID, "kind": "image", "size": file.Size, "mod_time": file.ModTime, "status": "ok", "segments": []map[string]any{{"target": "image", "key": key}}})
		vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(angleVector(512, angles[i]))})
	}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &req_res.AddSemanticFilesResponse{})
	if status := s.post("/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: version, Vectors: vectors}, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	if got := kyouIDsInOrder(s.find(similarQuery(ids[0], 30)).Kyous); !slices.Equal(got, []string{ids[1]}) {
		t.Errorf("似た画像 = %d 件", len(got))
	}
	// 画像に説明を付けると、説明の近い文も見つかる（画像のベクトルとは別に比べる）
	addTestTextTo(t, s.tsURL, s.sessionID, ids[0], "画像の説明")
	s.addAngleVectors(map[string]float64{"説明に近い文": 0, "画像の説明": 5})
	both := kyouIDsInOrder(s.find(similarQuery(ids[0], 30)).Kyous)
	slices.Sort(both)
	if want := slices.Sorted(slices.Values([]string{ids[1], memo})); !slices.Equal(both, want) {
		t.Errorf("画像と説明 = %d 件", len(both))
	}
	for target, want := range map[string]string{"image": ids[1], "text": memo} {
		query := similarQuery(ids[0], 30)
		query.SemanticTargets = []string{target}
		if got := kyouIDsInOrder(s.find(query).Kyous); !slices.Equal(got, []string{want}) {
			t.Errorf("対象 %s = %d 件", target, len(got))
		}
	}
	// 文だけの記録からは、画像は見つからない
	query := similarQuery(memo, 30)
	query.SemanticTargets = []string{"image"}
	if response := s.find(query); len(response.Kyous) != 0 || !slices.Equal(warningCodes(response.Messages), []string{message.FindKyousSimilarKyouNotSearchableWarningMessage}) {
		t.Errorf("文から画像 = %d 件 %v", len(response.Kyous), warningCodes(response.Messages))
	}
}

// TestGetKyousMCPSimilar は、MCP の応答に近さと当たった文が載り、ページをまたいで続き、
// 途中で起点が変わったら続きを返さないことを見る。
func TestGetKyousMCPSimilar(t *testing.T) {
	s := newSemanticTestServer(t, true)
	origin := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "元の文", semanticTestNow)
	angleOf, want := map[string]float64{"元の文": 0}, []string{}
	for i := range 9 {
		text := fmt.Sprintf("メモ%d", i)
		angleOf[text] = float64(i+1) * 2
		want = append(want, addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(0, 0, i)))
	}
	s.addAngleVectors(angleOf)
	query := map[string]any{"similar_kyou_id": origin, "sort_type": "semantic_score"}
	kyous := s.mcpPages(query, map[string]any{"limit": 4})
	if !slices.Equal(mcpIDs(kyous), want) {
		t.Fatalf("全部のページ = %d 件、並びか中身が違う", len(kyous))
	}
	if first := kyous[0]; first.SemanticScore == nil || first.SemanticRank != 1 || first.SemanticMatchedText != "メモ0" {
		t.Errorf("1件目 = %+v", first)
	}
	page := getKyousMCP(t, s.tsURL, s.sessionID, query, map[string]any{"limit": 4})
	if page.SemanticSearch.Status != "ok" || page.SemanticSearch.CandidateRecords != 9 || page.SemanticSearch.MatchedRecords != 9 {
		t.Errorf("semantic_search = %+v", page.SemanticSearch)
	}
	addTestTextTo(t, s.tsURL, s.sessionID, origin, "後から付けた文")
	s.addAngleVectors(map[string]float64{"後から付けた文": 45})
	response := req_res.GetKyousMCPResponse{}
	s.post("/api/get_kyous_mcp", map[string]any{"session_id": s.sessionID, "query": query, "limit": 4, "cursor": page.NextCursor}, &response)
	if len(response.Errors) != 1 {
		t.Errorf("起点が変わった後の続き = %d 件 %+v", len(response.Kyous), response.Errors)
	}
}

// TestSimilarKyousIsNotShared は、似た記録の条件で共有ページを作れないことを見る（開くたびに出る記録が変わる）。
func TestSimilarKyousIsNotShared(t *testing.T) {
	for query, want := range map[string]bool{
		`{"similar_kyou_id":"a"}`: true, `{"similar_kyou_id":""}`: true, `{"similar_kyou_id":null}`: false, `{}`: false,
	} {
		if got := hasSemanticFilter(query); got != want {
			t.Errorf("%s = %v", query, got)
		}
	}
}
