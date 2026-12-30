package gkill_server_api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 意味検索用のデータを画面から作り始める・止める API を確かめる（ADR-0137）。

// fakeSemanticCacheProcess は、起動したことにして、終わり方をテストから決めるプロセス。
type fakeSemanticCacheProcess struct {
	userIDs, runIDs []string
	startErr        error
	done            chan error
}

func replaceSemanticCacheProcess(t *testing.T) *fakeSemanticCacheProcess {
	t.Helper()
	// 実行の一覧はパッケージの変数なので、前のテストの失敗が残っていることがある。1回始めて終えると消える
	finish, err := semantic_search.BeginScreenRun("admin", "reset")
	if err != nil {
		t.Fatal(err)
	}
	finish(nil)
	fake := &fakeSemanticCacheProcess{}
	original := startSemanticCacheProcess
	startSemanticCacheProcess = func(userID string, runID string) (<-chan error, error) {
		if fake.startErr != nil {
			return nil, fake.startErr
		}
		fake.userIDs, fake.runIDs = append(fake.userIDs, userID), append(fake.runIDs, runID)
		fake.done = make(chan error, 1)
		return fake.done, nil
	}
	t.Cleanup(func() { startSemanticCacheProcess = original })
	return fake
}

func (s semanticTestServer) runStatus() req_res.GetSemanticStatusResponse {
	s.t.Helper()
	status := req_res.GetSemanticStatusResponse{}
	s.postOK("/api/get_semantic_status", map[string]any{}, &status)
	return status
}

// checkRunStatus は、画面に出る状態が want になるのを待つ（プロセスが終わったことは、別の goroutine が一覧に書く）。
func (s semanticTestServer) checkRunStatus(step string, wantState string, wantCanStart bool, wantFailed bool) {
	s.t.Helper()
	status := req_res.GetSemanticStatusResponse{}
	for range 100 {
		status = s.runStatus()
		if status.RunState == wantState {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.RunState != wantState || status.CanStart != wantCanStart || status.IsLastRunFailed != wantFailed {
		s.t.Errorf("%s: 状態 = %q 始められる = %v 前回失敗 = %v, want %q %v %v", step, status.RunState, status.CanStart, status.IsLastRunFailed, wantState, wantCanStart, wantFailed)
	}
}

func (s semanticTestServer) checkRunError(path string, request map[string]any, wantStatus int, wantCode string) {
	s.t.Helper()
	request["session_id"], request["locale_name"] = s.sessionID, "ja"
	if status, codes := postForErrorCodes(s.t, s.tsURL+path, request, nil); status != wantStatus || !slices.Equal(codes, []string{wantCode}) {
		s.t.Errorf("%s: status = %d codes = %v, want %d %s", path, status, codes, wantStatus, wantCode)
	}
}

func TestStartAndStopSemanticCache(t *testing.T) {
	process := replaceSemanticCacheProcess(t)
	s := newSemanticTestServer(t, true)
	s.checkRunStatus("最初", "idle", true, false)

	// 動いていないときに止めても、何も起きずに成功する。誰の分を作るかは、要求に書いても使わない
	s.postOK("/api/stop_semantic_cache", map[string]any{}, &req_res.StopSemanticCacheResponse{})
	s.postOK("/api/start_semantic_cache", map[string]any{"user_id": "testuser2"}, &req_res.StartSemanticCacheResponse{})
	if !slices.Equal(process.userIDs, []string{"admin"}) {
		t.Fatalf("起動した利用者 = %v, want ログイン中の admin だけ", process.userIDs)
	}
	s.checkRunStatus("始めた後", "running", false, false)
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusConflict, message.SemanticCacheAlreadyRunningError)

	report := func(runID string, isExclusive bool) req_res.ReportSemanticCacheRunResponse {
		t.Helper()
		reply := req_res.ReportSemanticCacheRunResponse{}
		s.postOK("/api/report_semantic_cache_run", map[string]any{"run_id": runID, "is_exclusive": isExclusive}, &reply)
		return reply
	}
	if reply := report(process.runIDs[0], true); reply.IsStopRequested || reply.IsAnotherRunActive {
		t.Errorf("画面から始めたものの最初の報告 = %+v", reply)
	}
	if reply := report("daily-1", true); !reply.IsAnotherRunActive {
		t.Errorf("毎日のタスクの報告 = %+v, want ほかで作っている", reply)
	}
	s.postOK("/api/stop_semantic_cache", map[string]any{}, &req_res.StopSemanticCacheResponse{})
	s.checkRunStatus("止めた直後", "stopping", false, false)
	if reply := report(process.runIDs[0], false); !reply.IsStopRequested {
		t.Errorf("止めた後の報告 = %+v, want 止める", reply)
	}
	process.done <- nil
	s.checkRunStatus("止まった後", "idle", true, false)

	// 途中で失敗したら、次に開いたときに分かる
	s.postOK("/api/start_semantic_cache", map[string]any{}, &req_res.StartSemanticCacheResponse{})
	process.done <- errors.New("exit status 1")
	s.checkRunStatus("失敗した後", "idle", true, true)
}

// 端末や毎日のタスクで始めたものも、報告で分かり、画面から止められる。
func TestStopSemanticCacheStartedElsewhere(t *testing.T) {
	replaceSemanticCacheProcess(t)
	s := newSemanticTestServer(t, true)
	reply := req_res.ReportSemanticCacheRunResponse{}
	s.postOK("/api/report_semantic_cache_run", map[string]any{"run_id": "manual-1", "is_exclusive": true}, &reply)
	s.checkRunStatus("報告の後", "running", false, false)
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusConflict, message.SemanticCacheAlreadyRunningError)
	s.postOK("/api/stop_semantic_cache", map[string]any{}, &req_res.StopSemanticCacheResponse{})
	s.postOK("/api/report_semantic_cache_run", map[string]any{"run_id": "manual-1"}, &reply)
	if !reply.IsStopRequested {
		t.Error("止めるよう返していない")
	}
	s.postOK("/api/report_semantic_cache_run", map[string]any{"run_id": "manual-1", "is_finished": true}, &reply)
	s.checkRunStatus("終わった後", "idle", true, false)
}

