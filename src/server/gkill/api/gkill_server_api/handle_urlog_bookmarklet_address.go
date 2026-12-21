package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/gkill_notification"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// HandleURLogBookmarkletAddress は、ブックマークレットから送られたページ情報を
// URLogとして保存します。
//
// POST /api/urlog_bookmarklet（wrapNoAuth）
// req_res.URLogBookmarkletRequest（対になるレスポンス型は無く、HTTPステータスだけを返します）
//
// 任意のサイト上から呼び出されるのでCORSを全オリジンに開けています。
// 認証はSessionIDですが、ApplicationName が "urlog_bookmarklet" のセッションでなければ
// 通りません (401)。このセッションはログイン時に自動作成されます。
// ImageURL / FaviconURL はサーバ側が取得してbase64で埋め込みます。
// 取得に失敗しても警告ログを残すだけで、保存は続行します。
// 保存後はWeb Pushで通知しますが、通知処理の失敗はHTTPステータスに反映されません。
func (g *GkillServerAPI) HandleURLogBookmarkletAddress(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Content-Type", "application/json")

	request := &req_res.URLogBookmarkletRequest{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse urlog bookmarklet request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse urlog bookmarklet request to json", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// javascript: などの URL は保存しない（reps.IsAllowedURLogURL）。ブックマークレットは開いているページの
	// location.href を送るので、ふつうは http / https しか来ない
	if !reps.IsAllowedURLogURL(request.URL) {
		slog.Log(r.Context(), gkill_log.Warn, "urlog bookmarklet url scheme not allowed", "error_code", message.URLogURLSchemeNotAllowedError)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// アカウントを取得。
	// このハンドラはブックマークレットからの遷移でHTTPステータスだけを返すので、
	// GkillErrorを載せる先が無い。エラーコードはログに残す
	account, gkillError, err := g.getAccountFromSessionIDWithApplicationName(r.Context(), request.SessionID, "urlog_bookmarklet", request.LocaleName)
	if err != nil {
		slog.Log(r.Context(), gkill_log.Debug, "error at account from session id with application name", "error", fmt.Sprintf("%q", err))
		if gkillError != nil {
			slog.Log(r.Context(), gkill_log.Warn, "urlog bookmarklet auth failed", "error_code", gkillError.ErrorCode)
		}
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	userID := account.UserID
	device, err := g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	repositories, err := g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get repositories user id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	var imgBase64 string
	if request.ImageURL != "" {
		imgBase64, err = httpGetBase64Data(request.ImageURL)
		if err != nil {
			err = fmt.Errorf("error at http get base 64 data from %s: %w", request.ImageURL, err)
			slog.Log(r.Context(), gkill_log.Warn, "error at http get base 64 data", "error", fmt.Sprintf("%q", err))
		}
	}
	var faviconBase64 string
	if request.FaviconURL != "" {
		faviconBase64, err = httpGetBase64Data(request.FaviconURL)
		if err != nil {
			err = fmt.Errorf("error at http get base 64 data from %s: %w", request.FaviconURL, err)
			slog.Log(r.Context(), gkill_log.Warn, "error at http get base 64 data", "error", fmt.Sprintf("%q", err))
		}
	}

	urlog := &reps.URLog{
		IsDeleted:      false,
		ID:             GenerateNewID(),
		RelatedTime:    time.Now(),
		CreateTime:     time.Now(),
		CreateApp:      "urlog_bookmarklet",
		CreateDevice:   device,
		CreateUser:     userID,
		UpdateTime:     time.Now(),
		UpdateApp:      "urlog_bookmarklet",
		UpdateUser:     userID,
		UpdateDevice:   device,
		URL:            request.URL,
		Title:          request.Title,
		Description:    request.Description,
		FaviconImage:   faviconBase64,
		ThumbnailImage: imgBase64,
	}

	// 対象が存在する場合はエラー
	existURLog, err := repositories.URLogReps.GetURLog(r.Context(), urlog.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get urlog user id = %s device = %s id = %s: %w", userID, device, urlog.ID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get urlog user id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if existURLog != nil {
		err = fmt.Errorf("exist urlog id = %s", urlog.ID)
		slog.Log(r.Context(), gkill_log.Debug, "exist urlog id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusConflict)
		return
	}

	// applicationConfigを取得
	applicationConfig, err := g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(r.Context(), userID, device)
	if err != nil {
		err = fmt.Errorf("error at get applicationConfig user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get applicationConfig user id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// serverConfigを取得
	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(r.Context(), device)
	if err != nil {
		err = fmt.Errorf("error at get serverConfig user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get serverConfig user id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	urlog.FillURLogField(serverConfig, applicationConfig)

	err = repositories.WriteURLogRep.AddURLogInfo(r.Context(), *urlog)
	if err != nil {
		err = fmt.Errorf("error at add urlog user id = %s device = %s urlog = %#v: %w", userID, device, urlog, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at add urlog user id", "error", fmt.Sprintf("%q", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// defer g.WebPushUpdatedData(r.Context(), userID, device, urlog.ID)

	err = repositories.WriteThroughURLogCache(r.Context(), *urlog)
	if err != nil {
		err = fmt.Errorf("error at add urlog user id = %s device = %s urlog = %#v: %w", userID, device, urlog, err)
		slog.Log(r.Context(), gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
	}

	// rep名の取得に失敗しても、URLog自体はもう保存されている。
	// ここで return すると最新版アドレスの更新を丸ごと飛ばすことになり、
	// 追加したURLogが「最新版の所在」に載らないまま残る。ログだけ残して先へ進む
	repName, err := repositories.WriteURLogRep.GetRepName(r.Context())
	if err != nil {
		err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, urlog.ID, err)
		slog.Log(r.Context(), gkill_log.Warn, "error at get rep name", "error", fmt.Sprintf("%q", err))
	}
	latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
		IsDeleted:                              urlog.IsDeleted,
		TargetID:                               urlog.ID,
		DataUpdateTime:                         urlog.UpdateTime,
		LatestDataRepositoryName:               repName,
		LatestDataRepositoryAddressUpdatedTime: time.Now(),
	}
	repositories.SetLatestDataRepositoryAddress(urlog.ID, latestDataRepositoryAddress)

	_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(r.Context(), latestDataRepositoryAddress)
	if err != nil {
		err = fmt.Errorf("error at add or update latest data repository address for urlog user id = %s device = %s id = %s: %w", userID, device, urlog.ID, err)
		slog.Log(r.Context(), gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
	}

	// 通知する
	// 現在のServerConfigを取得する
	var currentServerConfig *server_config.ServerConfig
	serverConfigs, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(r.Context())
	if err != nil {
		slog.Log(r.Context(), gkill_log.Error, "error at get all server configs", "error", fmt.Sprintf("%q", err))
		return
	}
	for _, serverConfig := range serverConfigs {
		if serverConfig.EnableThisDevice {
			currentServerConfig = serverConfig
		}
	}
	if currentServerConfig == nil {
		err = fmt.Errorf("current server config is not found. in gkill notificator")
		slog.Log(r.Context(), gkill_log.Error, "current server config is not found. in gkill notificator", "error", fmt.Sprintf("%q", err))
		return
	}

	if !currentServerConfig.UseGkillNotification {
		return
	}

	// 送信対象を取得する
	notificationTargets, err := g.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.GetGkillNotificationTargets(r.Context(), userID, currentServerConfig.GkillNotificationPublicKey)
	if err != nil {
		err = fmt.Errorf("get notification target. in gkill notificator.: %w", err)
		slog.Log(r.Context(), gkill_log.Error, "get notification target. in gkill notificator", "error", fmt.Sprintf("%q", err))
		return
	}

	content := &struct {
		Content        string    `json:"content"`
		URL            string    `json:"url"`
		Time           time.Time `json:"time"`
		IsNotification bool      `json:"is_notification"`
	}{
		Content:        urlog.Title,
		URL:            "/kyou?kyou_id=" + urlog.ID,
		Time:           urlog.CreateTime,
		IsNotification: true,
	}
	contentJSONb, err := json.Marshal(content)
	if err != nil {
		err = fmt.Errorf("error at marshal webpush content: %w", err)
		slog.Log(r.Context(), gkill_log.Error, "error at marshal webpush content", "error", fmt.Sprintf("%q", err))
		return
	}

	for _, notificationTarget := range gkill_notification.TargetsToSend(notificationTargets) {
		if g.sendWebPushToTarget(r.Context(), string(notificationTarget.Subscription), contentJSONb, currentServerConfig) {
			_, err := g.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.DeleteGkillNotificationTarget(r.Context(), notificationTarget.ID)
			if err != nil {
				err = fmt.Errorf("error at delete gkill notification target after got 410 Gone: %w", err)
				slog.Log(r.Context(), gkill_log.Warn, "error at delete gkill notification target after got 410 Gone", "error", fmt.Sprintf("%q", err))
			}
		}
	}
}
