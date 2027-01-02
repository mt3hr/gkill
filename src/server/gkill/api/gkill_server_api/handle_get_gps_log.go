package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gpslogs"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/usecase"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleGetGPSLog は、指定期間に含まれるGPSログを返します。
//
// POST /api/get_gps_log（wrapAuthRepos）
// req_res.GetGPSLogRequest / req_res.GetGPSLogResponse
//
// StartDate/EndDateはポインタではないので、省略されたときはゼロ値の時刻で絞り込まれます。
// 全期間を返すのは IsAllPeriod が true のときだけです（日付の付け忘れで全件を返さないため）。
// 全GPSログrepを横断した結果から同じ点の重複を除き、RelatedTimeの新しい順に並べて返します。
// FindQuery があれば、その条件に合わない点を除き、続けて合った範囲（MatchedRanges）も返します（ADR-0436）。
// MaxPoints があれば、その数以下に減らします（ADR-0433）。減らすのは条件で絞った後です。
func (g *GkillServerAPI) HandleGetGPSLog(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.GetGPSLogRequest{}
	response := &req_res.GetGPSLogResponse{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	defer func() {
		writeErrorStatus(r.Context(), w, response.Errors)
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			err = fmt.Errorf("error at parse get gpsLog response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse get gpsLog response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidGetGPSLogResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_GPS_LOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse get gpsLog request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse get gpsLog request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidGetGPSLogRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_GPS_LOG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// ミドルウェアで設定された認証情報を取得
	auth := AuthFromContext(r.Context())
	userID := auth.UserID
	device := auth.Device
	repositories := auth.Repositories

	var findQuery *find.FindQuery
	if len(request.FindQuery) != 0 && string(request.FindQuery) != "null" {
		findQuery, err = find.ParseClientFindQueryJSON(request.FindQuery)
		if err != nil {
			err = fmt.Errorf("error at parse find query of get gpsLog request: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse find query of get gpsLog request", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidGetGPSLogRequestDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_GPS_LOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		if err := findQuery.ValidateResultOptions(); err != nil {
			response.Errors = append(response.Errors, usecase.NewInvalidResultOptionsError(request.LocaleName, err))
			return
		}
	}

	phaseTimer := api.NewSearchPhaseTimer()
	startTime, endTime := &request.StartDate, &request.EndDate
	if request.IsAllPeriod {
		startTime, endTime = nil, nil
	}
	gpsLogHistories, err := repositories.GPSLogReps.GetGPSLogs(r.Context(), startTime, endTime)
	if err != nil {
		err = fmt.Errorf("error at get gpsLog user id = %s device = %s start time = %s end time = %s: %w", userID, device, request.StartDate.Format(time.RFC3339), request.EndDate.Format(time.RFC3339), err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get gpsLog user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetGPSLogError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_GPS_LOG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	phaseTimer.Mark("load")

	if findQuery != nil {
		positionFilter, err := (&api.FindFilter{}).NewPositionFilter(r.Context(), repositories, findQuery, request.IgnoresCalendar)
		if err != nil {
			err = fmt.Errorf("error at make position filter user id = %s device = %s: %w", userID, device, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at make position filter", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetGPSLogError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_GPS_LOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		phaseTimer.Mark("prepare_filter")
		gpsLogHistories, response.MatchedRanges = positionFilter.Apply(gpsLogHistories)
		for i := range response.MatchedRanges {
			response.MatchedRanges[i].StartTime = response.MatchedRanges[i].StartTime.In(time.Local)
			response.MatchedRanges[i].EndTime = response.MatchedRanges[i].EndTime.In(time.Local)
		}
		phaseTimer.Mark("filter")
	}
	phaseTimer.Log(r.Context(), "get_gps_log done",
		"has_find_query", findQuery != nil,
		"points", len(gpsLogHistories),
		"matched_ranges", len(response.MatchedRanges))

	gpsLogHistories = gpslogs.ThinGPSLogs(gpsLogHistories, request.MaxPoints)

	// 時刻はローカルへ揃える。get_kyous 側は .In(time.Local) で返しているのに
	// GPS だけ GPX 由来の UTC(Z)のままで、同じサーバの2つのAPIで表記が違っていた。
	// 日付でまとめる側(MCP の group_by は現地日付で切る)が境界を取り違える。
	for i := range gpsLogHistories {
		gpsLogHistories[i].RelatedTime = gpsLogHistories[i].RelatedTime.In(time.Local)
	}
	response.GPSLogs = gpsLogHistories
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.GetGPSLogSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_GET_GPS_LOG_MESSAGE"}),
	})
}
