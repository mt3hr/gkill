package gkill_server_api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// errInvalidSemanticRequest は、要求の値が使えないことを表す。
var errInvalidSemanticRequest = errors.New("invalid semantic request")

// errRelatedTargetNotFound は、関連する記録を探す元の記録が無いことを表す。
var errRelatedTargetNotFound = errors.New("target record is not found")

// semanticResponse は、応答の messages と errors と、その文言。
type semanticResponse struct {
	messages *message.GkillMessages
	errors   *message.GkillErrors
	// successID と failureID は i18n のキー
	successID string
	failureID string
}

// serveSemantic は、意味検索の API に共通の流れ（読む → 処理 → 応答を書く）。
// request と response は JSON を読み書きする構造体のポインタ、localeName は読んだ後の言語。
func serveSemantic(w http.ResponseWriter, r *http.Request, request any, response any, localeName *string, common semanticResponse, do func(auth *AuthContext) error) {
	w.Header().Set("Content-Type", "application/json")
	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	addErrorMessage := func(errorCode string, err error, messageID string) {
		slog.Log(r.Context(), gkill_log.Debug, "error at semantic api", "path", fmt.Sprintf("%q", r.URL.Path), "error", fmt.Sprintf("%q", err))
		*common.errors = append(*common.errors, &message.GkillError{
			ErrorCode:    errorCode,
			ErrorMessage: api.GetLocalizer(*localeName).MustLocalizeMessage(&i18n.Message{ID: messageID}),
			Cause:        err,
		})
	}
	addError := func(errorCode string, err error) { addErrorMessage(errorCode, err, common.failureID) }
	defer func() {
		writeErrorStatus(r.Context(), w, *common.errors)
		if err := json.NewEncoder(w).Encode(response); err != nil {
			addError(message.InvalidSemanticResponseDataError, err)
		}
	}()
	if err := json.NewDecoder(r.Body).Decode(request); err != nil {
		addError(message.InvalidSemanticRequestDataError, err)
		return
	}
	err := do(AuthFromContext(r.Context()))
	switch {
	case err == nil:
		*common.messages = append(*common.messages, &message.GkillMessage{
			MessageCode: message.SemanticOperationSuccessMessage,
			Message:     api.GetLocalizer(*localeName).MustLocalizeMessage(&i18n.Message{ID: common.successID}),
		})
	case errors.Is(err, semantic_search.ErrDisabled):
		addError(message.SemanticSearchDisabledError, err)
	case errors.Is(err, semantic_search.ErrModelVersionMismatch):
		addError(message.SemanticModelMismatchError, err)
	case errors.Is(err, semantic_search.ErrRunAlreadyActive):
		addErrorMessage(message.SemanticCacheAlreadyRunningError, err, "SEMANTIC_CACHE_ALREADY_RUNNING_MESSAGE")
	case errors.Is(err, semantic_search.ErrScreenRunBusy):
		addErrorMessage(message.SemanticCacheBusyError, err, "SEMANTIC_CACHE_BUSY_MESSAGE")
	case errors.Is(err, errRelatedTargetNotFound):
		addError(message.RelatedKyouTargetNotFoundError, err)
	case errors.Is(err, errInvalidSemanticRequest), errors.Is(err, semantic_search.ErrInvalidFile), errors.Is(err, semantic_search.ErrInvalidVector):
		addError(message.InvalidSemanticRequestDataError, err)
	default:
		addError(message.SemanticOperationError, err)
	}
}

// findKyousForSemantic は query に合う記録を返す。query が nil なら全部の記録。0件でも nil は返さない。
func (g *GkillServerAPI) findKyousForSemantic(ctx context.Context, auth *AuthContext, query *find.FindQuery) ([]reps.Kyou, error) {
	copied := find.FindQuery{}
	if query != nil {
		copied = *query
	}
	copied.OnlyLatestData = true
	copied.UpdateCache = false
	copied.SortType = ""
	if err := copied.ValidateResultOptions(); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidSemanticRequest, err)
	}
	found, gkillErrors, err := g.FindFilter.FindKyous(ctx, auth.UserID, auth.Device, g.GkillDAOManager, &copied)
	if err != nil {
		return nil, fmt.Errorf("error at find kyous for semantic search: %w", err)
	}
	if len(gkillErrors) != 0 {
		return nil, fmt.Errorf("error at find kyous for semantic search: %s", gkillErrors[0].ErrorMessage)
	}
	return append([]reps.Kyou{}, found...), nil
}

func eachKyou(kyous []reps.Kyou) func(yield func(*reps.Kyou) bool) {
	return func(yield func(*reps.Kyou) bool) {
		for i := range kyous {
			if !yield(&kyous[i]) {
				return
			}
		}
	}
}

// clampCount は、指定が無ければ defaultValue、あれば 0 から maxValue までに収めた値を返す。
func clampCount(value *int, defaultValue int, maxValue int) int {
	if value == nil {
		return defaultValue
	}
	return min(max(*value, 0), maxValue)
}
