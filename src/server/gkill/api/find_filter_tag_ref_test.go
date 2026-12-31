package api

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// 全タグを読む経路は、必要な列だけを読む（reps.FindLatestTagRefs。ADR-0131）。
// 絞り込みに使うタグが、キャッシュの有無・rep をまたぐ名前の変更・削除・名前の個数によらず同じになることを見る。
func TestCollectTags_AllTagsPathWithRenamesAndDeletes(t *testing.T) {
	ctx := context.Background()
	baseTime := time.Date(2024, 3, 10, 9, 0, 0, 0, time.Local)
	newTag := func(id, targetID, name string, minute int, isDeleted bool) reps.Tag {
		return reps.Tag{
			IsDeleted: isDeleted, ID: id, TargetID: targetID, Tag: name,
			RelatedTime: baseTime, CreateTime: baseTime, UpdateTime: baseTime.Add(time.Duration(minute) * time.Minute),
			CreateApp: "test", CreateDevice: "test", CreateUser: "testuser",
			UpdateApp: "test", UpdateDevice: "test", UpdateUser: "testuser",
		}
	}
	newRawRep := func(t *testing.T, name string) reps.TagRepository {
		rep, err := reps.NewTagRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), name+".db"), true)
		if err != nil {
			t.Fatalf("NewTagRepositorySQLite3Impl: %v", err)
		}
		t.Cleanup(func() { _ = rep.Close(ctx) })
		return rep
	}
	// 33個以上の名前で検索すると、「タグなし」を含まなくても全タグを読む
	manyNames := func(names ...string) []string {
		for i := range maxTagNamesForSQLFilter + 1 {
			names = append(names, fmt.Sprintf("存在しないタグ%02d", i))
		}
		return names
	}

	for _, isCached := range []bool{false, true} {
		t.Run(fmt.Sprintf("isCached=%v", isCached), func(t *testing.T) {
			first := newRawRep(t, "first")
			if isCached {
				cacheDB, err := sql.Open("sqlite", ":memory:")
				if err != nil {
					t.Fatalf("open: %v", err)
				}
				// ":memory:" は接続ごとに別の DB になるので1本にそろえる
				cacheDB.SetMaxOpenConns(1)
				t.Cleanup(func() { _ = cacheDB.Close() })
				first, err = reps.NewTagRepositoryCachedSQLite3Impl(ctx, first, cacheDB, &sync.RWMutex{}, "TAG_REF_FILTER_TEST")
				if err != nil {
					t.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
				}
			}
			second := newRawRep(t, "second")
			latest := map[string]gkill_cache.LatestDataRepositoryAddress{}
			for _, added := range []struct {
				rep reps.TagRepository
				tag reps.Tag
			}{
				{first, newTag("tag-a", "target-a", "TagA", 0, false)},
				{first, newTag("tag-renamed", "target-renamed", "TagA", 0, false)},
				{second, newTag("tag-renamed", "target-renamed", "TagB", 1, false)}, // ほかの rep で名前を変えた
				{first, newTag("tag-deleted", "target-deleted", "TagA", 0, false)},
				{second, newTag("tag-deleted", "target-deleted", "TagA", 1, true)}, // ほかの rep で削除した
				{first, newTag("tag-hidden", "target-hidden", "hidden", 0, false)},
			} {
				if err := added.rep.AddTagInfo(ctx, added.tag); err != nil {
					t.Fatalf("AddTagInfo: %v", err)
				}
				latest[added.tag.ID] = gkill_cache.LatestDataRepositoryAddress{TargetID: added.tag.ID, IsDeleted: added.tag.IsDeleted, DataUpdateTime: added.tag.UpdateTime}
			}
			repositories := &reps.GkillRepositories{TagReps: reps.TagRepositories{first, second}}
			repositories.SetLatestDataRepositoryAddresses(latest)

			namesByTarget := func(tags map[string]reps.Tag) map[string]string {
				got := map[string]string{}
				for id, tag := range tags {
					if id != tag.ID {
						t.Errorf("キー %q と ID %q が違う", id, tag.ID)
					}
					got[tag.TargetID] = tag.Tag
				}
				return got
			}
			for _, c := range []struct {
				name string
				tags []string
				want map[string]string
			}{
				{"タグなしを含む", []string{NoTags, "taga"}, map[string]string{"target-a": "TagA"}},
				{"変更後の名前", []string{NoTags, "TagB"}, map[string]string{"target-renamed": "TagB"}},
				{"33個以上の名前", manyNames("TagA", "TagB"), map[string]string{"target-a": "TagA", "target-renamed": "TagB"}},
			} {
				findCtx := &FindKyouContext{
					ParsedFindQuery:          &find.FindQuery{Tags: c.tags, HideTags: []string{"hidden"}, TimeIsTags: manyNames(c.tags...)},
					Repositories:             repositories,
					MatchTags:                map[string]reps.Tag{},
					AllHideTagsWhenUnchecked: map[string]reps.Tag{},
					MatchTimeIsTags:          map[string]reps.Tag{},
					RelatedTagIDs:            map[string]struct{}{},
				}
				f := &FindFilter{}
				// 記録のタグと打刻のタグの両方が全部のタグを使うときも、読むのは1回だけ
				readCount := 0
				readAllTags := sync.OnceValues(func() ([]reps.TagRef, error) {
					readCount++
					return findAllLatestTagRefs(ctx, repositories.TagReps)
				})
				plan := planTagCollection(findCtx.ParsedFindQuery, repositories.TagReps)
				if _, err := f.collectTagsForFilter(ctx, findCtx, plan, readAllTags); err != nil {
					t.Fatalf("%s: collectTagsForFilter: %v", c.name, err)
				}
				if _, err := f.findTimeIsTags(ctx, findCtx, readAllTags); err != nil {
					t.Fatalf("%s: findTimeIsTags: %v", c.name, err)
				}
				if readCount != 1 {
					t.Errorf("%s: 全部のタグを%d回読んだ, want 1回", c.name, readCount)
				}
				if got := namesByTarget(findCtx.MatchTags); !maps.Equal(got, c.want) {
					t.Errorf("%s: MatchTags = %v, want %v", c.name, got, c.want)
				}
				if got := namesByTarget(findCtx.MatchTimeIsTags); !maps.Equal(got, c.want) {
					t.Errorf("%s: MatchTimeIsTags = %v, want %v", c.name, got, c.want)
				}
				if got := namesByTarget(findCtx.AllHideTagsWhenUnchecked); !maps.Equal(got, map[string]string{"target-hidden": "hidden"}) {
					t.Errorf("%s: AllHideTagsWhenUnchecked = %v", c.name, got)
				}
				if slices.Contains(c.tags, NoTags) {
					// 削除したタグの付け先は「タグなし」に戻る
					want := []string{"target-a", "target-hidden", "target-renamed"}
					if got := slices.Sorted(maps.Keys(findCtx.RelatedTagIDs)); !slices.Equal(got, want) {
						t.Errorf("%s: RelatedTagIDs = %v, want %v", c.name, got, want)
					}
				}
			}
		})
	}
}
