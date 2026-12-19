package reps

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// newTempMiReKyouRepo creates a MiReKyouRepository backed by a temp SQLite3 file.
// GkillRepositoriesはnilを渡す。ターゲット解決はリポジトリ横断の処理なので、
// 単体テストではスキップされる（すべて通る）。
func newTempMiReKyouRepo(t *testing.T) MiReKyouRepository {
	t.Helper()
	dir := t.TempDir()
	repo, err := NewMiReKyouRepositorySQLite3Impl(context.Background(), filepath.Join(dir, "mirekyou.db"), true, nil)
	if err != nil {
		t.Fatalf("failed to create mirekyou repo: %v", err)
	}
	t.Cleanup(func() { repo.Close(context.Background()) })
	return repo
}

func makeMiReKyou(id, targetID string) MiReKyou {
	now := testTime()
	return MiReKyou{
		IsDeleted:    false,
		ID:           id,
		TargetID:     targetID,
		DataType:     "mirekyou_create",
		IsChecked:    false,
		BoardName:    "default",
		CreateTime:   now,
		CreateApp:    "test_app",
		CreateDevice: "test_device",
		CreateUser:   "test_user",
		UpdateTime:   now,
		UpdateApp:    "test_app",
		UpdateUser:   "test_user",
		UpdateDevice: "test_device",
	}
}

func TestMiReKyouAddAndGet(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("mirekyou-001", "target-001")
	mirekyou.IsChecked = true
	mirekyou.BoardName = "work"
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	got, err := repo.GetMiReKyou(ctx, "mirekyou-001", nil)
	if err != nil {
		t.Fatalf("GetMiReKyou failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetMiReKyou returned nil")
	}
	if got.TargetID != "target-001" {
		t.Errorf("TargetID = %q, want %q", got.TargetID, "target-001")
	}
	if got.IsChecked != true {
		t.Errorf("IsChecked = %v, want true", got.IsChecked)
	}
	if got.BoardName != "work" {
		t.Errorf("BoardName = %q, want %q", got.BoardName, "work")
	}
}

func TestMiReKyouAddRejectsEmptyTargetID(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("mirekyou-notarget", "")
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err == nil {
		t.Error("AddMiReKyouInfo with empty target id should fail")
	}
}

func TestMiReKyouFindByBoard(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	m1 := makeMiReKyou("mirekyou-w1", "target-w1")
	m1.BoardName = "work"
	m1.UpdateTime = m1.UpdateTime.Add(1 * time.Second)
	if err := repo.AddMiReKyouInfo(ctx, m1); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	m2 := makeMiReKyou("mirekyou-w2", "target-w2")
	m2.BoardName = "work"
	m2.UpdateTime = m2.UpdateTime.Add(2 * time.Second)
	if err := repo.AddMiReKyouInfo(ctx, m2); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	m3 := makeMiReKyou("mirekyou-p1", "target-p1")
	m3.BoardName = "personal"
	m3.UpdateTime = m3.UpdateTime.Add(3 * time.Second)
	if err := repo.AddMiReKyouInfo(ctx, m3); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	query := makeDefaultFindQuery()
	query.MiBoardName = testPtr("work")

	mirekyous, err := repo.FindMiReKyou(ctx, query)
	if err != nil {
		t.Fatalf("FindMiReKyou failed: %v", err)
	}
	workIDs := map[string]bool{}
	for _, m := range mirekyous {
		workIDs[m.ID] = true
	}
	if len(workIDs) != 2 {
		t.Errorf("expected 2 unique MiReKyou IDs with board 'work', got %d", len(workIDs))
	}
	if workIDs["mirekyou-p1"] {
		t.Error("board 'personal' の MiReKyou が board 'work' の検索に混ざっている")
	}
}

// TestMiReKyouFindKyousProjections はMiと同じ5種類のKyouが返ることを確認する。
func TestMiReKyouFindKyousProjections(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	now := testTime()
	limitTime := now.Add(24 * time.Hour)
	startTime := now.Add(1 * time.Hour)
	endTime := now.Add(2 * time.Hour)

	mirekyou := makeMiReKyou("mirekyou-proj", "target-proj")
	mirekyou.LimitTime = &limitTime
	mirekyou.EstimateStartTime = &startTime
	mirekyou.EstimateEndTime = &endTime
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	kyous, err := repo.FindKyous(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}

	dataTypes := map[string]bool{}
	for _, kyousInID := range kyous {
		for _, kyou := range kyousInID {
			dataTypes[kyou.DataType] = true
		}
	}
	for _, want := range []string{"mirekyou_create", "mirekyou_check", "mirekyou_limit", "mirekyou_start", "mirekyou_end"} {
		if !dataTypes[want] {
			t.Errorf("expected data type %q in FindKyous result, got %v", want, dataTypes)
		}
	}
}

