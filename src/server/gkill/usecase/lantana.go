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

// AddLantana はLantanaを追加するユースケース
func (uc *UsecaseContext) AddLantana(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, lantana reps.Lantana, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	existLantana, err := repositories.LantanaReps.GetLantana(ctx, lantana.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get lantana user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get lantana user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetLantanaError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_LANTANA_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existLantana != nil {
		err = fmt.Errorf("exist lantana id = %s", lantana.ID)
		slog.Log(ctx, gkill_log.Debug, "exist lantana id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.AlreadyExistLantanaError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_LANTANA_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteLantanaRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_ADD_LANTANA_MESSAGE", "lantana"))
		return gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteLantanaRep.AddLantanaInfo(ctx, lantana)
		if err != nil {
			err = fmt.Errorf("error at add lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Debug, "error at add lantana user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_LANTANA_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		err = repositories.WriteThroughLantanaCache(ctx, lantana)
		if err != nil {
			err = fmt.Errorf("error at add lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.LantanaTempRep.AddLantanaInfo(ctx, lantana, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at add lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Debug, "error at add lantana user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_LANTANA_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteLantanaRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_LANTANA_ADDED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              lantana.IsDeleted,
			TargetID:                               lantana.ID,
			DataUpdateTime:                         lantana.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(lantana.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for lantana user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// UpdateLantana はLantanaを更新するユースケース
func (uc *UsecaseContext) UpdateLantana(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, lantana reps.Lantana, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	existLantana, err := repositories.LantanaReps.GetLantana(ctx, lantana.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get lantana user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get lantana user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetLantanaError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_LANTANA_MESSAGE"}),
			Cause:        err,
		})
		return gkillErrors, nil
	}
	if existLantana == nil {
		err = fmt.Errorf("not exist lantana id = %s", lantana.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist lantana id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundLantanaError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_LANTANA_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteLantanaRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_LANTANA_MESSAGE", "lantana"))
		return gkillErrors, nil
	}
	if txID == nil {
		err := repositories.WriteLantanaRep.AddLantanaInfo(ctx, lantana)
		if err != nil {
			err = fmt.Errorf("error at update lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Debug, "error at update lantana user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_LANTANA_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		// **クライアントがエコーした rep_name をそのままキャッシュへ入れない。**
		// 実体は WriteLantanaRep（書き込み先rep）へ足したので、キャッシュ表の REP_NAME もそこに合わせる。
		// 取得元repの名前のまま入れると、端末別にrepを分けている環境で他端末由来の記録を編集したとき、
		// find_filter.go の filterKyousByRepName が「非空で、指定repに無い名前」として除外し、
		// **更新した記録が一覧から消え、次の UpdateCache（デフォルトでは自動で実行されない）まで戻らない**。
		// 取れなければ空にする ―― 空は filterKyousByRepName が残すので安全側。
		if writeRepName, repNameErr := repositories.WriteLantanaRep.GetRepName(ctx); repNameErr == nil {
			lantana.RepName = writeRepName
		} else {
			lantana.RepName = ""
		}
		err = repositories.WriteThroughLantanaCache(ctx, lantana)
		if err != nil {
			err = fmt.Errorf("error at update lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err := repositories.TempReps.LantanaTempRep.AddLantanaInfo(ctx, lantana, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at update lantana user id = %s device = %s lantana = %#v: %w", userID, device, lantana, err)
			slog.Log(ctx, gkill_log.Debug, "error at update lantana user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_LANTANA_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteLantanaRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetLantanaError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_LANTANA_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              lantana.IsDeleted,
			TargetID:                               lantana.ID,
			DataUpdateTime:                         lantana.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(lantana.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for lantana user id = %s device = %s id = %s: %w", userID, device, lantana.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	return nil, nil
}

// GetLantanaHistories はLantana履歴を取得するユースケース
func (uc *UsecaseContext) GetLantanaHistories(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, repName *string) ([]reps.Lantana, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	lantanaHistories, err := repositories.LantanaReps.GetLantanaHistoriesByRepName(ctx, id, repName)
	if err != nil {
		err = fmt.Errorf("error at get lantana user id = %s device = %s id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get lantana user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetLantanaError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_LANTANA_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return lantanaHistories, nil, nil
}
