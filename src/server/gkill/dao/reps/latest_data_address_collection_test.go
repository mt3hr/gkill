package reps

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// addressCollectionFixture は、2つの GkillRepositories から読む元データです。
// 書き込みは元データへ行い、GkillRepositories ごとにキャッシュを持つので、集め方だけを変えて結果を比べられます。
type addressCollectionFixture struct {
	dir       string
	kmemoReps KmemoRepositories
	tagRep    TagRepository
	gitDirs   []string
	plugin    *stubAttachedTagRep
}

// stubAttachedTagRep は、プラグインのタグの rep の代わりです。中身が変わったかを答えられないので、毎回集められます。
type stubAttachedTagRep struct {
	TagRepository
	addrs        []gkill_cache.LatestDataRepositoryAddress
	collectCount int
	onCollect    func() // nil でなければ、集められたときに呼ぶ
}

func (s *stubAttachedTagRep) UpdateCache(context.Context) error          { return nil }
func (s *stubAttachedTagRep) Close(context.Context) error                { return nil }
func (s *stubAttachedTagRep) UnWrapTyped() ([]TagRepository, error)      { return []TagRepository{s}, nil }
func (s *stubAttachedTagRep) GetRepName(context.Context) (string, error) { return "StubPlugin", nil }
func (s *stubAttachedTagRep) GetLatestDataRepositoryAddress(context.Context, bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	s.collectCount++
	if s.onCollect != nil {
		s.onCollect()
	}
	return s.addrs, nil
}

// failingAddressDAO は、表への書き込みを決めた回数だけ失敗させ、全件読みと書き込みの回数を数えます。
type failingAddressDAO struct {
	countingLatestDataRepositoryAddressDAO
	failures int
}

func (d *failingAddressDAO) AddOrUpdateLatestDataRepositoryAddresses(ctx context.Context, addrs []gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	if d.failures > 0 {
		d.failures--
		return false, errors.New("テストで失敗させた書き込み")
	}
	return d.countingLatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddresses(ctx, addrs)
}

func newAddressCollectionFixture(t *testing.T) *addressCollectionFixture {
	t.Helper()
	fixture := &addressCollectionFixture{dir: t.TempDir(), plugin: &stubAttachedTagRep{}}
	fixture.kmemoReps, fixture.tagRep = fixture.openReps(t)

	for i := range 2 {
		// go-git が開いたファイルが Windows で残ると t.TempDir() の自動削除が失敗するので、自分で消す
		gitDir, err := os.MkdirTemp("", fmt.Sprintf("gkill_address_collection_%d_", i))
		if err != nil {
			t.Fatalf("os.MkdirTemp failed: %v", err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(gitDir) })
		if _, err := git.PlainInit(gitDir, false); err != nil {
			t.Fatalf("git.PlainInit failed: %v", err)
		}
		fixture.gitDirs = append(fixture.gitDirs, gitDir)
		fixture.commit(t, i, testTime())
	}
	return fixture
}

// openReps は元データの DB を開きます。取り込み済みかどうかは rep ごとに覚えるので、GkillRepositories ごとに開き直します。
func (f *addressCollectionFixture) openReps(t *testing.T) (KmemoRepositories, TagRepository) {
	t.Helper()
	ctx := context.Background()
	kmemoReps := KmemoRepositories{}
	for _, name := range []string{"Kmemo_a.db", "Kmemo_b.db"} {
		rep, err := NewKmemoRepositorySQLite3Impl(ctx, filepath.Join(f.dir, name), true)
		if err != nil {
			t.Fatalf("failed to create kmemo rep: %v", err)
		}
		t.Cleanup(func() { _ = rep.Close(context.Background()) })
		kmemoReps = append(kmemoReps, rep)
	}
	tagRep, err := NewTagRepositorySQLite3Impl(ctx, filepath.Join(f.dir, "Tag.db"), true)
	if err != nil {
		t.Fatalf("failed to create tag rep: %v", err)
	}
	t.Cleanup(func() { _ = tagRep.Close(context.Background()) })
	return kmemoReps, tagRep
}

func (f *addressCollectionFixture) commit(t *testing.T, index int, when time.Time) {
	t.Helper()
	gitRep, err := git.PlainOpen(f.gitDirs[index])
	if err != nil {
		t.Fatalf("git.PlainOpen failed: %v", err)
	}
	worktree, err := gitRep.Worktree()
	if err != nil {
		t.Fatalf("Worktree failed: %v", err)
	}
	signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: when}
	if _, err := worktree.Commit(fmt.Sprintf("commit %d %d", index, when.Unix()), &git.CommitOptions{AllowEmptyCommits: true, Author: signature, Committer: signature}); err != nil {
		t.Fatalf("worktree.Commit failed: %v", err)
	}
}

