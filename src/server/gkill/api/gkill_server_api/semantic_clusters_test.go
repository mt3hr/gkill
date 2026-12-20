package gkill_server_api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// 意味検索の概念（検索文なしの一覧）・多様性・関わりのある記録・ファイルを API 越しに確かめる。
//
// 記録のベクトルは、話題ごとに決めた向きに小さなゆらぎを足して作る。モデルは動かさないので、毎回同じ結果になる。

// postOK は、成功するはずの要求を送る。
func (s semanticTestServer) postOK(path string, request map[string]any, response any) {
	s.t.Helper()
	request["session_id"], request["locale_name"] = s.sessionID, "en"
	raw := json.RawMessage{}
	status := s.post(path, request, &raw)
	base := struct {
		Errors []message.GkillError `json:"errors"`
	}{}
	if err := json.Unmarshal(raw, &base); err != nil || status != http.StatusOK || len(base.Errors) != 0 {
		s.t.Fatalf("%s: status = %d errors = %+v (%v)", path, status, base.Errors, err)
	}
	if err := json.Unmarshal(raw, response); err != nil {
		s.t.Fatal(err)
	}
}

// topicVector は topic の向きに、seed で決まるゆらぎを足した長さ1のベクトル。common はどのベクトルにも共通の成分の大きさ
// （文のモデルは、関係の無い文どうしでも近さが高い。画像のモデルはそうではない）。
func topicVector(dim int, topic int, seed uint64, common float32) []float32 {
	random := rand.New(rand.NewPCG(seed, uint64(topic)))
	vector, length := make([]float32, dim), 0.0
	for i := range vector {
		vector[i] = float32(random.NormFloat64() * 0.1 / math.Sqrt(float64(dim)))
		if i == dim-1 {
			vector[i] += common
		}
		if i == topic {
			vector[i] += 0.5
		}
		length += float64(vector[i]) * float64(vector[i])
	}
	for i := range vector {
		vector[i] /= float32(math.Sqrt(length))
	}
	return vector
}

// addTopicVectors は、未作成の文のベクトルを、topicOf が返す話題の向きで作って入れる。
func (s semanticTestServer) addTopicVectors(topicOf func(text string) int) {
	s.t.Helper()
	dim := len(s.embedQuery("x"))
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion}
	for i, text := range s.pending(nil, 0).Texts {
		request.Vectors = append(request.Vectors, req_res.SemanticVector{
			Key: text.Key, Vector: semantic_search.EncodeVector(topicVector(dim, topicOf(text.Text), uint64(i), 1)),
		})
	}
	response := req_res.AddSemanticVectorsResponse{}
	if status := s.post("/api/add_semantic_vectors", request, &response); status != http.StatusOK {
		s.t.Fatalf("add semantic vectors: status = %d errors = %+v", status, response.Errors)
	}
}

func (s semanticTestServer) buildClusters(force bool) req_res.BuildSemanticClustersResponse {
	s.t.Helper()
	response := req_res.BuildSemanticClustersResponse{}
	s.postOK("/api/build_semantic_clusters", map[string]any{"force": force}, &response)
	return response
}

func (s semanticTestServer) clusters(request map[string]any) req_res.GetSemanticClustersResponse {
	s.t.Helper()
	response := req_res.GetSemanticClustersResponse{}
	s.postOK("/api/get_semantic_clusters", request, &response)
	return response
}

// leafClusters は、いちばん細かい概念の全部を、特徴語なども付けて返す。
func (s semanticTestServer) leafClusters(request map[string]any) req_res.GetSemanticClustersResponse {
	s.t.Helper()
	request["flat"], request["detail"], request["terms"] = true, true, 20
	return s.clusters(request)
}

func (s semanticTestServer) findClusters(ids ...string) req_res.GetKyousResponse {
	s.t.Helper()
	return s.find(&find.FindQuery{SemanticClusterIDs: ids, OnlyLatestData: true})
}

func isClusterWarned(messages message.GkillMessages) bool {
	return slices.ContainsFunc(messages, func(m *message.GkillMessage) bool {
		return m.MessageCode == message.FindKyousSemanticClusterUnavailableWarningMessage && m.Level == message.MessageLevelWarning
	})
}

// testTopics は話題と、その話題の文に出てくる語。
var testTopics = []string{"登山", "料理", "読書", "釣行"}

func topicOfText(text string) int {
	return slices.IndexFunc(testTopics, func(topic string) bool { return strings.Contains(text, topic) })
}

const testRecordsPerTopic = 15

// addTopicRecords は話題ごとに testRecordsPerTopic 件のメモを作り、文 → ID を返す。話題 i の記録は i か月目の1日から、1日1件。
func (s semanticTestServer) addTopicRecords() map[string]string {
	s.t.Helper()
	ids := map[string]string{}
	for topic, name := range testTopics {
		for i := range testRecordsPerTopic {
			text := fmt.Sprintf("%sの記録 その%d", name, i)
			ids[text] = addTestKmemoWithRelatedTime(s.t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(0, topic, i))
		}
	}
	s.addTopicVectors(topicOfText)
	return ids
}

func mustClusterOf(t *testing.T, clusters []req_res.SemanticCluster, term string) req_res.SemanticCluster {
	t.Helper()
	for _, cluster := range clusters {
		if slices.Contains(cluster.Terms, term) {
			return cluster
		}
	}
	t.Fatalf("特徴語 %q の概念が無い: %+v", term, clusters)
	return req_res.SemanticCluster{}
}

