package gkill_server_api

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// 意味検索（FindQuery.SemanticText）を API 越しに確かめる。
//
// モデルは semantic/testdata/tiny（乱数の小さなもの）を置く。近さに意味は無いので、記録のベクトルは
// 検索文との近さを決めて作り、add_semantic_vectors で入れる。

const tinySemanticModelVersion = "tiny-1"

// semanticTestNow は記録の時刻の基準。
var semanticTestNow = time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

// installTinySemanticModel は、テストのホームに小さなモデルを置く。
func installTinySemanticModel(t *testing.T, version string) {
	t.Helper()
	packageDir := filepath.Join(gkill_options.ToolsDir, "semantic")
	modelDir := filepath.Join(packageDir, version)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, fileName := range semantic.FileNames {
		b, err := os.ReadFile(filepath.Join("..", "..", "semantic", "testdata", "tiny", fileName))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modelDir, fileName), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	record := fmt.Sprintf(`{"version": %q, "source": "gkill", "dir": %q}`, version, version)
	if err := os.WriteFile(filepath.Join(packageDir, "installed.json"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
}

// semanticTestServer は、モデルを置いたサーバとログイン済みのセッション。
type semanticTestServer struct {
	t         *testing.T
	tsURL     string
	gkillAPI  *GkillServerAPI
	sessionID string
}

func newSemanticTestServer(t *testing.T, isModelInstalled bool) semanticTestServer {
	t.Helper()
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	t.Cleanup(func() {
		// 先にモデルを手放す。開いたままだと Windows で一時フォルダーを消せない
		semantic_search.ReleaseMemory()
		cleanup()
	})
	if isModelInstalled {
		installTinySemanticModel(t, tinySemanticModelVersion)
	}
	return semanticTestServer{t: t, tsURL: tsURL, gkillAPI: gkillAPI, sessionID: loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)}
}

func (s semanticTestServer) post(path string, request any, response any) int {
	s.t.Helper()
	resp := postJSON(s.t, s.tsURL+path, request)
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(response); err != nil {
		s.t.Fatalf("decode %s response: %v", path, err)
	}
	return resp.StatusCode
}

func (s semanticTestServer) find(query *find.FindQuery) req_res.GetKyousResponse {
	s.t.Helper()
	response := getKyousWithQuery(s.t, s.tsURL, s.sessionID, query)
	if len(response.Errors) != 0 {
		s.t.Fatalf("get kyous errors: %+v", response.Errors)
	}
	return response
}

func (s semanticTestServer) pending(query *find.FindQuery, limit int) req_res.GetSemanticPendingTextsResponse {
	s.t.Helper()
	response := req_res.GetSemanticPendingTextsResponse{}
	s.post("/api/get_semantic_pending_texts", &req_res.GetSemanticPendingTextsRequest{
		SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion, Query: query, Limit: limit,
	}, &response)
	if len(response.Errors) != 0 {
		s.t.Fatalf("get semantic pending texts errors: %+v", response.Errors)
	}
	return response
}

// addVectors は、未作成の文のうち similarityOf にあるものへ、検索文 query との近さがその値になるベクトルを入れる。
func (s semanticTestServer) addVectors(query string, similarityOf map[string]float64) {
	s.t.Helper()
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion}
	queryVector := s.embedQuery(query)
	for _, text := range s.pending(nil, 0).Texts {
		if similarity, exist := similarityOf[text.Text]; exist {
			request.Vectors = append(request.Vectors, req_res.SemanticVector{
				Key: text.Key, Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, similarity)),
			})
		}
	}
	if len(request.Vectors) != len(similarityOf) {
		s.t.Fatalf("pending texts to add = %d, want %d", len(request.Vectors), len(similarityOf))
	}
	response := req_res.AddSemanticVectorsResponse{}
	if status := s.post("/api/add_semantic_vectors", request, &response); status != http.StatusOK || len(response.Errors) != 0 {
		s.t.Fatalf("add semantic vectors: status = %d errors = %+v", status, response.Errors)
	}
}

func (s semanticTestServer) embedQuery(query string) []float32 {
	s.t.Helper()
	model, err := semantic.Load(filepath.Join("..", "..", "semantic", "testdata", "tiny"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() {
		if err := model.Close(); err != nil {
			s.t.Error(err)
		}
	}()
	vector, err := model.EmbedQuery(s.t.Context(), query)
	if err != nil {
		s.t.Fatal(err)
	}
	return vector
}

// vectorWithSimilarity は query との内積が similarity になる長さ1のベクトルを作る。
func vectorWithSimilarity(query []float32, similarity float64) []float32 {
	// query に直交する向き: 1軸だけのベクトルから、query の成分を引いたもの
	other := make([]float64, len(query))
	other[0] = 1
	length := 0.0
	for i := range other {
		other[i] -= float64(query[0]) * float64(query[i])
		length += other[i] * other[i]
	}
	length = math.Sqrt(length)
	vector := make([]float32, len(query))
	for i := range vector {
		vector[i] = float32(similarity*float64(query[i]) + math.Sqrt(1-similarity*similarity)*other[i]/length)
	}
	return vector
}

// semanticQuery は近さの下限を付けない意味検索の条件を返す（しきい値そのものを見るテストだけが、値を決める）。
func semanticQuery(text string) *find.FindQuery {
	return &find.FindQuery{SemanticText: &text, SemanticMinScore: new(-1.0), OnlyLatestData: true, IncludeCreateMi: true}
}

func assertKyouIDs(t *testing.T, kyous []reps.Kyou, want map[string]string) {
	t.Helper()
	got := kyouIDSet(kyous)
	for id, name := range want {
		if !got[id] {
			t.Errorf("%s が結果に無い", name)
		}
		delete(got, id)
	}
	if len(got) != 0 {
		t.Errorf("余計な記録が %d 件ある", len(got))
	}
}

// TestSemanticSearchKeepsEveryRecordAboveMinScore は、しきい値に届いた記録が件数の上限なしに全部出て、
// 届かない記録は出ないことを見る。同じ文の記録も間引かない。
func TestSemanticSearchKeepsEveryRecordAboveMinScore(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "海を見に行った"
	similarityOf := map[string]float64{"同じ文": 0.95, "しきい値に届かない文": 0.7}
	want := map[string]string{}
	for i := range 33 {
		text := fmt.Sprintf("メモ%02d", i)
		want[addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.Add(time.Duration(i)*time.Minute))] = text
		similarityOf[text] = 0.94 - float64(i)*0.003
	}
	for i := range 7 {
		want[addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "同じ文", semanticTestNow.Add(time.Duration(i)*time.Hour), nil)] = fmt.Sprintf("同じ文 %d", i)
	}
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "しきい値に届かない文", semanticTestNow)
	newQuery := func() *find.FindQuery {
		q := semanticQuery("  " + query + "\n")
		q.SemanticMinScore = nil
		return q
	}

	before := s.find(newQuery())
	if len(before.Kyous) != 0 || before.SemanticPendingCount != 41 {
		t.Errorf("ベクトルを作る前: kyous = %d 件 pending = %d 件、want 0 件 41 件", len(before.Kyous), before.SemanticPendingCount)
	}

	s.addVectors(query, similarityOf)
	after := s.find(newQuery())
	assertKyouIDs(t, after.Kyous, want)
	if after.SemanticPendingCount != 0 {
		t.Errorf("SemanticPendingCount = %d, want 0", after.SemanticPendingCount)
	}
	if len(after.SemanticScores) != len(want) {
		t.Errorf("SemanticScores = %d 件, want %d 件", len(after.SemanticScores), len(want))
	}
	for id, score := range after.SemanticScores {
		if score < semantic_search.DefaultMinScore || score > 1 {
			t.Errorf("%s の近さ = %v", want[id], score)
		}
	}
	if len(after.Messages) != 1 || after.Messages[0].MessageCode != message.GetKyousSuccessMessage {
		t.Errorf("messages = %+v", after.Messages)
	}
	// 並び順を指定しなければ、今までどおり日時の新しい順
	for i := 1; i < len(after.Kyous); i++ {
		if after.Kyous[i-1].RelatedTime.Before(after.Kyous[i].RelatedTime) {
			t.Fatalf("日時の新しい順になっていない: %d 件目", i)
		}
	}
	if pending := s.pending(nil, 0); pending.TotalCount != 0 || len(pending.Texts) != 0 {
		t.Errorf("作り終えた後も未作成が残っている: %d 件", pending.TotalCount)
	}
	if plain := s.find(&find.FindQuery{OnlyLatestData: true}); plain.SemanticScores != nil {
		t.Errorf("意味検索でないのに SemanticScores がある: %d 件", len(plain.SemanticScores))
	}
}