func TestStartSemanticCacheRefuses(t *testing.T) {
	process := replaceSemanticCacheProcess(t)
	s := newSemanticTestServer(t, true)

	finish, err := semantic_search.BeginScreenRun("testuser2", "other-1")
	if err != nil {
		t.Fatal(err)
	}
	s.checkRunStatus("ほかの利用者が作成中", "idle", true, false)
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusConflict, message.SemanticCacheBusyError)
	finish(nil)

	process.startErr = errors.New("no such file")
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusInternalServerError, message.SemanticOperationError)
	s.checkRunStatus("起動できなかった後", "idle", true, true)
	process.startErr = nil

	for _, runID := range []string{"", strings.Repeat("a", maxSemanticRunIDLength+1)} {
		s.checkRunError("/api/report_semantic_cache_run", map[string]any{"run_id": runID}, http.StatusBadRequest, message.InvalidSemanticRequestDataError)
	}

	gkill_options.DisableSemantic = true
	t.Cleanup(func() { gkill_options.DisableSemantic = false })
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusConflict, message.SemanticSearchDisabledError)
	s.checkRunError("/api/report_semantic_cache_run", map[string]any{"run_id": "manual-1"}, http.StatusConflict, message.SemanticSearchDisabledError)
	if len(process.userIDs) != 0 {
		t.Errorf("断ったのに起動した: %v", process.userIDs)
	}
}

func TestStartSemanticCacheWithoutModel(t *testing.T) {
	process := replaceSemanticCacheProcess(t)
	s := newSemanticTestServer(t, false)
	s.checkRunStatus("モデルが無い", "idle", false, false)
	s.checkRunError("/api/start_semantic_cache", map[string]any{}, http.StatusConflict, message.SemanticModelMismatchError)
	if len(process.userIDs) != 0 {
		t.Errorf("断ったのに起動した: %v", process.userIDs)
	}
}

func TestSemanticCacheArgs(t *testing.T) {
	originalAddress, originalTLS := gkill_options.ServerAddress, gkill_options.DisableTLSForce
	t.Cleanup(func() { gkill_options.ServerAddress, gkill_options.DisableTLSForce = originalAddress, originalTLS })
	gkill_options.ServerAddress, gkill_options.DisableTLSForce = "", false
	// - で始まる利用者 ID が、オプションとして読まれない
	if got, want := semanticCacheArgs("home", "-testuser", "run-1"), []string{"--gkill_home_dir", "home", "generate_semantic_cache", "--screen_run_id", "run-1", "--", "-testuser"}; !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	gkill_options.ServerAddress, gkill_options.DisableTLSForce = "127.0.0.1:19999", true
	if got, want := semanticCacheArgs("home", "testuser", "run-1")[2:5], []string{"--address", "127.0.0.1:19999", "--disable_tls"}; !slices.Equal(got, want) {
		t.Errorf("起動オプションの引き継ぎ = %q, want %q", got, want)
	}
}

// 出力のログは、前回の分を1つだけ残す。
func TestCreateSemanticCacheLogKeepsPrevious(t *testing.T) {
	logDir := filepath.Join(t.TempDir(), "logs")
	for _, content := range []string{"1回目", "2回目", "3回目"} {
		file, err := createSemanticCacheLog(logDir)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.WriteString(content)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			t.Fatal(err)
		}
	}
	for suffix, want := range map[string]string{".log": "3回目", ".prev.log": "2回目"} {
		if b, err := os.ReadFile(filepath.Join(logDir, semanticCacheLogName+suffix)); err != nil || string(b) != want {
			t.Errorf("%s = %q %v, want %q", suffix, b, err, want)
		}
	}
}
