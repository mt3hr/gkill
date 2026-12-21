package dao

import (
	"context"
	"sync/atomic"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
)

// AuthDBChangeSource は、ログインセッションとアカウントの DB が変わったかを見分けるための情報を返す。
//
// 認証（api/gkill_server_api/auth_session_cache.go）は、セッション ID からセッションとアカウントを引いた結果を
// 短いあいだ覚えて使い回す。覚えた結果を使ってよいかは次の2つで決める。
//   - このプロセスの書き込みの世代（AuthWriteGeneration）が覚えたときと同じ
//   - DB ファイル（AuthDBFileName）の更新時刻とサイズが覚えたときと同じ。CLI（パスワードの再設定・setup）や
//     stdio の MCP は別のプロセスから同じファイルへ書くので、世代だけでは見分けられない
//
// ConfigDAOs の LoginSessionDAO と AccountDAO は、NewGkillDAOManager がこの包みで作る。
// 包んでいない DAO（テストの差し替えなど）では、認証は覚えた結果を使わない。
type AuthDBChangeSource interface {
	AuthWriteGeneration() uint64
	AuthDBFileName() string
}

// newAuthWriteGeneration はセッションとアカウントの書き込みで共有する世代を作る。
// どちらへの書き込みでも、覚えた結果を全部使えなくする（どちらの変更も認証の結果を変えうる）。
func newAuthWriteGeneration() *atomic.Uint64 {
	return &atomic.Uint64{}
}

// authWriteCountingLoginSessionDAO は書き込みのたびに世代を進める LoginSessionDAO の包み。
//
// 世代は書き込みが返ったあとで進める（成功・失敗にかかわらず）。書き込みの前に進めると、
// 書き込みが終わる前にその世代で読み直して覚え、消したはずのセッションを使い続ける。
type authWriteCountingLoginSessionDAO struct {
	account_state.LoginSessionDAO
	generation *atomic.Uint64
	filename   string
}

func newAuthWriteCountingLoginSessionDAO(dao account_state.LoginSessionDAO, generation *atomic.Uint64, filename string) *authWriteCountingLoginSessionDAO {
	return &authWriteCountingLoginSessionDAO{LoginSessionDAO: dao, generation: generation, filename: filename}
}

func (d *authWriteCountingLoginSessionDAO) AuthWriteGeneration() uint64 { return d.generation.Load() }
func (d *authWriteCountingLoginSessionDAO) AuthDBFileName() string      { return d.filename }

func (d *authWriteCountingLoginSessionDAO) AddLoginSession(ctx context.Context, loginSession *account_state.LoginSession) (bool, error) {
	defer d.generation.Add(1)
	return d.LoginSessionDAO.AddLoginSession(ctx, loginSession)
}

func (d *authWriteCountingLoginSessionDAO) UpdateLoginSession(ctx context.Context, loginSession *account_state.LoginSession) (bool, error) {
	defer d.generation.Add(1)
	return d.LoginSessionDAO.UpdateLoginSession(ctx, loginSession)
}

func (d *authWriteCountingLoginSessionDAO) DeleteLoginSession(ctx context.Context, sessionID string) (bool, error) {
	defer d.generation.Add(1)
	return d.LoginSessionDAO.DeleteLoginSession(ctx, sessionID)
}

func (d *authWriteCountingLoginSessionDAO) DeleteLoginSessionsByUserID(ctx context.Context, userID string) (bool, error) {
	defer d.generation.Add(1)
	return d.LoginSessionDAO.DeleteLoginSessionsByUserID(ctx, userID)
}

// authWriteCountingAccountDAO は書き込みのたびに世代を進める AccountDAO の包み。
type authWriteCountingAccountDAO struct {
	account.AccountDAO
	generation *atomic.Uint64
	filename   string
}

func newAuthWriteCountingAccountDAO(dao account.AccountDAO, generation *atomic.Uint64, filename string) *authWriteCountingAccountDAO {
	return &authWriteCountingAccountDAO{AccountDAO: dao, generation: generation, filename: filename}
}

func (d *authWriteCountingAccountDAO) AuthWriteGeneration() uint64 { return d.generation.Load() }
func (d *authWriteCountingAccountDAO) AuthDBFileName() string      { return d.filename }

func (d *authWriteCountingAccountDAO) AddAccount(ctx context.Context, a *account.Account) (bool, error) {
	defer d.generation.Add(1)
	return d.AccountDAO.AddAccount(ctx, a)
}

func (d *authWriteCountingAccountDAO) UpdateAccount(ctx context.Context, a *account.Account) (bool, error) {
	defer d.generation.Add(1)
	return d.AccountDAO.UpdateAccount(ctx, a)
}

func (d *authWriteCountingAccountDAO) DeleteAccount(ctx context.Context, userID string) (bool, error) {
	defer d.generation.Add(1)
	return d.AccountDAO.DeleteAccount(ctx, userID)
}