// TestSemanticClustersAndOr は、いくつもの概念を「どれか」と「全部」で絞り込めることを見る（話題どうしは近くないので、全部に入るのは、両方の話題の文を持つ記録だけ）。
func TestSemanticClustersAndOr(t *testing.T) {
	s := newSemanticTestServer(t, true)
	ids := s.addTopicRecords()
	// 登山のメモに、料理のテキストを付ける
	const both = "登山の記録 その3"
	addTestTextTo(t, s.tsURL, s.sessionID, ids[both], "料理の付随テキスト")
	s.addTopicVectors(topicOfText)
	s.buildClusters(false)
	clusters := s.leafClusters(map[string]any{}).Clusters
	climbing, cooking := mustClusterOf(t, clusters, "登山").ID, mustClusterOf(t, clusters, "料理").ID
	findIn := func(isAnd bool, clusterIDs ...string) req_res.GetKyousResponse {
		t.Helper()
		return s.find(&find.FindQuery{SemanticClusterIDs: clusterIDs, SemanticClustersAnd: isAnd, SortType: find.KyouSortClusterCenterNear, OnlyLatestData: true})
	}
	if either := findIn(false, climbing, cooking); len(either.Kyous) != 2*testRecordsPerTopic {
		t.Errorf("どれか = %d 件, want %d 件", len(either.Kyous), 2*testRecordsPerTopic)
	}
	if all := findIn(true, climbing, cooking); len(all.Kyous) != 1 || all.Kyous[0].ID != ids[both] {
		t.Errorf("全部 = %d 件, want 「%s」だけ", len(all.Kyous), both)
	}
	if one := findIn(true, climbing); len(one.Kyous) != testRecordsPerTopic {
		t.Errorf("1つだけを「全部」で = %d 件, want %d 件", len(one.Kyous), testRecordsPerTopic)
	}
	// 無くなった概念があれば、残りだけでは絞らない
	const gone = "c000000000000"
	if missing := findIn(true, climbing, gone); len(missing.Kyous) != 0 || !isClusterWarned(missing.Messages) {
		t.Errorf("無くなった概念も入れた「全部」 = %d 件, want 0 件と警告", len(missing.Kyous))
	}
	if missing := findIn(false, climbing, gone); len(missing.Kyous) != testRecordsPerTopic || !isClusterWarned(missing.Messages) {
		t.Errorf("無くなった概念も入れた「どれか」 = %d 件, want %d 件と警告", len(missing.Kyous), testRecordsPerTopic)
	}
}

// TestSemanticResultHasOneRowPerRecord は、打刻の開始と終了のように2行ある記録も、意味で絞った一覧では1行で、
// 概念の件数と一覧の件数が同じ記録を数えていることを見る。
func TestSemanticResultHasOneRowPerRecord(t *testing.T) {
	s := newSemanticTestServer(t, true)
	s.addTopicRecords()
	end := semanticTestNow.Add(3 * time.Hour)
	timeIs := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "登山の打刻", semanticTestNow.Add(2*time.Hour), &end)
	mi := addTestCheckedMiWithTimes(t, s.tsURL, s.sessionID, "登山の準備", semanticTestNow.Add(time.Hour), semanticTestNow.Add(4*time.Hour))
	s.addTopicVectors(topicOfText)
	s.buildClusters(false)
	climbing := mustClusterOf(t, s.leafClusters(map[string]any{}).Clusters, "登山").ID

	everyRow := find.FindQuery{OnlyLatestData: true, IncludeEndTimeIs: true, IncludeCreateMi: true, IncludeCheckMi: true}
	from, until := semanticTestNow.Add(150*time.Minute), semanticTestNow.Add(5*time.Hour)
	crossing := everyRow // 打刻の終了と、タスクの完了だけが入る期間
	crossing.CalendarStartTime, crossing.CalendarEndTime = &from, &until
	for _, tt := range []struct {
		name      string
		query     find.FindQuery
		wantCount int
		wantTypes map[string]string
	}{
		{"全期間", everyRow, testRecordsPerTopic + 2, map[string]string{timeIs: "timeis_start", mi: "mi_check"}},
		{"開始が期間の外", crossing, 2, map[string]string{timeIs: "timeis_end", mi: "mi_check"}},
	} {
		if plain := s.find(&tt.query); len(plain.Kyous) <= len(kyouIDSet(plain.Kyous)) && tt.name == "全期間" {
			t.Fatalf("%s: 意味で絞らない一覧に、2行ある記録が無い", tt.name)
		}
		counted := s.clusters(map[string]any{"query": tt.query, "cluster_ids": []string{climbing}}).Clusters
		if len(counted) != 1 || counted[0].RecordCount != tt.wantCount {
			t.Fatalf("%s: 概念の件数 = %+v, want %d", tt.name, counted, tt.wantCount)
		}
		query := tt.query
		query.SemanticClusterIDs = []string{climbing}
		for _, sortType := range []find.KyouSortType{"", find.KyouSortRelatedTimeAsc, find.KyouSortClusterCenterNear} {
			query.SortType = sortType
			found := s.find(&query).Kyous
			if len(found) != tt.wantCount || len(kyouIDSet(found)) != tt.wantCount {
				t.Errorf("%s: 並び順 %q の一覧 = %d 行 %d 記録, want どちらも %d", tt.name, sortType, len(found), len(kyouIDSet(found)), tt.wantCount)
			}
			for _, kyou := range found {
				if want, exist := tt.wantTypes[kyou.ID]; exist && kyou.DataType != want {
					t.Errorf("%s: 残った行 = %s, want %s", tt.name, kyou.DataType, want)
				}
			}
		}
	}
	mcp := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{
		"semantic_cluster_ids": []string{climbing}, "include_end_timeis": true, "include_create_mi": true, "include_check_mi": true,
	}, map[string]any{"count_only": true})
	if *mcp.TotalCount != testRecordsPerTopic+2 {
		t.Errorf("MCP の件数 = %d, want %d", *mcp.TotalCount, testRecordsPerTopic+2)
	}
}