// TestSemanticSearchMinScore は、しきい値がクエリ → 利用者の設定 → gkill の値 の順に使われ、その値ちょうどを含むことを見る。
func TestSemanticSearchMinScore(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	ids := map[string]string{}
	similarityOf := map[string]float64{"近い": 0.95, "やや近い": 0.85, "遠い": 0.6}
	for text := range similarityOf {
		ids[text] = addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow)
	}
	s.addVectors(query, similarityOf)
	assertFound := func(minScore *float64, texts ...string) {
		t.Helper()
		q := semanticQuery(query)
		q.SemanticMinScore = minScore
		want := map[string]string{}
		for _, text := range texts {
			want[ids[text]] = text
		}
		assertKyouIDs(t, s.find(q).Kyous, want)
	}
	assertFound(nil, "近い", "やや近い")
	assertFound(new(-1.0), "近い", "やや近い", "遠い")

	all := semanticQuery(query)
	score := s.find(all).SemanticScores[ids["やや近い"]]
	assertFound(&score, "近い", "やや近い")
	assertFound(new(score+0.0001), "近い")

	device, err := s.gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	configDAO := s.gkillAPI.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO
	for _, tt := range []struct {
		setting *float64
		want    []string
	}{
		{new(0.9), []string{"近い"}},
		{new(0.5), []string{"近い", "やや近い", "遠い"}},
		{nil, []string{"近い", "やや近い"}}, // 設定を空に戻すと gkill の値に戻る
	} {
		config, err := configDAO.GetApplicationConfig(t.Context(), "admin", device)
		if err != nil {
			t.Fatal(err)
		}
		config.SemanticMinScore = tt.setting
		if _, err := configDAO.UpdateApplicationConfig(t.Context(), config); err != nil {
			t.Fatal(err)
		}
		assertFound(nil, tt.want...)
		assertFound(new(0.8), "近い", "やや近い") // クエリの指定が優先
	}
}

// TestSemanticSearchTopKAndMaxPerText は、指定したときだけ、近いほうの文・同じ文の新しい記録に絞ることを見る。
func TestSemanticSearchTopKAndMaxPerText(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{"毎日の通知": 0.95, "2番目": 0.9, "3番目": 0.85}
	notices := []string{}
	for i := range 4 {
		notices = append(notices, addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "毎日の通知", semanticTestNow.AddDate(0, 0, -i)))
	}
	second := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "2番目", semanticTestNow)
	third := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "3番目", semanticTestNow)
	s.addVectors(query, similarityOf)

	// 同じ文は1つと数える
	topK := semanticQuery(query)
	topK.SemanticTopK = new(2)
	assertKyouIDs(t, s.find(topK).Kyous, map[string]string{notices[0]: "通知0", notices[1]: "通知1", notices[2]: "通知2", notices[3]: "通知3", second: "2番目"})

	perText := semanticQuery(query)
	perText.SemanticMaxPerText = new(1)
	assertKyouIDs(t, s.find(perText).Kyous, map[string]string{notices[0]: "いちばん新しい通知", second: "2番目", third: "3番目"})
}

// TestSemanticSearchAppliesOtherConditionsFirst は、ほかの条件で落ちる記録が semantic_top_k の枠を使わないことを見る。
func TestSemanticSearchAppliesOtherConditionsFirst(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{}
	for i := range 3 {
		text := fmt.Sprintf("タグなし%02d", i)
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow)
		similarityOf[text] = 0.9
	}
	tagged := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "いちばん遠いメモ", semanticTestNow)
	addTestTagTo(t, s.tsURL, s.sessionID, tagged, "TagA")
	similarityOf["いちばん遠いメモ"] = 0.1
	old := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "前の年のメモ", semanticTestNow.AddDate(-1, 0, 0))
	similarityOf["前の年のメモ"] = 0.05
	s.addVectors(query, similarityOf)

	withTag := semanticQuery(query)
	withTag.SemanticTopK = new(1)
	withTag.Tags = []string{"TagA"}
	assertKyouIDs(t, s.find(withTag).Kyous, map[string]string{tagged: "タグの付いたメモ"})

	start, end := semanticTestNow.AddDate(-1, 0, -1), semanticTestNow.AddDate(-1, 0, 1)
	withPeriod := semanticQuery(query)
	withPeriod.SemanticTopK = new(1)
	withPeriod.CalendarStartTime, withPeriod.CalendarEndTime = &start, &end
	assertKyouIDs(t, s.find(withPeriod).Kyous, map[string]string{old: "前の年のメモ"})
}

