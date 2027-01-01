package reps

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

type countingLatestDataRepositoryAddressDAO struct {
	gkill_cache.LatestDataRepositoryAddressDAO
	getAllCount        int
	addOrUpdateCount   int
	addOrUpdateAddrSum int
}

func (d *countingLatestDataRepositoryAddressDAO) GetAllLatestDataRepositoryAddresses(ctx context.Context) (map[string]gkill_cache.LatestDataRepositoryAddress, error) {
	d.getAllCount++
	return d.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
}

func (d *countingLatestDataRepositoryAddressDAO) AddOrUpdateLatestDataRepositoryAddresses(ctx context.Context, latestDataRepositoryAddresses []gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	d.addOrUpdateCount++
	d.addOrUpdateAddrSum += len(latestDataRepositoryAddresses)
	return d.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddresses(ctx, latestDataRepositoryAddresses)
}

func sanitizeTestUserID(name string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_")
	return replacer.Replace(name)
}

func newGranularReKyouFixture(t *testing.T) (*GkillRepositories, string, string, string) {
	t.Helper()
	ctx := context.Background()

	repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
	if err != nil {
		t.Fatalf("failed to create repositories: %v", err)
	}
	repositories.ReKyouReps.GkillRepositories = repositories

	dir := t.TempDir()
	t.Cleanup(func() { _ = repositories.Close(context.Background()) })

	kmemoRep, err := NewKmemoRepositorySQLite3Impl(ctx, filepath.Join(dir, "kmemo.db"), true)
	if err != nil {
		t.Fatalf("failed to create kmemo repo: %v", err)
	}
	repositories.KmemoReps = KmemoRepositories{kmemoRep}
	repositories.WriteKmemoRep = kmemoRep

	targetID := "shared-target"
	if err := kmemoRep.AddKmemoInfo(ctx, makeKmemo(targetID, "target content")); err != nil {
		t.Fatalf("failed to add kmemo: %v", err)
	}

	pixelRep, err := NewReKyouRepositorySQLite3Impl(ctx, filepath.Join(dir, "ReKyou_TestPhoneA_20240101.db"), true, repositories)
	if err != nil {
		t.Fatalf("failed to create pixel rekyou repo: %v", err)
	}
	pixelRepName, err := pixelRep.GetRepName(ctx)
	if err != nil {
		t.Fatalf("failed to get pixel rep name: %v", err)
	}

	phoneRep, err := NewReKyouRepositorySQLite3Impl(ctx, filepath.Join(dir, "ReKyou_TestPhone_20240201.db"), true, repositories)
	if err != nil {
		t.Fatalf("failed to create phone rekyou repo: %v", err)
	}
	phoneRepName, err := phoneRep.GetRepName(ctx)
	if err != nil {
		t.Fatalf("failed to get second rep name: %v", err)
	}

	sharedID := "rekyou-shared"
	rekyouBase := makeReKyou(sharedID, targetID)
	rekyouBase.RepName = pixelRepName
	if err := pixelRep.AddReKyouInfo(ctx, rekyouBase); err != nil {
		t.Fatalf("failed to add pixel rekyou: %v", err)
	}

	rekyouLatest := rekyouBase
	rekyouLatest.RepName = phoneRepName
	rekyouLatest.RelatedTime = rekyouLatest.RelatedTime.Add(time.Hour)
	rekyouLatest.CreateTime = rekyouLatest.CreateTime.Add(time.Hour)
	rekyouLatest.UpdateTime = rekyouLatest.UpdateTime.Add(time.Hour)
	if err := phoneRep.AddReKyouInfo(ctx, rekyouLatest); err != nil {
		t.Fatalf("failed to add second rekyou: %v", err)
	}

	originalReKyouReps := ReKyouRepositories{
		ReKyouRepositories: []ReKyouRepository{pixelRep, phoneRep},
		GkillRepositories:  repositories,
	}
	cachedReKyouRep, err := NewReKyouRepositoryCachedSQLite3Impl(ctx, &originalReKyouReps, repositories, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, sanitizeTestUserID(t.Name())+"_REKYOU_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached rekyou repo: %v", err)
	}

	repositories.ReKyouReps = ReKyouRepositories{
		ReKyouRepositories: []ReKyouRepository{cachedReKyouRep},
		GkillRepositories:  repositories,
	}
	repositories.Reps = Repositories{kmemoRep, cachedReKyouRep}
	repositories.WriteReKyouRep = pixelRep

	return repositories, pixelRepName, phoneRepName, sharedID
}

