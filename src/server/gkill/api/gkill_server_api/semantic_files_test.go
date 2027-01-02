package gkill_server_api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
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
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// 意味検索のうち、ファイルの中・画像・多様性・関わりのある記録を API 越しに確かめる。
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

// TestSemanticResultHasOneRowPerRecord は、打刻の開始と終了のように2行ある記録も、意味で絞った一覧では1行になることを見る。
func TestSemanticResultHasOneRowPerRecord(t *testing.T) {
	s := newSemanticTestServer(t, true)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "登山のメモ", semanticTestNow)
	end := semanticTestNow.Add(3 * time.Hour)
	timeIs := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "登山の打刻", semanticTestNow.Add(2*time.Hour), &end)
	mi := addTestCheckedMiWithTimes(t, s.tsURL, s.sessionID, "登山の準備", semanticTestNow.Add(time.Hour), semanticTestNow.Add(4*time.Hour))
	s.addVectors("検索文", map[string]float64{"登山のメモ": 0.9, "登山の打刻": 0.92, "登山の準備": 0.94})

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
		{"全期間", everyRow, 3, map[string]string{timeIs: "timeis_start", mi: "mi_check"}},
		{"開始が期間の外", crossing, 2, map[string]string{timeIs: "timeis_end", mi: "mi_check"}},
	} {
		if plain := s.find(&tt.query); len(plain.Kyous) <= len(kyouIDSet(plain.Kyous)) && tt.name == "全期間" {
			t.Fatalf("%s: 意味で絞らない一覧に、2行ある記録が無い", tt.name)
		}
		query := tt.query
		query.SemanticText = new("検索文")
		for _, sortType := range []find.KyouSortType{"", find.KyouSortRelatedTimeAsc, find.KyouSortSemanticScore} {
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
		"semantic_text": "検索文", "include_end_timeis": true, "include_create_mi": true, "include_check_mi": true,
	}, map[string]any{"count_only": true})
	if *mcp.TotalCount != 3 {
		t.Errorf("MCP の件数 = %d, want %d", *mcp.TotalCount, 3)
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
	s.postOK("/api/add_semantic_files", map[string]any{"files": []any{file("ok", "一ページ目の文", "二ページ目の文")}}, &added)
	if len(added.MissingKeys) != 2 {
		t.Fatalf("missing keys = %v", added.MissingKeys)
	}
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 1 {
		t.Error("ベクトルを送る前に止まったファイルが、続きとして返らない")
	}
	queryVector := s.embedQuery(query)
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion, Vectors: []req_res.SemanticVector{
		{Key: semantic_search.KeyOfText("一ページ目の文"), Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, 0.5))},
		{Key: semantic_search.KeyOfText("二ページ目の文"), Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, 0.9))},
	}}
	if status := s.post("/api/add_semantic_vectors", request, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 0 {
		t.Errorf("調べ終えたファイルが残っている: %+v", again)
	}

	mcp := req_res.GetKyousMCPResponse{}
	s.postOK("/api/get_kyous_mcp", map[string]any{"query": semanticQuery(query)}, &mcp)
	if len(mcp.Kyous) != 1 || mcp.Kyous[0].ID != id || mcp.Kyous[0].SemanticTarget != "file" || mcp.Kyous[0].SemanticLocator != "page:2" || mcp.Kyous[0].SemanticMatchedText != "二ページ目の文" {
		t.Errorf("ファイルの検索 = %+v", mcp.Kyous)
	}
	want := map[string]req_res.SemanticLocation{id: {Locator: "page:2", Text: "二ページ目の文"}}
	if found := s.find(semanticQuery(query)); !maps.Equal(found.SemanticLocations, want) {
		t.Errorf("画面に出す場所 = %+v", found.SemanticLocations)
	}
	textOnly := semanticQuery(query)
	textOnly.SemanticTargets = []string{"text"}
	if found := s.find(textOnly); len(found.Kyous) != 0 {
		t.Errorf("文だけの検索にファイルが出ている: %d 件", len(found.Kyous))
	}

	// 破損したファイルは、理由を覚えて飛ばし、頼まれたときだけ調べ直す
	s.postOK("/api/add_semantic_files", map[string]any{"files": []any{file("broken")}}, &added)
	if again := s.pendingFiles(map[string]any{"kind": "document"}); again.TotalCount != 0 {
		t.Error("破損したファイルを何度も調べようとしている")
	}
	if again := s.pendingFiles(map[string]any{"kind": "document", "retry_failed": true}); again.TotalCount != 1 {
		t.Error("破損したファイルを調べ直せない")
	}
	status := req_res.GetSemanticStatusResponse{}
	s.postOK("/api/get_semantic_status", map[string]any{}, &status)
	if !status.IsEnabled || status.Files["broken"] != 1 || len(status.FailedFiles) != 1 || status.FailedFiles[0].ID != id || status.PreparedTexts != 2 {
		t.Errorf("status = %+v", status)
	}

	for name, bad := range map[string]map[string]any{
		"未定義の状態": file("unknown"), "未定義の種類": {"id": id, "kind": "x", "status": "ok"},
	} {
		if code := s.post("/api/add_semantic_files", map[string]any{"session_id": s.sessionID, "files": []any{bad}}, &added); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, code)
		}
	}
}