// TestSemanticSearchUsesTextsOfEachKind は、種類ごとにどの文が対象になるかを見る。
func TestSemanticSearchUsesTextsOfEachKind(t *testing.T) {
	s := newSemanticTestServer(t, true)
	memo := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, " 前後に空白のあるメモ\n", semanticTestNow)
	addTestTextTo(t, s.tsURL, s.sessionID, memo, "付随テキスト")
	addTestNlog(t, s.tsURL, s.sessionID, "昼食", "店の名前", "1000")
	addTestKC(t, s.tsURL, s.sessionID, "歩いた距離", "3")
	mi := addTestMi(t, s.tsURL, s.sessionID, "買い物", "板の名前")
	mood := addTestLantana(t, s.tsURL, s.sessionID, 5)
	rekyou := addTestReKyouTo(t, s.tsURL, s.sessionID, memo, semanticTestNow)
	miReKyou := addTestMiReKyou(t, s.tsURL, s.sessionID, memo, "板の名前")

	got := map[string]bool{}
	for _, text := range s.pending(nil, 0).Texts {
		got[text.Text] = true
	}
	want := []string{"前後に空白のあるメモ", "付随テキスト", "昼食 店の名前", "歩いた距離", "買い物"}
	for _, text := range want {
		if !got[text] {
			t.Errorf("未作成の文に %q が無い", text)
		}
	}
	if len(got) != len(want) {
		t.Errorf("未作成の文 = %v", got)
	}

	const query = "検索文"
	s.addVectors(query, map[string]float64{"付随テキスト": 0.9, "買い物": 0.8})
	result := s.find(semanticQuery(query))
	// 付随テキストは、付いている記録を見つける手がかりになる。リポストは元の記録の「自分の文」だけを使う
	assertKyouIDs(t, result.Kyous, map[string]string{memo: "付随テキストの付いたメモ", mi: "タスク"})
	if result.SemanticPendingCount != 5 { // メモ・支出・数値・リポスト2つ
		t.Errorf("SemanticPendingCount = %d, want 5", result.SemanticPendingCount)
	}

	s.addVectors(query, map[string]float64{"前後に空白のあるメモ": 0.95, "昼食 店の名前": 0.5, "歩いた距離": 0.5})
	found := kyouIDSet(s.find(semanticQuery(query)).Kyous)
	if !found[rekyou] || !found[miReKyou] {
		t.Errorf("元の記録の文でリポストが見つからない: rekyou = %v mirekyou = %v", found[rekyou], found[miReKyou])
	}
	if found[mood] {
		t.Error("文の無い気分値が結果に入っている")
	}
}

// TestSemanticPendingTextsFollowsEdits は、編集・削除した記録の分だけが作り直しの対象になることを見る。
func TestSemanticPendingTextsFollowsEdits(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	ids := map[string]string{}
	for i, text := range []string{"そのまま", "直す前", "消す"} {
		ids[text] = addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.Add(time.Duration(i)*time.Minute))
	}
	if got := s.pending(nil, 2); len(got.Texts) != 2 || got.TotalCount != 3 || got.Texts[0].Text != "消す" || got.Texts[1].Text != "直す前" {
		t.Errorf("新しい記録のものから2件が返っていない: %+v", got)
	}
	s.addVectors(query, map[string]float64{"そのまま": 0.5, "直す前": 0.6, "消す": 0.7})
	assertKyouIDs(t, s.find(semanticQuery(query)).Kyous, map[string]string{ids["そのまま"]: "そのまま", ids["直す前"]: "直す前", ids["消す"]: "消す"})

	update := func(id string, content string, isDeleted bool) {
		response := req_res.UpdateKmemoResponse{}
		s.post("/api/update_kmemo", &req_res.UpdateKmemoRequest{SessionID: s.sessionID, LocaleName: "en", Kmemo: reps.Kmemo{
			ID: id, Content: content, RelatedTime: semanticTestNow, DataType: "kmemo", IsDeleted: isDeleted,
			CreateTime: semanticTestNow, CreateApp: "test", CreateUser: "admin",
			UpdateTime: semanticTestNow.Add(time.Hour), UpdateApp: "test", UpdateUser: "admin",
		}}, &response)
		if len(response.Errors) != 0 {
			t.Fatalf("update kmemo errors: %+v", response.Errors)
		}
	}
	update(ids["直す前"], "直した後", false)
	update(ids["消す"], "消す", true)

	// 直した記録は、作り直すまで前の文では見つからない
	result := s.find(semanticQuery(query))
	assertKyouIDs(t, result.Kyous, map[string]string{ids["そのまま"]: "そのまま"})
	if result.SemanticPendingCount != 1 {
		t.Errorf("SemanticPendingCount = %d, want 1", result.SemanticPendingCount)
	}
	if got := s.pending(nil, 0); got.TotalCount != 1 || got.Texts[0].Text != "直した後" {
		t.Errorf("未作成の文 = %+v, want 直した後 だけ", got)
	}

	// 付随テキストを足しても、付いている先の記録の更新時刻は変わらない。それでも気付くこと
	addTestTextTo(t, s.tsURL, s.sessionID, ids["そのまま"], "後から足したテキスト")
	if got := s.find(semanticQuery(query)).SemanticPendingCount; got != 2 {
		t.Errorf("付随テキストを足した後の SemanticPendingCount = %d, want 2", got)
	}
}

// TestSemanticPendingTextsLimitsToQuery は、検索条件を渡すとその記録の文だけが対象になることを見る。
func TestSemanticPendingTextsLimitsToQuery(t *testing.T) {
	s := newSemanticTestServer(t, true)
	tagged := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "タグの付いたメモ", semanticTestNow)
	addTestTagTo(t, s.tsURL, s.sessionID, tagged, "TagA")
	original := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "リポストの元", semanticTestNow)
	addTestTagTo(t, s.tsURL, s.sessionID, addTestReKyouTo(t, s.tsURL, s.sessionID, original, semanticTestNow), "TagA")
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "関係の無いメモ", semanticTestNow)

	// 検索条件に意味検索が入っていても使わない（未作成の文を探しているので、0件になってしまう）
	semanticText := "検索文"
	got := map[string]bool{}
	for _, text := range s.pending(&find.FindQuery{Tags: []string{"TagA"}, SemanticText: &semanticText}, 0).Texts {
		got[text.Text] = true
	}
	if len(got) != 2 || !got["タグの付いたメモ"] || !got["リポストの元"] {
		t.Errorf("未作成の文 = %v, want タグの付いたメモ と リポストの元", got)
	}
	// 当てはまる記録が1件も無いときに、「全部の記録」として扱わない
	if none := s.pending(&find.FindQuery{Tags: []string{"TagB"}}, 0); none.TotalCount != 0 {
		t.Errorf("当てはまる記録が無いのに未作成 %d 件", none.TotalCount)
	}
}

