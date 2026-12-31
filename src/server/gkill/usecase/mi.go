package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// AddMi はMiを追加するユースケース
func (uc *UsecaseContext) AddMi(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, mi reps.Mi, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	existMi, err := repositories.MiReps.GetMi(ctx, mi.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get mi user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get mi user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetMiError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_MI_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existMi != nil {
		err = fmt.Errorf("exist mi id = %s", mi.ID)
		slog.Log(ctx, gkill_log.Debug, "exist mi id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.AlreadyExistMiError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_MI_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteMiRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_ADD_MI_MESSAGE", "mi"))
		return gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteMiRep.AddMiInfo(ctx, mi)
		if err != nil {
			err = fmt.Errorf("error at add mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Debug, "error at add mi user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_MI_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		err = repositories.WriteThroughMiCache(ctx, mi)
		if err != nil {
			err = fmt.Errorf("error at add mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.MiTempRep.AddMiInfo(ctx, mi, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at add mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Debug, "error at add mi user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_MI_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteMiRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_MI_ADDED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              mi.IsDeleted,
			TargetID:                               mi.ID,
			DataUpdateTime:                         mi.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(mi.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for mi user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// UpdateMi はMiを更新するユースケース
func (uc *UsecaseContext) UpdateMi(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, mi reps.Mi, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// 対象が存在しない場合はエラー
	existMi, err := repositories.MiReps.GetMi(ctx, mi.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get mi user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get mi user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetMiError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_MI_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existMi == nil {
		err = fmt.Errorf("not exist mi id = %s", mi.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist mi id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundMiError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_MI_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteMiRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_MI_MESSAGE", "mi"))
		return gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteMiRep.AddMiInfo(ctx, mi)
		if err != nil {
			err = fmt.Errorf("error at update mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Debug, "error at update mi user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_MI_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		// **クライアントがエコーした rep_name をそのままキャッシュへ入れない。**
		// 実体は WriteMiRep（書き込み先rep）へ足したので、キャッシュ表の REP_NAME もそこに合わせる。
		// 取得元repの名前のまま入れると、端末別にrepを分けている環境で他端末由来の記録を編集したとき、
		// find_filter.go の filterKyousByRepName が「非空で、指定repに無い名前」として除外し、
		// **更新した記録が一覧から消え、次の UpdateCache（デフォルトでは自動で実行されない）まで戻らない**。
		// 取れなければ空にする ―― 空は filterKyousByRepName が残すので安全側。
		if writeRepName, repNameErr := repositories.WriteMiRep.GetRepName(ctx); repNameErr == nil {
			mi.RepName = writeRepName
		} else {
			mi.RepName = ""
		}
		err = repositories.WriteThroughMiCache(ctx, mi)
		if err != nil {
			err = fmt.Errorf("error at update mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.MiTempRep.AddMiInfo(ctx, mi, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at update mi user id = %s device = %s mi = %#v: %w", userID, device, mi, err)
			slog.Log(ctx, gkill_log.Debug, "error at update mi user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_MI_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteMiRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetMiError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_MI_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              mi.IsDeleted,
			TargetID:                               mi.ID,
			DataUpdateTime:                         mi.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(mi.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for mi user id = %s device = %s id = %s: %w", userID, device, mi.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// GetMiHistories はMi履歴を取得するユースケース
func (uc *UsecaseContext) GetMiHistories(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, repName *string) ([]reps.Mi, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	miHistories, err := repositories.MiReps.GetMiHistoriesByRepName(ctx, id, repName)
	if err != nil {
		err = fmt.Errorf("error at get mi user id = %s device = %s id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get mi user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetMiError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_MI_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return miHistories, nil, nil
}

// GetMiBoardList はMiボードリストを取得するユースケース
func (uc *UsecaseContext) GetMiBoardList(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string) ([]string, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	miBoardNames, err := repositories.MiReps.GetBoardNames(ctx)
	if err != nil {
		err = fmt.Errorf("error at get mi board names user id = %s device = %s: %w", userID, device, err)
		slog.Log(ctx, gkill_log.Debug, "error at get mi board names user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetMiBoardNamesError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	// MiReKyouだけが存在するボードも一覧に出す
	miReKyouBoardNames, err := repositories.MiReKyouReps.GetBoardNames(ctx)
	if err != nil {
		err = fmt.Errorf("error at get mirekyou board names user id = %s device = %s: %w", userID, device, err)
		slog.Log(ctx, gkill_log.Debug, "error at get mirekyou board names user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetMiBoardNamesError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	existBoardNames := map[string]struct{}{}
	allBoardNames := []string{}
	for _, boardName := range append(miBoardNames, miReKyouBoardNames...) {
		if _, exist := existBoardNames[boardName]; exist {
			continue
		}
		existBoardNames[boardName] = struct{}{}
		allBoardNames = append(allBoardNames, boardName)
	}

	return allBoardNames, nil, nil
}
