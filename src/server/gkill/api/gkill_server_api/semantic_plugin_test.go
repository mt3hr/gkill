package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// プラグインの本文を意味で探せることを、API 越しに確かめる。
//
// プラグインは、このテストの実行ファイル自身を、本物と同じ手順（manifest.json と標準入出力）で起動する。
// 返す記録は、envSemanticPluginData のファイルから毎回読む。

const envSemanticPluginData = "GKILL_TEST_SEMANTIC_PLUGIN_DATA"

const (
	semanticPluginRepName  = "TestChat"
	semanticPluginDataType = "test_conversation"
)

// semanticPluginData は、テスト用プラグインの返すもの。
type semanticPluginData struct {
	Records []semanticPluginRecord `json:"records"`
	// IsBroken なら、一覧も本文も失敗を返す
	IsBroken bool `json:"is_broken"`
}

type semanticPluginRecord struct {
	ID         string    `json:"id"`
	DataType   string    `json:"data_type"`
	HTML       string    `json:"html"`
	UpdateTime time.Time `json:"update_time"`
	// Attachments は、添付のキーと中身
	Attachments map[string][]byte `json:"attachments"`
}

func TestMain(m *testing.M) {
	if path := os.Getenv(envSemanticPluginData); path != "" && slices.Contains(os.Args[1:], "--gkill-plugin-dir") {
		runSemanticTestPlugin(path)
		return
	}
	os.Exit(m.Run())
}

func runSemanticTestPlugin(path string) {
	read := func() (semanticPluginData, error) {
		data := semanticPluginData{}
		b, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(b, &data)
		}
		if err == nil && data.IsBroken {
			err = errors.New("the plugin does not work")
		}
		return data, err
	}
	sdk.Run(sdk.Handler{
		RepName: semanticPluginRepName,
		FindKyous: func(context.Context, sdk.Query, sdk.Config) ([]sdk.Kyou, error) {
			data, err := read()
			kyous := []sdk.Kyou{}
			for _, record := range data.Records {
				kyous = append(kyous, sdk.Kyou{
					ID: record.ID, RepName: semanticPluginRepName, DataType: record.DataType, RelatedTime: semanticTestNow,
					CreateTime: record.UpdateTime, UpdateTime: record.UpdateTime,
				})
			}
			return kyous, err
		},
		GetContent: func(_ context.Context, id string, _ sdk.Config) (sdk.Content, error) {
			data, err := read()
			for _, record := range data.Records {
				if record.ID == id {
					content := sdk.Content{HTML: record.HTML}
					for _, key := range slices.Sorted(maps.Keys(record.Attachments)) {
						content.Attachments = append(content.Attachments, sdk.Attachment{Key: key, Name: key, SizeBytes: int64(len(record.Attachments[key]))})
					}
					return content, err
				}
			}
			return sdk.Content{}, errors.Join(err, errors.New("no record"))
		},
		OpenAttachment: func(_ context.Context, id string, key string, _ sdk.Config) (sdk.AttachmentBody, error) {
			data, err := read()
			for _, record := range data.Records {
				if body, exist := record.Attachments[key]; exist && record.ID == id {
					return sdk.AttachmentBody{Body: io.NopCloser(bytes.NewReader(body)), SizeBytes: int64(len(body))}, err
				}
			}
			return sdk.AttachmentBody{}, errors.Join(err, sdk.ErrAttachmentNotFound)
		},
	})
}

// semanticPluginServer は、テスト用プラグインを置いたサーバ。
type semanticPluginServer struct {
	semanticTestServer
	dataPath string
}

