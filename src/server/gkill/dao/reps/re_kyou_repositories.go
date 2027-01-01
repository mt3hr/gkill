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

type ReKyouRepositories struct {
	ReKyouRepositories []ReKyouRepository
	GkillRepositories  *GkillRepositories
}

// collectNonReKyouRepositories はReKyou自身を除いた検索対象リポジトリを集めます。
//
// ReKyouはタイトルを持たないためワード検索をターゲットKyouへ委譲します。
// その委譲先からReKyou自身を外さないと無限再帰になるのでここで除きます。
//
// MiReKyouは含めます。ReKyouはMiReKyouをターゲットにできるので、
// 含めないとそのReKyouがワード検索から漏れます。
// 逆に GetRepositoriesWithoutMiReKyouRep へ ReKyouReps を足してはいけません
// （ReKyou→MiReKyou→ReKyou→… で無限再帰します。非対称は意図的です）。
//
// 同じ集計が ReKyouRepositories / sqlite3Impl / cachedImpl の3実装に要るので、
// 1箇所だけ足し忘れる事故を防ぐためここに集約しています。
func (g *GkillRepositories) collectNonReKyouRepositories() Repositories {
	if g == nil {
		return nil
	}
	return append(g.collectTargetDataRepositories(), g.collectMiReKyouRepositories()...)
}

func cloneRepositoriesWithoutReKyou(original *GkillRepositories, withoutRekyouReps Repositories) *GkillRepositories {
	cloned := *original
	cloned.Reps = append(Repositories(nil), withoutRekyouReps...)
	cloned.ReKyouReps = ReKyouRepositories{
		ReKyouRepositories: nil,
		GkillRepositories:  &cloned,
	}
	return &cloned
}

func (r *ReKyouRepositories) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	matchKyous := map[string][]Kyou{}

	// 未削除ReKyouを抽出
	notDeletedAllReKyous := []ReKyou{}
	allReKyous, err := r.GetReKyousAllLatest(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rekyous all latest :%w", err)
		return nil, err
	}
	for _, rekyou := range allReKyous {
		if !rekyou.IsDeleted {
			notDeletedAllReKyous = append(notDeletedAllReKyous, rekyou)
		}
	}

	repsWithoutRekyou, err := r.GetRepositoriesWithoutReKyouRep(ctx)
	if err != nil {
		err = fmt.Errorf("error at get repositories: %w", err)
		return nil, err
	}

	// リポジトリ群をたどれない場合はターゲット解決を行わずすべて通す（MiReKyouのallowAllと同じ扱い）
	allowAllTargets := repsWithoutRekyou == nil

	if !allowAllTargets {
		if err := repsWithoutRekyou.EnsureLatestDataRepositoryAddresses(ctx); err != nil {
			err = fmt.Errorf("error at get all latest data repository addresses: %w", err)
			return nil, err
		}
	}

	// ワードフィルタ: ワード指定が非nilの場合、Targetに対してワード検索を実行しマッチしたIDを収集する
	// allowAllTargetsのときrepsWithoutRekyouはnilなので、先に確かめて除外する
	wordMatchTargetIDs := map[string]bool{}
	useWordFilter := !allowAllTargets && isWordFilterEnabled(query)
	if useWordFilter {
		// この集約は ReKyou 自身のIDで絞らない（下のループ）ので、候補は未削除の全件
		// 委譲は候補のReKyouの参照先IDに絞って引く（target_resolution_memo.go）
		wordMatchTargetIDs, err = resolveReKyouWordMatchTargetIDs(ctx, repsWithoutRekyou.collectTargetDataRepositories(), repsWithoutRekyou.collectMiReKyouRepositories(), query, reKyouCandidateTargetIDs(notDeletedAllReKyous, nil))
		if err != nil {
			return nil, err
		}
	}

	for _, rekyou := range notDeletedAllReKyous {
		if rekyou.IsDeleted {
			continue
		}
		// ターゲットが消えているReKyouは検索結果に出さない。
		// 他2実装（sqlite3Impl / cachedImpl）と条件を揃えるためIsDeletedも見る
		if !allowAllTargets {
			latestDataRepositoryAddress, existAddress := repsWithoutRekyou.GetLatestDataRepositoryAddress(rekyou.TargetID)
			if !existAddress || latestDataRepositoryAddress.IsDeleted {
				continue
			}
		}
		// ワードフィルタが有効な場合、TargetIDがマッチしなければスキップ
		if useWordFilter {
			if !wordMatchTargetIDs[rekyou.TargetID] {
				continue
			}
		}

		// 存在すれば検索ヒットとする
		kyou := Kyou{}
		kyou.IsDeleted = rekyou.IsDeleted
		kyou.ID = rekyou.ID
		kyou.RepName = rekyou.RepName
		kyou.RelatedTime = rekyou.RelatedTime
		kyou.DataType = rekyou.DataType
		kyou.CreateTime = rekyou.CreateTime
		kyou.CreateApp = rekyou.CreateApp
		kyou.CreateDevice = rekyou.CreateDevice
		kyou.CreateUser = rekyou.CreateUser
		kyou.UpdateTime = rekyou.UpdateTime
		kyou.UpdateApp = rekyou.UpdateApp
		kyou.UpdateUser = rekyou.UpdateUser
		kyou.UpdateDevice = rekyou.UpdateDevice
		if _, exist := matchKyous[kyou.ID]; !exist {
			matchKyous[kyou.ID] = []Kyou{}
		}

		key := kyou.ID
		if !query.OnlyLatestData {
			key += fmt.Sprintf("%d", kyou.UpdateTime.Unix())
		}
		matchKyous[key] = append(matchKyous[key], kyou)
	}
	return matchKyous, nil
}