// newRepositories は、元データの上にキャッシュ rep を持つ GkillRepositories を作ります（起動し直した状態と同じです）。
func (f *addressCollectionFixture) newRepositories(t *testing.T, name string) (*GkillRepositories, *failingAddressDAO) {
	t.Helper()
	ctx := context.Background()
	userID := sanitizeTestUserID(t.Name()) + "_" + name
	repositories, err := NewGkillRepositories(userID)
	if err != nil {
		t.Fatalf("failed to create repositories: %v", err)
	}
	// 閉じないと、共有のメモリの DB に表が残り、-count で繰り返したときに前の回の行が見える
	t.Cleanup(func() { _ = repositories.Close(context.Background()) })
	repositories.ReKyouReps.GkillRepositories = repositories
	repositories.MiReKyouReps.GkillRepositories = repositories

	kmemoReps, tagRep := f.openReps(t)
	cachedKmemoRep, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, kmemoReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_KMEMO")
	if err != nil {
		t.Fatalf("failed to create cached kmemo rep: %v", err)
	}
	cachedTagRep, err := NewTagRepositoryCachedSQLite3Impl(ctx, TagRepositories{tagRep}, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_TAG")
	if err != nil {
		t.Fatalf("failed to create cached tag rep: %v", err)
	}
	gitReps := GitCommitLogRepositories{}
	for _, gitDir := range f.gitDirs {
		gitRep, err := NewGitRep(gitDir)
		if err != nil {
			t.Fatalf("NewGitRep failed: %v", err)
		}
		gitReps = append(gitReps, gitRep)
	}
	cachedGitRep, err := NewGitRepCachedSQLite3ImplPersistent(ctx, gitReps, filepath.Join(t.TempDir(), "git_cache.db"), userID+"_GIT", false)
	if err != nil {
		t.Fatalf("failed to create cached git rep: %v", err)
	}
	t.Cleanup(func() { _ = cachedGitRep.Close(context.Background()) })

	repositories.Reps = Repositories{cachedKmemoRep, cachedGitRep}
	repositories.TagReps = TagRepositories{cachedTagRep, f.plugin}
	dao := &failingAddressDAO{countingLatestDataRepositoryAddressDAO: countingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: repositories.LatestDataRepositoryAddressDAO}}
	repositories.LatestDataRepositoryAddressDAO = dao
	return repositories, dao
}

// forgetCollectedAddresses は、次の UpdateCache で全部の rep から集め直させます（以前の動作と同じです）。
func forgetCollectedAddresses(repositories *GkillRepositories) {
	repositories.syncState().latestDataAddressCollection = latestDataAddressCollection{}
}

type comparableLatestDataAddress struct {
	isDeleted      bool
	targetIDInData string
	repName        string
	dataUpdateTime int64
}

func comparableLatestDataAddresses(addrs map[string]gkill_cache.LatestDataRepositoryAddress) map[string]comparableLatestDataAddress {
	comparable := map[string]comparableLatestDataAddress{}
	for id, addr := range addrs {
		targetIDInData := ""
		if addr.TargetIDInData != nil {
			targetIDInData = *addr.TargetIDInData
		}
		comparable[id] = comparableLatestDataAddress{addr.IsDeleted, targetIDInData, addr.LatestDataRepositoryName, addr.DataUpdateTime.Unix()}
	}
	return comparable
}

func latestDataAddressesInTable(t *testing.T, repositories *GkillRepositories) map[string]comparableLatestDataAddress {
	t.Helper()
	addrs, err := repositories.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(context.Background())
	if err != nil {
		t.Fatalf("failed to read address table: %v", err)
	}
	return comparableLatestDataAddresses(addrs)
}

// assertLatestDataAddressVersion は、キャッシュ rep が中身を入れ直した回数を数えていることを確かめる。
// 数え忘れると、2回目からの UpdateCache でその型の最新版アドレスが集められず、新しい記録のアドレスが表に書かれない。
// 12の型は TestUpdateCacheKeepsRecordsAddedWhileRebuilding が、ファイル（idf）は下のテストが呼ぶ。
func assertLatestDataAddressVersion(t *testing.T, rep any, want uint64) {
	t.Helper()
	versioner, ok := rep.(latestDataAddressVersioner)
	if !ok {
		t.Fatalf("%T が latestDataAddressVersioner を実装していない", rep)
	}
	if got := versioner.latestDataAddressVersion(); got != want {
		t.Errorf("%T の入れ直しの回数 = %d, want %d", rep, got, want)
	}
}

// TestIDFKyouCachedCountsRebuilds は、ファイルのキャッシュ rep も入れ直しを数え、変わっていない回は数えないことを確かめる。
func TestIDFKyouCachedCountsRebuilds(t *testing.T) {
	ctx := context.Background()
	cached, err := NewIDFCachedRep(ctx, newTempIDFKyouRepo(t), openMemoryDB(t), &sync.RWMutex{}, "IDF_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached rep: %v", err)
	}
	for range 2 {
		if err := cached.UpdateCache(ctx); err != nil {
			t.Fatalf("UpdateCache failed: %v", err)
		}
		assertLatestDataAddressVersion(t, cached, 1)
	}
}

