package gkill_server_api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 「ローカルアクセスのみ許可」の値を覚えて使い回す仕組み（local_only_access_cache.go）のテスト。
//
// 覚えた値を使い続けると、「ローカルのみ」に変えたあとも外からの要求を通す危険がある。
// 変更の経路ごとに、変えた直後の要求が断られることを確かめる。

// localOnlyCountingServerConfigDAO は GetServerConfig の回数を数え、指定があればエラーを返す。
// 世代とファイル名は包む前の DAO のものをそのまま返すので、判定は覚えた値を使える。
type localOnlyCountingServerConfigDAO struct {
	server_config.ServerConfigDAO
	source dao.ServerConfigDBChangeSource
	gets   atomic.Int64
	getErr error
	// afterRead は、値を読み終えてから返すまでのあいだに1回だけ呼ぶ
	afterRead func()
}

func (d *localOnlyCountingServerConfigDAO) GetServerConfig(ctx context.Context, device string) (*server_config.ServerConfig, error) {
	d.gets.Add(1)
	if d.getErr != nil {
		return nil, d.getErr
	}
	serverConfig, err := d.ServerConfigDAO.GetServerConfig(ctx, device)
	if afterRead := d.afterRead; afterRead != nil {
		// 設定を変える側も GetServerConfig を呼ぶので、先に外す
		d.afterRead = nil
		afterRead()
	}
	return serverConfig, err
}
func (d *localOnlyCountingServerConfigDAO) ServerConfigWriteGeneration() uint64 {
	return d.source.ServerConfigWriteGeneration()
}
func (d *localOnlyCountingServerConfigDAO) ServerConfigDBFileName() string {
	return d.source.ServerConfigDBFileName()
}

// untrackedServerConfigDAO は世代を返さない（包んでいない DAO と同じ）。
type untrackedServerConfigDAO struct {
	server_config.ServerConfigDAO
	gets atomic.Int64
}

func (d *untrackedServerConfigDAO) GetServerConfig(ctx context.Context, device string) (*server_config.ServerConfig, error) {
	d.gets.Add(1)
	return d.ServerConfigDAO.GetServerConfig(ctx, device)
}

func setupLocalOnlyAccessCacheTest(t *testing.T) (*GkillServerAPI, *localOnlyCountingServerConfigDAO) {
	t.Helper()
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	t.Cleanup(cleanup)

	original := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO
	source, ok := original.(dao.ServerConfigDBChangeSource)
	if !ok {
		t.Fatalf("ConfigDAOs.ServerConfigDAO が世代を返す DAO で包まれていない: %T", original)
	}
	counting := &localOnlyCountingServerConfigDAO{ServerConfigDAO: original, source: source}
	gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO = counting
	t.Cleanup(func() { gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO = original })
	return gkillAPI, counting
}

// requestFromOutside は LAN の別の端末からの要求を判定にかけ、通ったかとステータスを返す。
func requestFromOutside(gkillAPI *GkillServerAPI) (bool, int) {
	r := httptest.NewRequest(http.MethodPost, "http://gkill.example.test/api/get_kyous", nil)
	r.RemoteAddr = "192.0.2.10:54321"
	w := httptest.NewRecorder()
	return gkillAPI.filterLocalOnly(w, r), w.Code
}

func mustAllowOutside(t *testing.T, gkillAPI *GkillServerAPI) {
	t.Helper()
	if ok, status := requestFromOutside(gkillAPI); !ok {
		t.Fatalf("外からの要求が断られた: status=%d", status)
	}
}

func mustDenyOutside(t *testing.T, gkillAPI *GkillServerAPI) {
	t.Helper()
	if ok, status := requestFromOutside(gkillAPI); ok || status != http.StatusForbidden {
		t.Fatalf("外からの要求を断っていない: ok=%v status=%d, want 403", ok, status)
	}
}