// TestSemanticClustersFindTopicsWithoutQuery は、検索文なしで話題が分かれて一覧され、その概念で記録を絞り込めることを見る。
func TestSemanticClustersFindTopicsWithoutQuery(t *testing.T) {
	s := newSemanticTestServer(t, true)
	ids := s.addTopicRecords()
	// 気分値だけの記録は、文が無いので数えない
	addTestLantana(t, s.tsURL, s.sessionID, 5)

	// 画面は、分類を作るまで「概念」の項目を出さない
	isListed := func() bool {
		t.Helper()
		response := req_res.GetApplicationConfigResponse{}
		s.postOK("/api/get_application_config", map[string]any{}, &response)
		return response.ApplicationConfig.IsSemanticClusterAvailable
	}
	if isListed() {
		t.Error("分類を作っていないのに is_semantic_cluster_available = true")
	}
	if before := s.clusters(map[string]any{}); before.Status != string(semantic_search.StatusClustersNotBuilt) || len(before.Clusters) != 0 {
		t.Errorf("作る前 = %s %d 件", before.Status, len(before.Clusters))
	}
	if build := s.buildClusters(false); !build.IsBuilt || build.TextCount != len(ids) || build.ImageCount != 0 || build.TopCount == 0 {
		t.Fatalf("build = %+v", build)
	}
	if s.buildClusters(false).IsBuilt {
		t.Error("変わっていないのに作り直している")
	}
	if !isListed() {
		t.Error("分類を作ったのに is_semantic_cluster_available = false")
	}

	// 既定では、名前と件数だけ
	for _, cluster := range s.clusters(map[string]any{}).Clusters {
		if topicOfText(cluster.Name) == -1 || cluster.RecordCount == 0 || cluster.Terms != nil || cluster.Representatives != nil || cluster.FirstTime != nil {
			t.Errorf("既定の一覧 = %+v", cluster)
		}
	}
	list := s.leafClusters(map[string]any{"representatives": 3, "peripherals": 2})
	if list.Status != "ok" || list.CandidateRecords != len(ids)+1 || list.AssignedRecords != len(ids) || list.PendingRecords != 0 {
		t.Errorf("一覧 = %s 候補 %d 所属 %d 未作成 %d", list.Status, list.CandidateRecords, list.AssignedRecords, list.PendingRecords)
	}
	total := 0
	if list.Unassigned != nil {
		total = list.Unassigned.RecordCount
	}
	for _, cluster := range list.Clusters {
		total += cluster.RecordCount
		if cluster.DistinctCount != cluster.RecordCount || len(cluster.Terms) == 0 {
			t.Errorf("概念 = %+v", cluster)
			continue
		}
		topic := topicOfText(cluster.Terms[0])
		for _, sample := range append(slices.Clone(cluster.Representatives), cluster.Peripherals...) {
			if topicOfText(sample.Text) != topic || ids[sample.Text] != sample.ID || sample.Field != "content" {
				t.Errorf("%s の例 = %+v", cluster.Terms[0], sample)
			}
		}
		if len(cluster.Representatives) != min(3, cluster.RecordCount) {
			t.Errorf("代表 = %d 件", len(cluster.Representatives))
		}
	}
	if total < len(ids) {
		t.Errorf("概念と未分類の合計 = %d 件, want %d 件以上", total, len(ids))
	}

	// 概念の ID で記録を絞り込むと、その概念の件数と同じになる
	climbing := mustClusterOf(t, list.Clusters, "登山")
	found := s.find(&find.FindQuery{SemanticClusterIDs: []string{climbing.ID}, SortType: find.KyouSortClusterCenterFar, OnlyLatestData: true})
	if len(found.Kyous) != climbing.RecordCount {
		t.Errorf("絞り込み = %d 件, want %d 件", len(found.Kyous), climbing.RecordCount)
	}
	for i, kyou := range found.Kyous {
		if _, exist := found.SemanticCenterDistances[kyou.ID]; !exist || (i > 0 && found.SemanticCenterDistances[found.Kyous[i-1].ID] < found.SemanticCenterDistances[kyou.ID]) {
			t.Errorf("中心から遠い順になっていない: %d 件目", i)
		}
	}
	if none := s.find(&find.FindQuery{SemanticClusterIDs: []string{}, OnlyLatestData: true}); len(none.Kyous) != 0 {
		t.Errorf("空の指定 = %d 件, want 0 件", len(none.Kyous))
	}

	// 作り直しても ID は変わらない
	for range 2 {
		s.buildClusters(true)
		if again := s.findClusters(climbing.ID); len(again.Kyous) != climbing.RecordCount || isClusterWarned(again.Messages) {
			t.Errorf("作り直した後 = %d 件, want %d 件", len(again.Kyous), climbing.RecordCount)
		}
	}
	// 無くなった概念は、別の記録を返したり条件を外したりせず、警告を出す。残りの概念では探せる
	const gone = "c0123456789ab"
	if stale := s.findClusters(gone); len(stale.Kyous) != 0 || !isClusterWarned(stale.Messages) {
		t.Errorf("無い概念 = %d 件 messages = %+v", len(stale.Kyous), stale.Messages)
	}
	if mixed := s.findClusters(gone, climbing.ID); len(mixed.Kyous) != climbing.RecordCount || !isClusterWarned(mixed.Messages) {
		t.Errorf("一部が無い概念 = %d 件 messages = %+v", len(mixed.Kyous), mixed.Messages)
	}
	if list := s.clusters(map[string]any{"cluster_ids": []string{gone}}); list.Status != string(semantic_search.StatusClusterNotFound) {
		t.Errorf("無い概念の一覧 = %s", list.Status)
	}
}

// TestSemanticClustersDoNotLeakExcludedRecords は、条件で外れた記録が、件数・語・例・期間・関わりのどれにも出ないことを見る。
func TestSemanticClustersDoNotLeakExcludedRecords(t *testing.T) {
	s := newSemanticTestServer(t, true)
	ids := s.addTopicRecords()
	for i := range 4 {
		text := fmt.Sprintf("登山の記録 極秘計画%d", i)
		ids[text] = addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(1, 0, i))
		addTestTagTo(t, s.tsURL, s.sessionID, ids[text], "hidden")
	}
	s.addTopicVectors(topicOfText)
	s.buildClusters(true)

	everything := s.leafClusters(map[string]any{})
	if b, _ := json.Marshal(everything); !strings.Contains(string(b), "極秘計画") {
		t.Fatal("条件なしの一覧に、隠す前の語が無い（テストの前提が崩れている）")
	}
	query := map[string]any{"tags": []string{"no tags"}, "hide_tags": []string{"hidden"}}
	list := s.leafClusters(map[string]any{"query": query, "representatives": 20, "peripherals": 20})
	b, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "極秘計画") || strings.Contains(string(b), "hidden") || strings.Contains(string(b), "2025-") {
		t.Errorf("隠した記録の中身が出ている: %s", b)
	}
	climbing := mustClusterOf(t, list.Clusters, "登山")
	if list.CandidateRecords != len(testTopics)*testRecordsPerTopic || climbing.RecordCount > testRecordsPerTopic {
		t.Errorf("候補 = %d 件 登山 = %d 件", list.CandidateRecords, climbing.RecordCount)
	}
	for text, id := range ids {
		if strings.Contains(text, "極秘") && strings.Contains(string(b), id) {
			t.Errorf("隠した記録の ID が出ている: %s", text)
		}
	}

	related := req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": ids["登山の記録 その3"], "query": query, "limit": 100}, &related)
	if b, _ := json.Marshal(related); strings.Contains(string(b), "極秘計画") {
		t.Errorf("関わりのある記録に、隠した記録が出ている: %s", b)
	}
}