func TestGkillRepositories_UpdateCacheBuildsReKyouOnFirstPass(t *testing.T) {
	ctx := context.Background()
	old := gkill_options.CacheReKyouReps
	enable := true
	gkill_options.CacheReKyouReps = &enable
	t.Cleanup(func() { gkill_options.CacheReKyouReps = old })

	repositories, pixelRepName, phoneRepName, sharedID := newGranularReKyouFixture(t)
	countingDAO := &countingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: repositories.LatestDataRepositoryAddressDAO}
	repositories.LatestDataRepositoryAddressDAO = countingDAO

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache() error: %v", err)
	}
	// 保存の要るアドレスを選ぶときの1回だけであること。
	// （キャッシュ実装のReKyouの再構築はターゲット解決前のデータを入れるので、ここでは表を読まない。
	// 以前は再構築のターゲット解決がリポジトリ群の複製へ全件を読み込み、もう1回数えていた）
	if countingDAO.getAllCount != 1 {
		t.Fatalf("GetAllLatestDataRepositoryAddresses() count = %d, want 1", countingDAO.getAllCount)
	}
	if countingDAO.addOrUpdateAddrSum == 0 {
		t.Fatalf("初回のUpdateCacheで最新版アドレスが1件も書かれていない")
	}

	matchKyous, err := repositories.ReKyouReps.FindKyous(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindKyous() error: %v", err)
	}
	if len(matchKyous) == 0 {
		t.Fatalf("FindKyous() returned no results on first cache build")
	}

	matchReKyous, err := repositories.ReKyouReps.FindReKyou(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindReKyou() error: %v", err)
	}
	if len(matchReKyous) == 0 {
		t.Fatalf("FindReKyou() returned no results on first cache build")
	}

	allRepNames, err := repositories.GetAllRepNames(ctx)
	if err != nil {
		t.Fatalf("GetAllRepNames() error: %v", err)
	}
	if !slices.Contains(allRepNames, pixelRepName) {
		t.Fatalf("GetAllRepNames() missing %s: %#v", pixelRepName, allRepNames)
	}
	if !slices.Contains(allRepNames, phoneRepName) {
		t.Fatalf("GetAllRepNames() missing %s: %#v", phoneRepName, allRepNames)
	}
	if slices.Contains(allRepNames, "ReKyou") {
		t.Fatalf("GetAllRepNames() should not include aggregate ReKyou: %#v", allRepNames)
	}

	addr, err := repositories.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddress(ctx, sharedID)
	if err != nil {
		t.Fatalf("GetLatestDataRepositoryAddress() error: %v", err)
	}
	if addr.LatestDataRepositoryName != phoneRepName {
		t.Fatalf("LatestDataRepositoryName = %s, want %s", addr.LatestDataRepositoryName, phoneRepName)
	}

	got, err := repositories.GetKyou(ctx, sharedID, nil)
	if err != nil {
		t.Fatalf("GetKyou() error: %v", err)
	}
	if got == nil {
		t.Fatalf("GetKyou() returned nil")
	}
	if got.RepName != phoneRepName {
		t.Fatalf("GetKyou().RepName = %s, want %s", got.RepName, phoneRepName)
	}
}

func TestReKyouHistoriesByGranularRepNameWithCachedRepo(t *testing.T) {
	ctx := context.Background()
	old := gkill_options.CacheReKyouReps
	enable := true
	gkill_options.CacheReKyouReps = &enable
	t.Cleanup(func() { gkill_options.CacheReKyouReps = old })

	repositories, pixelRepName, _, sharedID := newGranularReKyouFixture(t)

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache() error: %v", err)
	}

	kyouHistories, err := repositories.Reps.GetKyouHistoriesByRepName(ctx, sharedID, &pixelRepName)
	if err != nil {
		t.Fatalf("GetKyouHistoriesByRepName() error: %v", err)
	}
	if len(kyouHistories) != 1 {
		t.Fatalf("GetKyouHistoriesByRepName() len = %d, want 1", len(kyouHistories))
	}
	if kyouHistories[0].RepName != pixelRepName {
		t.Fatalf("GetKyouHistoriesByRepName() rep = %s, want %s", kyouHistories[0].RepName, pixelRepName)
	}

	reKyouHistories, err := repositories.ReKyouReps.GetReKyouHistoriesByRepName(ctx, sharedID, &pixelRepName)
	if err != nil {
		t.Fatalf("GetReKyouHistoriesByRepName() error: %v", err)
	}
	if len(reKyouHistories) != 1 {
		t.Fatalf("GetReKyouHistoriesByRepName() len = %d, want 1", len(reKyouHistories))
	}
	if reKyouHistories[0].RepName != pixelRepName {
		t.Fatalf("GetReKyouHistoriesByRepName() rep = %s, want %s", reKyouHistories[0].RepName, pixelRepName)
	}
}

