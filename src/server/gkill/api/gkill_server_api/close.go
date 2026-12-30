package gkill_server_api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

func (g *GkillServerAPI) Close() error {
	g.closeOnce.Do(func() {
		if g.server != nil {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := g.server.Shutdown(shutdownCtx); err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at shutdown http server", "error", fmt.Sprintf("%q", err))
			}
		}
		if g.GkillDAOManager != nil {
			if err := g.GkillDAOManager.Close(); err != nil {
				g.closeErr = fmt.Errorf("error at close gkill dao manager: %w", err)
			}
		}
		if g.RebootServerCh != nil {
			close(g.RebootServerCh)
		}
		g.GkillDAOManager = nil
		g.FindFilter = nil
		g.RebootServerCh = nil
		slog.Log(context.Background(), gkill_log.Info, "gkill server closed")
	})
	return g.closeErr
}

func (g *GkillServerAPI) ShutdownHTTPServer() {
	if g.server != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		g.server.Shutdown(shutdownCtx)
	}
}

func (g *GkillServerAPI) PrintStartedMessage() {
	ctx := context.Background()
	device, err := g.GetDevice()
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at get device name for started message", "error", fmt.Sprintf("%q", err))
		return
	}

	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(context.Background(), device)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at get server config for started message", "error", fmt.Sprintf("%q", err))
		return
	}

	port := gkill_options.ServerAddressPortSuffix(serverConfig.Address)
	protocol := "http"
	if serverConfig.EnableTLS && !gkill_options.DisableTLSForce {
		protocol = "https"
	}

	os.Stdout.WriteString("gkill server started.\n")
	// この行は Android の MainActivity が標準出力から読み取ってWebViewのURLを決めている。
	// 文言を変えたり順番を入れ替えたりしないこと
	os.Stdout.WriteString(fmt.Sprintf("Access your record space at : %s://localhost%s\n", protocol, port))

	// --address は設定DBを書き換えない実行時オーバーライドなので、
	// 実際にbindするアドレスは ResolveServerAddress で解決する
	g.printInsecureBindWarning(gkill_options.ResolveServerAddress(serverConfig.Address), protocol)
	g.printInitialSetupURLs(ctx, protocol, port)

	// 起動したことは標準出力にしか出ていなかった。サービスとして動かしていると
	// 誰も見ないので、ログにも1行だけ残す（1事象1行なので流れない）。
	slog.Log(ctx, gkill_log.Info, "gkill server started",
		"protocol", fmt.Sprintf("%q", protocol),
		"address", fmt.Sprintf("%q", gkill_options.ResolveServerAddress(serverConfig.Address)),
		"device", fmt.Sprintf("%q", device))
}

// printInsecureBindWarning はTLS無効のまま外部から届くアドレスで待ち受けているときに警告する。
// 起動メッセージが localhost しか出さないため、実際には全インターフェースで
// 待ち受けていることに気づきにくい。
func (g *GkillServerAPI) printInsecureBindWarning(address string, protocol string) {
	if protocol == "https" {
		return
	}
	if isLoopbackOnlyBindAddress(address) {
		return
	}
	os.Stdout.WriteString("----------------------------------------------------------------\n")
	os.Stdout.WriteString(fmt.Sprintf("警告: TLSが無効な状態で %s で待ち受けています。\n", address))
	os.Stdout.WriteString("      パスワードとセッションIDが平文でネットワークを流れます。\n")
	os.Stdout.WriteString("      外部に公開する場合はTLSを有効にするか、\n")
	os.Stdout.WriteString("      --address 127.0.0.1:<port> でループバックに限定してください。\n")
	os.Stdout.WriteString("----------------------------------------------------------------\n")
}

