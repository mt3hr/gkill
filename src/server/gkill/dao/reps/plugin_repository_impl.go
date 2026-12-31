package reps

// 編集前に読む: .claude/skills/gkill-plugin/SKILL.md（この領域の必ず守る条件の定義元）

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// pluginProcess はプラグインプロセスとのstdio通信状態を管理する。
//
// stdoutの読み取りはプロセスごとに常駐する1本のgoroutine（リーダー）が担当する。
// bufio.Scanner は並行安全ではないので、scanner に触れてよいのはリーダーだけ。
// リクエスト側は respCh 経由で応答を受け取り、レスポンスIDで自分宛てかを判定する。
type pluginProcess struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	scanner *bufio.Scanner
	started bool

	// respCh はリーダーから応答を受け取るチャネル。
	// 呼び出しは実行スロットで1件ずつ順に処理されるので、打ち切られた呼び出しの
	// 積み残しは高々1件。バッファ1で足りる。
	respCh chan scanResult
	// retired はこのプロセスをもう使わないことを示す。閉じるとリーダーが抜ける。
	retired chan struct{}
	// retireOnce は retired の二重closeを防ぐ。
	retireOnce sync.Once
	// readerDone はリーダーが抜けきったことを示す。
	// stdoutを読んでいる最中に cmd.Wait() を呼ぶのは os/exec が禁じているので、
	// Close はこれを待ってから Wait する。
	readerDone chan struct{}
}

const (
	// pluginCallTimeout はプラグインに応答を待つデフォルトの期限。
	// この期限を超えたら「プラグインが詰まっている」とみなしてプロセスを回収する。
	pluginCallTimeout = 30 * time.Second

	// maxPluginQueueWait は実行スロットが空くのを待つ上限。
	// ここで待ちきれなかったのは「混んでいる」だけなので、
	// プロセスには手を出さずにビジーとして返す。
	maxPluginQueueWait = 10 * time.Second

	// pluginGPSLogPageSize は get_gps_logs 1回で受け取る点数。
	// 1点はJSONで約95バイト。親の bufio.Scanner は32MBなので、
	// 余裕をみて10万点（約9.5MB）で切る。
	pluginGPSLogPageSize = 100000

	// maxPluginGPSLogPoints は1回の取得で受け取る合計の上限。
	// ロケーション履歴の全件書き出しは数百万点になることがあり、
	// 際限なく受け取るとgkillのヒープを使い切る。
	maxPluginGPSLogPoints = 2000000

	// PluginAttachmentChunkBytes は get_attachment 1回で受け取る大きさの上限。
	// base64 にすると 4/3 倍になる。1応答の上限（32MiB）より十分小さくし、1回の呼び出しが順番待ちを長くしないようにする。
	PluginAttachmentChunkBytes = 4 << 20
)

// ErrPluginBusy はプラグインの実行スロットが空かずに待ちきれなかったことを表す。
// プラグインが異常なわけではないので、プロセスは回収しない。
// 応答の reason（plugin_busy）はこの型が返す（message.Reasoner）。errors.Is の同一性は変わらない。
var ErrPluginBusy error = &message.ReasonError{Msg: "plugin is busy", Reason: message.ReasonPluginBusy}

// ErrPluginReturnedErrors は、プラグインが応答の Errors 欄（アプリケーションエラー）を
// 返したことを表す判定用の特別な値。プロセス自体は健全なので、この場合はプロセスを終了させず・再送しない。
var ErrPluginReturnedErrors error = &message.ReasonError{Msg: "plugin returned application errors", Reason: message.ReasonPluginError}

// ErrPluginAttachmentNotFound は、記録に、頼んだキーの添付が無いことを表す。
var ErrPluginAttachmentNotFound = errors.New("plugin attachment is not found")

// pluginRepositoryImpl は PluginRepository インターフェースの実装。
// プラグインバイナリをサブプロセスとして起動し、stdio 改行区切りJSONで通信する。
type pluginRepositoryImpl struct {
	// callSlot は容量1のチャネルで、プラグインへの操作を1件ずつ順に処理させる。
	// 「待つのをやめる」と「プロセスを終了させる」を分けた理由と却下案:
	// documents/adr/0301-plugin-cancel-vs-kill.md
	// ミューテックスではなくチャネルなのは「待つのをやめられる」ようにするため。
	// 待ちを打ち切れないと、順番を待っている間に期限を使い切り、
	// 応答しているだけのプラグインを期限切れとして終了させてしまう。
	callSlot     chan struct{}
	callSlotOnce sync.Once

	userID    string // gkillユーザID
	pluginDir string // $GKILL_HOME/plugins/{userID}/{pluginName}/
	manifest  gkill_plugin.PluginManifest
	// userDataDir は利用者のデータのフォルダを返す（起動のたびに呼ぶ）。nil なら渡さない
	userDataDir func() string

	proc *pluginProcess // nil = 未起動

	// typedIndex は型別/付随データを提供するプラグインだけが持つ索引。
	// providesを宣言していないプラグイン（antigravity/chatgpt/claudeai/claudecode/codex/example）と、
	// providesがgpslogだけのプラグインではnilのままで、UpdateCacheも何もしない。
	typedIndex *PluginTypedIndex

	// gpsStats はGPSログのスナップショット統計。GPSLogRepositoryアダプタが取得のたびに預ける。
	// 一度も取得していなければnil。読み取りは非ブロッキング（プラグインへは行かない）。
	gpsStats atomic.Pointer[GPSIndexStats]

	// stderrRing はプラグインstderrの末尾を保持する（診断用。PluginInfo.last_error の源）。
	stderrRing *pluginStderrRing
	// running はプロセスが起動済みかの受動フラグ。
	// IsAlive は「呼ぶとプロセスを起動する」副作用を持つため、
	// 起動を伴わない読み取り（ProcessRunning）の対として持つ。
	running atomic.Bool

	// lastFindErrLogUnixNano は FindKyous の失敗ログを間引くための直近出力時刻。
	//
	// **検索1回につきプラグイン1本あたり1行**出るので、プラグインがいつも失敗する状態だと
	// 全検索ぶん積む。利用者へは AppendPluginFindWarning が毎回伝わるので、
	// ログ側は一定時間ごとに間引いてよい（threads.logInlineFallback と同じ考え方）。
	lastFindErrLogUnixNano atomic.Int64
	// findErrCount は間引いた分も含む FindKyous の失敗の累計。
	findErrCount atomic.Int64

	// repNames は get_rep_name の応答 rep_names のキャッシュ。nil = 未取得。
	// 名前の列挙は検索のたび（find_filter.go の Step4）に来るので、
	// pluginRepNamesTTL の間は stdio へ行かずにここから答える。
	repNames atomic.Pointer[pluginRepNamesCache]
}

