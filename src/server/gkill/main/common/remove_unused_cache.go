package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md（この領域で必ず守る条件）

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/spf13/cobra"
)

var removeUnusedCacheDryRun bool

// RemoveUnusedCacheCmd は、元データが無くなって30日たったキャッシュだけを消します。
//
// 起動中のサーバが1日に1回する整理と同じ処理を、いま実行します。サーバは動いたままで構いません。
// 全部をすぐに消す clear_cache とは別のものです。
// documents/adr/0232-remove-unused-caches-after-30-days.md
var RemoveUnusedCacheCmd = &cobra.Command{
	Use:   "remove_unused_cache",
	Short: `remove_unused_cache <thumb|video|zip|plugin|local_rep|all> <all|user_id...> [--dry_run]`,
	Long: `元のファイルやプラグインが無くなって30日たったキャッシュだけを消す。
初めて「使われていない」と分かった日は記録するだけで、消さない。元のファイルが戻れば日付も消える。
記録先が見えない・読めないときは、日付も付けず、何も消さない。

  gkill_server remove_unused_cache all testuser --dry_run
  gkill_server remove_unused_cache thumb all`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) < 2 {
			return cmd.Usage()
		}
		kinds := dao.AllUnusedCacheKinds
		if args[0] != "all" {
			kind := dao.UnusedCacheKind(args[0])
			if !slices.Contains(dao.AllUnusedCacheKinds, kind) {
				return cmd.Usage()
			}
			kinds = []dao.UnusedCacheKind{kind}
		}

		gkill_options.LoadIDFRepOnly = true
		if err := InitGkillServerAPI(); err != nil {
			return fmt.Errorf("error at init gkill server api: %w", err)
		}
		userIDs := args[1:]
		if slices.Contains(userIDs, "all") {
			accounts, err := GetGkillServerAPI().GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(cmd.Context())
			if err != nil {
				return fmt.Errorf("error at get all accounts: %w", err)
			}
			userIDs = nil
			for _, account := range accounts {
				userIDs = append(userIDs, account.UserID)
			}
		}

		// 1ユーザが失敗しても残りは続け、最後にまとめて返す(1件でも失敗すれば exit 1)。
		var errs []error
		for _, userID := range userIDs {
			reports, err := RemoveUnusedCache(cmd.Context(), userID, kinds, unused_cache.Options{Now: time.Now(), DryRun: removeUnusedCacheDryRun})
			printUnusedCacheReports(os.Stdout, userID, reports, removeUnusedCacheDryRun)
			if errors.Is(err, unused_cache.ErrLocked) {
				fmt.Fprintln(os.Stderr, cli_lang.Text("別の gkill がキャッシュを整理しています。しばらくしてから、もう一度実行してください", "another gkill process is removing unused caches; try again later"))
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("error at remove unused cache user id = %s: %w", userID, err))
			}
		}
		return errors.Join(errs...)
	},
}

func init() {
	RemoveUnusedCacheCmd.Flags().BoolVar(&removeUnusedCacheDryRun, "dry_run", false, "件数を数えるだけで、日付も書かず、何も消さない")
}

// RemoveUnusedCache は、利用者1人のキャッシュを整理します。
func RemoveUnusedCache(ctx context.Context, userID string, kinds []dao.UnusedCacheKind, options unused_cache.Options) ([]dao.UnusedCacheReport, error) {
	gkillServerAPI := GetGkillServerAPI()
	device, err := gkillServerAPI.GetDevice()
	if err != nil {
		return nil, fmt.Errorf("error at get device: %w", err)
	}
	return gkillServerAPI.GkillDAOManager.RemoveUnusedCaches(ctx, dao.UnusedCacheRequest{
		UserID: userID, Device: device, Kinds: kinds, LoadRepositories: true, Options: options,
	})
}

// removeUnusedCacheAfterGenerate は、一括生成が最後まで終わった後に、同じ種類のキャッシュを整理します。
// 整理の失敗は、生成の結果に影響させません（ログにだけ残します）。
func removeUnusedCacheAfterGenerate(ctx context.Context, userID string, kind dao.UnusedCacheKind) {
	_, err := RemoveUnusedCache(ctx, userID, []dao.UnusedCacheKind{kind}, unused_cache.Options{Now: time.Now()})
	switch {
	case errors.Is(err, unused_cache.ErrLocked):
		slog.Log(ctx, gkill_log.Info, "removing unused cache is skipped because another process is doing it", "cache", string(kind))
	case err != nil:
		slog.Log(ctx, gkill_log.Warn, "error at remove unused cache after generate", "cache", string(kind), "error", fmt.Sprintf("%q", err))
	}
}

// printUnusedCacheReports は、種類ごとの件数を1行ずつ出します。ファイル名は出しません。
func printUnusedCacheReports(out io.Writer, userID string, reports []dao.UnusedCacheReport, isDryRun bool) {
	format := cli_lang.Text(
		"%s user id = %s: 確認 %d件 / 使用中 %d / 新しく未使用 %d / 猶予中 %d / 復帰 %d / 削除 %d (%d バイト) / 判定できない %d / 対象外 %d / 削除できない %d\n",
		"%s user id = %s: checked %d / in use %d / newly unused %d / waiting %d / restored %d / removed %d (%d bytes) / could not be judged %d / not a target %d / failed %d\n")
	if isDryRun {
		format = "(dry run) " + format
	}
	for _, report := range reports {
		r := report.Result
		_, _ = fmt.Fprintf(out, format, report.Kind, userID, r.Checked, r.InUse, r.NewlyUnused, r.Waiting, r.Restored, r.Deleted, r.DeletedBytes, r.Indeterminate, r.Ignored, r.Failed)
	}
}