// TestUpdateCacheSkipsAddressCollectionWhenNothingChanged は、何も変わっていない2回目の UpdateCache で、
// 変わったかを答えられる rep からの収集・表の全件読み・統計の取り直しをしないことを確かめる。3回目も同じで、
// 記録を1件足した回は、その1件のアドレスだけを表へ書く（同じ rep の、変わっていない記録は書き直さない）。
func TestUpdateCacheSkipsAddressCollectionWhenNothingChanged(t *testing.T) {
	ctx := context.Background()
	fixture := newAddressCollectionFixture(t)
	if err := fixture.kmemoReps[0].AddKmemoInfo(ctx, makeKmemo("kmemo-1", "本文")); err != nil {
		t.Fatalf("failed to add kmemo: %v", err)
	}
	fixture.plugin.addrs = []gkill_cache.LatestDataRepositoryAddress{{TargetID: "plugin-tag", TargetIDInData: testPtr("kmemo-1"), LatestDataRepositoryName: "StubPlugin", DataUpdateTime: testTime().Add(500 * time.Millisecond)}}
	repositories, dao := fixture.newRepositories(t, "one")

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("1回目の UpdateCache failed: %v", err)
	}
	if got := latestDataAddressesInTable(t, repositories); len(got) != 4 {
		t.Fatalf("1回目に書かれたアドレス = %d 件 %+v, want 4（kmemo 1、git 2、プラグインのタグ 1）", len(got), got)
	}
	if countCacheStatistics(t, repositories) == 0 {
		t.Error("1回目の後に、キャッシュの DB の統計が無い")
	}
	// 消しておき、2回目からの更新で取り直していれば行が戻るので分かるようにする
	if _, err := repositories.CacheMemoryDB.Exec(`DELETE FROM sqlite_stat1`); err != nil {
		t.Fatalf("failed to delete statistics: %v", err)
	}

	dao.getAllCount, dao.addOrUpdateCount, fixture.plugin.collectCount = 0, 0, 0
	plan := repositories.planLatestDataAddressCollection(repositories.syncState().latestDataAddressCollection.collected)
	if len(plan.changed) != 0 || len(plan.untracked) != 1 {
		t.Errorf("何も変わっていないのに集める rep = 変わった %d・答えられない %d, want 0・1（プラグインだけ）", len(plan.changed), len(plan.untracked))
	}
	for i := range 3 {
		// 検索は、メモリのアドレスを表の値に置き換える。表は秒までしか持たないので、プラグインのタグの1秒未満の端数が消える
		if i > 0 {
			if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
				t.Fatalf("RefreshLatestDataRepositoryAddresses failed: %v", err)
			}
			dao.getAllCount = 0
		}
		if err := repositories.UpdateCache(ctx); err != nil {
			t.Fatalf("%d回目の UpdateCache failed: %v", i+2, err)
		}
		if dao.getAllCount != 0 || dao.addOrUpdateCount != 0 {
			t.Errorf("%d回目: 何も変わっていないのに、表の全件読み %d 回・書き込み %d 回, want 0・0", i+2, dao.getAllCount, dao.addOrUpdateCount)
		}
		if countCacheStatistics(t, repositories) != 0 {
			t.Errorf("%d回目: 何も変わっていないのに、統計を取り直した", i+2)
		}
		if fixture.plugin.collectCount != i+1 {
			t.Errorf("%d回目までにプラグインから集めた回数 = %d, want %d（変わったかを答えられないので毎回集める）", i+2, fixture.plugin.collectCount, i+1)
		}
	}

	if err := fixture.kmemoReps[0].AddKmemoInfo(ctx, makeKmemo("kmemo-2", "本文")); err != nil {
		t.Fatalf("failed to add kmemo: %v", err)
	}
	dao.addOrUpdateAddrSum = 0
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("1件足した後の UpdateCache failed: %v", err)
	}
	if dao.addOrUpdateAddrSum != 1 {
		t.Errorf("1件足した回に書いたアドレス = %d 件, want 1", dao.addOrUpdateAddrSum)
	}
}

// countCacheStatistics は、キャッシュの DB にある統計（ANALYZE の結果）の行数を返します。
func countCacheStatistics(t *testing.T, repositories *GkillRepositories) int {
	t.Helper()
	count := 0
	if err := repositories.CacheMemoryDB.QueryRow(`SELECT COUNT(*) FROM sqlite_stat1`).Scan(&count); err != nil {
		t.Fatalf("failed to read statistics: %v", err)
	}
	return count
}

// cancelAfterSaveAddressDAO は、アドレスを表へ書いた直後に、更新を中断させます。
type cancelAfterSaveAddressDAO struct {
	gkill_cache.LatestDataRepositoryAddressDAO
	cancel context.CancelFunc
}

func (d *cancelAfterSaveAddressDAO) AddOrUpdateLatestDataRepositoryAddresses(ctx context.Context, addrs []gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	defer d.cancel()
	return d.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddresses(ctx, addrs)
}

// TestUpdateCacheAnalyzesAgainAfterInterrupted は、統計の取り直しの前に更新が中断されたら、
// 次の回に何も変わっていなくても取り直すことを確かめる。取り直さないと、統計が無いままになり、検索の索引の選び方が悪くなる。
func TestUpdateCacheAnalyzesAgainAfterInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repositories, _ := newAddressCollectionFixture(t).newRepositories(t, "one")
	repositories.LatestDataRepositoryAddressDAO = &cancelAfterSaveAddressDAO{repositories.LatestDataRepositoryAddressDAO, cancel}
	if err := repositories.UpdateCache(ctx); err == nil {
		t.Fatal("中断したのに UpdateCache が失敗しない（テストの前提が成り立っていない）")
	}
	if err := repositories.UpdateCache(context.Background()); err != nil {
		t.Fatalf("2回目の UpdateCache failed: %v", err)
	}
	if countCacheStatistics(t, repositories) == 0 {
		t.Error("中断された統計の取り直しを、次の回にもしていない")
	}
}

// TestUpdateCacheCollectsRowsAddedWhileCollecting は、アドレスを集めている途中に、update_cache 付きの検索が
// 同じ rep のキャッシュを作り直したら、そのとき入った記録のアドレスを次の回に集めることを確かめる。
// 集め終えた数は集める前に読む。集めた後に読むと、間に入った記録も集め終えたことになる。
func TestUpdateCacheCollectsRowsAddedWhileCollecting(t *testing.T) {
	ctx := context.Background()
	fixture := newAddressCollectionFixture(t)
	repositories, _ := fixture.newRepositories(t, "one")
	// プラグインのタグは、キャッシュ rep より後に集められる
	fixture.plugin.onCollect = func() {
		fixture.plugin.onCollect = nil
		if err := fixture.kmemoReps[0].AddKmemoInfo(ctx, makeKmemo("kmemo-1", "本文")); err != nil {
			t.Errorf("failed to add kmemo: %v", err)
		}
		if err := repositories.Reps[0].UpdateCache(ctx); err != nil {
			t.Errorf("Reps[0].UpdateCache failed: %v", err)
		}
	}
	for i := range 2 {
		if err := repositories.UpdateCache(ctx); err != nil {
			t.Fatalf("%d回目の UpdateCache failed: %v", i+1, err)
		}
	}
	if _, exist := latestDataAddressesInTable(t, repositories)["kmemo-1"]; !exist {
		t.Error("集めている途中に取り込まれた記録のアドレスが、次の回にも書かれていない")
	}
}