// TestSemanticClusterSorts は、並び順と、期間・語・関わりでの探し方を見る。
func TestSemanticClusterSorts(t *testing.T) {
	s := newSemanticTestServer(t, true)
	s.addTopicRecords()
	// 料理の記録と同じ日の少し後に、いつも釣行の記録がある
	for i := range 8 {
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, fmt.Sprintf("釣行の前の準備%d", i), semanticTestNow.AddDate(0, 1, i).Add(20*time.Minute))
	}
	s.addTopicVectors(topicOfText)
	s.buildClusters(true)

	topics := func(request map[string]any) []int {
		t.Helper()
		got := []int{}
		for _, cluster := range s.leafClusters(request).Clusters {
			topic := -1
			for _, term := range cluster.Terms {
				topic = max(topic, topicOfText(term))
			}
			if !slices.Contains(got, topic) {
				got = append(got, topic)
			}
		}
		return got
	}
	if got := topics(map[string]any{"sort": "faded"}); got[0] != 0 {
		t.Errorf("昔だけの順 = %v, want 登山が先", got)
	}
	if got := topics(map[string]any{"sort": "newest"}); got[len(got)-1] != 0 {
		t.Errorf("最近出てきた順 = %v, want 登山が最後", got)
	}
	month := map[string]any{
		"calendar_start_time": semanticTestNow.AddDate(0, 2, 0).Format(time.RFC3339), "calendar_end_time": semanticTestNow.AddDate(0, 3, -1).Format(time.RFC3339),
	}
	if got := topics(map[string]any{"query": month, "sort": "distinctive"}); !slices.Equal(got, []int{2}) {
		t.Errorf("その期間の概念 = %v, want 読書だけ", got)
	}
	if got := topics(map[string]any{"contains": "釣"}); !slices.Equal(got, []int{3}) {
		t.Errorf("語での絞り込み = %v, want 釣行だけ", got)
	}

	cooking := mustClusterOf(t, s.leafClusters(map[string]any{}).Clusters, "料理")
	related := s.leafClusters(map[string]any{"related_to": cooking.ID})
	fishing := mustClusterOf(t, related.Clusters, "釣行")
	if r := fishing.Relation; r == nil || r.NearbyDays < 3 || r.NearbyLift == nil || *r.NearbyLift <= 1 || r.SemanticSimilarity == nil || r.SharedRecords != 0 {
		t.Errorf("料理と釣行の関わり = %+v", fishing.Relation)
	}
	climbing := mustClusterOf(t, related.Clusters, "登山")
	if r := climbing.Relation; r == nil || r.NearbyRecords != 0 {
		t.Errorf("料理と登山の関わり = %+v", climbing.Relation)
	}
	for _, cluster := range related.Clusters {
		if cluster.ID == cooking.ID {
			t.Error("元の概念そのものが入っている")
		}
	}
}

// TestSemanticDiversity は、多様性を指定すると似た記録ばかりにならないこと、指定しなければ今までどおりなことを見る。
func TestSemanticDiversity(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	// 検索文に近い順に、ほとんど同じ文が10件、少し遠い別の文が2件
	dim := len(s.embedQuery(query))
	queryVector := s.embedQuery(query)
	for i := range 10 {
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, fmt.Sprintf("似た文%d", i), semanticTestNow)
	}
	for i := range 2 {
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, fmt.Sprintf("別の文%d", i), semanticTestNow)
	}
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, LocaleName: "en", ModelVersion: tinySemanticModelVersion}
	for i, text := range s.pending(nil, 0).Texts {
		similarity, axis := 0.95, 1
		if strings.HasPrefix(text.Text, "別") {
			similarity, axis = 0.9, 2+i%dim
		}
		vector := vectorWithSimilarity(queryVector, similarity)
		// 検索文に直交する向きを、文の集まりごとに変える
		vector[axis] += 0.2
		length := 0.0
		for _, v := range vector {
			length += float64(v) * float64(v)
		}
		for d := range vector {
			vector[d] /= float32(math.Sqrt(length))
		}
		request.Vectors = append(request.Vectors, req_res.SemanticVector{Key: text.Key, Vector: semantic_search.EncodeVector(vector)})
	}
	response := req_res.AddSemanticVectorsResponse{}
	s.post("/api/add_semantic_vectors", request, &response)

	others := func(diversity *float64) int {
		t.Helper()
		q := semanticQuery(query)
		q.SemanticTopK, q.SemanticDiversity = new(4), diversity
		found := s.find(q)
		if len(found.Kyous) != 4 {
			t.Fatalf("kyous = %d 件, want 4 件", len(found.Kyous))
		}
		count := 0
		for _, kyou := range found.Kyous {
			histories := req_res.GetKmemoResponse{}
			s.postOK("/api/get_kmemo", map[string]any{"id": kyou.ID}, &histories)
			if strings.HasPrefix(histories.KmemoHistories[0].Content, "別") {
				count++
			}
		}
		return count
	}
	if plain, zero, strong := others(nil), others(new(0.0)), others(new(0.7)); plain != zero || strong != 2 {
		t.Errorf("別の文 = 指定なし %d 件・0 で %d 件・0.7 で %d 件, want 同じ・同じ・2 件", plain, zero, strong)
	}
}

const testImageModelVersion = "test-image-1"

