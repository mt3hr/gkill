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
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleUpdateShareKyouListInfo は共有ページの設定を更新します。
//
// POST /api/update_share_kyou_list_info（wrapAuthRepos）
// req_res.UpdateShareKyouListInfoRequest / req_res.UpdateShareKyouListInfoResponse
//
// 更新前に共有の所有者を確認します。共有が存在しない場合と所有者が別人の場合は、共有IDの存在有無を
// 問い合わせられないよう、同じエラーコード・同じメッセージで返します。
// 保存するUserID/Deviceはリクエストの値ではなくセッション由来の値で固定し、レコードのIDは毎回振り直します
// （更新対象を決めるのはShareID）。
func (g *GkillServerAPI) HandleUpdateShareKyouListInfo(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.UpdateShareKyouListInfoRequest{}
	response := &req_res.UpdateShareKyouListInfoResponse{}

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
			err = fmt.Errorf("error at parse add ShareKyouListInfo response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse add ShareKyouListInfo response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidUpdateShareKyouListInfoResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse add ShareKyouListInfo request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse add ShareKyouListInfo request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidUpdateShareKyouListInfoRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// ミドルウェアで設定された認証情報を取得
	auth := AuthFromContext(r.Context())
	userID := auth.UserID
	device := auth.Device

	if hasSemanticFilter(string(request.ShareKyouListInfo.FindQueryJSON)) {
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    message.ShareSemanticQueryNotSupportedError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SHARE_SEMANTIC_QUERY_NOT_SUPPORTED_MESSAGE"}),
		})
		return
	}

	// 対象が存在しない
	existShareKyouListInfo, err := g.GkillDAOManager.ConfigDAOs.ShareKyouInfoDAO.GetKyouShareInfo(r.Context(), request.ShareKyouListInfo.ShareID)
	if err != nil {
		err = fmt.Errorf("error at get ShareKyouListInfo user id = %s device = %s id = %s: %w", userID, device, request.ShareKyouListInfo.ShareID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get ShareKyouListInfo user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetShareKyouListInfoError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	// 他人の共有を書き換えられないよう、存在しない場合と所有者が違う場合を同じ扱いにする。
	// 区別して返すと共有IDの存在有無を問い合わせられる（オラクルになる）ため、
	// エラーコードもメッセージも意図的に同一にしている。
	if existShareKyouListInfo == nil || existShareKyouListInfo.UserID != userID {
		err = fmt.Errorf("not exist ShareKyouListInfo id = %s", request.ShareKyouListInfo.ShareID)
		slog.Log(r.Context(), gkill_log.Debug, "not exist ShareKyouListInfo id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.NotExistShareKyouListInfoError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	findQueryJSON, err := api.ReleaseAllSelectedInNot(r.Context(), auth.Repositories, string(request.ShareKyouListInfo.FindQueryJSON))
	if err != nil {
		err = fmt.Errorf("error at release all selected in not user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Error, "error at release all selected in not", "error", fmt.Sprintf("%q", err))
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    message.UpdateShareKyouListInfoError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
			Cause:        err,
		})
		return
	}

	// 所有者はセッション由来の値で固定する（add側と同じ理由）
	shareKyouInfo := &share_kyou_info.ShareKyouInfo{
		ID:                   GenerateNewID(),
		ShareID:              request.ShareKyouListInfo.ShareID,
		UserID:               userID,
		Device:               device,
		ShareTitle:           request.ShareKyouListInfo.ShareTitle,
		FindQueryJSON:        share_kyou_info.JSONString(findQueryJSON),
		ViewType:             request.ShareKyouListInfo.ViewType,
		IsShareTimeOnly:      request.ShareKyouListInfo.IsShareTimeOnly,
		IsShareWithTags:      request.ShareKyouListInfo.IsShareWithTags,
		IsShareWithTexts:     request.ShareKyouListInfo.IsShareWithTexts,
		IsShareWithTimeIss:   request.ShareKyouListInfo.IsShareWithTimeIss,
		IsShareWithLocations: request.ShareKyouListInfo.IsShareWithLocations,
	}

	ok, err := g.GkillDAOManager.ConfigDAOs.ShareKyouInfoDAO.UpdateKyouShareInfo(r.Context(), shareKyouInfo)
	if !ok || err != nil {
		if err != nil {
			err = fmt.Errorf("error at add ShareKyouListInfo user id = %s device = %s ShareKyouListInfo = %#v: %w", userID, device, request.ShareKyouListInfo, err)
			slog.Log(r.Context(), gkill_log.Error, "error at add ShareKyouListInfo", "error", fmt.Sprintf("%q", err))
		}
		gkillError := &message.GkillError{
			ErrorCode:    message.UpdateShareKyouListInfoError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	ShareKyouListInfo, err := g.GkillDAOManager.ConfigDAOs.ShareKyouInfoDAO.GetKyouShareInfo(r.Context(), request.ShareKyouListInfo.ShareID)
	if err != nil {
		err = fmt.Errorf("error at get ShareKyouListInfo user id = %s device = %s id = %s: %w", userID, device, request.ShareKyouListInfo.ShareID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get ShareKyouListInfo user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetShareKyouListInfoError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SHARE_KYOU_LIST_INFO_UPDATED_GET_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	response.ShareKyouListInfo = ShareKyouListInfo
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.UpdateShareKyouListInfoSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_SHARE_KYOU_LIST_INFO_UPDATED_GET_MESSAGE"}),
	})
}