func newSemanticPluginServer(t *testing.T, records ...semanticPluginRecord) semanticPluginServer {
	t.Helper()
	dataPath := filepath.Join(t.TempDir(), "records.json")
	t.Setenv(envSemanticPluginData, dataPath)
	s := semanticPluginServer{semanticTestServer: newSemanticTestServer(t, true), dataPath: dataPath}
	s.setData(semanticPluginData{Records: records})

	pluginDir := filepath.Join(os.Getenv("GKILL_HOME"), "plugins", "admin", "test_chat")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := json.Marshal(gkill_plugin.PluginManifest{
		ProtocolVersion: "1", Name: "test_chat", Version: "1.0.0", DataType: semanticPluginDataType, RepName: semanticPluginRepName, Executable: "test_chat",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyExecutable(t, self, reps.PluginExecutablePath(pluginDir, "test_chat"))
	s.postOK("/api/reload_repositories", map[string]any{}, &req_res.ReloadRepositoriesResponse{})
	return s
}

func copyExecutable(t *testing.T, from string, to string) {
	t.Helper()
	source, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(target, source)
	if err := errors.Join(err, target.Close()); err != nil {
		t.Fatal(err)
	}
}

func (s semanticPluginServer) setData(data semanticPluginData) {
	s.t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(s.dataPath, b, 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s semanticPluginServer) pendingIDs() []string {
	s.t.Helper()
	response := s.pendingFiles(map[string]any{"kind": "plugin"})
	ids := []string{}
	for _, file := range response.Files {
		if file.RepName != semanticPluginRepName || file.Path != "" {
			s.t.Errorf("一覧の記録先と場所 = %+v", file)
		}
		ids = append(ids, file.ID)
	}
	if response.TotalCount != len(ids) {
		s.t.Errorf("件数 = %d, want %d", response.TotalCount, len(ids))
	}
	return ids
}

// examine は、未作成の本文を全部、textsOf の文で作る。similarityOf は文 → 検索文 query との近さ。
func (s semanticPluginServer) examine(query string, textsOf map[string][]string, similarityOf map[string]float64) {
	s.t.Helper()
	files := []map[string]any{}
	vectors := &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: tinySemanticModelVersion}
	queryVector := s.embedQuery(query)
	for _, file := range s.pendingFiles(map[string]any{"kind": "plugin"}).Files {
		segments := []map[string]any{}
		for _, text := range textsOf[file.ID] {
			key := semantic_search.KeyOfText(text)
			segments = append(segments, map[string]any{"target": "text", "key": key, "excerpt": text})
			vectors.Vectors = append(vectors.Vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(vectorWithSimilarity(queryVector, similarityOf[text]))})
		}
		files = append(files, map[string]any{"id": file.ID, "kind": "plugin", "size": file.Size, "mod_time": file.ModTime, "status": "ok", "segments": segments})
	}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &req_res.AddSemanticFilesResponse{})
	if status := s.post("/api/add_semantic_vectors", vectors, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		s.t.Fatalf("add vectors = %d", status)
	}
}

// TestSemanticPluginContents は、プラグインの本文が「記録の文」として見つかり、更新された記録だけを作り直すことを見る。
func TestSemanticPluginContents(t *testing.T) {
	const query = "検索文"
	chat, other := semanticPluginRecord{ID: "chat-1", DataType: semanticPluginDataType, UpdateTime: semanticTestNow}, semanticPluginRecord{ID: "chat-2", DataType: semanticPluginDataType, UpdateTime: semanticTestNow}
	// 組み込みの種類で出す記録は、画面が HTML を表示しないので対象にしない
	builtin := semanticPluginRecord{ID: "kc-1", DataType: "kc", UpdateTime: semanticTestNow}
	s := newSemanticPluginServer(t, chat, other, builtin)

	// 画像用のモデルが無くても一覧に出る
	if ids := s.pendingIDs(); !slices.Equal(ids, []string{"chat-1", "chat-2"}) {
		t.Fatalf("未作成の一覧 = %v", ids)
	}
	if found := s.find(semanticQuery(query)); found.SemanticPendingCount != 2 {
		t.Errorf("未作成の数 = %d, want 2", found.SemanticPendingCount)
	}
	s.examine(query, map[string][]string{"chat-1": {"献立の相談です", "カレーの作り方です"}, "chat-2": {"旅行の相談です"}},
		map[string]float64{"献立の相談です": 0.5, "カレーの作り方です": 0.9, "旅行の相談です": 0.6})
	if ids := s.pendingIDs(); len(ids) != 0 {
		t.Errorf("作り終えた記録が残っている: %v", ids)
	}

	textOnly := semanticQuery(query)
	textOnly.SemanticTargets = []string{"text"}
	found := s.find(textOnly)
	if len(found.Kyous) != 2 || found.SemanticPendingCount != 0 || found.SemanticScores["chat-1"] <= found.SemanticScores["chat-2"] {
		t.Errorf("検索 = %d 件, 未作成 %d, 近さ %v", len(found.Kyous), found.SemanticPendingCount, found.SemanticScores)
	}
	fileOnly := semanticQuery(query)
	fileOnly.SemanticTargets = []string{"file"}
	if found := s.find(fileOnly); len(found.Kyous) != 0 {
		t.Errorf("ファイルだけの検索に、プラグインの記録が出ている: %d 件", len(found.Kyous))
	}
	mcp := req_res.GetKyousMCPResponse{}
	s.postOK("/api/get_kyous_mcp", map[string]any{"query": semanticQuery(query)}, &mcp)
	if len(mcp.Kyous) != 2 || mcp.Kyous[0].ID != "chat-1" || mcp.Kyous[0].SemanticMatchedText != "カレーの作り方です" || mcp.Kyous[0].SemanticMatchedField != "plugin_content" || mcp.Kyous[0].SemanticLocator != "" {
		t.Errorf("MCP の検索 = %+v", mcp.Kyous)
	}
	similar := &find.FindQuery{SimilarKyouID: new("chat-1"), SemanticMinScore: new(-1.0), OnlyLatestData: true}
	if found := s.find(similar); !slices.Contains(kyouIDList(found), "chat-2") {
		t.Errorf("類似検索 = %v", kyouIDList(found))
	}

	status := req_res.GetSemanticStatusResponse{}
	s.postOK("/api/get_semantic_status", map[string]any{}, &status)
	i := slices.IndexFunc(status.Works, func(work req_res.SemanticWork) bool { return work.Kind == "plugin" })
	if i < 0 || status.Works[i].TotalCount != 2 || status.Works[i].RemainingCount != 0 || len(status.Files) != 0 {
		t.Errorf("状態 = %+v, 調べたファイル %v（プラグインの記録は、ファイルの数に入れない）", status.Works, status.Files)
	}

	// 更新時刻の変わった記録だけを作り直す。作り直すまでは、前のデータで探せる
	chat.UpdateTime = semanticTestNow.Add(time.Hour)
	s.setData(semanticPluginData{Records: []semanticPluginRecord{chat, other, builtin}})
	if ids := s.pendingIDs(); !slices.Equal(ids, []string{"chat-1"}) {
		t.Errorf("更新した後の一覧 = %v, want chat-1 だけ", ids)
	}
	if found := s.find(textOnly); len(found.Kyous) != 2 {
		t.Errorf("更新した後の検索 = %d 件, want 2", len(found.Kyous))
	}
}