// pluginRepNamesTTL は申告された rep 名を使い回す時間。
// プラグインが取り込みを進めて名前が増えても、この時間以内には一覧へ現れる
// （「追加した記録が最大1分見えない」のと同じ取り決め）。
//
// 取得に失敗したときもフォールバック値をこの時間だけ使い回す。
// 応答しないプラグインへ検索のたびに取りに行くと、Step4 は fan-out の外で逐次に走るので
// 全検索が期限（pluginCallTimeout）ぶん止まる。失敗のコストは1分に1回に抑える。
const pluginRepNamesTTL = time.Minute

// pluginRepNamesCache は申告された rep 名のスナップショット。
type pluginRepNamesCache struct {
	names     []string
	fetchedAt time.Time
	// declared は names が get_rep_name の応答（rep_names 非 null）から来たことを表す。
	// false は manifest の rep_name にフォールバックした値。
	declared bool
}

// isDeclared は name が申告済みの rep 名かを返す。
func (c *pluginRepNamesCache) isDeclared(name string) bool {
	if c == nil || !c.declared {
		return false
	}
	return slices.Contains(c.names, name)
}

// インターフェース適合確認（コンパイル時チェック）
var _ PluginRepository = (*pluginRepositoryImpl)(nil)
var _ pluginIndexSource = (*pluginRepositoryImpl)(nil)

// NewPluginRepository はプラグインリポジトリを作成する。
// プロセスは初回クエリ時に遅延起動する。userDataDir は起動のたびに呼び、環境変数 GKILL_USER_DATA で渡す（nil なら渡さない）。
func NewPluginRepository(userID string, pluginDir string, manifest gkill_plugin.PluginManifest, userDataDir func() string) PluginRepository {
	rep := &pluginRepositoryImpl{
		callSlot:    make(chan struct{}, 1),
		userID:      userID,
		pluginDir:   pluginDir,
		manifest:    manifest,
		userDataDir: userDataDir,
		stderrRing:  newPluginStderrRing(),
	}
	// providesがgpslogだけのプラグインには索引を作らない。
	// 索引の材料は型別データと付随データで、GPSログはどちらでもないため
	// 作っても中身が入らず never_built のまま固定される（NeedsTypedIndexのコメント参照）。
	if manifest.NeedsTypedIndex() {
		rep.typedIndex = newPluginTypedIndex(rep)
	}
	return rep
}

// GPSIndexStats はGPSログのスナップショット統計。プラグイン一覧APIが返す。
//
// 型別索引(PluginTypedIndex)とは別物。GPSログはKyouではないので型別索引には載らず、
// providesがgpslogだけのプラグインは型別索引そのものを持たない。
type GPSIndexStats struct {
	// PointCount は重複排除前のスナップショットの点数。
	PointCount int
	// Oldest / Newest は点のRelatedTimeの範囲。点が0件ならゼロ値。
	Oldest time.Time
	Newest time.Time
	// FetchedAt はスナップショットを取得した時刻（＝この統計がいつの時点のものか）。
	FetchedAt time.Time
}

// gpsIndexStatsSink はGPSスナップショットの統計を預かれるプラグインリポジトリ。
// アダプタ(gpsLogRepositoryPluginImpl)がインタフェース越しに預けるためのメソッド。
type gpsIndexStatsSink interface {
	SetGPSIndexStats(stats GPSIndexStats)
}

// SetGPSIndexStats はGPSスナップショットの統計を預かる。
//
// 呼ぶのは GPSLogRepository アダプタ(gpsLogRepositoryPluginImpl.publishStats)だけ。
// プラグイン一覧APIは wrapAuth でリポジトリ解決を通らずGPSLogRepsへ到達できないので、
// 統計を持っているアダプタ側から、両経路で同一インスタンスであるここへ預ける。
func (p *pluginRepositoryImpl) SetGPSIndexStats(stats GPSIndexStats) {
	p.gpsStats.Store(&stats)
}

// GPSIndexStats は直近に取得したGPSスナップショットの統計を返す。
// 一度も取得していなければnil。決してブロックしない（プラグインへは行かない）。
func (p *pluginRepositoryImpl) GPSIndexStats() *GPSIndexStats {
	return p.gpsStats.Load()
}

// TypedIndex は型別データ・付随データの索引を返す。持たないプラグインではnil。
func (p *pluginRepositoryImpl) TypedIndex() *PluginTypedIndex {
	return p.typedIndex
}

// indexRepName は索引用にリポジトリ表示名を返す。
func (p *pluginRepositoryImpl) indexRepName() string {
	return p.manifest.RepName
}

// indexIsDeclaredRepName は索引用に、name が申告済みの rep 名かを返す。
func (p *pluginRepositoryImpl) indexIsDeclaredRepName(name string) bool {
	return p.isDeclaredRepName(name)
}

// indexPluginName は索引用にプラグイン名を返す。
func (p *pluginRepositoryImpl) indexPluginName() string {
	return p.manifest.Name
}

// indexProvidedKinds は索引用に manifest.provides の集合を返す。
func (p *pluginRepositoryImpl) indexProvidedKinds() map[gkill_plugin.PluginProvidedKind]struct{} {
	return p.manifest.ProvidedKinds()
}

// indexFetchAll は索引の材料を1回のfind_kyousで取ってくる。
//
// FindQuery は IncludeEndTimeIs だけを立て、IDs・Reps・期間などの絞り込みは**入れないこと**。
// 索引は全ての型別アダプタの材料で、問い合わせごとの絞り込みはアダプタ側（findKyous と
// pluginKyouMatchesQuery）でやる。FindQuery の IDs や Reps に従うプラグインに
// 絞り込みを渡すと、部分集合しか返らず索引が欠ける。
// IncludeEndTimeIs を立てるのは、TimeIs の終了の Kyou（timeis_end）も索引に持たせるため
// （返すかどうかは問い合わせの IncludeEndTimeIs で決める。ADR-0318）。
func (p *pluginRepositoryImpl) indexFetchAll(ctx context.Context) ([]gkill_plugin.PluginKyou, error) {
	return p.findPluginKyous(ctx, &gkill_plugin.PluginQuery{
		OnlyLatestData: true,
		FindQuery:      &find.FindQuery{OnlyLatestData: true, IncludeEndTimeIs: true},
	})
}

