package gkill_server_api

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
)

// 認証のたびに引いていた「セッション ID → セッション → アカウント」の結果を、短いあいだ覚えて使い回す。
//
// 以前は API の要求のたびに account_state.db と account.db へ SQL を1回ずつ実行していた。
// 覚えた結果は、次の4つを全部満たすときだけ使う。1つでも外れたら DB から引き直す。
//  1. このプロセスの書き込みの世代が覚えたときと同じ（ログアウト・パスワードの再設定による全セッションの削除・
//     アカウントの無効化は、この世代で次の要求から効く。dao/auth_write_generation.go）
//  2. account_state.db と account.db の更新時刻とサイズが覚えたときと同じ（CLI や stdio の MCP は別のプロセスから書く）
//  3. 覚えてから authSessionCacheMaxAge 以内（更新時刻の粒度が粗いファイルシステムへの備え）
//  4. セッションの期限・アプリ名・アカウントの有効/無効の判定は、覚えた値で毎回行う（判定そのものは省かない）
//
// 覚えるのは「セッションもアカウントも見つかった」結果だけ。見つからなかった結果は覚えない
// （直後に別のプロセスが作ったセッションを拒み続けないため）。

// authSessionCacheMaxAge は覚えた結果を使ってよい最長の時間。
const authSessionCacheMaxAge = 30 * time.Second

// authSessionCacheMaxEntries を超えたら全部捨てて覚え直す（ログインのたびに増えるのを抑える）。
const authSessionCacheMaxEntries = 1024

// authDBStamp は DB ファイルの更新時刻とサイズ。
type authDBStamp struct {
	modTime time.Time
	size    int64
	exists  bool
}

func statAuthDB(filename string) authDBStamp {
	info, err := os.Stat(filename)
	if err != nil {
		return authDBStamp{}
	}
	return authDBStamp{modTime: info.ModTime(), size: info.Size(), exists: true}
}

// authCacheValidity は覚えた結果を使ってよいかを決める値の組。
type authCacheValidity struct {
	generation   uint64
	sessionStamp authDBStamp
	accountStamp authDBStamp
}

type authSessionCacheEntry struct {
	session  account_state.LoginSession
	account  account.Account
	validity authCacheValidity
	cachedAt time.Time
}

type authSessionCache struct {
	mu      sync.Mutex
	entries map[string]authSessionCacheEntry
	now     func() time.Time
}

func newAuthSessionCache() *authSessionCache {
	return &authSessionCache{entries: map[string]authSessionCacheEntry{}, now: time.Now}
}

// authCacheSources は LoginSessionDAO と AccountDAO が両方とも包まれているときだけ ok=true を返す。
func authCacheSources(sessionDAO account_state.LoginSessionDAO, accountDAO account.AccountDAO) (dao.AuthDBChangeSource, dao.AuthDBChangeSource, bool) {
	sessionSource, ok := sessionDAO.(dao.AuthDBChangeSource)
	if !ok {
		return nil, nil, false
	}
	accountSource, ok := accountDAO.(dao.AuthDBChangeSource)
	if !ok {
		return nil, nil, false
	}
	return sessionSource, accountSource, true
}

// currentValidity は今の世代とファイルの状態を読む。DB から引く「前」に呼ぶこと。
// 引いた後に読むと、そのあいだに書かれた変更を「覚えた結果に含まれている」と取り違える。
func currentAuthCacheValidity(sessionSource dao.AuthDBChangeSource, accountSource dao.AuthDBChangeSource) authCacheValidity {
	return authCacheValidity{
		// 2つの DAO は同じ世代を共有している（dao.newAuthWriteGeneration）
		generation:   sessionSource.AuthWriteGeneration(),
		sessionStamp: statAuthDB(sessionSource.AuthDBFileName()),
		accountStamp: statAuthDB(accountSource.AuthDBFileName()),
	}
}

func (c *authSessionCache) get(sessionID string, validity authCacheValidity) (*account_state.LoginSession, *account.Account, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[sessionID]
	if !ok {
		return nil, nil, false
	}
	if entry.validity != validity || c.now().Sub(entry.cachedAt) >= authSessionCacheMaxAge || c.now().Before(entry.cachedAt) {
		delete(c.entries, sessionID)
		return nil, nil, false
	}
	// 呼び出し側が書き換えても覚えた値が変わらないよう、毎回コピーを返す
	session := entry.session
	acc := entry.account
	return &session, &acc, true
}

func (c *authSessionCache) put(sessionID string, session *account_state.LoginSession, acc *account.Account, validity authCacheValidity) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= authSessionCacheMaxEntries {
		clear(c.entries)
	}
	c.entries[sessionID] = authSessionCacheEntry{session: *session, account: *acc, validity: validity, cachedAt: c.now()}
}

// authCache は覚えた結果の置き場を返す。GkillServerAPI{} のリテラルで作ったとき（テスト）にも使えるよう、初回に作る。
func (g *GkillServerAPI) authCache() *authSessionCache {
	g.authSessionCacheOnce.Do(func() { g.authSessionCacheRef = newAuthSessionCache() })
	return g.authSessionCacheRef
}

// lookupSessionAndAccount はセッション ID からセッションとアカウントを引く。覚えた結果を使えるときは DB を引かない。
// 返り値と err の意味は、DAO の GetLoginSession → GetAccount を順に呼んだときと同じ。
// sessionErr が非 nil か session が nil なら、account は引いていない。
func (g *GkillServerAPI) lookupSessionAndAccount(ctx context.Context, sessionID string) (session *account_state.LoginSession, sessionErr error, acc *account.Account, accountErr error) {
	sessionDAO := g.GkillDAOManager.ConfigDAOs.LoginSessionDAO
	accountDAO := g.GkillDAOManager.ConfigDAOs.AccountDAO

	sessionSource, accountSource, cacheable := authCacheSources(sessionDAO, accountDAO)
	var validity authCacheValidity
	if cacheable {
		validity = currentAuthCacheValidity(sessionSource, accountSource)
		if cachedSession, cachedAccount, ok := g.authCache().get(sessionID, validity); ok {
			return cachedSession, nil, cachedAccount, nil
		}
	}

	session, sessionErr = sessionDAO.GetLoginSession(ctx, sessionID)
	if session == nil || sessionErr != nil {
		return session, sessionErr, nil, nil
	}
	acc, accountErr = accountDAO.GetAccount(ctx, session.UserID)
	if cacheable && accountErr == nil && acc != nil {
		g.authCache().put(sessionID, session, acc, validity)
	}
	return session, nil, acc, accountErr
}
