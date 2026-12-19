package reps

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// ---------------------------------------------------------------------------
// Helper: open an in-memory SQLite database
// ---------------------------------------------------------------------------

func openMemoryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// auditFields は作成・更新の欄6つ（作成/更新のアプリ・端末・利用者）。
type auditFields struct {
	CreateApp, CreateDevice, CreateUser string
	UpdateApp, UpdateDevice, UpdateUser string
}

// auditFieldsOf は任意のエンティティから作成・更新の欄6つを reflect で抜く（型ごとに書かないため）。
func auditFieldsOf(entity any) auditFields {
	v := reflect.Indirect(reflect.ValueOf(entity))
	get := func(name string) string { return v.FieldByName(name).String() }
	return auditFields{
		CreateApp: get("CreateApp"), CreateDevice: get("CreateDevice"), CreateUser: get("CreateUser"),
		UpdateApp: get("UpdateApp"), UpdateDevice: get("UpdateDevice"), UpdateUser: get("UpdateUser"),
	}
}

// assertAuditFieldsRoundTrip は temp rep の Add → GetXxxByTXID で作成・更新の欄6つが入れ替わらずに戻ることを確かめる
// （通知とリポストは実 rep・キャッシュ実装の読み取り関数も assertNotificationAuditFieldsRoundTripOnAllReads /
// assertReKyouAuditFieldsRoundTripOnAllReads から使う）。
//
// SELECT の列順と rows.Scan の順がずれても SQLite はエラーを出さない。Mi の temp rep は
// 2026-03-05〜2026-09-19 の間 CREATE_DEVICE と CREATE_USER が入れ替わって実 rep へ確定していた
// （KFTL の `ーみ` だけが通る経路。フィクスチャの device と user は値が違うので入れ替わりを検出できる）。
func assertAuditFieldsRoundTrip(t *testing.T, want, got auditFields) {
	t.Helper()
	if want != got {
		t.Errorf("作成・更新の欄が書いて読み戻すと変わった（SELECT の列順と Scan の順がずれていないか）: got %+v want %+v", got, want)
	}
}

// ===========================================================================
// Cached repository helpers
// ===========================================================================

func newCachedKmemoRepo(t *testing.T) KmemoRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempKmemoRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "KMEMO_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached kmemo repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedMiRepo(t *testing.T) MiRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempMiRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewMiRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "MI_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached mi repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedTagRepo(t *testing.T) TagRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempTagRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTagRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "TAG_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached tag repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedTimeIsRepo(t *testing.T) TimeIsRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempTimeIsRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTimeIsRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "TIMEIS_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached timeis repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedKCRepo(t *testing.T) KCRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempKCRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewKCRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "KC_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached kc repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedNlogRepo(t *testing.T) NlogRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempNlogRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewNlogRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "NLOG_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached nlog repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedURLogRepo(t *testing.T) URLogRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempURLogRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewURLogRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "URLOG_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached urlog repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedLantanaRepo(t *testing.T) LantanaRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempLantanaRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewLantanaRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "LANTANA_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached lantana repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedTextRepo(t *testing.T) TextRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempTextRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTextRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "TEXT_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached text repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedNotificationRepo(t *testing.T) NotificationRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempNotificationRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewNotificationRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "NOTIFICATION_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached notification repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newCachedReKyouRepo(t *testing.T) ReKyouRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempReKyouRepo(t, nil)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewReKyouRepositoryCachedSQLite3Impl(ctx, baseRepo, nil, cacheDB, m, "REKYOU_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached rekyou repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

// ===========================================================================
// Temp repository helpers
// ===========================================================================

func newKmemoTempRepo(t *testing.T) KmemoTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewKmemoTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create kmemo temp repo: %v", err)
	}
	return repo
}

func newMiTempRepo(t *testing.T) MiTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewMiTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create mi temp repo: %v", err)
	}
	return repo
}

func newTagTempRepo(t *testing.T) TagTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTagTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create tag temp repo: %v", err)
	}
	return repo
}

func newTimeIsTempRepo(t *testing.T) TimeIsTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTimeIsTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create timeis temp repo: %v", err)
	}
	return repo
}

func newKCTempRepo(t *testing.T) KCTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewKCTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create kc temp repo: %v", err)
	}
	return repo
}

func newNlogTempRepo(t *testing.T) NlogTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewNlogTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create nlog temp repo: %v", err)
	}
	return repo
}

func newURLogTempRepo(t *testing.T) URLogTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewURLogTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create urlog temp repo: %v", err)
	}
	return repo
}

func newLantanaTempRepo(t *testing.T) LantanaTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewLantanaTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create lantana temp repo: %v", err)
	}
	return repo
}

func newTextTempRepo(t *testing.T) TextTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewTextTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create text temp repo: %v", err)
	}
	return repo
}

func newNotificationTempRepo(t *testing.T) NotificationTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewNotificationTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create notification temp repo: %v", err)
	}
	return repo
}

func newReKyouTempRepo(t *testing.T) ReKyouTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewReKyouTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create rekyou temp repo: %v", err)
	}
	return repo
}

// ===========================================================================
// Cached Repository Tests — Kmemo
// ===========================================================================

func TestCachedKmemo_AddAndGet(t *testing.T) {
	repo := newCachedKmemoRepo(t)
	ctx := context.Background()

	k := makeKmemo("cached-kmemo-001", "キャッシュテストメモ")
	if err := repo.AddKmemoInfo(ctx, k); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	got, err := repo.GetKmemo(ctx, "cached-kmemo-001", nil)
	if err != nil {
		t.Fatalf("GetKmemo failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetKmemo returned nil")
	}
	if got.ID != "cached-kmemo-001" {
		t.Errorf("ID = %q, want %q", got.ID, "cached-kmemo-001")
	}
	if got.Content != "キャッシュテストメモ" {
		t.Errorf("Content = %q, want %q", got.Content, "キャッシュテストメモ")
	}
}

func TestCachedKmemo_FindKyous(t *testing.T) {
	repo := newCachedKmemoRepo(t)
	ctx := context.Background()

	k := makeKmemo("cached-kmemo-fk", "FindKyousテスト")
	if err := repo.AddKmemoInfo(ctx, k); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	query := makeDefaultFindQuery()
	kyous, err := repo.FindKyous(ctx, query)
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	total := 0
	for _, v := range kyous {
		total += len(v)
	}
	if total < 1 {
		t.Error("expected at least 1 kyou from FindKyous")
	}
}