// slot は実行スロットのチャネルを返す。
// ゼロ値の pluginRepositoryImpl から使われても動くように遅延初期化する。
func (p *pluginRepositoryImpl) slot() chan struct{} {
	p.callSlotOnce.Do(func() {
		if p.callSlot == nil {
			p.callSlot = make(chan struct{}, 1)
		}
	})
	return p.callSlot
}

// acquireCallSlot は実行スロットを取得する。
// wait を超えても空かなければ ErrPluginBusy を返す。
// ctx のキャンセルでも待つのをやめる（呼び出し元が結果を要らなくなっただけなので
// プロセスには手を出さない。行列が短くなるぶんむしろ望ましい）。
func (p *pluginRepositoryImpl) acquireCallSlot(ctx context.Context, wait time.Duration) (release func(), err error) {
	slot := p.slot()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	default:
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-ctx.Done():
		// 呼び出し元に期限があると wait はその残り時間になるので（callCommand）、
		// 待ちの上限タイマーと ctx の期限はほぼ同時に切れる。両方が届いた select は
		// どちらを選ぶか決まらず、負荷が高いと期限切れのほうが選ばれて、
		// 「スロットが空かなかった」がErrPluginBusy ではない通常の期限切れになっていた。
		// 期限で待ちが終わったのはスロットが空かなかったからなので、上限タイマーと同じく
		// ErrPluginBusy にそろえる。キャンセル（結果が要らなくなった）はそのまま返す。
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("plugin %s: %w", p.manifest.Name, ErrPluginBusy)
		}
		return nil, ctx.Err()
	case <-timer.C:
		return nil, fmt.Errorf("plugin %s: %w", p.manifest.Name, ErrPluginBusy)
	}
}

// ensureStarted はプラグインプロセスが起動していることを保証する。
// 呼び出し側で実行スロットを取得済みであること。
// プロセスの生存期間はリクエストコンテキストに依存させないよう context.Background() を使う。
func (p *pluginRepositoryImpl) ensureStarted() error {
	if p.proc != nil && p.proc.started {
		return nil
	}
	// 差し替える前に古いプロセスを片付ける。
	// リーダーが応答の送信でブロックしたまま残らないようにする。
	if p.proc != nil {
		p.retire(p.proc)
	}

	execPath := PluginExecutablePath(p.pluginDir, p.manifest.Executable)

	// プロセスはリクエストのキャンセルで終了させないためBackground contextを使う
	cmd := exec.CommandContext(context.Background(),
		execPath,
		"--gkill-plugin-dir", p.pluginDir,
		"--gkill-user-id", p.userID,
		"--gkill-protocol-version", p.manifest.ProtocolVersion,
	)
	userDataDir := ""
	if p.userDataDir != nil {
		userDataDir = p.userDataDir()
	}
	cmd.Env = PluginProcessEnv(userDataDir)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("error at get stdin pipe for plugin %s: %w", p.manifest.Name, err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("error at get stdout pipe for plugin %s: %w", p.manifest.Name, err)
	}
	// stderr は本体のstderrへ出力しつつ、末尾をリングにもコピーする。
	// 以前は直結で、プラグインのビルドエラーがAPIから一切診断できなかった（指摘 D2）
	cmd.Stderr = io.MultiWriter(os.Stderr, p.stderrRing)

	if err := cmd.Start(); err != nil {
		// 起動失敗もリングに残す（プロセスが1行も吐けない失敗はここでしか捕まらない）
		fmt.Fprintf(p.stderrRing, "gkill: failed to start plugin: %v\n", err)
		return fmt.Errorf("error at start plugin %s (%s): %w", p.manifest.Name, execPath, err)
	}

	scanner := bufio.NewScanner(stdout)
	// 大きな会話HTMLレスポンスに対応するため上限は32MB。
	//
	// ★初期バッファに 32MB を渡してはいけない。
	//   Scanner.Buffer の第1引数は「最初に確保する領域」で、第2引数が上限。
	//   make([]byte, 32MB) を渡すと、大きな応答が一度も来なくても
	//   プロセス1本につき32MBを即時確保してゼロ埋めする。
	//   プラグイン数本×複数ユーザーで常時数百MBを占めていた(実測。
	//   pprofで ensureStarted がプラグイン本数×32MBとして観測された)。
	//   64KBから始めれば、必要になった行だけが上限まで育つ。
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)

	proc := &pluginProcess{
		cmd:        cmd,
		stdin:      stdin,
		scanner:    scanner,
		started:    true,
		respCh:     make(chan scanResult, 1),
		retired:    make(chan struct{}),
		readerDone: make(chan struct{}),
	}
	p.proc = proc
	p.running.Store(true)
	go p.readLoop(proc)

	slog.Log(context.Background(), gkill_log.Info, "plugin started", "plugin_name", fmt.Sprintf("%q", p.manifest.Name), "user_id", fmt.Sprintf("%q", p.userID))
	return nil
}

// readLoop はプロセスごとに1本だけ走る常駐リーダー。
// scanner を触るのはこのgoroutineだけで、リクエスト側は respCh 経由で受け取る。
// retired が閉じられたら、誰も読んでいなくても抜ける。
func (p *pluginRepositoryImpl) readLoop(proc *pluginProcess) {
	defer close(proc.readerDone)
	for {
		if !proc.scanner.Scan() {
			var result scanResult
			if scanErr := proc.scanner.Err(); scanErr != nil {
				result = scanResult{err: fmt.Errorf("error at read from plugin stdout %s: %w", p.manifest.Name, scanErr)}
			} else {
				result = scanResult{err: fmt.Errorf("plugin %s closed stdout unexpectedly", p.manifest.Name)}
			}
			p.deliver(proc, result)
			return
		}
		b := make([]byte, len(proc.scanner.Bytes()))
		copy(b, proc.scanner.Bytes())
		if !p.deliver(proc, scanResult{data: b}) {
			return
		}
	}
}

