package gkill_server_api

// Kyou と付随データをまとめて集める処理。
// /api/get_shared_kyous（共有ページ）と「HTML で出力」の両方がここを通る。
//
// **コピーして2実装にしないこと。** ここには、コピーし忘れてもエラーが出ず気づけないものが集まっている
// （とくに collectKyouBundle の中の IDs の扱い。コメントを参照）。

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// kyouBundleOptions は収集の指定。
type kyouBundleOptions struct {
	// UserID / Device は引くリポジトリの所有者。
	// 共有では共有設定に記録されたもの、出力ではセッションのもの
	UserID string
	Device string

	// LocaleName はエラーメッセージの言語
	LocaleName string

	// FindQuery は収集の起点。**中身は書き換えない**（値コピーして使う）
	FindQuery *find.FindQuery

	// ViewType が "mi" のときは、タスク（Mi と MiReKyou）以外の型別データを引かない
	ViewType string

	// TasksOnly が true のときは、タスク（Mi と MiReKyou）の行だけを残し、ほかの型別データを引かない。
	// 題名などを消すのは redactBundleToTaskTimes の仕事で、ここでは消さない
	TasksOnly bool

	// 付随データを含めるか。false の項目は空のまま返る
	IncludeLocations bool
	IncludeTags      bool
	IncludeTexts     bool
	IncludeTimeIss   bool
	// IncludeNotifications は通知を含めるか。共有ページは使わない（常に false）
	IncludeNotifications bool
}

// kyouBundle は集めた結果。どのスライスも nil にはならない。
type kyouBundle struct {
	Kyous []reps.Kyou
	Mis   []reps.Mi

	Kmemos        []reps.Kmemo
	KCs           []reps.KC
	TimeIss       []reps.TimeIs
	Nlogs         []reps.Nlog
	Lantanas      []reps.Lantana
	URLogs        []reps.URLog
	IDFKyous      []reps.IDFKyou
	ReKyous       []reps.ReKyou
	MiReKyous     []reps.MiReKyou
	GitCommitLogs []reps.GitCommitLog

	GPSLogs []reps.GPSLog
	// MatchedGPSRanges は、続けて検索条件に合った時刻の範囲（古い順）
	MatchedGPSRanges []reps.GPSLogRange

	AttachedTags          []reps.Tag
	AttachedTexts         []reps.Text
	AttachedNotifications []reps.Notification
	AttachedTimeIss       []reps.TimeIs
	AttachedTimeIsKyous   []reps.Kyou
}

// newKyouBundle は、どのスライスも nil でない空の kyouBundle を作る。
func newKyouBundle() *kyouBundle {
	return &kyouBundle{
		Kyous:                 []reps.Kyou{},
		Mis:                   []reps.Mi{},
		Kmemos:                []reps.Kmemo{},
		KCs:                   []reps.KC{},
		TimeIss:               []reps.TimeIs{},
		Nlogs:                 []reps.Nlog{},
		Lantanas:              []reps.Lantana{},
		URLogs:                []reps.URLog{},
		IDFKyous:              []reps.IDFKyou{},
		ReKyous:               []reps.ReKyou{},
		MiReKyous:             []reps.MiReKyou{},
		GitCommitLogs:         []reps.GitCommitLog{},
		GPSLogs:               []reps.GPSLog{},
		MatchedGPSRanges:      []reps.GPSLogRange{},
		AttachedTags:          []reps.Tag{},
		AttachedTexts:         []reps.Text{},
		AttachedNotifications: []reps.Notification{},
		AttachedTimeIss:       []reps.TimeIs{},
		AttachedTimeIsKyous:   []reps.Kyou{},
	}
}

// bundleError はログを1行出して GkillError を作る。
// エラーコード・メッセージID・ログ文言は場面ごとに違うので呼び出し側から受ける
// （切り出し前のハンドラが出していたものをそのまま保つため）。
func bundleError(ctx context.Context, localeName string, errorCode string, messageID string, logMessage string, err error) *message.GkillError {
	slog.Log(ctx, gkill_log.Debug, logMessage, "error", fmt.Sprintf("%q", err))
	return &message.GkillError{
		ErrorCode:    errorCode,
		ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: messageID}),
		Cause:        err,
	}
}

