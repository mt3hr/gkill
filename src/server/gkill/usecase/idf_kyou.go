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

// UpdateIDFKyou はIDFKyouを更新するユースケース
func (uc *UsecaseContext) UpdateIDFKyou(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, idfKyou reps.IDFKyou, txID *string) ([]*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	existIDFKyou, err := repositories.IDFKyouReps.GetIDFKyou(ctx, idfKyou.ID, nil)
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
	if existIDFKyou == nil {
		err = fmt.Errorf("not exist idfKyou id = %s", idfKyou.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist idfKyou id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundIDFKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_MESSAGE"}),
		})
		return gkillErrors, nil
	}

	// ContentPath は json:"-" なので、要求から来た idfKyou では空になっている。実 rep は書かない（読むときに
	// contentDir と file_name から組み立てる）が、キャッシュ rep にはこの値のまま入り、キャッシュの検索は
	// CONTENT_PATH が空の行を読み飛ばす。空のまま書き戻すと、関連時刻を直した・復元したファイルの記録が
	// 次の UpdateCache まで検索から消える（アップロードで直したのと同じ不具合。ADR-0635 / ADR-0636）。
	if idfKyou.ContentPath == "" {
		idfKyou.ContentPath = existIDFKyou.ContentPath
	}
	// commit_tx（連鎖削除）で確定したバージョンは temp rep を通るので、キャッシュ上の ContentPath が空になっている。
	// そのバージョンを消したあとに戻すと、最新バージョンからは取れないので、古いバージョンから取る（どのバージョンも同じファイルを指す）。
	if idfKyou.ContentPath == "" {
		histories, err := repositories.IDFKyouReps.GetIDFKyouHistories(ctx, idfKyou.ID)
		if err != nil {
			// 取れなくても更新そのものは続ける（検索に戻るのが次の UpdateCache になるだけ）
			slog.Log(ctx, gkill_log.Warn, "error at get idf kyou histories for content path", "error", fmt.Sprintf("%q", fmt.Errorf("id = %s: %w", idfKyou.ID, err)))
		}
		for _, history := range histories {
			if history.ContentPath != "" {
				idfKyou.ContentPath = history.ContentPath
				break
			}
		}
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteIDFKyouRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_IDFKYOU_MESSAGE", "idfkyou"))
		return gkillErrors, nil
	}
	if txID == nil {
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
		repName, err := repositories.WriteIDFKyouRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, idfKyou.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetIDFKyouError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_IDFKYOU_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			})
			return gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              idfKyou.IsDeleted,
			TargetID:                               idfKyou.ID,
			DataUpdateTime:                         idfKyou.UpdateTime,
			LatestDataRepositoryName:               repName,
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