// deliver は応答をリクエスト側へ渡す。渡せたら true。
// 誰も読んでいなくても retired で必ず抜けられるようにして、リーダーを残さない。
func (p *pluginRepositoryImpl) deliver(proc *pluginProcess, result scanResult) bool {
	select {
	case proc.respCh <- result:
		return true
	case <-proc.retired:
		return false
	}
}

// retire はプロセスを使用終了にする。リーダーを解放し、プロセスを強制終了する。
// 複数回呼んでも安全。呼び出し側で実行スロットを取得済みであること。
func (p *pluginRepositoryImpl) retire(proc *pluginProcess) {
	p.running.Store(false)
	proc.retireOnce.Do(func() { close(proc.retired) })
	proc.started = false
	if proc.cmd.Process != nil {
		_ = proc.cmd.Process.Kill()
	}
}

// scanResult は scanner.Scan() の結果を goroutine 間で受け渡すための型。
type scanResult struct {
	data []byte
	err  error
}

// sendRequest は改行区切りJSONでリクエストを送り、自分宛てのレスポンスを受け取る。
// 呼び出し前に実行スロットを取得済みであること。
//
// 打ち切りの契機を2つに分けているのが要点。
//   - callerCtx: HTTPクライアントの切断やサーバ終了。待つのをやめるだけで、
//     プラグインプロセスには手を出さない。遅れて届く応答は次の呼び出しが
//     レスポンスIDの不一致で読み捨てる。
//   - timeoutCtx: gkill自身が定めた期限（デフォルト30秒 / IsAliveの5秒）。
//     応答が返らない＝プラグインが詰まっているということなので、
//     プロセスを回収する。回収しないと以降の呼び出しも全部詰まったままになる。
func (p *pluginRepositoryImpl) sendRequest(callerCtx context.Context, timeoutCtx context.Context, req gkill_plugin.PluginRequest) (*gkill_plugin.PluginResponse, error) {
	// リーダーと共有するのはこのローカル変数だけにする。
	// p.proc を直接参照すると ensureStarted の差し替えと競合する。
	proc := p.proc

	reqBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("error at marshal plugin request: %w", err)
	}

	if _, err := fmt.Fprintf(proc.stdin, "%s\n", reqBytes); err != nil {
		proc.started = false
		return nil, fmt.Errorf("error at write to plugin stdin %s: %w", p.manifest.Name, err)
	}

	for {
		select {
		case <-timeoutCtx.Done():
			p.retire(proc)
			return nil, fmt.Errorf("plugin %s request timed out: %w", p.manifest.Name, timeoutCtx.Err())
		case <-callerCtx.Done():
			// 呼び出し元にDeadlineが設定されていた場合、timeoutCtx はその同じ期限を
			// 引き継いでいるので、両方がほぼ同時にDoneになりselectがどちらを選ぶか決まらない。
			// タイミングではなくエラーの種類で判定する。
			//   DeadlineExceeded … 「これ以上待たない」という判断（IsAliveの5秒など）
			//                       なのでプラグインを回収する
			//   Canceled        … 呼び出し元が結果を要らなくなっただけ。プロセスには触らない
			if errors.Is(callerCtx.Err(), context.DeadlineExceeded) {
				p.retire(proc)
				return nil, fmt.Errorf("plugin %s request timed out: %w", p.manifest.Name, callerCtx.Err())
			}
			return nil, fmt.Errorf("plugin %s request canceled: %w", p.manifest.Name, callerCtx.Err())
		case result, ok := <-proc.respCh:
			if !ok {
				proc.started = false
				return nil, fmt.Errorf("plugin %s closed stdout unexpectedly", p.manifest.Name)
			}
			if result.err != nil {
				proc.started = false
				return nil, result.err
			}
			var resp gkill_plugin.PluginResponse
			if err := json.Unmarshal(result.data, &resp); err != nil {
				return nil, fmt.Errorf("error at unmarshal plugin response %s: %w", p.manifest.Name, err)
			}
			// 打ち切った呼び出しの応答。読み捨てて自分の応答を待つ。
			// IDが空のものはSDKのパースエラー応答（writeError(encoder, "", ...)）なので
			// 自分宛てとして扱う。捨ててしまうと不正入力のたびに期限まで待つことになる。
			if resp.ID != "" && resp.ID != req.ID {
				slog.Log(callerCtx, gkill_log.Debug, "plugin discarded stale response", "plugin_name", fmt.Sprintf("%q", p.manifest.Name), "response_id", fmt.Sprintf("%q", resp.ID))
				continue
			}
			if len(resp.Errors) > 0 {
				return &resp, fmt.Errorf("plugin %s returned errors: %v: %w", p.manifest.Name, resp.Errors, ErrPluginReturnedErrors)
			}
			return &resp, nil
		}
	}
}

