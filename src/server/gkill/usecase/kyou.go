package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// GetKyouHistories はKyou履歴を取得するユースケース
func (uc *UsecaseContext) GetKyouHistories(ctx context.Context, repositories *reps.GkillRepositories, userID, device, localeName string, id string, updateTime *time.Time, repName *string) ([]reps.Kyou, []*message.GkillError, error) {
	var gkillErrors []*message.GkillError

	// UpdateTimeが指定されていれば一致するものを、そうでなければIDが一致する履歴全部を取得する
	kyouHistories := []reps.Kyou{}
	var err error
	if updateTime != nil {
		var kyou *reps.Kyou
		kyou, err = repositories.GetKyou(ctx, id, updateTime)
		if err == nil && kyou != nil {
			kyouHistories = []reps.Kyou{*kyou}
		}
	} else {
		kyouHistories, err = repositories.GetKyouHistoriesByRepName(ctx, id, repName)
	}

	if err != nil {
		err = fmt.Errorf("error at get kyou user id = %s device = %s id = %s: %w", userID, device, id, err)
		slog.Log(ctx, gkill_log.Debug, "error at get kyou user id", "error", fmt.Sprintf("%q", err))
		gkillErrors = append(gkillErrors, &message.GkillError{
			ErrorCode:    message.GetKyouError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_KYOU_MESSAGE"}),
			Cause:        err,
		})
		return nil, gkillErrors, nil
	}

	if kyouHistories == nil {
		kyouHistories = []reps.Kyou{}
	}
	return kyouHistories, nil, nil
}