// updateFileRecord は、画面と同じように、最新のバージョンを取って書き換えて送り直す。
// inTx なら、編集の画面と同じくトランザクションで保存する（MCP の更新と復元は、トランザクションを使わない）。
func (s semanticTestServer) updateFileRecord(id string, inTx bool, updateTime time.Time, edit func(*reps.IDFKyou)) {
	s.t.Helper()
	got := req_res.GetIDFKyouResponse{}
	s.postOK("/api/get_idf_kyou", map[string]any{"id": id}, &got)
	if len(got.IDFKyouHistories) == 0 {
		s.t.Fatal("ファイルの記録の履歴が無い")
	}
	current := got.IDFKyouHistories[0]
	edit(&current)
	current.UpdateTime, current.UpdateApp = updateTime, "test"
	request := map[string]any{"idf_kyou": current}
	if inTx {
		request["tx_id"] = "tx-" + id
	}
	s.postOK("/api/update_idf_kyou", request, &req_res.UpdateIDFKyouResponse{})
	if inTx {
		s.postOK("/api/commit_tx", map[string]any{"tx_id": request["tx_id"]}, &req_res.CommitTxResponse{})
	}
}

// TestFileRecordStaysReadableAfterTransaction は、トランザクションで確定したファイルの記録（編集の画面・連鎖削除）が、
// キャッシュの作り直しを待たずに、どこからも読めることを見る。一時テーブルはファイルのパスを持たないので、
// 補わずにキャッシュへ書くと、次にキャッシュを作り直すまで、本文の検索・意味検索・ZIP の中身がそのファイルを読めない。
func TestFileRecordStaysReadableAfterTransaction(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		run := func(name string, test func(t *testing.T, s semanticTestServer, id string, now time.Time)) {
			t.Run(fmt.Sprintf("cache_in_memory=%v/%s", cacheInMemory, name), func(t *testing.T) {
				if cacheInMemory {
					useCacheInMemory(t)
				}
				s := newSemanticTestServer(t, true)
				id := s.upload("report.txt", []byte("first"))
				s.upload("other.txt", []byte("second"))
				test(t, s, id, time.Now().Truncate(time.Second))
			})
		}
		assertPendingFiles := func(t *testing.T, s semanticTestServer, want int) {
			t.Helper()
			if pending := s.pendingFiles(map[string]any{"kind": "document"}); pending.TotalCount != want {
				t.Errorf("意味検索で調べるファイル = %d 件, want %d 件", pending.TotalCount, want)
			}
			s.postOK("/api/get_semantic_pending_texts", map[string]any{"model_version": tinySemanticModelVersion, "remove_unused": true}, &req_res.GetSemanticPendingTextsResponse{})
		}

		run("編集", func(t *testing.T, s semanticTestServer, id string, now time.Time) {
			relatedTime := semanticTestNow.AddDate(0, 0, 1)
			s.updateFileRecord(id, true, now.Add(time.Second), func(x *reps.IDFKyou) { x.RelatedTime = relatedTime })
			for name, query := range map[string]*find.FindQuery{
				"ID": {OnlyLatestData: true, IDs: []string{id}}, "ファイル名": {OnlyLatestData: true, Words: []string{"report"}},
			} {
				found := s.find(query).Kyous
				if len(found) != 1 || found[0].ID != id || !found[0].RelatedTime.Equal(relatedTime) {
					t.Errorf("%sで検索した記録 = %+v, want 日時を直した1件", name, found)
				}
			}
			assertPendingFiles(t, s, 2)
		})
		run("削除", func(t *testing.T, s semanticTestServer, id string, _ time.Time) {
			if result := postDeleteKyouCascade(t, s.tsURL, s.sessionID, id, "idf", ""); len(result.Errors) > 0 {
				t.Fatalf("cascade delete: %+v", result.Errors)
			}
			if found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{id}}).Kyous; len(found) != 0 {
				t.Errorf("削除した記録が検索に出る: %+v", found)
			}
			if found := s.find(&find.FindQuery{OnlyLatestData: true, IncludeDeletedData: true, IDs: []string{id}}).Kyous; len(found) != 1 {
				t.Errorf("削除済みも含めた検索 = %d 件, want 1 件", len(found))
			}
			assertPendingFiles(t, s, 1)
		})
		// 途中のバージョンだけがパスを持たない状態になりうる順。共有ページは全部のバージョンを読む
		run("編集と削除のあとの復元", func(t *testing.T, s semanticTestServer, id string, now time.Time) {
			s.updateFileRecord(id, true, now.Add(time.Second), func(x *reps.IDFKyou) { x.RelatedTime = semanticTestNow })
			if result := postDeleteKyouCascade(t, s.tsURL, s.sessionID, id, "idf", ""); len(result.Errors) > 0 {
				t.Fatalf("cascade delete: %+v", result.Errors)
			}
			s.updateFileRecord(id, false, now.Add(10*time.Second), func(x *reps.IDFKyou) { x.IsDeleted = false })

			device, err := s.gkillAPI.GetDevice()
			if err != nil {
				t.Fatal(err)
			}
			info := addSharedKyouList(t, s.tsURL, s.sessionID, device, `{"keywords":"report","words":[]}`)
			shared := getSharedKyous(t, s.tsURL, info.ShareID)
			if len(shared.Errors) != 0 || len(shared.Kyous) != 1 || len(shared.IDFKyous) == 0 {
				t.Errorf("共有ページ: errors = %+v 記録 = %d 件 ファイル = %d 件", shared.Errors, len(shared.Kyous), len(shared.IDFKyous))
			}
			repositories, err := s.gkillAPI.GkillDAOManager.GetRepositories("admin", device)
			if err != nil {
				t.Fatal(err)
			}
			allowed, err := s.gkillAPI.collectSharedIDFFilePaths(t.Context(), &share_kyou_info.ShareKyouInfo{
				UserID: "admin", Device: device, ViewType: "kyou", FindQueryJSON: info.FindQueryJSON,
			}, repositories)
			if err != nil || len(allowed) != 1 {
				t.Errorf("共有するファイルの許可 = %v (%v), want 1 つの rep", allowed, err)
			}
			assertPendingFiles(t, s, 2)
		})
	}
}