// TestMiReKyouFindKyousWithoutOptionalTimes は日時が未設定の種類が出ないことを確認する。
func TestMiReKyouFindKyousWithoutOptionalTimes(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("mirekyou-notime", "target-notime")
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	kyous, err := repo.FindKyous(ctx, makeDefaultFindQuery())
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}

	dataTypes := map[string]bool{}
	for _, kyousInID := range kyous {
		for _, kyou := range kyousInID {
			dataTypes[kyou.DataType] = true
		}
	}
	if !dataTypes["mirekyou_create"] {
		t.Errorf("expected mirekyou_create, got %v", dataTypes)
	}
	for _, notWant := range []string{"mirekyou_limit", "mirekyou_start", "mirekyou_end"} {
		if dataTypes[notWant] {
			t.Errorf("日時未設定なのに %q が返っている", notWant)
		}
	}
}

func TestMiReKyouGetBoardNames(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	m1 := makeMiReKyou("mirekyou-bn1", "target-bn1")
	m1.BoardName = "work"
	if err := repo.AddMiReKyouInfo(ctx, m1); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	m2 := makeMiReKyou("mirekyou-bn2", "target-bn2")
	m2.BoardName = "personal"
	m2.UpdateTime = m2.UpdateTime.Add(1 * time.Second)
	if err := repo.AddMiReKyouInfo(ctx, m2); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	boards, err := repo.GetBoardNames(ctx)
	if err != nil {
		t.Fatalf("GetBoardNames failed: %v", err)
	}

	boardSet := make(map[string]bool)
	for _, b := range boards {
		boardSet[b] = true
	}
	if !boardSet["work"] {
		t.Errorf("expected board 'work' in results, got %v", boards)
	}
	if !boardSet["personal"] {
		t.Errorf("expected board 'personal' in results, got %v", boards)
	}
}

// Miと同じく、旧バージョン・削除済みのボード名をボード一覧に出さないことを確かめる
func TestMiReKyouGetBoardNames_ExcludesOldVersionAndDeleted(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	typo := makeMiReKyou("mirekyou-bn-typo", "target-bn-typo")
	typo.BoardName = "2026/07/1 09:00"
	if err := repo.AddMiReKyouInfo(ctx, typo); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	fixed := makeMiReKyou("mirekyou-bn-typo", "target-bn-typo")
	fixed.BoardName = "work"
	fixed.UpdateTime = fixed.UpdateTime.Add(1 * time.Hour)
	if err := repo.AddMiReKyouInfo(ctx, fixed); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	removed := makeMiReKyou("mirekyou-bn-removed", "target-bn-removed")
	removed.BoardName = "obsolete"
	if err := repo.AddMiReKyouInfo(ctx, removed); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	deleted := makeMiReKyou("mirekyou-bn-removed", "target-bn-removed")
	deleted.BoardName = "obsolete"
	deleted.IsDeleted = true
	deleted.UpdateTime = deleted.UpdateTime.Add(1 * time.Hour)
	if err := repo.AddMiReKyouInfo(ctx, deleted); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	boards, err := repo.GetBoardNames(ctx)
	if err != nil {
		t.Fatalf("GetBoardNames failed: %v", err)
	}
	boardSet := make(map[string]bool)
	for _, b := range boards {
		boardSet[b] = true
	}
	if boardSet["2026/07/1 09:00"] {
		t.Errorf("旧バージョンのボード名が残っている: %v", boards)
	}
	if boardSet["obsolete"] {
		t.Errorf("削除済みタスクだけのボードが残っている: %v", boards)
	}
	if !boardSet["work"] {
		t.Errorf("最新版のボード名が消えている: %v", boards)
	}
}

