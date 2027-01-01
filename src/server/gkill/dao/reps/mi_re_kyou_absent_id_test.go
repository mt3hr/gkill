package reps

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// countingMiReKyouRep は、元の DB の rep への履歴の問い合わせと、全件の読み取りに割り込む。
type countingMiReKyouRep struct {
	MiReKyouRepository
	historiesCount  int
	afterReadLatest func()
}

func (c *countingMiReKyouRep) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	c.historiesCount++
	return c.MiReKyouRepository.GetKyouHistories(ctx, id)
}

func (c *countingMiReKyouRep) GetMiReKyouHistories(ctx context.Context, id string) ([]MiReKyou, error) {
	c.historiesCount++
	return c.MiReKyouRepository.GetMiReKyouHistories(ctx, id)
}

func (c *countingMiReKyouRep) GetMiReKyousAllLatest(ctx context.Context) ([]MiReKyou, error) {
	rows, err := c.MiReKyouRepository.GetMiReKyousAllLatest(ctx)
	if c.afterReadLatest != nil {
		c.afterReadLatest()
	}
	return rows, err
}

func (c *countingMiReKyouRep) CommitCacheRebuild() {
	commitCacheRebuildIfSupported(c.MiReKyouRepository)
}

func (c *countingMiReKyouRep) isFileChangedSinceCacheRebuild() bool {
	return c.MiReKyouRepository.(cacheSourceFileChecker).isFileChangedSinceCacheRebuild()
}

func (c *countingMiReKyouRep) UnWrapTyped() ([]MiReKyouRepository, error) {
	return []MiReKyouRepository{c}, nil
}

// miReKyouHistoryVersions は、2つの履歴の取得が返すバージョンの更新時刻を、同じであることを確かめてから返す。
// asked は、そのために元の DB の rep へ聞いた回数。
func miReKyouHistoryVersions(t *testing.T, cached MiReKyouRepository, underlying *countingMiReKyouRep, id string) (versions []int64, asked int) {
	t.Helper()
	ctx := context.Background()
	before := underlying.historiesCount

	kyous, err := cached.GetKyouHistories(ctx, id)
	if err != nil {
		t.Fatalf("GetKyouHistories(%q): %v", id, err)
	}
	mirekyous, err := cached.GetMiReKyouHistories(ctx, id)
	if err != nil {
		t.Fatalf("GetMiReKyouHistories(%q): %v", id, err)
	}
	asked = underlying.historiesCount - before

	if kyous == nil || mirekyous == nil {
		t.Errorf("%q: 0件のときに nil を返した（元の DB に聞いたときは空のスライス）", id)
	}
	kyouVersions := []int64{}
	for _, kyou := range kyous {
		kyouVersions = append(kyouVersions, kyou.UpdateTime.Unix())
	}
	versions = []int64{}
	for _, mirekyou := range mirekyous {
		versions = append(versions, mirekyou.UpdateTime.Unix())
	}
	if !slices.Equal(kyouVersions, versions) {
		t.Errorf("%q: GetKyouHistories = %v, GetMiReKyouHistories = %v", id, kyouVersions, versions)
	}
	return versions, asked
}