// GetKyous はKyou一覧を取得するユースケース。
// 第2戻り値は致命的ではない警告メッセージ(プラグイン検索の失敗など)で、
// 検索自体は成功として結果と一緒に返す。
func (uc *UsecaseContext) GetKyous(ctx context.Context, userID, device, localeName string, query *find.FindQuery) ([]reps.Kyou, []*message.GkillMessage, []*message.GkillError, error) {
	if err := query.ValidateResultOptions(); err != nil {
		return nil, nil, []*message.GkillError{{
			ErrorCode:    message.InvalidKyouResultOptionsError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "INVALID_KYOU_RESULT_OPTIONS_MESSAGE"}) + " (" + err.Error() + ")",
			Cause:        err,
		}}, nil
	}
	query.OnlyLatestData = true

	// プラグイン検索の失敗は警告として回収する。
	// エラー(errors)に載せるとハンドラ・クライアントが検索全体を失敗扱いにして
	// 結果を破棄するため、メッセージ(messages)として返す
	ctx = reps.WithFindWarnings(ctx)

	kyous, gkillErrors, err := uc.FindFilter.FindKyous(ctx, userID, device, uc.DAOManager, query)
	if len(gkillErrors) != 0 || err != nil {
		if err != nil {
			err = fmt.Errorf("error at find kyous: %w", err)
			slog.Log(ctx, gkill_log.Debug, "error at find kyous", "error", fmt.Sprintf("%q", err))
			// 検索が失敗したのにGkillErrorが1つも無いことがある(repのSQLエラーなど)。
			// そのまま返すと errors:null + 0件 になり、呼び出し側からは
			// 「成功・該当0件」と区別が付かない。理由はEnsureNotEmptyのコメント。
			gkillErrors = message.EnsureNotEmpty(gkillErrors, message.FindKyousError,
				api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_KYOUS_MESSAGE"}), err)
		}
		return nil, nil, gkillErrors, nil
	}

	var warningMessages []*message.GkillMessage
	for _, pluginName := range reps.PluginFindWarnings(ctx) {
		warningMessages = append(warningMessages, &message.GkillMessage{
			MessageCode: message.FindKyousPluginWarningMessage,
			Level:       message.MessageLevelWarning,
			Message:     api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_FIND_PLUGIN_MESSAGE"}) + " (" + pluginName + ")",
		})
	}

	// 読み込めなかったrepも同じく警告として返す。
	// rep名を載せるのは、利用者が「一覧からどれが消えたか」を知り、
	// 保存済みの検索条件に残った名前を直せるようにするため。
	// GkillMessageにはGkillErrorのような伏せ処理が無いので、
	// パスが混ざっても出さないよう RedactEnvironmentSpecific を通す。
	//
	// 故障したディスクにrepが何十本も載っていると警告もその数だけ出るので、
	// 先頭を並べて残りは件数だけにする。
	repLoadWarnings := reps.RepLoadWarnings(ctx)
	const maxNamedRepLoadWarnings = 8
	for i, repName := range repLoadWarnings {
		if i >= maxNamedRepLoadWarnings {
			warningMessages = append(warningMessages, &message.GkillMessage{
				MessageCode: message.FindKyousRepLoadWarningMessage,
				Level:       message.MessageLevelWarning,
				Message: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOAD_REP_MESSAGE"}) +
					" (+" + strconv.Itoa(len(repLoadWarnings)-maxNamedRepLoadWarnings) + ")",
			})
			break
		}
		warningMessages = append(warningMessages, &message.GkillMessage{
			MessageCode: message.FindKyousRepLoadWarningMessage,
			Level:       message.MessageLevelWarning,
			Message:     api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOAD_REP_MESSAGE"}) + " (" + message.RedactEnvironmentSpecific(repName) + ")",
		})
	}

	if result := semantic_search.ReportOf(ctx); result != nil && result.Status == semantic_search.StatusModelUnavailable {
		warningMessages = append(warningMessages, &message.GkillMessage{
			MessageCode: message.FindKyousSemanticUnavailableWarningMessage,
			Level:       message.MessageLevelWarning,
			Message:     api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "SEMANTIC_SEARCH_UNAVAILABLE_MESSAGE"}),
		})
	}

	if result := semantic_search.ReportOf(ctx); result != nil && result.Status == semantic_search.StatusDisabled {
		warningMessages = append(warningMessages, &message.GkillMessage{
			MessageCode: message.FindKyousSemanticDisabledWarningMessage,
			Level:       message.MessageLevelWarning,
			Message:     api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "SEMANTIC_SEARCH_DISABLED_MESSAGE"}),
		})
	}

	if result := semantic_search.ReportOf(ctx); result != nil {
		if warning := similarKyouWarning(result, localeName); warning != nil {
			warningMessages = append(warningMessages, warning)
		}
	}

	return kyous, warningMessages, nil, nil
}

// similarKyouWarning は、似た記録を探す元の記録が使えず、探せなかったことの警告を返す。探せたときは nil。
// 0件だけを返すと「似た記録が無い」と区別が付かない。
func similarKyouWarning(result *semantic_search.Result, localeName string) *message.GkillMessage {
	code, id := "", ""
	switch result.Status {
	case semantic_search.StatusSimilarKyouNotFound:
		if *result.Options.SimilarKyouID == "" {
			return nil // 「類似」を選んで、まだ何も書いていない
		}
		code, id = message.FindKyousSimilarKyouNotFoundWarningMessage, "FIND_KYOUS_SIMILAR_KYOU_NOT_FOUND_MESSAGE"
	case semantic_search.StatusSimilarKyouNotIndexed:
		code, id = message.FindKyousSimilarKyouNotIndexedWarningMessage, "FIND_KYOUS_SIMILAR_KYOU_NOT_INDEXED_MESSAGE"
	case semantic_search.StatusSimilarKyouNotSearchable:
		code, id = message.FindKyousSimilarKyouNotSearchableWarningMessage, "FIND_KYOUS_SIMILAR_KYOU_NOT_SEARCHABLE_MESSAGE"
	default:
		return nil
	}
	return &message.GkillMessage{
		MessageCode: code,
		Level:       message.MessageLevelWarning,
		Message:     api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: id}),
	}
}