func TestMiReKyouGetHistories(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	m1 := makeMiReKyou("mirekyou-hist", "target-hist")
	if err := repo.AddMiReKyouInfo(ctx, m1); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	m2 := makeMiReKyou("mirekyou-hist", "target-hist")
	m2.BoardName = "updated"
	m2.UpdateTime = m2.UpdateTime.Add(time.Hour)
	if err := repo.AddMiReKyouInfo(ctx, m2); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	histories, err := repo.GetMiReKyouHistories(ctx, "mirekyou-hist")
	if err != nil {
		t.Fatalf("GetMiReKyouHistories failed: %v", err)
	}
	if len(histories) != 2 {
		t.Errorf("expected 2 history entries, got %d", len(histories))
	}

	// 最新版のみを取得すると1件になる
	latest, err := repo.GetMiReKyou(ctx, "mirekyou-hist", nil)
	if err != nil {
		t.Fatalf("GetMiReKyou failed: %v", err)
	}
	if latest == nil || latest.BoardName != "updated" {
		t.Errorf("GetMiReKyou should return the latest version, got %+v", latest)
	}
}

// GetKyou(id, nil) が「最新版」を返すことを確かめる（指摘 H-07 の水平展開）。
// ここは「単体取得は &kyous[0] を返さず slices.MaxFunc(UpdateTime) で選ぶ」規則から
// 外れた最後の2箇所のうちの1つだった（もう1箇所は mi の cached。そちらは
// get_typed_latest_version_test.go / mi_projection_preference_test.go が守る）。
func TestMiReKyouGetKyouReturnsLatestVersion(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	oldVersion := makeMiReKyou("mirekyou-getkyou-latest", "target-getkyou-latest")
	if err := repo.AddMiReKyouInfo(ctx, oldVersion); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	newVersion := makeMiReKyou("mirekyou-getkyou-latest", "target-getkyou-latest")
	newVersion.BoardName = "updated"
	newVersion.UpdateTime = oldVersion.UpdateTime.Add(time.Hour)
	if err := repo.AddMiReKyouInfo(ctx, newVersion); err != nil {
		t.Fatalf("AddMiReKyouInfo (v2) failed: %v", err)
	}

	kyou, err := repo.GetKyou(ctx, "mirekyou-getkyou-latest", nil)
	if err != nil {
		t.Fatalf("GetKyou failed: %v", err)
	}
	if kyou == nil {
		t.Fatal("GetKyou returned nil")
	}
	if !kyou.UpdateTime.Equal(newVersion.UpdateTime) {
		t.Errorf("最新版が返っていない: got UpdateTime=%v, want %v", kyou.UpdateTime, newVersion.UpdateTime)
	}

	// updateTime を指定したときは、そのバージョンが返る
	specified, err := repo.GetKyou(ctx, "mirekyou-getkyou-latest", &oldVersion.UpdateTime)
	if err != nil {
		t.Fatalf("GetKyou (updateTime指定) failed: %v", err)
	}
	if specified == nil {
		t.Fatal("バージョンを指定したのに見つからない")
	}
	if !specified.UpdateTime.Equal(oldVersion.UpdateTime) {
		t.Errorf("指定したバージョンが返っていない: got UpdateTime=%v, want %v", specified.UpdateTime, oldVersion.UpdateTime)
	}
}

