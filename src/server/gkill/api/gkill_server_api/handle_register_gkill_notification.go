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
	"github.com/mt3hr/gkill/src/server/gkill/dao/gkill_notification"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleRegisterGkillNotification はブラウザのプッシュ通知の登録情報を、
// ログイン中の利用者宛ての通知先として登録します。
//
// POST /api/register_gkill_notification（wrapAuth）
// req_res.RegisterGkillNotificationRequest / req_res.RegisterGkillNotificationResponse
//
// 同じ送り先の登録し直しは、前の行を置き換えます。異なる送り先は1人 MaxTargetsPerUser 件までです。
func (g *GkillServerAPI) HandleRegisterGkillNotification(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.RegisterGkillNotificationRequest{}
	response := &req_res.RegisterGkillNotificationResponse{}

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
			err = fmt.Errorf("error at parse register mi task notification response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse register mi task notification response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidRegisterMiTaskNotificationResponse,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse get register mi task notification request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse get register mi task notification request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidRegisterMiTaskNotificationRequest,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	auth := AuthFromContext(r.Context())
	userID := auth.UserID

	// 送り先は https の公開されたホストだけ（gkill_notification.ValidateEndpoint・ADR-0716）。
	// 検査しないと、サーバの PC の中や LAN を送り先に登録して、通知のたびにサーバからそこへ要求を出させられる
	endpoint, err := gkill_notification.EndpointOf(string(request.Subscription))
	if err == nil {
		err = gkill_notification.ValidateEndpoint(endpoint)
	}
	if err != nil {
		err = fmt.Errorf("error at validate web push endpoint user id = %s: %w", userID, err)
		slog.Log(r.Context(), gkill_log.Warn, "web push endpoint rejected", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GkillNotificationEndpointNotAllowedError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "WEB_PUSH_ENDPOINT_NOT_ALLOWED_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 公開鍵がサーバの今の公開鍵と違う登録は断る。送信は今の公開鍵の行にしか使わないので、入れても届かない行が増えるだけになる
	// （公開鍵を作り直す前にブラウザが作った購読）
	currentPublicKey, err := g.currentGkillNotificationPublicKey(r.Context(), auth.Device)
	if err != nil {
		err = fmt.Errorf("error at get current web push public key user id = %s: %w", userID, err)
		slog.Log(r.Context(), gkill_log.Error, "error at get current web push public key", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetServerConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	if request.PublicKey != currentPublicKey {
		slog.Log(r.Context(), gkill_log.Warn, "web push public key mismatch", "user_id", fmt.Sprintf("%q", userID))
		gkillError := &message.GkillError{
			ErrorCode:    message.GkillNotificationPublicKeyMismatchError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 画面を開くたびに同じ送り先の登録が来るので、同じ送り先の行は置き換える（以前は毎回1行足していて、
	// 同じブラウザへ同じ通知が何度も届いた）。異なる送り先の数は上限で止める。
	// 置き換えになる登録し直しは、上限に達していても断らない（既に届いているブラウザを外さない）。
	// 公開鍵を作り直す前の行は送信に使われないので、上限には数えない（数えると、届いていない行で埋まって登録できなくなる）
	g.notificationTargetMutex.Lock()
	defer g.notificationTargetMutex.Unlock()
	allTargets, err := g.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.GetAllGkillNotificationTargets(r.Context())
	if err != nil {
		err = fmt.Errorf("error at get all gkill notification targets user id = %s: %w", userID, err)
		slog.Log(r.Context(), gkill_log.Error, "error at get all gkill notification targets", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AddGkillNotificationTargetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	sameEndpointTargetIDs := []string{}
	otherEndpoints := map[string]struct{}{}
	for _, target := range allTargets {
		if target.UserID != userID {
			continue
		}
		targetEndpoint, parseErr := gkill_notification.EndpointOf(string(target.Subscription))
		if parseErr == nil && targetEndpoint == endpoint {
			sameEndpointTargetIDs = append(sameEndpointTargetIDs, target.ID)
			continue
		}
		if target.PublicKey == request.PublicKey {
			otherEndpoints[targetEndpoint] = struct{}{}
		}
	}
	if len(sameEndpointTargetIDs) == 0 && len(otherEndpoints) >= gkill_notification.MaxTargetsPerUser {
		slog.Log(r.Context(), gkill_log.Warn, "too many web push targets", "user_id", fmt.Sprintf("%q", userID), "count", len(otherEndpoints))
		gkillError := &message.GkillError{
			ErrorCode:    message.TooManyGkillNotificationTargetsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "TOO_MANY_WEB_PUSH_TARGETS_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	gkillNotificationTarget := &gkill_notification.GkillNotificateTarget{
		ID:           sqlite3impl.GenerateNewID(),
		UserID:       userID,
		PublicKey:    request.PublicKey,
		Subscription: gkill_notification.JSONString(request.Subscription),
	}

	_, err = g.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.AddGkillNotificationTarget(r.Context(), gkillNotificationTarget)
	if err != nil {
		err = fmt.Errorf("error at add mi notification target : %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at add mi notification target", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AddGkillNotificationTargetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	// 古い行は、新しい行が入ってから消す。先に消すと、足すのに失敗したときに届いていたブラウザが外れる。
	// 消し残しても送信の側が同じ送り先を1つにまとめるので（TargetsToSend）、登録は成功として返す
	for _, targetID := range sameEndpointTargetIDs {
		if _, err := g.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.DeleteGkillNotificationTarget(r.Context(), targetID); err != nil {
			err = fmt.Errorf("error at delete replaced gkill notification target id = %s: %w", targetID, err)
			slog.Log(r.Context(), gkill_log.Warn, "error at delete replaced gkill notification target", "error", fmt.Sprintf("%q", err))
		}
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.RegisterGkillNotificationSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_REGISTER_MI_TASK_NOTIFICATION_MESSAGE"}),
	})
}

// currentGkillNotificationPublicKey は、この端末のサーバ設定の Web Push の公開鍵を返す。
func (g *GkillServerAPI) currentGkillNotificationPublicKey(ctx context.Context, device string) (string, error) {
	serverConfigs, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		return "", err
	}
	for _, serverConfig := range serverConfigs {
		if serverConfig.Device == device {
			return serverConfig.GkillNotificationPublicKey, nil
		}
	}
	return "", fmt.Errorf("server config not found for device %s", device)
}