// callCommand は実行スロットを取り、ensureStarted・sendRequest・クラッシュ時リトライをまとめて実行する。
// スロットで全操作を1件ずつ順に処理することで並列リクエストによる競合を防ぐ。
//
// contextは2つに分ける。呼び出し元の ctx はそのまま「呼び出し元が結果を待つのをやめたか」
// を表し、timeoutCtx は「gkill自身がプラグインを見限る期限」を表す。
// 呼び出し元のキャンセル（HTTPクライアントの切断）を後者に混ぜると、
// 画面を操作しただけでプラグインプロセスが回収されてしまう。
//
// 順序が要点。
//  1. まず行列に並ぶ。混んでいるだけならビジーとして返し、プロセスには手を出さない。
//  2. スロットを取ってから、初めてプラグイン自身の期限を設定する。
//
// 期限をスロット取得より前に設定すると、順番を待っているだけで期限を使い切り、
// 正常に応答しているプラグインを期限切れとして終了させてしまう。
// 一覧の行数ぶんの本文取得が同時に来たときに実際にこれが起きた。
func (p *pluginRepositoryImpl) callCommand(ctx context.Context, req gkill_plugin.PluginRequest) (*gkill_plugin.PluginResponse, error) {
	// 呼び出し元が期限を設定していれば、その「残り時間」を実行に使える時間として引き継ぐ。
	// 期限そのものを引き継ぐと、順番を待っている間にその時間を使い切ってしまう。
	executionBudget := pluginCallTimeout
	queueWait := maxPluginQueueWait
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		executionBudget = time.Until(deadline)
		if executionBudget <= 0 {
			return nil, fmt.Errorf("plugin %s request timed out: %w", p.manifest.Name, context.DeadlineExceeded)
		}
		// 期限が短い呼び出し（IsAliveの5秒など）は行列でも長く待たない
		queueWait = min(queueWait, executionBudget)
	}

	release, err := p.acquireCallSlot(ctx, queueWait)
	if err != nil {
		return nil, err
	}
	defer release()

	// 呼び出し元のキャンセルは引き継がず、期限だけをここから設定し直す
	timeoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), executionBudget)
	defer cancel()

	if err := p.ensureStarted(); err != nil {
		return nil, err
	}

	resp, err := p.sendRequest(ctx, timeoutCtx, req)
	if err != nil {
		// アプリケーションエラー（プラグインが Errors 欄を返した）はプロセスが健全なので、
		// 終了させず・再送せずにそのまま返す。終了させると本文取得のたびに再起動が延々続く。
		if errors.Is(err, ErrPluginReturnedErrors) {
			return resp, err
		}
		// 打ち切り（呼び出し元のキャンセル・期限切れ）はリトライしない
		if ctx.Err() != nil || timeoutCtx.Err() != nil {
			return nil, err
		}
		// プロセスクラッシュ時のみ1回リトライ（自動再起動）
		slog.Log(ctx, gkill_log.Warn, "plugin error, retrying", "plugin_name", fmt.Sprintf("%q", p.manifest.Name), "error", fmt.Sprintf("%q", err))
		p.retire(p.proc)
		if startErr := p.ensureStarted(); startErr != nil {
			return nil, fmt.Errorf("plugin restart failed %s: %w (original: %v)", p.manifest.Name, startErr, err)
		}
		resp, err = p.sendRequest(ctx, timeoutCtx, req)
		if err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// --- Repository interface 実装 ---

// findPluginKyous はfind_kyousを1回投げて受け取ったままのPluginKyouを返す。
// FindKyous と索引の再構築(indexFetchAll)で共有する。
func (p *pluginRepositoryImpl) findPluginKyous(ctx context.Context, pq *gkill_plugin.PluginQuery) ([]gkill_plugin.PluginKyou, error) {
	req := gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "find_kyous",
		Query:   pq,
	}
	resp, err := p.callCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Kyous, nil
}

// pluginFindErrLogInterval は FindKyous の失敗ログを出す最短間隔。
const pluginFindErrLogInterval = 1 * time.Minute

// logFindKyousError は FindKyous の失敗を間引いて Warn で出す。
//
// レベルが Warn なのは、これがプラグイン側の障害で、gkill 本体は残りの rep で
// 動き続けるため（結果が一部欠ける＝Warn）。利用者へは毎回 MSG000088 の警告が届く。
func (p *pluginRepositoryImpl) logFindKyousError(ctx context.Context, findErr error) {
	count := p.findErrCount.Add(1)
	now := time.Now().UnixNano()
	last := p.lastFindErrLogUnixNano.Load()
	if now-last < int64(pluginFindErrLogInterval) {
		return
	}
	if !p.lastFindErrLogUnixNano.CompareAndSwap(last, now) {
		return
	}
	slog.Log(ctx, gkill_log.Warn, "plugin find_kyous error",
		"plugin_name", fmt.Sprintf("%q", p.manifest.Name),
		"error_count", count,
		"error", fmt.Sprintf("%q", findErr))
}

func (p *pluginRepositoryImpl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	pluginKyous, err := p.findPluginKyous(ctx, findQueryToPluginQuery(query))
	if err != nil {
		p.logFindKyousError(ctx, err)
		// プラグイン障害で検索全体を失敗させない方針は維持しつつ、
		// 「知らせないまま欠ける」ことがないよう警告として記録する(呼び出し元がメッセージ表示に使う)
		AppendPluginFindWarning(ctx, p.manifest.Name)
		return map[string][]Kyou{p.manifest.RepName: {}}, nil
	}

	kyous := make([]Kyou, 0, len(pluginKyous))
	matchesQuery := newPluginKyouMatcher(query)
	for _, pk := range pluginKyous {
		k := convertPluginKyouToKyouWith(pk, p.manifest.RepName, p.isDeclaredRepName)
		if matchesQuery(k) {
			kyous = append(kyous, k)
		}
	}
	return map[string][]Kyou{p.manifest.RepName: kyous}, nil
}

