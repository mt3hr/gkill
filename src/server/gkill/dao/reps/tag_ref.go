package reps

// 全部のタグを読む処理のうち、名前と付け先しか使わないもののための読み方と、
// 全部を読まずに「その名前のタグがある」ことを確かめる処理（HasLiveTagNamed）。
//
// 「タグなし」を含む検索・33個以上の名前での検索・タグ名の一覧は、毎回すべてのタグを読む。
// 使うのは5列だけなのに reps.Tag（15列）を行数ぶん作っていて、その時間とメモリがほとんどを占めていた。
// 理由と数値は documents/adr/0131-read-only-needed-tag-columns-and-timeis-range.md。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

// TagRef は、タグの名前・付け先・新旧を決めるのに要る項目だけを持つ。作成者などは持たない。
type TagRef struct {
	ID         string
	TargetID   string
	Tag        string
	UpdateTime time.Time
	IsDeleted  bool
}

// latestTagRefsFinder は、必要な列だけを読める rep が実装する任意インタフェースです。
//
// TagRepository を増やさずに済むよう、型アサーションで使います。
// 実装していない rep（キャッシュを使わない設定の rep・プラグイン）は FindTags で読みます。
type latestTagRefsFinder interface {
	findLatestTagRefs(ctx context.Context) ([]TagRef, error)
}

// FindLatestTagRefs は、rep の中で ID ごとに最新のタグを全部返します。
//
// 返す行と並びは FindTags(OnlyLatestData: true) と同じです。並びも同じにするのは、同じ秒に2つの
// バージョンがあると両方が返り、受け取る側は先に来たほうを残すためです。
// 削除済みのバージョンも返します。rep をまたいで最新版を決めてから、受け取る側で除外してください
// （先に除外すると、別の rep にある古いバージョンが復活して見えます）。
func FindLatestTagRefs(ctx context.Context, rep TagRepository) ([]TagRef, error) {
	if finder, ok := rep.(latestTagRefsFinder); ok {
		return finder.findLatestTagRefs(ctx)
	}
	tags, err := rep.FindTags(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return nil, err
	}
	return tagRefsOf(tags), nil
}

func tagRefsOf(tags []Tag) []TagRef {
	refs := make([]TagRef, 0, len(tags))
	for _, tag := range tags {
		refs = append(refs, TagRef{ID: tag.ID, TargetID: tag.TargetID, Tag: tag.Tag, UpdateTime: tag.UpdateTime, IsDeleted: tag.IsDeleted})
	}
	return refs
}

// latestTagRefs は、全 rep を通して ID ごとに最新のタグを、削除済みを除いて返します。
// 新旧の決め方と削除済みの扱いは GetAllTags と同じです。
func (t TagRepositories) latestTagRefs(ctx context.Context) ([]TagRef, error) {
	wg := &sync.WaitGroup{}
	ch := make(chan []TagRef, len(t))
	// 1つの rep につき、起動の失敗か読み取りの失敗のどちらか1つしか送らない
	errch := make(chan error, len(t))
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			if finder, ok := rep.(latestTagRefsFinder); ok {
				refs, err := finder.findLatestTagRefs(ctx)
				if err != nil {
					errch <- err
					return
				}
				ch <- refs
				return
			}
			// ここは FindTags ではなく GetAllTags で読む。キャッシュを使わない rep では2つの並びが違い、
			// 同じ秒に2つのバージョンがあるタグで選ばれる名前が変わってしまう
			tags, err := rep.GetAllTags(ctx)
			if err != nil {
				errch <- err
				return
			}
			ch <- tagRefsOf(tags)
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()
	close(ch)
	close(errch)

	var err error
	for e := range errch {
		err = errors.Join(err, fmt.Errorf("error at find latest tag refs: %w", e))
	}
	if err != nil {
		return nil, err
	}

	latest := map[string]TagRef{}
	for refs := range ch {
		for _, ref := range refs {
			if exist, ok := latest[ref.ID]; ok && !ref.UpdateTime.After(exist.UpdateTime) {
				continue
			}
			latest[ref.ID] = ref
		}
	}
	live := make([]TagRef, 0, len(latest))
	for _, ref := range latest {
		if !ref.IsDeleted {
			live = append(live, ref)
		}
	}
	return live, nil
}

// maxLiveTagCandidatesPerRep は、HasLiveTagNamed が1つの rep から候補として受け取るタグの数の上限。
// 1件でも確かめられれば足りるので、普通は1件目で決まる。キャッシュ rep では、何万件に付いたタグでもこの数しか読まない。
// ほかの rep（プラグインなど）は、一致したものを全部受け取ってからこの数に切り詰める。
const maxLiveTagCandidatesPerRep = 10

