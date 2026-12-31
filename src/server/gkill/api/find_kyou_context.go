package api

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

type FindKyouContext struct {
	GkillDAOManager                  *dao.GkillDAOManager
	DisableLatestDataRepositoryCache bool
	UserID                           string
	Device                           string
	ParsedFindQuery                  *find.FindQuery            `json:"parsed_find_query"`
	Repositories                     *reps.GkillRepositories    `json:"repositories"`
	MatchReps                        map[string]reps.Repository `json:"match_reps"`
	AllHideTagsWhenUnchecked         map[string]reps.Tag        `json:"all_hide_tags_when_unchecked"`
	MatchHideTagsWhenUncheckedKyou   map[string]reps.Tag
	MatchHideTagsWhenUncheckedTimeIs map[string]reps.Tag
	RelatedTagIDs                    map[string]struct{}
	MatchTags                        map[string]reps.Tag    `json:"match_tags"`
	MatchTexts                       map[string]reps.Text   `json:"match_texts"`
	NotWordMatchTexts                map[string]reps.Text   `json:"not_word_match_texts"`
	MatchTimeIssAtFindTimeIs         map[string]reps.TimeIs `json:"match_time_iss_at_find_time_is"`
	MatchTimeIssAtFilterTags         map[string]reps.TimeIs `json:"match_time_iss_at_filter_tags"`
	MatchMisAtFilterMi               map[string]reps.Mi     `json:"match_mis_at_filter_mi"`
	// MiReKyouIDs はMatchMisAtFilterMiのうちMiReKyou由来のIDです。
	// DataTypeのプレフィックスをmi_かmirekyou_かで切り替えるために使います。
	MiReKyouIDs       map[string]struct{}    `json:"mirekyou_ids"`
	MatchTimeIsTags   map[string]reps.Tag    `json:"match_time_is_tags"`
	MatchTimeIsTexts  map[string]reps.Text   `json:"match_time_is_texts"`
	MatchKyousCurrent map[string][]reps.Kyou `json:"match_kyous_current"`
	ResultKyous       []reps.Kyou            `json:"result_kyous"`

	// prunedReps は、data_types を出しえないので検索しなかった rep の数。parallelGkillErrs は並行して取得した処理のエラー
	prunedReps        int
	parallelGkillErrs []*message.GkillError
	repStat           *reps.FindKyousStat

	// mainQuery は、本検索へ渡す条件（tagCollectionPlan.narrowMainQuery）。
	// nil なら ParsedFindQuery をそのまま渡す（テストが FindKyouContext を直に組む経路）。
	mainQuery *find.FindQuery

	// phaseTimer は FindKyous の処理ごとの所要時間（find_kyous_stat.go）。
	// テストが FindKyouContext を直に組むときは nil のままでよい（Mark は nil で何もしない）。
	phaseTimer *SearchPhaseTimer

	// gpsLogsForMapFilter は、地図条件の判定に使う GPS の点を本検索と並行に読んだ結果が1つだけ届く
	// （startGPSLogLoadForMapFilter）。nil なら filterLocationKyous がその場で読む
	// （地図条件が無い検索・テストが FindKyouContext を直に組む経路）。
	gpsLogsForMapFilter <-chan gpsLogLoadResult
}

// gpsLogLoadResult は地図条件の GPS の読み込み結果（並び替える前）。
type gpsLogLoadResult struct {
	logs    []reps.GPSLog
	err     error
	elapsed time.Duration
}

// isLatestData はキャッシュが無効か、IDのデータが最新かを判定する
func (c *FindKyouContext) isLatestData(id string, updateTime time.Time) bool {
	if c.DisableLatestDataRepositoryCache {
		return true
	}
	latestData, exist := c.Repositories.GetLatestDataRepositoryAddress(id)
	if !exist {
		return false
	}
	return latestData.DataUpdateTime.Equal(updateTime)
}
