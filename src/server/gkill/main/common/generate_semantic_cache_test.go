package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// fakeSemanticServer は、未作成の文を渡してベクトルを受け取るモックのサーバ。
type fakeSemanticServer struct {
	mu       sync.Mutex
	texts    []string // 全部の文
	limit    int      // 1回に渡す数
	stored   map[string][]float32
	versions map[string]string // ベクトルを計算したモデルのバージョン
	posts    int
	queries  []*find.FindQuery
	removals int
	isBroken bool // 受け取ったことにして保存しない
	// disabledAfterPosts 回ベクトルを受け取ったら、意味検索を使わない設定になる（負なら変わらない）
	disabledAfterPosts int
	fakeSemanticReports
	fakeSemanticFiles
}

func (f *fakeSemanticServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/plugin_attachments/" {
		f.serveAttachment(w, r)
		return
	}
	var response any
	switch r.URL.Path {
	case "/api/get_semantic_pending_texts":
		request := &req_res.GetSemanticPendingTextsRequest{}
		if err := json.NewDecoder(r.Body).Decode(request); err != nil {
			panic(err)
		}
		f.queries = append(f.queries, request.Query)
		if request.RemoveUnused {
			f.removals++
		}
		pending := &req_res.GetSemanticPendingTextsResponse{}
		if request.ModelVersion != "v1" {
			pending.Errors = message.GkillErrors{{ErrorCode: message.SemanticModelMismatchError, ErrorMessage: "mismatch"}}
		}
		if f.disabledAfterPosts >= 0 && f.posts >= f.disabledAfterPosts {
			pending.Errors = message.GkillErrors{{ErrorCode: message.SemanticSearchDisabledError, ErrorMessage: "disabled"}}
		}
		pending.AllCount = len(f.texts)
		for _, text := range f.texts {
			if _, exist := f.stored[text]; exist {
				continue
			}
			pending.TotalCount++
			if len(pending.Texts) < f.limit {
				pending.Texts = append(pending.Texts, req_res.SemanticPendingText{Key: text, Text: "文 " + text})
			}
		}
		response = pending
	case "/api/add_semantic_vectors":
		request := &req_res.AddSemanticVectorsRequest{}
		if err := json.NewDecoder(r.Body).Decode(request); err != nil {
			panic(err)
		}
		f.posts++
		for _, vector := range request.Vectors {
			decoded, err := semantic_search.DecodeVector(vector.Vector)
			if err != nil {
				panic(err)
			}
			if !f.isBroken {
				f.versions[vector.Key] = request.ModelVersion
				f.stored[vector.Key] = decoded
			}
		}
		response = &req_res.AddSemanticVectorsResponse{}
	case "/api/get_semantic_pending_files", "/api/add_semantic_files", "/api/get_plugin_content_html":
		response = f.serveFiles(r)
	case "/api/report_semantic_cache_run":
		response = f.serveReport(r)
	case "/api/get_all_rep_names":
		response = &req_res.GetAllRepNamesResponse{RepNames: []string{"Memo_TestPC_20240101"}}
	default:
		http.NotFound(w, r)
		return
	}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		panic(err)
	}
}

func newFakeSemanticServer(t *testing.T, textCount int, limit int) (*fakeSemanticServer, *semanticCacheGenerator, *bytes.Buffer) {
	t.Helper()
	fake := &fakeSemanticServer{limit: limit, stored: map[string][]float32{}, versions: map[string]string{}, disabledAfterPosts: -1}
	for i := range textCount {
		fake.texts = append(fake.texts, fmt.Sprintf("%03d", i))
	}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	out := &bytes.Buffer{}
	return fake, &semanticCacheGenerator{
		client:       newAddTagTestClient(server),
		modelVersion: "v1",
		texts: &textEmbedder{
			out: out,
			embed: func(_ context.Context, text string) ([]float32, error) {
				return []float32{float32(len(text))}, nil
			},
			chooseWorkers: func() int { return 3 },
		},
		out:    out,
		userID: "testuser",
	}, out
}