// TestSemanticSearchWithoutModel は、モデルが無いときに0件と警告になり、検索そのものは失敗しないことを見る。
func TestSemanticSearchWithoutModel(t *testing.T) {
	s := newSemanticTestServer(t, false)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)

	isAvailable := func() bool {
		t.Helper()
		response := req_res.GetApplicationConfigResponse{}
		s.post("/api/get_application_config", &req_res.GetApplicationConfigRequest{SessionID: s.sessionID, LocaleName: "en"}, &response)
		if response.ApplicationConfig == nil {
			t.Fatalf("get application config errors: %+v", response.Errors)
		}
		return response.ApplicationConfig.IsSemanticSearchAvailable
	}
	assertUnavailable := func(query *find.FindQuery) {
		t.Helper()
		result := s.find(query)
		if len(result.Kyous) != 0 {
			t.Errorf("kyous = %d 件, want 0 件", len(result.Kyous))
		}
		isWarned := false
		for _, m := range result.Messages {
			isWarned = isWarned || (m.MessageCode == message.FindKyousSemanticUnavailableWarningMessage && m.Level == message.MessageLevelWarning)
		}
		if !isWarned {
			t.Errorf("警告が無い: %+v", result.Messages)
		}
	}

	if isAvailable() {
		t.Error("モデルが無いのに is_semantic_search_available = true")
	}
	assertUnavailable(semanticQuery("検索文"))
	nothingFound := semanticQuery("検索文")
	nothingFound.Tags = []string{"TagB"}
	assertUnavailable(nothingFound) // ほかの条件で0件になっても、モデルが無いことは伝える

	for _, text := range []string{"", " \n"} {
		if result := s.find(semanticQuery(text)); len(result.Kyous) != 1 || len(result.Messages) != 1 {
			t.Errorf("検索文 %q は未使用と同じはず: kyous = %d 件 messages = %+v", text, len(result.Kyous), result.Messages)
		}
	}

	for path, request := range map[string]any{
		"/api/get_semantic_pending_texts": &req_res.GetSemanticPendingTextsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion},
		"/api/add_semantic_vectors":       &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion},
	} {
		if status, codes := postForErrorCodes(t, s.tsURL+path, request, nil); status != http.StatusConflict || len(codes) != 1 || codes[0] != message.SemanticModelMismatchError {
			t.Errorf("%s: status = %d codes = %v, want 409 %s", path, status, codes, message.SemanticModelMismatchError)
		}
	}

	// 入れた後は、サーバを起動し直さなくても使える
	installTinySemanticModel(t, tinySemanticModelVersion)
	if !isAvailable() {
		t.Error("モデルを置いたのに is_semantic_search_available = false")
	}
	if got := s.find(semanticQuery("検索文")); got.SemanticPendingCount != 1 || len(got.Messages) != 1 {
		t.Errorf("モデルを置いた後: pending = %d messages = %+v", got.SemanticPendingCount, got.Messages)
	}

	// 壊れたモデルでも検索全体は失敗にしない
	weights := filepath.Join(gkill_options.ToolsDir, "semantic", "broken", semantic.WeightsFileName)
	installTinySemanticModel(t, "broken")
	if err := os.WriteFile(weights, []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertUnavailable(semanticQuery("検索文"))
}

// TestSemanticVectorsAreBoundToModelVersion は、モデルが変わったら前のベクトルを使わないことを見る。
func TestSemanticVectorsAreBoundToModelVersion(t *testing.T) {
	s := newSemanticTestServer(t, true)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	s.addVectors("検索文", map[string]float64{"メモ": 0.9})

	installTinySemanticModel(t, "tiny-2")
	if got := s.find(semanticQuery("検索文")); len(got.Kyous) != 0 || got.SemanticPendingCount != 1 {
		t.Errorf("モデルを替えた後: kyous = %d 件 pending = %d 件, want 0 件 1 件", len(got.Kyous), got.SemanticPendingCount)
	}
	// 前のモデルで計算していたコマンドの結果は受け取らない
	status, codes := postForErrorCodes(t, s.tsURL+"/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{
		SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion,
	}, nil)
	if status != http.StatusConflict || len(codes) != 1 || codes[0] != message.SemanticModelMismatchError {
		t.Errorf("status = %d codes = %v, want 409 %s", status, codes, message.SemanticModelMismatchError)
	}
}

// TestAddSemanticVectorsRejectsInvalidVectors は、形の違うベクトルを 400 で断り、1件も保存しないことを見る。
func TestAddSemanticVectorsRejectsInvalidVectors(t *testing.T) {
	s := newSemanticTestServer(t, true)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	key := s.pending(nil, 0).Texts[0].Key
	valid := vectorWithSimilarity(s.embedQuery("検索文"), 0.5)
	notNormalized := make([]float32, len(valid))
	for i := range valid {
		notNormalized[i] = valid[i] * 3
	}
	notNumber := append([]float32{float32(math.NaN())}, valid[1:]...)
	for name, vector := range map[string]req_res.SemanticVector{
		"文の見分けが短い":     {Key: key[:8], Vector: semantic_search.EncodeVector(valid)},
		"文の見分けが16進でない": {Key: "zz" + key[2:], Vector: semantic_search.EncodeVector(valid)},
		"空":            {Key: key},
		"4の倍数でない":      {Key: key, Vector: semantic_search.EncodeVector(valid)[:5]},
		"長さが1でない":      {Key: key, Vector: semantic_search.EncodeVector(notNormalized)},
		"数でない":         {Key: key, Vector: semantic_search.EncodeVector(notNumber)},
	} {
		status, codes := postForErrorCodes(t, s.tsURL+"/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{
			SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion, Vectors: []req_res.SemanticVector{vector},
		}, nil)
		if status != http.StatusBadRequest || len(codes) != 1 || codes[0] != message.InvalidAddSemanticVectorsRequestDataError {
			t.Errorf("%s: status = %d codes = %v, want 400 %s", name, status, codes, message.InvalidAddSemanticVectorsRequestDataError)
		}
	}
	if got := s.pending(nil, 0).TotalCount; got != 1 {
		t.Errorf("未作成 %d 件, want 1 件", got)
	}
	// 断った後でも、正しいものは受け取れる
	s.addVectors("検索文", map[string]float64{"メモ": 0.5})
	if got := s.pending(nil, 0).TotalCount; got != 0 {
		t.Errorf("正しいベクトルを入れた後の未作成 %d 件, want 0 件", got)
	}
}