// TestReKyouGetReKyousByTargetIDReturnsEvenIfTargetDeleted は、参照先Kyouを論理削除したあとでも
// 逆引きがReKyouを返すことを押さえます。
//
// FindKyous は参照先の LatestDataRepositoryAddress.IsDeleted を見てReKyouを結果から外しますが、
// GetReKyousByTargetID はそのフィルタを持ちません。Kyou削除の連鎖処理が削除の前後どちらからでも
// 残った記録をたどれるようにするための、意図的な差です。ここを揃えてしまうと連鎖が途切れます。
func TestReKyouGetReKyousByTargetIDReturnsEvenIfTargetDeleted(t *testing.T) {
	ctx := context.Background()
	old := gkill_options.CacheReKyouReps
	enable := true
	gkill_options.CacheReKyouReps = &enable
	t.Cleanup(func() { gkill_options.CacheReKyouReps = old })

	repositories, _, _, sharedID := newGranularReKyouFixture(t)
	// newGranularReKyouFixture が作るKmemoのID
	targetID := "shared-target"

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache() error: %v", err)
	}

	// 参照先が生きているうちはFindKyousにも出る
	matchKyous, err := repositories.ReKyouReps.FindKyous(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindKyous() error: %v", err)
	}
	if len(matchKyous) == 0 {
		t.Fatalf("FindKyous() returned no results before deleting the target")
	}

	// 参照先Kmemoを論理削除する。
	// アドレス表の更新まで含めて usecase.UpdateKmemo と同じことをする（repへの追記だけでは
	// LatestDataRepositoryAddress.IsDeleted が true にならず、参照先削除フィルタが働かない）
	deletedKmemo := makeKmemo(targetID, "target content")
	deletedKmemo.IsDeleted = true
	deletedKmemo.UpdateTime = deletedKmemo.UpdateTime.Add(time.Hour)
	if err := repositories.WriteKmemoRep.AddKmemoInfo(ctx, deletedKmemo); err != nil {
		t.Fatalf("AddKmemoInfo() error: %v", err)
	}
	kmemoRepName, err := repositories.WriteKmemoRep.GetRepName(ctx)
	if err != nil {
		t.Fatalf("GetRepName() error: %v", err)
	}
	deletedAddress := gkill_cache.LatestDataRepositoryAddress{
		IsDeleted:                              true,
		TargetID:                               targetID,
		DataUpdateTime:                         deletedKmemo.UpdateTime,
		LatestDataRepositoryName:               kmemoRepName,
		LatestDataRepositoryAddressUpdatedTime: time.Now(),
	}
	repositories.SetLatestDataRepositoryAddress(targetID, deletedAddress)
	if _, err := repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, deletedAddress); err != nil {
		t.Fatalf("AddOrUpdateLatestDataRepositoryAddress() error: %v", err)
	}

	// FindKyousは参照先削除フィルタで0件になる
	matchKyous, err = repositories.ReKyouReps.FindKyous(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindKyous() error: %v", err)
	}
	if len(matchKyous) != 0 {
		t.Fatalf("FindKyous() len = %d, want 0 after deleting the target", len(matchKyous))
	}

	// 逆引きはフィルタを持たないので返り続ける
	matchReKyous, err := repositories.GetReKyousByTargetID(ctx, targetID)
	if err != nil {
		t.Fatalf("GetReKyousByTargetID() error: %v", err)
	}
	if len(matchReKyous) != 1 {
		t.Fatalf("GetReKyousByTargetID() len = %d, want 1 even after deleting the target", len(matchReKyous))
	}
	if matchReKyous[0].ID != sharedID {
		t.Fatalf("GetReKyousByTargetID() ID = %s, want %s", matchReKyous[0].ID, sharedID)
	}
}

