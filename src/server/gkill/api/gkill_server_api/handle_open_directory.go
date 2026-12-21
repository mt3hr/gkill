package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleOpenDirectory は対象データの実体があるフォルダを、サーバ側のコマンドで開きます。
//
// POST /api/open_directory（wrapAuth）
// req_res.OpenDirectoryRequest / req_res.OpenDirectoryResponse
//
// サーバが動いているマシン上でコマンドを起動する操作なので、
// この PC でログインしたセッション（IsLocalAppUser）で、かつ要求そのものも
// この PC から直接来たとき（isLocalAppRequest）でなければ弾きます。
// 起動するのはサーバ設定のOpenDirectoryCommandで、$filenameと$dirnameを展開して
// 空白区切りでコマンドと引数に分けます。
// プロセスの起動に成功した時点で成功を返し、終了は待ちません。
func (g *GkillServerAPI) HandleOpenDirectory(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.OpenDirectoryRequest{}
	response := &req_res.OpenDirectoryResponse{}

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
			err = fmt.Errorf("error at parse open directory response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse open directory response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidRegisterOpenDirectoryResponse,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse open directory request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse open directory request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidRegisterOpenDirectoryRequest,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	auth := AuthFromContext(r.Context())
	device := auth.Device

	session, err := g.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(r.Context(), request.SessionID)
	if session == nil || err != nil {
		err = fmt.Errorf("error at get login session: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get login session", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.OpenFolderError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	if !isLocalAppRequest(session, r) {
		err = fmt.Errorf("error at get login session")
		slog.Log(r.Context(), gkill_log.Debug, "error at get login session", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.OpenFolderNotLocalAccountError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(context.Background(), device)
	if err != nil {
		err = fmt.Errorf("error at get server config device = %s: %w", device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get server config device", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetServerConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	repositories, err := g.GkillDAOManager.GetRepositories(auth.UserID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories. userid = %s device = %s: %w", auth.UserID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get repositories. userid", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetRepositoriesError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	filename, err := repositories.Reps.GetPath(r.Context(), request.TargetID)
	if err != nil {
		err = fmt.Errorf("error at get path. id = %s userid = %s device = %s: %w", request.TargetID, auth.UserID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get path. id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetRepPathError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	dirname := filepath.Dir(filename)

	cmd := os.Expand(server_config.ResolveOpenCommand(serverConfig.OpenDirectoryCommand), func(str string) string {
		if str == "filename" {
			return filename
		}
		if str == "dirname" {
			return dirname
		}
		return ""
	})
	spl := strings.Split(cmd, " ")
	cmd, args := spl[0], spl[1:]

	err = exec.Command(cmd, args...).Start()
	if err != nil {
		err = fmt.Errorf("error at open file. device = %s: %w", device, err)
		slog.Log(r.Context(), gkill_log.Warn, "error at start open command", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.OpenCommandFailedError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_OPEN_FOLDER_COMMAND_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.OpenDirectorySuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_OPEN_FOLDER_MESSAGE"}),
	})
}