// installFakeSemanticImageModel は、画像用のモデルのファイルだけを置く（動かせない。ベクトルは API で直接入れる）。
func installFakeSemanticImageModel(t *testing.T) (vectorVersion string) {
	t.Helper()
	packageDir := filepath.Join(gkill_options.ToolsDir, "semantic_image")
	if err := os.MkdirAll(filepath.Join(packageDir, "fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	program := "llama-server"
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	for _, name := range []string{"model.gguf", "projector.gguf", program} {
		if err := os.WriteFile(filepath.Join(packageDir, "fake", name), []byte("fake"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	record := fmt.Sprintf(`{"version": "%s+engine", "source": "gkill", "dir": "fake"}`, testImageModelVersion)
	if err := os.WriteFile(filepath.Join(packageDir, "installed.json"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	version, ok := semantic_search.ImageModelVersion()
	if !ok {
		t.Fatal("置いた画像用のモデルが見つからない")
	}
	return version
}

func (s semanticTestServer) upload(fileName string, content []byte) string {
	s.t.Helper()
	response := req_res.UploadFilesResponse{}
	s.postOK("/api/upload_files", map[string]any{
		"target_rep_name": writableDirectoryRepName(s.t, s.tsURL, s.sessionID), "conflict_behavior": req_res.Rename,
		"files": []map[string]any{{"file_name": fileName, "data_base64": base64.StdEncoding.EncodeToString(content), "last_modified": semanticTestNow}},
	}, &response)
	if len(response.UploadedKyous) != 1 {
		s.t.Fatalf("uploaded = %+v", response)
	}
	return response.UploadedKyous[0].ID
}

func (s semanticTestServer) pendingFiles(request map[string]any) req_res.GetSemanticPendingFilesResponse {
	s.t.Helper()
	response := req_res.GetSemanticPendingFilesResponse{}
	s.postOK("/api/get_semantic_pending_files", request, &response)
	return response
}

// TestSemanticFiles は、ファイルの中の文が、場所つきで見つかることを見る。途中で止まっても続きから作れる。
func TestSemanticFiles(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query = "検索文"
	id := s.upload("report.txt", []byte("first"))

	if images := s.pendingFiles(map[string]any{"kind": "image"}); images.TotalCount != 0 || images.ImageModelVersion != "" {
		t.Errorf("画像用のモデルが無いのに = %+v", images)
	}
	pending := s.pendingFiles(map[string]any{"kind": "document"})
	if pending.TotalCount != 1 || pending.Files[0].ID != id || !strings.HasSuffix(filepath.ToSlash(pending.Files[0].Path), "/report.txt") {
		t.Fatalf("pending files = %+v", pending)
	}
	if found := s.find(semanticQuery(query)); found.SemanticPendingCount != 1 {
		t.Errorf("調べていないファイルが未作成に数えられていない: %d", found.SemanticPendingCount)
	}

	file := func(status string, texts ...string) map[string]any {
		segments := []map[string]any{}
		for i, text := range texts {
			segments = append(segments, map[string]any{"target": "file", "key": semantic_search.KeyOfText(text), "locator": fmt.Sprintf("page:%d", i+1), "excerpt": text})
		}
		return map[string]any{"id": id, "kind": "document", "size": pending.Files[0].Size, "mod_time": pending.Files[0].ModTime, "status": status, "segments": segments}
	}
	added := req_res.AddSemanticFilesResponse{}
	s.postOK("/api/add_semantic_files", map[string]any{"files": []any{file("ok", "一頁目の文", "二頁目の文")}}, &added)
	if len(added.MissingKeys) != 2 {
		t.Fatalf("missing keys = %v", added.MissingKeys)
	}
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 1 {
		t.Error("ベクトルを送る前に止まったファイルが、続きとして返らない")
	}
	queryVector := s.embedQuery(query)
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion, Vectors: []req_res.SemanticVector{
		{Key: semantic_search.KeyOfText("一頁目の文"), Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, 0.5))},
		{Key: semantic_search.KeyOfText("二頁目の文"), Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, 0.9))},
	}}
	if status := s.post("/api/add_semantic_vectors", request, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 0 {
		t.Errorf("調べ終えたファイルが残っている: %+v", again)
	}

	mcp := req_res.GetKyousMCPResponse{}
	s.postOK("/api/get_kyous_mcp", map[string]any{"query": semanticQuery(query)}, &mcp)
	if len(mcp.Kyous) != 1 || mcp.Kyous[0].ID != id || mcp.Kyous[0].SemanticTarget != "file" || mcp.Kyous[0].SemanticLocator != "page:2" || mcp.Kyous[0].SemanticMatchedText != "二頁目の文" {
		t.Errorf("ファイルの検索 = %+v", mcp.Kyous)
	}
	want := map[string]req_res.SemanticLocation{id: {Locator: "page:2", Text: "二頁目の文"}}
	if found := s.find(semanticQuery(query)); !maps.Equal(found.SemanticLocations, want) {
		t.Errorf("画面に出す場所 = %+v", found.SemanticLocations)
	}
	textOnly := semanticQuery(query)
	textOnly.SemanticTargets = []string{"text"}
	if found := s.find(textOnly); len(found.Kyous) != 0 {
		t.Errorf("文だけの検索にファイルが出ている: %d 件", len(found.Kyous))
	}

	// 壊れたファイルは、理由を覚えて飛ばし、頼まれたときだけ調べ直す
	s.postOK("/api/add_semantic_files", map[string]any{"files": []any{file("broken")}}, &added)
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 0 {
		t.Error("壊れたファイルを何度も調べようとしている")
	}
	if again := s.pendingFiles(map[string]any{"kind": "document", "retry_failed": true}); again.TotalCount != 1 {
		t.Error("壊れたファイルを調べ直せない")
	}
	status := req_res.GetSemanticStatusResponse{}
	s.postOK("/api/get_semantic_status", map[string]any{}, &status)
	if !status.IsEnabled || status.Files["broken"] != 1 || len(status.FailedFiles) != 1 || status.FailedFiles[0].ID != id || status.PreparedTexts != 2 {
		t.Errorf("status = %+v", status)
	}

	for name, bad := range map[string]map[string]any{
		"知らない状態": file("unknown"), "知らない種類": {"id": id, "kind": "x", "status": "ok"},
	} {
		if code := s.post("/api/add_semantic_files", map[string]any{"session_id": s.sessionID, "files": []any{bad}}, &added); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, code)
		}
	}
}

// TestSemanticImages は、画像のベクトルが文のものと混ざらず、画像の概念と似た画像が見つかることを見る。
func TestSemanticImages(t *testing.T) {
	s := newSemanticTestServer(t, true)
	version := installFakeSemanticImageModel(t)
	vectors, files := []req_res.SemanticVector{}, []map[string]any{}
	ids := []string{}
	for i := range 12 {
		id := s.upload(fmt.Sprintf("photo%d.png", i), append(tinyPNGBytes(t), byte(i)))
		ids = append(ids, id)
		addTestTextTo(t, s.tsURL, s.sessionID, id, []string{"海辺の写真", "山頂の写真"}[i%2]+fmt.Sprint(i))
	}
	pending := s.pendingFiles(map[string]any{"kind": "image"})
	if pending.TotalCount != len(ids) || pending.ImageModelVersion != version {
		t.Fatalf("pending = %d 件 %q", pending.TotalCount, pending.ImageModelVersion)
	}
	for _, file := range pending.Files {
		i := slices.Index(ids, file.ID)
		key := semantic_search.KeyOfContent([]byte{byte(i)})
		files = append(files, map[string]any{"id": file.ID, "kind": "image", "size": file.Size, "mod_time": file.ModTime, "status": "ok", "segments": []map[string]any{{"target": "image", "key": key}}})
		vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(topicVector(512, i%2, uint64(i), 0.2))})
	}
	added := req_res.AddSemanticFilesResponse{}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &added)
	if len(added.MissingKeys) != len(ids) {
		t.Fatalf("missing = %d", len(added.MissingKeys))
	}
	if status := s.post("/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: version, Vectors: vectors}, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	s.buildClusters(true)
	// 文が1つも無くても、画像だけで概念ができる
	list := s.leafClusters(map[string]any{})
	if len(list.Clusters) != 2 || list.Clusters[0].ImageRecordCount != list.Clusters[0].RecordCount {
		t.Fatalf("画像の概念 = %+v", list)
	}
	sea := mustClusterOf(t, list.Clusters, "海辺")
	if sea.RecordCount != len(ids)/2 {
		t.Errorf("海辺 = %d 件 一覧 = %+v 未分類 = %+v", sea.RecordCount, list.Clusters, list.Unassigned)
	}
	// 例にはファイルの名前が付き、URL は頼んだときだけ付く
	for _, isWithURL := range []bool{false, true} {
		list := s.leafClusters(map[string]any{"with_file_url": isWithURL})
		for _, sample := range mustClusterOf(t, list.Clusters, "海辺").Representatives {
			if !strings.HasPrefix(sample.FileName, "photo") || strings.Contains(sample.FileURL, sample.FileName) != isWithURL {
				t.Errorf("画像の例 = %+v", sample)
			}
		}
	}
	related := req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": ids[0]}, &related)
	if len(related.SimilarInMeaning.Kyous) != len(ids)/2-1 || len(related.Clusters) == 0 || related.Clusters[0].ID != sea.ID {
		t.Errorf("似た画像 = %d 件 概念 = %+v", len(related.SimilarInMeaning.Kyous), related.Clusters)
	}
	for _, kyou := range related.SimilarInMeaning.Kyous {
		if slices.Index(ids, kyou.ID)%2 != 0 || kyou.SemanticTarget != "image" {
			t.Errorf("似た画像 = %+v", kyou)
		}
	}
}