// setLocalOnlyAccessFromOtherProcessForTest は、同じファイルを別に開いた DAO から設定を変える
// （別のプロセスの代わり。このプロセスの世代は進まない）。
func setLocalOnlyAccessFromOtherProcessForTest(t *testing.T, gkillAPI *GkillServerAPI, isLocalOnly bool) {
	t.Helper()
	ctx := context.Background()
	otherDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(gkill_options.ConfigDir, "server_config.db"))
	if err != nil {
		t.Fatalf("NewServerConfigDAOSQLite3Impl: %v", err)
	}
	defer otherDAO.Close(ctx)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	serverConfig, err := otherDAO.GetServerConfig(ctx, device)
	if err != nil || serverConfig == nil {
		t.Fatalf("GetServerConfig: %v %v", serverConfig, err)
	}
	serverConfig.IsLocalOnlyAccess = isLocalOnly
	if ok, err := otherDAO.UpdateServerConfig(ctx, serverConfig); err != nil || !ok {
		t.Fatalf("UpdateServerConfig: ok=%v err=%v", ok, err)
	}
}

func TestLocalOnlyAccessCache_SecondRequestSkipsDB(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	mustDenyOutside(t, gkillAPI)
	mustDenyOutside(t, gkillAPI)
	mustDenyOutside(t, gkillAPI)
	if got := counting.gets.Load(); got != 1 {
		t.Fatalf("GetServerConfig の回数 = %d, want 1（2回目からは覚えた値を使う）", got)
	}
}

// 「外からも許可」を覚えたあとで「ローカルのみ」に変えたら、次の要求から断る。
func TestLocalOnlyAccessCache_RestrictionTakesEffectImmediately(t *testing.T) {
	changes := map[string]func(*testing.T, *GkillServerAPI, bool){
		"このプロセスからの変更": setLocalOnlyAccessForTest,
		"別のプロセスからの変更": setLocalOnlyAccessFromOtherProcessForTest,
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			gkillAPI, _ := setupLocalOnlyAccessCacheTest(t)
			mustDenyOutside(t, gkillAPI)
			change(t, gkillAPI, false)
			mustAllowOutside(t, gkillAPI)
			change(t, gkillAPI, true)
			mustDenyOutside(t, gkillAPI)
		})
	}
}

// 値を読んでいる途中で「ローカルのみ」に変わったら、読んだ古い値を次の要求で使わない。
// 世代とファイルの状態を読んだ後に取ると、古い値を新しい状態と組にして覚え、期限まで外からの要求を通す。
func TestLocalOnlyAccessCache_ChangeWhileReadingIsNotMissed(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	setLocalOnlyAccessForTest(t, gkillAPI, false)
	counting.afterRead = func() { setLocalOnlyAccessForTest(t, gkillAPI, true) }

	// この要求は、変わる前と後のどちらの値で判定してもよい
	requestFromOutside(gkillAPI)
	if counting.afterRead != nil {
		t.Fatal("読んでいる途中の変更が起きていない")
	}
	mustDenyOutside(t, gkillAPI)
}

