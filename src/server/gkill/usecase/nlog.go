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

// invalidNlogAmountError は金額が整数として読めないときの入力エラーを返す。読めるなら nil。
//
// 金額は整数だけが仕様（DB の AMOUNT・MCP のスキーマ・メモ帳の支出がすべて整数）。書き込み（insertNlogRow）も
// Int64 で読むが、そこで失敗すると AddNlogError / UpdateNlogError の 500 になり、小数・空・指数表記という
// 利用者の入力の不備が「内部エラー」に見えていた。書き込みより手前で、要求の不備（400）として返す。
// errorCode には呼び出し元の要求の不備のコード（InvalidAddNlogRequestDataError / InvalidUpdateNlogRequestDataError）を渡す。
func invalidNlogAmountError(localeName, errorCode string, nlog reps.Nlog) *message.GkillError {
	if _, err := nlog.Amount.Int64(); err != nil {
		return &message.GkillError{
			ErrorCode:    errorCode,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "NLOG_AMOUNT_IS_NOT_INTEGER_MESSAGE"}),
			Cause:        fmt.Errorf("nlog amount must be an integer: %q: %w", nlog.Amount.String(), err),
		}
	}
	return nil
}

// AddNlog はNlogを追加するユースケース
func (uc *UsecaseContext) AddNlog(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, nlog reps.Nlog, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// 金額が整数でなければ、書き込み（500）まで行かせず入力エラー（400）で返す
	if amountErr := invalidNlogAmountError(localeName, message.InvalidAddNlogRequestDataError, nlog); amountErr != nil {
		gkillErrors = append(gkillErrors, amountErr)
		return gkillErrors, nil
	}

	existNlog, err := repositories.NlogReps.GetNlog(ctx, nlog.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get nlog user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get nlog user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetNlogError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_NLOG_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existNlog != nil {
		err = fmt.Errorf("exist nlog id = %s", nlog.ID)
		slog.Log(ctx, gkill_log.Debug, "exist nlog id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.AlreadyExistNlogError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_NLOG_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteNlogRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_ADD_NLOG_MESSAGE", "nlog"))
		return gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteNlogRep.AddNlogInfo(ctx, nlog)
		if err != nil {
			err = fmt.Errorf("error at add nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Debug, "error at add nlog user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_NLOG_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		err = repositories.WriteThroughNlogCache(ctx, nlog)
		if err != nil {
			err = fmt.Errorf("error at add nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.NlogTempRep.AddNlogInfo(ctx, nlog, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at add nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Debug, "error at add nlog user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_NLOG_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteNlogRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_NLOG_ADDED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              nlog.IsDeleted,
			TargetID:                               nlog.ID,
			DataUpdateTime:                         nlog.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(nlog.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for nlog user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// UpdateNlog はNlogを更新するユースケース
func (uc *UsecaseContext) UpdateNlog(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, nlog reps.Nlog, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// 金額が整数でなければ、書き込み（500）まで行かせず入力エラー（400）で返す
	if amountErr := invalidNlogAmountError(localeName, message.InvalidUpdateNlogRequestDataError, nlog); amountErr != nil {
		gkillErrors = append(gkillErrors, amountErr)
		return gkillErrors, nil
	}

	existNlog, err := repositories.NlogReps.GetNlog(ctx, nlog.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get nlog user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get nlog user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetNlogError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_NLOG_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existNlog == nil {
		err = fmt.Errorf("not exist nlog id = %s", nlog.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist nlog id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundNlogError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_NLOG_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteNlogRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_NLOG_MESSAGE", "nlog"))
		return gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteNlogRep.AddNlogInfo(ctx, nlog)
		if err != nil {
			err = fmt.Errorf("error at update nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Debug, "error at update nlog user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_NLOG_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		// **クライアントがエコーした rep_name をそのままキャッシュへ入れない。**
		// 実体は WriteNlogRep（書き込み先rep）へ足したので、キャッシュ表の REP_NAME もそこに合わせる。
		// 取得元repの名前のまま入れると、端末別にrepを分けている環境で他端末由来の記録を編集したとき、
		// find_filter.go の filterKyousByRepName が「非空で、指定repに無い名前」として除外し、
		// **更新した記録が一覧から消え、次の UpdateCache（デフォルトでは自動で実行されない）まで戻らない**。
		// 取れなければ空にする ―― 空は filterKyousByRepName が残すので安全側。
		if writeRepName, repNameErr := repositories.WriteNlogRep.GetRepName(ctx); repNameErr == nil {
			nlog.RepName = writeRepName
		} else {
			nlog.RepName = ""
		}
		err = repositories.WriteThroughNlogCache(ctx, nlog)
		if err != nil {
			err = fmt.Errorf("error at update nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.NlogTempRep.AddNlogInfo(ctx, nlog, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at update nlog user id = %s device = %s nlog = %#v: %w", userID, device, nlog, err)
			slog.Log(ctx, gkill_log.Debug, "error at update nlog user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_NLOG_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteNlogRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetNlogError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_NLOG_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              nlog.IsDeleted,
			TargetID:                               nlog.ID,
			DataUpdateTime:                         nlog.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(nlog.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for nlog user id = %s device = %s id = %s: %w", userID, device, nlog.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// GetNlogHistories はNlog履歴を取得するユースケース
func (uc *UsecaseContext) GetNlogHistories(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, repName *string) ([]reps.Nlog, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	nlogHistories, err := repositories.NlogReps.GetNlogHistoriesByRepName(ctx, id, repName)
	if err != nil {
		err = fmt.Errorf("error at get nlog user id = %s device = %s id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get nlog user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetNlogError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_NLOG_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return nlogHistories, nil, nil
}
