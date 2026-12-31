package dao

import (
	"context"
	"sync/atomic"

	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
)

// ServerConfigDBChangeSource は、サーバ設定の DB が変わったかを見分けるための情報を返す。
//
// 「ローカルアクセスのみ許可」の判定（api/gkill_server_api/local_only_access_cache.go）は、設定の値を短いあいだ
// 覚えて使い回す。覚えた値を使ってよいかの決め方は、認証（AuthDBChangeSource）と同じ。
//   - このプロセスの書き込みの世代（ServerConfigWriteGeneration）が覚えたときと同じ
//   - DB ファイル（ServerConfigDBFileName）の更新時刻とサイズが覚えたときと同じ。同じホームを使う別の gkill_server の
//     設定画面での保存や、バックアップからの復元は、世代だけでは見分けられない
//
// ConfigDAOs の ServerConfigDAO は、NewGkillDAOManager がこの包みで作る。
// 包んでいない DAO（テストの差し替えなど）では、判定は覚えた値を使わない。
type ServerConfigDBChangeSource interface {
	ServerConfigWriteGeneration() uint64
	ServerConfigDBFileName() string
}

// writeCountingServerConfigDAO は書き込みのたびに世代を進める ServerConfigDAO の包み。
//
// 世代は書き込みが返ったあとで進める（成功・失敗にかかわらず）。書き込みの前に進めると、
// 書き込みが終わる前にその世代で読み直して覚え、変える前の値を使い続ける。
type writeCountingServerConfigDAO struct {
	server_config.ServerConfigDAO
	generation atomic.Uint64
	filename   string
}

func newWriteCountingServerConfigDAO(dao server_config.ServerConfigDAO, filename string) *writeCountingServerConfigDAO {
	return &writeCountingServerConfigDAO{ServerConfigDAO: dao, filename: filename}
}

func (d *writeCountingServerConfigDAO) ServerConfigWriteGeneration() uint64 {
	return d.generation.Load()
}
func (d *writeCountingServerConfigDAO) ServerConfigDBFileName() string { return d.filename }

func (d *writeCountingServerConfigDAO) AddServerConfig(ctx context.Context, serverConfig *server_config.ServerConfig) (bool, error) {
	defer d.generation.Add(1)
	return d.ServerConfigDAO.AddServerConfig(ctx, serverConfig)
}

func (d *writeCountingServerConfigDAO) UpdateServerConfig(ctx context.Context, serverConfig *server_config.ServerConfig) (bool, error) {
	defer d.generation.Add(1)
	return d.ServerConfigDAO.UpdateServerConfig(ctx, serverConfig)
}

func (d *writeCountingServerConfigDAO) UpdateServerConfigs(ctx context.Context, serverConfigs []*server_config.ServerConfig) (bool, error) {
	defer d.generation.Add(1)
	return d.ServerConfigDAO.UpdateServerConfigs(ctx, serverConfigs)
}

func (d *writeCountingServerConfigDAO) DeleteServerConfig(ctx context.Context, device string) (bool, error) {
	defer d.generation.Add(1)
	return d.ServerConfigDAO.DeleteServerConfig(ctx, device)
}

func (d *writeCountingServerConfigDAO) DeleteWriteServerConfigs(ctx context.Context, serverConfigs []*server_config.ServerConfig) (bool, error) {
	defer d.generation.Add(1)
	return d.ServerConfigDAO.DeleteWriteServerConfigs(ctx, serverConfigs)
}