// TestSemanticTextIsNotUsedForFindingTimeIs は、記録の時刻に実行中だった打刻を集める処理と、KFTL で終了させる打刻を
// 探す処理が、意味検索の条件を引き継がないことを見る。引き継ぐと、近くない打刻が黙って抜ける。
func TestSemanticTextIsNotUsedForFindingTimeIs(t *testing.T) {
	s := newSemanticTestServer(t, true)
	memo := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	timeIs := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "実行中の打刻", semanticTestNow.Add(-time.Hour), nil)
	const query = "検索文"
	s.addVectors(query, map[string]float64{"メモ": 0.9}) // 打刻のほうは作らないので、意味検索では見つからない

	device, err := s.gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	bundle, gkillErr := s.gkillAPI.collectKyouBundle(t.Context(), &kyouBundleOptions{
		UserID: "admin", Device: device, LocaleName: "en", FindQuery: semanticQuery(query), IncludeTimeIss: true,
	})
	if gkillErr != nil {
		t.Fatalf("collectKyouBundle: %+v", gkillErr)
	}
	assertKyouIDs(t, bundle.Kyous, map[string]string{memo: "メモ"})
	if len(bundle.AttachedTimeIss) != 1 || bundle.AttachedTimeIss[0].ID != timeIs {
		t.Errorf("付随する打刻 = %d 件, want 実行中の打刻 1 件", len(bundle.AttachedTimeIss))
	}

	playing := semanticQuery(query)
	playing.PlayingTime = &semanticTestNow
	kyous, err := s.gkillAPI.kftlFindKyousFunc("admin", device)(t.Context(), playing)
	if err != nil {
		t.Fatal(err)
	}
	assertKyouIDs(t, kyous, map[string]string{timeIs: "実行中の打刻"})
}

// mcpPages は、カーソルで最後の頁まで取り、全部の記録を並びのまま返す。
func (s semanticTestServer) mcpPages(query map[string]any, extra map[string]any) []req_res.KyouMCPDTO {
	s.t.Helper()
	all := []req_res.KyouMCPDTO{}
	request := maps.Clone(extra)
	if request == nil {
		request = map[string]any{}
	}
	for range 100 {
		page := getKyousMCP(s.t, s.tsURL, s.sessionID, query, request)
		all = append(all, page.Kyous...)
		if !page.HasMore {
			return all
		}
		request["cursor"] = page.NextCursor
	}
	s.t.Fatal("頁が終わらない")
	return nil
}

func mcpIDs(kyous []req_res.KyouMCPDTO) []string {
	ids := make([]string, len(kyous))
	for i := range kyous {
		ids[i] = kyous[i].ID
	}
	return ids
}

// TestGetKyousMCPWithSemanticText は、MCP の応答に近さ・順位・当たった文・検索の様子が載り、
// 頁をまたいでも順位を振り直さず、重複も抜けも無いことを見る。
func TestGetKyousMCPWithSemanticText(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{}
	ids := []string{}
	for i := range 35 {
		text := fmt.Sprintf("メモ%02d", i)
		ids = append(ids, addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.Add(-time.Duration(i)*time.Hour)))
		similarityOf[text] = 0.95 - float64(i)*0.002
	}
	addTestLantana(t, s.tsURL, s.sessionID, 5) // 文の無い記録

	arguments := map[string]any{"semantic_text": query}
	before := getKyousMCP(t, s.tsURL, s.sessionID, arguments, nil)
	if len(before.Kyous) != 0 || len(before.Warnings) != 1 || !strings.Contains(before.Warnings[0], "35 record(s)") ||
		before.SemanticSearch == nil || before.SemanticSearch.Status != "not_indexed" || before.SemanticSearch.PendingRecords != 35 {
		t.Errorf("ベクトルを作る前: kyous = %d 件 warnings = %v semantic_search = %+v", len(before.Kyous), before.Warnings, before.SemanticSearch)
	}
	s.addVectors(query, similarityOf)

	for _, sortType := range []string{"", "semantic_score"} {
		got := s.mcpPages(map[string]any{"semantic_text": query, "sort_type": sortType}, map[string]any{"limit": 12})
		if !slices.Equal(mcpIDs(got), ids) { // 新しいものほど近いので、どちらの並び順でも同じ
			t.Errorf("sort_type = %q: 全部の頁で %d 件、並びか中身が違う", sortType, len(got))
		}
		for i, kyou := range got {
			if kyou.SemanticScore == nil || kyou.SemanticRank != i+1 || kyou.SemanticMatchedField != "content" || kyou.SemanticMatchedText != fmt.Sprintf("メモ%02d", i) {
				t.Fatalf("sort_type = %q %d 件目: %+v", sortType, i, kyou)
			}
		}
	}

	page := getKyousMCP(t, s.tsURL, s.sessionID, arguments, map[string]any{"limit": 1})
	want := req_res.SemanticSearchMCPDTO{
		Status: "ok", Model: tinySemanticModelVersion, CandidateRecords: 36, PreparedRecords: 35, NoTextRecords: 1,
		MatchedTexts: 35, MatchedRecords: 35, BestScore: page.Kyous[0].SemanticScore, MinScore: semantic_search.DefaultMinScore,
	}
	if !reflect.DeepEqual(page.SemanticSearch, &want) {
		t.Errorf("semantic_search = %+v, want %+v", page.SemanticSearch, want)
	}
	counted := getKyousMCP(t, s.tsURL, s.sessionID, arguments, map[string]any{"count_only": true})
	if *counted.TotalCount != 35 || counted.SemanticSearch == nil {
		t.Errorf("count_only: %d 件 semantic_search = %+v", *counted.TotalCount, counted.SemanticSearch)
	}
	if plain := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{}, nil); plain.SemanticSearch != nil || plain.Kyous[0].SemanticScore != nil || plain.Kyous[0].SemanticRank != 0 {
		t.Errorf("意味検索でないのに近さが載っている: %+v", plain.Kyous[0])
	}

	// しきい値に届かなかっただけの ID を、黙って落とさない
	far := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "遠いメモ", semanticTestNow)
	s.addVectors(query, map[string]float64{"遠いメモ": 0.3})
	none := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": query, "ids": []string{far}}, nil)
	if len(none.Kyous) != 0 || none.SemanticSearch.Status != "below_min_score" || none.SemanticSearch.BestScore == nil ||
		len(none.Warnings) != 1 || !strings.Contains(none.Warnings[0], "threshold") {
		t.Errorf("しきい値に届かないとき: kyous = %d 件 warnings = %v semantic_search = %+v", len(none.Kyous), none.Warnings, none.SemanticSearch)
	}
	for name, query := range map[string]map[string]any{
		"no_candidates":      {"semantic_text": query, "tags": []string{"TagB"}},
		"no_searchable_text": {"semantic_text": query, "rep_types": []string{"lantana"}},
	} {
		if got := getKyousMCP(t, s.tsURL, s.sessionID, query, nil); got.SemanticSearch.Status != name {
			t.Errorf("status = %s, want %s", got.SemanticSearch.Status, name)
		}
	}
}