// collectKyouBundle は FindQuery を実行して Kyou と型別データ・付随データを集める。
//
// 守ること:
//   - Kyou 一覧は最新版のみ（OnlyLatestData = true）を引き、型別データ・付随データは
//     そのIDに対してバージョンを絞らずに取得する
//   - **検索結果が0件のとき、実体取得の IDs は nil ではなく空スライスにする。**
//     nil は「ID で絞らない」の意味なので、実体取得（FindKmemo 等）がタグ・打刻・
//     実行中といった条件を解釈しないぶん絞り込まれず、共有していない記録の本文まで返る。
//     /api/get_shared_kyous は wrapNoAuth（共有IDを知っていれば誰でも呼び出せる）なので、
//     これがそのまま第三者への漏洩になる
func (g *GkillServerAPI) collectKyouBundle(ctx context.Context, opts *kyouBundleOptions) (*kyouBundle, *message.GkillError) {
	userID := opts.UserID
	device := opts.Device
	localeName := opts.LocaleName

	repositories, err := g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		return nil, bundleError(ctx, localeName, message.RepositoriesGetError,
			"FAILED_GET_KYOU_MESSAGE", "error at get repositories user id", err)
	}

	// 呼び出し側の FindQuery を書き換えないよう値コピーしてから設定を足す
	findQueryValue := *opts.FindQuery
	findQuery := &findQueryValue
	findQuery.OnlyLatestData = true

	bundle := newKyouBundle()

	// Kyou
	findFilter := &api.FindFilter{}
	kyous, _, err := findFilter.FindKyous(ctx, userID, device, g.GkillDAOManager, findQuery)
	if err != nil {
		err = fmt.Errorf("error at find Kyous user id = %s device = %s: %w", userID, device, err)
		return nil, bundleError(ctx, localeName, message.FindKyousShareKyouError,
			"FAILED_GET_KYOU_MESSAGE", "error at find Kyous user id", err)
	}
	if opts.TasksOnly {
		kyous = keepTaskKyous(kyous)
	}
	bundle.Kyous = kyous

	findQueryValueForKyouInstances := *findQuery
	// 見つかった記録の ID で取得するので、組み合わせた条件はもう要らない
	findQueryValueForKyouInstances.And, findQueryValueForKyouInstances.Or = nil, nil
	findQueryForKyouInstances := &findQueryValueForKyouInstances
	findQueryForKyouInstances.IncludeCreateMi = true
	findQueryForKyouInstances.IncludeStartMi = true
	findQueryForKyouInstances.IncludeCheckMi = true
	findQueryForKyouInstances.IncludeEndMi = true
	findQueryForKyouInstances.IncludeLimitMi = true
	findQueryForKyouInstances.IncludeEndTimeIs = true
	if len(kyous) == 0 {
		// 検索結果なし → 実体も1件も返さない。
		// ここは「明示的に0件指定」である非nilの空スライスでなければならない（上の doc コメント）
		findQueryForKyouInstances.IDs = []string{}
	} else {
		ids := make([]string, 0, len(kyous))
		for _, kyou := range kyous {
			ids = append(ids, kyou.ID)
		}
		findQueryForKyouInstances.IDs = ids
	}
	findQueryForKyouInstances.OnlyLatestData = false

	// Mi
	mis, err := repositories.MiReps.FindMi(ctx, findQueryForKyouInstances)
	if err != nil {
		err = fmt.Errorf("error at find Kyous user id = %s device = %s: %w", userID, device, err)
		return nil, bundleError(ctx, localeName, message.FindKyousShareKyouError,
			"FAILED_GET_KYOU_MESSAGE", "error at find Kyous user id", err)
	}
	bundle.Mis = mis

	// GPSLogs
	if opts.IncludeLocations {
		gpsLogs, matchedRanges, err := findBundleGPSLogs(ctx, repositories, findQuery, kyous)
		if err != nil {
			err = fmt.Errorf("error at find Kyous user id = %s device = %s: %w", userID, device, err)
			return nil, bundleError(ctx, localeName, message.FindKyousShareKyouError,
				"FAILED_GET_KYOU_MESSAGE", "error at find Kyous user id", err)
		}
		bundle.GPSLogs = gpsLogs
		bundle.MatchedGPSRanges = matchedRanges
	}

	// タスクの一覧には Mi だけでなく MiReKyou の行も出る。片方だけ引くと、その行が空のまま表示される
	if opts.TasksOnly || opts.ViewType == "mi" {
		mirekyous, err := repositories.MiReKyouReps.FindMiReKyou(ctx, findQueryForKyouInstances)
		if err != nil {
			err = fmt.Errorf("error at find Kyous user id = %s device = %s: %w", userID, device, err)
			return nil, bundleError(ctx, localeName, message.FindKyousShareKyouError,
				"FAILED_GET_KYOU_MESSAGE", "error at find Kyous user id", err)
		}
		bundle.MiReKyous = keepByIDs(mirekyous, findQueryForKyouInstances.IDs, func(mirekyou reps.MiReKyou) string { return mirekyou.ID })
	} else {
		if gkillErr := g.collectTypedDatas(ctx, opts, repositories, findQueryForKyouInstances, bundle); gkillErr != nil {
			return nil, gkillErr
		}
	}

	if gkillErr := g.collectAttachedDatas(ctx, opts, repositories, findQuery, bundle); gkillErr != nil {
		return nil, gkillErr
	}

	return bundle, nil
}

