package dao

// 閉じ始めた GkillDAOManager が、利用者の DB を開き直さず、組み立ての途中のものの後始末を待つことの確認。
//
// サーバ設定の「適用」は Close が終わってから要求を止めるので、閉じている途中にも要求が届く。
// そこで DB を組み立て直すと、誰にも閉じられずに開いたまま残る（Windows では元のファイルを差し替えられない）。
// 一緒に始まる通知の定期更新は、nil になった設定 DAO を参照して、サーバごと異常終了する。
// 途中のものを待たずに閉じると、その後始末が、起動し直したサーバの使っているメモリ上の表を消す。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps/rep_cache_updater"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
)

// closingFileRepWatcher は、DB を組み立てている途中、closeAt 件目の監視の登録で onClose を呼ぶ。
// 後始末（監視を外すとき）では onRemove を呼ぶ。
type closingFileRepWatcher struct {
	*recordingFileRepWatcher
	closeAt  int
	onClose  func()
	onRemove func()
}

func (w *closingFileRepWatcher) RemoveWatchFileRep(filename string, userID string) error {
	w.onRemove()
	return w.recordingFileRepWatcher.RemoveWatchFileRep(filename, userID)
}

func (w *closingFileRepWatcher) RegisterWatchFileRep(cacheUpdater rep_cache_updater.CacheUpdatable, filename string, ignoreFileNamePrefixes []string, userID string) error {
	if registered, _ := w.counts(); registered+1 == w.closeAt {
		w.onClose()
	}
	return w.recordingFileRepWatcher.RegisterWatchFileRep(cacheUpdater, filename, ignoreFileNamePrefixes, userID)
}

// assertStillClosing は、Close がまだ待っていることを確かめる。
func assertStillClosing(t *testing.T, closed chan error) {
	t.Helper()
	select {
	case err := <-closed:
		t.Error("途中のものを待たずに、閉じ終えている")
		closed <- err
	case <-time.After(200 * time.Millisecond):
	}
}

func TestGetRepositoriesAfterCloseIsRejected(t *testing.T) {
	manager, watcher, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	if _, err := manager.GetRepositories(userID, device); err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	registered, _ := watcher.counts()

	if _, err := manager.GetRepositories(userID, device); !errors.Is(err, ErrGkillDAOManagerClosed) {
		t.Errorf("閉じた後の GetRepositories のエラー = %v, want ErrGkillDAOManagerClosed", err)
	}
	if _, err := manager.GetNotificator(userID, device); !errors.Is(err, ErrGkillDAOManagerClosed) {
		t.Errorf("閉じた後の GetNotificator のエラー = %v, want ErrGkillDAOManagerClosed", err)
	}
	if again, _ := watcher.counts(); again != registered {
		t.Errorf("閉じた後に DB を組み立て直している（監視の登録 %d 件 → %d 件）", registered, again)
	}
}

// 閉じ始めてから閉じ終えるまで、DB はまだ登録されている。そのあいだに届いた要求でも、通知の定期更新を始めない。
func TestGetNotificatorWhileClosingIsRejected(t *testing.T) {
	manager, _, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	if _, err := manager.GetRepositories(userID, device); err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	notificators := manager.gkillNotificators
	manager.gkillNotificators = nil
	manager.stopBuilding(t.Context())

	if _, err := manager.GetNotificator(userID, device); !errors.Is(err, ErrGkillDAOManagerClosed) {
		t.Errorf("閉じ始めた後の GetNotificator のエラー = %v, want ErrGkillDAOManagerClosed", err)
	}
	manager.gkillNotificators = notificators // 残りの後始末（Cleanup の Close）で閉じる
}