// TestMiReKyouGetLatestDataRepositoryAddress はTargetIDInDataにリポスト対象が入ることを確認する。
func TestMiReKyouGetLatestDataRepositoryAddress(t *testing.T) {
	repo := newTempMiReKyouRepo(t)
	ctx := context.Background()

	mirekyou := makeMiReKyou("mirekyou-addr", "target-addr")
	if err := repo.AddMiReKyouInfo(ctx, mirekyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	addrs, err := repo.GetLatestDataRepositoryAddress(ctx, false)
	if err != nil {
		t.Fatalf("GetLatestDataRepositoryAddress failed: %v", err)
	}
	if len(addrs) != 1 {
		t.Fatalf("expected 1 address, got %d", len(addrs))
	}
	if addrs[0].TargetID != "mirekyou-addr" {
		t.Errorf("TargetID = %q, want %q", addrs[0].TargetID, "mirekyou-addr")
	}
	if addrs[0].TargetIDInData == nil || *addrs[0].TargetIDInData != "target-addr" {
		t.Errorf("TargetIDInData = %v, want %q", addrs[0].TargetIDInData, "target-addr")
	}
}

// TestMiReKyouToMi はMi検索パイプラインへ渡すための変換を確認する。
func TestMiReKyouToMi(t *testing.T) {
	now := testTime()
	limitTime := now.Add(24 * time.Hour)

	mirekyou := makeMiReKyou("mirekyou-tomi", "target-tomi")
	mirekyou.BoardName = "work"
	mirekyou.IsChecked = true
	mirekyou.LimitTime = &limitTime

	mi := mirekyou.ToMi()
	if mi.ID != mirekyou.ID {
		t.Errorf("ID = %q, want %q", mi.ID, mirekyou.ID)
	}
	if mi.Title != "" {
		t.Errorf("Title = %q, want empty (MiReKyouはタイトルを持たない)", mi.Title)
	}
	if mi.BoardName != "work" {
		t.Errorf("BoardName = %q, want %q", mi.BoardName, "work")
	}
	if !mi.IsChecked {
		t.Error("IsChecked = false, want true")
	}
	if mi.LimitTime == nil || !mi.LimitTime.Equal(limitTime) {
		t.Errorf("LimitTime = %v, want %v", mi.LimitTime, limitTime)
	}
}

func TestMiReKyouGetMiReKyousByTargetID(t *testing.T) {
	ctx := context.Background()
	rep1 := newTempMiReKyouRepo(t)
	rep2 := newTempMiReKyouRepo(t)
	mirekyouReps := MiReKyouRepositories{MiReKyouRepositories: []MiReKyouRepository{rep1, rep2}}

	if err := rep1.AddMiReKyouInfo(ctx, makeMiReKyou("mrk-1", "tgt-A")); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	if err := rep2.AddMiReKyouInfo(ctx, makeMiReKyou("mrk-2", "tgt-A")); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	if err := rep2.AddMiReKyouInfo(ctx, makeMiReKyou("mrk-3", "tgt-B")); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	matchMiReKyous, err := mirekyouReps.GetMiReKyousByTargetID(ctx, "tgt-A")
	if err != nil {
		t.Fatalf("GetMiReKyousByTargetID failed: %v", err)
	}
	if len(matchMiReKyous) != 2 {
		t.Fatalf("expected 2 mirekyous for tgt-A, got %d", len(matchMiReKyous))
	}

	noMatch, err := mirekyouReps.GetMiReKyousByTargetID(ctx, "tgt-unknown")
	if err != nil {
		t.Fatalf("GetMiReKyousByTargetID failed: %v", err)
	}
	if noMatch == nil {
		t.Fatal("GetMiReKyousByTargetID returned nil, want empty slice")
	}
	if len(noMatch) != 0 {
		t.Errorf("expected 0 mirekyous for unknown target, got %d", len(noMatch))
	}
}

func TestMiReKyouGetMiReKyousByTargetIDExcludesDeleted(t *testing.T) {
	ctx := context.Background()
	rep1 := newTempMiReKyouRepo(t)
	rep2 := newTempMiReKyouRepo(t)
	mirekyouReps := MiReKyouRepositories{MiReKyouRepositories: []MiReKyouRepository{rep1, rep2}}

	if err := rep1.AddMiReKyouInfo(ctx, makeMiReKyou("mrk-1", "tgt-A")); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}
	if err := rep2.AddMiReKyouInfo(ctx, makeMiReKyou("mrk-2", "tgt-A")); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	// mrk-2を論理削除する（追記型なので新しいUpdateTimeで積む）
	deletedMiReKyou := makeMiReKyou("mrk-2", "tgt-A")
	deletedMiReKyou.IsDeleted = true
	deletedMiReKyou.UpdateTime = deletedMiReKyou.UpdateTime.Add(time.Hour)
	if err := rep2.AddMiReKyouInfo(ctx, deletedMiReKyou); err != nil {
		t.Fatalf("AddMiReKyouInfo failed: %v", err)
	}

	matchMiReKyous, err := mirekyouReps.GetMiReKyousByTargetID(ctx, "tgt-A")
	if err != nil {
		t.Fatalf("GetMiReKyousByTargetID failed: %v", err)
	}
	if len(matchMiReKyous) != 1 {
		t.Fatalf("expected 1 mirekyou after deleting mrk-2, got %d", len(matchMiReKyous))
	}
	if matchMiReKyous[0].ID != "mrk-1" {
		t.Errorf("ID = %q, want %q", matchMiReKyous[0].ID, "mrk-1")
	}
}
