package gkill_server_api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/child_process"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 画面から始めた意味検索用のデータの作成を、別のプロセスで動かす部分。
//
// 計算はサーバの中ではしない（ADR-0118）。このサーバと同じ exe の generate_semantic_cache を、1利用者の分だけ起動する。
// 止めるときは強制終了せず、報告への返事で頼む（semantic_search の runs.go）。gkill が終われば一緒に終わる（child_process）。
//
// documents/adr/0137-start-and-stop-semantic-cache-from-screen.md

// semanticCacheLogName は出力を書くログのファイル名（拡張子を除く）。毎日のタスクのログ（gkill_semantic_cache_console）とは分ける。
const semanticCacheLogName = "gkill_semantic_cache_screen_console"

// startSemanticCacheProcess は generate_semantic_cache を起動する。終わったら done に結果が届く。テストで差し替える。
var startSemanticCacheProcess = func(userID string, runID string) (done <-chan error, err error) {
	program, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("error at get executable path: %w", err)
	}
	homeDir, err := filepath.Abs(os.ExpandEnv(gkill_options.GkillHomeDir))
	if err != nil {
		return nil, fmt.Errorf("error at get gkill home dir: %w", err)
	}
	output, err := createSemanticCacheLog(filepath.Join(homeDir, "logs"))
	if err != nil {
		return nil, err
	}
	// 子プロセスはファイルを自分で開いた状態で受け取るので、こちらの分は起動したら閉じてよい
	defer func() { _ = output.Close() }()
	cmd := exec.Command(program, semanticCacheArgs(homeDir, userID, runID)...)
	cmd.Stdout, cmd.Stderr = output, output
	return child_process.Start(cmd)
}

// semanticCacheArgs は generate_semantic_cache の引数。このサーバに接続できるよう、起動オプションを引き継ぐ。
// 利用者 ID は -- の後ろに置く（- で始まる ID が、オプションとして読まれないように）。
func semanticCacheArgs(homeDir string, userID string, runID string) []string {
	args := []string{"--gkill_home_dir", homeDir}
	if gkill_options.ServerAddress != "" {
		args = append(args, "--address", gkill_options.ServerAddress)
	}
	if gkill_options.DisableTLSForce {
		args = append(args, "--disable_tls")
	}
	return append(args, "generate_semantic_cache", "--screen_run_id", runID, "--", userID)
}

// createSemanticCacheLog は出力を書くファイルを作る。前回の分は .prev.log として1つだけ残す。
func createSemanticCacheLog(logDir string) (*os.File, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, fmt.Errorf("error at create log dir: %w", err)
	}
	base := filepath.Join(logDir, semanticCacheLogName)
	if err := os.Rename(base+".log", base+".prev.log"); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Log(context.Background(), gkill_log.Warn, "error at keep previous semantic cache log", "error", fmt.Sprintf("%q", err))
	}
	file, err := os.Create(base + ".log")
	if err != nil {
		return nil, fmt.Errorf("error at create semantic cache log: %w", err)
	}
	return file, nil
}

// startSemanticCache は userID の分を作り始める。終わるのは待たない。
func startSemanticCache(userID string) error {
	runID := GenerateNewID()
	finish, err := semantic_search.BeginScreenRun(userID, runID)
	if err != nil {
		return err
	}
	done, err := startSemanticCacheProcess(userID, runID)
	if err != nil {
		finish(err)
		return fmt.Errorf("error at start semantic cache process: %w", err)
	}
	go func() {
		err := <-done
		finish(err)
		if err != nil {
			// 理由は出力のログにある。要求はもう終わっているので、画面には「途中で失敗した」ことだけが出る
			slog.Log(context.Background(), gkill_log.Error, "error at generate semantic cache started from the screen",
				"user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", err), "log", semanticCacheLogName+".log")
		}
	}()
	return nil
}
