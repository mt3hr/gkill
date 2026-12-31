package dao

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
)

// noopServerConfigDAO は何もせずに返すスタブ。
type noopServerConfigDAO struct{}

func (noopServerConfigDAO) GetAllServerConfigs(context.Context) ([]*server_config.ServerConfig, error) {
	return nil, nil
}
func (noopServerConfigDAO) GetServerConfig(context.Context, string) (*server_config.ServerConfig, error) {
	return nil, nil
}
func (noopServerConfigDAO) AddServerConfig(context.Context, *server_config.ServerConfig) (bool, error) {
	return true, nil
}
func (noopServerConfigDAO) UpdateServerConfig(context.Context, *server_config.ServerConfig) (bool, error) {
	return true, nil
}
func (noopServerConfigDAO) UpdateServerConfigs(context.Context, []*server_config.ServerConfig) (bool, error) {
	return true, nil
}
func (noopServerConfigDAO) DeleteServerConfig(context.Context, string) (bool, error) {
	return true, nil
}
func (noopServerConfigDAO) DeleteWriteServerConfigs(context.Context, []*server_config.ServerConfig) (bool, error) {
	return true, nil
}
func (noopServerConfigDAO) Close(context.Context) error { return nil }

// ServerConfigDAO の書き込みのメソッドは、どれも世代を進めること。
//
// 包みは埋め込みで残りのメソッドを通すので、書き込みのメソッドが増えたときに包み忘れてもコンパイルは通る。
// 忘れると、変更を見分ける手段がファイルの更新時刻とサイズだけになる。それも同じだったときは、
// 「ローカルアクセスのみ許可」を有効にした後も、外からの要求を最長 30 秒通す。
func TestWriteCountingServerConfigDAO_EveryWriteAdvancesGeneration(t *testing.T) {
	readOnlyMethods := map[string]bool{"Close": true}

	daoType := reflect.TypeFor[server_config.ServerConfigDAO]()
	writeMethodCount := 0
	for i := range daoType.NumMethod() {
		method := daoType.Method(i)
		isWrite := !strings.HasPrefix(method.Name, "Get") && !readOnlyMethods[method.Name]

		dao := newWriteCountingServerConfigDAO(noopServerConfigDAO{}, "server_config.db")
		args := []reflect.Value{reflect.ValueOf(context.Background())}
		for argIndex := 1; argIndex < method.Type.NumIn(); argIndex++ {
			args = append(args, reflect.Zero(method.Type.In(argIndex)))
		}
		reflect.ValueOf(dao).MethodByName(method.Name).Call(args)

		want := uint64(0)
		if isWrite {
			want = 1
			writeMethodCount++
		}
		if got := dao.ServerConfigWriteGeneration(); got != want {
			t.Errorf("%s を呼んだあとの世代 = %d, want %d", method.Name, got, want)
		}
	}
	if writeMethodCount == 0 {
		t.Fatal("書き込みのメソッドを1つも確かめていない")
	}
}
