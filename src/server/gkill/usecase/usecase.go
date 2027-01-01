// Package usecase はHTTP非依存のビジネスロジック(ユースケース層)。ハンドラから再利用できるよう分離されている。
package usecase

import (
	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
)

// UsecaseContext はユースケース層の依存関係をまとめる構造体
type UsecaseContext struct {
	DAOManager *dao.GkillDAOManager
	FindFilter *api.FindFilter

	// kyouSearchQueue は、GetKyous に同時に届いた重い検索を、届いた順に1本ずつ実行するための待ち行列
	kyouSearchQueue kyouSearchQueue
}

// NewUsecaseContext は新しいUsecaseContextを作成する
func NewUsecaseContext(daoManager *dao.GkillDAOManager, findFilter *api.FindFilter) *UsecaseContext {
	return &UsecaseContext{
		DAOManager: daoManager,
		FindFilter: findFilter,
	}
}