func (p *pluginRepositoryImpl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	req := gkill_plugin.PluginRequest{
		ID:         uuid.New().String(),
		Command:    "get_kyou",
		KyouID:     id,
		UpdateTime: updateTime,
	}

	resp, err := p.callCommand(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.Kyou == nil {
		return nil, nil
	}
	kyou := convertPluginKyouToKyouWith(*resp.Kyou, p.manifest.RepName, p.isDeclaredRepName)
	return &kyou, nil
}

func (p *pluginRepositoryImpl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyou, err := p.GetKyou(ctx, id, nil)
	if err != nil {
		return nil, err
	}
	if kyou == nil {
		return []Kyou{}, nil
	}
	return []Kyou{*kyou}, nil
}

func (p *pluginRepositoryImpl) GetPath(ctx context.Context, _ string) (string, error) {
	return p.pluginDir, nil
}

func (p *pluginRepositoryImpl) GetRepName(_ context.Context) (string, error) {
	return p.manifest.RepName, nil
}

// GetRepNames は申告された rep 名の全集合を返す（RepNamesProvider）。
//
// pluginRepNamesTTL 以内のキャッシュがあればそれを返し、無ければ get_rep_name を送る。
// 応答に rep_names が無い（null）プラグインは manifest の rep_name 1つ。
// 取得に失敗しても**エラーにしない**: 前回の値があればそれを、無ければ manifest の名前を返す。
// ここは GetAllRepNames と検索の rep 名の一致判定から呼ばれ、失敗を返すとその1本のために
// 検索全体が失敗する。FindKyous の失敗が警告止まりなのと同じ扱いにする。
func (p *pluginRepositoryImpl) GetRepNames(ctx context.Context) ([]string, error) {
	if cached := p.repNames.Load(); cached != nil && time.Since(cached.fetchedAt) < pluginRepNamesTTL {
		return slices.Clone(cached.names), nil
	}

	names, declared, err := p.fetchRepNames(ctx)
	if err != nil {
		previous := p.repNames.Load()
		fallback := &pluginRepNamesCache{names: []string{p.manifest.RepName}, fetchedAt: time.Now()}
		if previous != nil {
			fallback.names = previous.names
			fallback.declared = previous.declared
		}
		slog.Log(ctx, gkill_log.Warn, "plugin get_rep_name failed, using fallback rep names",
			"plugin_name", fmt.Sprintf("%q", p.manifest.Name),
			"fallback_rep_names", fmt.Sprintf("%q", fallback.names),
			"error", fmt.Sprintf("%q", err))
		p.repNames.Store(fallback)
		return slices.Clone(fallback.names), nil
	}
	p.repNames.Store(&pluginRepNamesCache{names: names, fetchedAt: time.Now(), declared: declared})
	return slices.Clone(names), nil
}

// fetchRepNames は get_rep_name を送り、申告された rep 名を返す。
// 2つ目の戻り値は応答に rep_names があったか（null なら false で manifest の名前を返す）。
// 空文字と重複は除く。
func (p *pluginRepositoryImpl) fetchRepNames(ctx context.Context) ([]string, bool, error) {
	resp, err := p.callCommand(ctx, gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "get_rep_name",
	})
	if err != nil {
		return nil, false, err
	}
	if resp.RepNames == nil {
		return []string{p.manifest.RepName}, false, nil
	}
	names := make([]string, 0, len(resp.RepNames))
	seen := make(map[string]struct{}, len(resp.RepNames))
	for _, name := range resp.RepNames {
		if name == "" {
			continue
		}
		if _, exist := seen[name]; exist {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names, true, nil
}

// isDeclaredRepName は name が get_rep_name で申告済みの rep 名かを返す。
// キャッシュだけを見て、プラグインへは行かない（Kyou 1件ごとに呼ばれるため）。
// 未取得なら false で、従来どおり manifest 名との不一致として1回だけ警告される。
func (p *pluginRepositoryImpl) isDeclaredRepName(name string) bool {
	return p.repNames.Load().isDeclared(name)
}

func (p *pluginRepositoryImpl) UpdateCache(ctx context.Context) error {
	// 取り込みが進んで名前が増えていることがあるので、申告された rep 名は取り直す。
	// 捨てずに古くするだけにするのは、取り直しに失敗したとき前回の値へ戻れるようにするため。
	if cached := p.repNames.Load(); cached != nil {
		p.repNames.Store(&pluginRepNamesCache{names: cached.names, declared: cached.declared})
	}
	// providesを宣言していないプラグインでは索引を持たない。
	// 従来どおり何もしないことで、既存プラグインに新たなfind_kyousを発生させない。
	if p.typedIndex == nil {
		return nil
	}
	return p.typedIndex.Refresh(ctx)
}

// GetPluginGPSLogs は期間に含まれるGPSログをプラグインから取得する。
func (p *pluginRepositoryImpl) GetPluginGPSLogs(ctx context.Context, startTime *time.Time, endTime *time.Time) ([]GPSLog, error) {
	if !p.manifest.ProvidesKind(gkill_plugin.PluginProvidesGPSLog) {
		return nil, fmt.Errorf("plugin %s does not provide gpslog", p.manifest.Name)
	}
	start, end := NormalizeGPSLogPeriod(startTime, endTime)

	gpsLogs := []GPSLog{}
	offset := 0
	for {
		resp, err := p.callCommand(ctx, gkill_plugin.PluginRequest{
			ID:      uuid.New().String(),
			Command: "get_gps_logs",
			GPSLogQuery: &gkill_plugin.PluginGPSLogQuery{
				StartTime: start,
				EndTime:   end,
				Offset:    offset,
				Limit:     pluginGPSLogPageSize,
			},
		})
		if err != nil {
			return nil, err
		}
		for _, pluginGPSLog := range resp.GPSLogs {
			gpsLogs = append(gpsLogs, GPSLog{
				RelatedTime: pluginGPSLog.RelatedTime,
				Longitude:   pluginGPSLog.Longitude,
				Latitude:    pluginGPSLog.Latitude,
			})
		}
		// 「続きがある」と言いながら0件を返すプラグインで無限ループにしない
		if !resp.HasMoreGPSLogs || len(resp.GPSLogs) == 0 {
			break
		}
		offset += len(resp.GPSLogs)
		if len(gpsLogs) >= maxPluginGPSLogPoints {
			slog.Log(ctx, gkill_log.Warn, "plugin returned too many gps logs, truncated", "plugin_name", fmt.Sprintf("%q", p.manifest.Name), "limit", maxPluginGPSLogPoints)
			break
		}
	}
	return gpsLogs, nil
}

func (p *pluginRepositoryImpl) GetLatestDataRepositoryAddress(_ context.Context, _ bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	return []gkill_cache.LatestDataRepositoryAddress{}, nil
}

func (p *pluginRepositoryImpl) Close(ctx context.Context) error {
	// シャットダウン時なので実行中の呼び出しが終わるまで待つ。
	// 期限切れの呼び出しはプロセスを回収してスロットを解放するので、待ち続けることはない。
	release, err := p.acquireCallSlot(ctx, pluginCallTimeout)
	if err != nil {
		return fmt.Errorf("error at acquire plugin call slot for close %s: %w", p.manifest.Name, err)
	}
	defer release()

	if p.proc == nil || !p.proc.started {
		return nil
	}

	proc := p.proc

	req := gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "close",
	}
	reqBytes, _ := json.Marshal(req)
	fmt.Fprintf(proc.stdin, "%s\n", reqBytes) //nolint:errcheck

	// stdoutを読んでいる最中に cmd.Wait() を呼ぶのは os/exec が禁じている
	// （Waitがパイプを閉じてしまうため）。プロセス終了→リーダーがEOFで抜ける、
	// の順を待ってから Wait する。
	//
	// 待つ間は respCh を読み捨てる。closeコマンドの応答と、その後のEOF通知を
	// 誰も受け取らないと、リーダーが respCh への送信でブロックしたまま
	// readerDone が閉じられない。
	timeout := time.After(5 * time.Second)
	for waiting := true; waiting; {
		select {
		case <-proc.readerDone:
			waiting = false
		case <-proc.respCh:
			// closeの応答やEOF通知。もう誰も使わないので捨てる。
		case <-timeout:
			slog.Log(ctx, gkill_log.Warn, "plugin did not exit in time, killing", "plugin_name", fmt.Sprintf("%q", p.manifest.Name))
			p.retire(proc)
			<-proc.readerDone
			waiting = false
		}
	}
	if err := proc.cmd.Wait(); err != nil {
		slog.Log(ctx, gkill_log.Debug, "plugin exited with error", "plugin_name", fmt.Sprintf("%q", p.manifest.Name), "error", fmt.Sprintf("%q", err))
	}

	// 以後このプロセスは使わない。リーダーが残らないよう必ず解放する。
	p.retire(proc)
	slog.Log(ctx, gkill_log.Info, "plugin closed", "plugin_name", fmt.Sprintf("%q", p.manifest.Name))
	return nil
}

func (p *pluginRepositoryImpl) UnWrap() ([]Repository, error) {
	return []Repository{p}, nil
}

// PluginExecutablePath はプラグインの実行ファイルのパスを返す。Windows では .exe を付ける。
// 常駐起動（ensureStarted）と単独起動（main/common の generate_plugin_cache）が同じ規則で
// 解決するためにここに置く。CLI 側でインラインに再実装すると Windows でだけ気づかないうちに結果がずれる。
func PluginExecutablePath(pluginDir string, executable string) string {
	return pluginExecutablePathFor(runtime.GOOS, pluginDir, executable)
}

// pluginExecutablePathFor は PluginExecutablePath の本体。OS 名を引数に取るのは、
// Windows の .exe 規則と Linux の無拡張子規則を、どちらの開発機でもテストで確かめるため。
func pluginExecutablePathFor(goos string, pluginDir string, executable string) string {
	if goos == "windows" {
		executable += ".exe"
	}
	return filepath.Join(pluginDir, executable)
}

// --- PluginRepository 追加メソッド ---

func (p *pluginRepositoryImpl) GetManifest() gkill_plugin.PluginManifest {
	return p.manifest
}

func (p *pluginRepositoryImpl) GetPluginDir() string {
	return p.pluginDir
}

func (p *pluginRepositoryImpl) GetContent(ctx context.Context, kyouID string) (PluginContent, error) {
	req := gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "get_content_html",
		KyouID:  kyouID,
	}
	resp, err := p.callCommand(ctx, req)
	if err != nil {
		return PluginContent{}, err
	}
	return PluginContent{HTML: resp.HTML, Attachments: resp.Attachments}, nil
}