// 再構築（UpdateCache）のあとも、リポストの削除のバージョンがキャッシュに残ること。
//
// キャッシュ実装の UpdateCache が下層の FindReKyou で入れ直していた間は、IsDeleted のバージョンをすべて捨てていたので、
// 再構築のたびに削除したリポストが削除前のバージョンに戻って見えていた（履歴から削除が消え、MCP の復元が
// 「削除されていない」で実行できず、連鎖削除の逆引きが削除済みのリポストをまた見つけて削除のバージョンを追加し直す）。
// MiReKyou と同じく、ターゲット解決前のデータ（GetReKyousAllLatest）を入れる。
func TestGkillRepositories_UpdateCacheKeepsDeletedReKyouVersions(t *testing.T) {
	ctx := context.Background()
	old := gkill_options.CacheReKyouReps
	enable := true
	gkill_options.CacheReKyouReps = &enable
	t.Cleanup(func() { gkill_options.CacheReKyouReps = old })

	repositories, _, _, sharedID := newGranularReKyouFixture(t)
	// newGranularReKyouFixture が作るKmemoのID
	targetID := "shared-target"

	// 2つのバージョン（別rep）に続けて、削除のバージョンを書き込み先repへ追加する
	deletedReKyou := makeReKyou(sharedID, targetID)
	deletedReKyou.IsDeleted = true
	deletedReKyou.UpdateTime = deletedReKyou.UpdateTime.Add(2 * time.Hour)
	if err := repositories.WriteReKyouRep.AddReKyouInfo(ctx, deletedReKyou); err != nil {
		t.Fatalf("AddReKyouInfo() error: %v", err)
	}

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache() error: %v", err)
	}

	got, err := repositories.ReKyouReps.GetReKyou(ctx, sharedID, nil)
	if err != nil {
		t.Fatalf("GetReKyou() error: %v", err)
	}
	if got == nil {
		t.Fatal("GetReKyou() returned nil")
	}
	if !got.IsDeleted || !got.UpdateTime.Equal(deletedReKyou.UpdateTime) {
		t.Fatalf("GetReKyou() = IsDeleted %v UpdateTime %v, want the deleted version (UpdateTime %v)", got.IsDeleted, got.UpdateTime, deletedReKyou.UpdateTime)
	}

	histories, err := repositories.ReKyouReps.GetReKyouHistoriesByRepName(ctx, sharedID, nil)
	if err != nil {
		t.Fatalf("GetReKyouHistoriesByRepName() error: %v", err)
	}
	if len(histories) != 3 {
		t.Fatalf("GetReKyouHistoriesByRepName() len = %d, want 3 (the deleted version must stay in the cache)", len(histories))
	}

	// 連鎖削除の逆引きは、削除済みのリポストを対象にしない
	byTarget, err := repositories.GetReKyousByTargetID(ctx, targetID)
	if err != nil {
		t.Fatalf("GetReKyousByTargetID() error: %v", err)
	}
	if len(byTarget) != 0 {
		t.Fatalf("GetReKyousByTargetID() len = %d, want 0 after deleting the rekyou", len(byTarget))
	}

	// キャッシュから計算する最新版アドレスも削除のバージョンを指す
	addrs, err := repositories.ReKyouReps.GetLatestDataRepositoryAddress(ctx, false)
	if err != nil {
		t.Fatalf("GetLatestDataRepositoryAddress() error: %v", err)
	}
	foundAddr := false
	for _, addr := range addrs {
		if addr.TargetID != sharedID {
			continue
		}
		foundAddr = true
		if !addr.IsDeleted || addr.DataUpdateTime.Unix() != deletedReKyou.UpdateTime.Unix() {
			t.Fatalf("latest data address = IsDeleted %v DataUpdateTime %v, want the deleted version", addr.IsDeleted, addr.DataUpdateTime)
		}
	}
	if !foundAddr {
		t.Fatalf("latest data address for %s not found", sharedID)
	}
}