func TestCachedKmemo_CacheConsistency(t *testing.T) {
	// Create base repo and cached repo sharing the same base
	ctx := context.Background()
	baseRepo := newTempKmemoRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	cachedRepo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "KMEMO_CONS")
	if err != nil {
		t.Fatalf("failed to create cached repo: %v", err)
	}
	t.Cleanup(func() { cachedRepo.Close(ctx) })

	// Add via base repo
	k := makeKmemo("cons-kmemo-001", "整合性テスト")
	if err := baseRepo.AddKmemoInfo(ctx, k); err != nil {
		t.Fatalf("AddKmemoInfo to base failed: %v", err)
	}

	// Also add to cached repo so cache has the same data
	if err := cachedRepo.AddKmemoInfo(ctx, k); err != nil {
		t.Fatalf("AddKmemoInfo to cache failed: %v", err)
	}

	// Read from base
	fromBase, err := baseRepo.GetKmemo(ctx, "cons-kmemo-001", nil)
	if err != nil {
		t.Fatalf("GetKmemo from base failed: %v", err)
	}
	// Read from cache
	fromCache, err := cachedRepo.GetKmemo(ctx, "cons-kmemo-001", nil)
	if err != nil {
		t.Fatalf("GetKmemo from cache failed: %v", err)
	}

	if fromBase == nil || fromCache == nil {
		t.Fatal("one of the repos returned nil")
	}
	if fromBase.ID != fromCache.ID {
		t.Errorf("ID mismatch: base=%q, cache=%q", fromBase.ID, fromCache.ID)
	}
	if fromBase.Content != fromCache.Content {
		t.Errorf("Content mismatch: base=%q, cache=%q", fromBase.Content, fromCache.Content)
	}
}

// ===========================================================================
// Cached Repository Tests — Mi
// ===========================================================================

func TestCachedMi_AddAndGet(t *testing.T) {
	repo := newCachedMiRepo(t)
	ctx := context.Background()

	mi := makeMi("cached-mi-001", "キャッシュタスク")
	if err := repo.AddMiInfo(ctx, mi); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}

	got, err := repo.GetMi(ctx, "cached-mi-001", nil)
	if err != nil {
		t.Fatalf("GetMi failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetMi returned nil")
	}
	if got.ID != "cached-mi-001" {
		t.Errorf("ID = %q, want %q", got.ID, "cached-mi-001")
	}
	if got.Title != "キャッシュタスク" {
		t.Errorf("Title = %q, want %q", got.Title, "キャッシュタスク")
	}
}

func TestCachedMi_FindMi(t *testing.T) {
	repo := newCachedMiRepo(t)
	ctx := context.Background()

	mi := makeMi("cached-mi-find", "検索テスト")
	if err := repo.AddMiInfo(ctx, mi); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}

	query := makeDefaultFindQuery()
	results, err := repo.FindMi(ctx, query)
	if err != nil {
		t.Fatalf("FindMi failed: %v", err)
	}
	if len(results) < 1 {
		t.Error("expected at least 1 mi from FindMi")
	}
}

// ===========================================================================
// Cached Repository Tests — Tag
// ===========================================================================

func TestCachedTag_AddAndGet(t *testing.T) {
	repo := newCachedTagRepo(t)
	ctx := context.Background()

	tag := makeTag("cached-tag-001", "target-001", "キャッシュタグ")
	if err := repo.AddTagInfo(ctx, tag); err != nil {
		t.Fatalf("AddTagInfo failed: %v", err)
	}

	got, err := repo.GetTag(ctx, "cached-tag-001", nil)
	if err != nil {
		t.Fatalf("GetTag failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetTag returned nil")
	}
	if got.Tag != "キャッシュタグ" {
		t.Errorf("Tag = %q, want %q", got.Tag, "キャッシュタグ")
	}
}

func TestCachedTag_GetTagsByTargetID(t *testing.T) {
	repo := newCachedTagRepo(t)
	ctx := context.Background()

	tag1 := makeTag("cached-tag-t1", "shared-target", "タグA")
	tag2 := makeTag("cached-tag-t2", "shared-target", "タグB")
	tag3 := makeTag("cached-tag-t3", "other-target", "タグC")

	for _, tag := range []Tag{tag1, tag2, tag3} {
		if err := repo.AddTagInfo(ctx, tag); err != nil {
			t.Fatalf("AddTagInfo failed: %v", err)
		}
	}

	tags, err := repo.GetTagsByTargetID(ctx, "shared-target")
	if err != nil {
		t.Fatalf("GetTagsByTargetID failed: %v", err)
	}
	if len(tags) != 2 {
		t.Errorf("expected 2 tags for shared-target, got %d", len(tags))
	}
}

// ===========================================================================
// Cached Repository Tests — TimeIs
// ===========================================================================

func TestCachedTimeIs_AddAndGet(t *testing.T) {
	repo := newCachedTimeIsRepo(t)
	ctx := context.Background()

	ti := makeTimeIs("cached-timeis-001", "キャッシュ時間")
	if err := repo.AddTimeIsInfo(ctx, ti); err != nil {
		t.Fatalf("AddTimeIsInfo failed: %v", err)
	}

	got, err := repo.GetTimeIs(ctx, "cached-timeis-001", nil)
	if err != nil {
		t.Fatalf("GetTimeIs failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetTimeIs returned nil")
	}
	if got.Title != "キャッシュ時間" {
		t.Errorf("Title = %q, want %q", got.Title, "キャッシュ時間")
	}
}

func TestCachedTimeIs_FindTimeIs(t *testing.T) {
	repo := newCachedTimeIsRepo(t)
	ctx := context.Background()

	ti := makeTimeIs("cached-timeis-find", "検索テスト時間")
	if err := repo.AddTimeIsInfo(ctx, ti); err != nil {
		t.Fatalf("AddTimeIsInfo failed: %v", err)
	}

	query := makeDefaultFindQuery()
	results, err := repo.FindTimeIs(ctx, query)
	if err != nil {
		t.Fatalf("FindTimeIs failed: %v", err)
	}
	if len(results) < 1 {
		t.Error("expected at least 1 timeis from FindTimeIs")
	}
}

// ===========================================================================
// Cached Repository Tests — KC
// ===========================================================================

func TestCachedKC_AddAndGet(t *testing.T) {
	repo := newCachedKCRepo(t)
	ctx := context.Background()

	kc := makeKC("cached-kc-001", "キャッシュカウンタ", 42.0)
	if err := repo.AddKCInfo(ctx, kc); err != nil {
		t.Fatalf("AddKCInfo failed: %v", err)
	}

	got, err := repo.GetKC(ctx, "cached-kc-001", nil)
	if err != nil {
		t.Fatalf("GetKC failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetKC returned nil")
	}
	if got.ID != "cached-kc-001" {
		t.Errorf("ID = %q, want %q", got.ID, "cached-kc-001")
	}
}

// ===========================================================================
// Cached Repository Tests — Nlog
// ===========================================================================

