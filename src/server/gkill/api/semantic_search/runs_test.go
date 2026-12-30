package semantic_search

import (
	"errors"
	"testing"
	"time"
)

const (
	runUserA = "testuser1"
	runUserB = "testuser2"
)

// newTestRunTable は、時刻を advance で進められる一覧を作る。
func newTestRunTable() (table *runTable, advance func(time.Duration)) {
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	return newRunTable(func() time.Time { return now }), func(d time.Duration) { now = now.Add(d) }
}

func checkRunState(t *testing.T, table *runTable, step string, userID string, wantState RunState, wantFailed bool) {
	t.Helper()
	if state, isFailed := table.status(userID); state != wantState || isFailed != wantFailed {
		t.Errorf("%s: 状態 = %s 失敗 = %v, want %s %v", step, state, isFailed, wantState, wantFailed)
	}
}

func beginRun(t *testing.T, table *runTable, userID string, runID string) func(error) {
	t.Helper()
	finish, err := table.beginScreenRun(userID, runID)
	if err != nil {
		t.Fatalf("beginScreenRun(%s, %s): %v", userID, runID, err)
	}
	return finish
}

// 報告が途絶えたら終わったとみなす。画面から始めたプロセスは、報告が無くても（モデルを読んでいる間）動いているとみなす。
func TestRunStateFollowsReports(t *testing.T) {
	table, advance := newTestRunTable()
	checkRunState(t, table, "最初", runUserA, RunStateIdle, false)
	if reply := table.report(runUserA, "r1", true); reply != (RunReply{}) {
		t.Errorf("最初の報告 = %+v", reply)
	}
	checkRunState(t, table, "報告の後", runUserA, RunStateRunning, false)
	checkRunState(t, table, "ほかの利用者", runUserB, RunStateIdle, false)
	advance(runAliveWindow)
	checkRunState(t, table, "報告が途絶えた後", runUserA, RunStateIdle, false)
	table.report(runUserA, "r1", false)
	checkRunState(t, table, "また報告が来た後", runUserA, RunStateRunning, false)
	table.finish(runUserA, "r1")
	checkRunState(t, table, "終わった後", runUserA, RunStateIdle, false)

	finish := beginRun(t, table, runUserA, "r2")
	advance(10 * runAliveWindow)
	checkRunState(t, table, "画面から始めて報告がまだ無い", runUserA, RunStateRunning, false)
	table.finish(runUserA, "r2")
	checkRunState(t, table, "終わったと報告したがプロセスは残っている", runUserA, RunStateRunning, false)
	finish(nil)
	checkRunState(t, table, "プロセスが終わった後", runUserA, RunStateIdle, false)
}

// 止めるのは、頼んだときに動いているその利用者の分だけ。
func TestStopRunsOnlyStopsCurrentRunsOfUser(t *testing.T) {
	table, advance := newTestRunTable()
	// 1つのプロセスが2人分を続けて作る（実行 ID は同じ）
	table.report(runUserA, "daily", true)
	table.stop(runUserB)
	if table.report(runUserA, "daily", false).IsStopRequested {
		t.Error("ほかの利用者が止めたのに、止めるよう返した")
	}
	table.stop(runUserA)
	checkRunState(t, table, "頼んだ直後", runUserA, RunStateStopping, false)

	// PC がスリープして報告が途絶えても、止めるよう頼まれたことは忘れない
	advance(runForgetAfter / 2)
	checkRunState(t, table, "途絶えている間", runUserA, RunStateIdle, false)
	if !table.report(runUserA, "daily", false).IsStopRequested {
		t.Error("スリープから戻ったら、止めるよう頼まれたことを忘れた")
	}
	table.finish(runUserA, "daily")
	if table.report(runUserB, "daily", true) != (RunReply{}) {
		t.Error("同じプロセスが作る次の利用者まで止めた")
	}
	if table.report(runUserA, "next", true) != (RunReply{}) {
		t.Error("止めた後に始まった別の実行まで止めた")
	}
}

func TestRunsAreNotDuplicated(t *testing.T) {
	table, advance := newTestRunTable()
	finish := beginRun(t, table, runUserA, "screen")
	if _, err := table.beginScreenRun(runUserA, "screen2"); !errors.Is(err, ErrRunAlreadyActive) {
		t.Errorf("同じ利用者をもう一度 = %v, want ErrRunAlreadyActive", err)
	}
	if _, err := table.beginScreenRun(runUserB, "screen3"); !errors.Is(err, ErrScreenRunBusy) {
		t.Errorf("ほかの利用者を同時に = %v, want ErrScreenRunBusy", err)
	}
	if reply := table.report(runUserA, "screen", true); reply != (RunReply{}) {
		t.Errorf("自分自身を、ほかの実行と取り違えた: %+v", reply)
	}
	if reply := table.report(runUserA, "daily", true); !reply.IsAnotherRunActive {
		t.Errorf("毎日のタスク = %+v, want ほかで作っている", reply)
	}
	if reply := table.report(runUserA, "manual", false); reply != (RunReply{}) {
		t.Errorf("並べて動かす手動の実行 = %+v", reply)
	}
	finish(nil)
	checkRunState(t, table, "手動の実行が残っている", runUserA, RunStateRunning, false)
	// 毎日のタスクがほかの利用者の分を作っていても、画面からは始められる
	beginRun(t, table, runUserB, "screen4")(nil)
	advance(runAliveWindow)
	beginRun(t, table, runUserA, "screen5")
}

// 失敗は、次に作り始めるまで覚える。止めるよう頼んだ後の終わり方は、失敗として数えない。
func TestRunFailureIsRemembered(t *testing.T) {
	table, _ := newTestRunTable()
	failure := errors.New("exit status 1")
	beginRun(t, table, runUserA, "r1")(failure)
	checkRunState(t, table, "失敗した後", runUserA, RunStateIdle, true)
	checkRunState(t, table, "ほかの利用者", runUserB, RunStateIdle, false)

	finish := beginRun(t, table, runUserA, "r2")
	checkRunState(t, table, "もう一度始めた", runUserA, RunStateRunning, false)
	table.stop(runUserA)
	finish(failure)
	checkRunState(t, table, "止めた後", runUserA, RunStateIdle, false)

	beginRun(t, table, runUserA, "r3")(failure)
	table.report(runUserA, "daily", true)
	table.finish(runUserA, "daily")
	checkRunState(t, table, "毎日のタスクが作り直した後", runUserA, RunStateIdle, false)
}

func TestOldRunsAreForgotten(t *testing.T) {
	table, advance := newTestRunTable()
	table.report(runUserA, "gone", false)
	advance(runForgetAfter)
	table.report(runUserB, "now", false)
	if len(table.runs) != 1 {
		t.Errorf("一覧に残っている実行 = %d 件, want 1 件", len(table.runs))
	}
}