// TestSemanticPendingFilesOnlyFromSameComputer は、ファイルの場所を、同じ PC から直接来た要求にだけ返すことを見る。
// 「ローカルアクセスのみ許可」を外していても、LAN の別の端末やトンネル越しには渡さない。
func TestSemanticPendingFilesOnlyFromSameComputer(t *testing.T) {
	s := newSemanticTestServer(t, true)
	setLocalOnlyAccessForTest(t, s.gkillAPI, false)
	s.upload("report.txt", []byte("first"))
	body, err := json.Marshal(map[string]any{"session_id": s.sessionID, "locale_name": "en", "kind": "document"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name       string
		remoteAddr string
		header     string
		isAccepted bool
	}{
		{"同じ PC", "127.0.0.1:50000", "", true},
		{"同じ PC（IPv6）", "[::1]:50000", "", true},
		{"LAN の別の端末", "192.0.2.10:50000", "", false},
		{"プロキシ経由", "127.0.0.1:50000", "X-Forwarded-For", false},
		{"トンネル経由", "127.0.0.1:50000", "Cf-Connecting-Ip", false},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/get_semantic_pending_files", bytes.NewReader(body))
		request.RemoteAddr = tt.remoteAddr
		if tt.header != "" {
			request.Header.Set(tt.header, "127.0.0.1")
		}
		recorder := httptest.NewRecorder()
		s.gkillAPI.GkillDAOManager.GetRouter().ServeHTTP(recorder, request)
		response := req_res.GetSemanticPendingFilesResponse{}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if tt.isAccepted {
			if recorder.Code != http.StatusOK || len(response.Files) != 1 {
				t.Errorf("%s: status = %d files = %+v, want 200 で1件", tt.name, recorder.Code, response.Files)
			}
			continue
		}
		if recorder.Code != http.StatusBadRequest || len(response.Errors) != 1 || response.Errors[0].ErrorCode != message.InvalidSemanticRequestDataError {
			t.Errorf("%s: status = %d errors = %+v, want 400 の %s", tt.name, recorder.Code, response.Errors, message.InvalidSemanticRequestDataError)
		}
		if len(response.Files) != 0 || response.TotalCount != 0 || strings.Contains(recorder.Body.String(), "report.txt") {
			t.Errorf("%s: 断ったのにファイルの場所か数を返している: %s", tt.name, recorder.Body)
		}
	}
}

// TestSemanticPendingFilesFollowsFileChanges は、調べた後に大きさか更新日時が変わったファイルだけを、もう一度返すことを見る。
func TestSemanticPendingFilesFollowsFileChanges(t *testing.T) {
	s := newSemanticTestServer(t, true)
	changed := s.upload("changed.txt", []byte("first"))
	s.upload("same.txt", []byte("first"))
	documents := map[string]any{"kind": "document"}
	add := func(wantCount int) req_res.SemanticPendingFile {
		t.Helper()
		pending := s.pendingFiles(documents)
		if pending.TotalCount != wantCount || len(pending.Files) != wantCount {
			t.Fatalf("pending files = %+v, want %d 件", pending, wantCount)
		}
		files := []map[string]any{}
		target := req_res.SemanticPendingFile{}
		for _, file := range pending.Files {
			files = append(files, map[string]any{"id": file.ID, "kind": "document", "size": file.Size, "mod_time": file.ModTime, "status": "empty"})
			if file.ID == changed {
				target = file
			}
		}
		s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &req_res.AddSemanticFilesResponse{})
		if again := s.pendingFiles(documents); again.TotalCount != 0 {
			t.Fatalf("調べた直後の pending files = %+v, want 0 件", again)
		}
		return target
	}
	file := add(2)

	// 更新日時は同じで、大きさだけが違う
	if err := os.WriteFile(file.Path, []byte("first and second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file.Path, file.ModTime, file.ModTime); err != nil {
		t.Fatal(err)
	}
	if resized := add(1); resized.ID != changed || resized.Size == file.Size || !resized.ModTime.Equal(file.ModTime) {
		t.Errorf("大きさを変えた後 = %+v（前は %+v）", resized, file)
	}

	// 大きさは同じで、更新日時だけが違う
	if err := os.Chtimes(file.Path, file.ModTime, file.ModTime.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if touched := add(1); touched.ID != changed || !touched.ModTime.Equal(file.ModTime.Add(time.Hour)) {
		t.Errorf("更新日時を変えた後 = %+v", touched)
	}

	// 読めなくなったファイル（外したディスクなど）は飛ばす
	if err := os.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	if removed := s.pendingFiles(map[string]any{"kind": "document", "retry_failed": true}); removed.TotalCount != 0 {
		t.Errorf("無くなったファイルが返っている: %+v", removed)
	}
}

// TestSemanticPendingFilesConditions は、最近の日数・検索条件・件数の上限で絞れることを見る。
func TestSemanticPendingFilesConditions(t *testing.T) {
	s := newSemanticTestServer(t, true)
	old := s.upload("old.txt", []byte("old"))
	recentResponse := req_res.UploadFilesResponse{}
	s.postOK("/api/upload_files", map[string]any{
		"target_rep_name": writableDirectoryRepName(t, s.tsURL, s.sessionID), "conflict_behavior": req_res.Rename,
		"files": []map[string]any{{"file_name": "recent.txt", "data_base64": base64.StdEncoding.EncodeToString([]byte("recent")), "last_modified": time.Now().Add(-time.Hour)}},
	}, &recentResponse)
	recent := recentResponse.UploadedKyous[0].ID

	for _, tt := range []struct {
		name      string
		request   map[string]any
		wantIDs   []string
		wantTotal int
	}{
		{"条件なし（新しい記録のものから）", map[string]any{}, []string{recent, old}, 2},
		{"最近の1日", map[string]any{"recent_days": 1}, []string{recent}, 1},
		{"1件まで。全部の数は変わらない", map[string]any{"limit": 1}, []string{recent}, 2},
		{"検索条件", map[string]any{"query": &find.FindQuery{IDs: []string{old}}}, []string{old}, 1},
		{"検索条件と最近の1日", map[string]any{"query": &find.FindQuery{IDs: []string{old}}, "recent_days": 1}, []string{}, 0},
		// 当てはまる記録が1件も無いときに、「全部の記録」として扱わない
		{"当てはまる記録が無い検索条件", map[string]any{"query": &find.FindQuery{Tags: []string{"TagB"}}}, []string{}, 0},
	} {
		tt.request["kind"] = "document"
		got := s.pendingFiles(tt.request)
		ids := []string{}
		for _, file := range got.Files {
			ids = append(ids, file.ID)
		}
		if !slices.Equal(ids, tt.wantIDs) || got.TotalCount != tt.wantTotal {
			t.Errorf("%s: %v 全部で %d 件, want %v 全部で %d 件", tt.name, ids, got.TotalCount, tt.wantIDs, tt.wantTotal)
		}
	}

	// 一部だけを調べたときの数で、全部を数えたときの残りの数を置き換えない
	status := req_res.GetSemanticStatusResponse{}
	s.postOK("/api/get_semantic_status", map[string]any{}, &status)
	if len(status.Works) != 1 || status.Works[0].Kind != "document" || status.Works[0].RemainingCount != 2 || status.Works[0].TotalCount != 2 || status.Works[0].IsCounting {
		t.Errorf("進み具合 = %+v, want document の残り2件", status.Works)
	}
}

// TestSemanticLongFileIsPenalized は、同じ近さなら、部分の多いファイルが短いファイルより下になることを見る
// （部分が多いほど、偶然近い部分が見つかりやすい）。
func TestSemanticLongFileIsPenalized(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const query, parts = "検索文", 100
	short, long := s.upload("short.txt", []byte("short")), s.upload("long.txt", []byte("long"))
	queryVector := s.embedQuery(query)
	files, vectors := []map[string]any{}, []req_res.SemanticVector{}
	for _, file := range s.pendingFiles(map[string]any{"kind": "document"}).Files {
		count := map[string]int{short: 1, long: parts}[file.ID]
		segments := []map[string]any{}
		for i := range count {
			key := semantic_search.KeyOfText(fmt.Sprint(file.ID, i))
			segments = append(segments, map[string]any{"target": "file", "key": key, "locator": fmt.Sprintf("page:%d", i+1)})
			// どちらのファイルも、いちばん近い部分の近さは同じ
			similarity := 0.5
			if i == count-1 {
				similarity = 0.9
			}
			vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, similarity))})
		}
		files = append(files, map[string]any{"id": file.ID, "kind": "document", "size": file.Size, "mod_time": file.ModTime, "status": "ok", "segments": segments})
	}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &req_res.AddSemanticFilesResponse{})
	request := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion, Vectors: vectors}
	if status := s.post("/api/add_semantic_vectors", request, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}

	found := s.find(semanticQuery(query))
	want := 0.004 * math.Log(parts)
	if got := found.SemanticScores[short] - found.SemanticScores[long]; math.Abs(got-want) > 0.002 {
		t.Errorf("近さ = 短い %v・長い %v（差 %v）, want 差 %v", found.SemanticScores[short], found.SemanticScores[long], got, want)
	}
	if got := found.SemanticScores[short]; math.Abs(got-0.9) > 0.01 {
		t.Errorf("短いファイルの近さ = %v, want 差し引かずに 0.9", got)
	}
	if got := found.SemanticLocations[long].Locator; got != fmt.Sprintf("page:%d", parts) {
		t.Errorf("長いファイルの場所 = %q, want いちばん近い page:%d", got, parts)
	}
}