// TestUpdateCacheCollectsTextsAndNotifications は、テキストと通知の rep からもアドレスを集めることを確かめる
// （記録とタグは上のテストが見ている）。
func TestUpdateCacheCollectsTextsAndNotifications(t *testing.T) {
	ctx := context.Background()
	repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
	if err != nil {
		t.Fatalf("failed to create repositories: %v", err)
	}
	textRep, notificationRep := newTempTextRepo(t), newTempNotificationRepo(t)
	if err := textRep.AddTextInfo(ctx, makeText("text-1", "target", "本文")); err != nil {
		t.Fatalf("failed to add text: %v", err)
	}
	if err := notificationRep.AddNotificationInfo(ctx, makeNotification("notification-1", "target", "通知")); err != nil {
		t.Fatalf("failed to add notification: %v", err)
	}
	repositories.TextReps, repositories.NotificationReps = TextRepositories{textRep}, NotificationRepositories{notificationRep}
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	got := latestDataAddressesInTable(t, repositories)
	for _, id := range []string{"text-1", "notification-1"} {
		if _, exist := got[id]; !exist {
			t.Errorf("%s のアドレスが表に無い", id)
		}
	}
}

// TestUpdateCacheKeepsAddressesSavedBeforeRestart は、最新版アドレスの表が先に埋まっている状態で GkillRepositories を開き、
// 最初の更新で新しいアドレスが見つかっても、前からある記録のアドレスを読めることを確かめる。
// 読めないと、どちらの設定でもリポストの参照先が「無い」ことになり、--cache_in_memory=false ではタグやテキストも検索に当たらない。
func TestUpdateCacheKeepsAddressesSavedBeforeRestart(t *testing.T) {
	for _, tt := range []struct {
		name            string
		isCacheInMemory bool
	}{
		{"表をファイルに置く設定で、止まっているあいだに記録が増えてから起動した", false},
		{"デフォルトの設定で、同じ利用者の GkillRepositories をもう1つ開いた", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			origIsCacheInMemory, origCacheDir := gkill_options.IsCacheInMemory, gkill_options.CacheDir
			gkill_options.IsCacheInMemory, gkill_options.CacheDir = tt.isCacheInMemory, t.TempDir()
			t.Cleanup(func() { gkill_options.IsCacheInMemory, gkill_options.CacheDir = origIsCacheInMemory, origCacheDir })

			filename := filepath.Join(t.TempDir(), "Kmemo.db")
			for _, addedID := range []string{"前からある記録", "後から増えた記録"} {
				kmemoRep, err := NewKmemoRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					t.Fatalf("failed to create kmemo rep: %v", err)
				}
				if err := kmemoRep.AddKmemoInfo(ctx, makeKmemo(addedID, "本文")); err != nil {
					t.Fatalf("AddKmemoInfo: %v", err)
				}
				repositories, err := NewGkillRepositories("testuser_restart")
				if err != nil {
					t.Fatalf("failed to create repositories: %v", err)
				}
				t.Cleanup(func() { _ = repositories.Close(context.Background()) })
				repositories.KmemoReps = KmemoRepositories{kmemoRep}
				repositories.Reps = Repositories{kmemoRep}
				if err := repositories.UpdateCache(ctx); err != nil {
					t.Fatalf("UpdateCache: %v", err)
				}
				if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
					t.Fatalf("RefreshLatestDataRepositoryAddresses: %v", err)
				}
				if got, want := comparableLatestDataAddresses(repositories.latestDataRepositoryAddresses), latestDataAddressesInTable(t, repositories); !maps.Equal(got, want) {
					t.Errorf("「%s」を足して開いた後のメモリのアドレス = %d件, 表は %d件\n got = %+v\nwant = %+v", addedID, len(got), len(want), got, want)
				}
				// 次に開くまでに時間がたったことにする。アドレスを書いた時刻が直前だと、差分の読み直しに入ってしまう
				savedAddrs, err := repositories.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
				if err != nil {
					t.Fatalf("GetAllLatestDataRepositoryAddresses: %v", err)
				}
				for _, addr := range savedAddrs {
					addr.LatestDataRepositoryAddressUpdatedTime = time.Now().Add(-time.Hour)
					if _, err := repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, addr); err != nil {
						t.Fatalf("AddOrUpdateLatestDataRepositoryAddress: %v", err)
					}
				}
				if !tt.isCacheInMemory {
					if err := repositories.Close(ctx); err != nil {
						t.Fatalf("Close: %v", err)
					}
				}
			}
		})
	}
}

// TestPlanLatestDataAddressCollection_OnlyChangedReps は、変わった rep だけが選ばれ、
// git はコミットの増えたリポジトリだけが選ばれることを確かめる。
func TestPlanLatestDataAddressCollection_OnlyChangedReps(t *testing.T) {
	ctx := context.Background()
	fixture := newAddressCollectionFixture(t)
	repositories, _ := fixture.newRepositories(t, "one")
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	collection := &repositories.syncState().latestDataAddressCollection

	fixture.commit(t, 1, testTime().Add(time.Hour))
	if err := repositories.Reps.UpdateCache(ctx); err != nil {
		t.Fatalf("Reps.UpdateCache failed: %v", err)
	}
	plan := repositories.planLatestDataAddressCollection(collection.collected)
	if len(plan.changed) != 1 {
		t.Fatalf("選ばれた型 = %d, want 1（Reps だけ）", len(plan.changed))
	}
	changed, ok := plan.changed[0].(Repositories)
	if !ok || len(changed) != 1 {
		t.Fatalf("選ばれた rep = %+v, want コミットの増えた git リポジトリ1つ", plan.changed[0])
	}
	repName, err := changed[0].GetRepName(ctx)
	if err != nil || repName != filepath.Base(fixture.gitDirs[1]) {
		t.Errorf("選ばれた rep = %q (err=%v), want %q", repName, err, filepath.Base(fixture.gitDirs[1]))
	}
}