// collectTypedDatas は型別データを引く。ViewType が "mi" のときは呼ばれない。
func (g *GkillServerAPI) collectTypedDatas(ctx context.Context, opts *kyouBundleOptions, repositories *reps.GkillRepositories, findQueryForKyouInstances *find.FindQuery, bundle *kyouBundle) *message.GkillError {
	userID := opts.UserID
	device := opts.Device
	localeName := opts.LocaleName

	// エラーの出かたは全部同じなので、1つにまとめる
	fail := func(err error) *message.GkillError {
		err = fmt.Errorf("error at find Kyous user id = %s device = %s: %w", userID, device, err)
		return bundleError(ctx, localeName, message.FindKyousShareKyouError,
			"FAILED_GET_KYOU_MESSAGE", "error at find Kyous user id", err)
	}

	// Kmemo
	kmemos, err := repositories.KmemoReps.FindKmemo(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.Kmemos = kmemos

	// KC
	kcs, err := repositories.KCReps.FindKC(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.KCs = kcs

	// TimeIs
	timeiss, err := repositories.TimeIsReps.FindTimeIs(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.TimeIss = timeiss

	// Nlog
	nlogs, err := repositories.NlogReps.FindNlog(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.Nlogs = nlogs

	// Lantana
	lantanas, err := repositories.LantanaReps.FindLantana(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.Lantanas = lantanas

	// URLog
	urlogs, err := repositories.URLogReps.FindURLog(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.URLogs = urlogs

	// IDFKyou
	idfKyous, err := repositories.IDFKyouReps.FindIDFKyou(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.IDFKyous = idfKyous

	// ReKyou。
	// **FindReKyou は検索条件を見ずに、利用者のリポストを全件返す**（rep の実装がそうなっている）。
	// そのまま積むと、列に出ていないリポストまで埋め込まれ、HTML 出力ではその参照先の記録
	// （collectExportReKyouTargets がたどる）の中身まで、選んでいないのにファイルへ入る。
	// 型別データは列に出た記録の ID だけに絞る（ADR-0422）
	rekyous, err := repositories.ReKyouReps.FindReKyou(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.ReKyous = keepByIDs(rekyous, findQueryForKyouInstances.IDs, func(rekyou reps.ReKyou) string { return rekyou.ID })

	// MiReKyou（既存の記録を課題にしたもの）。
	// **ReKyou と一緒に集めること。** 片方だけだと、埋め込みの欄は在るのに中身が空のまま出て、
	// 出力先ではリポストの行が何も描かれない（例外もエラーも出ない）
	mirekyous, err := repositories.MiReKyouReps.FindMiReKyou(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	// ReKyou と同じく、列に出た記録の ID だけに絞る（参照先をたどる起点になるので、外のものを残さない）
	bundle.MiReKyous = keepByIDs(mirekyous, findQueryForKyouInstances.IDs, func(mirekyou reps.MiReKyou) string { return mirekyou.ID })

	// GitCommitLog
	gitCommitLogs, err := repositories.GitCommitLogReps.FindGitCommitLog(ctx, findQueryForKyouInstances)
	if err != nil {
		return fail(err)
	}
	bundle.GitCommitLogs = gitCommitLogs

	return nil
}

// collectAttachedDatas はタグ・付随テキスト・付随 TimeIs を引く。
func (g *GkillServerAPI) collectAttachedDatas(ctx context.Context, opts *kyouBundleOptions, repositories *reps.GkillRepositories, findQuery *find.FindQuery, bundle *kyouBundle) *message.GkillError {
	userID := opts.UserID
	device := opts.Device
	localeName := opts.LocaleName

	// AttachedTag
	if opts.IncludeTags {
		tagSet := map[string]reps.Tag{}
		for _, kyou := range bundle.Kyous {
			tagsRelatedID, err := repositories.GetTagsByTargetID(ctx, kyou.ID)
			if err != nil {
				err = fmt.Errorf("error at find tags user id = %s device = %s: %w", userID, device, err)
				return bundleError(ctx, localeName, message.FindTagsShareKyouError,
					"FAILED_GET_TAGS_BY_TARGET_ID_MESSAGE", "error at find tags user id", err)
			}
			for _, tag := range tagsRelatedID {
				tagSet[tag.ID] = tag
			}
		}
		for _, tag := range tagSet {
			bundle.AttachedTags = append(bundle.AttachedTags, tag)
		}
	}

	// AttachedText
	if opts.IncludeTexts {
		textSet := map[string]reps.Text{}
		for _, kyou := range bundle.Kyous {
			textsRelatedID, err := repositories.GetTextsByTargetID(ctx, kyou.ID)
			if err != nil {
				err = fmt.Errorf("error at find texts user id = %s device = %s: %w", userID, device, err)
				return bundleError(ctx, localeName, message.FindTextsShareKyouError,
					"FAILED_GET_TEXTS_BY_TARGET_ID_MESSAGE", "error at find texts user id", err)
			}
			for _, text := range textsRelatedID {
				textSet[text.ID] = text
			}
		}
		for _, text := range textSet {
			bundle.AttachedTexts = append(bundle.AttachedTexts, text)
		}
	}

	// AttachedNotification
	if opts.IncludeNotifications {
		notificationSet := map[string]reps.Notification{}
		for _, kyou := range bundle.Kyous {
			notificationsRelatedID, err := repositories.GetNotificationsByTargetID(ctx, kyou.ID)
			if err != nil {
				err = fmt.Errorf("error at find notifications user id = %s device = %s: %w", userID, device, err)
				return bundleError(ctx, localeName, message.GetNotificationsByTargetIDError,
					"FAILED_GET_NOTIFICATION_MESSAGE", "error at find notifications user id", err)
			}
			for _, notification := range notificationsRelatedID {
				notificationSet[notification.ID] = notification
			}
		}
		for _, notification := range notificationSet {
			bundle.AttachedNotifications = append(bundle.AttachedNotifications, notification)
		}
	}

	// AttachedTimeIs
	if opts.IncludeTimeIss {
		if gkillErr := g.collectAttachedTimeIss(ctx, opts, repositories, findQuery, bundle); gkillErr != nil {
			return gkillErr
		}
	}

	return nil
}

// collectAttachedTimeIss は「一覧の記録の時刻に実行中だった打刻」を集める。
//
// 期間に重なる打刻のほか、期間の両端で実行中だったものを PlayingTime で引く
// （開始が期間より前の打刻は期間の検索では出てこない）。
//
// **渡すのは、条件のタグに合い、一覧の記録のどれかと時刻が重なる打刻だけ。** 共有の応答は共有 ID を知っていれば
// 誰でも読めるので、画面に出ない打刻の題名が混ざるだけでも漏れになる（ADR-0727）。
func (g *GkillServerAPI) collectAttachedTimeIss(ctx context.Context, opts *kyouBundleOptions, repositories *reps.GkillRepositories, findQuery *find.FindQuery, bundle *kyouBundle) *message.GkillError {
	fail := func(err error) *message.GkillError {
		err = fmt.Errorf("error at find attached timeis user id = %s device = %s: %w", opts.UserID, opts.Device, err)
		return bundleError(ctx, opts.LocaleName, message.FindKyousShareKyouError,
			"FAILED_GET_TIMEIS_MESSAGE", "error at find attached timeis", err)
	}
	if len(bundle.Kyous) == 0 {
		return nil
	}

	timeisKyous := map[string]reps.Kyou{}
	// findTimeIsKyous は、見つけた打刻を timeisKyous に足して、その ID を返す
	findTimeIsKyous := func(query find.FindQuery) (map[string]struct{}, error) {
		findFilter := &api.FindFilter{}
		kyous, _, err := findFilter.FindKyous(ctx, opts.UserID, opts.Device, g.GkillDAOManager, &query)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]struct{}, len(kyous))
		for _, kyou := range kyous {
			ids[kyou.ID] = struct{}{}
			if existKyou, exist := timeisKyous[kyou.ID]; !exist || kyou.UpdateTime.After(existKyou.UpdateTime) {
				timeisKyous[kyou.ID] = kyou
			}
		}
		return ids, nil
	}

	timeisQuery := *findQuery
	timeisQuery.RepTypes = []string{"timeis"}
	timeisQuery.OnlyLatestData = true
	// 集めるのは「記録の時刻に実行中だった打刻」で、検索文に近い打刻ではない
	timeisQuery.ClearResultOptions()
	matchedIDs, err := findTimeIsKyous(timeisQuery)
	if err != nil {
		return fail(err)
	}

	playingIDs := map[string]struct{}{}
	for _, boundary := range timeisQuery.CalendarBoundaries() {
		ids, err := findTimeIsKyous(find.FindQuery{PlayingTime: &boundary})
		if err != nil {
			return fail(err)
		}
		maps.Copy(playingIDs, ids)
	}
	maps.DeleteFunc(playingIDs, func(id string, _ struct{}) bool {
		_, isMatched := matchedIDs[id]
		return isMatched
	})
	if len(timeisKyous) == 0 {
		return nil
	}
	canAttach := api.PlayingTimeIsFilter(func(string, time.Time) bool { return false })
	if len(playingIDs) != 0 {
		canAttach, err = (&api.FindFilter{}).NewPlayingTimeIsFilter(ctx, opts.UserID, opts.Device, g.GkillDAOManager, findQuery, slices.Collect(maps.Keys(playingIDs)))
		if err != nil {
			return fail(err)
		}
	}

	// 打刻の本体は、**見つけた打刻の ID だけ**で引く。検索条件をそのまま渡すと、FindTimeIs はタグや組み合わせを
	// 見ないので、条件に合わない打刻まで返る
	timeiss, err := repositories.TimeIsReps.FindTimeIs(ctx, &find.FindQuery{IDs: slices.Collect(maps.Keys(timeisKyous)), OnlyLatestData: true})
	if err != nil {
		return fail(err)
	}
	relatedTimes := make([]time.Time, 0, len(bundle.Kyous))
	for _, kyou := range bundle.Kyous {
		relatedTimes = append(relatedTimes, kyou.RelatedTime)
	}
	slices.SortFunc(relatedTimes, time.Time.Compare)

	latest := map[string]reps.TimeIs{}
	// 削除済みは Kyou 検索と同じ規則で除外する(ADR-0612)。ここは FindFilter を
	// 通らない直接の呼び出しなので、除外しないと「終了していない削除済みの打刻」が
	// 開始以降のすべての記録に *実行中* として永久に付き続ける。
	for _, timeis := range livePlayingTimeIsCandidates(timeiss) {
		_, isMatched := matchedIDs[timeis.ID]
		// 始まりより後の記録を、古い順に見る
		i, _ := slices.BinarySearchFunc(relatedTimes, timeis.StartTime, time.Time.Compare)
		isAttached := false
		for ; i < len(relatedTimes) && !isAttached && timeIsCoversMoment(timeis, relatedTimes[i]); i++ {
			isAttached = isMatched || canAttach(timeis.ID, relatedTimes[i])
		}
		if !isAttached {
			continue
		}
		if exist, ok := latest[timeis.ID]; !ok || timeis.UpdateTime.After(exist.UpdateTime) {
			latest[timeis.ID] = timeis
		}
	}
	// 画面は、打刻の記録（Kyou）と本体の両方がそろったものだけを出す
	for id, timeis := range latest {
		bundle.AttachedTimeIsKyous = append(bundle.AttachedTimeIsKyous, timeisKyous[id])
		bundle.AttachedTimeIss = append(bundle.AttachedTimeIss, timeis)
	}
	return nil
}

// findBundleGPSLogs は一緒に渡す位置情報と、続けて条件に合った時刻の範囲を返す。
//
// 渡すのは検索条件に合う位置だけで、**どの分岐でも最後に必ず PositionFilter を通す**。途中で返すと、
// 条件の外の位置（「昼だけ」で共有したときの夜など）が相手に渡る。判定を作れないときも、絞らずに返さずエラーにする（ADR-0436）。
func findBundleGPSLogs(ctx context.Context, repositories *reps.GkillRepositories, findQuery *find.FindQuery, kyous []reps.Kyou) ([]reps.GPSLog, []reps.GPSLogRange, error) {
	positionFilter, err := (&api.FindFilter{}).NewPositionFilter(ctx, repositories, findQuery, false)
	if err != nil {
		return nil, nil, fmt.Errorf("error at make position filter: %w", err)
	}
	gpsLogs, err := readBundleGPSLogs(ctx, repositories, findQuery, kyous)
	if err != nil {
		return nil, nil, err
	}
	gpsLogs, matchedRanges := positionFilter.Apply(gpsLogs)
	return gpsLogs, matchedRanges, nil
}

// readBundleGPSLogs は、一緒に渡す位置情報を読む範囲を決めて読む（条件ではまだ絞らない）。
//
// 検索条件の期間の開始か終了が無いときは、渡す記録のいちばん古い日から新しい日までに絞る。
// 期間なしのまま GetGPSLogs を呼ぶと「全部」の意味になり、記録を数件だけ渡したつもりでも、
// 持っている位置情報の全期間分が相手に渡る（ADR-0720）。
func readBundleGPSLogs(ctx context.Context, repositories *reps.GkillRepositories, findQuery *find.FindQuery, kyous []reps.Kyou) ([]reps.GPSLog, error) {
	if start, end := findQuery.OverallCalendarRange(); start != nil && end != nil {
		return repositories.GPSLogReps.GetGPSLogs(ctx, start, end)
	}
	if len(kyous) == 0 {
		return []reps.GPSLog{}, nil
	}

	oldest, newest := kyous[0].RelatedTime, kyous[0].RelatedTime
	for _, kyou := range kyous {
		if kyou.RelatedTime.Before(oldest) {
			oldest = kyou.RelatedTime
		}
		if kyou.RelatedTime.After(newest) {
			newest = kyou.RelatedTime
		}
	}
	oldest, newest = oldest.In(time.Local), newest.In(time.Local)
	// その日の移動が記録の時刻で途切れないよう、日の始まりから終わりまでを入れる
	start := time.Date(oldest.Year(), oldest.Month(), oldest.Day(), 0, 0, 0, 0, time.Local)
	end := time.Date(newest.Year(), newest.Month(), newest.Day()+1, 0, 0, 0, 0, time.Local)

	// 期間を渡して引かず、全部引いてから絞る。期間つきの読み方は1日ずつファイルを探すので、
	// 関連日時の年が 1 年になっている記録が1件でもあると、2000年分の日付を探しに行く
	gpsLogs, err := repositories.GPSLogReps.GetGPSLogs(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	kept := make([]reps.GPSLog, 0, len(gpsLogs))
	for _, gpsLog := range gpsLogs {
		if !gpsLog.RelatedTime.Before(start) && gpsLog.RelatedTime.Before(end) {
			kept = append(kept, gpsLog)
		}
	}
	return kept, nil
}

// keepByIDs は ids に含まれる ID のものだけを残す。ids が nil なら絞らない（FindQuery.IDs の null の扱いと同じ）。
func keepByIDs[T any](items []T, ids []string, idOf func(T) string) []T {
	if ids == nil {
		return items
	}
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	kept := make([]T, 0, len(items))
	for _, item := range items {
		if _, ok := wanted[idOf(item)]; ok {
			kept = append(kept, item)
		}
	}
	return kept
}