// TestCachedMiReKyou_HistoriesDoNotOpenOriginalDBForAbsentID は、リポストタスクではない ID の履歴を聞かれたとき、
// 元の DB を開かずに0件を返し、元の DB がキャッシュへ取り込んだときのままでなければ、元の DB に聞くことを確かめる。
//
// 変わっているのに0件を返すと、保存した記録や、同期で届いた記録の詳細が、エラーも出ずに開けなくなる。
func TestCachedMiReKyou_HistoriesDoNotOpenOriginalDBForAbsentID(t *testing.T) {
	ctx := context.Background()
	underlying := &countingMiReKyouRep{MiReKyouRepository: newTempMiReKyouRepo(t)}
	// 2つ目の保管場所は、ずっと変わらない
	unchanged := &countingMiReKyouRep{MiReKyouRepository: newTempMiReKyouRepo(t)}
	cacheDB := openMemoryDB(t)
	cached, err := NewMiReKyouRepositoryCachedSQLite3Impl(ctx, &MiReKyouRepositories{MiReKyouRepositories: []MiReKyouRepository{unchanged, underlying}}, nil, cacheDB, &sync.RWMutex{}, "MIREKYOU_ABSENT")
	if err != nil {
		t.Fatalf("NewMiReKyouRepositoryCachedSQLite3Impl: %v", err)
	}

	filename, err := underlying.GetPath(ctx, "")
	if err != nil {
		t.Fatalf("GetPath: %v", err)
	}
	// ファイルの更新時刻の刻みは OS によって違う。続けて書いても必ず違う時刻になるように、自分で1秒ずつ進める
	modTime := testTime()
	touch := func() {
		t.Helper()
		modTime = modTime.Add(time.Second)
		if err := os.Chtimes(filename, modTime, modTime); err != nil {
			t.Fatalf("Chtimes: %v", err)
		}
	}
	versionOf := func(id string, version int, isDeleted bool) MiReKyou {
		mirekyou := makeMiReKyou(id, "target-001")
		mirekyou.UpdateTime = mirekyou.UpdateTime.Add(time.Duration(version) * time.Hour)
		mirekyou.IsDeleted = isDeleted
		return mirekyou
	}
	addToOriginal := func(id string, version int, isDeleted bool) {
		t.Helper()
		if err := underlying.AddMiReKyouInfo(ctx, versionOf(id, version, isDeleted)); err != nil {
			t.Fatalf("AddMiReKyouInfo(%q): %v", id, err)
		}
		touch()
	}
	mustUpdateCache := func() {
		t.Helper()
		if err := cached.UpdateCache(ctx); err != nil {
			t.Fatalf("UpdateCache: %v", err)
		}
	}
	renameTable := func(from, to string) {
		t.Helper()
		if _, err := cacheDB.ExecContext(ctx, `ALTER TABLE "`+from+`" RENAME TO "`+to+`"`); err != nil {
			t.Fatalf("キャッシュ表の名前の変更: %v", err)
		}
	}
	base := makeMiReKyou("", "").UpdateTime.Unix()
	// assertVersions は、返るバージョン（新しい順。1時間ごとの番号）と、元の DB に聞いたかどうかを確かめる
	assertVersions := func(when string, id string, wantAsked bool, wantVersions ...int64) {
		t.Helper()
		versions, asked := miReKyouHistoryVersions(t, cached, underlying, id)
		want := []int64{}
		for _, version := range wantVersions {
			want = append(want, base+version*int64(time.Hour/time.Second))
		}
		if !slices.Equal(versions, want) {
			t.Errorf("%s: %q のバージョン = %v, want %v", when, id, versions, want)
		}
		if (asked != 0) != wantAsked {
			t.Errorf("%s: %q で元の DB に %d 回聞いた, 聞くべきか = %v", when, id, asked, wantAsked)
		}
	}

	addToOriginal("edited", 0, false)
	addToOriginal("edited", 1, false)
	addToOriginal("deleted", 0, false)
	addToOriginal("deleted", 1, true)

	assertVersions("一度も取り込んでいない", "edited", true, 1, 0)
	assertVersions("一度も取り込んでいない", "other-kind", true)

	mustUpdateCache()
	assertVersions("取り込んだ後", "edited", true, 1, 0)
	assertVersions("取り込んだ後", "deleted", true, 1, 0)
	assertVersions("取り込んだ後", "other-kind", false)
	// 変わっていないので、2回目の更新は何もしない
	mustUpdateCache()
	assertVersions("変わっていない更新の後", "other-kind", false)

	// 保存: 元の DB へ書いてから、キャッシュ表へ足す。キャッシュ表へ足せなくても、保存の処理はログを出すだけで成功として進む
	addToOriginal("saved", 0, false)
	assertVersions("保存の途中（キャッシュ表へ足す前）", "saved", true, 0)
	if err := cached.AddMiReKyouInfo(ctx, versionOf("saved", 0, false)); err != nil {
		t.Fatalf("AddMiReKyouInfo: %v", err)
	}
	assertVersions("保存した後", "saved", true, 0)
	assertVersions("保存した後", "other-kind", true)
	mustUpdateCache()
	assertVersions("保存した記録を取り込んだ後", "saved", true, 0)
	assertVersions("保存した記録を取り込んだ後", "other-kind", false)

	// 取り込みが元の DB を読み終えた後に、ほかの端末やほかの利用者が書いた記録は、次の更新まで入らない
	underlying.afterReadLatest = func() {
		addToOriginal("synced-during-update", 0, false)
		// 更新の途中で詳細を開いても、まだ取り込んでいない変更を取り込み済みにしない
		assertVersions("取り込みの途中", "synced-during-update", true, 0)
	}
	addToOriginal("synced", 0, false)
	assertVersions("同期で届いた後", "synced", true, 0)
	mustUpdateCache()
	underlying.afterReadLatest = nil
	assertVersions("取り込みの途中で届いた後", "synced", true, 0)
	assertVersions("取り込みの途中で届いた後", "synced-during-update", true, 0)
	assertVersions("取り込みの途中で届いた後", "other-kind", true)
	mustUpdateCache()
	assertVersions("もう一度取り込んだ後", "synced-during-update", true, 0)
	assertVersions("もう一度取り込んだ後", "other-kind", false)

	// 変わったことを見つけた後に失敗した更新は、取り込んだことにならない
	addToOriginal("synced-before-failure", 0, false)
	renameTable("MIREKYOU_ABSENT", "MIREKYOU_HIDDEN")
	if err := cached.UpdateCache(ctx); err == nil {
		t.Fatal("キャッシュ表が無いのに更新できたことになっている")
	}
	assertVersions("更新に失敗した後・表が無いまま", "synced-before-failure", true, 0)
	renameTable("MIREKYOU_HIDDEN", "MIREKYOU_ABSENT")
	assertVersions("更新に失敗した後", "synced-before-failure", true, 0)
	mustUpdateCache()
	assertVersions("失敗の後に取り込んだ後", "other-kind", false)

	// 保存しても、元の DB のファイルが変わっていないように見えるとき（更新時刻の刻みが粗いファイルシステム）も、保存した ID は聞く
	if err := cached.AddMiReKyouInfo(ctx, versionOf("saved-without-file-change", 0, false)); err != nil {
		t.Fatalf("AddMiReKyouInfo: %v", err)
	}
	assertVersions("ファイルが変わっていないように見える保存の後", "saved-without-file-change", true)
	assertVersions("ファイルが変わっていないように見える保存の後", "other-kind", false)

	// キャッシュ表は利用者ごとに1つ。別の端末名で開いた rep が、自分の行に入れ替えても、前からある rep の答えは変わらない
	otherDevice, err := NewMiReKyouRepositoryCachedSQLite3Impl(ctx, newTempMiReKyouRepo(t), nil, cacheDB, &sync.RWMutex{}, "MIREKYOU_ABSENT")
	if err != nil {
		t.Fatalf("NewMiReKyouRepositoryCachedSQLite3Impl: %v", err)
	}
	if err := otherDevice.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	rows := 0
	if err := cacheDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM "MIREKYOU_ABSENT"`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("キャッシュ表が入れ替わっていない（%d 行・err = %v。テストの前提）", rows, err)
	}
	assertVersions("別の端末名の rep が表を入れ替えた後", "edited", true, 1, 0)
	assertVersions("別の端末名の rep が表を入れ替えた後", "other-kind", false)
	mustUpdateCache()
	assertVersions("別の端末名の rep が表を入れ替えて、もう一度更新した後", "edited", true, 1, 0)

	// 元の DB のファイルが見えないとき（外付けのドライブを外したなど）は、今までどおり元の DB に聞いた結果になる
	moved := filename + ".moved"
	if err := underlying.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := os.Rename(filename, moved); err != nil {
		t.Skipf("DB のファイルを動かせない: %v", err)
	}
	before := underlying.historiesCount
	if _, err := cached.GetKyouHistories(ctx, "other-kind"); err == nil || underlying.historiesCount == before {
		t.Errorf("元の DB が見えないのに、元の DB に聞かずに答えた（err = %v）", err)
	}
	if err := os.Rename(moved, filename); err != nil {
		t.Errorf("DB のファイルを戻せない: %v", err)
	}
}