func TestCachedNlog_AddAndGet(t *testing.T) {
	repo := newCachedNlogRepo(t)
	ctx := context.Background()

	n := makeNlog("cached-nlog-001", "キャッシュ経費", "テスト店", 1500.0)
	if err := repo.AddNlogInfo(ctx, n); err != nil {
		t.Fatalf("AddNlogInfo failed: %v", err)
	}

	got, err := repo.GetNlog(ctx, "cached-nlog-001", nil)
	if err != nil {
		t.Fatalf("GetNlog failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetNlog returned nil")
	}
	if got.ID != "cached-nlog-001" {
		t.Errorf("ID = %q, want %q", got.ID, "cached-nlog-001")
	}
}

// ===========================================================================
// Cached Repository Tests — URLog
// ===========================================================================

func TestCachedURLog_AddAndGet(t *testing.T) {
	repo := newCachedURLogRepo(t)
	ctx := context.Background()

	u := makeURLog("cached-urlog-001", "https://example.com", "キャッシュブックマーク")
	if err := repo.AddURLogInfo(ctx, u); err != nil {
		t.Fatalf("AddURLogInfo failed: %v", err)
	}

	got, err := repo.GetURLog(ctx, "cached-urlog-001", nil)
	if err != nil {
		t.Fatalf("GetURLog failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetURLog returned nil")
	}
	if got.ID != "cached-urlog-001" {
		t.Errorf("ID = %q, want %q", got.ID, "cached-urlog-001")
	}
}

// ===========================================================================
// Cached Repository Tests — Lantana
// ===========================================================================

func TestCachedLantana_AddAndGet(t *testing.T) {
	repo := newCachedLantanaRepo(t)
	ctx := context.Background()

	l := makeLantana("cached-lantana-001", 7)
	if err := repo.AddLantanaInfo(ctx, l); err != nil {
		t.Fatalf("AddLantanaInfo failed: %v", err)
	}

	got, err := repo.GetLantana(ctx, "cached-lantana-001", nil)
	if err != nil {
		t.Fatalf("GetLantana failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetLantana returned nil")
	}
	if got.Mood != 7 {
		t.Errorf("Mood = %d, want 7", got.Mood)
	}
}

// ===========================================================================
// Cached Repository Tests — Text
// ===========================================================================

func TestCachedText_AddAndGet(t *testing.T) {
	repo := newCachedTextRepo(t)
	ctx := context.Background()

	txt := makeText("cached-text-001", "target-001", "キャッシュテキスト")
	if err := repo.AddTextInfo(ctx, txt); err != nil {
		t.Fatalf("AddTextInfo failed: %v", err)
	}

	got, err := repo.GetText(ctx, "cached-text-001", nil)
	if err != nil {
		t.Fatalf("GetText failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetText returned nil")
	}
	if got.Text != "キャッシュテキスト" {
		t.Errorf("Text = %q, want %q", got.Text, "キャッシュテキスト")
	}
}

// ===========================================================================
// Cached Repository Tests — Notification
// ===========================================================================

func TestCachedNotification_AddAndGet(t *testing.T) {
	repo := newCachedNotificationRepo(t)
	ctx := context.Background()

	n := makeNotification("cached-notif-001", "target-001", "キャッシュ通知")
	if err := repo.AddNotificationInfo(ctx, n); err != nil {
		t.Fatalf("AddNotificationInfo failed: %v", err)
	}

	// 以前ここは「キャッシュ実装は直接のAdd+Getでは書いた記録を返さない」と書いて
	// GetRepName が空でないことだけを見ていたが、返らなかったのは仕様ではなく
	// GetNotification のバインドずれ（queryArgs に repName を積んでいて
	// WHERE の ID に "notification" が入っていた）が原因だった。
	// 他のキャッシュ実装（TestCachedReKyou_AddAndGet 等）と同じく書いた記録が返ることを確認する。
	got, err := repo.GetNotification(ctx, "cached-notif-001", nil)
	if err != nil {
		t.Fatalf("GetNotification failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetNotification returned nil")
	}
	if got.TargetID != "target-001" {
		t.Errorf("TargetID = %q, want %q", got.TargetID, "target-001")
	}
	if got.Content != "キャッシュ通知" {
		t.Errorf("Content = %q, want %q", got.Content, "キャッシュ通知")
	}
}

// 通知を更新すると、GetNotification は最新版を返し、
// GetNotificationHistories は両方のバージョンを返す。
func TestCachedNotification_UpdateReturnsLatest(t *testing.T) {
	repo := newCachedNotificationRepo(t)
	ctx := context.Background()

	n := makeNotification("cached-notif-002", "target-002", "更新前")
	if err := repo.AddNotificationInfo(ctx, n); err != nil {
		t.Fatalf("AddNotificationInfo failed: %v", err)
	}

	updated := n
	updated.Content = "更新後"
	updated.UpdateTime = n.UpdateTime.Add(time.Minute)
	if err := repo.AddNotificationInfo(ctx, updated); err != nil {
		t.Fatalf("AddNotificationInfo (update) failed: %v", err)
	}

	got, err := repo.GetNotification(ctx, "cached-notif-002", nil)
	if err != nil {
		t.Fatalf("GetNotification failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetNotification returned nil")
	}
	if got.Content != "更新後" {
		t.Errorf("Content = %q, want %q（更新前のバージョンが返っている）", got.Content, "更新後")
	}

	histories, err := repo.GetNotificationHistories(ctx, "cached-notif-002")
	if err != nil {
		t.Fatalf("GetNotificationHistories failed: %v", err)
	}
	if len(histories) != 2 {
		t.Errorf("履歴の件数 = %d, want 2: %+v", len(histories), histories)
	}
}

// キャッシュ実装の読み取り関数5つでも作成・更新の欄6つが入れ替わらない（実 rep と同じ入れ替わりがあった）。
func TestCachedNotification_AuditFieldsRoundTrip(t *testing.T) {
	assertNotificationAuditFieldsRoundTripOnAllReads(t, newCachedNotificationRepo(t))
}