// TestSemanticImages は、画像のベクトルが文のものと混ざらず、関わりのある記録に似た画像が出ることを見る。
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
	related := req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": ids[0]}, &related)
	if len(related.SimilarInMeaning.Kyous) != len(ids)/2-1 {
		t.Errorf("似た画像 = %d 件", len(related.SimilarInMeaning.Kyous))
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
	const query = "検索文"
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	s.addVectors(query, map[string]float64{"メモ": 0.9})
	before := s.find(semanticQuery(query)).SemanticPendingCount
	s.upload("録音.mp3", []byte("ID3"))
	if after := s.find(semanticQuery(query)).SemanticPendingCount; after != before {
		t.Errorf("録音を足した後の未作成 = %d（前は %d）", after, before)
	}
	s.upload("文書.txt", []byte("まだ調べていない文書です"))
	if after := s.find(semanticQuery(query)).SemanticPendingCount; after != before+1 {
		t.Errorf("文書を足した後の未作成 = %d（前は %d）", after, before)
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
	secret := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "隠した記録", semanticTestNow.Add(time.Minute))
	addTestTagTo(t, s.tsURL, s.sessionID, secret, "hidden")
	s.addTopicVectors(func(text string) int {
		if text == "元の記録" || text == "似た文" || text == "隠した記録" {
			return 0
		}
		return 1 + len(text)%3
	})

	related := req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": target}, &related)
	names := map[string]string{near: "少し後", far: "似た文", playing: "打刻", repost: "リポスト", target: "元", secret: "隠した記録"}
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
	if got := idsOf(related.NearbyInTime); !slices.Contains(got, "隠した記録") || !slices.Contains(idsOf(related.SimilarInMeaning), "隠した記録") {
		t.Fatalf("条件なしなのに、タグを付けた記録が出ていない（テストの前提が崩れている）: %v", got)
	}
	// 条件で外れた記録は、どの関わり方にも、件数にも出ない
	related = req_res.GetRelatedKyousResponse{}
	s.postOK("/api/get_related_kyous", map[string]any{"id": target, "query": map[string]any{"tags": []string{"no tags"}, "hide_tags": []string{"hidden"}}}, &related)
	if b, err := json.Marshal(related); err != nil || strings.Contains(string(b), secret) || strings.Contains(string(b), "隠した記録") {
		t.Errorf("隠した記録が出ている: %s (%v)", b, err)
	}
	if got := idsOf(related.NearbyInTime); !slices.Equal(got, []string{"少し後"}) || related.NearbyInTime.TotalCount != 1 || *related.NearbyInTime.Kyous[0].SecondsApart != 600 || related.NearbyInTime.Kyous[0].Text != "少し後" {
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
	kyouSorts := []string{}
	for _, sort := range find.KyouSortTypes {
		kyouSorts = append(kyouSorts, string(sort))
	}
	for _, tt := range []struct{ mcp, server []string }{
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
	const recordCount = 12
	similarityOf := map[string]float64{}
	for i := range recordCount {
		text := fmt.Sprintf("メモ%d", i)
		similarityOf[text] = 0.98 - float64(i/2)*0.01 // 近さの同じ記録を作る
		addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, text, semanticTestNow.AddDate(0, 0, i))
	}
	s.addVectors("検索文", similarityOf)
	query := semanticQuery("検索文")
	query.SortType = find.KyouSortSemanticScore
	first := req_res.GetKyousMCPResponse{}
	s.postOK("/api/get_kyous_mcp", map[string]any{"query": query, "include_entry_cursors": true}, &first)
	if len(first.Kyous) != recordCount || len(first.EntryCursors) != len(first.Kyous) {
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
