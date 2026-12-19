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

type NotificationRepositories []NotificationRepository

func (t NotificationRepositories) FindNotifications(ctx context.Context, query *find.FindQuery) ([]Notification, error) {
	// IDを渡されすぎているときは分割して検索する。理由はmaxIDsPerFindQueryを参照
	return findChunkedByIDs(ctx, query, t.findNotifications)
}

func (t NotificationRepositories) findNotifications(ctx context.Context, query *find.FindQuery) ([]Notification, error) {
	matchNotifications := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.FindNotifications(ctx, query)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find notification: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				key := notification.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", notification.UpdateTime.Unix())
				}

				if existNotification, exist := matchNotifications[key]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						matchNotifications[key] = notification
					}
				} else {
					matchNotifications[key] = notification
				}
			}
		default:
			break loop
		}
	}

	matchNotificationsList := []Notification{}
	for _, notification := range matchNotifications {
		if !query.IncludeDeletedData && notification.IsDeleted {
			continue
		}
		matchNotificationsList = append(matchNotificationsList, notification)
	}

	return matchNotificationsList, nil
}

func (t NotificationRepositories) Close(ctx context.Context) error {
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

func (t NotificationRepositories) GetNotification(ctx context.Context, id string, updateTime *time.Time) (*Notification, error) {
	var matchNotification *Notification
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Notification, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchNotificationInRep, err := rep.GetNotification(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationInRep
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
			err = errors.Join(err, fmt.Errorf("error at get notification: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationInRep := <-ch:
			if matchNotificationInRep == nil {
				continue loop
			}
			if matchNotification != nil {
				if matchNotificationInRep.UpdateTime.After(matchNotification.UpdateTime) {
					matchNotification = matchNotificationInRep
				}
			} else {
				matchNotification = matchNotificationInRep
			}
		default:
			break loop
		}
	}

	return matchNotification, nil
}

func (t NotificationRepositories) GetNotificationsByTargetID(ctx context.Context, target_id string) ([]Notification, error) {
	matchNotifications := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.GetNotificationsByTargetID(ctx, target_id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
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
			err = errors.Join(err, fmt.Errorf("error at get notifications by target id: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := matchNotifications[notification.ID]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						matchNotifications[notification.ID] = notification
					}
				} else {
					matchNotifications[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range matchNotifications {
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}

func (t NotificationRepositories) GetNotificationsBetweenNotificationTime(ctx context.Context, startTime time.Time, endTime time.Time) ([]Notification, error) {
	matchNotifications := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.GetNotificationsBetweenNotificationTime(ctx, startTime, endTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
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
			err = errors.Join(err, fmt.Errorf("error at get notifications between notification time: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := matchNotifications[notification.ID]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						matchNotifications[notification.ID] = notification
					}
				} else {
					matchNotifications[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range matchNotifications {
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}

func (t NotificationRepositories) UpdateCache(ctx context.Context) error {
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

	// エラー集約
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
func (t NotificationRepositories) CommitCacheRebuild() {
	for _, rep := range t {
		commitCacheRebuildIfSupported(rep)
	}
}

func (t NotificationRepositories) LastUpdateCacheChanged() bool {
	for _, rep := range t {
		if rep.LastUpdateCacheChanged() {
			return true
		}
	}
	return false
}

func (t NotificationRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range t {
		query := &find.FindQuery{
			IDs: ids,
		}
		notifications, err := rep.FindNotifications(ctx, query)
		if len(notifications) == 0 || err != nil {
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

func (t NotificationRepositories) GetRepName(ctx context.Context) (string, error) {
	return "NotificationReps", nil
}

func (t NotificationRepositories) GetNotificationHistories(ctx context.Context, id string) ([]Notification, error) {
	notificationHistories := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(t))
	errch := make(chan error, len(t))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range t {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.GetNotificationHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get notification histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
					}
				} else {
					notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range notificationHistories {
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}

func (t NotificationRepositories) GetNotificationHistoriesByRepName(ctx context.Context, id string, repName *string) ([]Notification, error) {
	notificationHistories := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(t))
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

			matchNotificationsInRep, err := rep.GetNotificationHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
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
			err = errors.Join(err, fmt.Errorf("error at find get notification histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
					}
				} else {
					notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range notificationHistories {
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}

func (t NotificationRepositories) AddNotificationInfo(ctx context.Context, text Notification) error {
	err := fmt.Errorf("not implements NotificationReps.AddNotificationInfo")
	return err
}

func (t NotificationRepositories) UnWrapTyped() ([]NotificationRepository, error) {
	unWraped := []NotificationRepository{}
	for _, rep := range t {
		unwraped, err := rep.UnWrapTyped()
		if err != nil {
			return nil, err
		}
		unWraped = append(unWraped, unwraped...)
	}
	return unWraped, nil
}

func (t NotificationRepositories) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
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