// TestSemanticAudioIsNotPendingDocument は、録音を「文にしていないファイル」に数えないことを見る。
// 録音は画像用のモデルで計算するので、そのモデルが無い環境では、待っても作られない。
func TestSemanticAudioIsNotPendingDocument(t *testing.T) {
	s := newSemanticTestServer(t, true)
	s.addTopicRecords()
	s.buildClusters(true)
	before := s.clusters(map[string]any{})
	s.upload("録音.mp3", []byte("ID3"))
	if after := s.clusters(map[string]any{}); after.Status != "ok" || after.PendingRecords != before.PendingRecords {
		t.Errorf("録音を足した後の未作成 = %d（前は %d） %s", after.PendingRecords, before.PendingRecords, after.Status)
	}
	s.upload("文書.txt", []byte("まだ調べていない文書です"))
	if after := s.clusters(map[string]any{}); after.PendingRecords != before.PendingRecords+1 {
		t.Errorf("文書を足した後の未作成 = %d（前は %d）", after.PendingRecords, before.PendingRecords)
	}
}

// TestSemanticImagesJoinTextClusters は、画像が意味の合う文の概念に入り、合うものの無い画像だけが別の概念になることを見る。
func TestSemanticImagesJoinTextClusters(t *testing.T) {
	s := newSemanticTestServer(t, true)
	version := installFakeSemanticImageModel(t)
	s.addTopicRecords()
	addVectors := func(version string, vectors []req_res.SemanticVector) {
		t.Helper()
		if status := s.post("/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: version, Vectors: vectors}, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
			t.Fatalf("add vectors = %d", status)
		}
	}
	// 登山・料理と、どの文にも無い話題の画像。文もタグも付けない（付いているものからは、どの話題か分からない）
	imageTopics := []int{0, 1, len(testTopics) + 1}
	topicOfImage, files, vectors := map[string]int{}, []map[string]any{}, []req_res.SemanticVector{}
	for i := range 8 * len(imageTopics) {
		id, topic := s.upload(fmt.Sprintf("%d.png", i), append(tinyPNGBytes(t), byte(i))), imageTopics[i%len(imageTopics)]
		topicOfImage[id] = topic
		key := semantic_search.KeyOfContent([]byte{byte(i)})
		vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(topicVector(512, topic, uint64(i), 0.2))})
		files = append(files, map[string]any{"id": id, "kind": "image", "status": "ok", "segments": []map[string]any{{"target": "image", "key": key}}})
	}
	for _, file := range s.pendingFiles(map[string]any{"kind": "image"}).Files {
		i := slices.IndexFunc(files, func(f map[string]any) bool { return f["id"] == file.ID })
		files[i]["size"], files[i]["mod_time"] = file.Size, file.ModTime
	}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &req_res.AddSemanticFilesResponse{})
	addVectors(version, vectors)

	bridgeVersion := semantic_search.BridgeModelVersion(version)
	pendingBridge := func() req_res.GetSemanticPendingTextsResponse {
		t.Helper()
		response := req_res.GetSemanticPendingTextsResponse{}
		s.postOK("/api/get_semantic_pending_texts", map[string]any{"model_version": bridgeVersion}, &response)
		return response
	}
	if pending := pendingBridge(); pending.TotalCount != 0 {
		t.Errorf("概念を作る前から %d 件ある", pending.TotalCount)
	}
	s.buildClusters(false)
	// 代表の文を計算するまでは、画像を入れない（全部が、どの文の概念にも合わない画像になってしまう）
	for _, cluster := range s.leafClusters(map[string]any{}).Clusters {
		if cluster.ImageRecordCount != 0 {
			t.Errorf("比べるデータが無いのに画像が入っている: %+v", cluster)
		}
	}
	pending := pendingBridge()
	if pending.TotalCount < len(testTopics) {
		t.Fatalf("計算する文 = %+v", pending)
	}
	vectors = nil
	for i, text := range pending.Texts {
		// 文は、画像には無い成分（文であること）を持つ
		vectors = append(vectors, req_res.SemanticVector{Key: text.Key, Vector: semantic_search.EncodeVector(topicVector(512, topicOfText(text.Text), uint64(100+i), 0.8))})
	}
	addVectors(bridgeVersion, vectors)
	if again := pendingBridge(); again.TotalCount != 0 {
		t.Errorf("計算した文が残っている: %+v", again)
	}
	before := mustClusterOf(t, s.leafClusters(map[string]any{}).Clusters, "料理")
	if build := s.buildClusters(false); !build.IsBuilt || build.ImageCount != len(files) {
		t.Errorf("代表の文がそろった後 = %+v", build)
	}
	list := s.leafClusters(map[string]any{"representatives": 1})
	cooking := mustClusterOf(t, list.Clusters, "料理")
	if cooking.ID != before.ID || cooking.ImageRecordCount != 8 || cooking.RecordCount != before.RecordCount+8 {
		t.Errorf("料理 = %+v, 画像を入れる前 = %+v", cooking, before)
	}
	imageCount := 0
	for _, kyou := range s.findClusters(cooking.ID).Kyous {
		if topic, isImage := topicOfImage[kyou.ID]; isImage {
			imageCount++
			if topic != 1 {
				t.Errorf("料理の概念に、別の話題の画像が入っている: %d", topic)
			}
		}
	}
	if imageCount != 8 {
		t.Errorf("料理を選んで出た画像 = %d 件", imageCount)
	}
	alone := slices.IndexFunc(list.Clusters, func(c req_res.SemanticCluster) bool { return c.ImageRecordCount == c.RecordCount })
	if alone == -1 || list.Clusters[alone].RecordCount != 8 || topicOfImage[list.Clusters[alone].Representatives[0].ID] != imageTopics[2] {
		t.Errorf("画像だけの概念 = %+v", list.Clusters)
	}
	// 合わない画像の概念に、記録に無い言葉の名前を付けない（名前にできるものが無ければ空のまま）
	if name := list.Clusters[alone].Name; name != "" {
		t.Errorf("画像だけの概念の名前 = %q", name)
	}

	// 画像用のモデルを外しても、文の概念はそのまま使える
	if err := os.RemoveAll(filepath.Join(gkill_options.ToolsDir, "semantic_image")); err != nil {
		t.Fatal(err)
	}
	if texts := s.leafClusters(map[string]any{}); texts.Status != "ok" || mustClusterOf(t, texts.Clusters, "料理").ID != cooking.ID {
		t.Errorf("画像用のモデルを外した後 = %+v", texts)
	}
}