func TestCloseWaitsForRepositoriesBeingBuilt(t *testing.T) {
	manager, watcher, userID, device, _ := setupWatchTargetRepsTest(t, false, false)
	if _, err := manager.GetRepositories(userID, device); err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	allWatches, _ := watcher.counts()

	for _, cacheInMemory := range []bool{false, true} {
		// 最初の監視の登録で閉じると、残りの rep を開かない。最後の登録で閉じると、キャッシュの構築が止まる
		for _, closeAt := range []int{1, allWatches} {
			t.Run(fmt.Sprintf("cacheInMemory=%v/closeAt=%d", cacheInMemory, closeAt), func(t *testing.T) {
				manager, watcher, userID, device, miReKyouFile := setupWatchTargetRepsTest(t, cacheInMemory, false)
				closed := make(chan error, 1)
				manager.fileRepWatchCacheUpdater = &closingFileRepWatcher{
					recordingFileRepWatcher: watcher,
					closeAt:                 closeAt,
					onClose: func() {
						go func() { closed <- manager.Close() }()
						<-manager.buildCtx.Done()
						assertStillClosing(t, closed)
					},
					onRemove: sync.OnceFunc(func() { assertStillClosing(t, closed) }),
				}

				_, err := manager.GetRepositories(userID, device)
				if !errors.Is(err, ErrGkillDAOManagerClosed) {
					t.Fatalf("組み立てている途中で閉じた GetRepositories のエラー = %v, want ErrGkillDAOManagerClosed", err)
				}
				if closeAt == allWatches && !errors.Is(err, context.Canceled) {
					t.Errorf("キャッシュの構築を最後まで続けている: %v", err)
				}
				if registered, _ := watcher.counts(); registered != closeAt {
					t.Errorf("中止を伝えた後も rep を開いている（監視の登録 %d 件, want %d 件）", registered, closeAt)
				}
				if err := <-closed; err != nil {
					t.Errorf("Close failed: %v", err)
				}
				if left := watcher.snapshot(); len(left) != 0 {
					t.Errorf("監視が残っている: %v", left)
				}
				if _, _, isLoaded := manager.lookupRepositories(userID, device); isLoaded {
					t.Error("閉じた後に DB が登録されている")
				}
				// 開いたままの DB は、Windows では名前を変えられない
				for _, filename := range []string{miReKyouFile, filepath.Join(filepath.Dir(miReKyouFile), "Files", ".gkill", "gkill_id.db")} {
					if err := os.Rename(filename, filename+".moved"); err != nil && !errors.Is(err, os.ErrNotExist) {
						t.Errorf("DB が開いたまま残っている: %v", err)
					}
				}
			})
		}
	}
}

// ログアウトや再読込で閉じている途中の DB も、閉じ終えるまで待つ。
func TestCloseWaitsForUserRepositoriesBeingClosed(t *testing.T) {
	manager, watcher, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	if _, err := manager.GetRepositories(userID, device); err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	closed := make(chan error, 1)
	manager.fileRepWatchCacheUpdater = &closingFileRepWatcher{recordingFileRepWatcher: watcher, onRemove: sync.OnceFunc(func() {
		go func() { closed <- manager.Close() }()
		<-manager.buildCtx.Done()
		assertStillClosing(t, closed)
	})}

	if isClosed, err := manager.CloseUserRepositories(userID, device); !isClosed || err != nil {
		t.Errorf("CloseUserRepositories = %v, %v, want true, nil", isClosed, err)
	}
	if err := <-closed; err != nil {
		t.Errorf("Close failed: %v", err)
	}
}

