package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleGetPluginContentHTML はプラグインが持つデータの表示用HTMLを取得します。
//
// POST /api/get_plugin_content_html（wrapAuth）
// req_res.GetPluginContentHTMLRequest / req_res.GetPluginContentHTMLResponse
//
// プラグインのデータ本体はgkill側に保存されていないので、
// RepNameでプラグインを引き当ててKyouIDを渡し、HTMLをプラグインのプロセスに作らせます。
// RepNameに一致するプラグインが無い場合はエラーを返します。
func (g *GkillServerAPI) HandleGetPluginContentHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.GetPluginContentHTMLRequest{}
	response := &req_res.GetPluginContentHTMLResponse{Attachments: []gkill_plugin.PluginAttachment{}}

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
			err = fmt.Errorf("error at encode get plugin content html response: %w", err)
			slog.Log(r.Context(), gkill_log.Error, "error at encode get plugin content html response", "error", fmt.Sprintf("%q", err))
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at decode get plugin content html request: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at decode get plugin content html request", "error", fmt.Sprintf("%q", err))
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    message.InvalidGetPluginContentHTMLRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "PLUGIN_CONTENT_FETCH_FAILED_MESSAGE"}),
			Cause:        err,
		})
		return
	}

	auth := AuthFromContext(r.Context())
	userID := auth.UserID

	pm := g.GkillDAOManager.GetPluginManager(userID)
	pluginRepo := pm.GetPluginByRepName(r.Context(), request.RepName)
	if pluginRepo == nil {
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    message.GetPluginContentHTMLError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "PLUGIN_NOT_FOUND_MESSAGE"}),
		})
		return
	}

	// 本文はプラグインプロセスへ問い合わせないと取れず、その問い合わせは
	// プラグインごとに1件ずつ処理される。一覧の行数ぶんの要求が同時に来ると
	// 待ち行列ができるので、サーバ側でキャッシュして受け止める。
	fetch := fetchPluginContentHTML(pluginRepo, request.KyouID)
	content := reps.PluginContent{}
	if request.NoCache {
		// 意味検索用のデータは、今の更新時刻の本文から作る（前の本文から作ると、次に更新されるまで古いまま残る）。
		// 全部の記録を順に読むので、覚えると、画面で見ている記録の分が捨てられる。
		// 途中で中断するとプラグインのプロセスが終了させられることがあるので、最後まで待つ
		content, err = fetch(context.WithoutCancel(r.Context()))
	} else {
		cacheKey := pluginContentHTMLCacheKey(userID, request.RepName, request.KyouID)
		content, err = g.pluginContentHTMLCacheOf().GetOrFetch(r.Context(), cacheKey, fetch)
	}
	if err != nil {
		err = fmt.Errorf("error at get plugin content html %s %s: %w", request.RepName, request.KyouID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get plugin content html", "error", fmt.Sprintf("%q", err))
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    message.GetPluginContentHTMLError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "PLUGIN_CONTENT_FETCH_FAILED_MESSAGE"}),
			Cause:        err,
		})
		return
	}

	response.HTML = content.HTML
	response.Attachments = append(response.Attachments, content.Attachments...)
	if request.InlineAttachments {
		// 本文と同じ理由で、途中で中断しない
		response.HTML = inlinePluginAttachments(context.WithoutCancel(r.Context()), pluginRepo, request.KyouID, content)
	}
}
