// gkill はデスクトップアプリ版(go-astilectronウィンドウ)のエントリポイント。
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/asticode/go-astikit"
	"github.com/asticode/go-astilectron"
	"github.com/mt3hr/gkill/src/server/gkill/main/common"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
	"github.com/spf13/cobra"
)

func main() {
	if err := AppCmd.Execute(); err != nil {
		gkill_log.Fatal("error at execute gkill command", err)
	}
}

// exitWithStartupError は、起動の途中で止まるときに理由を利用者へ見せてから終わる。
//
// gkill.exe は -H windowsgui でビルドする、コンソールを持たないウィンドウだけのアプリで、stderr はどこにも出ず、
// gkill_log.Fatal はログファイルにしか書かない。それだけだと「ダブルクリックしても何も起きない」になるので、
// Windows ではメッセージボックスで見せる（ウィンドウを表示しない起動用 exe gkill_launcher と同じ方法）。
func exitWithStartupError(text string, logMessage string, err error) {
	showStartupError(text)
	gkill_log.Fatal(logMessage, err)
}

func init() {
	common.AppName = "gkill"
	cobra.MousetrapHelpText = "" // Windowsでマウスから起動しても警告されないようにする
	AppCmd.PersistentFlags().StringVar(&gkill_options.GkillHomeDir, "gkill_home_dir", gkill_options.GkillHomeDir, "")
	AppCmd.PersistentFlags().StringVar(&gkill_options.ServerAddress, "address", gkill_options.ServerAddress, "")
	AppCmd.PersistentFlags().BoolVar(&gkill_options.DisableTLSForce, "disable_tls", gkill_options.DisableTLSForce, "")
	AppCmd.PersistentFlags().BoolVar(&gkill_options.DisableSemantic, "disable_semantic", gkill_options.DisableSemantic, "do not search by meaning, regardless of the server config")
	AppCmd.PersistentFlags().IntVar(&gkill_options.SemanticGPULayers, "semantic_gpu_layers", gkill_options.SemanticGPULayers, "number of layers of the image search model to run on the GPU (needs a GPU build of llama-server on PATH; 0 = CPU only)")
	AppCmd.PersistentFlags().BoolVar(&gkill_options.IsCacheInMemory, "cache_in_memory", gkill_options.IsCacheInMemory, "")
	AppCmd.PersistentFlags().BoolVar(&gkill_options.CacheRepsLocalStorage, "cache_reps_local", gkill_options.CacheRepsLocalStorage, "")
	AppCmd.PersistentFlags().IntVar(&gkill_options.GoroutinePool, "goroutine_pool", gkill_options.GoroutinePool, "")
	AppCmd.PersistentFlags().Int64Var(&gkill_options.CacheClearCountLimit, "cache_clear_count_limit", gkill_options.CacheClearCountLimit, "")
	AppCmd.PersistentFlags().DurationVar(&gkill_options.CacheUpdateDuration, "cache_update_duration", gkill_options.CacheUpdateDuration, "")
	AppCmd.PersistentFlags().StringArrayVar(&gkill_options.PreLoadUserNames, "pre_load_users", gkill_options.PreLoadUserNames, "")
	AppCmd.PersistentFlags().StringVar(&gkill_log.LogLevelFromCmd, "log", gkill_log.LogLevelFromCmd, "log level [none, error, warn, info, access, debug, trace, trace_sql]")
	AppCmd.PersistentFlags().Int64Var(&gkill_options.LogRotateMaxBytes, "log_rotate_max_bytes", gkill_options.LogRotateMaxBytes, "max bytes per log file. 0 or less disables rotation")
	AppCmd.PersistentFlags().IntVar(&gkill_options.LogRotateKeep, "log_rotate_keep", gkill_options.LogRotateKeep, "number of rotated log files to keep")
	AppCmd.AddCommand(common.DVNFCmd)
	AppCmd.AddCommand(common.VersionCommand)
	AppCmd.AddCommand(common.GenerateThumbCacheCmd)
	AppCmd.AddCommand(common.GenerateVideoCacheCmd)
	AppCmd.AddCommand(common.OptimizeCmd)
	AppCmd.AddCommand(common.UpdateCacheCmd)
	AppCmd.AddCommand(common.ClearCacheCmd)
	AppCmd.AddCommand(common.RemoveUnusedCacheCmd)
	AppCmd.AddCommand(common.GeneratePluginCacheCmd)
	AppCmd.AddCommand(common.GenerateSemanticCacheCmd)
	AppCmd.AddCommand(common.ResetPasswordCmd)
	AppCmd.AddCommand(common.AddTagCmd)
	AppCmd.AddCommand(common.MigrateCmd)
	AppCmd.AddCommand(common.InstallToolsCmd)
}