// 再構築（UpdateCache が実 rep から全バージョンを読んでキャッシュへ入れ直す）経路でも作成・更新の欄が入れ替わらない。
// 実 rep とキャッシュ実装の読み取りが両方入れ替わっていた間は、この経路だけ入れ替わりが打ち消し合って正しく見えていた。
// 片方だけ直す・再構築側の INSERT の列順を崩すと、ここで入れ替わる。
func TestCachedNotification_AuditFieldsRoundTripThroughRebuild(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempNotificationRepo(t)
	repo, err := NewNotificationRepositoryCachedSQLite3Impl(ctx, baseRepo, openMemoryDB(t), &sync.RWMutex{}, "NOTIFICATION_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached notification repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })

	n := makeNotificationWithDistinctAuditFields("cached-notif-rebuild", "target-rebuild", "再構築経由")
	if err := baseRepo.AddNotificationInfo(ctx, n); err != nil {
		t.Fatalf("AddNotificationInfo (base) failed: %v", err)
	}
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	got, err := repo.GetNotification(ctx, n.ID, nil)
	if err != nil {
		t.Fatalf("GetNotification failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetNotification returned nil（再構築でキャッシュへ入っていない）")
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(n), auditFieldsOf(got))
}

// ===========================================================================
// Cached Repository Tests — ReKyou
// ===========================================================================

func TestCachedReKyou_AddAndGet(t *testing.T) {
	repo := newCachedReKyouRepo(t)
	ctx := context.Background()

	rk := makeReKyou("cached-rekyou-001", "target-001")
	if err := repo.AddReKyouInfo(ctx, rk); err != nil {
		t.Fatalf("AddReKyouInfo failed: %v", err)
	}

	got, err := repo.GetReKyou(ctx, "cached-rekyou-001", nil)
	if err != nil {
		t.Fatalf("GetReKyou failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetReKyou returned nil")
	}
	if got.TargetID != "target-001" {
		t.Errorf("TargetID = %q, want %q", got.TargetID, "target-001")
	}
	if got.RepName != "rekyou" {
		t.Errorf("RepName = %q, want %q", got.RepName, "rekyou")
	}
}

// キャッシュ実装の読み取り関数7つでも作成・更新の欄6つが入れ替わらない（実 rep と同じ入れ替わりがあった）。
func TestCachedReKyou_AuditFieldsRoundTrip(t *testing.T) {
	assertReKyouAuditFieldsRoundTripOnAllReads(t, newCachedReKyouRepo(t))
}

// 再構築（UpdateCache が実 rep から全件を読んでキャッシュへ入れ直す）経路でも作成・更新の欄が入れ替わらない。
// 実 rep とキャッシュ実装の読み取りが両方入れ替わっていた間は、この経路だけ入れ替わりが打ち消し合って正しく見えていた。
// 片方だけ直す・再構築側の INSERT の列順を崩すと、ここで入れ替わる。
func TestCachedReKyou_AuditFieldsRoundTripThroughRebuild(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempReKyouRepo(t, nil)
	repo, err := NewReKyouRepositoryCachedSQLite3Impl(ctx, baseRepo, nil, openMemoryDB(t), &sync.RWMutex{}, "REKYOU_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached rekyou repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })

	rk := makeReKyouWithDistinctAuditFields("cached-rekyou-rebuild", "target-rebuild")
	if err := baseRepo.AddReKyouInfo(ctx, rk); err != nil {
		t.Fatalf("AddReKyouInfo (base) failed: %v", err)
	}
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	got, err := repo.GetReKyou(ctx, rk.ID, nil)
	if err != nil {
		t.Fatalf("GetReKyou failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetReKyou returned nil（再構築でキャッシュへ入っていない）")
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(rk), auditFieldsOf(got))
}

// ===========================================================================
// Temp Repository Tests — Kmemo
// ===========================================================================

func TestTempKmemo_AddAndGetByTXID(t *testing.T) {
	repo := newKmemoTempRepo(t)
	ctx := context.Background()

	k := makeKmemo("temp-kmemo-001", "一時メモ")
	if err := repo.AddKmemoInfo(ctx, k, "tx-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	kmemos, err := repo.GetKmemosByTXID(ctx, "tx-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKmemosByTXID failed: %v", err)
	}
	if len(kmemos) != 1 {
		t.Fatalf("expected 1 kmemo, got %d", len(kmemos))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(k), auditFieldsOf(kmemos[0]))
	if kmemos[0].ID != "temp-kmemo-001" {
		t.Errorf("ID = %q, want %q", kmemos[0].ID, "temp-kmemo-001")
	}
	if kmemos[0].Content != "一時メモ" {
		t.Errorf("Content = %q, want %q", kmemos[0].Content, "一時メモ")
	}
}

func TestTempKmemo_DeleteByTXID(t *testing.T) {
	repo := newKmemoTempRepo(t)
	ctx := context.Background()

	k := makeKmemo("temp-kmemo-del", "削除テスト")
	if err := repo.AddKmemoInfo(ctx, k, "tx-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	kmemos, err := repo.GetKmemosByTXID(ctx, "tx-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKmemosByTXID failed: %v", err)
	}
	if len(kmemos) != 0 {
		t.Errorf("expected 0 kmemos after delete, got %d", len(kmemos))
	}
}

func TestTempKmemo_MultipleTXIDs(t *testing.T) {
	repo := newKmemoTempRepo(t)
	ctx := context.Background()

	k1 := makeKmemo("temp-kmemo-a", "メモA")
	k2 := makeKmemo("temp-kmemo-b", "メモB")
	if err := repo.AddKmemoInfo(ctx, k1, "tx-aaa", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}
	if err := repo.AddKmemoInfo(ctx, k2, "tx-bbb", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	aResults, err := repo.GetKmemosByTXID(ctx, "tx-aaa", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKmemosByTXID tx-aaa failed: %v", err)
	}
	if len(aResults) != 1 {
		t.Errorf("tx-aaa: expected 1 kmemo, got %d", len(aResults))
	}

	bResults, err := repo.GetKmemosByTXID(ctx, "tx-bbb", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKmemosByTXID tx-bbb failed: %v", err)
	}
	if len(bResults) != 1 {
		t.Errorf("tx-bbb: expected 1 kmemo, got %d", len(bResults))
	}

	if len(aResults) > 0 && aResults[0].ID != "temp-kmemo-a" {
		t.Errorf("tx-aaa returned wrong ID: %q", aResults[0].ID)
	}
	if len(bResults) > 0 && bResults[0].ID != "temp-kmemo-b" {
		t.Errorf("tx-bbb returned wrong ID: %q", bResults[0].ID)
	}
}

// ===========================================================================
// Temp Repository Tests — Mi
// ===========================================================================

func TestTempMi_AddAndGetByTXID(t *testing.T) {
	repo := newMiTempRepo(t)
	ctx := context.Background()

	mi := makeMi("temp-mi-001", "一時タスク")
	if err := repo.AddMiInfo(ctx, mi, "tx-mi-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}

	mis, err := repo.GetMisByTXID(ctx, "tx-mi-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetMisByTXID failed: %v", err)
	}
	if len(mis) != 1 {
		t.Fatalf("expected 1 mi, got %d", len(mis))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(mi), auditFieldsOf(mis[0]))
	if mis[0].Title != "一時タスク" {
		t.Errorf("Title = %q, want %q", mis[0].Title, "一時タスク")
	}
}

func TestTempMi_DeleteByTXID(t *testing.T) {
	repo := newMiTempRepo(t)
	ctx := context.Background()

	mi := makeMi("temp-mi-del", "削除タスク")
	if err := repo.AddMiInfo(ctx, mi, "tx-mi-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-mi-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	mis, err := repo.GetMisByTXID(ctx, "tx-mi-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetMisByTXID failed: %v", err)
	}
	if len(mis) != 0 {
		t.Errorf("expected 0 mis after delete, got %d", len(mis))
	}
}

// ===========================================================================
// Temp Repository Tests — Tag
// ===========================================================================

func TestTempTag_AddAndGetByTXID(t *testing.T) {
	repo := newTagTempRepo(t)
	ctx := context.Background()

	tag := makeTag("temp-tag-001", "target-001", "一時タグ")
	if err := repo.AddTagInfo(ctx, tag, "tx-tag-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTagInfo failed: %v", err)
	}

	tags, err := repo.GetTagsByTXID(ctx, "tx-tag-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTagsByTXID failed: %v", err)
	}
	if len(tags) != 1 {
		t.Fatalf("expected 1 tag, got %d", len(tags))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(tag), auditFieldsOf(tags[0]))
	if tags[0].Tag != "一時タグ" {
		t.Errorf("Tag = %q, want %q", tags[0].Tag, "一時タグ")
	}
}

func TestTempTag_DeleteByTXID(t *testing.T) {
	repo := newTagTempRepo(t)
	ctx := context.Background()

	tag := makeTag("temp-tag-del", "target-001", "削除タグ")
	if err := repo.AddTagInfo(ctx, tag, "tx-tag-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTagInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-tag-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	tags, err := repo.GetTagsByTXID(ctx, "tx-tag-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTagsByTXID failed: %v", err)
	}
	if len(tags) != 0 {
		t.Errorf("expected 0 tags after delete, got %d", len(tags))
	}
}

// ===========================================================================
// Temp Repository Tests — TimeIs
// ===========================================================================

func TestTempTimeIs_AddAndGetByTXID(t *testing.T) {
	repo := newTimeIsTempRepo(t)
	ctx := context.Background()

	ti := makeTimeIs("temp-timeis-001", "一時時間")
	if err := repo.AddTimeIsInfo(ctx, ti, "tx-ti-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTimeIsInfo failed: %v", err)
	}

	timeiss, err := repo.GetTimeIssByTXID(ctx, "tx-ti-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTimeIssByTXID failed: %v", err)
	}
	if len(timeiss) != 1 {
		t.Fatalf("expected 1 timeis, got %d", len(timeiss))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(ti), auditFieldsOf(timeiss[0]))
	if timeiss[0].Title != "一時時間" {
		t.Errorf("Title = %q, want %q", timeiss[0].Title, "一時時間")
	}
}