// TestGetKyousMCPSemanticMatchedText は、近さの理由になった欄と文が載ることを見る。
func TestGetKyousMCPSemanticMatchedText(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	longText := strings.Repeat("長い文。", 60)
	memo := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, longText, semanticTestNow)
	withText := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "本文", semanticTestNow)
	addTestTextTo(t, s.tsURL, s.sessionID, withText, "付随テキスト")
	nlog := addTestNlog(t, s.tsURL, s.sessionID, "昼食", "店の名前", "1000")
	repost := addTestReKyouTo(t, s.tsURL, s.sessionID, withText, semanticTestNow)
	s.addVectors(query, map[string]float64{longText: 0.95, "本文": 0.85, "付随テキスト": 0.9, "昼食 店の名前": 0.88})

	got := map[string]req_res.KyouMCPDTO{}
	for _, kyou := range getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": query}, nil).Kyous {
		got[kyou.ID] = kyou
	}
	for id, want := range map[string][2]string{
		memo:     {"content", string([]rune(longText)[:120]) + "…"},
		withText: {"texts", "付随テキスト"},
		nlog:     {"title,shop", "昼食 店の名前"},
		repost:   {"target.content", "本文"},
	} {
		if kyou := got[id]; kyou.SemanticMatchedField != want[0] || kyou.SemanticMatchedText != want[1] {
			t.Errorf("当たった文 = %q %q, want %q", kyou.SemanticMatchedField, kyou.SemanticMatchedText, want)
		}
	}
}

// TestGetKyousMCPAppliesRequestFiltersBeforeSemanticSearch は、create_apps など、リクエスト側の条件も
// 近いものを選ぶ前に効くことを見る。後から落とすだけだと、近い記録が枠を使い切って、条件に合う記録が出ない。
func TestGetKyousMCPAppliesRequestFiltersBeforeSemanticSearch(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{"数値1": 0.85, "支出 店": 0.84}
	for i := range 5 {
		text := fmt.Sprintf("近いメモ%d", i)
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow)
		similarityOf[text] = 0.9
	}
	kc := addTestKC(t, s.tsURL, s.sessionID, "数値1", "3")
	nlog := addTestNlog(t, s.tsURL, s.sessionID, "支出", "店", "1000")
	response := req_res.AddKmemoResponse{}
	byOtherApp := GenerateNewID()
	s.post("/api/add_kmemo", &req_res.AddKmemoRequest{SessionID: s.sessionID, LocaleName: "en", Kmemo: reps.Kmemo{
		ID: byOtherApp, Content: "別のアプリのメモ", DataType: "kmemo", RelatedTime: semanticTestNow,
		CreateTime: semanticTestNow, CreateApp: "other_app", CreateUser: "admin",
		UpdateTime: semanticTestNow, UpdateApp: "other_app", UpdateUser: "admin",
	}}, &response)
	if len(response.Errors) != 0 {
		t.Fatalf("add kmemo errors: %+v", response.Errors)
	}
	similarityOf["別のアプリのメモ"] = 0.83
	s.addVectors(query, similarityOf)

	for name, tt := range map[string]struct {
		extra map[string]any
		want  string
	}{
		"data_types":        {map[string]any{"data_types": []string{"kc"}}, kc},
		"create_apps":       {map[string]any{"create_apps": []string{"other_app"}}, byOtherApp},
		"update_apps":       {map[string]any{"update_apps": []string{"other_app"}}, byOtherApp},
		"num_min / num_max": {map[string]any{"num_min": 500, "num_max": 2000}, nlog},
	} {
		got := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": query, "semantic_top_k": 1}, tt.extra)
		if !slices.Equal(mcpIDs(got.Kyous), []string{tt.want}) || got.SemanticSearch.CandidateRecords != 1 {
			t.Errorf("%s: %d 件 semantic_search = %+v", name, len(got.Kyous), got.SemanticSearch)
		}
	}
	idfs := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": query}, map[string]any{"idf_kinds": []string{"image"}})
	if len(idfs.Kyous) != 0 || idfs.SemanticSearch.Status != "no_candidates" {
		t.Errorf("idf_kinds: %d 件 semantic_search = %+v", len(idfs.Kyous), idfs.SemanticSearch)
	}
}

// TestKyouSortTypes は、全部の並び順について、Web の検索と MCP の検索（頁をつないだもの）が同じ並びになり、
// 同じ値の記録があっても重複も抜けも無いことを見る。
func TestKyouSortTypes(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{}
	for i := range 11 {
		text := fmt.Sprintf("メモ%d", i%4) // 近さの同じ記録を作る
		similarityOf[text] = 0.9 - float64(i%4)*0.01
		response := req_res.AddKmemoResponse{}
		s.post("/api/add_kmemo", &req_res.AddKmemoRequest{SessionID: s.sessionID, LocaleName: "en", Kmemo: reps.Kmemo{
			ID: GenerateNewID(), Content: text, DataType: "kmemo", RelatedTime: semanticTestNow.Add(time.Duration(i/2) * time.Hour),
			CreateTime: semanticTestNow.Add(time.Duration(i*7%5) * time.Hour), CreateApp: "test", CreateUser: "admin",
			UpdateTime: semanticTestNow.Add(time.Duration(i*5%3) * time.Hour), UpdateApp: "test", UpdateUser: "admin",
		}}, &response)
		if len(response.Errors) != 0 {
			t.Fatalf("add kmemo errors: %+v", response.Errors)
		}
	}
	s.addVectors(query, similarityOf)

	for _, sortType := range find.KyouSortTypes {
		q := semanticQuery(query)
		q.SortType = sortType
		web := s.find(q)
		value := func(kyou reps.Kyou) int64 {
			// 概念で絞っていないので、cluster_center_* は関連日時の新しい順になる
			switch sortType {
			case find.KyouSortRelatedTimeDesc:
				return -kyou.RelatedTime.Unix()
			case find.KyouSortRelatedTimeAsc:
				return kyou.RelatedTime.Unix()
			case find.KyouSortCreateTimeDesc:
				return -kyou.CreateTime.Unix()
			case find.KyouSortCreateTimeAsc:
				return kyou.CreateTime.Unix()
			case find.KyouSortUpdateTimeDesc:
				return -kyou.UpdateTime.Unix()
			case find.KyouSortUpdateTimeAsc:
				return kyou.UpdateTime.Unix()
			}
			if sortType == find.KyouSortSemanticScore {
				return -int64(math.Round(web.SemanticScores[kyou.ID] * 10000))
			}
			return -kyou.RelatedTime.Unix()
		}
		if len(web.Kyous) != 11 || !slices.IsSortedFunc(web.Kyous, func(a, b reps.Kyou) int { return cmp.Compare(value(a), value(b)) }) {
			t.Errorf("%s: %d 件、指定した順になっていない", sortType, len(web.Kyous))
		}
		webIDs := []string{}
		for _, kyou := range web.Kyous {
			webIDs = append(webIDs, kyou.ID)
		}
		mcpKyous := s.mcpPages(map[string]any{"semantic_text": query, "semantic_min_score": -1, "sort_type": sortType}, map[string]any{"limit": 3})
		if !slices.Equal(mcpIDs(mcpKyous), webIDs) {
			t.Errorf("%s: MCP の頁をつないだ並び %d 件が Web と違う", sortType, len(mcpKyous))
		}
		if isCreateTimeOrder := strings.HasPrefix(string(sortType), "create_time"); (mcpKyous[0].CreateTime != nil) != isCreateTimeOrder {
			t.Errorf("%s: create_time = %v", sortType, mcpKyous[0].CreateTime)
		}
	}
	// 意味検索をしていなければ、近い順は既定の順と同じ
	plain := s.find(&find.FindQuery{OnlyLatestData: true, SortType: find.KyouSortSemanticScore})
	if !slices.IsSortedFunc(plain.Kyous, func(a, b reps.Kyou) int { return b.RelatedTime.Compare(a.RelatedTime) }) {
		t.Error("意味検索でないときの semantic_score が日時の新しい順になっていない")
	}
}