// GetAttachmentChunk の仕様は PluginRepository.GetAttachmentChunk を参照。
func (p *pluginRepositoryImpl) GetAttachmentChunk(ctx context.Context, kyouID string, key string, offset int64) (*gkill_plugin.PluginAttachmentChunk, error) {
	resp, err := p.callCommand(ctx, gkill_plugin.PluginRequest{
		ID:              uuid.New().String(),
		Command:         "get_attachment",
		KyouID:          kyouID,
		AttachmentQuery: &gkill_plugin.PluginAttachmentQuery{Key: key, Offset: offset, Limit: PluginAttachmentChunkBytes},
	})
	if err != nil {
		return nil, err
	}
	if resp.Attachment == nil {
		return nil, fmt.Errorf("plugin %s: %w", p.manifest.Name, ErrPluginAttachmentNotFound)
	}
	return resp.Attachment, nil
}

func (p *pluginRepositoryImpl) GetConfigHTML(ctx context.Context) (string, error) {
	req := gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "get_config_html",
	}
	resp, err := p.callCommand(ctx, req)
	if err != nil {
		return "", err
	}
	return resp.HTML, nil
}

func (p *pluginRepositoryImpl) PostConfig(ctx context.Context, formData map[string]string) error {
	req := gkill_plugin.PluginRequest{
		ID:       uuid.New().String(),
		Command:  "post_config",
		FormData: formData,
	}
	_, err := p.callCommand(ctx, req)
	return err
}

func (p *pluginRepositoryImpl) IsAlive(ctx context.Context) bool {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req := gkill_plugin.PluginRequest{
		ID:      uuid.New().String(),
		Command: "ping",
	}
	resp, err := p.callCommand(pingCtx, req)
	return err == nil && resp.Pong
}

// LastStderr の仕様は PluginRepository.LastStderr を参照。
func (p *pluginRepositoryImpl) LastStderr() string {
	return p.stderrRing.Tail()
}

// ProcessRunning の仕様は PluginRepository.ProcessRunning を参照。
func (p *pluginRepositoryImpl) ProcessRunning() bool {
	return p.running.Load()
}

// --- 変換ヘルパー ---

// warnPluginRepNameMismatchOnce は manifest の rep_name と申告された rep_name が
// 食い違ったときに、組み合わせごとに1回だけ警告します。
// 記録1件ごとに出すと実データで数十万行になるので、必ず一度きりにすること。
var warnedPluginRepNameMismatches sync.Map

func warnPluginRepNameMismatchOnce(manifestRepName string, actualRepName string) {
	key := manifestRepName + " -> " + actualRepName
	if _, loaded := warnedPluginRepNameMismatches.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	slog.Log(context.Background(), gkill_log.Warn, "plugin rep_name mismatch", "manifest_rep_name", fmt.Sprintf("%q", manifestRepName), "actual_rep_name", fmt.Sprintf("%q", actualRepName))
}

// convertPluginKyouToKyou はPluginKyouをgkill本体のKyouに変換する。
//
// Kyouはメタ情報しか持たないので、Tags / Texts / Typed / Notifications は
// ここでは渡されない。それらは pluginTypedIndex が別途 reps.Tag などに組み立て、
// 型別リポジトリのアダプタ経由で配る（manifest.jsonのprovidesに書いた種別だけ）。
//
// ImageSource だけは Kyou に入れる欄が無いが、画像かどうかは IsImage で表現できる。
// 空でなければ画像として扱い、一覧の画像表示から漏れないようにする。
//
// **RepName が空なら manifest の rep_name で埋める。**
// プロトコルは manifest.json の rep_name と一致させる取り決め(plugin_protocol.go)だが、
// 申告をそのままコピーしているだけなので空で返ってくることがある。
// rep名での絞り込みは Kyou.RepName で行う(find_filter.go の findKyous)ので、
// ここが空だと**そのプラグインの記録がGUIの通常検索から丸ごと消える**
// (GUIは常に reps を送る)。エラーも警告も出ないので気付けない。
//
// 空でない不一致は**上書きしない**。Kyou.rep_name はAPI応答にも出ていて、
// クライアントのコンテキストメニューや get_kyou_histories_by_rep_name が乗っているため。
// 代わりに組み合わせごとに1回だけ警告する。
// get_rep_name で申告済みの名前（rep_names）は不一致ではないので警告しない
// （convertPluginKyouToKyouWith）。
func convertPluginKyouToKyou(pk gkill_plugin.PluginKyou, manifestRepName string) Kyou {
	return convertPluginKyouToKyouWith(pk, manifestRepName, nil)
}

