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

type NlogRepositories []NlogRepository

func (n NlogRepositories) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	matchKyous := map[string][]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan map[string][]Kyou, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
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

	// Kyou集約。UpdateTimeが最新のものを収める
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
					matchKyous[key] = append(matchKyous[key], kyou)
				}
			}
		default:
			break loop
		}
	}

	return matchKyous, nil
}

func (n NlogRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var matchKyou *Kyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Kyou, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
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

func (n NlogRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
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

func (n NlogRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range n {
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

func (n NlogRepositories) UpdateCache(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(n))
	defer close(errch)

	for _, rep := range n {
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
func (n NlogRepositories) CommitCacheRebuild() {
	for _, rep := range n {
		commitCacheRebuildIfSupported(rep)
	}
}

func (n NlogRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range n {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

func (n NlogRepositories) GetRepName(ctx context.Context) (string, error) {
	return "NlogReps", nil
}

func (n NlogRepositories) Close(ctx context.Context) error {
	reps, err := n.UnWrapTyped()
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

func (n NlogRepositories) FindNlog(ctx context.Context, query *find.FindQuery) ([]Nlog, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, n.findNlog)
}

func (n NlogRepositories) findNlog(ctx context.Context, query *find.FindQuery) ([]Nlog, error) {
	matchNlogs := map[string]Nlog{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Nlog, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
		err := threads.Go(ctx, wg, func() {
			matchNlogsInRep, err := rep.FindNlog(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNlogsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find nlog: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Nlog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNlogsInRep := <-ch:
			if matchNlogsInRep == nil {
				continue loop
			}
			for _, kyou := range matchNlogsInRep {
				key := kyou.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", kyou.UpdateTime.Unix())
				}
				if existNlog, exist := matchNlogs[key]; exist {
					if kyou.UpdateTime.After(existNlog.UpdateTime) {
						matchNlogs[key] = kyou
					}
				} else {
					matchNlogs[key] = kyou
				}
			}
		default:
			break loop
		}
	}

	matchNlogsList := []Nlog{}
	for _, kyou := range matchNlogs {

		matchNlogsList = append(matchNlogsList, kyou)
	}
	return matchNlogsList, nil
}

func (n NlogRepositories) GetNlog(ctx context.Context, id string, updateTime *time.Time) (*Nlog, error) {
	var matchNlog *Nlog
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Nlog, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
		err := threads.Go(ctx, wg, func() {
			matchNlogInRep, err := rep.GetNlog(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNlogInRep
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
			err = errors.Join(err, fmt.Errorf("error at get nlog: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Nlog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNlogInRep := <-ch:
			if matchNlogInRep == nil {
				continue loop
			}
			if matchNlog != nil {
				if matchNlogInRep.UpdateTime.After(matchNlog.UpdateTime) {
					matchNlog = matchNlogInRep
				}
			} else {
				matchNlog = matchNlogInRep
			}
		default:
			break loop
		}
	}

	return matchNlog, nil
}

func (n NlogRepositories) GetNlogHistories(ctx context.Context, id string) ([]Nlog, error) {
	kyouHistories := map[string]Nlog{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Nlog, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
		err := threads.Go(ctx, wg, func() {
			matchNlogsInRep, err := rep.GetNlogHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNlogsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get nlog histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Nlog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNlogsInRep := <-ch:
			if matchNlogsInRep == nil {
				continue loop
			}
			for _, kyou := range matchNlogsInRep {
				if existNlog, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existNlog.UpdateTime) {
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

	kyouHistoriesList := []Nlog{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b Nlog) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (n NlogRepositories) GetNlogHistoriesByRepName(ctx context.Context, id string, repName *string) ([]Nlog, error) {
	kyouHistories := map[string]Nlog{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Nlog, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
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

			matchNlogsInRep, err := rep.GetNlogHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNlogsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get nlog histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Nlog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNlogsInRep := <-ch:
			if matchNlogsInRep == nil {
				continue loop
			}
			for _, kyou := range matchNlogsInRep {
				if existNlog, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existNlog.UpdateTime) {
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

	kyouHistoriesList := []Nlog{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b Nlog) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (n NlogRepositories) AddNlogInfo(ctx context.Context, nlog Nlog) error {
	err := fmt.Errorf("not implements NlogReps.AddNlogInfo")
	return err
}

func (n NlogRepositories) UnWrapTyped() ([]NlogRepository, error) {
	unwraped := []NlogRepository{}
	for _, rep := range n {
		u, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unwraped = append(unwraped, u...)
	}
	return unwraped, nil
}

func (n NlogRepositories) UnWrap() ([]Repository, error) {
	repositories := []Repository{}
	for _, rep := range n {
		unwraped, err := rep.UnWrap()
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, unwraped...)
	}
	return repositories, nil
}

func (n NlogRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	allAddrs := []gkill_cache.LatestDataRepositoryAddress{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []gkill_cache.LatestDataRepositoryAddress, len(n))
	errch := make(chan error, len(n))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range n {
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