// TestUpdateCacheCollectsAgainAfterFailedSave は、表への書き込みに失敗した回のアドレスを、
// 元データがその後変わらなくても、次の回に集め直して書くことを確かめる。
func TestUpdateCacheCollectsAgainAfterFailedSave(t *testing.T) {
	ctx := context.Background()
	fixture := newAddressCollectionFixture(t)
	if err := fixture.kmemoReps[0].AddKmemoInfo(ctx, makeKmemo("kmemo-1", "本文")); err != nil {
		t.Fatalf("failed to add kmemo: %v", err)
	}
	fixture.plugin.addrs = []gkill_cache.LatestDataRepositoryAddress{{TargetID: "plugin-tag", LatestDataRepositoryName: "StubPlugin", DataUpdateTime: testTime()}}
	repositories, dao := fixture.newRepositories(t, "one")

	dao.failures = 1
	if err := repositories.UpdateCache(ctx); err == nil {
		t.Fatal("表への書き込みに失敗したのに、エラーが返らない")
	}
	if got := latestDataAddressesInTable(t, repositories); len(got) != 0 {
		t.Fatalf("書き込みに失敗したのに、表に %d 件ある", len(got))
	}
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("2回目の UpdateCache failed: %v", err)
	}
	got := latestDataAddressesInTable(t, repositories)
	for _, id := range []string{"kmemo-1", "plugin-tag"} {
		if _, exist := got[id]; !exist {
			t.Errorf("%s のアドレスが、書き込みに失敗した次の回にも書かれていない", id)
		}
	}
	if len(got) != 4 {
		t.Errorf("表のアドレス = %d 件, want 4", len(got))
	}
}

// TestUpdateCacheAddressesSameAsCollectingEverything は、変わった rep だけから集めても、毎回全部から集めたときと、
// 表もメモリも同じになることを、乱数で選んだ書き込み・書き込みの失敗の並びで確かめる。
func TestUpdateCacheAddressesSameAsCollectingEverything(t *testing.T) {
	ctx := context.Background()
	for seed := range uint64(6) {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, 1))
			fixture := newAddressCollectionFixture(t)
			onlyChanged, onlyChangedDAO := fixture.newRepositories(t, "only_changed")
			everything, everythingDAO := fixture.newRepositories(t, "everything")
			both := []*GkillRepositories{onlyChanged, everything}

			now := testTime()
			for step := range 40 {
				now = now.Add(time.Duration(1+random.IntN(5)) * time.Minute)
				id := fmt.Sprintf("kmemo-%d", random.IntN(6))
				switch random.IntN(8) {
				case 0, 1: // 画面からの保存（元データとメモリのアドレスへ書く）
					repIndex := random.IntN(len(fixture.kmemoReps))
					kmemo := makeKmemo(id, fmt.Sprintf("本文%d", step))
					kmemo.UpdateTime = now
					kmemo.IsDeleted = random.IntN(4) == 0
					if err := fixture.kmemoReps[repIndex].AddKmemoInfo(ctx, kmemo); err != nil {
						t.Fatalf("failed to add kmemo: %v", err)
					}
					repName, err := fixture.kmemoReps[repIndex].GetRepName(ctx)
					if err != nil {
						t.Fatalf("GetRepName failed: %v", err)
					}
					for _, repositories := range both {
						repositories.SetLatestDataRepositoryAddress(id, gkill_cache.LatestDataRepositoryAddress{IsDeleted: kmemo.IsDeleted, TargetID: id, LatestDataRepositoryName: repName, DataUpdateTime: now, LatestDataRepositoryAddressUpdatedTime: time.Now()})
					}
				case 2: // ほかの端末から同期されたファイル（古いバージョンのこともある）
					kmemo := makeKmemo(id, fmt.Sprintf("同期%d", step))
					kmemo.UpdateTime = now.Add(-time.Duration(random.IntN(30)) * time.Minute).Add(time.Second)
					if err := fixture.kmemoReps[random.IntN(len(fixture.kmemoReps))].AddKmemoInfo(ctx, kmemo); err != nil {
						t.Fatalf("failed to add kmemo: %v", err)
					}
				case 3: // タグ。プラグインのタグを gkill で書き換えることもある
					tag := makeTag(fmt.Sprintf("tag-%d", random.IntN(4)), id, "TagA")
					tag.UpdateTime = now
					tag.IsDeleted = random.IntN(3) == 0
					if err := fixture.tagRep.AddTagInfo(ctx, tag); err != nil {
						t.Fatalf("failed to add tag: %v", err)
					}
				case 4:
					fixture.commit(t, random.IntN(len(fixture.gitDirs)), now)
				case 5: // プラグインのタグ。同じ時刻のまま付け先だけ変わることもある
					updateTime := now.Add(250 * time.Millisecond)
					if len(fixture.plugin.addrs) != 0 && random.IntN(2) == 0 {
						updateTime = fixture.plugin.addrs[0].DataUpdateTime
					}
					addrs := []gkill_cache.LatestDataRepositoryAddress{}
					for i := range 2 {
						addrs = append(addrs, gkill_cache.LatestDataRepositoryAddress{TargetID: fmt.Sprintf("tag-%d", i), TargetIDInData: &id, LatestDataRepositoryName: "StubPlugin", DataUpdateTime: updateTime})
					}
					fixture.plugin.addrs = addrs
				case 6: // 表への書き込みが1回失敗する
					onlyChangedDAO.failures, everythingDAO.failures = 1, 1
				case 7:
					if random.IntN(3) == 0 { // 何も変えずに続けて更新する
						continue
					}
				}
				if random.IntN(3) == 0 {
					continue
				}

				forgetCollectedAddresses(everything)
				gotErr, wantErr := onlyChanged.UpdateCache(ctx), everything.UpdateCache(ctx)
				onlyChangedDAO.failures, everythingDAO.failures = 0, 0
				// 全部を集める側は、1秒より細かい時刻を持つプラグインのタグを、変わっていなくても毎回書き直す（表は秒単位なので古いと見なす）。
				// そのため、変わった rep だけの側は成功し、全部を集める側だけが失敗する回がある。逆は無い
				if gotErr != nil && wantErr == nil {
					t.Fatalf("step %d: エラー = %v, want nil", step, gotErr)
				}
				if got, want := latestDataAddressesInTable(t, onlyChanged), latestDataAddressesInTable(t, everything); !maps.Equal(got, want) {
					t.Fatalf("step %d: 表のアドレスが違う\n got %+v\nwant %+v", step, got, want)
				}
				if got, want := comparableLatestDataAddresses(onlyChanged.latestDataRepositoryAddresses), comparableLatestDataAddresses(everything.latestDataRepositoryAddresses); !maps.Equal(got, want) {
					t.Fatalf("step %d: メモリのアドレスが違う\n got %+v\nwant %+v", step, got, want)
				}
			}
		})
	}
}