func TestTempTimeIs_DeleteByTXID(t *testing.T) {
	repo := newTimeIsTempRepo(t)
	ctx := context.Background()

	ti := makeTimeIs("temp-timeis-del", "削除時間")
	if err := repo.AddTimeIsInfo(ctx, ti, "tx-ti-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTimeIsInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-ti-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	timeiss, err := repo.GetTimeIssByTXID(ctx, "tx-ti-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTimeIssByTXID failed: %v", err)
	}
	if len(timeiss) != 0 {
		t.Errorf("expected 0 timeiss after delete, got %d", len(timeiss))
	}
}

// ===========================================================================
// Temp Repository Tests — KC
// ===========================================================================

func TestTempKC_AddAndGetByTXID(t *testing.T) {
	repo := newKCTempRepo(t)
	ctx := context.Background()

	kc := makeKC("temp-kc-001", "一時カウンタ", 99.0)
	if err := repo.AddKCInfo(ctx, kc, "tx-kc-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKCInfo failed: %v", err)
	}

	kcs, err := repo.GetKCsByTXID(ctx, "tx-kc-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKCsByTXID failed: %v", err)
	}
	if len(kcs) != 1 {
		t.Fatalf("expected 1 kc, got %d", len(kcs))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(kc), auditFieldsOf(kcs[0]))
	if kcs[0].ID != "temp-kc-001" {
		t.Errorf("ID = %q, want %q", kcs[0].ID, "temp-kc-001")
	}
}

func TestTempKC_DeleteByTXID(t *testing.T) {
	repo := newKCTempRepo(t)
	ctx := context.Background()

	kc := makeKC("temp-kc-del", "削除カウンタ", 1.0)
	if err := repo.AddKCInfo(ctx, kc, "tx-kc-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddKCInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-kc-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	kcs, err := repo.GetKCsByTXID(ctx, "tx-kc-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetKCsByTXID failed: %v", err)
	}
	if len(kcs) != 0 {
		t.Errorf("expected 0 kcs after delete, got %d", len(kcs))
	}
}

// ===========================================================================
// Temp Repository Tests — Nlog
// ===========================================================================

func TestTempNlog_AddAndGetByTXID(t *testing.T) {
	repo := newNlogTempRepo(t)
	ctx := context.Background()

	n := makeNlog("temp-nlog-001", "一時経費", "テスト店", 2000.0)
	if err := repo.AddNlogInfo(ctx, n, "tx-nlog-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddNlogInfo failed: %v", err)
	}

	nlogs, err := repo.GetNlogsByTXID(ctx, "tx-nlog-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetNlogsByTXID failed: %v", err)
	}
	if len(nlogs) != 1 {
		t.Fatalf("expected 1 nlog, got %d", len(nlogs))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(n), auditFieldsOf(nlogs[0]))
	if nlogs[0].ID != "temp-nlog-001" {
		t.Errorf("ID = %q, want %q", nlogs[0].ID, "temp-nlog-001")
	}
}

func TestTempNlog_DeleteByTXID(t *testing.T) {
	repo := newNlogTempRepo(t)
	ctx := context.Background()

	n := makeNlog("temp-nlog-del", "削除経費", "テスト店", 500.0)
	if err := repo.AddNlogInfo(ctx, n, "tx-nlog-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddNlogInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-nlog-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	nlogs, err := repo.GetNlogsByTXID(ctx, "tx-nlog-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetNlogsByTXID failed: %v", err)
	}
	if len(nlogs) != 0 {
		t.Errorf("expected 0 nlogs after delete, got %d", len(nlogs))
	}
}

// ===========================================================================
// Temp Repository Tests — URLog
// ===========================================================================

func TestTempURLog_AddAndGetByTXID(t *testing.T) {
	repo := newURLogTempRepo(t)
	ctx := context.Background()

	u := makeURLog("temp-urlog-001", "https://example.com", "一時ブックマーク")
	if err := repo.AddURLogInfo(ctx, u, "tx-urlog-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddURLogInfo failed: %v", err)
	}

	urlogs, err := repo.GetURLogsByTXID(ctx, "tx-urlog-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetURLogsByTXID failed: %v", err)
	}
	if len(urlogs) != 1 {
		t.Fatalf("expected 1 urlog, got %d", len(urlogs))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(u), auditFieldsOf(urlogs[0]))
	if urlogs[0].ID != "temp-urlog-001" {
		t.Errorf("ID = %q, want %q", urlogs[0].ID, "temp-urlog-001")
	}
}

