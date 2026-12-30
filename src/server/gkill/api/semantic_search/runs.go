package semantic_search

import (
	"errors"
	"sync"
	"time"
)

// 意味検索用のデータを作っている実行（generate_semantic_cache の1利用者ぶん）の一覧。
//
// 作るのは別のプロセスなので、動いているかどうかは、そのプロセスが定期的に送ってくる報告で分かる。
// 止めるときも強制終了はせず、報告への返事で頼む。作る側は、計算し終えた分を送ってから終わる。
//
// メモリーだけに置く。サーバ設定の「適用」で GkillServerAPI が作り直されても残るよう、パッケージの変数にする。
// gkill を再起動すると空になるが、動いているものは次の報告でまた載る。
//
// 経緯と却下案: documents/adr/0137-start-and-stop-semantic-cache-from-screen.md

const (
	// RunReportInterval は、作る側が報告を送る間隔。
	RunReportInterval = 5 * time.Second
	// runAliveWindow のあいだ報告が無ければ、終わったとみなす（サーバが忙しくて、報告が何回か遅れることがある）
	runAliveWindow = 20 * time.Second
	// runForgetAfter のあいだ報告が無ければ、一覧から消す。PC がスリープから戻ったときに、止めるよう頼まれていたことを忘れないよう長くする
	runForgetAfter = time.Hour
)

var (
	// ErrRunAlreadyActive は、その利用者の分をもう作っていることを表す。
	ErrRunAlreadyActive = errors.New("semantic cache is already being generated for the user")
	// ErrScreenRunBusy は、画面から始めた別の利用者の分を作っている途中なので、始められないことを表す。
	ErrScreenRunBusy = errors.New("semantic cache started from the screen is being generated for another user")
)

// RunState は、ある利用者の分を作っているか。
type RunState string

const (
	RunStateIdle    RunState = "idle"
	RunStateRunning RunState = "running"
	// RunStateStopping は、止めるよう頼んだが、まだ終わっていない
	RunStateStopping RunState = "stopping"
)

// runKey は1つの実行。1つのプロセスが何人分も続けて作るとき、実行 ID は同じになる。
type runKey struct{ userID, runID string }

type run struct {
	reportedAt      time.Time
	isStopRequested bool
	// isScreenProcess は、画面から始めたプロセスが動いている間 true（モデルを読んでいる間は、報告がまだ来ない）
	isScreenProcess bool
}

// runTable は実行の一覧。
type runTable struct {
	now func() time.Time

	mu   sync.Mutex
	runs map[runKey]*run
	// failedUsers は、画面から始めた前回の分が失敗して終わった利用者
	failedUsers map[string]struct{}
}

func newRunTable(now func() time.Time) *runTable {
	return &runTable{now: now, runs: map[runKey]*run{}, failedUsers: map[string]struct{}{}}
}

var runs = newRunTable(time.Now)

// RunReply は報告への返事。
type RunReply struct {
	// IsStopRequested なら、作るのをやめる
	IsStopRequested bool
	// IsAnotherRunActive なら、同じ利用者の分をほかで作っているので、始めない（isExclusive の報告にだけ返す）
	IsAnotherRunActive bool
}

// BeginScreenRun は、画面から始める実行を一覧に載せる。プロセスが終わったら finish を呼ぶ（err は終わり方。nil なら成功）。
//
// 画面から始められるのは、サーバ全体で同時に1つだけ。何人分も同時に作ると、CPU とモデルのメモリーを人数分使う。
func BeginScreenRun(userID string, runID string) (finish func(err error), err error) {
	return runs.beginScreenRun(userID, runID)
}

// ReportRun は、作る側からの「動いている」という報告を受け取る。一覧に無い実行は、新しく載せる（gkill を再起動した後など）。
// isExclusive なら、同じ利用者の分をほかで作っているときは載せずに、そのことを返す。
func ReportRun(userID string, runID string, isExclusive bool) RunReply {
	return runs.report(userID, runID, isExclusive)
}

// FinishRun は、作る側からの「終わった」という報告を受け取る。
func FinishRun(userID string, runID string) { runs.finish(userID, runID) }

// StopRuns は、今動いている userID の分を止めるよう頼む。始め方は問わない。この後に始まるものは止めない。
func StopRuns(userID string) { runs.stop(userID) }

// RunStatusOf は、userID の分を今作っているかと、画面から始めた前回の分が失敗して終わったかを返す。
func RunStatusOf(userID string) (state RunState, isLastFailed bool) { return runs.status(userID) }

// isAlive は mu を持った状態で呼ぶ。
func (t *runTable) isAlive(r *run) bool {
	return r.isScreenProcess || t.now().Sub(r.reportedAt) < runAliveWindow
}

// isUserActive は、except のほかに userID の分を作っている実行があるか。mu を持った状態で呼ぶ。
func (t *runTable) isUserActive(userID string, except runKey) bool {
	for key, r := range t.runs {
		if key.userID == userID && key != except && t.isAlive(r) {
			return true
		}
	}
	return false
}

func (t *runTable) beginScreenRun(userID string, runID string) (func(err error), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := runKey{userID, runID}
	if t.isUserActive(userID, runKey{}) {
		return nil, ErrRunAlreadyActive
	}
	for _, r := range t.runs {
		if r.isScreenProcess {
			return nil, ErrScreenRunBusy
		}
	}
	started := &run{reportedAt: t.now(), isScreenProcess: true}
	t.runs[key] = started
	delete(t.failedUsers, userID)
	return func(err error) {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.runs, key)
		if err != nil && !started.isStopRequested {
			t.failedUsers[userID] = struct{}{}
		}
	}, nil
}

func (t *runTable) report(userID string, runID string, isExclusive bool) RunReply {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.forgetOld()
	key := runKey{userID, runID}
	if isExclusive && t.isUserActive(userID, key) {
		return RunReply{IsAnotherRunActive: true}
	}
	r, exist := t.runs[key]
	if !exist {
		r = &run{}
		t.runs[key] = r
		delete(t.failedUsers, userID) // 別の方法で作り直しているので、前回の失敗は出さない
	}
	r.reportedAt = t.now()
	return RunReply{IsStopRequested: r.isStopRequested}
}

func (t *runTable) finish(userID string, runID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := runKey{userID, runID}
	// 画面から始めたものは、プロセスが終わったときに BeginScreenRun の finish で消す
	if r, exist := t.runs[key]; exist && !r.isScreenProcess {
		delete(t.runs, key)
	}
}

func (t *runTable) stop(userID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, r := range t.runs {
		if key.userID == userID && t.isAlive(r) {
			r.isStopRequested = true
		}
	}
}

func (t *runTable) status(userID string) (state RunState, isLastFailed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state = RunStateIdle
	for key, r := range t.runs {
		if key.userID != userID || !t.isAlive(r) {
			continue
		}
		if !r.isStopRequested {
			return RunStateRunning, false
		}
		state = RunStateStopping
	}
	_, isLastFailed = t.failedUsers[userID]
	return state, isLastFailed
}

// forgetOld は、終わったと知らせずにいなくなった実行を消す。mu を持った状態で呼ぶ。
func (t *runTable) forgetOld() {
	for key, r := range t.runs {
		if !r.isScreenProcess && t.now().Sub(r.reportedAt) >= runForgetAfter {
			delete(t.runs, key)
		}
	}
}
