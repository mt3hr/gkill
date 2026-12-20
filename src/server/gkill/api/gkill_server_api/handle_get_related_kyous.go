package gkill_server_api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// HandleGetRelatedKyous は、1つの記録と関わりのある記録を、関わり方ごとに分けて返します。
//
// POST /api/get_related_kyous（wrapAuthRepos）
// req_res.GetRelatedKyousRequest / req_res.GetRelatedKyousResponse
//
// 明らかなつながり（リポスト・その時刻の打刻）と、手がかりでしかないもの（時刻・場所・意味の近さ）を混ぜません。
// 返す記録は、どれも Query に合うものだけです。
func (g *GkillServerAPI) HandleGetRelatedKyous(w http.ResponseWriter, r *http.Request) {
	request := &req_res.GetRelatedKyousRequest{}
	response := &req_res.GetRelatedKyousResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_GET_SEMANTIC_INFO_MESSAGE", "FAILED_GET_SEMANTIC_INFO_MESSAGE"}, func(auth *AuthContext) error {
		window := time.Duration(clampCount(request.WindowMinutes, defaultRelatedWindowMinutes, maxRelatedWindowMinutes)) * time.Minute
		limit := min(request.Limit, maxRelatedKyous)
		if limit <= 0 {
			limit = defaultRelatedKyous
		}
		targets, err := g.findKyousForSemantic(r.Context(), auth, &find.FindQuery{IDs: []string{request.ID}, IncludeCreateMi: true})
		if err != nil {
			return err
		}
		if request.ID == "" || len(targets) == 0 {
			return fmt.Errorf("%w: %q", errRelatedTargetNotFound, request.ID)
		}
		target := targets[0]
		kyous, err := g.findKyousForSemantic(r.Context(), auth, request.Query)
		if err != nil {
			return err
		}
		finder := &relatedKyouFinder{target: target, limit: limit, byID: map[string]reps.Kyou{}}
		for _, kyou := range kyous {
			if current, exist := finder.byID[kyou.ID]; kyou.ID != target.ID && (!exist || finder.apart(kyou) < finder.apart(current)) {
				finder.byID[kyou.ID] = kyou
			}
		}

		if response.Explicit, err = finder.explicit(r.Context(), auth.Repositories); err != nil {
			return err
		}
		response.NearbyInTime = finder.nearbyInTime(window)
		if response.NearbyInPlace, response.HasPosition, err = g.relatedKyousInPlace(r.Context(), auth, request, finder, window); err != nil {
			return err
		}

		minScore := semantic_search.DefaultMinScore
		config, err := g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(r.Context(), auth.UserID, auth.Device)
		if err != nil {
			return fmt.Errorf("error at get application config for related kyous: %w", err)
		}
		if config.SemanticMinScore != nil {
			minScore = *config.SemanticMinScore
		}
		related, err := semantic_search.FindRelated(r.Context(), auth.UserID, auth.Repositories, &target,
			semantic_search.RelatedOptions{MinScore: minScore, ImageMinScore: semantic_search.DefaultImageMinScore, Limit: limit}, eachKyou(kyous))
		if err != nil {
			return err
		}
		response.SemanticStatus = string(related.Status)
		response.SimilarInMeaning = req_res.RelatedKyouGroup{TotalCount: len(related.Similar), Kyous: []req_res.RelatedKyou{}}
		for _, similar := range related.Similar {
			dto := req_res.RelatedKyou{
				ID: similar.ID, DataType: similar.DataType, RelatedTime: localTime(similar.RelatedTime),
				SemanticScore: &similar.Score, SemanticTarget: string(similar.Target), Text: clipSemanticText(similar.Text.Text), Locator: similar.Text.Locator,
			}
			if similar.SameTextCount > 1 {
				dto.SameTextCount = similar.SameTextCount
			}
			response.SimilarInMeaning.Kyous = append(response.SimilarInMeaning.Kyous, dto)
		}
		response.Clusters = []req_res.RelatedSemanticCluster{}
		for _, cluster := range related.Clusters {
			response.Clusters = append(response.Clusters, req_res.RelatedSemanticCluster{
				ID: cluster.ID, ParentID: cluster.ParentID, Name: cluster.Name, Path: cluster.Path,
				CenterDistance: cluster.CenterDistance, IsUnassigned: cluster.IsUnassigned,
			})
		}
		response.Kyou = &req_res.RelatedKyou{ID: target.ID, DataType: target.DataType, RelatedTime: localTime(target.RelatedTime)}
		if err := finder.readTexts(r.Context(), auth, response); err != nil {
			return err
		}
		return nil
	})
}