func TestTempURLog_DeleteByTXID(t *testing.T) {
	repo := newURLogTempRepo(t)
	ctx := context.Background()

	u := makeURLog("temp-urlog-del", "https://del.example.com", "削除URL")
	if err := repo.AddURLogInfo(ctx, u, "tx-urlog-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddURLogInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-urlog-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	urlogs, err := repo.GetURLogsByTXID(ctx, "tx-urlog-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetURLogsByTXID failed: %v", err)
	}
	if len(urlogs) != 0 {
		t.Errorf("expected 0 urlogs after delete, got %d", len(urlogs))
	}
}

// ===========================================================================
// Temp Repository Tests — Lantana
// ===========================================================================

func TestTempLantana_AddAndGetByTXID(t *testing.T) {
	repo := newLantanaTempRepo(t)
	ctx := context.Background()

	l := makeLantana("temp-lantana-001", 8)
	if err := repo.AddLantanaInfo(ctx, l, "tx-lantana-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddLantanaInfo failed: %v", err)
	}

	lantanas, err := repo.GetLantanasByTXID(ctx, "tx-lantana-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetLantanasByTXID failed: %v", err)
	}
	if len(lantanas) != 1 {
		t.Fatalf("expected 1 lantana, got %d", len(lantanas))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(l), auditFieldsOf(lantanas[0]))
	if lantanas[0].Mood != 8 {
		t.Errorf("Mood = %d, want 8", lantanas[0].Mood)
	}
}

func TestTempLantana_DeleteByTXID(t *testing.T) {
	repo := newLantanaTempRepo(t)
	ctx := context.Background()

	l := makeLantana("temp-lantana-del", 3)
	if err := repo.AddLantanaInfo(ctx, l, "tx-lantana-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddLantanaInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-lantana-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	lantanas, err := repo.GetLantanasByTXID(ctx, "tx-lantana-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetLantanasByTXID failed: %v", err)
	}
	if len(lantanas) != 0 {
		t.Errorf("expected 0 lantanas after delete, got %d", len(lantanas))
	}
}

// ===========================================================================
// Temp Repository Tests — Text
// ===========================================================================

func TestTempText_AddAndGetByTXID(t *testing.T) {
	repo := newTextTempRepo(t)
	ctx := context.Background()

	txt := makeText("temp-text-001", "target-001", "一時テキスト")
	if err := repo.AddTextInfo(ctx, txt, "tx-text-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTextInfo failed: %v", err)
	}

	texts, err := repo.GetTextsByTXID(ctx, "tx-text-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTextsByTXID failed: %v", err)
	}
	if len(texts) != 1 {
		t.Fatalf("expected 1 text, got %d", len(texts))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(txt), auditFieldsOf(texts[0]))
	if texts[0].Text != "一時テキスト" {
		t.Errorf("Text = %q, want %q", texts[0].Text, "一時テキスト")
	}
}

func TestTempText_DeleteByTXID(t *testing.T) {
	repo := newTextTempRepo(t)
	ctx := context.Background()

	txt := makeText("temp-text-del", "target-001", "削除テキスト")
	if err := repo.AddTextInfo(ctx, txt, "tx-text-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddTextInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-text-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	texts, err := repo.GetTextsByTXID(ctx, "tx-text-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetTextsByTXID failed: %v", err)
	}
	if len(texts) != 0 {
		t.Errorf("expected 0 texts after delete, got %d", len(texts))
	}
}

// ===========================================================================
// Temp Repository Tests — Notification
// ===========================================================================

func TestTempNotification_AddAndGetByTXID(t *testing.T) {
	repo := newNotificationTempRepo(t)
	ctx := context.Background()

	n := makeNotification("temp-notif-001", "target-001", "一時通知")
	if err := repo.AddNotificationInfo(ctx, n, "tx-notif-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddNotificationInfo failed: %v", err)
	}

	notifs, err := repo.GetNotificationsByTXID(ctx, "tx-notif-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetNotificationsByTXID failed: %v", err)
	}
	if len(notifs) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifs))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(n), auditFieldsOf(notifs[0]))
	if notifs[0].Content != "一時通知" {
		t.Errorf("Content = %q, want %q", notifs[0].Content, "一時通知")
	}
}

func TestTempNotification_DeleteByTXID(t *testing.T) {
	repo := newNotificationTempRepo(t)
	ctx := context.Background()

	n := makeNotification("temp-notif-del", "target-001", "削除通知")
	if err := repo.AddNotificationInfo(ctx, n, "tx-notif-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddNotificationInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-notif-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	notifs, err := repo.GetNotificationsByTXID(ctx, "tx-notif-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetNotificationsByTXID failed: %v", err)
	}
	if len(notifs) != 0 {
		t.Errorf("expected 0 notifications after delete, got %d", len(notifs))
	}
}

// ===========================================================================
// Temp Repository Tests — ReKyou
// ===========================================================================

func TestTempReKyou_AddAndGetByTXID(t *testing.T) {
	repo := newReKyouTempRepo(t)
	ctx := context.Background()

	rk := makeReKyou("temp-rekyou-001", "target-001")
	if err := repo.AddReKyouInfo(ctx, rk, "tx-rk-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddReKyouInfo failed: %v", err)
	}

	rekyous, err := repo.GetReKyousByTXID(ctx, "tx-rk-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetReKyousByTXID failed: %v", err)
	}
	if len(rekyous) != 1 {
		t.Fatalf("expected 1 rekyou, got %d", len(rekyous))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(rk), auditFieldsOf(rekyous[0]))
	if rekyous[0].TargetID != "target-001" {
		t.Errorf("TargetID = %q, want %q", rekyous[0].TargetID, "target-001")
	}
}

func TestTempReKyou_DeleteByTXID(t *testing.T) {
	repo := newReKyouTempRepo(t)
	ctx := context.Background()

	rk := makeReKyou("temp-rekyou-del", "target-001")
	if err := repo.AddReKyouInfo(ctx, rk, "tx-rk-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddReKyouInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-rk-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	rekyous, err := repo.GetReKyousByTXID(ctx, "tx-rk-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetReKyousByTXID failed: %v", err)
	}
	if len(rekyous) != 0 {
		t.Errorf("expected 0 rekyous after delete, got %d", len(rekyous))
	}
}

