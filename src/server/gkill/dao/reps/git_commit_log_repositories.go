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

type GitCommitLogRepositories []GitCommitLogRepository

func (g GitCommitLogRepositories) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	return g.findKyous(ctx, query, true)
}

// FindKyousSequential は各リポジトリを並列化せずに順に検索します。
//
// threads.Goのスロットを保持したままこの集約を呼ぶ場面
// （キャッシュ実装がビルド中フォールバックとして呼ぶときなど）で使ってください。
// threads.Goはプールのスロットを呼び出し元で同期取得するため、
// スロットを保持したまま子のスロットを待つ入れ子を作るとプールが枯渇して止まります。
func (g GitCommitLogRepositories) FindKyousSequential(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	return g.findKyous(ctx, query, false)
}

func (g GitCommitLogRepositories) findKyous(ctx context.Context, query *find.FindQuery, parallel bool) (map[string][]Kyou, error) {
	matchKyous := map[string][]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan map[string][]Kyou, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		findInRep := func() {
			matchKyousInRep, err := rep.FindKyous(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyousInRep
		}
		if !parallel {
			findInRep()
			continue
		}
		err := threads.Go(ctx, wg, findInRep)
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
					if _, exist := matchKyous[kyou.ID]; !exist {
						matchKyous[kyou.ID] = []Kyou{}
					}
					matchKyous[kyou.ID] = append(matchKyous[kyou.ID], kyou)
				}
			}
		default:
			break loop
		}
	}

	return matchKyous, nil
}

func (g GitCommitLogRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	return g.getKyou(ctx, id, updateTime, true)
}

// GetKyouSequential は各リポジトリを並列化せずに順に取得します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装のビルド中フォールバック）で使ってください。
func (g GitCommitLogRepositories) GetKyouSequential(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	return g.getKyou(ctx, id, updateTime, false)
}