// 更新時刻とサイズが変わらなくても、このプロセスからの変更は世代で見分ける（更新時刻の粒度が粗いファイルシステム）。
func TestLocalOnlyAccessCache_GenerationDetectsChangeWithoutFileStamp(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	setLocalOnlyAccessForTest(t, gkillAPI, false)
	mustAllowOutside(t, gkillAPI)

	filename := counting.ServerConfigDBFileName()
	before := statAuthDB(filename)
	setLocalOnlyAccessForTest(t, gkillAPI, true)
	if err := os.Chtimes(filename, before.modTime, before.modTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if after := statAuthDB(filename); !after.modTime.Equal(before.modTime) || after.size != before.size {
		t.Fatalf("ファイルの状態を元に戻せていない: before=%+v after=%+v", before, after)
	}
	mustDenyOutside(t, gkillAPI)
}

// 覚えてから localOnlyAccessCacheMaxAge を過ぎたら DB から読み直す。時計が戻ったときも読み直す。
func TestLocalOnlyAccessCache_ExpiresAfterMaxAge(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	gkillAPI.localOnlyAccess.now = func() time.Time { return now }

	mustDenyOutside(t, gkillAPI)
	now = now.Add(localOnlyAccessCacheMaxAge - time.Second)
	mustDenyOutside(t, gkillAPI)
	if got := counting.gets.Load(); got != 1 {
		t.Fatalf("期限の前に DB を読み直した: GetServerConfig の回数 = %d, want 1", got)
	}
	now = now.Add(time.Second)
	mustDenyOutside(t, gkillAPI)
	if got := counting.gets.Load(); got != 2 {
		t.Fatalf("期限を過ぎても DB を読み直していない: GetServerConfig の回数 = %d, want 2", got)
	}
	now = now.Add(-time.Hour)
	mustDenyOutside(t, gkillAPI)
	if got := counting.gets.Load(); got != 3 {
		t.Fatalf("時計が戻っても DB を読み直していない: GetServerConfig の回数 = %d, want 3", got)
	}
}

// 読めなかった結果は覚えない。読めないあいだは断り、読めるようになった次の要求から通す。
func TestLocalOnlyAccessCache_ErrorIsNotRemembered(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	setLocalOnlyAccessForTest(t, gkillAPI, false)

	counting.getErr = errors.New("test error")
	if ok, status := requestFromOutside(gkillAPI); ok || status != http.StatusInternalServerError {
		t.Fatalf("設定を読めないのに要求を通した: ok=%v status=%d, want 500", ok, status)
	}
	counting.getErr = nil
	mustAllowOutside(t, gkillAPI)
}

// 世代を返さない DAO（包んでいない DAO・テストの差し替え）では覚えない。
func TestLocalOnlyAccessCache_UntrackedDAOAlwaysReads(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	untracked := &untrackedServerConfigDAO{ServerConfigDAO: counting.ServerConfigDAO}
	gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO = untracked
	mustDenyOutside(t, gkillAPI)
	mustDenyOutside(t, gkillAPI)
	if got := untracked.gets.Load(); got != 2 {
		t.Fatalf("GetServerConfig の回数 = %d, want 2", got)
	}
}

// 要求と設定の変更が同時に来ても、変更が終わったあとの要求は新しい値で判定する（-race でも実行する）。
func TestLocalOnlyAccessCache_ConcurrentRequestsSeeLatestValue(t *testing.T) {
	gkillAPI, _ := setupLocalOnlyAccessCacheTest(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	defer func() {
		close(stop)
		wg.Wait()
	}()
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					requestFromOutside(gkillAPI)
				}
			}
		})
	}
	for i := range 6 {
		isLocalOnly := i%2 == 1
		setLocalOnlyAccessForTest(t, gkillAPI, isLocalOnly)
		if isLocalOnly {
			mustDenyOutside(t, gkillAPI)
		} else {
			mustAllowOutside(t, gkillAPI)
		}
	}
}

// 覚えた値を使う判定は、毎回 DB を読む判定より確保が少ないこと（数値はログに出す。ADR-0801）。
func TestLocalOnlyAccessCache_FewerAllocsThanReading(t *testing.T) {
	gkillAPI, counting := setupLocalOnlyAccessCacheTest(t)
	ctx := context.Background()
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	lookup := func() {
		if _, err := gkillAPI.lookupIsLocalOnlyAccess(ctx, device); err != nil {
			t.Fatalf("lookupIsLocalOnlyAccess: %v", err)
		}
	}
	lookup()
	cachedAllocs := testing.AllocsPerRun(50, lookup)

	gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO = &untrackedServerConfigDAO{ServerConfigDAO: counting.ServerConfigDAO}
	readingAllocs := testing.AllocsPerRun(50, lookup)

	t.Logf("判定1回あたりの確保: 覚えた値を使う %.0f 回 / 毎回 DB を読む %.0f 回", cachedAllocs, readingAllocs)
	if cachedAllocs >= readingAllocs {
		t.Fatalf("覚えた値を使っても確保が減っていない: %.0f >= %.0f", cachedAllocs, readingAllocs)
	}
}