func kyouIDList(response req_res.GetKyousResponse) []string {
	ids := []string{}
	for _, kyou := range response.Kyous {
		ids = append(ids, kyou.ID)
	}
	return ids
}

// TestSemanticPluginSegmentTargets は、種類に合わない区切りを断ることを見る。
func TestSemanticPluginSegmentTargets(t *testing.T) {
	s := newSemanticTestServer(t, true)
	for _, tt := range []struct {
		kind, target string
		want         int
	}{
		{"plugin", "text", http.StatusOK}, {"plugin", "file", http.StatusBadRequest}, {"plugin", "image", http.StatusOK},
		{"document", "file", http.StatusOK}, {"document", "text", http.StatusBadRequest},
	} {
		file := map[string]any{"id": "a", "kind": tt.kind, "status": "ok", "segments": []map[string]any{{"target": tt.target, "key": semantic_search.KeyOfText("文")}}}
		if code := s.post("/api/add_semantic_files", map[string]any{"session_id": s.sessionID, "files": []any{file}}, &req_res.AddSemanticFilesResponse{}); code != tt.want {
			t.Errorf("%s の %s: status = %d, want %d", tt.kind, tt.target, code, tt.want)
		}
	}
}

// TestSemanticPluginDataSurvivesFailure は、プラグインが応答しない間に、作ったデータを「無くなった記録のもの」として消さないことを見る。
func TestSemanticPluginDataSurvivesFailure(t *testing.T) {
	chat := semanticPluginRecord{ID: "chat-1", DataType: semanticPluginDataType, UpdateTime: semanticTestNow}
	s := newSemanticPluginServer(t, chat)
	texts, similarities := map[string][]string{"chat-1": {"献立の相談です"}}, map[string]float64{"献立の相談です": 0.9}
	s.examine("検索文", texts, similarities)
	removeUnused := func(data semanticPluginData) {
		t.Helper()
		s.setData(data)
		s.postOK("/api/get_semantic_pending_texts", map[string]any{"model_version": tinySemanticModelVersion, "remove_unused": true}, &req_res.GetSemanticPendingTextsResponse{})
		s.setData(semanticPluginData{Records: []semanticPluginRecord{chat}})
	}

	removeUnused(semanticPluginData{IsBroken: true})
	if ids := s.pendingIDs(); len(ids) != 0 {
		t.Errorf("応答しない間に、データが消えた: %v", ids)
	}
	// 比べるため: 応答して、記録が無ければ消す
	removeUnused(semanticPluginData{})
	if ids := s.pendingIDs(); !slices.Equal(ids, []string{"chat-1"}) {
		t.Errorf("無くなった記録のデータが残っている: %v", ids)
	}
}