// TestGetKyousMCPCursorMustMatchSearch は、途中で並び順や条件を変えたカーソルを断ることを見る。
// 断らずに続けると、抜けや重複のある結果を全部だと思わせてしまう。
func TestGetKyousMCPCursorMustMatchSearch(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	similarityOf := map[string]float64{}
	for i := range 4 {
		text := fmt.Sprintf("メモ%d", i)
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.Add(time.Duration(i)*time.Hour))
		similarityOf[text] = 0.9 - float64(i)*0.01
	}
	s.addVectors(query, similarityOf)
	cursorOf := func(q map[string]any) string {
		t.Helper()
		page := getKyousMCP(t, s.tsURL, s.sessionID, q, map[string]any{"limit": 2})
		if page.NextCursor == "" {
			t.Fatal("next_cursor が無い")
		}
		return page.NextCursor
	}
	nearest := map[string]any{"semantic_text": query, "sort_type": "semantic_score"}
	changed := func(key string, value any) map[string]any {
		q := maps.Clone(nearest)
		q[key] = value
		return q
	}
	for name, tt := range map[string]struct {
		cursor string
		query  map[string]any
	}{
		"並び順":          {cursorOf(nearest), changed("sort_type", "update_time_desc")},
		"既定の並び順に戻した":   {cursorOf(nearest), map[string]any{"semantic_text": query}},
		"既定の並び順のカーソル":  {cursorOf(map[string]any{"semantic_text": query}), nearest},
		"検索文":          {cursorOf(nearest), changed("semantic_text", "別の検索文")},
		"しきい値":         {cursorOf(nearest), changed("semantic_min_score", 0.5)},
		"top_k":        {cursorOf(nearest), changed("semantic_top_k", 4)},
		"max_per_text": {cursorOf(nearest), changed("semantic_max_per_text", 1)},
	} {
		status, codes := postForErrorCodes(t, s.tsURL+"/api/get_kyous_mcp", map[string]any{
			"session_id": s.sessionID, "locale_name": "en", "query": tt.query, "cursor": tt.cursor,
		}, nil)
		if status != http.StatusBadRequest || len(codes) != 1 || codes[0] != message.KyousCursorMismatchError {
			t.Errorf("%s を変えたカーソル: status = %d codes = %v, want 400 %s", name, status, codes, message.KyousCursorMismatchError)
		}
	}
}

// TestInvalidKyouResultOptionsAreRejected は、使えない並び順やしきい値を、理由の付いた 400 で断ることを見る。
func TestInvalidKyouResultOptionsAreRejected(t *testing.T) {
	s := newSemanticTestServer(t, true)
	for _, path := range []string{"/api/get_kyous", "/api/get_kyous_mcp"} {
		for key, value := range map[string]any{
			"sort_type": "newest", "semantic_min_score": 1.1, "semantic_top_k": 0, "semantic_max_per_text": -1,
		} {
			status, codes := postForErrorCodes(t, s.tsURL+path, map[string]any{
				"session_id": s.sessionID, "locale_name": "en", "query": map[string]any{"semantic_text": "検索文", key: value},
			}, nil)
			if status != http.StatusBadRequest || len(codes) != 1 || codes[0] != message.InvalidKyouResultOptionsError {
				t.Errorf("%s %s = %v: status = %d codes = %v, want 400 %s", path, key, value, status, codes, message.InvalidKyouResultOptionsError)
			}
		}
	}
}

// TestGetKyousMCPWithoutSemanticModel は、モデルが無いことが MCP の警告に出ることを見る。
func TestGetKyousMCPWithoutSemanticModel(t *testing.T) {
	s := newSemanticTestServer(t, false)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	got := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": "検索文"}, map[string]any{"count_only": true})
	if got.SemanticSearch == nil || got.SemanticSearch.Status != "model_unavailable" {
		t.Errorf("semantic_search = %+v, want model_unavailable", got.SemanticSearch)
	}
	if got.TotalCount == nil || *got.TotalCount != 0 || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "not installed") {
		t.Errorf("total_count = %v warnings = %v", got.TotalCount, got.Warnings)
	}
}

