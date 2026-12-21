package common

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// warnWriteRepositoriesOutsideHome は、記録の書き込み先がホームの外にあれば起動時に知らせる。
//
// バックアップを別の場所へ復元して試すとき、設定が元のホームを絶対パスで指したままだと、
// 試しに書いた記録が元のデータへ入る。利用者がわざと外を選んでいることもあるので、起動は止めない（ADR-0233）。
func warnWriteRepositoriesOutsideHome(ctx context.Context, out io.Writer) {
	device, err := gkillServerAPI.GetDevice()
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at get device for check write repositories", "error", fmt.Sprintf("%q", err))
		return
	}
	repositories, err := gkillServerAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.GetAllRepositories(ctx)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at get repositories for check write repositories", "error", fmt.Sprintf("%q", err))
		return
	}
	outside := writeRepositoryFilesOutsideHome(repositories, device, gkill_options.GkillHomeDir)
	if len(outside) == 0 {
		return
	}
	slog.Log(ctx, gkill_log.Warn, "write repositories are outside of gkill home", "count", len(outside))
	fmt.Fprintln(out, cli_lang.Text(
		"注意: 記録の書き込み先が、このホームの外にあります。バックアップを復元して試しているときは、元のデータに書き込みます。",
		"Note: some records are written outside this home. If you are trying out a restored backup, this writes to the original data."))
	for _, file := range outside {
		fmt.Fprintf(out, "  %s\n", file)
	}
}

// writeRepositoryFilesOutsideHome は、device の書き込み先のうち homeDir の外にあるものを、重複なしで名前順に返す。
func writeRepositoryFilesOutsideHome(repositories []*user_config.Repository, device string, homeDir string) []string {
	files := []string{}
	for _, repository := range repositories {
		if repository.Device != device || !repository.IsEnable || !repository.UseToWrite {
			continue
		}
		if !gkill_options.IsUnderHome(homeDir, repository.File) {
			files = append(files, repository.File)
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}