func (g GitCommitLogRepositories) getKyou(ctx context.Context, id string, updateTime *time.Time, parallel bool) (*Kyou, error) {
	var matchKyou *Kyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Kyou, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		getInRep := func() {
			matchKyouInRep, err := rep.GetKyou(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyouInRep
		}
		if !parallel {
			getInRep()
			continue
		}
		err := threads.Go(ctx, wg, getInRep)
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

func (g GitCommitLogRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	return g.getKyouHistories(ctx, id, true)
}

// GetKyouHistoriesSequential は各リポジトリを並列化せずに順に取得します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装のビルド中フォールバック）で使ってください。
func (g GitCommitLogRepositories) GetKyouHistoriesSequential(ctx context.Context, id string) ([]Kyou, error) {
	return g.getKyouHistories(ctx, id, false)
}

func (g GitCommitLogRepositories) getKyouHistories(ctx context.Context, id string, parallel bool) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		getInRep := func() {
			matchKyousInRep, err := rep.GetKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyousInRep
		}
		if !parallel {
			getInRep()
			continue
		}
		err := threads.Go(ctx, wg, getInRep)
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

func (g GitCommitLogRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}
	for _, rep := range g {
		kyous, err := rep.GetPath(ctx, id)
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

func (g GitCommitLogRepositories) UpdateCache(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(g))
	defer close(errch)

	for _, rep := range g {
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

func (g GitCommitLogRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range g {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

func (g GitCommitLogRepositories) GetRepName(ctx context.Context) (string, error) {
	return "GitCommitLogReps", nil
}

func (g GitCommitLogRepositories) Close(ctx context.Context) error {
	reps, err := g.UnWrapTyped()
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

func (g GitCommitLogRepositories) FindGitCommitLog(ctx context.Context, query *find.FindQuery) ([]GitCommitLog, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, func(ctx context.Context, chunked *find.FindQuery) ([]GitCommitLog, error) {
		return g.findGitCommitLog(ctx, chunked, true)
	})
}

// FindGitCommitLogSequential は各リポジトリを並列化せずに順に検索します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装のビルド中フォールバック）で使ってください。
func (g GitCommitLogRepositories) FindGitCommitLogSequential(ctx context.Context, query *find.FindQuery) ([]GitCommitLog, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, func(ctx context.Context, chunked *find.FindQuery) ([]GitCommitLog, error) {
		return g.findGitCommitLog(ctx, chunked, false)
	})
}

func (g GitCommitLogRepositories) findGitCommitLog(ctx context.Context, query *find.FindQuery, parallel bool) ([]GitCommitLog, error) {
	matchGitCommitLogs := map[string]GitCommitLog{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []GitCommitLog, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		findInRep := func() {
			matchGitCommitLogsInRep, err := rep.FindGitCommitLog(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchGitCommitLogsInRep
		}
		if !parallel {
			findInRep()
			continue
		}
		err := threads.Go(ctx, wg, findInRep)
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
			err = errors.Join(err, fmt.Errorf("error at find git commit log: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// GitCommitLog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchGitCommitLogsInRep := <-ch:
			if matchGitCommitLogsInRep == nil {
				continue loop
			}
			for _, kyou := range matchGitCommitLogsInRep {
				if existGitCommitLog, exist := matchGitCommitLogs[kyou.ID]; exist {
					if kyou.UpdateTime.After(existGitCommitLog.UpdateTime) {
						matchGitCommitLogs[kyou.ID] = kyou
					}
				} else {
					matchGitCommitLogs[kyou.ID] = kyou
				}
			}
		default:
			break loop
		}
	}

	matchGitCommitLogsList := []GitCommitLog{}
	for _, kyou := range matchGitCommitLogs {

		matchGitCommitLogsList = append(matchGitCommitLogsList, kyou)
	}
	return matchGitCommitLogsList, nil
}

// FindGitCommitLogByIDs 指定IDのGitCommitLogを全リポジトリから並列取得する
func (g GitCommitLogRepositories) FindGitCommitLogByIDs(ctx context.Context, ids []string) ([]GitCommitLog, error) {
	return g.findGitCommitLogByIDs(ctx, ids, true)
}

// FindGitCommitLogByIDsSequential は各リポジトリを並列化せずに順に取得します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装のビルド中フォールバック）で使ってください。
func (g GitCommitLogRepositories) FindGitCommitLogByIDsSequential(ctx context.Context, ids []string) ([]GitCommitLog, error) {
	return g.findGitCommitLogByIDs(ctx, ids, false)
}

func (g GitCommitLogRepositories) findGitCommitLogByIDs(ctx context.Context, ids []string, parallel bool) ([]GitCommitLog, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	matchGitCommitLogs := map[string]GitCommitLog{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []GitCommitLog, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		findInRep := func() {
			logs, err := rep.FindGitCommitLogByIDs(ctx, ids)
			if err != nil {
				errch <- err
				return
			}
			ch <- logs
		}
		if !parallel {
			findInRep()
			continue
		}
		err := threads.Go(ctx, wg, findInRep)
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
			err = errors.Join(err, fmt.Errorf("error at find git commit log by ids: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// GitCommitLog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case logsInRep := <-ch:
			if logsInRep == nil {
				continue loop
			}
			for _, log := range logsInRep {
				if existLog, exist := matchGitCommitLogs[log.ID]; exist {
					if log.UpdateTime.After(existLog.UpdateTime) {
						matchGitCommitLogs[log.ID] = log
					}
				} else {
					matchGitCommitLogs[log.ID] = log
				}
			}
		default:
			break loop
		}
	}

	result := make([]GitCommitLog, 0, len(matchGitCommitLogs))
	for _, log := range matchGitCommitLogs {
		result = append(result, log)
	}
	return result, nil
}

func (g GitCommitLogRepositories) GetGitCommitLog(ctx context.Context, id string, updateTime *time.Time) (*GitCommitLog, error) {
	return g.getGitCommitLog(ctx, id, updateTime, true)
}

// GetGitCommitLogSequential は各リポジトリを並列化せずに順に取得します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装のビルド中フォールバック）で使ってください。
func (g GitCommitLogRepositories) GetGitCommitLogSequential(ctx context.Context, id string, updateTime *time.Time) (*GitCommitLog, error) {
	return g.getGitCommitLog(ctx, id, updateTime, false)
}

func (g GitCommitLogRepositories) getGitCommitLog(ctx context.Context, id string, updateTime *time.Time, parallel bool) (*GitCommitLog, error) {
	var matchGitCommitLog *GitCommitLog
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *GitCommitLog, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		getInRep := func() {
			matchGitCommitLogInRep, err := rep.GetGitCommitLog(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchGitCommitLogInRep
		}
		if !parallel {
			getInRep()
			continue
		}
		err := threads.Go(ctx, wg, getInRep)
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
			err = errors.Join(err, fmt.Errorf("error at get git commit log: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// GitCommitLog集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchGitCommitLogInRep := <-ch:
			if matchGitCommitLogInRep == nil {
				continue loop
			}
			if matchGitCommitLog != nil {
				if matchGitCommitLogInRep.UpdateTime.After(matchGitCommitLog.UpdateTime) {
					matchGitCommitLog = matchGitCommitLogInRep
				}
			} else {
				matchGitCommitLog = matchGitCommitLogInRep
			}
		default:
			break loop
		}
	}

	return matchGitCommitLog, nil
}

func (g GitCommitLogRepositories) UnWrapTyped() ([]GitCommitLogRepository, error) {
	unwraped := []GitCommitLogRepository{}
	for _, rep := range g {
		u, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unwraped = append(unwraped, u...)
	}
	return unwraped, nil
}

func (g GitCommitLogRepositories) UnWrap() ([]Repository, error) {
	repositories := []Repository{}
	for _, rep := range g {
		unwraped, err := rep.UnWrap()
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, unwraped...)
	}
	return repositories, nil
}

func (g GitCommitLogRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	return g.getLatestDataRepositoryAddress(ctx, updateCache, true)
}

// GetLatestDataRepositoryAddressSequential は各リポジトリを並列化せずに順に取得します。
// threads.Goのスロットを保持したまま呼ぶ場面（キャッシュ実装からの委譲）で使ってください。
func (g GitCommitLogRepositories) GetLatestDataRepositoryAddressSequential(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	return g.getLatestDataRepositoryAddress(ctx, updateCache, false)
}

func (g GitCommitLogRepositories) getLatestDataRepositoryAddress(ctx context.Context, updateCache bool, parallel bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	allAddrs := []gkill_cache.LatestDataRepositoryAddress{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []gkill_cache.LatestDataRepositoryAddress, len(g))
	errch := make(chan error, len(g))
	defer close(ch)
	defer close(errch)

	// 並列処理（入れ子から呼ばれたときは逐次）
	for _, rep := range g {
		getInRep := func() {
			addrs, err := rep.GetLatestDataRepositoryAddress(ctx, updateCache)
			if err != nil {
				errch <- err
				return
			}
			ch <- addrs
		}
		if !parallel {
			getInRep()
			continue
		}
		err := threads.Go(ctx, wg, getInRep)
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