// TestSemanticSearchDisabled は、意味検索を使わない設定のとき、モデルとデータがあっても探さず、理由を返すこと、
// 作ったデータを消さず、使う設定に戻せばそのまま探せることを見る。
func TestSemanticSearchDisabled(t *testing.T) {
	s := newSemanticTestServer(t, true)
	t.Cleanup(func() {
		gkill_options.DisableSemantic = false
		semantic_search.SetDisabledByConfig(false)
	})
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	s.addVectors("検索文", map[string]float64{"メモ": 0.9})

	isAvailable := func() bool {
		t.Helper()
		response := req_res.GetApplicationConfigResponse{}
		s.post("/api/get_application_config", &req_res.GetApplicationConfigRequest{SessionID: s.sessionID, LocaleName: "en"}, &response)
		if response.ApplicationConfig == nil {
			t.Fatalf("get application config errors: %+v", response.Errors)
		}
		return response.ApplicationConfig.IsSemanticSearchAvailable
	}
	assertEnabled := func(step string) {
		t.Helper()
		if got := s.find(semanticQuery("検索文")); !isAvailable() || len(got.Kyous) != 1 {
			t.Errorf("%s: 使う設定なのに探せない: kyous = %d 件 messages = %+v", step, len(got.Kyous), got.Messages)
		}
	}
	assertEnabled("最初")

	for name, setDisabled := range map[string]func(bool){
		"サーバ設定":   semantic_search.SetDisabledByConfig,
		"起動オプション": func(isDisabled bool) { gkill_options.DisableSemantic = isDisabled },
	} {
		setDisabled(true)
		if isAvailable() {
			t.Errorf("%s: 使わない設定なのに is_semantic_search_available = true", name)
		}
		web := s.find(semanticQuery("検索文"))
		isWarned := false
		for _, m := range web.Messages {
			isWarned = isWarned || (m.MessageCode == message.FindKyousSemanticDisabledWarningMessage && m.Level == message.MessageLevelWarning)
		}
		if len(web.Kyous) != 0 || !isWarned {
			t.Errorf("%s: Web: kyous = %d 件 messages = %+v", name, len(web.Kyous), web.Messages)
		}
		got := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"semantic_text": "検索文"}, nil)
		if got.SemanticSearch == nil || got.SemanticSearch.Status != "disabled" || len(got.Kyous) != 0 ||
			len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "turned off") {
			t.Errorf("%s: MCP: semantic_search = %+v kyous = %d 件 warnings = %v", name, got.SemanticSearch, len(got.Kyous), got.Warnings)
		}
		if plain := s.find(semanticQuery("")); len(plain.Kyous) != 1 {
			t.Errorf("%s: 意味を使わない検索は今までどおりのはず: kyous = %d 件", name, len(plain.Kyous))
		}
		for path, request := range map[string]any{
			"/api/get_semantic_pending_texts": &req_res.GetSemanticPendingTextsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion},
			"/api/add_semantic_vectors":       &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion},
		} {
			if status, codes := postForErrorCodes(t, s.tsURL+path, request, nil); status != http.StatusConflict || len(codes) != 1 || codes[0] != message.SemanticSearchDisabledError {
				t.Errorf("%s: %s: status = %d codes = %v, want 409 %s", name, path, status, codes, message.SemanticSearchDisabledError)
			}
		}
		setDisabled(false)
		assertEnabled(name + "を戻した後")
	}
}

// TestDisableSemanticServerConfig は、サーバ設定の「意味検索を使わない」がサーバの作り直しで効くことと、
// 起動オプションで無効なことが設定画面に伝わることを見る。
func TestDisableSemanticServerConfig(t *testing.T) {
	s := newSemanticTestServer(t, true)
	t.Cleanup(func() {
		gkill_options.DisableSemantic = false
		semantic_search.SetDisabledByConfig(false)
	})
	getConfig := func() *server_config.ServerConfig {
		t.Helper()
		response := req_res.GetServerConfigsResponse{}
		s.post("/api/get_server_configs", &req_res.GetServerConfigsRequest{SessionID: s.sessionID, LocaleName: "en"}, &response)
		if len(response.ServerConfigs) != 1 {
			t.Fatalf("server configs = %d 件 errors = %+v", len(response.ServerConfigs), response.Errors)
		}
		return response.ServerConfigs[0]
	}
	config := getConfig()
	if config.DisableSemantic || config.IsSemanticDisabledByOption {
		t.Errorf("最初は使う設定のはず: %+v", config)
	}

	for _, isDisabled := range []bool{true, false} {
		config.DisableSemantic = isDisabled
		if _, err := s.gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.UpdateServerConfig(t.Context(), config); err != nil {
			t.Fatal(err)
		}
		// サーバ設定を変えると GkillServerAPI ごと作り直される
		recreated, err := NewGkillServerAPI()
		if err != nil {
			t.Fatal(err)
		}
		if err := recreated.Close(); err != nil {
			t.Fatal(err)
		}
		if semantic_search.IsEnabled() == isDisabled || semantic_search.IsAvailable() == isDisabled || getConfig().DisableSemantic != isDisabled {
			t.Errorf("disable_semantic = %v が効いていない", isDisabled)
		}
	}

	gkill_options.DisableSemantic = true
	if got := getConfig(); !got.IsSemanticDisabledByOption || got.DisableSemantic {
		t.Errorf("起動オプションの無効が設定画面に伝わっていない: disable_semantic = %v by_option = %v", got.DisableSemantic, got.IsSemanticDisabledByOption)
	}
}

// TestShareRejectsSemanticQuery は、意味検索や概念の入った検索条件を共有できないことを見る。
func TestShareRejectsSemanticQuery(t *testing.T) {
	s := newSemanticTestServer(t, true)
	info := addSharedKyouList(t, s.tsURL, s.sessionID, "test_device", `{"semantic_text": ""}`)
	for _, query := range []string{`{"semantic_text": "検索文"}`, `{"semantic_cluster_ids": ["t-1-1"]}`, `{"semantic_cluster_ids": []}`} {
		info.FindQueryJSON = share_kyou_info.JSONString(query)
		for path, request := range map[string]any{
			"/api/add_share_kyou_list_info":    &req_res.AddShareKyouListInfoRequest{SessionID: s.sessionID, LocaleName: "en", ShareKyouListInfo: info},
			"/api/update_share_kyou_list_info": &req_res.UpdateShareKyouListInfoRequest{SessionID: s.sessionID, LocaleName: "en", ShareKyouListInfo: info},
		} {
			status, codes := postForErrorCodes(t, s.tsURL+path, request, nil)
			if status != http.StatusBadRequest || len(codes) != 1 || codes[0] != message.ShareSemanticQueryNotSupportedError {
				t.Errorf("%s %s: status = %d codes = %v, want 400 %s", path, query, status, codes, message.ShareSemanticQueryNotSupportedError)
			}
		}
	}
}

// TestSemanticCacheIsSeparatedByUser は、ベクトルが利用者ごとのフォルダーに入り、動かしたまま消せることを見る。
func TestSemanticCacheIsSeparatedByUser(t *testing.T) {
	s := newSemanticTestServer(t, true)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	s.addVectors("検索文", map[string]float64{"メモ": 0.9})

	dir, err := semantic_search.CacheDir("admin")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(gkill_options.CacheDir, "semantic_cache", "admin"); filepath.Clean(dir) != filepath.Clean(want) {
		t.Errorf("CacheDir = %q, want %q", dir, want)
	}
	b, err := os.ReadFile(filepath.Join(dir, "vectors.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("メモ")) {
		t.Error("キャッシュに記録の文がそのまま入っている")
	}
	// 検索した後でも、別のプロセス（clear_cache）から消せて、次の検索で気付く
	if got := s.find(semanticQuery("検索文")); len(got.Kyous) != 1 {
		t.Fatalf("kyous = %d 件, want 1 件", len(got.Kyous))
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("動いている間に消せない: %v", err)
	}
	if got := s.find(semanticQuery("検索文")); len(got.Kyous) != 0 || got.SemanticPendingCount != 1 {
		t.Errorf("消した後: kyous = %d 件 pending = %d 件, want 0 件 1 件", len(got.Kyous), got.SemanticPendingCount)
	}
}