// TestCachedTag_OnlyLatestVersionIsVisible は、--cache_in_memory=true (デフォルト) で実際に使われる
// キャッシュ実装のリポジトリでも、IDごとの最新版だけが見えることを確認する。
// この構成では全タグrepが1つのキャッシュDBにまとめられるので、
// 別repに新しいバージョンがあるケースもここで解決される
func TestCachedTag_OnlyLatestVersionIsVisible(t *testing.T) {
	repo := newCachedTagRepo(t)
	ctx := context.Background()

	renamedOld := makeTag("cached-tag-renamed", "cached-target", "なきさ")
	renamedNew := makeTag("cached-tag-renamed", "cached-target", "なぎさ")
	renamedNew.UpdateTime = renamedOld.UpdateTime.Add(1 * time.Minute)

	deletedOld := makeTag("cached-tag-deleted", "cached-target-2", "削除されるタグ")
	deletedNew := makeTag("cached-tag-deleted", "cached-target-2", "削除されるタグ")
	deletedNew.UpdateTime = deletedOld.UpdateTime.Add(1 * time.Minute)
	deletedNew.IsDeleted = true

	for _, tag := range []Tag{renamedOld, renamedNew, deletedOld, deletedNew} {
		if err := repo.AddTagInfo(ctx, tag); err != nil {
			t.Fatalf("AddTagInfo failed: %v", err)
		}
	}

	names, err := repo.GetAllTagNames(ctx)
	if err != nil {
		t.Fatalf("GetAllTagNames failed: %v", err)
	}
	nameSet := map[string]struct{}{}
	for _, name := range names {
		nameSet[name] = struct{}{}
	}
	if _, exist := nameSet["なぎさ"]; !exist {
		t.Errorf("tag name %q should be returned, got %v", "なぎさ", names)
	}
	for _, notWant := range []string{"なきさ", "削除されるタグ"} {
		if _, exist := nameSet[notWant]; exist {
			t.Errorf("tag name %q should not be returned, got %v", notWant, names)
		}
	}

	oldNameTags, err := repo.GetTagsByTagName(ctx, "なきさ")
	if err != nil {
		t.Fatalf("GetTagsByTagName failed: %v", err)
	}
	if len(oldNameTags) != 0 {
		t.Errorf("expected 0 tags for renamed-away name 'なきさ', got %d", len(oldNameTags))
	}

	newNameTags, err := repo.GetTagsByTagName(ctx, "なぎさ")
	if err != nil {
		t.Fatalf("GetTagsByTagName failed: %v", err)
	}
	if len(newNameTags) != 1 {
		t.Errorf("expected 1 tag for 'なぎさ', got %d", len(newNameTags))
	}

	got, err := repo.GetTag(ctx, "cached-tag-renamed", nil)
	if err != nil {
		t.Fatalf("GetTag failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetTag returned nil")
	}
	if got.Tag != "なぎさ" {
		t.Errorf("Tag = %q, want %q (latest version)", got.Tag, "なぎさ")
	}

	oldUpdateTime := renamedOld.UpdateTime
	gotOld, err := repo.GetTag(ctx, "cached-tag-renamed", &oldUpdateTime)
	if err != nil {
		t.Fatalf("GetTag with update time failed: %v", err)
	}
	if gotOld == nil {
		t.Fatal("GetTag with update time returned nil")
	}
	if gotOld.Tag != "なきさ" {
		t.Errorf("Tag = %q, want %q (specified version)", gotOld.Tag, "なきさ")
	}

	// IDごとの最新版のみ。IS_DELETEDは全repを通して最新版を決めたあとに判定する設計なので
	// ここでは削除済みも返る
	allTags, err := repo.GetAllTags(ctx)
	if err != nil {
		t.Fatalf("GetAllTags failed: %v", err)
	}
	if len(allTags) != 2 {
		t.Fatalf("expected 2 tags (latest version only), got %d: %v", len(allTags), allTags)
	}
	for _, tag := range allTags {
		if tag.Tag == "なきさ" {
			t.Errorf("renamed-away version should not be returned: %v", tag)
		}
	}
}

// ===========================================================================
// MiReKyou Repository Tests — Cached / Temp
// ===========================================================================