const (
	defaultRelatedWindowMinutes = 60
	maxRelatedWindowMinutes     = 7 * 24 * 60
	defaultRelatedKyous         = 10
	maxRelatedKyous             = 100
	defaultRelatedRadiusMeters  = 150
	maxRelatedRadiusMeters      = 50_000
	defaultRelatedLocationDays  = 30
	maxRelatedLocationDays      = 366
	// maxPositionGap より離れた時刻の位置は、元の記録の場所とはみなさない
	maxPositionGap = 15 * time.Minute
)

// relatedKyouFinder は、条件に合う記録の中から、target と関わりのあるものを選ぶ。
type relatedKyouFinder struct {
	target reps.Kyou
	limit  int
	// byID は条件に合う記録（いくつも時刻を持つものは、target にいちばん近い時刻のもの）
	byID map[string]reps.Kyou
}

// apart は target との時刻の差の大きさ。
func (f *relatedKyouFinder) apart(kyou reps.Kyou) time.Duration {
	return kyou.RelatedTime.Sub(f.target.RelatedTime).Abs()
}

func (f *relatedKyouFinder) dto(kyou reps.Kyou, relation string) req_res.RelatedKyou {
	seconds := int64(kyou.RelatedTime.Sub(f.target.RelatedTime) / time.Second)
	return req_res.RelatedKyou{ID: kyou.ID, DataType: kyou.DataType, RelatedTime: localTime(kyou.RelatedTime), Relation: relation, SecondsApart: &seconds}
}

// explicit は、記録どうしの明らかなつながり。
func (f *relatedKyouFinder) explicit(ctx context.Context, repositories *reps.GkillRepositories) (req_res.RelatedKyouGroup, error) {
	group := req_res.RelatedKyouGroup{Kyous: []req_res.RelatedKyou{}}
	add := func(id string, relation string) {
		if kyou, exist := f.byID[id]; exist {
			group.TotalCount++
			if len(group.Kyous) < f.limit {
				group.Kyous = append(group.Kyous, f.dto(kyou, relation))
			}
		}
	}
	reposts, err := repositories.ReKyouReps.FindReKyou(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return group, fmt.Errorf("error at find reposts for related kyous: %w", err)
	}
	for _, repost := range reposts {
		switch {
		case repost.IsDeleted:
		case repost.ID == f.target.ID:
			add(repost.TargetID, "repost_of")
		case repost.TargetID == f.target.ID:
			add(repost.ID, "reposted_by")
		}
	}
	tasks, err := repositories.MiReKyouReps.FindMiReKyou(ctx, &find.FindQuery{OnlyLatestData: true, IncludeCreateMi: true})
	if err != nil {
		return group, fmt.Errorf("error at find tasks of records for related kyous: %w", err)
	}
	for _, task := range tasks {
		switch {
		case task.IsDeleted:
		case task.ID == f.target.ID:
			add(task.TargetID, "repost_of")
		case task.TargetID == f.target.ID:
			add(task.ID, "reposted_by")
		}
	}
	timeIss, err := repositories.TimeIsReps.FindTimeIs(ctx, &find.FindQuery{OnlyLatestData: true, IncludeEndTimeIs: true})
	if err != nil {
		return group, fmt.Errorf("error at find timeis for related kyous: %w", err)
	}
	for _, timeIs := range livePlayingTimeIsCandidates(timeIss) {
		if timeIs.ID != f.target.ID && timeIsCoversMoment(timeIs, f.target.RelatedTime) {
			add(timeIs.ID, "timeis")
		}
	}
	return group, nil
}

// nearest は keep に合う記録を、時刻の近い順に返す。
func (f *relatedKyouFinder) nearest(keep func(kyou reps.Kyou) bool) req_res.RelatedKyouGroup {
	found := []reps.Kyou{}
	for _, kyou := range f.byID {
		if keep(kyou) {
			found = append(found, kyou)
		}
	}
	slices.SortFunc(found, func(a, b reps.Kyou) int {
		if c := f.apart(a) - f.apart(b); c != 0 {
			return int(min(max(c, -1), 1))
		}
		return api.CompareKyouSortKeys(api.KyouSortKeyOf(&a, find.KyouSortRelatedTimeDesc, nil), api.KyouSortKeyOf(&b, find.KyouSortRelatedTimeDesc, nil), find.KyouSortRelatedTimeDesc)
	})
	group := req_res.RelatedKyouGroup{TotalCount: len(found), Kyous: []req_res.RelatedKyou{}}
	for _, kyou := range found[:min(len(found), f.limit)] {
		group.Kyous = append(group.Kyous, f.dto(kyou, ""))
	}
	return group
}

