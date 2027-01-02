package dao

// rep を閉じるとき（CloseUserRepositories）と、構築に失敗したとき（GetRepositories の後始末）に、
// 構築中に登録したファイル監視が登録したとおりに外れることの確認。
//
// 外し漏れると、監視は閉じた（または閉じ損ねた）古い GkillRepositories のキャッシュ更新を指したまま残る。
// 監視の登録は「同じファイル・同じ利用者」で重複を無視するので、次に組み直した rep の登録は
// エラーも出ずに無視され、**組み直した後の rep はファイルの変更でキャッシュが更新されなくなる**（警告も出ない）。
//
// 以前の CloseUserRepositories は Reps を UnWrap して leaf ごとに GetPath(ctx, "") を呼び直して外していたが、
// キャッシュONの MiReKyou は UnWrap が集約を包むキャッシュrep自身を返し（ADR-0210 の例外）、その
// GetPath("") は ID 検索になって必ず失敗した。エラーで戻るのはマップから外した後・Close の前だったので、
// rep は開いたまま・監視も付いたまま残っていた。ハンドラ層の症状の確認は
// api/gkill_server_api/close_user_repositories_test.go。

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps/rep_cache_updater"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

// recordingFileRepWatcher は監視の付け外しを数えるだけの FileRepCacheUpdater。
// 本物と同じく、キーはパスを正規化したものにする（登録と解除で区切り文字が違っても同じ監視）。
type recordingFileRepWatcher struct {
	mu            sync.Mutex
	active        map[string]int
	registered    int
	strayRemovals []string // 付いていない監視を外そうとした記録
}

func newRecordingFileRepWatcher() *recordingFileRepWatcher {
	return &recordingFileRepWatcher{active: map[string]int{}}
}

func (r *recordingFileRepWatcher) key(filename string, userID string) string {
	return filepath.ToSlash(filepath.Clean(filename)) + "|" + userID
}

func (r *recordingFileRepWatcher) RegisterWatchFileRep(_ rep_cache_updater.CacheUpdatable, filename string, _ []string, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active[r.key(filename, userID)]++
	r.registered++
	return nil
}

func (r *recordingFileRepWatcher) RemoveWatchFileRep(filename string, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.key(filename, userID)
	if r.active[key] == 0 {
		r.strayRemovals = append(r.strayRemovals, key)
		return nil
	}
	r.active[key]--
	if r.active[key] == 0 {
		delete(r.active, key)
	}
	return nil
}

func (r *recordingFileRepWatcher) KickAllPendingUpdates() {}

func (r *recordingFileRepWatcher) Close() error { return nil }

// snapshot は付いている監視のキー（重複込みで数える）を返す。
func (r *recordingFileRepWatcher) snapshot() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.active)
}

func (r *recordingFileRepWatcher) counts() (registered int, stray []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.registered, slices.Clone(r.strayRemovals)
}

