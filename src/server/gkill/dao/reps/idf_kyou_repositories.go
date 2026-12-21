package reps

import (
	"context"
	"errors"
	"fmt"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

type IDFKyouRepositories []IDFKyouRepository

func (i IDFKyouRepositories) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	matchKyous := map[string][]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan map[string][]Kyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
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

func (i IDFKyouRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var matchKyou *Kyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Kyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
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

func (i IDFKyouRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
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
	return kyouHistoriesList, nil
}

func (i IDFKyouRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range i {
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

func (i IDFKyouRepositories) UpdateCache(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(i))
	defer close(errch)

	for _, rep := range i {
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
func (i IDFKyouRepositories) CommitCacheRebuild() {
	for _, rep := range i {
		commitCacheRebuildIfSupported(rep)
	}
}

func (i IDFKyouRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range i {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

func (i IDFKyouRepositories) GetRepName(ctx context.Context) (string, error) {
	return "IDFKyouReps", nil
}

func (i IDFKyouRepositories) Close(ctx context.Context) error {
	reps, err := i.UnWrapTyped()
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

func (i IDFKyouRepositories) FindIDFKyou(ctx context.Context, query *find.FindQuery) ([]IDFKyou, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, i.findIDFKyou)
}

func (i IDFKyouRepositories) findIDFKyou(ctx context.Context, query *find.FindQuery) ([]IDFKyou, error) {
	matchIDFKyous := map[string]IDFKyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []IDFKyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
		err := threads.Go(ctx, wg, func() {
			matchIDFKyousInRep, err := rep.FindIDFKyou(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchIDFKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find idfkyou: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// IDFKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchIDFKyousInRep := <-ch:
			if matchIDFKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchIDFKyousInRep {
				key := kyou.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", kyou.UpdateTime.Unix())
				}
				if existIDFKyou, exist := matchIDFKyous[key]; exist {
					if kyou.UpdateTime.After(existIDFKyou.UpdateTime) {
						matchIDFKyous[key] = kyou
					}
				} else {
					matchIDFKyous[key] = kyou
				}
			}
		default:
			break loop
		}
	}

	matchIDFKyousList := []IDFKyou{}
	for _, kyou := range matchIDFKyous {

		matchIDFKyousList = append(matchIDFKyousList, kyou)
	}
	return matchIDFKyousList, nil
}

func (i IDFKyouRepositories) GetIDFKyou(ctx context.Context, id string, updateTime *time.Time) (*IDFKyou, error) {
	var matchIDFKyou *IDFKyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *IDFKyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
		err := threads.Go(ctx, wg, func() {
			matchIDFKyouInRep, err := rep.GetIDFKyou(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchIDFKyouInRep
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
			err = errors.Join(err, fmt.Errorf("error at get idfkyou: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// IDFKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchIDFKyouInRep := <-ch:
			if matchIDFKyouInRep == nil {
				continue loop
			}
			if matchIDFKyou != nil {
				if matchIDFKyouInRep.UpdateTime.After(matchIDFKyou.UpdateTime) {
					matchIDFKyou = matchIDFKyouInRep
				}
			} else {
				matchIDFKyou = matchIDFKyouInRep
			}
		default:
			break loop
		}
	}

	return matchIDFKyou, nil
}

func (i IDFKyouRepositories) GetIDFKyouByTargetFile(ctx context.Context, targetFile string) (*IDFKyou, error) {
	var matchIDFKyou *IDFKyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *IDFKyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
		err := threads.Go(ctx, wg, func() {
			matchIDFKyouInRep, err := rep.GetIDFKyouByTargetFile(ctx, targetFile)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchIDFKyouInRep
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
			err = errors.Join(err, fmt.Errorf("error at get idfkyou by target file: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// IDFKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchIDFKyouInRep := <-ch:
			if matchIDFKyouInRep == nil {
				continue loop
			}
			if matchIDFKyou != nil {
				if matchIDFKyouInRep.UpdateTime.After(matchIDFKyou.UpdateTime) {
					matchIDFKyou = matchIDFKyouInRep
				}
			} else {
				matchIDFKyou = matchIDFKyouInRep
			}
		default:
			break loop
		}
	}

	return matchIDFKyou, nil
}

func (i IDFKyouRepositories) GetIDFKyouHistories(ctx context.Context, id string) ([]IDFKyou, error) {
	kyouHistories := map[string]IDFKyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []IDFKyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
		err := threads.Go(ctx, wg, func() {
			matchIDFKyousInRep, err := rep.GetIDFKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchIDFKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get idfkyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// IDFKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchIDFKyousInRep := <-ch:
			if matchIDFKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchIDFKyousInRep {
				if existIDFKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existIDFKyou.UpdateTime) {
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

	kyouHistoriesList := []IDFKyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b IDFKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (i IDFKyouRepositories) GetIDFKyouHistoriesByRepName(ctx context.Context, id string, repName *string) ([]IDFKyou, error) {
	kyouHistories := map[string]IDFKyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []IDFKyou, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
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

			matchIDFKyousInRep, err := rep.GetIDFKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchIDFKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get idfkyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// IDFKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchIDFKyousInRep := <-ch:
			if matchIDFKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchIDFKyousInRep {
				if existIDFKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existIDFKyou.UpdateTime) {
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

	kyouHistoriesList := []IDFKyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b IDFKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (i IDFKyouRepositories) HandleFileServe(w http.ResponseWriter, r *http.Request) {
	http.NotFoundHandler().ServeHTTP(w, r)
}

func (i IDFKyouRepositories) IDF(ctx context.Context) error {
	err := fmt.Errorf("not implements IDFKyouReps.IDF")
	return err
}

func (i IDFKyouRepositories) AddIDFKyouInfo(ctx context.Context, idfKyou IDFKyou) error {
	err := fmt.Errorf("not implements IDFKyouReps.AddIDFKyouInfo")
	return err
}

func (i IDFKyouRepositories) GenerateThumbCache(ctx context.Context) error {
	unwrapedReps, err := i.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at generate thumb cache at idf kyou repositories: %w", err)
		return err
	}

	wg := &sync.WaitGroup{}
	for _, unwrapedRep := range unwrapedReps {
		err := threads.Go(ctx, wg, func() {
			err := unwrapedRep.GenerateThumbCache(ctx)
			if err != nil {
				err = fmt.Errorf("error at generate thumb cache at idf kyou repositories in rep: %w", err)
				slog.Log(ctx, gkill_log.Error, "error at generate thumb cache at idf kyou repositories in rep", "error", fmt.Sprintf("%q", err))
			}
		})
		if err != nil {
			return err
		}
	}
	wg.Wait()
	return nil
}

func (i IDFKyouRepositories) ClearThumbCache(userID string) error {
	defer lockForClearCache()()
	unwrapedReps, err := i.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at clear thumb cache at idf kyou repositories: %w", err)
		return err
	}
	for _, unwrapedRep := range unwrapedReps {
		err := unwrapedRep.ClearThumbCache(userID)
		if err != nil {
			err = fmt.Errorf("error at clear thumb cache at idf kyou repositories in rep: %w", err)
			return err
		}
	}
	return err
}

func (i IDFKyouRepositories) GenerateVideoCache(ctx context.Context) error {
	unwrapedReps, err := i.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at generate video cache at idf kyou repositories: %w", err)
		return err
	}

	wg := &sync.WaitGroup{}
	for _, unwrapedRep := range unwrapedReps {
		err := threads.Go(ctx, wg, func() {
			err := unwrapedRep.GenerateVideoCache(ctx)
			if err != nil {
				err = fmt.Errorf("error at generate video cache at idf kyou repositories in rep: %w", err)
				slog.Log(ctx, gkill_log.Error, "error at generate video cache at idf kyou repositories in rep", "error", fmt.Sprintf("%q", err))
			}
		})
		if err != nil {
			return err
		}
	}
	wg.Wait()
	return nil
}

func (i IDFKyouRepositories) ClearVideoCache(userID string) error {
	defer lockForClearCache()()
	unwrapedReps, err := i.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at clear video cache at idf kyou repositories: %w", err)
		return err
	}
	for _, unwrapedRep := range unwrapedReps {
		err := unwrapedRep.ClearVideoCache(userID)
		if err != nil {
			err = fmt.Errorf("error at clear video cache at idf kyou repositories in rep: %w", err)
			return err
		}
	}
	return err
}

func (i IDFKyouRepositories) ClearZipCache(userID string) error {
	defer lockForClearCache()()
	unwrapedReps, err := i.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at clear zip cache at idf kyou repositories: %w", err)
		return err
	}
	for _, unwrapedRep := range unwrapedReps {
		err := unwrapedRep.ClearZipCache(userID)
		if err != nil {
			err = fmt.Errorf("error at clear zip cache at idf kyou repositories in rep: %w", err)
			return err
		}
	}
	return err
}

func (i IDFKyouRepositories) UnWrapTyped() ([]IDFKyouRepository, error) {
	unwraped := []IDFKyouRepository{}
	for _, rep := range i {
		u, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unwraped = append(unwraped, u...)
	}
	return unwraped, nil
}

func (i IDFKyouRepositories) UnWrap() ([]Repository, error) {
	repositories := []Repository{}
	for _, rep := range i {
		unwraped, err := rep.UnWrap()
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, unwraped...)
	}
	return repositories, nil
}

func (i IDFKyouRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	allAddrs := []gkill_cache.LatestDataRepositoryAddress{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []gkill_cache.LatestDataRepositoryAddress, len(i))
	errch := make(chan error, len(i))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range i {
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
