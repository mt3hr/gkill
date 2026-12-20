package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md
//
// gkill_server install_tools [all|ffmpeg|semantic|semantic_image] [--list] [--remove] [--ignore_path]
//
// gkill が別プロセスとして起動する外部ツール（ffmpeg / ffprobe）と、意味検索のモデルを $GKILL_HOME/tools へ入れる。
//   - 何度実行してもよい。入っていれば通信せずに成功する（配布スクリプトやインストーラーから毎回呼べるように）
//   - 動いているサーバの再起動は要らない。サーバは使うたびに探す（external_tools.Lookup）
//   - サーバには触らない。動いていてもいなくてもよく、DB もログも開かない
//
// documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md
// documents/adr/0118-semantic-search-runs-in-process.md（モデル）

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/spf13/cobra"
)

var (
	installToolsList       bool
	installToolsRemove     bool
	installToolsIgnorePath bool
)

// InstallToolsCmd は `gkill_server install_tools`。
var InstallToolsCmd = &cobra.Command{
	Use: "install_tools [all|ffmpeg|semantic|semantic_image]",
	// 親の PersistentPreRun は logs/gkill.log を開き、ホームにフォルダーを作る。インストーラーは状態を見るだけのために --list を
	// 呼ぶので、ホームを決めるだけにする（ai_clients.go と同じ形）。
	// ai_clients と違って環境変数 GKILL_HOME は採らない。サーバが採らないので、サーバの見ない場所へ入れてしまう
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		InitGkillOptions()
	},
	Short: "動画のサムネイルと変換に使う ffmpeg / ffprobe と、意味検索のモデルを $GKILL_HOME/tools へ入れる（--list で状態、--remove で消す）",
	Example: `  gkill_server install_tools
  gkill_server install_tools --list
  gkill_server install_tools ffmpeg --ignore_path
  gkill_server install_tools semantic
  gkill_server install_tools semantic_image
  gkill_server install_tools ffmpeg --remove`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := runInstallTools(ctx, os.Stdout, args)
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("install_tools に失敗しました: %v\n", "install_tools failed: %v\n"), err)
		}
		return err
	},
}

func init() {
	InstallToolsCmd.Flags().BoolVar(&installToolsList, "list", false, "show what is installed, one line per item (nothing is changed)")
	InstallToolsCmd.Flags().BoolVar(&installToolsRemove, "remove", false, "remove what install_tools put under $GKILL_HOME/tools (tools found on PATH are left alone)")
	InstallToolsCmd.Flags().BoolVar(&installToolsIgnorePath, "ignore_path", false, "install a copy for gkill even if the tool is already on PATH (for servers that run as another user, such as a service)")
	InstallToolsCmd.MarkFlagsMutuallyExclusive("list", "remove", "ignore_path")
}

func runInstallTools(ctx context.Context, out io.Writer, args []string) error {
	names, err := external_tools.ParsePackageNames(args)
	if err != nil {
		return err
	}
	if installToolsList && len(args) == 0 {
		// 名前を省いた一覧には、all に入らないもの（画像の意味検索）も出す。インストーラーがこの結果を並べる
		names = external_tools.PackageNames
	}
	switch {
	case installToolsList:
		for _, status := range external_tools.Statuses(names) {
			if _, err := fmt.Fprintln(out, status.Line()); err != nil {
				return err
			}
		}
		return nil
	case installToolsRemove:
		return external_tools.Remove(out, names)
	default:
		return external_tools.Install(ctx, out, names, external_tools.InstallOptions{IgnorePath: installToolsIgnorePath})
	}
}