var (
	AppCmd = &cobra.Command{
		Use: "gkill",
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

			// 移行はサーバを組み立てる前（DAO を開く前）に実行する。Android の APK ラッパと同じ扱い（ADR-0224）。
			// 逆にすると InitGkillServerAPI が未移行のデータで起動を拒否し、exe を差し替えただけの更新で必ず止まる。
			if err := common.MigrateBeforeAppStart(cmd.Context(), os.Stdout); err != nil {
				exitWithStartupError("gkill を起動できません。データの移行（migrate）に失敗しました:\n"+err.Error(), "error at migrate before start", err)
			}

			err = common.InitGkillServerAPI()
			if err != nil {
				exitWithStartupError(common.StartupFailureMessage(err), "error at init gkill server api", err)
			}

			serverCtx, serverCancel := context.WithCancel(cmd.Context())
			defer serverCancel()

			// --pre_load_users のプリロードは common.PreLoadRepositories が
			// LaunchGkillServerAPI の中で1回だけ走らせる。
			// ここでも同じことをすると起動のたびに2重に走る
			go func() {
				if err := common.LaunchGkillServerAPI(serverCtx); err != nil {
					slog.Log(serverCtx, gkill_log.Error, "error at launch gkill server api", "error", fmt.Sprintf("%q", err))
				}
			}()

			// DAO と server_config の準備を待つ。待っているのは DAO と設定の初期化だけで
			// (リポジトリ構築ではない)、上の goroutine の LaunchGkillServerAPI が失敗すると
			// 永遠に準備できない。以前は上限なしの 500µs busy-wait で、その場合フリーズしていた。
			// 上限を設けて超えたら fatal にする（60秒は初期化には十分。sleep も現実的な間隔に）。
			readyDeadline := time.Now().Add(60 * time.Second)
			for {
				api := common.GetGkillServerAPI()
				ready := api.GkillDAOManager != nil &&
					api.GkillDAOManager.ConfigDAOs != nil &&
					api.GkillDAOManager.ConfigDAOs.ServerConfigDAO != nil
				if ready {
					if serverConfigs, err := api.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(context.TODO()); len(serverConfigs) != 0 && err == nil {
						break
					}
				}
				if time.Now().After(readyDeadline) {
					exitWithStartupError("gkill を起動できません: サーバの準備が60秒以内に終わりませんでした。", "gkill server did not become ready within 60s (LaunchGkillServerAPI may have failed)", nil)
				}
				time.Sleep(100 * time.Millisecond)
			}

			device, err := common.GetGkillServerAPI().GetDevice()
			if err != nil {
				exitWithStartupError("gkill を起動できません（端末名を取得できません）: "+err.Error(), "error at get device name", err)
			}
			serverConfig, err := common.GetGkillServerAPI().GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(context.Background(), device)
			if err != nil {
				exitWithStartupError("gkill を起動できません（サーバの設定を読めません）: "+err.Error(), "error at get server config", err)
			}

			address := ""
			if serverConfig.EnableTLS && !gkill_options.DisableTLSForce {
				address += "https://localhost"
			} else {
				address += "http://localhost"
			}
			address += gkill_options.ServerAddressPortSuffix(serverConfig.Address)

			// Initialize astilectron
			baseDirectoryPath := filepath.Clean(os.ExpandEnv(gkill_options.LibDir))
			dataDirectoryPath := filepath.Clean(os.ExpandEnv(gkill_options.LibDir))
			directories := []string{
				baseDirectoryPath,
				dataDirectoryPath,
			}
			for _, dir := range directories {
				err := os.MkdirAll(dir, fs.ModePerm)
				if err != nil {
					err = fmt.Errorf("error at create directory %s: %w", dir, err)
					exitWithStartupError("gkill を起動できません（画面表示用ファイルの保存先を作成できません）: "+err.Error(), "error at create directory for electron", err)
				}
			}

			a, err := astilectron.New(nil, astilectron.Options{
				AppName:            "gkill",
				VersionAstilectron: "0.51.0",
				VersionElectron:    "22.0.0",
				AppIconDefaultPath: "./public/favicon.png",
				AppIconDarwinPath:  "./public/favicon.ico",
				BaseDirectoryPath:  baseDirectoryPath,
				DataDirectoryPath:  dataDirectoryPath,
				SkipSetup:          false,
			})
			if err != nil {
				exitWithStartupError("この環境では Electron が動かない可能性があります。その場合 gkill は使えないので、代わりに gkill_server を起動し、ブラウザからアクセスしてください。\n"+err.Error(), "error at new astilectron", err)
			}
			defer func() { a.Close() }()

			// Start astilectron
			a.Start()

			contextIsolation := false
			// Create a new window
			w, err := a.NewWindow(address, &astilectron.WindowOptions{
				Height: astikit.IntPtr(750),
				Width:  astikit.IntPtr(450),
				WebPreferences: &astilectron.WebPreferences{
					AllowRunningInsecureContent: &contextIsolation,
				},
			})
			if err != nil {
				err = fmt.Errorf("error at new window: %w", err)
				exitWithStartupError("gkill を起動できません（ウィンドウを作成できません）: "+err.Error(), "error at new window", err)
			}

			openInDefaultBrowserMessagePrefix := "open_in_default_browser:"
			w.OnMessage(func(m *astilectron.EventMessage) any {
				msg := ""
				m.Unmarshal(&msg)

				if strings.HasPrefix(msg, openInDefaultBrowserMessagePrefix) {
					url := strings.TrimSpace(strings.TrimPrefix(msg, openInDefaultBrowserMessagePrefix))
					common.Openbrowser(url)
					return nil
				}
				return nil
			})
			w.Create()
			w.ExecuteJavaScript(`// aタグがクリックされた時にelectronで開かず、デフォルトのブラウザで開く
document.addEventListener('click', (e) => {
  if (e.srcElement.href) {
    e.preventDefault()
	let href = e.srcElement.href
    astilectron.sendMessage('` + openInDefaultBrowserMessagePrefix + ` ' + href)
  }
})
`)

			// Blocking pattern
			a.Wait()
			serverCancel()
			os.Exit(0)
		},
	}
)