// TestPluginContentHTMLNoCache は、no_cache の要求が、画面用に覚えた本文を読まず、書き換えもしないことを見る。
func TestPluginContentHTMLNoCache(t *testing.T) {
	record := semanticPluginRecord{ID: "chat-1", DataType: semanticPluginDataType, HTML: "<p>前の本文</p>", UpdateTime: semanticTestNow}
	s := newSemanticPluginServer(t, record)
	get := func(isNoCache bool) string {
		t.Helper()
		response := req_res.GetPluginContentHTMLResponse{}
		s.postOK("/api/get_plugin_content_html", map[string]any{"rep_name": semanticPluginRepName, "kyou_id": record.ID, "no_cache": isNoCache}, &response)
		return response.HTML
	}
	if html := get(false); !strings.Contains(html, "前の本文") {
		t.Fatalf("本文 = %q", html)
	}
	record.HTML = "<p>今の本文</p>"
	s.setData(semanticPluginData{Records: []semanticPluginRecord{record}})
	if got, want := fmt.Sprint(get(false), get(true), get(false)), "<p>前の本文</p><p>今の本文</p><p>前の本文</p>"; strings.ReplaceAll(got, " ", "") != want {
		t.Errorf("覚えた本文・no_cache・覚えた本文 = %q, want %q", got, want)
	}
}

// TestSemanticPluginImages は、プラグインの本文に埋め込まれた画像で見つかることと、画像用のモデルが無い環境では、
// 画像の分を「まだ作っていない」と数えないことを見る。
func TestSemanticPluginImages(t *testing.T) {
	records := []semanticPluginRecord{}
	for _, id := range []string{"sea-1", "sea-2", "mountain-1"} {
		records = append(records, semanticPluginRecord{ID: id, DataType: semanticPluginDataType, UpdateTime: semanticTestNow})
	}
	s := newSemanticPluginServer(t, records...)
	files, vectors := []map[string]any{}, []req_res.SemanticVector{}
	for i, file := range s.pendingFiles(map[string]any{"kind": "plugin"}).Files {
		topic := 0
		if strings.HasPrefix(file.ID, "mountain") {
			topic = 1
		}
		key := semantic_search.KeyOfContent([]byte(file.ID))
		files = append(files, map[string]any{"id": file.ID, "kind": "plugin", "size": file.Size, "mod_time": file.ModTime, "status": "ok", "segments": []map[string]any{{"target": "image", "key": key}}})
		vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(topicVector(512, topic, uint64(i), 0.2))})
	}
	added := req_res.AddSemanticFilesResponse{}
	s.postOK("/api/add_semantic_files", map[string]any{"files": files}, &added)
	if ids := s.pendingIDs(); len(ids) != 0 || len(added.MissingKeys) != 0 {
		t.Errorf("画像用のモデルが無いのに、作る対象になっている: 一覧 %v, 足りないもの %d 件", ids, len(added.MissingKeys))
	}

	version := installFakeSemanticImageModel(t)
	if ids := s.pendingIDs(); len(ids) != len(records) {
		t.Errorf("画像用のモデルを入れた後の一覧 = %v", ids)
	}
	if status := s.post("/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{SessionID: s.sessionID, ModelVersion: version, Vectors: vectors}, &req_res.AddSemanticVectorsResponse{}); status != http.StatusOK {
		t.Fatalf("add vectors = %d", status)
	}
	if ids := s.pendingIDs(); len(ids) != 0 {
		t.Errorf("作り終えた記録が残っている: %v", ids)
	}
	similar := &find.FindQuery{SimilarKyouID: new("sea-1"), SemanticTargets: []string{"image"}, OnlyLatestData: true}
	found := s.find(similar)
	if ids := kyouIDList(found); !slices.Contains(ids, "sea-2") || slices.Contains(ids, "mountain-1") {
		t.Errorf("似た画像の記録 = %v, 近さ %v", ids, found.SemanticScores)
	}
}