func newCachedMiReKyouRepo(t *testing.T) MiReKyouRepository {
	t.Helper()
	ctx := context.Background()
	baseRepo := newTempMiReKyouRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewMiReKyouRepositoryCachedSQLite3Impl(ctx, baseRepo, nil, cacheDB, m, "MIREKYOU_CACHE")
	if err != nil {
		t.Fatalf("failed to create cached mirekyou repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	return repo
}

func newMiReKyouTempRepo(t *testing.T) MiReKyouTempRepository {
	t.Helper()
	ctx := context.Background()
	db := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewMiReKyouTempRepositorySQLite3Impl(ctx, db, m)
	if err != nil {
		t.Fatalf("failed to create mirekyou temp repo: %v", err)
	}
	return repo
}

func TestCachedMiReKyou_AddAndFind(t *testing.T) {
	repo := newCachedMiReKyouRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("cached-mirekyou-001", "target-001")
	mirekyou.BoardName = "work"
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	mirekyous, err := repo.FindMiReKyou(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindMiReKyou failed: %v", err)
	}
	found := false
	for _, m := range mirekyous {
		if m.ID == "cached-mirekyou-001" {
			found = true
			if m.TargetID != "target-001" {
				t.Errorf("TargetID = %q, want %q", m.TargetID, "target-001")
			}
			if m.BoardName != "work" {
				t.Errorf("BoardName = %q, want %q", m.BoardName, "work")
			}
		}
	}
	if !found {
		t.Error("追加したMiReKyouがキャッシュから引けない")
	}
}

// TestCachedMiReKyou_OnlyLatestVersionIsVisible はキャッシュがID毎の最新版だけを持つことを確認する。
func TestCachedMiReKyou_OnlyLatestVersionIsVisible(t *testing.T) {
	repo := newCachedMiReKyouRepo(t)
	ctx := context.Background()

	m1 := makeMiReKyou("cached-mirekyou-ver", "target-ver")
	m1.BoardName = "old"
	if err := repo.AddMiReKyouInfo(ctx, m1); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	m2 := makeMiReKyou("cached-mirekyou-ver", "target-ver")
	m2.BoardName = "new"
	m2.UpdateTime = m2.UpdateTime.Add(time.Hour)
	if err := repo.AddMiReKyouInfo(ctx, m2); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	// FindMiReKyouはMiのFindMiと同じく種類（作成・期限など）ごとに行を返すので、
	// 同一IDで複数行返ること自体は正しい。すべてが最新版であることを確認する
	mirekyous, err := repo.FindMiReKyou(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindMiReKyou failed: %v", err)
	}
	ids := map[string]bool{}
	for _, m := range mirekyous {
		ids[m.ID] = true
		if m.ID != "cached-mirekyou-ver" {
			continue
		}
		if m.BoardName != "new" {
			t.Errorf("BoardName = %q, want %q (古いバージョンがキャッシュに残っている)", m.BoardName, "new")
		}
	}
	if len(ids) != 1 {
		t.Errorf("expected 1 unique cached id, got %d", len(ids))
	}
}

func TestCachedMiReKyou_UpdateCacheRebuildsFromUnderlyingRep(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempMiReKyouRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewMiReKyouRepositoryCachedSQLite3Impl(ctx, baseRepo, nil, cacheDB, m, "MIREKYOU_CACHE_REBUILD")
	if err != nil {
		t.Fatalf("failed to create cached mirekyou repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })

	// 下層リポジトリへ直接書いてからキャッシュを更新する
	mirekyou := makeMiReKyou("rebuild-mirekyou-001", "target-rebuild")
	if err := baseRepo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	mirekyous, err := repo.GetMiReKyousAllLatest(ctx)
	if err != nil {
		t.Fatalf("GetMiReKyousAllLatest failed: %v", err)
	}
	if len(mirekyous) != 1 || mirekyous[0].ID != "rebuild-mirekyou-001" {
		t.Errorf("キャッシュ更新後に下層の内容が反映されていない: %+v", mirekyous)
	}
}

func TestTempMiReKyou_AddAndGetByTXID(t *testing.T) {
	repo := newMiReKyouTempRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("temp-mirekyou-001", "target-001")
	if err := repo.AddMiReKyouInfo(ctx, mirekyou, "tx-mrk-001", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	mirekyous, err := repo.GetMiReKyousByTXID(ctx, "tx-mrk-001", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetMiReKyousByTXID failed: %v", err)
	}
	if len(mirekyous) != 1 {
		t.Fatalf("expected 1 mirekyou, got %d", len(mirekyous))
	}
	assertAuditFieldsRoundTrip(t, auditFieldsOf(mirekyou), auditFieldsOf(mirekyous[0]))
	if mirekyous[0].TargetID != "target-001" {
		t.Errorf("TargetID = %q, want %q", mirekyous[0].TargetID, "target-001")
	}
}

func TestTempMiReKyou_DeleteByTXID(t *testing.T) {
	repo := newMiReKyouTempRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("temp-mirekyou-del", "target-001")
	if err := repo.AddMiReKyouInfo(ctx, mirekyou, "tx-mrk-del", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	if err := repo.DeleteByTXID(ctx, "tx-mrk-del", "user-001", "device-001"); err != nil {
		t.Fatalf("DeleteByTXID failed: %v", err)
	}

	mirekyous, err := repo.GetMiReKyousByTXID(ctx, "tx-mrk-del", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetMiReKyousByTXID failed: %v", err)
	}
	if len(mirekyous) != 0 {
		t.Errorf("expected 0 mirekyous after delete, got %d", len(mirekyous))
	}
}

// TestTempMiReKyou_TXIDIsolation は別TXのデータが混ざらないことを確認する。
func TestTempMiReKyou_TXIDIsolation(t *testing.T) {
	repo := newMiReKyouTempRepo(t)
	ctx := context.Background()

	m1 := makeMiReKyou("temp-mirekyou-tx1", "target-tx1")
	if err := repo.AddMiReKyouInfo(ctx, m1, "tx-a", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	m2 := makeMiReKyou("temp-mirekyou-tx2", "target-tx2")
	if err := repo.AddMiReKyouInfo(ctx, m2, "tx-b", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	mirekyous, err := repo.GetMiReKyousByTXID(ctx, "tx-a", "user-001", "device-001")
	if err != nil {
		t.Fatalf("GetMiReKyousByTXID failed: %v", err)
	}
	if len(mirekyous) != 1 || mirekyous[0].ID != "temp-mirekyou-tx1" {
		t.Errorf("別TXのMiReKyouが混ざっている: %+v", mirekyous)
	}
}

// TestCachedNotification_UpdateCacheRebuildsFromUnderlyingRep は、下層に通知が
// 1件でもある状態でキャッシュ更新が成功することを確認する。
//
// キャッシュ再構築のINSERTは列とプレースホルダが15個あるのに、
// 引数配列に REP_NAME (12番目) だけが無く14個しか渡していなかった。
// このためキャッシュ更新が "missing argument with index 15" で必ず失敗し、
// GkillRepositories.UpdateCache はそこで return err するので、
// 通知を1件でも持つユーザーはキャッシュ更新が丸ごと失敗していた
// (fsnotify契機・クライアントからの更新要求の両方)。
// 通知が0件のユーザーではループに入らないため潜在化していた。
func TestCachedNotification_UpdateCacheRebuildsFromUnderlyingRep(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempNotificationRepo(t)
	cacheDB := openMemoryDB(t)
	m := &sync.RWMutex{}
	repo, err := NewNotificationRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, m, "NOTIFICATION_CACHE_REBUILD")
	if err != nil {
		t.Fatalf("failed to create cached notification repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })

	// 下層リポジトリへ直接書いてからキャッシュを更新する
	notification := makeNotification("rebuild-notif-001", "target-rebuild", "キャッシュ再構築テスト")
	if err := baseRepo.AddNotificationInfo(ctx, notification); err != nil {
		t.Fatalf("AddNotificationInfo failed: %v", err)
	}

	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	got, err := repo.GetNotification(ctx, "rebuild-notif-001", nil)
	if err != nil {
		t.Fatalf("GetNotification failed: %v", err)
	}
	if got == nil {
		t.Fatal("キャッシュ更新後に下層の内容が反映されていない")
	}
	if got.Content != "キャッシュ再構築テスト" {
		t.Errorf("Content = %q, want %q", got.Content, "キャッシュ再構築テスト")
	}
	// REP_NAME が欠けたまま通っていないこと
	if got.RepName == "" {
		t.Error("RepName がキャッシュに保存されていない")
	}
}

// Mi の一時 rep は GetKyousByTXID を実装しない（Mi には Kyou に要る単一の関連時刻が無い）。
// 呼ばれたら SQL を発行せず名前付きのエラーで返す。commit_tx が使うのは GetMisByTXID だけ。
func TestTempMi_GetKyousByTXIDIsUnsupported(t *testing.T) {
	repo := newMiTempRepo(t)
	ctx := context.Background()
	if err := repo.AddMiInfo(ctx, makeMi("temp-mi-kyou", "一時タスク"), "tx-mi-kyou", "user-001", "device-001"); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}
	kyous, err := repo.GetKyousByTXID(ctx, "tx-mi-kyou", "user-001", "device-001")
	if !errors.Is(err, ErrMiTempGetKyousByTXIDUnsupported) {
		t.Fatalf("GetKyousByTXID error = %v, want ErrMiTempGetKyousByTXIDUnsupported", err)
	}
	if kyous != nil {
		t.Errorf("GetKyousByTXID kyous = %v, want nil", kyous)
	}
	// 本来の経路はそのまま動く
	mis, err := repo.GetMisByTXID(ctx, "tx-mi-kyou", "user-001", "device-001")
	if err != nil || len(mis) != 1 {
		t.Fatalf("GetMisByTXID = %v, %v; want 1 mi", mis, err)
	}
}