// printInitialSetupURLs はパスワードが未設定のアカウントについて、
// パスワード設定用のURLを標準出力に出す。
//
// リセットトークンはアカウントを丸ごと取れてしまう秘密なので、
// ネットワーク越し (307リダイレクト) には同一マシンからのアクセスにしか渡さない。
// ループバック以外から初回セットアップする場合は、ここに出るURLを使うことになる。
// 初回起動では、最初のアカウントまで作れる登録画面の URL を出す。admin のパスワードだけを決める画面の
// URL を出すと、決めたあとにログインできる利用者がいないまま、登録画面へ進む入口も無くなる。
//
// Android の PasswordSetupLines.kt が、見出し「パスワードが未設定のアカウントがあります。」から終わりの罫線までを
// 標準出力から読み取り、利用者を選ぶダイアログにしている（ADR-1106）。APK の利用者は標準出力を見られないので、
// 見出し・利用者の行・期限切れの行・罫線の形を変えるときは、必ず Android 側も直すこと。
func (g *GkillServerAPI) printInitialSetupURLs(ctx context.Context, protocol string, port string) {
	accounts, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at get all accounts for initial setup message", "error", fmt.Sprintf("%q", err))
		return
	}

	// 初回起動（admin だけがいてパスワード未設定）なら、同じ PC のブラウザでトップを開けば
	// 登録画面へ進める（utils.go の ifRedirectResetAdminAccountIsNotFound）。別の端末から開いたときは
	// リセットトークンを渡さないので登録画面へ進めない。その人が始められるように、登録画面そのものの URL を出す
	isFirstRun := len(accounts) == 1 && accounts[0].IsAdmin

	now := time.Now()
	printedHeader := false
	for _, targetAccount := range accounts {
		if targetAccount.PasswordHash != nil || targetAccount.PasswordResetToken == nil {
			continue
		}
		if !printedHeader {
			os.Stdout.WriteString("----------------------------------------------------------------\n")
			if isFirstRun {
				fmt.Fprintf(os.Stdout, "初回の登録は、このPCのブラウザで %s://localhost%s/ を開くと始められます。\n", protocol, port)
				os.Stdout.WriteString("別の端末のブラウザから始めるときは、下記のURLの localhost を、このPCのIPアドレスに変えて開いてください\n")
				os.Stdout.WriteString("（別の端末からの接続を許しているときだけ開けます）。\n")
			} else {
				os.Stdout.WriteString("パスワードが未設定のアカウントがあります。\n")
				os.Stdout.WriteString("下記のURLからパスワードを設定してください。\n")
			}
			os.Stdout.WriteString("期限が切れた場合は `gkill_server reset_password <user_id>` で再発行できます。\n")
			printedHeader = true
		}
		// 期限切れのトークンでURLを出しても開けないので、そのことがわかるようにする
		if targetAccount.PasswordResetTokenExpiration != nil && now.After(*targetAccount.PasswordResetTokenExpiration) {
			fmt.Fprintf(os.Stdout, "  %s : リセットトークンの期限切れ (`gkill_server reset_password %s` で再発行)\n",
				targetAccount.UserID, targetAccount.UserID)
			continue
		}
		if isFirstRun {
			fmt.Fprintf(os.Stdout, "  初回の登録 : %s://localhost%s/register_first_account?reset_token=%s\n",
				protocol, port, url.QueryEscape(*targetAccount.PasswordResetToken))
			continue
		}
		fmt.Fprintf(os.Stdout, "  %s : %s://localhost%s/set_new_password?user_id=%s&reset_token=%s\n",
			targetAccount.UserID, protocol, port,
			url.QueryEscape(targetAccount.UserID), url.QueryEscape(*targetAccount.PasswordResetToken))
	}
	if printedHeader {
		os.Stdout.WriteString("----------------------------------------------------------------\n")
	}
}

// IsLoopbackOnlyBindAddress は isLoopbackOnlyBindAddress を外部パッケージから使えるようにしたもの。
// pprof の待ち受け（GKILL_PPROF_ADDR）を、ループバックのときだけ許すのに使う（main/common/common.go）。
func IsLoopbackOnlyBindAddress(address string) bool {
	return isLoopbackOnlyBindAddress(address)
}

// isLoopbackOnlyBindAddress は待ち受けアドレスがループバックに限定されているかを返す。
// ホスト部分が空 (":9999" など) の場合は全インターフェースなのでfalse。
func isLoopbackOnlyBindAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
