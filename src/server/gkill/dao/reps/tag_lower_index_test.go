package reps

import (
	"context"
	sqllib "database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// タグのキャッシュ表の式の索引（LOWER(TAG)・LOWER(ID)）のテスト。
//
// GetTagsByTagName の SQL は `LOWER(TAG) = LOWER(?) OR LOWER(ID) = LOWER(?)` のまま変えていない。
// 索引が使われるのは、索引の式と SQL の式が一字一句同じときだけで、ずれるとエラーも出ずに全行を調べる形に戻る。
// そこで (1) 実行計画が2つの式の索引を使うこと、(2) 索引があってもなくても返る行が同じこと、を確かめる。

const tagLowerIndexTestTable = "TAG_LOWER_INDEX_TEST"

func newTagLowerIndexTestRepo(t *testing.T) (*tagRepositoryCachedSQLite3Impl, *sqllib.DB) {
	t.Helper()
	ctx := context.Background()
	baseRepo, err := NewTagRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "tag.db"), true)
	if err != nil {
		t.Fatalf("NewTagRepositorySQLite3Impl: %v", err)
	}
	t.Cleanup(func() { _ = baseRepo.Close(ctx) })
	tags := []Tag{
		makeTag("tag-0001", "target-0001", "TagA"),
		makeTag("tag-0002", "target-0002", "taga"),
		makeTag("tag-0003", "target-0003", "TAGA"),
		makeTag("tag-0004", "target-0004", "TagB"),
		// 全角の英字は SQLite の LOWER() では小文字にならない（ASCII だけを小文字にする）。索引があっても同じであること
		makeTag("tag-0005", "target-0005", "ＴａｇＡ"),
		makeTag("tag-0006", "target-0006", "ｔａｇａ"),
		makeTag("tag-0007", "target-0007", "日本語のタグ"),
		makeTag("Tag-ID-Mixed", "target-0008", "IDで引くタグ"),
	}
	for i := range 200 {
		tags = append(tags, makeTag(fmt.Sprintf("tag-filler-%04d", i), fmt.Sprintf("target-filler-%04d", i), fmt.Sprintf("filler%04d", i)))
	}
	for _, tag := range tags {
		if err := baseRepo.AddTagInfo(ctx, tag); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	cacheDB, err := sqllib.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// ":memory:" は接続ごとに別の DB になるので1本にそろえる
	cacheDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = cacheDB.Close() })
	repo, err := NewTagRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, &sync.RWMutex{}, tagLowerIndexTestTable)
	if err != nil {
		t.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
	}
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	return repo.(*tagRepositoryCachedSQLite3Impl), cacheDB
}

func TestTagCachedGetTagsByTagName_UsesLowerExpressionIndexes(t *testing.T) {
	repo, cacheDB := newTagLowerIndexTestRepo(t)
	query, args, err := tagsByTagNameSQL(repo.dbName, "TagA")
	if err != nil {
		t.Fatalf("tagsByTagNameSQL: %v", err)
	}
	plan := explainQueryPlan(t, cacheDB, query, args...)
	t.Logf("plan: %s", plan)
	for _, want := range []string{"INDEX_" + tagLowerIndexTestTable + "_LOWER_TAG", "INDEX_" + tagLowerIndexTestTable + "_LOWER_ID"} {
		if !strings.Contains(plan, want) {
			t.Errorf("実行計画が %s を使っていない（索引の式と SQL の式がずれている可能性）: %s", want, plan)
		}
	}
	if strings.Contains(plan, "SCAN "+tagLowerIndexTestTable) {
		t.Errorf("実行計画がタグ表の全行を調べている: %s", plan)
	}
}

// 索引の有無で返る行が同じこと。大小違い・全角・ID での一致・どれにも当たらない名前で比べる。
func TestTagCachedGetTagsByTagName_SameRowsWithAndWithoutIndexes(t *testing.T) {
	ctx := context.Background()
	repo, cacheDB := newTagLowerIndexTestRepo(t)
	names := []string{"TagA", "taga", "TAGA", "tagb", "ＴａｇＡ", "ｔａｇａ", "日本語のタグ", "tag-id-mixed", "TAG-ID-MIXED", "filler0042", "存在しないタグ", ""}

	collect := func() map[string][]string {
		result := map[string][]string{}
		for _, name := range names {
			tags, err := repo.GetTagsByTagName(ctx, name)
			if err != nil {
				t.Fatalf("GetTagsByTagName(%q): %v", name, err)
			}
			ids := []string{}
			for _, tag := range tags {
				ids = append(ids, tag.ID)
			}
			slices.Sort(ids)
			result[name] = ids
		}
		return result
	}
	withIndexes := collect()

	for _, suffix := range []string{"_LOWER_TAG", "_LOWER_ID"} {
		if _, err := cacheDB.ExecContext(ctx, `DROP INDEX "INDEX_`+tagLowerIndexTestTable+suffix+`"`); err != nil {
			t.Fatalf("DROP INDEX: %v", err)
		}
	}
	withoutIndexes := collect()

	for _, name := range names {
		if !slices.Equal(withIndexes[name], withoutIndexes[name]) {
			t.Errorf("%q: 索引ありと索引なしで結果が違う: %v / %v", name, withIndexes[name], withoutIndexes[name])
		}
	}
	// 大小無視が ASCII だけに効いていること（今までの SQL と同じ）
	if got := withIndexes["taga"]; !slices.Equal(got, []string{"tag-0001", "tag-0002", "tag-0003"}) {
		t.Errorf("taga の結果 = %v", got)
	}
	if got := withIndexes["TAG-ID-MIXED"]; !slices.Equal(got, []string{"Tag-ID-Mixed"}) {
		t.Errorf("ID で引いた結果 = %v", got)
	}
}
