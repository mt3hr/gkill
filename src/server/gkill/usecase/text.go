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

// AddText はテキストを追加するユースケース
func (uc *UsecaseContext) AddText(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, text reps.Text, txID *string) (*reps.Text, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// 対象が存在する場合はエラー
	existText, err := repositories.GetText(ctx, text.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get text user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}
	if existText != nil {
		err = fmt.Errorf("exist text id = %s", text.ID)
		slog.Log(ctx, gkill_log.Debug, "exist text id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.AlreadyExistTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
		})
		return nil, gkillErrors, nil
	}

	// 対象のKyouが無い場合はエラー
	//
	// **txIDがあるときは検査しない。** KFTL は1つのトランザクションで
	// 「対象のKyouを作る」→「それに注記を付ける」を挿入順に実行するので、
	// この時点で対象はまだ一時リポジトリの中にいて確定していない。
	// 無条件に検査すると、メモ帳からのテキスト付き投入が全滅する。
	//
	// 検査しないと、存在しないIDへ注記を付けても成功が返り、
	// どこにも付いていない宙吊りのテキストができる。
	// IDの取り違えはAIが最も起こしやすい事故で、そのとき気づかないうちに失敗していた。
	if txID == nil {
		targetKyou, err := repositories.GetKyou(ctx, text.TargetID, nil)
		if err != nil {
			err = fmt.Errorf("error at get kyou user id = %s device = %s target id = %s: %w", userID, device, text.TargetID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get kyou user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
		if targetKyou == nil {
			err = fmt.Errorf("not found target kyou id = %s", text.TargetID)
			slog.Log(ctx, gkill_log.Debug, "not found target kyou id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.NotFoundKyouInfoError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
			})
			return nil, gkillErrors, nil
		}
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteTextRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_ADD_TEXT_MESSAGE", "text"))
		return nil, gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteTextRep.AddTextInfo(ctx, text)
		if err != nil {
			err = fmt.Errorf("error at add text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Debug, "error at add text user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
		err = repositories.WriteThroughTextCache(ctx, text)
		if err != nil {
			err = fmt.Errorf("error at add text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.TextTempRep.AddTextInfo(ctx, text, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at add text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Debug, "error at add text user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.AddTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteTextRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_ADDED_GET_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              text.IsDeleted,
			TargetID:                               text.ID,
			TargetIDInData:                         &text.TargetID,
			DataUpdateTime:                         text.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(text.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	addedText, err := repositories.GetText(ctx, text.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get text user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_TEXT_ADDED_GET_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return addedText, nil, nil
}

// UpdateText はテキストを更新するユースケース
func (uc *UsecaseContext) UpdateText(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, text reps.Text, txID *string) (*reps.Text, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// 対象が存在しない場合はエラー
	existText, err := repositories.GetText(ctx, text.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get text user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}
	if existText == nil {
		err = fmt.Errorf("not exist text id = %s", text.ID)
		slog.Log(ctx, gkill_log.Debug, "not exist text id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.NotFoundTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_MESSAGE"}),
		})
		return nil, gkillErrors, nil
	}

	// 書き込み先 rep が未設定なら nil ポインタ参照で異常終了する前に、設定不備として返す（reason: write_rep_missing）。
	if txID == nil && repositories.WriteTextRep == nil {
		gkillErrors = append(gkillErrors, writeRepMissingError(localeName, "FAILED_UPDATE_TEXT_MESSAGE", "text"))
		return nil, gkillErrors, nil
	}
	if txID == nil {
		err = repositories.WriteTextRep.AddTextInfo(ctx, text)
		if err != nil {
			err = fmt.Errorf("error at update text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Debug, "error at update text user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}

		// **クライアントがエコーした rep_name をそのままキャッシュへ入れない。**
		// 実体は WriteTextRep（書き込み先rep）へ足したので、キャッシュ表の REP_NAME もそこに合わせる。
		// 取得元repの名前のまま入れると、端末別にrepを分けている環境で他端末由来の記録を編集したとき、
		// find_filter.go の filterKyousByRepName が「非空で、指定repに無い名前」として除外し、
		// **更新した記録が一覧から消え、次の UpdateCache（デフォルトでは自動で実行されない）まで戻らない**。
		// 取れなければ空にする ―― 空は filterKyousByRepName が残すので安全側。
		if writeRepName, repNameErr := repositories.WriteTextRep.GetRepName(ctx); repNameErr == nil {
			text.RepName = writeRepName
		} else {
			text.RepName = ""
		}
		err = repositories.WriteThroughTextCache(ctx, text)
		if err != nil {
			err = fmt.Errorf("error at update text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Error, "error at write through cache", "error", fmt.Sprintf("%q", err))
		}
	} else {
		err = repositories.TempReps.TextTempRep.AddTextInfo(ctx, text, *txID, userID, device)
		if err != nil {
			err = fmt.Errorf("error at update text user id = %s device = %s text = %#v: %w", userID, device, text, err)
			slog.Log(ctx, gkill_log.Debug, "error at update text user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.UpdateTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
	}

	// **tx 中は最新版アドレス表を進めない。** 実体は temp rep にしか無く、表は commit_tx が確定時に書く。
	// ここで進めると、失敗 → discard_tx のあとに表だけが新しい時刻で残り、find_filter.go の
	// 「表より古いバージョンは除外」で**既存の記録が検索から消える**（2026-09-15 まで実際にそうなっていた）。
	if txID == nil {
		repName, err := repositories.WriteTextRep.GetRepName(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
			slog.Log(ctx, gkill_log.Debug, "error at get rep name user id", "error", fmt.Sprintf("%q", err))
			gkillErrors = append(gkillErrors, &message.GkillError{
				ErrorCode:    message.GetTextError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			})
			return nil, gkillErrors, nil
		}
		latestDataRepositoryAddress := gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                              text.IsDeleted,
			TargetID:                               text.ID,
			TargetIDInData:                         &text.TargetID,
			DataUpdateTime:                         text.UpdateTime,
			LatestDataRepositoryName:               repName,
			LatestDataRepositoryAddressUpdatedTime: time.Now(),
		}
		repositories.SetLatestDataRepositoryAddress(text.ID, latestDataRepositoryAddress)

		_, err = repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
		if err != nil {
			err = fmt.Errorf("error at add or update latest data repository address for text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
			slog.Log(ctx, gkill_log.Error, "error at add or update latest data repository address", "error", fmt.Sprintf("%q", err))
		}
	}

	updatedText, err := repositories.GetText(ctx, text.ID, nil)
	if err != nil {
		err = fmt.Errorf("error at get text user id = %s device = %s id = %s: %w", userID, device, text.ID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get text user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_TEXT_UPDATED_GET_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return updatedText, nil, nil
}

// GetTextsByTargetID はターゲットIDに紐づくテキストを取得するユースケース
func (uc *UsecaseContext) GetTextsByTargetID(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, targetID string) ([]reps.Text, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	texts, err := repositories.GetTextsByTargetID(ctx, targetID)
	if err != nil {
		err = fmt.Errorf("error at get texts by target id user id = %s device = %s target id = %s: %w", userID, device, targetID, err)
		slog.Log(ctx, gkill_log.Debug, "error at get texts by target id user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextsByTargetIDError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_TEXTS_BY_TARGET_ID_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return texts, nil, nil
}

// GetTextHistoriesByTextID はテキストIDに紐づくテキスト履歴を取得するユースケース
func (uc *UsecaseContext) GetTextHistoriesByTextID(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, updateTime *time.Time, repName *string) ([]reps.Text, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// UpdateTimeが指定されていれば一致するものを、そうでなければIDが一致する履歴全部を取得する
	var texts []reps.Text
	var err error
	if updateTime != nil {
		var text *reps.Text
		text, err = repositories.GetText(ctx, id, updateTime)
		if err == nil && text != nil {
			texts = []reps.Text{*text}
		}
	} else {
		texts, err = repositories.TextReps.GetTextHistoriesByRepName(ctx, id, repName)
	}

	if err != nil {
		err = fmt.Errorf("error at get text histories by text id user id = %s device = %s target id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get text histories by text id user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetTextHistoriesByTextIDError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_TEXTS_BY_TARGET_ID_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	return texts, nil, nil
}