// TestUpdateCacheWritesSavedAddressMissingInTable は、記録の保存がメモリのアドレスだけを更新し、表への書き込みに失敗したとき、
// 次の UpdateCache で表に入ることを確かめる。その UpdateCache も書き込みに失敗したら、さらに次の回に入る。
// キャッシュを使わない rep（--cache_in_memory=false）は毎回集めるので、メモリと同じだからと除くと、何度更新しても入らない。
func TestUpdateCacheWritesSavedAddressMissingInTable(t *testing.T) {
	for _, failures := range []int{0, 1} {
		t.Run(fmt.Sprintf("保存の後の更新が%d回失敗", failures), func(t *testing.T) {
			ctx := context.Background()
			kmemoRep, err := NewKmemoRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "Kmemo.db"), true)
			if err != nil {
				t.Fatalf("failed to create kmemo rep: %v", err)
			}
			t.Cleanup(func() { _ = kmemoRep.Close(context.Background()) })
			if err := kmemoRep.AddKmemoInfo(ctx, makeKmemo("kmemo-1", "編集前")); err != nil {
				t.Fatalf("AddKmemoInfo: %v", err)
			}
			repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
			if err != nil {
				t.Fatalf("failed to create repositories: %v", err)
			}
			t.Cleanup(func() { _ = repositories.Close(context.Background()) })
			dao := &failingAddressDAO{countingLatestDataRepositoryAddressDAO: countingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: repositories.LatestDataRepositoryAddressDAO}}
			repositories.LatestDataRepositoryAddressDAO = dao
			repositories.KmemoReps = KmemoRepositories{kmemoRep}
			repositories.Reps = Repositories{kmemoRep}
			if err := repositories.UpdateCache(ctx); err != nil {
				t.Fatalf("保存の前の UpdateCache failed: %v", err)
			}

			// 記録の保存。表への書き込みだけが失敗したので、メモリにだけ入っている
			for _, id := range []string{"kmemo-1", "kmemo-2"} {
				saved := makeKmemo(id, "編集後")
				saved.UpdateTime = testTime2()
				if err := kmemoRep.AddKmemoInfo(ctx, saved); err != nil {
					t.Fatalf("AddKmemoInfo: %v", err)
				}
				repositories.SetLatestDataRepositoryAddress(id, gkill_cache.LatestDataRepositoryAddress{TargetID: id, LatestDataRepositoryName: "Kmemo", DataUpdateTime: saved.UpdateTime, LatestDataRepositoryAddressUpdatedTime: time.Now()})
			}

			dao.failures = failures
			for range failures {
				if err := repositories.UpdateCache(ctx); err == nil {
					t.Fatal("表への書き込みに失敗したのに、エラーが返らない")
				}
			}
			if err := repositories.UpdateCache(ctx); err != nil {
				t.Fatalf("保存の後の UpdateCache failed: %v", err)
			}
			got := latestDataAddressesInTable(t, repositories)
			for _, id := range []string{"kmemo-1", "kmemo-2"} {
				if got[id].dataUpdateTime != testTime2().Unix() {
					t.Errorf("表の %s = %+v, want 更新時刻が %d（保存したバージョン）", id, got[id], testTime2().Unix())
				}
			}
		})
	}
}

// addressCollectionGitRepo は、コミットのオブジェクトを出し入れして確かめるための git リポジトリです。
type addressCollectionGitRepo struct {
	dir    string
	repo   *git.Repository
	hashes []plumbing.Hash
}

func newAddressCollectionGitRepo(t *testing.T) *addressCollectionGitRepo {
	t.Helper()
	// go-git が開いたファイルが Windows で残ると t.TempDir() の自動削除が失敗するので、自分で消す
	dir, err := os.MkdirTemp("", "gkill_address_collection_git_")
	if err != nil {
		t.Fatalf("os.MkdirTemp failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("git.PlainInit failed: %v", err)
	}
	return &addressCollectionGitRepo{dir: dir, repo: repo}
}

func (r *addressCollectionGitRepo) commit(t *testing.T) {
	t.Helper()
	worktree, err := r.repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree failed: %v", err)
	}
	signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: testTime().Add(time.Duration(len(r.hashes)) * time.Hour)}
	hash, err := worktree.Commit(fmt.Sprintf("commit %d", len(r.hashes)), &git.CommitOptions{AllowEmptyCommits: true, Author: signature, Committer: signature})
	if err != nil {
		t.Fatalf("worktree.Commit failed: %v", err)
	}
	r.hashes = append(r.hashes, hash)
}

