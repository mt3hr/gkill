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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleUploadFiles は、base64で送られたファイル群をIDFリポジトリのディレクトリへ保存し、
// IDFKyouとして登録します。
//
// POST /api/upload_files（wrapNoAuth）
// req_res.UploadFilesRequest / req_res.UploadFilesResponse
//
// wrapNoAuth登録ですが、ハンドラ内でSessionIDからアカウントを解決するので未認証では使えません。
// 保存先はTargetRepNameに名前が一致するIDFリポジトリで、書き込み先に指定していないものも選べます。
// 見つからなければエラーです。
// 保存名の衝突時の扱いはConflictBehaviorに従います。
// ファイルの書き出しは並列で、1件でも失敗したらエラーだけを返してIDFKyouの登録は行いません
// （このとき書き出し済みのファイルはディスクに残ります）。
// 処理中はSetSkipIDFでIDFのスキャンを止めます。
// 成功時は登録したKyouをRelatedTimeの降順で返します。
func (g *GkillServerAPI) HandleUploadFiles(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.UploadFilesRequest{}
	response := &req_res.UploadFilesResponse{}

	g.GkillDAOManager.SetSkipIDF(true)
	defer g.GkillDAOManager.SetSkipIDF(false)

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
				ErrorCode:    message.InvalidUploadFilesResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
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
			ErrorCode:    message.InvalidUploadFilesRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	g.GkillDAOManager.SetSkipIDF(true)
	defer g.GkillDAOManager.SetSkipIDF(false)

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
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// repNameが一致するIDFRepを取得する。
	// キャッシュが有効なとき IDFKyouReps は1つのキャッシュrepにまとまっていて、GetRepName は "IDFKyouReps" を返す。
	// 元のrepを取り出してから名前で探す（handle_file_serve.go と同じ）。
	idfRepImpls, err := repositories.IDFKyouReps.UnWrapTyped()
	if err != nil {
		err = fmt.Errorf("error at unwrap idf kyou reps in upload files: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at unwrap idf kyou reps in upload files", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.RepositoriesGetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	var targetRep reps.IDFKyouRepository
	for _, idfRep := range idfRepImpls {
		repName, err := idfRep.GetRepName(r.Context())
		if err != nil {
			err = fmt.Errorf("error at get rep name from idf rep: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get rep name from idf rep", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidStatusGetRepNameError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		if repName == request.TargetRepName {
			targetRep = idfRep
			break
		}
	}

	if targetRep == nil {
		err := fmt.Errorf("error at not found target idf rep %s", request.TargetRepName)
		slog.Log(r.Context(), gkill_log.Debug, "error at not found target idf rep", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.NotFoundTargetIDFRepError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 作成アプリ名。画面は送らないので "gkill"、MCP は自分のアプリ名を送る。
	createApp := request.CreateApp
	if createApp == "" {
		createApp = "gkill"
	}
	// 記録の作成・更新の端末欄に記録する端末名。空ならサーバの端末名（MCP は "mcp" を送る）。
	// 書き込み先の rep の引き当てなどには device をそのまま使う。
	recordDevice := request.CreateDevice
	if recordDevice == "" {
		recordDevice = device
	}

	// ファイルを保存/IDFを追加する
	savedIDFKyouIDs := []string{}
	gkillErrors := []*message.GkillError{}
	idfKyouCh := make(chan *reps.IDFKyou, len(request.Files))
	gkillErrorCh := make(chan *message.GkillError, len(request.Files))
	defer close(idfKyouCh)
	defer close(gkillErrorCh)
	wg := &sync.WaitGroup{}
	for _, fileInfo := range request.Files {
		// GetPath("") はIDFのDBファイルパス (contentDir/.gkill/gkill_id.db) を返す。
		// ファイルを保存するのは contentDir なので2つ上のディレクトリを使う。
		dbPath, err := targetRep.GetPath(r.Context(), "")
		if err != nil {
			err := fmt.Errorf("error at get target rep path at %s: %w", request.TargetRepName, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get target rep path", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetRepPathError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		repDir := filepath.Dir(filepath.Dir(dbPath))
		// ファイル名解決
		estimateCreateFileName, err := g.resolveFileName(repDir, fileInfo.FileName, request.ConflictBehavior)
		if err != nil {
			err := fmt.Errorf("error at resolve save file name at %s filename= %s: %w", request.TargetRepName, fileInfo.FileName, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at resolve save file name", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetRepPathError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		wg.Add(1)
		go func(filename string, base64Data string) {
			defer wg.Done()
			var gkillError *message.GkillError
			parts := strings.SplitN(base64Data, ",", 2)
			encoded := parts[len(parts)-1]
			base64Reader := bufio.NewReader(strings.NewReader(encoded))
			decoder := base64.NewDecoder(base64.StdEncoding, base64Reader)

			// 同一ディレクトリの一時ファイルへ書いてから rename で確定する。
			// 直接 O_TRUNC で開くと Override 時に io.Copy が途中失敗すると元のファイルが破損する。
			// rename 成功まで元のファイルはそのまま残る（ZIP展開の tmp+rename と同じやり方）。
			uploadFailed := func() {
				slog.Log(r.Context(), gkill_log.Debug, "error at upload files", "error", "upload failed")
				gkillErrorCh <- &message.GkillError{
					ErrorCode:    message.GetRepPathError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
				}
			}
			tmpFile, err := os.CreateTemp(filepath.Dir(filename), ".upload-*")
			if err != nil {
				err := fmt.Errorf("error at create temp file for %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at create temp file", "error", fmt.Sprintf("%q", err))
				gkillError = &message.GkillError{
					ErrorCode:    message.GetRepPathError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
					Cause:        err,
				}
				gkillErrorCh <- gkillError
				return
			}
			tmpName := tmpFile.Name()
			_, copyErr := io.Copy(tmpFile, decoder)
			closeErr := tmpFile.Close()
			if copyErr != nil {
				os.Remove(tmpName)
				err = fmt.Errorf("error at copy file content filename= %s: %w", filename, copyErr)
				slog.Log(r.Context(), gkill_log.Debug, "error at copy file content filename", "error", fmt.Sprintf("%q", err))
				uploadFailed()
				return
			}
			if closeErr != nil {
				os.Remove(tmpName)
				err = fmt.Errorf("error at close temp file for %s: %w", filename, closeErr)
				slog.Log(r.Context(), gkill_log.Debug, "error at close temp file", "error", fmt.Sprintf("%q", err))
				uploadFailed()
				return
			}
			if err := os.Rename(tmpName, filename); err != nil {
				os.Remove(tmpName)
				err = fmt.Errorf("error at rename temp file to %s: %w", filename, err)
				slog.Log(r.Context(), gkill_log.Debug, "error at rename temp file", "error", fmt.Sprintf("%q", err))
				uploadFailed()
				return
			}
			os.Chtimes(filename, time.Now(), fileInfo.LastModified)

			// idfKyouを作る。日時は写真の撮影日時があればそれ、無ければファイルの更新日時
			idfKyou := &reps.IDFKyou{
				IsDeleted:    false,
				ID:           GenerateNewID(),
				RelatedTime:  uploadedFileRelatedTime(filename, fileInfo.LastModified),
				CreateTime:   time.Now(),
				CreateApp:    createApp,
				CreateDevice: recordDevice,
				CreateUser:   userID,
				UpdateTime:   time.Now(),
				UpdateApp:    createApp,
				UpdateUser:   userID,
				UpdateDevice: recordDevice,
				TargetFile:   filepath.Base(filename),
				// 実 rep は書かない（読むときに contentDir と TargetFile から組み立てる）が、キャッシュ rep には
				// この値のまま入る。キャッシュの検索は CONTENT_PATH が空の行を「繋がっていない rep の ID」として
				// 読み飛ばすので、空のまま書き戻すと上げたファイルが次の UpdateCache まで検索に出ない。
				ContentPath: filename,
				RepName:     request.TargetRepName, // 無視される
				DataType:    "idf",                 // 無視される
				FileURL:     "",                    // 無視される
				IsImage:     false,                 //無視される
			}
			idfKyouCh <- idfKyou
		}(estimateCreateFileName, fileInfo.DataBase64)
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

	repName, err := targetRep.GetRepName(r.Context())
	if err != nil {
		err = fmt.Errorf("error at get rep name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get rep name", "error", fmt.Sprintf("%q", err))
		gkillError = &message.GkillError{
			ErrorCode:    message.GetRepPathError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// idfKyou集約
loop:
	for {
		select {
		case idfKyou := <-idfKyouCh:
			if idfKyou != nil {
				savedIDFKyouIDs = append(savedIDFKyouIDs, idfKyou.ID)
				err = targetRep.AddIDFKyouInfo(r.Context(), *idfKyou)
				if err != nil {
					err := fmt.Errorf("error at add idf kyou info at %s: %w", request.TargetRepName, err)
					slog.Log(r.Context(), gkill_log.Debug, "error at add idf kyou info", "error", fmt.Sprintf("%q", err))
					gkillError = &message.GkillError{
						ErrorCode:    message.GetRepPathError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_MESSAGE"}),
						Cause:        err,
					}
					response.Errors = append(response.Errors, gkillError)
					return
				}
				err = repositories.WriteThroughIDFKyouCache(r.Context(), *idfKyou)
				if err != nil {
					err = fmt.Errorf("error at add idf kyou info to cache rep at %s: %w", request.TargetRepName, err)
					slog.Log(r.Context(), gkill_log.Error, "error at add idf kyou info to cache rep at", "error", fmt.Sprintf("%q", err))
				}

				// defer g.WebPushUpdatedData(r.Context(), userID, device, idfKyou.ID)
				latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
					IsDeleted:                              idfKyou.IsDeleted,
					TargetID:                               idfKyou.ID,
					DataUpdateTime:                         idfKyou.UpdateTime,
					LatestDataRepositoryName:               repName,
					LatestDataRepositoryAddressUpdatedTime: time.Now(),
				}
				repositories.SetLatestDataRepositoryAddress(idfKyou.ID, latestDataRepositoryAddress)

				_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(r.Context(), latestDataRepositoryAddress)
				if err != nil {
					err = fmt.Errorf("error at update or add latest data repository address: %w", err)
					slog.Log(r.Context(), gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
				}
			}
		default:
			break loop
		}
	}

	kyous := []reps.Kyou{}
	for _, idfKyouID := range savedIDFKyouIDs {
		kyou, err := targetRep.GetKyou(r.Context(), idfKyouID, nil)
		if err != nil {
			err := fmt.Errorf("error at get kyou at %s: %w", request.TargetRepName, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get kyou", "error", fmt.Sprintf("%q", err))
			gkillError = &message.GkillError{
				ErrorCode:    message.GetRepPathError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPLOAD_FILE_GET_KYOU_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		kyous = append(kyous, *kyou)
	}

	slices.SortFunc(kyous, func(a, b reps.Kyou) int {
		return b.RelatedTime.Compare(a.RelatedTime)
	})

	response.UploadedKyous = kyous
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.UploadFilesSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPLOAD_FILE_GET_KYOU_MESSAGE"}),
	})
}