func (r *ReKyouRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var matchKyou *Kyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Kyou, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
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

func (r *ReKyouRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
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

func (r *ReKyouRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range r.ReKyouRepositories {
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

func (r *ReKyouRepositories) UpdateCache(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(errch)

	for _, rep := range r.ReKyouRepositories {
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
func (r *ReKyouRepositories) CommitCacheRebuild() {
	for _, rep := range r.ReKyouRepositories {
		commitCacheRebuildIfSupported(rep)
	}
}

func (r *ReKyouRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range r.ReKyouRepositories {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

// GetRepName は集約の**表示名**を返します。実在するリポジトリの名前ではありません。
// **Kyou.RepName / REP_NAME 列に入れてはいけません。** 入れると find_filter.go の
// filterKyousByRepName が「非空で、指定repに無い名前」として結果から除外します。
// 書き込むrepの名前が要るときは GkillRepositories.WriteReKyouRep.GetRepName を使ってください。
func (r *ReKyouRepositories) GetRepName(ctx context.Context) (string, error) {
	return "ReKyou", nil
}

func (r *ReKyouRepositories) Close(ctx context.Context) error {
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
		err := threads.Go(ctx, wg, func() {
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

func (r *ReKyouRepositories) FindReKyou(ctx context.Context, query *find.FindQuery) ([]ReKyou, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, r.findReKyou)
}

func (r *ReKyouRepositories) findReKyou(ctx context.Context, query *find.FindQuery) ([]ReKyou, error) {
	matchReKyous := []ReKyou{}

	// 未削除ReKyouを抽出
	notDeletedAllReKyous := []ReKyou{}
	allReKyous, err := r.GetReKyousAllLatest(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rekyous all latest :%w", err)
		return nil, err
	}
	for _, rekyou := range allReKyous {
		if !rekyou.IsDeleted {
			notDeletedAllReKyous = append(notDeletedAllReKyous, rekyou)
		}
	}

	repsWithoutRekyou, err := r.GetRepositoriesWithoutReKyouRep(ctx)
	if err != nil {
		err = fmt.Errorf("error at get without rekyou: %w", err)
		return nil, err
	}

	// リポジトリ群をたどれない場合はターゲット解決を行わずすべて通す（MiReKyouのallowAllと同じ扱い）
	allowAllTargets := repsWithoutRekyou == nil

	if !allowAllTargets {
		if err := repsWithoutRekyou.EnsureLatestDataRepositoryAddresses(ctx); err != nil {
			err = fmt.Errorf("error at get all latest data repository addresses: %w", err)
			return nil, err
		}
	}

	for _, rekyou := range notDeletedAllReKyous {
		if rekyou.IsDeleted {
			continue
		}
		if !allowAllTargets {
			if _, ok := repsWithoutRekyou.GetLatestDataRepositoryAddress(rekyou.TargetID); !ok {
				continue
			}
		}
		matchReKyous = append(matchReKyous, rekyou)
	}
	return matchReKyous, nil
}

func (r *ReKyouRepositories) GetReKyou(ctx context.Context, id string, updateTime *time.Time) (*ReKyou, error) {
	var matchReKyou *ReKyou
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *ReKyou, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
		err := threads.Go(ctx, wg, func() {
			matchReKyouInRep, err := rep.GetReKyou(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchReKyouInRep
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
			err = errors.Join(err, fmt.Errorf("error at get rekyou: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// ReKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchReKyouInRep := <-ch:
			if matchReKyouInRep == nil {
				continue loop
			}
			if matchReKyou != nil {
				if matchReKyouInRep.UpdateTime.After(matchReKyou.UpdateTime) {
					matchReKyou = matchReKyouInRep
				}
			} else {
				matchReKyou = matchReKyouInRep
			}
		default:
			break loop
		}
	}

	return matchReKyou, nil
}

func (r *ReKyouRepositories) GetReKyouHistories(ctx context.Context, id string) ([]ReKyou, error) {
	kyouHistories := map[string]ReKyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []ReKyou, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
		err := threads.Go(ctx, wg, func() {
			matchReKyousInRep, err := rep.GetReKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchReKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get rekyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// ReKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchReKyousInRep := <-ch:
			if matchReKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchReKyousInRep {
				if existReKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existReKyou.UpdateTime) {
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

	kyouHistoriesList := []ReKyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b ReKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (r *ReKyouRepositories) GetReKyouHistoriesByRepName(ctx context.Context, id string, repName *string) ([]ReKyou, error) {
	repImpls, err := r.UnWrapTyped()
	if err != nil {
		return nil, err
	}

	kyouHistories := map[string]ReKyou{}
	existErr := false
	wg := &sync.WaitGroup{}
	ch := make(chan []ReKyou, len(repImpls))
	errch := make(chan error, len(repImpls))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range repImpls {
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

			matchReKyousInRep, err := rep.GetReKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchReKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get rekyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// ReKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchReKyousInRep := <-ch:
			if matchReKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchReKyousInRep {
				if existReKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existReKyou.UpdateTime) {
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

	kyouHistoriesList := []ReKyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b ReKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (r *ReKyouRepositories) AddReKyouInfo(ctx context.Context, rekyou ReKyou) error {
	err := fmt.Errorf("not implements ReKyouReps.AddReKyouInfo")
	return err
}

func (r *ReKyouRepositories) GetReKyousAllLatest(ctx context.Context) ([]ReKyou, error) {
	matchReKyous := map[string]ReKyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []ReKyou, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
		err := threads.Go(ctx, wg, func() {
			matchReKyousInRep, err := rep.GetReKyousAllLatest(ctx)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchReKyousInRep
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
			err = errors.Join(err, fmt.Errorf("error at find rekyou: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// ReKyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchReKyousInRep := <-ch:
			if matchReKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchReKyousInRep {
				if existReKyou, exist := matchReKyous[kyou.ID]; exist {
					if kyou.UpdateTime.After(existReKyou.UpdateTime) {
						matchReKyous[kyou.ID] = kyou
					}
				} else {
					matchReKyous[kyou.ID] = kyou
				}
			}
		default:
			break loop
		}
	}

	matchReKyousList := []ReKyou{}
	for _, kyou := range matchReKyous {

		matchReKyousList = append(matchReKyousList, kyou)
	}

	slices.SortFunc(matchReKyousList, func(a, b ReKyou) int {
		return b.RelatedTime.Compare(a.RelatedTime)
	})
	return matchReKyousList, nil
}

// GetReKyousByTargetID は targetID のKyouをリポストしている未削除ReKyouをUpdateTimeの新しい順に返します。
//
// IDごとの最新版だけが対象です。
// 参照先Kyouが削除済みかどうかは見ません。FindKyous が持つ参照先削除フィルタ
// （GetLatestDataRepositoryAddress の IsDeleted を見るもの）は意図的に適用していません。
// 逆引きの目的は「参照している側」の列挙であり、参照先の生死は呼び出し元の関心事だからです。
// GetReKyousAllLatest をもとにしているのは、そのフィルタを持ち込まずに済むためでもあります。
//
// 内部で並列集約するため threads.Go のスロットを保持したまま呼ばないでください。
func (r *ReKyouRepositories) GetReKyousByTargetID(ctx context.Context, target_id string) ([]ReKyou, error) {
	allLatestReKyous, err := r.GetReKyousAllLatest(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rekyous by target id target id = %s: %w", target_id, err)
		return nil, err
	}

	matchReKyous := []ReKyou{}
	for _, rekyou := range allLatestReKyous {
		if rekyou.TargetID != target_id {
			continue
		}
		if rekyou.IsDeleted {
			continue
		}
		matchReKyous = append(matchReKyous, rekyou)
	}

	slices.SortFunc(matchReKyous, func(a, b ReKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})
	return matchReKyous, nil
}

func (r *ReKyouRepositories) GetRepositoriesWithoutReKyouRep(ctx context.Context) (*GkillRepositories, error) {
	if r.GkillRepositories == nil {
		// リポジトリ群をたどれない場合はターゲット解決を行わない。呼び出し側で判定する
		return nil, nil
	}
	return cloneRepositoriesWithoutReKyou(r.GkillRepositories, r.GkillRepositories.collectNonReKyouRepositories()), nil
}

func (r *ReKyouRepositories) UnWrapTyped() ([]ReKyouRepository, error) {
	unwraped := []ReKyouRepository{}
	for _, rep := range r.ReKyouRepositories {
		u, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unwraped = append(unwraped, u...)
	}
	return unwraped, nil
}

func (r *ReKyouRepositories) UnWrap() ([]Repository, error) {
	repositories := []Repository{}
	for _, rep := range r.ReKyouRepositories {
		unwraped, err := rep.UnWrap()
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, unwraped...)
	}
	return repositories, nil
}

func (r *ReKyouRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	allAddrs := []gkill_cache.LatestDataRepositoryAddress{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []gkill_cache.LatestDataRepositoryAddress, len(r.ReKyouRepositories))
	errch := make(chan error, len(r.ReKyouRepositories))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range r.ReKyouRepositories {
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