// TestSemanticClusterTree は、広い概念の件数が中の記録の重複を除いた数で、選ぶと中の全部が出ることと、条件を変えても木の形が変わらないことを見る。
func TestSemanticClusterTree(t *testing.T) {
	s := newSemanticTestServer(t, true)
	// 10の話題が5つずつ2つの広いテーマに分かれる
	topics := []string{"春", "夏", "秋", "冬", "朝", "昼", "夜", "東", "西", "南"}
	for topic, name := range topics {
		for i := range 10 {
			addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, fmt.Sprintf("%sの話 その%d", name, i), semanticTestNow.AddDate(0, topic, i))
		}
	}
	dim := len(s.embedQuery("x"))
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion}
	for i, text := range s.pending(nil, 0).Texts {
		topic := slices.IndexFunc(topics, func(name string) bool { return strings.HasPrefix(text.Text, name) })
		vector := topicVector(dim, topic, uint64(i), 1)
		wide := topicVector(dim, len(topics)+topic/5, uint64(i), 0)
		length := 0.0
		for d := range vector {
			vector[d] += wide[d]
			length += float64(vector[d]) * float64(vector[d])
		}
		for d := range vector {
			vector[d] /= float32(math.Sqrt(length))
		}
		request.Vectors = append(request.Vectors, req_res.SemanticVector{Key: text.Key, Vector: semantic_search.EncodeVector(vector)})
	}
	if status := s.post("/api/add_semantic_vectors", request, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	s.buildClusters(false)

	shape := func(query map[string]any) (ids []string, counts map[string]int) {
		t.Helper()
		counts = map[string]int{}
		var walk func(clusters []req_res.SemanticCluster, parentID string)
		walk = func(clusters []req_res.SemanticCluster, parentID string) {
			for _, cluster := range clusters {
				if cluster.ParentID != parentID || cluster.ChildCount != len(cluster.Children) {
					t.Errorf("親子 = %+v", cluster)
				}
				ids, counts[cluster.ID] = append(ids, cluster.ID), cluster.RecordCount
				walk(cluster.Children, cluster.ID)
			}
		}
		walk(s.clusters(map[string]any{"depth": 5, "limit": 500, "sort": "size", "query": query}).Clusters, "")
		return ids, counts
	}
	all, counts := shape(nil)
	wide := 0
	for _, cluster := range s.clusters(map[string]any{"depth": 5, "limit": 500}).Clusters {
		if len(cluster.Children) != 0 {
			wide++
		}
	}
	if wide < 2 {
		t.Fatalf("2つの広いテーマに分かれていない: %d 個, %v", wide, counts)
	}
	for _, id := range all {
		if found := s.findClusters(id); len(found.Kyous) != counts[id] {
			t.Errorf("%s を選ぶと %d 件, 一覧では %d 件", id, len(found.Kyous), counts[id])
		}
	}
	half := map[string]any{"calendar_start_time": semanticTestNow.Format(time.RFC3339), "calendar_end_time": semanticTestNow.AddDate(0, 5, -1).Format(time.RFC3339)}
	some, someCounts := shape(half)
	if len(some) == 0 || len(some) >= len(all) {
		t.Errorf("期間で絞った概念 = %d 個（全部で %d 個）", len(some), len(all))
	}
	// 記録の残る概念の並びは、絞る前と同じ
	if kept := slices.DeleteFunc(slices.Clone(all), func(id string) bool { return !slices.Contains(some, id) }); !slices.Equal(kept, some) {
		t.Errorf("並び = %v, want %v", some, kept)
	}
	for id, count := range someCounts {
		if count > counts[id] {
			t.Errorf("絞ったのに増えている: %s", id)
		}
	}
}

// TestRenameSemanticCluster は、付けた名前が作り直しても残り、記録やタグは変わらず、外せば自動の名前に戻ることを見る。
func TestRenameSemanticCluster(t *testing.T) {
	s := newSemanticTestServer(t, true)
	s.addTopicRecords()
	s.buildClusters(false)
	climbing := mustClusterOf(t, s.leafClusters(map[string]any{}).Clusters, "登山")
	nameNow := func() string {
		t.Helper()
		return s.clusters(map[string]any{"cluster_ids": []string{climbing.ID}}).Clusters[0].Name
	}
	rename := func(id string, name string) int {
		t.Helper()
		return s.post("/api/rename_semantic_cluster", map[string]any{"session_id": s.sessionID, "id": id, "name": name}, &req_res.RenameSemanticClusterResponse{})
	}
	if status := rename(climbing.ID, " 週末の山歩き "); status != http.StatusOK || nameNow() != "週末の山歩き" {
		t.Errorf("名前を付けた後 = %d %q", status, nameNow())
	}
	s.buildClusters(true)
	if nameNow() != "週末の山歩き" {
		t.Errorf("作り直した後 = %q", nameNow())
	}
	if found := s.find(&find.FindQuery{Words: []string{"週末の山歩き"}, OnlyLatestData: true}); len(found.Kyous) != 0 {
		t.Error("付けた名前が記録として見つかる")
	}
	for name, tt := range map[string]struct {
		id, name string
		want     int
	}{
		"長すぎる":   {climbing.ID, strings.Repeat("あ", semantic_search.MaxClusterNameRunes+1), http.StatusBadRequest},
		"改行":     {climbing.ID, "a\nb", http.StatusBadRequest},
		"未分類":    {"unassigned", "a", http.StatusNotFound},
		"形の違うID": {"../names", "a", http.StatusBadRequest},
		"無い概念":   {"c0123456789ab", "a", http.StatusNotFound},
	} {
		if status := rename(tt.id, tt.name); status != tt.want {
			t.Errorf("%s = %d, want %d", name, status, tt.want)
		}
	}
	if status := rename(climbing.ID, ""); status != http.StatusOK || nameNow() != climbing.Name {
		t.Errorf("名前を外した後 = %d %q, want %q", status, nameNow(), climbing.Name)
	}
}