// 閉じ終えるまで、同じ利用者の DB を組み立て直さない。メモリ上のキャッシュ DB は利用者ごとに1つなので、
// 先に組み立てると、閉じる側が新しい側の表を消し、検索がエラーになる。
func TestGetRepositoriesWaitsForUserRepositoriesBeingClosed(t *testing.T) {
	manager, watcher, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	first, err := manager.GetRepositories(userID, device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	initializingMutex, _, _ := manager.lookupRepositories(userID, device)
	isChecked := false
	manager.fileRepWatchCacheUpdater = &closingFileRepWatcher{recordingFileRepWatcher: watcher, onClose: func() {}, onRemove: sync.OnceFunc(func() {
		isChecked = true
		if initializingMutex.TryLock() {
			initializingMutex.Unlock()
			t.Error("閉じている途中に、同じ利用者の DB を組み立て直せる")
		}
	})}

	if isClosed, err := manager.CloseUserRepositories(userID, device); !isClosed || err != nil {
		t.Errorf("CloseUserRepositories = %v, %v, want true, nil", isClosed, err)
	}
	if !isChecked {
		t.Fatal("閉じている途中を確かめていない（テストの前提が崩れている）")
	}
	second, err := manager.GetRepositories(userID, device)
	if err != nil || second == first {
		t.Fatalf("閉じた後に組み立て直せない: 同じもの = %v err = %v", second == first, err)
	}
	if _, err := second.ReKyouReps.GetKyou(t.Context(), "not_exist_id", nil); err != nil {
		t.Errorf("組み立て直した DB から読めない: %v", err)
	}
}

// DB を閉じたら通知も閉じ、次は、開き直した DB を使う通知を作ること。
func TestNotificatorUsesReopenedRepositories(t *testing.T) {
	manager, _, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	first, err := manager.GetNotificator(userID, device)
	if err != nil {
		t.Fatalf("GetNotificator failed: %v", err)
	}
	if _, err := manager.CloseUserRepositories(userID, device); err != nil {
		t.Fatalf("CloseUserRepositories failed: %v", err)
	}
	if first.notificationServiceCtx.Err() == nil {
		t.Error("DB を閉じた後も、前の通知の定期更新が動いている")
	}
	if _, isLoaded := manager.lookupNotificator(userID, device); isLoaded {
		t.Error("DB を閉じた後も、前の通知が登録されている")
	}

	repositories, err := manager.GetRepositories(userID, device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	second, isLoaded := manager.lookupNotificator(userID, device)
	if !isLoaded || second == first || second.gkillReps != repositories {
		t.Errorf("開き直した DB を使う通知になっていない: 登録 = %v 前と同じ = %v", isLoaded, second == first)
	}
}

// 通知を追加・更新した処理が、再読込で閉じられた後の通知を持っていても、開き直した側の通知で作り直して成功すること。
// 記録は保存済みなので、ここでエラーを返すと、利用者がもう一度足して二重になる。
func TestUpdateNotificationTargetsAfterNotificatorIsClosed(t *testing.T) {
	manager, _, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	if _, err := manager.ConfigDAOs.ServerConfigDAO.AddServerConfig(t.Context(), &server_config.ServerConfig{Device: device, EnableThisDevice: true, Address: ":0"}); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	closed, err := manager.GetNotificator(userID, device)
	if err != nil {
		t.Fatalf("GetNotificator failed: %v", err)
	}
	if _, err := manager.CloseUserRepositories(userID, device); err != nil {
		t.Fatalf("CloseUserRepositories failed: %v", err)
	}
	if err := manager.updateNotificationTargetsWith(t.Context(), closed, userID, device); err != nil {
		t.Errorf("閉じられた通知を作り直さずにエラーを返した: %v", err)
	}
	if reopened, isLoaded := manager.lookupNotificator(userID, device); !isLoaded || reopened == closed {
		t.Errorf("開き直した側の通知が登録されていない: 登録 = %v", isLoaded)
	}

	// サーバ全体を閉じた後は、作り直しを繰り返さずにエラーで終わる
	if err := manager.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := manager.UpdateNotificationTargets(t.Context(), userID, device); err == nil {
		t.Error("全体を閉じた後もエラーにならない")
	}
}

// 通知を作っている間に DB が閉じられたら、閉じた DB を使う通知を登録しないこと。
func TestNotificatorOfClosedRepositoriesIsNotStored(t *testing.T) {
	manager, _, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	repositories, err := manager.GetRepositories(userID, device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	late, err := NewGkillNotificator(t.Context(), manager, repositories)
	if err != nil {
		t.Fatalf("NewGkillNotificator failed: %v", err)
	}
	defer func() { _ = late.Close(context.Background()) }()

	if registered := manager.storeNotificator(userID, device, late); registered == nil || registered == late {
		t.Errorf("先に登録された通知が返らない: %p", registered)
	}
	if _, err := manager.CloseUserRepositories(userID, device); err != nil {
		t.Fatalf("CloseUserRepositories failed: %v", err)
	}
	if registered := manager.storeNotificator(userID, device, late); registered != nil {
		t.Error("閉じた DB を使う通知を登録した")
	}
}

// Close は配信を始めた通知を待たない。配信の続きは、閉じた DAO からエラーを受け取って終わる（nil を参照しない）。
func TestNotificationBeingDeliveredSurvivesClose(t *testing.T) {
	manager, _, userID, device, _ := setupWatchTargetRepsTest(t, true, false)
	repositories, err := manager.GetRepositories(userID, device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	waiting := newNotificator(canceledCtx, manager, repositories, &reps.Notification{ID: "notification-1", NotificationTime: time.Now().Add(time.Hour)})
	if err := manager.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	delivering := *waiting
	delivering.notification = &reps.Notification{ID: "notification-1", NotificationTime: time.Now().Add(-time.Hour)}
	delivering.waitAndNotify()
}
