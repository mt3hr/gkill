package gkill_server_api

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/gpslogs"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleUploadGPSLogFiles は、base64で送られたGPSログファイルを取り込み、
// 日付ごとに1つのGPXファイルへまとめてGPSLogリポジトリのディレクトリへ書き出します。
//
// POST /api/upload_gpslog_files（wrapNoAuth）
// req_res.UploadGPSLogFilesRequest / req_res.UploadGPSLogFilesResponse
//
// wrapNoAuth登録ですが、ハンドラ内でSessionIDからアカウントを解決するので未認証では使えません。
// 保存先はTargetRepNameに名前が一致するGPSLogリポジトリで、見つからなければエラーです。
// 入力ファイルの解析と、日付ごとのGPX書き出しはそれぞれ並列に行い、
// どちらの段階でも失敗があればエラーだけを返します
// （このとき書き出し済みのファイルはディスクに残ります）。
// ConflictBehaviorがMergeのときは、その日の既存GPSLogも読み出して混ぜてから書き直します。
// 保存名の衝突時の扱いもConflictBehaviorに従います。
// レスポンスに書き出したGPSLogは含めず、成功メッセージだけを返します。
func (g *GkillServerAPI) HandleUploadGPSLogFiles(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.UploadGPSLogFilesRequest{}
	response := &req_res.UploadGPSLogFilesResponse{}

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
			err = fmt.Errorf("error at parse upload files response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse upload files response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidUploadGPSLogFilesResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse upload files request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse upload files request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidUploadGPSLogFilesRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// アカウントを取得
	account, gkillError, err := g.getAccountFromSessionID(r.Context(), request.SessionID, request.LocaleName)
	if err != nil {
		response.Errors = append(response.Errors, gkillError)
		return
	}

	userID := account.UserID
	device, err := g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetDeviceError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	repositories, err := g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get repositories user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.RepositoriesGetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// repNameが一致するGPSLogRepを取得する
	var targetRep reps.GPSLogRepository
	for _, gpsLogRep := range repositories.GPSLogReps {
		// 書き込み口の無いrep(プラグイン由来など)はアップロード先にしない。
		// 画面の選択肢は端末のrep設定から作られるので出てこないが、
		// リクエストを手動で組めばrep名を指定できてしまうため、サーバ側でも弾く。
		if _, readOnly := gpsLogRep.(reps.ReadOnlyGPSLogRepository); readOnly {
			continue
		}
		repName, err := gpsLogRep.GetRepName(r.Context())
		if err != nil {
			err = fmt.Errorf("error at get rep name from gpsLog rep: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get rep name from gpsLog rep", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidStatusGetRepNameError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		if repName == request.TargetRepName {
			targetRep = gpsLogRep
			break
		}
	}

	if targetRep == nil {
		err := fmt.Errorf("error at not found target gpsLog rep %s: %w", request.TargetRepName, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at not found target gpsLog rep", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.NotFoundTargetGPSLogRepError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// ファイルを保存/GPSLogを追加する
	gkillErrors := []*message.GkillError{}
	gpsLogsCh := make(chan []*reps.GPSLog, len(request.GPSLogFiles))
	gkillErrorCh := make(chan *message.GkillError, len(request.GPSLogFiles))
	defer close(gpsLogsCh)
	defer close(gkillErrorCh)
	wg := &sync.WaitGroup{}
	repDir := ""
	for _, fileInfo := range request.GPSLogFiles {
		repDir, err = targetRep.GetPath(r.Context(), "")
		if err != nil {
			err := fmt.Errorf("error at get target rep path at %s: %w", request.TargetRepName, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get target rep path", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetRepPathError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		wg.Add(1)
		go func(filename string, base64Data string) {
			// テンポラリファイル書き込み
			defer wg.Done()
			// data URI プレフィックスの有無どちらでも末尾要素を本文として扱う。
			// 以前は SplitN(...)[1] を長さ未確認で参照しており、カンマ無し入力の
			// index out of range panic が子goroutine内で起きて recoverMiddleware で
			// 回収できずプロセス全体が異常終了していた（handle_upload_files.go と同じ形に揃える）。
			parts := strings.SplitN(base64Data, ",", 2)
			encoded := parts[len(parts)-1]
			base64Reader := bufio.NewReader(strings.NewReader(encoded))
			decoder := base64.NewDecoder(base64.RawStdEncoding, base64Reader)
			base64DataBytes, err := io.ReadAll(decoder)
			if err != nil {
				err := fmt.Errorf("error at load gps log file content filename = %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at load gps log file content filename", "error", fmt.Sprintf("%q", err))
				gkillError = &message.GkillError{
					ErrorCode:    message.ConvertGPSLogError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        err,
				}
				gkillErrorCh <- gkillError
				return
			}

			var gkillError *message.GkillError
			// gpsLogsを作る
			gpsLogs, err := gpslogs.GPSLogFileAsGPSLogs(repDir, filename, request.ConflictBehavior, string(base64DataBytes))
			if err != nil {
				err := fmt.Errorf("error at gps log file as gpx file filename = %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at gps log file as gpx file filename", "error", fmt.Sprintf("%q", err))
				gkillError = &message.GkillError{
					ErrorCode:    message.ConvertGPSLogError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        err,
				}
				gkillErrorCh <- gkillError
				return
			}
			gpsLogsCh <- gpsLogs
		}(fileInfo.FileName, fileInfo.DataBase64)
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case gkillError := <-gkillErrorCh:
			if gkillError != nil {
				gkillErrors = append(gkillErrors, gkillError)
			}
		default:
			break errloop
		}
	}
	if len(gkillErrors) != 0 {
		response.Errors = gkillErrors
		return
	}
	// GPSLogの集約
	uploadedGPSLogs := []*reps.GPSLog{}
loop:
	for {
		select {
		case gpsLogs := <-gpsLogsCh:
			if len(gpsLogs) != 0 {
				uploadedGPSLogs = append(uploadedGPSLogs, gpsLogs...)
			}
		default:
			break loop
		}
	}

	// 日ごとに分ける
	const dateFormat = "20060102"
	gpsLogDateMap := map[string][]reps.GPSLog{}
	fileCount := 0
	for _, gpsLog := range uploadedGPSLogs {
		if _, exist := gpsLogDateMap[gpsLog.RelatedTime.Format(dateFormat)]; !exist {
			gpsLogDateMap[gpsLog.RelatedTime.Format(dateFormat)] = []reps.GPSLog{}
		}
		gpsLogDateMap[gpsLog.RelatedTime.Format(dateFormat)] = append(gpsLogDateMap[gpsLog.RelatedTime.Format(dateFormat)], *gpsLog)
	}
	for range gpsLogDateMap {
		fileCount++
	}

	wg2 := &sync.WaitGroup{}
	gkillErrorCh2 := make(chan *message.GkillError, fileCount)
	defer close(gkillErrorCh2)
	for datestr, gpsLogs := range gpsLogDateMap {
		// ファイル名解決
		filename := fmt.Sprintf("%s.gpx", datestr)
		estimateCreateFileName, err := g.resolveFileName(repDir, filename, request.ConflictBehavior)
		if err != nil {
			err := fmt.Errorf("error at resolve save file name at %s filename= %s: %w", request.TargetRepName, filename, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at resolve save file name", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetRepPathError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		wg2.Add(1)
		go func(filename string, gpsLogs []reps.GPSLog, datestr string) {
			defer wg2.Done()
			// Mergeだったら既存のデータも混ぜる
			if request.ConflictBehavior == req_res.Merge {
				startTime, err := time.Parse(dateFormat, datestr)
				if err != nil {
					err = fmt.Errorf("error at parse date string %s: %w", datestr, err)
					slog.Log(r.Context(), gkill_log.Debug, "error at parse date string", "error", fmt.Sprintf("%q", err))
					gkillErrorCh2 <- &message.GkillError{
						ErrorCode:    message.ConvertGPSLogError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
						Cause:        err,
					}
					return
				}
				endTime := startTime.Add(time.Hour * 24).Add(-time.Millisecond)
				existGPSLogs, err := targetRep.GetGPSLogs(r.Context(), &startTime, &endTime)
				if err != nil {
					err = fmt.Errorf("error at exist gpx datas %s: %w", datestr, err)
					slog.Log(r.Context(), gkill_log.Debug, "error at exist gpx datas", "error", fmt.Sprintf("%q", err))
					gkillErrorCh2 <- &message.GkillError{
						ErrorCode:    message.ConvertGPSLogError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
						Cause:        err,
					}
					return
				}
				gpsLogs = append(gpsLogs, existGPSLogs...)
			}

			gpxFileContent, err := g.generateGPXFileContent(gpsLogs)
			if err != nil {
				err := fmt.Errorf("error at generate gpx file content filename = %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at generate gpx file content filename", "error", fmt.Sprintf("%q", err))
				gkillErrorCh2 <- &message.GkillError{
					ErrorCode:    message.GenerateGPXFileContentError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        err,
				}
				return
			}
			// 一時ファイルへ書いてから rename で確定する（Override 時に元のファイルを破損させない）。
			tmpFile, err := os.CreateTemp(filepath.Dir(filename), ".gpslog-*")
			if err != nil {
				err := fmt.Errorf("error at create temp file for %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at create temp file", "error", fmt.Sprintf("%q", err))
				gkillErrorCh2 <- &message.GkillError{
					ErrorCode:    message.GetRepPathError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        err,
				}
				return
			}
			tmpName := tmpFile.Name()
			_, writeErr := tmpFile.WriteString(gpxFileContent)
			closeErr := tmpFile.Close()
			if writeErr != nil || closeErr != nil {
				os.Remove(tmpName)
				err := fmt.Errorf("error at write gpx content to file filename= %s: write=%v close=%v", filename, writeErr, closeErr)
				slog.Log(r.Context(), gkill_log.Debug, "error at write gpx content to file filename", "error", fmt.Sprintf("%q", err))
				gkillErrorCh2 <- &message.GkillError{
					ErrorCode:    message.WriteGPXFileError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        writeErr,
				}
				return
			}
			if err := os.Rename(tmpName, filename); err != nil {
				os.Remove(tmpName)
				err = fmt.Errorf("error at rename temp file to %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at rename temp file", "error", fmt.Sprintf("%q", err))
				gkillErrorCh2 <- &message.GkillError{
					ErrorCode:    message.WriteGPXFileError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_GPSLOG_FILE_MESSAGE"}),
					Cause:        err,
				}
				return
			}
		}(estimateCreateFileName, gpsLogs, datestr)
	}
	wg2.Wait()

	// エラー集約
errloop2:
	for {
		select {
		case gkillError := <-gkillErrorCh2:
			if gkillError != nil {
				gkillErrors = append(gkillErrors, gkillError)
			}
		default:
			break errloop2
		}
	}
	if len(gkillErrors) != 0 {
		response.Errors = gkillErrors
		return
	}

	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.UploadGPSLogFilesSuccessMessage,
		Message:     "GPSLogファイルアップロードが完了しました",
	})
}