// commitWithParents は、親を指定したコミットのオブジェクトだけを作ります（ref は動かしません）。
func (r *addressCollectionGitRepo) commitWithParents(t *testing.T, signature *object.Signature, parents ...plumbing.Hash) plumbing.Hash {
	t.Helper()
	base, err := r.repo.CommitObject(parents[0])
	if err != nil {
		t.Fatalf("CommitObject failed: %v", err)
	}
	commit := &object.Commit{Author: *signature, Committer: *signature, Message: fmt.Sprintf("commit with %d parents", len(parents)), TreeHash: base.TreeHash, ParentHashes: parents}
	encodedObject := r.repo.Storer.NewEncodedObject()
	if err := commit.Encode(encodedObject); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	hash, err := r.repo.Storer.SetEncodedObject(encodedObject)
	if err != nil {
		t.Fatalf("SetEncodedObject failed: %v", err)
	}
	return hash
}

func (r *addressCollectionGitRepo) objectPath(index int) string {
	hash := r.hashes[index].String()
	return filepath.Join(r.dir, ".git", "objects", hash[:2], hash[2:])
}

// TestUpdateCacheCollectsGitCommitsArrivedAfterRef は、ref が先に届き、コミットのオブジェクトが後から届いたとき
// （.git をファイル同期で受け取っている途中など）に、ref がもう動かなくても、次の UpdateCache でアドレスが入ることを確かめる。
// 読めないコミットは飛ばして集める。飛ばしたことを覚えずに集め終えたことにすると、そのコミットへのリポストが検索に出ないままになる。
func TestUpdateCacheCollectsGitCommitsArrivedAfterRef(t *testing.T) {
	for _, tt := range []struct {
		name       string
		late       int
		isTruncate bool
		isShallow  bool
	}{
		{name: "先頭のコミットが無い", late: 2},
		{name: "途中のコミットが無い", late: 1},
		{name: "先頭のコミットが書きかけ", late: 2, isTruncate: true},
		{name: "浅いクローンの、境目より古いコミットが無い", late: 1, isShallow: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			source := newAddressCollectionGitRepo(t)
			source.commit(t)
			gitRep, err := NewGitRep(source.dir)
			if err != nil {
				t.Fatalf("NewGitRep failed: %v", err)
			}
			repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
			if err != nil {
				t.Fatalf("failed to create repositories: %v", err)
			}
			t.Cleanup(func() { _ = repositories.Close(context.Background()) })
			repositories.Reps = Repositories{gitRep}
			if err := repositories.UpdateCache(ctx); err != nil {
				t.Fatalf("最初の UpdateCache failed: %v", err)
			}

			source.commit(t)
			source.commit(t)
			shallowPath := filepath.Join(source.dir, ".git", "shallow")
			if tt.isShallow {
				if err := os.WriteFile(shallowPath, []byte(source.hashes[2].String()+"\n"), 0o644); err != nil {
					t.Fatalf("os.WriteFile failed: %v", err)
				}
			}
			path := source.objectPath(tt.late)
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("os.ReadFile failed: %v", err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatalf("os.Remove failed: %v", err)
			}
			if tt.isTruncate {
				if err := os.WriteFile(path, body[:len(body)/2], 0o644); err != nil {
					t.Fatalf("os.WriteFile failed: %v", err)
				}
			}
			for range 2 {
				if err := repositories.UpdateCache(ctx); err != nil {
					t.Fatalf("オブジェクトが届く前の UpdateCache failed: %v", err)
				}
				if got := latestDataAddressesInTable(t, repositories); len(got) == 3 {
					t.Fatal("オブジェクトが届く前なのに、全部のコミットのアドレスがある（確かめたい状態になっていない）")
				}
				assertGitIsNotPlanned(t, repositories, "オブジェクトが届く前")
			}

			if err := os.WriteFile(path, body, 0o644); err != nil {
				t.Fatalf("os.WriteFile failed: %v", err)
			}
			if tt.isShallow {
				if err := os.Remove(shallowPath); err != nil {
					t.Fatalf("os.Remove failed: %v", err)
				}
			}
			if err := repositories.UpdateCache(ctx); err != nil {
				t.Fatalf("オブジェクトが届いた後の UpdateCache failed: %v", err)
			}
			got := latestDataAddressesInTable(t, repositories)
			for i, hash := range source.hashes {
				if _, exist := got[hash.String()]; !exist {
					t.Errorf("オブジェクトが届いた後の更新でも、コミット %d のアドレスが表に無い", i)
				}
			}
			assertGitIsNotPlanned(t, repositories, "全部のコミットがそろった後")
		})
	}
}

// assertGitIsNotPlanned は、次の UpdateCache で git を集め直さないことを確かめる。
// 集め直すと、変更の無い UpdateCache でも、毎回そのリポジトリの全コミットを読み、統計も取り直す。
func assertGitIsNotPlanned(t *testing.T, repositories *GkillRepositories, when string) {
	t.Helper()
	// 読めるようになったものがあるかは、rep の UpdateCache が確かめる
	if err := repositories.Reps.UpdateCache(context.Background()); err != nil {
		t.Fatalf("%s: UpdateCache failed: %v", when, err)
	}
	if plan := repositories.planLatestDataAddressCollection(repositories.syncState().latestDataAddressCollection.collected); len(plan.changed) != 0 {
		t.Errorf("%s: 変わっていない git を集め直そうとしている", when)
	}
}

// arriveWhileWalkingStorer は、コミットをたどって late を読もうとしたときはまだ無く、その直後に届いた状態を作ります。
type arriveWhileWalkingStorer struct {
	storage.Storer
	late    plumbing.Hash
	arrived bool
}

func (s *arriveWhileWalkingStorer) EncodedObject(objectType plumbing.ObjectType, hash plumbing.Hash) (plumbing.EncodedObject, error) {
	if hash == s.late && !s.arrived {
		s.arrived = true
		return nil, plumbing.ErrObjectNotFound
	}
	return s.Storer.EncodedObject(objectType, hash)
}