func (f *relatedKyouFinder) nearbyInTime(window time.Duration) req_res.RelatedKyouGroup {
	return f.nearest(func(kyou reps.Kyou) bool { return f.apart(kyou) <= window })
}

// relatedKyousInPlace は、target の時刻にいた場所の近くにいたときの記録を返す。場所の判定は、検索の地図の条件と同じもの。
func (g *GkillServerAPI) relatedKyousInPlace(ctx context.Context, auth *AuthContext, request *req_res.GetRelatedKyousRequest, finder *relatedKyouFinder, window time.Duration) (group req_res.RelatedKyouGroup, hasPosition bool, err error) {
	group.Kyous = []req_res.RelatedKyou{}
	radius := float64(defaultRelatedRadiusMeters)
	if request.RadiusMeters != nil {
		radius = min(*request.RadiusMeters, maxRelatedRadiusMeters)
	}
	if !(radius > 0) {
		return group, false, nil
	}
	from, to := finder.target.RelatedTime.Add(-maxPositionGap), finder.target.RelatedTime.Add(maxPositionGap)
	positions, err := auth.Repositories.GPSLogReps.GetGPSLogs(ctx, &from, &to)
	if err != nil {
		return group, false, fmt.Errorf("error at get position of related kyou target: %w", err)
	}
	positions = slices.DeleteFunc(positions, func(p reps.GPSLog) bool { return p.RelatedTime.Sub(finder.target.RelatedTime).Abs() > maxPositionGap })
	if len(positions) == 0 {
		return group, false, nil
	}
	position := slices.MinFunc(positions, func(a, b reps.GPSLog) int {
		return int(a.RelatedTime.Sub(finder.target.RelatedTime).Abs() - b.RelatedTime.Sub(finder.target.RelatedTime).Abs())
	})

	query := find.FindQuery{}
	if request.Query != nil {
		query = *request.Query
	}
	days := clampCount(request.LocationDays, defaultRelatedLocationDays, maxRelatedLocationDays)
	start, end := finder.target.RelatedTime.AddDate(0, 0, -days), finder.target.RelatedTime.AddDate(0, 0, days)
	if query.CalendarStartTime == nil || query.CalendarStartTime.Before(start) {
		query.CalendarStartTime = &start
	}
	if query.CalendarEndTime == nil || query.CalendarEndTime.After(end) {
		query.CalendarEndTime = &end
	}
	query.MapRadius, query.MapLatitude, query.MapLongitude = &radius, &position.Latitude, &position.Longitude
	nearby, err := g.findKyousForSemantic(ctx, auth, &query)
	if err != nil {
		return group, true, err
	}
	isNearby := map[string]struct{}{}
	for _, kyou := range nearby {
		isNearby[kyou.ID] = struct{}{}
	}
	return finder.nearest(func(kyou reps.Kyou) bool {
		_, exist := isNearby[kyou.ID]
		return exist && finder.apart(kyou) > window
	}), true, nil
}

// readTexts は、まだ文の入っていない記録に、中身の分かる文を入れる。
func (f *relatedKyouFinder) readTexts(ctx context.Context, auth *AuthContext, response *req_res.GetRelatedKyousResponse) error {
	dtos := []*req_res.RelatedKyou{response.Kyou}
	for _, group := range []*req_res.RelatedKyouGroup{&response.Explicit, &response.NearbyInTime, &response.NearbyInPlace} {
		for i := range group.Kyous {
			dtos = append(dtos, &group.Kyous[i])
		}
	}
	kyous := []reps.Kyou{f.target}
	for _, dto := range dtos[1:] {
		kyous = append(kyous, f.byID[dto.ID])
	}
	texts, err := semantic_search.TextsOf(ctx, auth.UserID, auth.Repositories, kyous)
	if err != nil {
		return err
	}
	for _, dto := range dtos {
		dto.Text, dto.Locator = clipSemanticText(texts[dto.ID].Text), texts[dto.ID].Locator
	}
	return nil
}
