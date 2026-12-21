// gkill_server はヘッドレスHTTPサーバ版のエントリポイント。
package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/mt3hr/gkill/src/server/gkill/main/common"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
	"github.com/spf13/cobra"
)

func main() {
	if err := ServerCmd.Execute(); err != nil {
		gkill_log.Fatal("error at execute gkill_server command", err)
	}
}

func init() {
	common.AppName = "gkill_server"
	cobra.MousetrapHelpText = "" // Windowsでマウスから起動しても警告されないようにする
	ServerCmd.PersistentFlags().StringVar(&gkill_options.GkillHomeDir, "gkill_home_dir", gkill_options.GkillHomeDir, "")
	ServerCmd.PersistentFlags().StringVar(&gkill_options.ServerAddress, "address", gkill_options.ServerAddress, "")
	ServerCmd.PersistentFlags().BoolVar(&gkill_options.DisableTLSForce, "disable_tls", gkill_options.DisableTLSForce, "")
	ServerCmd.PersistentFlags().BoolVar(&gkill_options.DisableSemantic, "disable_semantic", gkill_options.DisableSemantic, "do not search by meaning, regardless of the server config")
	ServerCmd.PersistentFlags().IntVar(&gkill_options.SemanticGPULayers, "semantic_gpu_layers", gkill_options.SemanticGPULayers, "number of layers of the image search model to run on the GPU (needs a GPU build of llama-server on PATH; 0 = CPU only)")
	ServerCmd.PersistentFlags().BoolVar(&gkill_options.IsCacheInMemory, "cache_in_memory", gkill_options.IsCacheInMemory, "")
	ServerCmd.PersistentFlags().BoolVar(&gkill_options.CacheRepsLocalStorage, "cache_reps_local", gkill_options.CacheRepsLocalStorage, "")
	ServerCmd.PersistentFlags().IntVar(&gkill_options.GoroutinePool, "goroutine_pool", gkill_options.GoroutinePool, "")
	ServerCmd.PersistentFlags().Int64Var(&gkill_options.CacheClearCountLimit, "cache_clear_count_limit", gkill_options.CacheClearCountLimit, "")
	ServerCmd.PersistentFlags().DurationVar(&gkill_options.CacheUpdateDuration, "cache_update_duration", gkill_options.CacheUpdateDuration, "")
	ServerCmd.PersistentFlags().StringArrayVar(&gkill_options.PreLoadUserNames, "pre_load_users", gkill_options.PreLoadUserNames, "")
	ServerCmd.PersistentFlags().StringVar(&gkill_log.LogLevelFromCmd, "log", gkill_log.LogLevelFromCmd, "log level [none, error, warn, info, access, debug, trace, trace_sql]")
	ServerCmd.PersistentFlags().Int64Var(&gkill_options.LogRotateMaxBytes, "log_rotate_max_bytes", gkill_options.LogRotateMaxBytes, "max bytes per log file. 0 or less disables rotation")
	ServerCmd.PersistentFlags().IntVar(&gkill_options.LogRotateKeep, "log_rotate_keep", gkill_options.LogRotateKeep, "number of rotated log files to keep")
	ServerCmd.AddCommand(common.IDFCmd)
	ServerCmd.AddCommand(common.DVNFCmd)
	ServerCmd.AddCommand(common.VersionCommand)
	ServerCmd.AddCommand(common.GenerateThumbCacheCmd)
	ServerCmd.AddCommand(common.GenerateVideoCacheCmd)
	ServerCmd.AddCommand(common.OptimizeCmd)
	ServerCmd.AddCommand(common.UpdateCacheCmd)
	ServerCmd.AddCommand(common.ClearCacheCmd)
	ServerCmd.AddCommand(common.RemoveUnusedCacheCmd)
	ServerCmd.AddCommand(common.GeneratePluginCacheCmd)
	ServerCmd.AddCommand(common.GenerateSemanticCacheCmd)
	ServerCmd.AddCommand(common.ResetPasswordCmd)
	ServerCmd.AddCommand(common.AddTagCmd)
	ServerCmd.AddCommand(common.MigrateCmd)
	ServerCmd.AddCommand(common.InstallToolsCmd)
	ServerCmd.AddCommand(common.MCPCmd)
	// Windows インストーラーが呼ぶ（ADR-1004）。gkill（デスクトップ版）には登録しない
	ServerCmd.AddCommand(common.SetupCmd)
	ServerCmd.AddCommand(common.PluginCmd)
	ServerCmd.AddCommand(common.AutostartCmd)
	ServerCmd.AddCommand(common.AIClientsCmd)
}

var (
	ServerCmd = &cobra.Command{
		Use: "gkill_server",
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			common.InitGkillOptions()
			threads.Init()
			gkill_log.Init()
			if gkill_options.IsOutputLog {
				gkill_log.SetMinLevel(gkill_log.TraceSQL)
				gkill_log.SetMode(gkill_log.MergedAndSplit)
				gkill_log.SetStdoutMirror(false)
			}
		},
		Run: func(cmd *cobra.Command, _ []string) {
			var err error

			err = common.InitGkillServerAPI()
			if err != nil {
				gkill_log.Fatal("error at init gkill server api", err)
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			// --pre_load_users のプリロードは common.PreLoadRepositories が
			// LaunchGkillServerAPI の中で1回だけ走らせる。
			// ここでも同じことをすると起動のたびに2重に走る
			err = common.LaunchGkillServerAPI(ctx)
			if err != nil {
				gkill_log.Fatal("error at launch gkill server api", err)
			}
		},
	}
)
