package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleGetUpdatedDatasByTime は指定時刻より後に更新されたデータのIDを返します。
//
// POST /api/get_updated_datas_by_time（wrapAuth）
// req_res.GetUpdatedDatasByTimeRequest / req_res.GetUpdatedDatasByTimeResponse
//
// 取得件数は --cache_clear_count_limit + 1 で頭打ちにします。
// 1件多く返すのは、上限を超えたことをクライアントが判定して
// 個別削除ではなくキャッシュ全消しに切り替えられるようにするためです。
// 参照先を持つデータでは、そのデータ自身のIDと参照先のIDの両方を返すので、
// UpdatedIDsの件数は取得したデータの件数と一致しません。
// ブラウザのキャッシュ削除処理から呼び出されるため、CORSを許可しています。
func (g *GkillServerAPI) HandleGetUpdatedDatasByTime(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "application/json")

	request := &req_res.GetUpdatedDatasByTimeRequest{}
	response := &req_res.GetUpdatedDatasByTimeResponse{}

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
			err = fmt.Errorf("error at parse get updated data by time response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse get updated data by time response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidGetUpdatedDatasByTimeResponse,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_LATEST_INFO_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse get updated data by time request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse get updated data by time request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidGetUpdatedDatasByTimeRequest,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_LATEST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	auth := AuthFromContext(r.Context())
	userID := auth.UserID
	device := auth.Device

	repositories, err := g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get repositories user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.RepositoriesGetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_LATEST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	limit := gkill_options.CacheClearCountLimit + 1
	updatedInfos, err := repositories.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddressByUpdateTimeAfter(r.Context(), request.LastUpdatedTime, limit)
	if err != nil {
		err = fmt.Errorf("error at get latest data repositories data user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get latest data repositories data user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetLatestDataRepositoryAddressByUpdateTimeAfterError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_LATEST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	for _, updatedInfo := range updatedInfos {
		response.UpdatedIDs = append(response.UpdatedIDs, updatedInfo.TargetID)
		if updatedInfo.TargetIDInData != nil {
			response.UpdatedIDs = append(response.UpdatedIDs, *updatedInfo.TargetIDInData)
		}
	}
}