// convertPluginKyouToKyouWith は convertPluginKyouToKyou に、申告済み rep 名の判定を加えたもの。
// isDeclared が nil なら manifest の rep_name だけを正しい名前とみなす。
func convertPluginKyouToKyouWith(pk gkill_plugin.PluginKyou, manifestRepName string, isDeclared func(string) bool) Kyou {
	repName := pk.RepName
	if repName == "" {
		repName = manifestRepName
	} else if repName != manifestRepName && (isDeclared == nil || !isDeclared(repName)) {
		warnPluginRepNameMismatchOnce(manifestRepName, repName)
	}
	return Kyou{
		IsDeleted:    pk.IsDeleted,
		ID:           pk.ID,
		RepName:      repName,
		RelatedTime:  pk.RelatedTime,
		DataType:     pk.DataType,
		CreateTime:   pk.CreateTime,
		CreateApp:    pk.CreateApp,
		CreateDevice: pk.CreateDevice,
		CreateUser:   pk.CreateUser,
		UpdateTime:   pk.UpdateTime,
		UpdateApp:    pk.UpdateApp,
		UpdateDevice: pk.UpdateDevice,
		UpdateUser:   pk.UpdateUser,
		IsImage:      pk.ImageSource != "",
	}
}

// findQueryToPluginQuery はFindQueryをPluginQueryに変換する。
func findQueryToPluginQuery(q *find.FindQuery) *gkill_plugin.PluginQuery {
	if q == nil {
		return &gkill_plugin.PluginQuery{}
	}
	pq := &gkill_plugin.PluginQuery{
		// FindQuery から IsDeleted は削除済み (Kyou 検索で一度も実装されなかった)。
		// プロトコルのフィールドはサードパーティ製プラグインが見る公開 API なので残し、
		// gkill 本体からは常に false を渡す。
		IsDeleted:      false,
		OnlyLatestData: q.OnlyLatestData,
	}
	if q.HasWordFilter() {
		pq.Words = q.Words
		pq.NotWords = q.NotWords
		pq.WordsAnd = q.WordsAnd
	}
	if q.Tags != nil {
		pq.Tags = q.Tags
		pq.NotTags = q.HideTags
		pq.TagsAnd = q.TagsAnd
	}
	if q.HasCalendarFilter() {
		pq.CalendarStartTime = q.CalendarStartTime
		pq.CalendarEndTime = q.CalendarEndTime
	}
	// json:"-" の内部用の欄なので FindQuery の JSON には出ない。明示的に渡す。
	pq.WordsSkipIDMatch = q.WordsSkipIDMatch

	// 検索条件の全体も渡す（ADR-0318）。浅いコピーにして、呼び出し元の FindQuery は書き換えない。
	// UpdateCache はプラグインに意味が無いので除く。
	findQuery := *q
	findQuery.UpdateCache = false
	// 意味検索と並べ替えは検索の最後に gkill が行う。プラグインに渡すと、未対応の条件として0件にされかねない
	findQuery.ClearResultOptions()
	// 組み合わせ（And / Or）も gkill が行い、プラグインには条件を1つずつ渡す
	findQuery.And, findQuery.Or = nil, nil
	pq.FindQuery = &findQuery
	return pq
}

// pluginDataTypeTimeIsEnd は TimeIs の終了の Kyou の data_type。
const pluginDataTypeTimeIsEnd = "timeis_end"

// pluginKyouMatchesQuery はgkill側での追加フィルタリング（プラグイン側フィルタの補完）。
// 1件だけ判定するとき用。一覧を絞るときは newPluginKyouMatcher で判定を1回だけ準備する。
func pluginKyouMatchesQuery(kyou Kyou, q *find.FindQuery) bool {
	return newPluginKyouMatcher(q)(kyou)
}

// newPluginKyouMatcher は pluginKyouMatchesQuery の判定を、検索条件1つにつき1回だけ準備して返す。
// IDs の集合を Kyou 1件ごとに作り直さない（付随テキストの引き直しは IDs を4000件ずつ送るので、
// 以前は返った Kyou の件数 × 4000 件ぶんのマップを作っていた）。
func newPluginKyouMatcher(q *find.FindQuery) func(Kyou) bool {
	if q == nil {
		return func(Kyou) bool { return true }
	}
	// IDフィルタ:
	// IDs は FindQuery ごとプラグインへ渡す（ADR-0318）が、従わないプラグインもある
	// （古い SDK で作ったもの・全件を返す作りのもの）。gkill側でも必ず絞り、
	// textMatchFindByIDQueryでプラグイン全件が混入するのを防ぐ。
	// nil は「指定なし」、非 nil の空は「0件」。make は空でも非 nil を返すので、[] は全件除外される。
	var idSet map[string]struct{}
	if q.IDs != nil {
		idSet = make(map[string]struct{}, len(q.IDs))
		for _, id := range q.IDs {
			idSet[id] = struct{}{}
		}
	}
	return func(kyou Kyou) bool {
		if q.CalendarStartTime != nil && kyou.RelatedTime.Before(*q.CalendarStartTime) {
			return false
		}
		if q.CalendarEndTime != nil && kyou.RelatedTime.After(*q.CalendarEndTime) {
			return false
		}
		// TimeIs の終了の Kyou は、native と同じく IncludeEndTimeIs のときだけ返す
		// （time_is_repository_sqlite3_impl.go の sqlWhereFilterEndTimeIs）。
		// プラグイン本体の経路と型別アダプタの経路（索引は終了の行も持つ）の両方がここを通る。
		if !q.IncludeEndTimeIs && kyou.DataType == pluginDataTypeTimeIsEnd {
			return false
		}
		if idSet != nil {
			if _, inSet := idSet[kyou.ID]; !inSet {
				return false
			}
		}
		return true
	}
}