func TestGenerateSemanticCacheMakesAllPendingTexts(t *testing.T) {
	fake, generator, out := newFakeSemanticServer(t, 150, 100)
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.stored) != 150 || generator.computedCount != 150 {
		t.Errorf("保存 %d 件 計算 %d 件, want 150 件", len(fake.stored), generator.computedCount)
	}
	if fake.posts != 3 { // 64 + 36（1回目の残り）+ 50
		t.Errorf("送った回数 = %d, want 3", fake.posts)
	}
	if fake.removals != 1 {
		t.Errorf("使わなくなったデータの掃除 = %d 回, want 最初の1回だけ", fake.removals)
	}
	for _, query := range fake.queries {
		if query != nil {
			t.Errorf("ルールが無いのに検索条件が付いている: %+v", query)
		}
	}
	if !strings.Contains(out.String(), "記録の文 全 150 件のうち、残り 150 件") || !strings.Contains(out.String(), "作った文 150 件") {
		t.Errorf("出力 = %q", out)
	}

	// もう一度動かしても、何も計算しない
	posts := fake.posts
	generator.computedCount = 0
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if generator.computedCount != 0 || fake.posts != posts {
		t.Errorf("2回目: 計算 %d 件 送った回数 %d", generator.computedCount, fake.posts-posts)
	}
}

func TestGenerateSemanticCacheUsesRules(t *testing.T) {
	fake, generator, _ := newFakeSemanticServer(t, 1, 100)
	rules, err := parseQueryRulesJSON([]byte(`[
		{"query": {"tags": ["TagA"]}},
		{"query": {"rep_types_in_sidebar": ["Memo"]}},
		{"query": {"rep_types_in_sidebar": ["NoSuchRep"]}}
	]`), "rules.json", buildQueryRule)
	if err != nil {
		t.Fatal(err)
	}
	if err := generator.run(t.Context(), rules); err != nil {
		t.Fatal(err)
	}
	// 1つ目のルールで1件作ったので、確認の問い合わせが1回増える。3つ目は当てはまる rep が無いので問い合わせない
	if len(fake.queries) != 3 {
		t.Fatalf("問い合わせ = %d 回, want 3 回", len(fake.queries))
	}
	if fake.queries[0] == nil || len(fake.queries[0].Tags) != 1 {
		t.Errorf("1つ目のルール = %+v", fake.queries[0])
	}
	if fake.queries[2] == nil || len(fake.queries[2].Reps) != 1 || fake.queries[2].Reps[0] != "Memo_TestPC_20240101" {
		t.Errorf("記録種別が rep の名前に展開されていない: %+v", fake.queries[2])
	}
	if fake.removals != 0 {
		t.Error("一部の記録しか見ないのに、使わなくなったデータを消そうとしている")
	}
}

func TestGenerateSemanticCacheStopsAtTimeLimit(t *testing.T) {
	fake, generator, out := newFakeSemanticServer(t, 500, 500)
	embed := generator.texts.embed
	generator.texts.embed = func(ctx context.Context, text string) ([]float32, error) {
		time.Sleep(5 * time.Millisecond)
		return embed(ctx, text)
	}
	generator.deadline = time.Now().Add(200 * time.Millisecond)
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatalf("時間切れは失敗ではない: %v", err)
	}
	if len(fake.stored) == 0 || len(fake.stored) == 500 || len(fake.stored) != generator.computedCount {
		t.Errorf("保存 %d 件 計算 %d 件", len(fake.stored), generator.computedCount)
	}
	if want := fmt.Sprintf("残り %d 件", 500-len(fake.stored)); !strings.Contains(out.String(), want) {
		t.Errorf("出力 = %q, want %q を含む", out, want)
	}
}