// TestGetRelatedKyous は、関わり方ごとに分かれて返ることを見る。
func TestGetRelatedKyous(t *testing.T) {
	s := newSemanticTestServer(t, true)
	target := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "元の記録", semanticTestNow)
	near := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "少し後", semanticTestNow.Add(10*time.Minute))
	far := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "似た文", semanticTestNow.AddDate(0, 0, 10))
	end := semanticTestNow.Add(5 * time.Hour)
	playing := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "打刻", semanticTestNow.Add(-5*time.Hour), &end)
	repost := addTestReKyouTo(t, s.tsURL, s.sessionID, target, semanticTestNow.AddDate(0, 1, 0))
	s.addTopicVectors(func(text string) int {
		if text == "元の記録" || text == "似た文" {
			return 0
		}
		return 1 + len(text)%3
	})

	related := req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": target}, &related)
	names := map[string]string{near: "少し後", far: "似た文", playing: "打刻", repost: "リポスト", target: "元"}
	idsOf := func(group req_res.RelatedKyouGroup) []string {
		got := []string{}
		for _, kyou := range group.Kyous {
			got = append(got, names[kyou.ID]+kyou.Relation)
		}
		slices.Sort(got)
		return got
	}
	if related.Kyou == nil || related.Kyou.Text != "元の記録" {
		t.Errorf("元の記録 = %+v", related.Kyou)
	}
	if got := idsOf(related.Explicit); !slices.Equal(got, []string{"リポストreposted_by", "打刻timeis"}) {
		t.Errorf("明らかなつながり = %v", got)
	}
	if got := idsOf(related.NearbyInTime); !slices.Equal(got, []string{"少し後"}) || *related.NearbyInTime.Kyous[0].SecondsApart != 600 || related.NearbyInTime.Kyous[0].Text != "少し後" {
		t.Errorf("時刻の近い記録 = %+v", related.NearbyInTime)
	}
	if got := idsOf(related.SimilarInMeaning); !slices.Contains(got, "似た文") || slices.Contains(got, "リポスト") {
		t.Errorf("意味の近い記録 = %v", got)
	}
	if related.HasPosition || len(related.NearbyInPlace.Kyous) != 0 {
		t.Errorf("位置の記録が無いのに = %+v", related.NearbyInPlace)
	}

	code := s.post("/api/get_related_kyous", map[string]any{"session_id": s.sessionID, "id": "00000000-0000-0000-0000-000000000000"}, &related)
	if code != http.StatusNotFound {
		t.Errorf("無い記録 = %d, want 404", code)
	}
	// 元の記録を条件で外しても、ID を指定したものは使える。返すのは条件に合うものだけ
	related = req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": target, "query": map[string]any{"rep_types": []string{"timeis"}}}, &related)
	if len(related.NearbyInTime.Kyous) != 0 || !slices.Equal(idsOf(related.Explicit), []string{"打刻timeis"}) {
		t.Errorf("条件つき = %v %v", idsOf(related.NearbyInTime), idsOf(related.Explicit))
	}
}

// TestSemanticVocabularyMatchesMCP は、MCP が受け付ける値が gkill 本体と同じことを見る（MCP は本体を import できない）。
func TestSemanticVocabularyMatchesMCP(t *testing.T) {
	clusterSorts, kyouSorts := []string{}, []string{}
	for _, sort := range semantic_search.ClusterSorts {
		clusterSorts = append(clusterSorts, string(sort))
	}
	for _, sort := range find.KyouSortTypes {
		kyouSorts = append(kyouSorts, string(sort))
	}
	for _, tt := range []struct{ mcp, server []string }{
		{mcp.SemanticClusterSorts.Values(), clusterSorts},
		{mcp.KyouSortTypes.Values(), kyouSorts},
		{mcp.SemanticTargets.Values(), find.SemanticTargetNames},
	} {
		if !slices.Equal(tt.mcp, tt.server) {
			t.Errorf("MCP = %v, gkill = %v", tt.mcp, tt.server)
		}
	}
}

// TestGetKyousMCPEntryCursors は、1件ごとのカーソルのどれからでも、続きが抜けも重なりもなく取れることを見る。
func TestGetKyousMCPEntryCursors(t *testing.T) {
	s := newSemanticTestServer(t, true)
	s.addTopicRecords()
	s.buildClusters(false)
	climbing := mustClusterOf(t, s.leafClusters(map[string]any{}).Clusters, "登山")
	query := &find.FindQuery{SemanticClusterIDs: []string{climbing.ID}, SortType: find.KyouSortClusterCenterFar, OnlyLatestData: true}
	first := req_res.GetKyousMCPResponse{}
	s.postOK("/api/get_kyous_mcp", map[string]any{"query": query, "include_entry_cursors": true}, &first)
	if len(first.Kyous) != climbing.RecordCount || len(first.EntryCursors) != len(first.Kyous) {
		t.Fatalf("kyous = %d 件 entry_cursors = %d 件", len(first.Kyous), len(first.EntryCursors))
	}
	for i, cursor := range first.EntryCursors {
		rest := req_res.GetKyousMCPResponse{}
		s.postOK("/api/get_kyous_mcp", map[string]any{"query": query, "cursor": cursor}, &rest)
		if len(rest.Kyous) != len(first.Kyous)-i-1 || (len(rest.Kyous) != 0 && rest.Kyous[0].ID != first.Kyous[i+1].ID) {
			t.Errorf("%d 件目のカーソルの続き = %d 件", i, len(rest.Kyous))
		}
	}
}