// liveTagIDsByNameFinder は、名前の索引を使い、件数を限ってタグの ID を探せる rep が実装する任意インタフェースです。
// 実装していない rep（プラグインなど）は GetTagsByTagName で探します。
type liveTagIDsByNameFinder interface {
	findLiveTagIDsByName(ctx context.Context, tagName string, limit int) ([]string, error)
}

// HasLiveTagNamed は、その名前の消していないタグが1つでもあることを、全部のタグを読まずに確かめられたかを返します。
//
// true なら、GetAllTagNames の一覧にも必ずその名前があります（大文字と小文字は strings.ToLower でそろえて比べる）。
// **false は「無い」ではなく「確かめられなかった」です。** 索引（SQLite の LOWER は ASCII だけ）やプラグイン（完全一致）では
// 見つからない大文字と小文字の違いもあるので、無いと言う前に一覧と比べてください。
func (t TagRepositories) HasLiveTagNamed(ctx context.Context, tagName string) (bool, error) {
	lowerName := strings.ToLower(tagName)
	for _, rep := range t {
		ids, err := liveTagIDsByName(ctx, rep, tagName, maxLiveTagCandidatesPerRep)
		if err != nil {
			return false, fmt.Errorf("error at find live tag ids by name: %w", err)
		}
		for _, id := range ids {
			isLive, err := t.isLatestTagNamed(ctx, id, lowerName)
			if err != nil || isLive {
				return isLive, err
			}
		}
	}
	return false, nil
}

func liveTagIDsByName(ctx context.Context, rep TagRepository, tagName string, limit int) ([]string, error) {
	if finder, ok := rep.(liveTagIDsByNameFinder); ok {
		return finder.findLiveTagIDsByName(ctx, tagName, limit)
	}
	tags, err := rep.GetTagsByTagName(ctx, tagName)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, min(len(tags), limit))
	for _, tag := range tags[:min(len(tags), limit)] {
		ids = append(ids, tag.ID)
	}
	return ids, nil
}

// isLatestTagNamed は、全 rep を通して最新のバージョンの名前が lowerName で、消されていないかを返します。
//
// 候補を出した rep の中では最新でも、ほかの rep にもっと新しいバージョンがあることがあります
// （プラグインのタグの名前を gkill で変えたとき）。一覧に載るのは、全 rep を通した最新だけです。
//
// GetTag ではなく全部のバージョンを見るのは、更新時刻が秒までで、同じ秒の2つのバージョンがどちらも最新になるためです。
// そのとき GetTag と一覧（latestTagRefs）とでは選ぶほうが違うことがあるので、最新のものが全部この名前のときだけ true にします。
func (t TagRepositories) isLatestTagNamed(ctx context.Context, id string, lowerName string) (bool, error) {
	latest := []Tag{}
	for _, rep := range t {
		versions, err := rep.GetTagHistories(ctx, id)
		if err != nil {
			return false, fmt.Errorf("error at get tag histories: %w", err)
		}
		for _, version := range versions {
			switch {
			case len(latest) == 0 || version.UpdateTime.After(latest[0].UpdateTime):
				latest = append(latest[:0], version)
			case version.UpdateTime.Equal(latest[0].UpdateTime):
				latest = append(latest, version)
			}
		}
	}
	return len(latest) != 0 && !slices.ContainsFunc(latest, func(version Tag) bool {
		return version.IsDeleted || strings.ToLower(version.Tag) != lowerName
	}), nil
}

// liveTagIDsByNameSQL は、キャッシュのタグ表から、その名前の最新で消していないタグの ID を件数を限って引く SQL。
// LOWER(TAG) は索引の式と同じにする（少しでも違うと、エラーも出ずに全行を調べる形になる。tag_ref_test.go が確かめる）。
func liveTagIDsByNameSQL(dbName string) string {
	tableName := sqlite3impl.QuoteIdent(dbName)
	return `
SELECT ID
FROM ` + tableName + ` AS TAG1
WHERE LOWER(TAG) = LOWER(?)
  AND IS_DELETED = 0
  AND NOT EXISTS (
    SELECT 1
    FROM ` + tableName + ` AS TAG2
    WHERE TAG2.ID = TAG1.ID
      AND TAG2.UPDATE_TIME_UNIX > TAG1.UPDATE_TIME_UNIX
  )
LIMIT ?
`
}

// findLiveTagIDsByName は liveTagIDsByNameFinder の実装です。
func (t *tagRepositoryCachedSQLite3Impl) findLiveTagIDsByName(ctx context.Context, tagName string, limit int) ([]string, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	sql := liveTagIDsByNameSQL(t.dbName)
	queryArgs := []any{tagName, limit}
	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := t.cachedDB.QueryContext(ctx, sql, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("error at select live tag ids by name from TAG: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	ids := []string{}
	for rows.Next() {
		id := ""
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("error at read rows at find live tag ids by name: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows: %w", err)
	}
	return ids, nil
}