// 途中で止めても（Ctrl+C）、計算し終えた分は保存する。
func TestGenerateSemanticCacheSendsFinishedTextsWhenCanceled(t *testing.T) {
	fake, generator, _ := newFakeSemanticServer(t, 60, 100)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	embed := generator.texts.embed
	count := 0
	generator.texts.chooseWorkers = func() int { return 1 }
	generator.texts.embed = func(ctx context.Context, text string) ([]float32, error) {
		if count++; count == 11 {
			cancel()
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return embed(ctx, text)
	}
	if err := generator.run(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if len(fake.stored) != 10 {
		t.Errorf("保存 %d 件, want 10 件", len(fake.stored))
	}
}

// 送っても未作成のままなら、同じものを計算し続けずに失敗する。
func TestGenerateSemanticCacheDoesNotRepeatForever(t *testing.T) {
	fake, generator, _ := newFakeSemanticServer(t, 5, 100)
	fake.isBroken = true
	err := generator.run(t.Context(), nil)
	if err == nil || !strings.Contains(err.Error(), "still pending") {
		t.Errorf("err = %v", err)
	}
	if generator.computedCount != 5 {
		t.Errorf("計算 %d 件, want 5 件", generator.computedCount)
	}
}

func TestGenerateSemanticCacheReportsServerErrors(t *testing.T) {
	_, generator, _ := newFakeSemanticServer(t, 5, 100)
	generator.modelVersion = "v2"
	if err := generator.run(t.Context(), nil); err == nil || !strings.Contains(err.Error(), message.SemanticModelMismatchError) {
		t.Errorf("err = %v, want %s", err, message.SemanticModelMismatchError)
	}
}

// サーバが意味検索を使わない設定のとき（途中で変わったときも）、毎日のタスクが失敗にならないこと。
func TestGenerateSemanticCacheEndsNormallyWhenDisabled(t *testing.T) {
	for _, postsBeforeDisabled := range []int{0, 1} {
		fake, generator, out := newFakeSemanticServer(t, 5, 2)
		fake.disabledAfterPosts = postsBeforeDisabled
		if err := generator.run(t.Context(), nil); err != nil {
			t.Errorf("%d 回送った後に無効: err = %v, want nil", postsBeforeDisabled, err)
		}
		if len(fake.stored) != postsBeforeDisabled*2 || strings.Count(out.String(), "\n") == 0 {
			t.Errorf("%d 回送った後に無効: 保存 %d 件 出力 %q", postsBeforeDisabled, len(fake.stored), out.String())
		}
	}
}

// ルールの検証は add_tag と同じもの。タグ名と「絞り込み無しの拒否」だけが要らない。
func TestBuildQueryRuleSharesValidationWithAddTag(t *testing.T) {
	if _, err := parseQueryRulesJSON([]byte(`{"query": {}}`), "x", buildQueryRule); err != nil {
		t.Errorf("絞り込みの無いルール: %v", err)
	}
	for _, raw := range []string{
		`{}`,
		`{"query": {"reps": []}}`,
		`{"query": {"rep": ["x"]}}`,
		`{"query": {"semantic_text": "検索文"}}`,
	} {
		if _, err := parseQueryRulesJSON([]byte(raw), "x", buildQueryRule); err == nil {
			t.Errorf("%s should fail", raw)
		}
	}
}

// 計算できない文が1つあっても、残りの文は作る。その文は未作成のまま残るが、同じ回に計算し直さず、失敗にもしない。
func TestGenerateSemanticCacheSkipsRejectedText(t *testing.T) {
	fake, generator, out := newFakeSemanticServer(t, 10, 4)
	embed := generator.texts.embed
	rejected := atomic.Int32{}
	generator.texts.embed = func(ctx context.Context, text string) ([]float32, error) {
		if text == "文 001" {
			rejected.Add(1)
			return nil, fmt.Errorf("%w: too long", semantic_engine.ErrRejected)
		}
		return embed(ctx, text)
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatalf("1文だけ計算できないとき: err = %v, want nil（出力 %q）", err, out)
	}
	if _, exist := fake.stored["001"]; exist || len(fake.stored) != 9 || generator.computedCount != 9 {
		t.Errorf("保存 %d 件 計算 %d 件, want 001 を除く 9 件", len(fake.stored), generator.computedCount)
	}
	if got := rejected.Load(); got != 1 {
		t.Errorf("計算できない文を %d 回計算した, want 1 回", got)
	}
}

// 引数の誤りは、サーバの設定やモデルを見る前に分かる。
func TestRunGenerateSemanticCacheRejectsBadArguments(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	origConfigDir := gkill_options.ConfigDir
	gkill_options.ConfigDir = filepath.Join(t.TempDir(), "configs")
	t.Cleanup(func() {
		gkill_options.ConfigDir = origConfigDir
		semanticCacheMaxMinutes, semanticCacheKinds, semanticCacheImageDevice, semanticCacheTextDevice, semanticCacheRulesFileArgs = 0, nil, semanticDeviceAuto, semanticDeviceAuto, nil
	})
	emptyRules := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(emptyRules, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		args    []string
		minutes int
		kinds   []string
		device  string
		text    string
		rules   []string
		want    string
	}{
		{name: "利用者が無い", device: "auto", want: "user_id"},
		{name: "時間がマイナス", args: []string{"testuser"}, minutes: -1, device: "auto", want: "--max_minutes"},
		{name: "未対応の種類", args: []string{"testuser"}, kinds: []string{"text", "video"}, device: "auto", want: `"video"`},
		{name: "未対応の装置", args: []string{"testuser"}, device: "gpu", want: `"gpu"`},
		{name: "文に未対応の装置", args: []string{"testuser"}, device: "auto", text: "gpu", want: "--text_device"},
		{name: "ルールのファイルが無い", args: []string{"testuser"}, device: "auto", rules: []string{emptyRules + ".missing"}, want: "rules.json.missing"},
		{name: "ルールが0件", args: []string{"testuser"}, device: "auto", rules: []string{emptyRules}, want: "0件"},
	} {
		semanticCacheMaxMinutes, semanticCacheKinds, semanticCacheImageDevice, semanticCacheRulesFileArgs = tt.minutes, tt.kinds, tt.device, tt.rules
		semanticCacheTextDevice = semanticDeviceAuto
		if tt.text != "" {
			semanticCacheTextDevice = tt.text
		}
		out := &bytes.Buffer{}
		err := runGenerateSemanticCache(t.Context(), out, tt.args)
		if err == nil || !strings.Contains(err.Error(), tt.want) || out.Len() != 0 {
			t.Errorf("%s: err = %v, want %s を含むエラー（出力 %q）", tt.name, err, tt.want, out)
		}
	}
	if _, err := os.Stat(gkill_options.ConfigDir); !os.IsNotExist(err) {
		t.Errorf("引数が誤っているのに設定のフォルダに触った: %v", err)
	}
}

// モデルが無ければ、入れ方を添えて失敗する。意味検索を使わない設定なら、モデルが無くても失敗にしない。
func TestRunGenerateSemanticCacheWithoutModel(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	newHomeForCacheCommand(t)
	origDisable := gkill_options.DisableSemantic
	t.Cleanup(func() { gkill_options.DisableSemantic = origDisable })

	gkill_options.DisableSemantic = false
	err := runGenerateSemanticCache(t.Context(), &bytes.Buffer{}, []string{"admin"})
	if err == nil || !strings.Contains(err.Error(), "gkill_server install_tools semantic") {
		t.Errorf("モデルが無いとき = %v, want 入れ方の案内", err)
	}
	gkill_options.DisableSemantic = true
	out := &bytes.Buffer{}
	if err := runGenerateSemanticCache(t.Context(), out, []string{"admin"}); err != nil || !strings.Contains(out.String(), "使わない設定") {
		t.Errorf("使わない設定のとき = %v（出力 %q）", err, out)
	}
}

// all は、無効にしたアカウントを含まない（ログインできないので、含めるとそのたびに失敗になる）。
func TestEnabledUserIDsSkipsDisabledAccounts(t *testing.T) {
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser2", IsEnable: true},
		&account.Account{UserID: "testuser_disabled", IsEnable: false},
		&account.Account{UserID: "testuser1", IsEnable: true},
	)
	got, err := enabledUserIDs(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, userID := range []string{"testuser1", "testuser2"} {
		if !slices.Contains(got, userID) {
			t.Errorf("使えるアカウント %s が無い: %v", userID, got)
		}
	}
	if slices.Contains(got, "testuser_disabled") || !slices.IsSorted(got) {
		t.Errorf("all の対象 = %v, want 使えるアカウントだけを名前の順に", got)
	}
	if all, err := semanticCacheUserIDs(t.Context(), dir, []string{"all"}); err != nil || !slices.Equal(all, got) {
		t.Errorf("引数 all の対象 = %v %v, want %v", all, err, got)
	}
	// 画面から始めたときは、all という ID の利用者の分だけ
	t.Cleanup(func() { semanticCacheScreenRunID = "" })
	semanticCacheScreenRunID = "run-1"
	if one, err := semanticCacheUserIDs(t.Context(), dir, []string{"all"}); err != nil || !slices.Equal(one, []string{"all"}) {
		t.Errorf("画面から始めたときの対象 = %v %v, want all という利用者だけ", one, err)
	}
}
