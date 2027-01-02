package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// UpdateIDFKyou はIDFKyouを更新するユースケース
//
// ファイルのある rep（TargetRepName）は、要求の値を使わず、保存済みのバージョンから決める（findFileRepNameToStore）。
func (uc *UsecaseContext) UpdateIDFKyou(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, idfKyou reps.IDFKyou, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	storedVersions, err := repositories.IDFKyouReps.GetIDFKyouHistories(ctx, idfKyou.ID)
	if err != nil {
		err = fmt.Errorf("error at get idfKyou user id = %s device = %s id = %s: %w", userID, device, idfKyou.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get idfKyou user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetIDFKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if len(storedVersions) == 0 {
		err = fmt.Errorf("not exist idfKyou id = %s", idfKyou.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist idfKyou id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundIDFKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 外を指す名前へは変えさせない。もう保存されている名前なら通す（断ると、その記録を削除できない。読むときに外のファイルは開かない）
	isStoredFileName := slices.ContainsFunc(storedVersions, func(version reps.IDFKyou) bool { return version.TargetFile == idfKyou.TargetFile })
	if !isStoredFileName && !reps.IsIDFFileNameInsideRep(idfKyou.TargetFile) {
		err = fmt.Errorf("file name of idfKyou points outside of rep user id = %s device = %s id = %s", userID, device, idfKyou.ID)
		slog.Log(ctx, gkill_log.Debug, "file name of idfKyou points outside of rep", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.InvalidUpdateIDFKyouRequestDataError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	idfKyou.TargetRepName, err = findFileRepNameToStore(ctx, repositories, idfKyou, storedVersions)
	if err != nil {
		err = fmt.Errorf("error at find file rep name user id = %s device = %s id = %s: %w", userID, device, idfKyou.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at find file rep name", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetIDFKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteIDFKyouRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_IDFKYOU_MESSAGE", "idfkyou"))
		return gkillErrors, nil
	}
	writeRepName := ""
	if txID == nil {
		writeRepName, err = repositories.WriteIDFKyouRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, idfKyou.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetIDFKyouError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		// 要求の RepName は、取得したバージョンが入っていた rep の名前。キャッシュにはこの値のまま入るので、
		// 直さないと、rep で絞った検索に次のキャッシュの更新まで出ない（WriteThroughIDFKyouCache は上書きしない）
		idfKyou.RepName = writeRepName
		err := repositories.WriteIDFKyouRep.AddIDFKyouInfo(ctx, idfKyou)
		if err != nil {
			err = fmt.Errorf("error at update idfKyou user id = %s device = %s idfKyou = %#v: %w", userID, device, idfKyou, err)
			slog.Log(ctx, gkill_log.Debug, "error at update idfKyou user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateIDFKyouError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		err = repositories.WriteThroughIDFKyouCache(ctx, idfKyou)
		if err != nil {
			err = fmt.Errorf("error at update idfKyou user id = %s device = %s idfKyou = %#v: %w", userID, device, idfKyou, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err := repositories.TempReps.IDFKyouTempRep.AddIDFKyouInfo(ctx, idfKyou, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at update idfKyou user id = %s device = %s idfKyou = %#v: %w", userID, device, idfKyou, err)
			slog.Log(ctx, gkill_log.Debug, "error at update idfKyou user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateIDFKyouError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              idfKyou.IsDeleted,
			TargetID:                               idfKyou.ID,
			DataUpdateTime:                         idfKyou.UpdateTime,
			LatestDataRepositoryName:               writeRepName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(idfKyou.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for idfKyou user id = %s device = %s id = %s: %w", userID, device, idfKyou.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// findFileRepNameToStore は、新しいバージョンに保存する、ファイルのある rep の名前を、保存済みのバージョンから決める。
//
// 基にするのは、要求の file_url とファイル名が一致するバージョン（画面の履歴から開いて保存したもの）。無ければ最新のもの。
// 要求の rep_name や file_url をそのまま使わないのは、この記録と関係のない rep のファイルを指せてしまうため。
func findFileRepNameToStore(ctx context.Context, repositories *reps.GkillRepositories, idfKyou reps.IDFKyou, storedVersions []reps.IDFKyou) (string, error) {
	newestFirst := slices.Clone(storedVersions)
	slices.SortStableFunc(newestFirst, func(a, b reps.IDFKyou) int { return b.UpdateTime.Compare(a.UpdateTime) })
	base := newestFirst[0]
	for _, version := range newestFirst {
		if version.FileURL == idfKyou.FileURL && version.TargetFile == idfKyou.TargetFile {
			base = version
			break
		}
	}

	// 読み込んでいない rep（外した外付けドライブなど）を指しているなら、その名前のまま残す
	unloadedRepName, err := repositories.FindUnloadedIDFFileRepName(ctx, base)
	if err != nil {
		return "", fmt.Errorf("error at find unloaded idf file rep name id = %s: %w", idfKyou.ID, err)
	}
	if unloadedRepName != "" {
		return unloadedRepName, nil
	}

	// 以前のバージョンで編集して、ファイルの場所を失った記録を直す。記録と同じ rep にあることになっているのに
	// ファイルが無いときだけ、ほかの rep にある同じ名前のファイルを指すバージョンを使う。
	// 古いものから探す。取り込んだときのバージョンは必ず正しく、途中のバージョンは同じ理由で違う rep を指していることがある
	if base.TargetRepName == base.RepName && !isExistingFile(base.ContentPath) {
		for _, version := range slices.Backward(newestFirst) {
			if version.TargetFile == base.TargetFile && version.TargetRepName != base.TargetRepName && isExistingFile(version.ContentPath) {
				return version.TargetRepName, nil
			}
		}
	}
	return base.TargetRepName, nil
}

func isExistingFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// GetIDFKyouHistories はIDFKyou履歴を取得するユースケース
func (uc *UsecaseContext) GetIDFKyouHistories(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, repName *string) ([]reps.IDFKyou, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	idfKyouHistories, err := repositories.IDFKyouReps.GetIDFKyouHistoriesByRepName(ctx, id, repName)
	if err != nil {
		err = fmt.Errorf("error at get idfKyou user id = %s device = %s id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get idfKyou user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetIDFKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_IDFKYOU_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return idfKyouHistories, nil, nil
}