// UpdateCacheを続けて2回回したとき、2回目は最新版アドレスを1件も書き直さないこと。
//
// UpdateCache が最新版アドレス表へ書くのは saveLatestDataAddresses だけで、
// そこが「表に無い」か「表のものより新しい」ものだけを選ぶ取り決めになっている。
// 2回目は、変わった rep が無いので、そもそも集めない（ADR-0235）。変わった rep の中の、変わっていない記録を
// 書き直さないことは、TestUpdateCacheSkipsAddressCollectionWhenNothingChanged が確かめている。
//
// 全件読み込みが1回で済むことは TestGkillRepositories_UpdateCacheBuildsReKyouOnFirstPass 側で見ている。
func TestGkillRepositories_UpdateCacheSkipsUnchangedLatestDataAddresses(t *testing.T) {
	ctx := context.Background()
	old := gkill_options.CacheReKyouReps
	enable := true
	gkill_options.CacheReKyouReps = &enable
	t.Cleanup(func() { gkill_options.CacheReKyouReps = old })

	repositories, _, _, _ := newGranularReKyouFixture(t)
	countingDAO := &countingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: repositories.LatestDataRepositoryAddressDAO}
	repositories.LatestDataRepositoryAddressDAO = countingDAO

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("1回目のUpdateCache() error: %v", err)
	}
	if countingDAO.addOrUpdateAddrSum == 0 {
		t.Fatalf("1回目で最新版アドレスが1件も書かれていない")
	}

	firstAddrSum := countingDAO.addOrUpdateAddrSum
	countingDAO.addOrUpdateCount = 0
	countingDAO.addOrUpdateAddrSum = 0

	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("2回目のUpdateCache() error: %v", err)
	}
	if countingDAO.addOrUpdateAddrSum != 0 {
		t.Fatalf("データが変わっていないのに2回目で %d 件書き直している(1回目は %d 件)", countingDAO.addOrUpdateAddrSum, firstAddrSum)
	}
	if countingDAO.addOrUpdateCount != 0 {
		t.Fatalf("空の更新でも AddOrUpdate を %d 回呼んでいる", countingDAO.addOrUpdateCount)
	}
}

