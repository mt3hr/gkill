package gkill_server_api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// unusedCacheFirstDelay は、起動してから最初の整理までの時間です。起動直後の読み込みと重ならないようにします。
	unusedCacheFirstDelay = 10 * time.Minute
	unusedCacheInterval   = 24 * time.Hour
)

// runUnusedCacheSchedule は、使われなくなったキャッシュの整理を、ctx が終わるまで1日に1回行います。
//
// リクエストの処理からは呼びません（検索や閲覧のたびにフォルダを読むことになるため）。
// 理由: documents/adr/0232-remove-unused-caches-after-30-days.md
func (g *GkillServerAPI) runUnusedCacheSchedule(ctx context.Context, firstDelay time.Duration, interval time.Duration) {
	timer := time.NewTimer(firstDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		g.removeUnusedCachesOfAllUsers(ctx, time.Now())
		timer.Reset(interval)
	}
}

// removeUnusedCachesOfAllUsers は、全利用者のキャッシュを1回整理します。
//
// サムネイル・動画・ZIP は、記録先を読み込み済みの利用者のぶんだけです。
// 整理のために数分かかる読み込みを始めることはありません。1人の失敗で残りを止めません。
func (g *GkillServerAPI) removeUnusedCachesOfAllUsers(ctx context.Context, now time.Time) {
	defer func() {
		// 整理の不具合でサーバごと終了させない
		if recovered := recover(); recovered != nil {
			slog.Log(ctx, gkill_log.Error, "panic at remove unused caches", "error", fmt.Sprintf("%q", fmt.Sprint(recovered)))
		}
	}()
	device, err := g.GetDevice()
	if err != nil {
		slog.Log(ctx, gkill_log.Error, "error at get device for remove unused caches", "error", fmt.Sprintf("%q", err))
		return
	}
	accounts, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		slog.Log(ctx, gkill_log.Error, "error at get accounts for remove unused caches", "error", fmt.Sprintf("%q", err))
		return
	}
	for _, account := range accounts {
		_, err := g.GkillDAOManager.RemoveUnusedCaches(ctx, dao.UnusedCacheRequest{
			UserID:  account.UserID,
			Device:  device,
			Kinds:   dao.AllUnusedCacheKinds,
			Options: unused_cache.Options{Now: now, SkipIfCheckedToday: true},
		})
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, unused_cache.ErrLocked) {
			slog.Log(ctx, gkill_log.Info, "removing unused caches is skipped because another process is doing it", "user_id", fmt.Sprintf("%q", account.UserID))
			continue
		}
		if err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at remove unused caches", "user_id", fmt.Sprintf("%q", account.UserID), "error", fmt.Sprintf("%q", err))
		}
	}
}