// TestUpdateCacheCollectsGitCommitsArrivedWhileWalking は、コミットをたどっているあいだに読めなかったコミットが、
// たどり終える前に届いたときも、次の UpdateCache でアドレスが入ることを確かめる。
// たどり終えた後に読み直して「今は読める」と判断すると、集め終えたことになり、ref が動くまで入らない。
func TestUpdateCacheCollectsGitCommitsArrivedWhileWalking(t *testing.T) {
	for _, late := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("コミット%d", late), func(t *testing.T) {
			ctx := context.Background()
			source := newAddressCollectionGitRepo(t)
			for range 3 {
				source.commit(t)
			}
			gitRep, err := NewGitRep(source.dir)
			if err != nil {
				t.Fatalf("NewGitRep failed: %v", err)
			}
			local := gitRep.(*gitCommitLogRepositoryLocalImpl)
			storer := &arriveWhileWalkingStorer{Storer: local.gitrep.Storer, late: source.hashes[late]}
			local.gitrep.Storer = storer
			repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
			if err != nil {
				t.Fatalf("failed to create repositories: %v", err)
			}
			t.Cleanup(func() { _ = repositories.Close(context.Background()) })
			repositories.Reps = Repositories{gitRep}
			for i := range 2 {
				if err := repositories.UpdateCache(ctx); err != nil {
					t.Fatalf("%d回目の UpdateCache failed: %v", i+1, err)
				}
				if got := latestDataAddressesInTable(t, repositories); i == 0 && (len(got) == 3 || !storer.arrived) {
					t.Fatalf("1回目で全部のコミットのアドレスがある（確かめたい状態になっていない）")
				} else if i == 1 && len(got) != 3 {
					t.Errorf("2回目の更新の後のアドレス = %d件, want 3件", len(got))
				}
			}
			assertGitIsNotPlanned(t, repositories, "全部のコミットがそろった後")
		})
	}
}

// TestGitLatestDataAddressVersionSettles は、ref からたどれて読めるコミットを1回で全部集めることと、
// 読めないものがずっと残るリポジトリでも、集めるたびに「変わった」と数え続けないことを確かめる。
// 数え続けると、そのリポジトリが1つあるだけで、変更の無い UpdateCache でも毎回、全コミットの読み直しと統計の取り直しをする。
func TestGitLatestDataAddressVersionSettles(t *testing.T) {
	signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: testTime()}
	for _, tt := range []struct {
		name      string
		prepare   func(t *testing.T, source *addressCollectionGitRepo)
		wantAddrs int
	}{
		{"注釈付きタグがある", func(t *testing.T, source *addressCollectionGitRepo) {
			if _, err := source.repo.CreateTag("v1", source.hashes[0], &git.CreateTagOptions{Tagger: signature, Message: "v1"}); err != nil {
				t.Fatalf("CreateTag failed: %v", err)
			}
		}, 3},
		{"浅いクローン（境目より古いコミットのオブジェクトが無い）", func(t *testing.T, source *addressCollectionGitRepo) {
			if err := os.WriteFile(filepath.Join(source.dir, ".git", "shallow"), []byte(source.hashes[1].String()+"\n"), 0o644); err != nil {
				t.Fatalf("os.WriteFile failed: %v", err)
			}
			if err := os.Remove(source.objectPath(0)); err != nil {
				t.Fatalf("os.Remove failed: %v", err)
			}
		}, 2},
		{"指す先のコミットが無い ref がある", func(t *testing.T, source *addressCollectionGitRepo) {
			missing := plumbing.NewHash("0123456789012345678901234567890123456789")
			if err := source.repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/missing", missing)); err != nil {
				t.Fatalf("SetReference failed: %v", err)
			}
		}, 3},
		{"go-git が解釈できない形のコミットを指す ref がある", func(t *testing.T, source *addressCollectionGitRepo) {
			encodedObject := source.repo.Storer.NewEncodedObject()
			encodedObject.SetType(plumbing.CommitObject)
			writer, err := encodedObject.Writer()
			if err != nil {
				t.Fatalf("Writer failed: %v", err)
			}
			if _, err := writer.Write([]byte("tree の行が無いコミット\n")); err != nil {
				t.Fatalf("Write failed: %v", err)
			}
			if err := writer.Close(); err != nil {
				t.Fatalf("Close failed: %v", err)
			}
			hash, err := source.repo.Storer.SetEncodedObject(encodedObject)
			if err != nil {
				t.Fatalf("SetEncodedObject failed: %v", err)
			}
			if err := source.repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/malformed", hash)); err != nil {
				t.Fatalf("SetReference failed: %v", err)
			}
		}, 3},
		{"go-git の Log(All) が返さないコミットがある", func(t *testing.T, source *addressCollectionGitRepo) {
			// Log(All) は、1つ目の親が先に集めたコミットだとそこで止まり、2つ目の親を返さない。ブランチを切り替えると返す
			side := source.commitWithParents(t, signature, source.hashes[0])
			merge := source.commitWithParents(t, signature, source.hashes[1], side)
			if err := source.repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/merge", merge)); err != nil {
				t.Fatalf("SetReference failed: %v", err)
			}
		}, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			source := newAddressCollectionGitRepo(t)
			for range 3 {
				source.commit(t)
			}
			tt.prepare(t, source)
			gitRep, err := NewGitRep(source.dir)
			if err != nil {
				t.Fatalf("NewGitRep failed: %v", err)
			}
			for range 3 {
				if err := gitRep.UpdateCache(ctx); err != nil {
					t.Fatalf("UpdateCache failed: %v", err)
				}
				addrs, err := gitRep.GetLatestDataRepositoryAddress(ctx, false)
				if err != nil || len(addrs) != tt.wantAddrs {
					t.Fatalf("GetLatestDataRepositoryAddress = %d件 (err=%v), want %d件", len(addrs), err, tt.wantAddrs)
				}
				assertLatestDataAddressVersion(t, gitRep, 1)
			}
		})
	}
}