// TestGkillRepositories_UpdateCacheRebuildsRepostsOnlyWhenChanged は、リポストとリポストタスクのキャッシュを、
// 自分の DB が変わった回に1度だけ作り直すことを確かめる。
//
// キャッシュに入れるのは参照先を解決する前の行なので、参照先だけが変わった回は作り直さなくてよい。
// 参照先を解決した後の行を入れる形へ戻すと、参照先を消した・戻したことが一覧に出なくなり、ここで失敗する。
func TestGkillRepositories_UpdateCacheRebuildsRepostsOnlyWhenChanged(t *testing.T) {
	ctx := context.Background()
	repositories, _, _, sharedID := newGranularReKyouFixture(t)
	const targetID = "shared-target" // newGranularReKyouFixture が作るKmemoのID

	miReKyouRep, err := NewMiReKyouRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "MiReKyou.db"), true, repositories)
	if err != nil {
		t.Fatalf("failed to create mirekyou repo: %v", err)
	}
	t.Cleanup(func() { _ = miReKyouRep.Close(context.Background()) })
	if err := miReKyouRep.AddMiReKyouInfo(ctx, makeMiReKyou("mirekyou-1", targetID)); err != nil {
		t.Fatalf("AddMiReKyouInfo: %v", err)
	}
	cachedMiReKyouRep, err := NewMiReKyouRepositoryCachedSQLite3Impl(ctx, &MiReKyouRepositories{MiReKyouRepositories: []MiReKyouRepository{miReKyouRep}, GkillRepositories: repositories},
		repositories, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, sanitizeTestUserID(t.Name())+"_MIREKYOU_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached mirekyou repo: %v", err)
	}
	repositories.MiReKyouReps = MiReKyouRepositories{MiReKyouRepositories: []MiReKyouRepository{cachedMiReKyouRep}, GkillRepositories: repositories}
	repositories.Reps = append(repositories.Reps, cachedMiReKyouRep)
	cachedReKyouRep := repositories.ReKyouReps.ReKyouRepositories[0]
	countingDAO := &countingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: repositories.LatestDataRepositoryAddressDAO}
	repositories.LatestDataRepositoryAddressDAO = countingDAO

	target := makeKmemo(targetID, "target content")
	addTargetVersion := func(isDeleted bool) {
		t.Helper()
		target.IsDeleted = isDeleted
		target.UpdateTime = target.UpdateTime.Add(time.Hour)
		if err := repositories.WriteKmemoRep.AddKmemoInfo(ctx, target); err != nil {
			t.Fatalf("AddKmemoInfo: %v", err)
		}
	}
	reKyou := makeReKyou(sharedID, targetID)
	reKyou.UpdateTime = reKyou.UpdateTime.Add(2 * time.Hour)
	addedReKyou, addedMiReKyou := makeReKyou("rekyou-added", targetID), makeMiReKyou("mirekyou-added", targetID)

	for _, step := range []struct {
		name                       string
		change                     func() error
		wantReKyous, wantMiReKyous []string
		reKyouRebuilds, miRebuilds uint64
		readsAllAddresses          bool
	}{
		{name: "最初の1回", wantReKyous: []string{sharedID}, wantMiReKyous: []string{"mirekyou-1"}, reKyouRebuilds: 1, miRebuilds: 1, readsAllAddresses: true},
		{name: "変更なし", wantReKyous: []string{sharedID}, wantMiReKyous: []string{"mirekyou-1"}, reKyouRebuilds: 1, miRebuilds: 1},
		{name: "参照先を消した", change: func() error { addTargetVersion(true); return nil },
			wantReKyous: []string{}, wantMiReKyous: []string{}, reKyouRebuilds: 1, miRebuilds: 1, readsAllAddresses: true},
		{name: "参照先を戻した", change: func() error { addTargetVersion(false); return nil },
			wantReKyous: []string{sharedID}, wantMiReKyous: []string{"mirekyou-1"}, reKyouRebuilds: 1, miRebuilds: 1, readsAllAddresses: true},
		{name: "リポストを足した", change: func() error { return repositories.WriteReKyouRep.AddReKyouInfo(ctx, addedReKyou) },
			wantReKyous: []string{"rekyou-added", sharedID}, wantMiReKyous: []string{"mirekyou-1"}, reKyouRebuilds: 2, miRebuilds: 1, readsAllAddresses: true},
		{name: "リポストタスクを足した", change: func() error { return miReKyouRep.AddMiReKyouInfo(ctx, addedMiReKyou) },
			wantReKyous: []string{"rekyou-added", sharedID}, wantMiReKyous: []string{"mirekyou-1", "mirekyou-added"}, reKyouRebuilds: 2, miRebuilds: 2, readsAllAddresses: true},
		{name: "リポストを消した", change: func() error { reKyou.IsDeleted = true; return repositories.WriteReKyouRep.AddReKyouInfo(ctx, reKyou) },
			wantReKyous: []string{"rekyou-added"}, wantMiReKyous: []string{"mirekyou-1", "mirekyou-added"}, reKyouRebuilds: 3, miRebuilds: 2, readsAllAddresses: true},
	} {
		if step.change != nil {
			if err := step.change(); err != nil {
				t.Fatalf("%s: %v", step.name, err)
			}
		}
		countingDAO.getAllCount, countingDAO.addOrUpdateCount = 0, 0
		if err := repositories.UpdateCache(ctx); err != nil {
			t.Fatalf("%s: UpdateCache: %v", step.name, err)
		}
		t.Log(step.name)
		assertLatestDataAddressVersion(t, cachedReKyouRep, step.reKyouRebuilds)
		assertLatestDataAddressVersion(t, cachedMiReKyouRep, step.miRebuilds)
		if want := map[bool]int{true: 1}[step.readsAllAddresses]; countingDAO.getAllCount != want || countingDAO.addOrUpdateCount != want {
			t.Errorf("%s: 最新版アドレス表の全件読み %d 回・書き込み %d 回, want どちらも %d 回", step.name, countingDAO.getAllCount, countingDAO.addOrUpdateCount, want)
		}

		query := makeDefaultFindQuery()
		query.OnlyLatestData = true
		reKyous, err := repositories.ReKyouReps.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("%s: リポストの FindKyous: %v", step.name, err)
		}
		if got := slices.Sorted(maps.Keys(reKyous)); !slices.Equal(got, step.wantReKyous) {
			t.Errorf("%s: リポスト = %v, want %v", step.name, got, step.wantReKyous)
		}
		miReKyous, err := repositories.MiReKyouReps.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("%s: リポストタスクの FindKyous: %v", step.name, err)
		}
		if got := slices.Sorted(maps.Keys(miReKyous)); !slices.Equal(got, step.wantMiReKyous) {
			t.Errorf("%s: リポストタスク = %v, want %v", step.name, got, step.wantMiReKyous)
		}
	}
}
