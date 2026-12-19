package reps

import (
	"context"
	"errors"
	"fmt"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"slices"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

type TimeIsRepositories []TimeIsRepository

func (t TimeIsRepositories) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	matchKyous := map[string][]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan map[string][]Kyou, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchKyousInRep, err := rep.FindKyous(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyousInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find kyous: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// TimeIs集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchKyousInRep := <-ch:
			if matchKyousInRep == nil {
				continue loop
			}

			for _, kyous := range matchKyousInRep {
				for _, kyou := range kyous {
					key := kyou.ID
					if !query.OnlyLatestData {
						key += fmt.Sprintf("%d", kyou.UpdateTime.Unix())
					}

					if _, exist := matchKyous[key]; !exist {
						matchKyous[key] = []Kyou{}
					}
					existStartTimeIs := false
					existEndTimeIs := false
					for i, existKyou := range matchKyous[key] {
						if existKyou.DataType == "timeis_start" && kyou.DataType == "timeis_start" {
							existStartTimeIs = true
							if existKyou.UpdateTime.Before(kyou.UpdateTime) {
								matchKyous[key][i] = kyou
							}
						} else if existKyou.DataType == "timeis_end" && kyou.DataType == "timeis_end" {
							existEndTimeIs = true
							if existKyou.UpdateTime.Before(kyou.UpdateTime) {
								matchKyous[key][i] = kyou
							}
						}
					}
					if !existStartTimeIs && kyou.DataType == "timeis_start" {
						matchKyous[key] = append(matchKyous[key], kyou)
					} else if !existEndTimeIs && kyou.DataType == "timeis_end" {
						matchKyous[key] = append(matchKyous[key], kyou)
					}
				}
			}
		default:
			break loop
		}
	}

	matchTimeIssList, err := t.FindTimeIs(ctx, query)
	if err != nil {
		err = fmt.Errorf("error at find timeis: %w", err)
		return nil, err
	}

	resultKyous := map[string][]Kyou{}
	for _, matchTimeIs := range matchTimeIssList {
		key := matchTimeIs.ID
		if !query.OnlyLatestData {
			key += fmt.Sprintf("%d", matchTimeIs.UpdateTime.Unix())
		}
		resultKyous[matchTimeIs.ID] = matchKyous[key]
	}

	return resultKyous, nil
}

func (t TimeIsRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var matchKyou *Kyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Kyou, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchKyouInRep, err := rep.GetKyou(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyouInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get kyou: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Kyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchKyouInRep := <-ch:
			if matchKyouInRep == nil {
				continue loop
			}
			if matchKyou != nil {
				if matchKyouInRep.UpdateTime.After(matchKyou.UpdateTime) {
					matchKyou = matchKyouInRep
				}
			} else {
				matchKyou = matchKyouInRep
			}
		default:
			break loop
		}
	}

	return matchKyou, nil
}

func (t TimeIsRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchKyousInRep, err := rep.GetKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyousInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get kyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Kyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchKyousInRep := <-ch:
			if matchKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchKyousInRep {
				if existKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existKyou.UpdateTime) {
						kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
					}
				} else {
					kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
				}
			}
		default:
			break loop
		}
	}

	kyouHistoriesList := []Kyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b Kyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (t TimeIsRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range t {
		query := &find.FindQuery{
			IDs: ids,
		}
		kyous, err := rep.FindKyous(ctx, query)
		if len(kyous) == 0 || err != nil {
			continue
		}
		matchPathInRep, err := rep.GetPath(ctx, id)
		if err != nil {
			continue
		}
		matchPaths = append(matchPaths, matchPathInRep)
	}
	if len(matchPaths) == 0 {
		return "", fmt.Errorf("not found path for id: %s", id)
	}
	return matchPaths[0], nil
}

func (t TimeIsRepositories) UpdateCache(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(t))
	defer close(errch)

	for _, rep := range t {
		if e := threads.Go(ctx, wg, func() {
			if e := rep.UpdateCache(ctx); e != nil {
				errch <- e
			}
		}); e != nil {
			errch <- e
		}
	}
	wg.Wait()

errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at update cache: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return err
	}
	return nil
}

// CommitCacheRebuild は上位のキャッシュrepが再構築に成功したときに呼ばれ、
// 配下の各repの「取り込み済み」基準を進めます。
func (t TimeIsRepositories) CommitCacheRebuild() {
	for _, rep := range t {
		commitCacheRebuildIfSupported(rep)
	}
}

