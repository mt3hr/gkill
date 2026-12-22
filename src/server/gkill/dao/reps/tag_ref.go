package reps

// 全部のタグを読む処理のうち、名前と付け先しか使わないもののための読み方。
//
// 「タグなし」を含む検索・33個以上の名前での検索・タグ名の一覧は、毎回すべてのタグを読む。
// 使うのは5列だけなのに reps.Tag（15列）を行数ぶん作っていて、その時間とメモリがほとんどを占めていた。
// 理由と数値は documents/adr/0131-read-only-needed-tag-columns-and-timeis-range.md。

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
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
