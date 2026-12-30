package common

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
)

// fakeSemanticReports は、モックのサーバのうち、実行の報告を受け取る部分。
type fakeSemanticReports struct {
	reports []req_res.ReportSemanticCacheRunRequest
	// stopAfterPosts 回ベクトルを受け取ったら、止めるよう返す（0 なら返さない）
	stopAfterPosts int
	// isAnotherActive なら、ほかで作っていると返す
	isAnotherActive bool
	// isReportBroken なら、報告だけ失敗する
	isReportBroken bool
}

func (f *fakeSemanticServer) serveReport(r *http.Request) any {
	request := req_res.ReportSemanticCacheRunRequest{}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		panic(err)
	}
	f.reports = append(f.reports, request)
	response := &req_res.ReportSemanticCacheRunResponse{}
	if f.isReportBroken {
		response.Errors = message.GkillErrors{{ErrorCode: message.SemanticOperationError, ErrorMessage: "broken"}}
		return response
	}
	if request.IsFinished {
		return response
	}
	response.IsStopRequested = f.stopAfterPosts > 0 && f.posts >= f.stopAfterPosts
	response.IsAnotherRunActive = request.IsExclusive && f.isAnotherActive
	return response
}

var testSemanticRun = semanticRun{id: "run-1", isExclusive: true, interval: 5 * time.Millisecond}

// 報告は、最初の1回だけ二重でないかを聞き、最後に終わったことを伝える。
func TestGenerateSemanticCacheReportsRun(t *testing.T) {
	fake, generator, _ := newFakeSemanticServer(t, 200, 100)
	slowDown(generator)
	if err := generator.runReported(t.Context(), nil, testSemanticRun); err != nil {
		t.Fatal(err)
	}
	if len(fake.stored) != 200 || len(fake.reports) < 3 {
		t.Fatalf("保存 %d 件 報告 %d 回, want 200 件・3回以上", len(fake.stored), len(fake.reports))
	}
	for i, report := range fake.reports {
		if report.RunID != "run-1" || report.IsExclusive != (i == 0) || report.IsFinished != (i == len(fake.reports)-1) {
			t.Errorf("%d 回目の報告 = %+v", i+1, report)
		}
	}
}

// slowDown は、計算している間に何度も報告が送られるよう、1文ごとに少し待たせる。
func slowDown(generator *semanticCacheGenerator) {
	embed := generator.texts.embed
	generator.texts.embed = func(ctx context.Context, text string) ([]float32, error) {
		select {
		case <-time.After(2 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return embed(ctx, text)
	}
}

// 画面から止められたら、計算し終えた分を送ってから、失敗にせずに終わる。
func TestGenerateSemanticCacheStopsFromScreen(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	fake, generator, out := newFakeSemanticServer(t, 5000, 5000)
	fake.stopAfterPosts = 1
	slowDown(generator)
	if err := generator.runReported(t.Context(), nil, testSemanticRun); err != nil {
		t.Fatalf("画面から止めたのは失敗ではない: %v", err)
	}
	if len(fake.stored) < semanticVectorsPerPost || len(fake.stored) == 5000 || len(fake.stored) != generator.computedCount {
		t.Errorf("保存 %d 件 計算 %d 件", len(fake.stored), generator.computedCount)
	}
	if !fake.reports[len(fake.reports)-1].IsFinished {
		t.Error("終わったことを報告していない")
	}
	if !strings.Contains(out.String(), "画面から止められました") || strings.Contains(out.String(), "終わりました") {
		t.Errorf("出力 = %q", out)
	}
}

// Ctrl+C は今までどおり失敗として返し（次の利用者へ進まない）、終わったことは報告する。
func TestGenerateSemanticCacheReportsFinishWhenCanceled(t *testing.T) {
	fake, generator, _ := newFakeSemanticServer(t, 5000, 5000)
	slowDown(generator)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := generator.runReported(ctx, nil, testSemanticRun); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if !fake.reports[len(fake.reports)-1].IsFinished {
		t.Error("終わったことを報告していない")
	}
}

// 最初の報告の返事で始めないと分かったら、文を数えることもしない。
func TestGenerateSemanticCacheDoesNotStart(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	for name, tt := range map[string]struct {
		prepare func(*fakeSemanticServer)
		want    string
	}{
		"ほかで作っている":  {func(f *fakeSemanticServer) { f.isAnotherActive = true }, "ほかで作成中"},
		"もう止められている": {func(f *fakeSemanticServer) { f.stopAfterPosts, f.posts = 1, 1 }, "画面から止められました"},
	} {
		fake, generator, out := newFakeSemanticServer(t, 10, 10)
		tt.prepare(fake)
		if err := generator.runReported(t.Context(), nil, testSemanticRun); err != nil {
			t.Errorf("%s: 失敗にしない: %v", name, err)
		}
		if len(fake.queries) != 0 || len(fake.stored) != 0 || !strings.Contains(out.String(), tt.want) {
			t.Errorf("%s: 問い合わせ %d 回 保存 %d 件 出力 %q", name, len(fake.queries), len(fake.stored), out)
		}
	}
}

// 対象を選んだ手動の実行は、ほかで作っていても並べて動かせる。報告に失敗しても、データは作る。
func TestGenerateSemanticCacheContinues(t *testing.T) {
	for name, tt := range map[string]struct {
		prepare func(*fakeSemanticServer)
		run     semanticRun
	}{
		"並べて動かす": {func(f *fakeSemanticServer) { f.isAnotherActive = true }, semanticRun{id: "run-1", interval: time.Minute}},
		"報告の失敗":  {func(f *fakeSemanticServer) { f.isReportBroken = true }, testSemanticRun},
	} {
		fake, generator, _ := newFakeSemanticServer(t, 10, 10)
		tt.prepare(fake)
		if err := generator.runReported(t.Context(), nil, tt.run); err != nil || len(fake.stored) != 10 {
			t.Errorf("%s: err = %v 保存 %d 件, want 10 件", name, err, len(fake.stored))
		}
	}
}

func TestNewSemanticRun(t *testing.T) {
	t.Cleanup(func() {
		semanticCacheScreenRunID, semanticCacheKinds, semanticCacheRulesFileArgs, semanticCacheRetryFailed = "", nil, nil, false
	})
	first := newSemanticRun()
	if !first.isExclusive || first.id == "" || first.id == newSemanticRun().id {
		t.Errorf("全部を作る実行 = %+v", first)
	}
	semanticCacheScreenRunID = "run-1"
	if screen := newSemanticRun(); screen.id != "run-1" || !screen.isExclusive {
		t.Errorf("画面から始めた実行 = %+v", screen)
	}
	for name, set := range map[string]func(){
		"--kinds":        func() { semanticCacheKinds = []string{"text"} },
		"--rules_file":   func() { semanticCacheRulesFileArgs = []string{"rules.json"} },
		"--retry_failed": func() { semanticCacheRetryFailed = true },
	} {
		semanticCacheKinds, semanticCacheRulesFileArgs, semanticCacheRetryFailed = nil, nil, false
		set()
		if newSemanticRun().isExclusive {
			t.Errorf("%s を付けた実行が、並べて動かせない", name)
		}
	}
}

// 画面から始めるときに使うフラグは、案内には出さない。
func TestScreenRunFlagIsHidden(t *testing.T) {
	flag := GenerateSemanticCacheCmd.Flags().Lookup(semanticCacheScreenRunFlag)
	if flag == nil || !flag.Hidden || slices.Contains(strings.Fields(GenerateSemanticCacheCmd.Short), "--"+semanticCacheScreenRunFlag) {
		t.Errorf("フラグ = %+v", flag)
	}
}
