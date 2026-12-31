package gkill_server_api

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
)

// 「ローカルアクセスのみ許可」の値を、短いあいだ覚えて使い回す（ADR-0726）。
//
// 以前は、画像1枚・API 1本ごとに server_config.db から設定を読んでいた。覚え方は認証（auth_session_cache.go）と同じで、
// 次の3つを全部満たすときだけ覚えた値を使う。1つでも外れたら DB から読み直す。
//  1. このプロセスの書き込みの世代が覚えたときと同じ（dao/server_config_write_generation.go）
//  2. server_config.db があり、更新時刻とサイズが覚えたときと同じ（同じホームを使う別の gkill_server の
//     設定画面での保存や、バックアップからの復元を見分ける）
//  3. 覚えてから localOnlyAccessCacheMaxAge 以内（更新時刻の粒度が粗いファイルシステムへの備え）
//
// 起動してから1回だけ読む形（sync.Once）にはしない。別のプロセスが「ローカルのみ」に変えても、
// 起動し直すまで外からの要求を通し続ける。
//
// 覚えるのは真偽値だけ。設定には通知用の秘密鍵も入っているので、設定全体は持たない。
// 読めなかったときは何も覚えず、要求を断る（filterLocalOnly）。

// localOnlyAccessCacheMaxAge は覚えた値を使ってよい最長の時間。
const localOnlyAccessCacheMaxAge = 30 * time.Second

// localOnlyAccessCacheValidity は覚えた値を使ってよいかを決める値の組。
type localOnlyAccessCacheValidity struct {
	generation uint64
	stamp      authDBStamp
}

// localOnlyAccessCache はゼロ値で使える（GkillServerAPI{} のリテラルで作ったテストでも動く）。
type localOnlyAccessCache struct {
	mu                sync.Mutex
	isRemembered      bool
	isLocalOnlyAccess bool
	validity          localOnlyAccessCacheValidity
	cachedAt          time.Time
	// now はテストが時刻を差し替えるためのもの。nil なら time.Now
	now func() time.Time
}

func (c *localOnlyAccessCache) currentTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *localOnlyAccessCache) get(validity localOnlyAccessCacheValidity) (isLocalOnlyAccess bool, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.isRemembered || c.validity != validity {
		return false, false
	}
	now := c.currentTime()
	if now.Before(c.cachedAt) || now.Sub(c.cachedAt) >= localOnlyAccessCacheMaxAge {
		return false, false
	}
	return c.isLocalOnlyAccess, true
}

func (c *localOnlyAccessCache) put(isLocalOnlyAccess bool, validity localOnlyAccessCacheValidity) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isRemembered = true
	c.isLocalOnlyAccess = isLocalOnlyAccess
	c.validity = validity
	c.cachedAt = c.currentTime()
}

// lookupIsLocalOnlyAccess は、この端末の「ローカルアクセスのみ許可」の値を返す。覚えた値を使えるときは DB を読まない。
func (g *GkillServerAPI) lookupIsLocalOnlyAccess(ctx context.Context, device string) (bool, error) {
	serverConfigDAO := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO

	// 世代とファイルの状態は、DB を読む「前」に取る。読んだ後に取ると、そのあいだに書かれた変更を
	// 「覚えた値に含まれている」と取り違える
	source, cacheable := serverConfigDAO.(dao.ServerConfigDBChangeSource)
	var validity localOnlyAccessCacheValidity
	if cacheable {
		validity = localOnlyAccessCacheValidity{
			generation: source.ServerConfigWriteGeneration(),
			stamp:      statAuthDB(source.ServerConfigDBFileName()),
		}
		// ファイルの状態が分からないときは、別のプロセスの変更を見分けられないので覚えない
		cacheable = validity.stamp.exists
	}
	if cacheable {
		if isLocalOnlyAccess, ok := g.localOnlyAccess.get(validity); ok {
			return isLocalOnlyAccess, nil
		}
	}

	serverConfig, err := serverConfigDAO.GetServerConfig(ctx, device)
	if err != nil {
		return false, fmt.Errorf("error at get serverConfig device = %s: %w", device, err)
	}
	if serverConfig == nil {
		return false, fmt.Errorf("error at server config is nil device = %s", device)
	}
	if cacheable {
		g.localOnlyAccess.put(serverConfig.IsLocalOnlyAccess, validity)
	}
	return serverConfig.IsLocalOnlyAccess, nil
}