// setupWatchTargetRepsTest は全 rep を監視対象にした rep 定義一式（MiReKyou 込み）で
// GkillDAOManager を作り、ファイル監視を記録用に差し替える。
// brokenWriteDirectory が true なら書き込み先の directory rep の索引DBを破損させる（構築が失敗する）。
func setupWatchTargetRepsTest(t *testing.T, cacheInMemory bool, brokenWriteDirectory bool) (*GkillDAOManager, *recordingFileRepWatcher, string, string, string) {
	t.Helper()

	tmpDir := setupGitRepGlobTestOptions(t)
	// setupGitRepGlobTestOptions は切っておくので、ここで上書きする（元の値はそちらの Cleanup が戻す）。
	// CacheMiReKyouReps などはこの変数を指しているので、全種別のキャッシュが一緒に切り替わる。
	gkill_options.IsCacheInMemory = cacheInMemory
	ctx := context.Background()

	manager, err := NewGkillDAOManager()
	if err != nil {
		t.Fatalf("NewGkillDAOManager failed: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	// 本物の監視は何も登録していないうちに閉じてから差し替える
	if err := manager.fileRepWatchCacheUpdater.Close(); err != nil {
		t.Fatalf("close file rep watch cache updater: %v", err)
	}
	watcher := newRecordingFileRepWatcher()
	manager.fileRepWatchCacheUpdater = watcher

	userID := "testuser"
	device := "test_device"
	dataDir := filepath.Join(tmpDir, "datas", userID)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	repositoriesDefine := writeRepositoriesForTest(t, userID, device, dataDir)
	miReKyouFile := filepath.Join(dataDir, "MiReKyou.db")
	repositoriesDefine = append(repositoriesDefine, &user_config.Repository{
		ID:         "test_mirekyou",
		UserID:     userID,
		Device:     device,
		Type:       "mirekyou",
		File:       filepath.ToSlash(miReKyouFile),
		UseToWrite: true,
		IsEnable:   true,
	})
	for _, rep := range repositoriesDefine {
		rep.IsWatchTargetForUpdateRep = true
		// rep 定義のファイルは実在しないと読み込まれない（expandRepFilePattern が飛ばす）。
		// 空のファイルは SQLite が空のDBとして開く。directory / gpslog はディレクトリを作ってある
		if rep.Type == "directory" || rep.Type == "gpslog" {
			continue
		}
		if err := os.WriteFile(filepath.FromSlash(rep.File), nil, 0o600); err != nil {
			t.Fatalf("WriteFile %s failed: %v", rep.File, err)
		}
	}
	if brokenWriteDirectory {
		// writeRepositoriesForTest が作る書き込み先の directory rep(dataDir/Files)を破損させる。
		// directory rep は定義の後ろのほうなので、それより前の rep は監視を登録してから失敗する。
		writeCorruptSQLiteFile(t, filepath.Join(dataDir, "Files", ".gkill", "gkill_id.db"))
	}
	if _, err := manager.ConfigDAOs.RepositoryDAO.AddRepositories(ctx, repositoriesDefine); err != nil {
		t.Fatalf("AddRepositories failed: %v", err)
	}
	return manager, watcher, userID, device, miReKyouFile
}

func TestCloseUserRepositoriesRemovesRegisteredWatches(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			manager, watcher, userID, device, miReKyouFile := setupWatchTargetRepsTest(t, cacheInMemory, false)

			first, err := manager.GetRepositories(userID, device)
			if err != nil {
				t.Fatalf("GetRepositories failed: %v", err)
			}
			watchedByFirst := watcher.snapshot()
			if len(watchedByFirst) == 0 {
				t.Fatal("監視が1つも登録されていない（テストの前提が崩れている）")
			}
			if _, ok := watchedByFirst[watcher.key(miReKyouFile, userID)]; !ok {
				t.Fatalf("MiReKyou のファイルが監視されていない: %v", slices.Sorted(maps.Keys(watchedByFirst)))
			}

			closed, err := manager.CloseUserRepositories(userID, device)
			if err != nil {
				t.Fatalf("CloseUserRepositories failed: %v", err)
			}
			if !closed {
				t.Fatal("開いている rep があるのに閉じたと返らなかった")
			}
			if left := watcher.snapshot(); len(left) != 0 {
				t.Fatalf("閉じた後も監視が残っている: %v", left)
			}

			// 組み直すと、別の GkillRepositories が同じ監視を登録し直す
			second, err := manager.GetRepositories(userID, device)
			if err != nil {
				t.Fatalf("GetRepositories (2回目) failed: %v", err)
			}
			if second == first {
				t.Fatal("閉じた GkillRepositories がそのまま返った")
			}
			if got := watcher.snapshot(); !maps.Equal(got, watchedByFirst) {
				t.Fatalf("組み直した後の監視が1回目と違う\n got = %v\nwant = %v", got, watchedByFirst)
			}

			if _, err := manager.CloseUserRepositories(userID, device); err != nil {
				t.Fatalf("CloseUserRepositories (2回目) failed: %v", err)
			}
			if left := watcher.snapshot(); len(left) != 0 {
				t.Fatalf("2回目に閉じた後も監視が残っている: %v", left)
			}
			if _, stray := watcher.counts(); len(stray) != 0 {
				t.Errorf("付いていない監視を外そうとした: %v", stray)
			}

			// 開いていないものを閉じても何もしない
			closed, err = manager.CloseUserRepositories(userID, device)
			if err != nil || closed {
				t.Errorf("開いていない rep を閉じた結果 = (%v, %v), want (false, nil)", closed, err)
			}
		})
	}
}

// 並列処理の枠が1つも空いていなくても、DB を閉じ終えること。
//
// キャッシュ rep の Close は共有のロックを取ったまま下の rep を閉じるので、そこで枠を待つと、枠を持ってそのロックを待つ検索と
// 互いに待ち合う。枠の待ち時間の上限（30秒）まで、全部の利用者の検索が止まっていた（ADR-0206）。
func TestCloseUserRepositoriesDoesNotWaitForPoolSlot(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			manager, _, userID, device, _ := setupWatchTargetRepsTest(t, cacheInMemory, false)
			if _, err := manager.GetRepositories(userID, device); err != nil {
				t.Fatalf("GetRepositories failed: %v", err)
			}
			releaseAll := fillThreadPool(t)
			closed := make(chan error, 1)
			go func() {
				_, err := manager.CloseUserRepositories(userID, device)
				closed <- err
			}()
			select {
			case err := <-closed:
				releaseAll()
				if err != nil {
					t.Errorf("CloseUserRepositories failed: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("閉じるときに並列処理の枠を待っている")
				releaseAll()
				<-closed
			}
		})
	}
}

// fillThreadPool は並列処理の枠を全部使い、全部返す関数を返す。
func fillThreadPool(t *testing.T) func() {
	t.Helper()
	releases := []func(){}
	for {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		release, err := threads.Acquire(ctx)
		cancel()
		if err != nil {
			break
		}
		releases = append(releases, release)
	}
	if len(releases) == 0 {
		t.Fatal("並列処理の枠を1つも取れない")
	}
	releaseAll := sync.OnceFunc(func() {
		for _, release := range releases {
			release()
		}
	})
	t.Cleanup(releaseAll)
	return releaseAll
}

func TestGetRepositoriesFailureRemovesRegisteredWatches(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			manager, watcher, userID, device, _ := setupWatchTargetRepsTest(t, cacheInMemory, true)

			if _, err := manager.GetRepositories(userID, device); err == nil {
				t.Fatal("書き込み先の rep が破損しているのに GetRepositories が成功した")
			}
			registered, stray := watcher.counts()
			if registered == 0 {
				t.Fatal("失敗する前に監視が1つも登録されていない（テストの前提が崩れている）")
			}
			if left := watcher.snapshot(); len(left) != 0 {
				t.Errorf("構築に失敗した後も監視が残っている: %v", left)
			}
			if len(stray) != 0 {
				t.Errorf("付いていない監視を外そうとした: %v", stray)
			}
		})
	}
}