func (t TimeIsRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range t {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

func (t TimeIsRepositories) GetRepName(ctx context.Context) (string, error) {
	return "TimeIsReps", nil
}

func (t TimeIsRepositories) Close(ctx context.Context) error {
	reps, err := t.UnWrapTyped()
	if err != nil {
		return err
	}

	existErr := false
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(reps))
	defer close(errch)

	// 並列処理
	for _, rep := range reps {
		err := threads.Go(ctx, wg, func() {
			// クロージャの外の err に書くと全goroutineが同じ変数を上書きし合う (go test -race で失敗する)
			err := rep.Close(ctx)
			if err != nil {
				errch <- err
				return
			}
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at close: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return err
	}

	return nil
}

func (t TimeIsRepositories) FindTimeIs(ctx context.Context, query *find.FindQuery) ([]TimeIs, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, t.findTimeIs)
}

func (t TimeIsRepositories) findTimeIs(ctx context.Context, query *find.FindQuery) ([]TimeIs, error) {
	matchTimeIss := map[string]TimeIs{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []TimeIs, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchTimeIssInRep, err := rep.FindTimeIs(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTimeIssInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find timeis: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// TimeIs集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTimeIssInRep := <-ch:
			if matchTimeIssInRep == nil {
				continue loop
			}
			for _, kyou := range matchTimeIssInRep {
				key := kyou.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", kyou.UpdateTime.Unix())
				}

				if existTimeIs, exist := matchTimeIss[key]; exist {
					if kyou.UpdateTime.After(existTimeIs.UpdateTime) {
						matchTimeIss[key] = kyou
					}
				} else {
					matchTimeIss[key] = kyou
				}
			}
		default:
			break loop
		}
	}

	matchTimeIssList := []TimeIs{}
	for _, timeis := range matchTimeIss {

		// Playingで最新のものが範囲外だったらそれは追加しない
		if query.PlayingTime != nil {
			if query.PlayingTime.After(timeis.StartTime) && (timeis.EndTime == nil || query.PlayingTime.Before(*timeis.EndTime)) {
				matchTimeIssList = append(matchTimeIssList, timeis)
			}
		} else {
			matchTimeIssList = append(matchTimeIssList, timeis)
		}
	}

	return matchTimeIssList, nil
}

func (t TimeIsRepositories) GetTimeIs(ctx context.Context, id string, updateTime *time.Time) (*TimeIs, error) {
	var matchTimeIs *TimeIs
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *TimeIs, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchTimeIsInRep, err := rep.GetTimeIs(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTimeIsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get timeis: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// TimeIs集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTimeIsInRep := <-ch:
			if matchTimeIsInRep == nil {
				continue loop
			}
			if matchTimeIs != nil {
				if matchTimeIsInRep.UpdateTime.After(matchTimeIs.UpdateTime) {
					matchTimeIs = matchTimeIsInRep
				}
			} else {
				matchTimeIs = matchTimeIsInRep
			}
		default:
			break loop
		}
	}

	return matchTimeIs, nil
}

func (t TimeIsRepositories) GetTimeIsHistories(ctx context.Context, id string) ([]TimeIs, error) {
	kyouHistories := map[string]TimeIs{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []TimeIs, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchTimeIssInRep, err := rep.GetTimeIsHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTimeIssInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find get timeis histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// TimeIs集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTimeIssInRep := <-ch:
			if matchTimeIssInRep == nil {
				continue loop
			}
			for _, kyou := range matchTimeIssInRep {
				if existTimeIs, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existTimeIs.UpdateTime) {
						kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
					}
				} else {
					kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
				}
			}
		default:
			break loop
		}
	}

	kyouHistoriesList := []TimeIs{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b TimeIs) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (t TimeIsRepositories) GetTimeIsHistoriesByRepName(ctx context.Context, id string, repName *string) ([]TimeIs, error) {
	kyouHistories := map[string]TimeIs{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []TimeIs, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			if repName != nil {
				// repNameが一致しない場合はスキップ
				repNameInRep, err := rep.GetRepName(ctx)
				if err != nil {
					errch <- fmt.Errorf("error at get rep name: %w", err)
					return
				}
				if repNameInRep != *repName {
					return
				}
			}

			matchTimeIssInRep, err := rep.GetTimeIsHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTimeIssInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find get timeis histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// TimeIs集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTimeIssInRep := <-ch:
			if matchTimeIssInRep == nil {
				continue loop
			}
			for _, kyou := range matchTimeIssInRep {
				if existTimeIs, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existTimeIs.UpdateTime) {
						kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
					}
				} else {
					kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
				}
			}
		default:
			break loop
		}
	}

	kyouHistoriesList := []TimeIs{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b TimeIs) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (t TimeIsRepositories) AddTimeIsInfo(ctx context.Context, timeis TimeIs) error {
	err := fmt.Errorf("not implements TimeIsReps.AddTimeIsInfo")
	return err
}

func (t TimeIsRepositories) UnWrapTyped() ([]TimeIsRepository, error) {
	unwraped := []TimeIsRepository{}
	for _, rep := range t {
		u, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unwraped = append(unwraped, u...)
	}
	return unwraped, nil
}

func (t TimeIsRepositories) UnWrap() ([]Repository, error) {
	repositories := []Repository{}
	for _, rep := range t {
		unwraped, err := rep.UnWrap()
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, unwraped...)
	}
	return repositories, nil
}

func (t TimeIsRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	allAddrs := []gkill_cache.LatestDataRepositoryAddress{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []gkill_cache.LatestDataRepositoryAddress, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			addrs, err := rep.GetLatestDataRepositoryAddress(ctx, updateCache)
			if err != nil {
				errch <- err
				return
			}
			ch <- addrs
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get latest data repository address: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// 集約
loop:
	for {
		select {
		case addrs := <-ch:
			if addrs == nil {
				continue loop
			}
			allAddrs = append(allAddrs, addrs...)
		default:
			break loop
		}
	}
	return allAddrs, nil
}
