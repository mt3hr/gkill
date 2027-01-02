package reps

// ある時刻や期間に動いていた打刻だけを読む処理。
//
// 使うのは、記録に「その時刻に動いていた打刻」を付ける処理（MCP の記録取得・関連する記録）と、語の無い「状況」の条件
// （api/find_filter.go の findTimeIs）です。記録に付ける処理は、以前は毎回、
// 全期間の打刻を開始と終了の2行ずつ読んでいた。使うのは、返す記録の時刻に重なる打刻だけなので、
// 重なるものだけを SQL で選ぶ。返る打刻は変わらない。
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

// timeIsOverlapFinder は、期間に重なる打刻だけを読める rep が実装する任意インタフェースです。
//
// TimeIsRepository を増やさずに済むよう、型アサーションで使います。
//
// 返すのは「どれかのバージョンが期間に重なる ID」の、rep の中で最新のバージョンです。
// 最新のバージョンが期間の外にあるものも混ざります（呼び出し側が除外します）。
// 並びは FindTimeIs と同じく、表に入れた順です（同じ秒のバージョンが2つあるときに残すものを変えないため）。
type timeIsOverlapFinder interface {
	findLatestTimeIsOverlapping(ctx context.Context, from time.Time, to time.Time) ([]TimeIs, error)
}

// Overlaps は、打刻が from から to まで（両端を含む）のどこかで動いていたかを返します。まだ終わっていない打刻は、終わりが無いものとして扱います。
func (t TimeIs) Overlaps(from time.Time, to time.Time) bool {
	return !t.StartTime.After(to) && (t.EndTime == nil || !t.EndTime.Before(from))
}

// FindLatestTimeIsOverlapping は、最新のバージョンが from から to まで（両端を含む）に重なる打刻を返します。
//
// 結果は、FindTimeIs(OnlyLatestData: true) で全部読んでから期間に重なるものだけを残したのと同じです。
// 削除済みのものも返すので、使う側で IsDeleted を見て除外してください。
// 時刻は秒に切り捨てて比べる rep があるので、1件ずつの判定も使う側で行ってください。
func (t TimeIsRepositories) FindLatestTimeIsOverlapping(ctx context.Context, from time.Time, to time.Time) ([]TimeIs, error) {
	foundByRep, err := t.collectTimeIsPerRep(ctx, func(_ int, rep TimeIsRepository) ([]TimeIs, error) {
		if finder, ok := rep.(timeIsOverlapFinder); ok {
			return finder.findLatestTimeIsOverlapping(ctx, from, to)
		}
		return rep.FindTimeIs(ctx, &find.FindQuery{OnlyLatestData: true})
	})
	if err != nil {
		return nil, err
	}
	latest := map[string]TimeIs{}
	mergeLatestTimeIs(latest, foundByRep)

	// 期間で絞って読んだ rep は、期間の外にある新しいバージョンを返さない。プラグインの打刻を gkill 側で編集して
	// 期間の外へ動かすと、プラグインにある古いバージョンだけが残ってしまう。
	// そこで、残りそうな ID のうち絞って読んだ rep が返さなかったものを、その rep へ ID で聞き直す。
	missingIDsByRep := make([][]string, len(t))
	hasMissing := false
	for i, rep := range t {
		if _, ok := rep.(timeIsOverlapFinder); !ok {
			continue
		}
		returned := make(map[string]struct{}, len(foundByRep[i]))
		for _, timeis := range foundByRep[i] {
			returned[timeis.ID] = struct{}{}
		}
		for id, timeis := range latest {
			if _, exist := returned[id]; !exist && timeis.Overlaps(from, to) {
				missingIDsByRep[i] = append(missingIDsByRep[i], id)
				hasMissing = true
			}
		}
	}
	if hasMissing {
		foundByRep, err = t.collectTimeIsPerRep(ctx, func(i int, rep TimeIsRepository) ([]TimeIs, error) {
			if len(missingIDsByRep[i]) == 0 {
				return nil, nil
			}
			return findChunkedByIDs(ctx, &find.FindQuery{OnlyLatestData: true, IDs: missingIDsByRep[i]}, rep.FindTimeIs)
		})
		if err != nil {
			return nil, err
		}
		mergeLatestTimeIs(latest, foundByRep)
	}

	overlapping := []TimeIs{}
	for _, timeis := range latest {
		if timeis.Overlaps(from, to) {
			overlapping = append(overlapping, timeis)
		}
	}
	return overlapping, nil
}

// mergeLatestTimeIs は ID ごとに UpdateTime が最新のものを latest に残します。同じ時刻なら先に来たほうを残します。
func mergeLatestTimeIs(latest map[string]TimeIs, foundByRep [][]TimeIs) {
	for _, found := range foundByRep {
		for _, timeis := range found {
			if exist, ok := latest[timeis.ID]; ok && !timeis.UpdateTime.After(exist.UpdateTime) {
				continue
			}
			latest[timeis.ID] = timeis
		}
	}
}

// collectTimeIsPerRep は全 rep へ並列に fn を実行し、結果を rep と同じ並びで返します。1つでも失敗したらエラーです。
func (t TimeIsRepositories) collectTimeIsPerRep(ctx context.Context, fn func(i int, rep TimeIsRepository) ([]TimeIs, error)) ([][]TimeIs, error) {
	found := make([][]TimeIs, len(t))
	errs := make([]error, len(t))
	wg := &sync.WaitGroup{}
	for i, rep := range t {
		if err := threads.Go(ctx, wg, func() {
			result, err := fn(i, rep)
			if err != nil {
				errs[i] = fmt.Errorf("error at find timeis overlapping: %w", err)
				return
			}
			found[i] = result
		}); err != nil {
			errs[i] = fmt.Errorf("error at find timeis overlapping: %w", err)
		}
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return found, nil
}
