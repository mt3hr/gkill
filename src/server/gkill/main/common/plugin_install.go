package common

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/spf13/cobra"
)

// pluginInstallFrom は --from。同梱プラグインのフォルダ（デフォルトはこの exe の隣の plugins/）。
var pluginInstallFrom string

// PluginCmd は同梱プラグインを利用者のフォルダへ置く・外す（Windows インストーラーの保守からも呼ぶ）。
//
// 保存先は $GKILL_HOME/plugins/<利用者>/<名前>/。exe と manifest.json だけをコピーし、利用者の設定（config.json）には触らない。
// サーバが動いていると Windows では exe を上書きできないので、先に `autostart stop` する。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
var PluginCmd = &cobra.Command{
	Use:   "plugin",
	Short: "同梱プラグインを利用者のフォルダへ入れる・外す（install / uninstall / list）",
}

var pluginInstallCmd = &cobra.Command{
	Use:           "install <user_id> <plugin_name...>",
	Short:         "同梱プラグインを利用者のフォルダへコピーする（既にあれば exe と manifest.json だけ入れ替える）",
	Args:          cobra.MinimumNArgs(2),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		userID := args[0]
		if err := requireExistingAccount(ctx, userID); err != nil {
			return err
		}
		bundled, err := listBundledPlugins(resolvePluginInstallFrom())
		if err != nil {
			return err
		}
		targets, err := selectBundledPlugins(bundled, args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return err
		}
		userDir := pluginUserDir(userID)
		var errs []error
		for _, target := range targets {
			if err := installBundledPlugin(userDir, target); err != nil {
				errs = append(errs, err)
				continue
			}
			fmt.Fprintf(os.Stdout, "installed: %s\n", target.Name)
		}
		return errors.Join(errs...)
	},
}

var pluginUninstallCmd = &cobra.Command{
	Use:           "uninstall <user_id> <plugin_name...>",
	Short:         "利用者のフォルダからプラグインを外す（設定ごと消す。保管したログ source_archive は残す。無ければ何もしない）",
	Args:          cobra.MinimumNArgs(2),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		userID := args[0]
		if err := requireExistingAccount(ctx, userID); err != nil {
			return err
		}
		userDir := pluginUserDir(userID)
		var errs []error
		for _, name := range args[1:] {
			removed, err := uninstallPlugin(userDir, name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if removed {
				fmt.Fprintf(os.Stdout, "uninstalled: %s\n", name)
			} else {
				fmt.Fprintf(os.Stdout, "not installed: %s\n", name)
			}
		}
		return errors.Join(errs...)
	},
}

var pluginListCmd = &cobra.Command{
	Use:           "list <user_id>",
	Short:         "同梱プラグインの一覧と、利用者のフォルダに入っているかを出す",
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		userID := args[0]
		if err := requireExistingAccount(ctx, userID); err != nil {
			return err
		}
		bundled, err := listBundledPlugins(resolvePluginInstallFrom())
		if err != nil {
			return err
		}
		return printBundledPluginList(os.Stdout, pluginUserDir(userID), bundled)
	},
}

func init() {
	PluginCmd.PersistentFlags().StringVar(&pluginInstallFrom, "from", "", "同梱プラグインのフォルダ（デフォルトはこの exe の隣の plugins/）")
	PluginCmd.AddCommand(pluginInstallCmd)
	PluginCmd.AddCommand(pluginUninstallCmd)
	PluginCmd.AddCommand(pluginListCmd)
}

// bundledPlugin は同梱プラグイン1本（同梱プラグインのフォルダの <名前>/ フォルダ）。
type bundledPlugin struct {
	Name           string
	SourceDir      string
	ExecutableFile string // 拡張子込みのファイル名
}

// defaultPluginInstallFrom はインストーラーが置く場所（{app}\gkill_server.exe と {app}\plugins\）に合わせたデフォルト値。
func defaultPluginInstallFrom() string {
	exe, err := os.Executable()
	if err != nil {
		return "plugins"
	}
	return filepath.Join(filepath.Dir(exe), "plugins")
}

func resolvePluginInstallFrom() string {
	if pluginInstallFrom != "" {
		return pluginInstallFrom
	}
	return defaultPluginInstallFrom()
}

// pluginUserDir は利用者のプラグインのフォルダ。サーバの PluginManager と同じ場所（$GKILL_HOME/plugins/<利用者>/）。
func pluginUserDir(userID string) string {
	return filepath.Join(filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir)), "plugins", userID)
}

// requireExistingAccount は利用者が account.db に居るかを先に確かめる。
// 打ち間違えた利用者 ID のたびに plugins/ の下へフォルダが増えないようにする（generate_plugin_cache と同じ順序）。
func requireExistingAccount(ctx context.Context, userID string) error {
	if !account.IsValidUserID(userID) {
		return fmt.Errorf("利用者 ID %q は使えない形式です", userID)
	}
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(os.ExpandEnv(gkill_options.ConfigDir), "account.db"))
	if err != nil {
		return fmt.Errorf("error at create account dao: %w", err)
	}
	defer func() {
		if err := accountDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close account dao", "error", fmt.Sprintf("%q", err))
		}
	}()
	targetAccount, err := accountDAO.GetAccount(ctx, userID)
	if err != nil {
		return fmt.Errorf("error at get account %s: %w", userID, err)
	}
	if targetAccount == nil {
		return fmt.Errorf("利用者 %s が見つかりません", userID)
	}
	return nil
}

// listBundledPlugins は同梱プラグインのフォルダの <名前>/manifest.json を読んで、同梱プラグインを名前順に返す。
// manifest の name がフォルダ名と違うもの、実行ファイルが無いものは、同梱プラグインのフォルダが正しくないとしてエラーにする（何も言わずに飛ばすことはしない）。
func listBundledPlugins(fromDir string) ([]bundledPlugin, error) {
	entries, err := os.ReadDir(fromDir)
	if err != nil {
		return nil, fmt.Errorf("同梱プラグインのフォルダ %s を読めません: %w", fromDir, err)
	}
	plugins := []bundledPlugin{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(fromDir, entry.Name())
		manifestBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("error at read manifest of %s: %w", dir, err)
		}
		manifest := gkill_plugin.PluginManifest{}
		if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
			return nil, fmt.Errorf("error at decode manifest of %s: %w", dir, err)
		}
		if manifest.Name != entry.Name() {
			return nil, fmt.Errorf("%s の manifest の name（%q）がフォルダ名と違います", dir, manifest.Name)
		}
		executablePath := reps.PluginExecutablePath(dir, manifest.Executable)
		if _, err := os.Stat(executablePath); err != nil {
			return nil, fmt.Errorf("%s の実行ファイルがありません: %w", manifest.Name, err)
		}
		plugins = append(plugins, bundledPlugin{
			Name:           manifest.Name,
			SourceDir:      dir,
			ExecutableFile: filepath.Base(executablePath),
		})
	}
	slices.SortFunc(plugins, func(a, b bundledPlugin) int { return strings.Compare(a.Name, b.Name) })
	return plugins, nil
}

// selectBundledPlugins は名前の完全一致で選ぶ。無い名前が1つでもあれば何も選ばず、使える名前を並べたエラーにする。
func selectBundledPlugins(bundled []bundledPlugin, names []string) ([]bundledPlugin, error) {
	selected := make([]bundledPlugin, 0, len(names))
	missing := []string{}
	for _, name := range names {
		index := slices.IndexFunc(bundled, func(p bundledPlugin) bool { return p.Name == name })
		if index < 0 {
			missing = append(missing, name)
			continue
		}
		selected = append(selected, bundled[index])
	}
	if len(missing) != 0 {
		available := make([]string, 0, len(bundled))
		for _, p := range bundled {
			available = append(available, p.Name)
		}
		return nil, fmt.Errorf("同梱プラグインに無い名前です: %s。使える名前: %s", strings.Join(missing, ", "), strings.Join(available, ", "))
	}
	return selected, nil
}

// installBundledPlugin は exe と manifest.json だけを利用者のフォルダへコピーする。config.json などほかのファイルは残す。
// 一時ファイルへ書いてから置き換えるので、途中で失敗しても書きかけの exe は残らない。
func installBundledPlugin(userDir string, plugin bundledPlugin) error {
	destDir := filepath.Join(userDir, plugin.Name)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("error at make plugin dir %s: %w", destDir, err)
	}
	for _, file := range []string{plugin.ExecutableFile, "manifest.json"} {
		if err := copyFileReplacing(filepath.Join(plugin.SourceDir, file), filepath.Join(destDir, file)); err != nil {
			return fmt.Errorf("プラグイン %s をコピーできませんでした（サーバが動いている場合は `autostart stop` で止めてから、もう一度実行してください）: %w", plugin.Name, err)
		}
	}
	return nil
}

// uninstallPlugin は利用者のフォルダからプラグインを消す。消すものが無ければ何もしない（removed=false）。
//
// 取り込み元のログの保管先（source_archive。ADR-0324）だけは残す。元のアプリ（Claude Code・VRChat など）が
// 期間で消したログの、唯一のコピーになっていることがあるため。入れ直せば、プラグインは続きからそのまま読む。
// 残ったフォルダには manifest.json が無いので、gkill はプラグインとして扱わない。保管先が無ければフォルダごと消す。
func uninstallPlugin(userDir string, name string) (removed bool, err error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return false, fmt.Errorf("プラグインの名前 %q は使えない形式です", name)
	}
	dir := filepath.Join(userDir, name)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("error at read plugin dir %s: %w", dir, err)
	}
	keptArchive := false
	for _, entry := range entries {
		if entry.IsDir() && strings.EqualFold(entry.Name(), sdk.SourceArchiveDirName) {
			keptArchive = true
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return removed, fmt.Errorf("プラグイン %s を外せませんでした（サーバが動いている場合は `autostart stop` で止めてから、もう一度実行してください）: %w", name, err)
		}
		removed = true
	}
	if !keptArchive {
		if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, fmt.Errorf("プラグイン %s を外せませんでした（サーバが動いている場合は `autostart stop` で止めてから、もう一度実行してください）: %w", name, err)
		}
		removed = true
	}
	return removed, nil
}

// pluginInstalled は利用者のフォルダにそのプラグインの manifest.json があるかを返す。
func pluginInstalled(userDir string, name string) bool {
	_, err := os.Stat(filepath.Join(userDir, name, "manifest.json"))
	return err == nil
}

// pluginSelection は setup の --plugins。keep は入っている同梱プラグインの入れ替えだけ、none は同梱プラグインを全部外す。
type pluginSelection struct {
	Keep  bool
	Names []string
	// AddOnly なら、Names に無くても入っている同梱のものは外さずに入れ替える
	AddOnly bool
}

// pluginSelectionForExistingUser は、初めてのインストールの選択を、もういる利用者に使える形にする。
// インストーラーの選択の画面は、その利用者に何が入っているかを知らない（最初は何も選ばれていない。クイックは選ばせない）ので、
// 選ばれなかったものを外すと、使っていたプラグインと config.json が消えてしまう。足すことと入れ替えることだけをする。
func pluginSelectionForExistingUser(selection pluginSelection) pluginSelection {
	if selection.Keep || len(selection.Names) == 0 {
		return pluginSelection{Keep: true}
	}
	selection.AddOnly = true
	return selection
}

const (
	pluginSelectionKeep = "keep"
	pluginSelectionNone = "none"
)

// parsePluginSelection は "keep" / "none" / "a,b,c" を読む。空は keep と同じ（プラグインに触らないほうを選ぶ）。
func parsePluginSelection(value string) pluginSelection {
	value = strings.TrimSpace(value)
	switch value {
	case "", pluginSelectionKeep:
		return pluginSelection{Keep: true}
	case pluginSelectionNone:
		return pluginSelection{Names: []string{}}
	}
	names := []string{}
	for _, name := range strings.Split(value, ",") {
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return pluginSelection{Names: names}
}

// syncBundledPlugins は利用者のフォルダの同梱プラグインを selection に揃える。
//   - keep: 入っている同梱プラグインの exe と manifest.json を入れ替えるだけ（修復・更新）
//   - 名前の並び: 挙げたものを入れ（入れ替え）、挙げなかった同梱プラグインは外す（AddOnly なら外さずに入れ替える）
//
// 同梱でないフォルダ（利用者が自分で置いたプラグイン）には、どちらでも触らない。
func syncBundledPlugins(userDir string, bundled []bundledPlugin, selection pluginSelection) (installed []string, removed []string, err error) {
	var targets []bundledPlugin
	if selection.Keep {
		for _, plugin := range bundled {
			if pluginInstalled(userDir, plugin.Name) {
				targets = append(targets, plugin)
			}
		}
	} else {
		targets, err = selectBundledPlugins(bundled, selection.Names)
		if err != nil {
			return nil, nil, err
		}
		if selection.AddOnly {
			for _, plugin := range bundled {
				if !slices.Contains(selection.Names, plugin.Name) && pluginInstalled(userDir, plugin.Name) {
					targets = append(targets, plugin)
				}
			}
		}
	}

	var errs []error
	for _, plugin := range targets {
		if err := installBundledPlugin(userDir, plugin); err != nil {
			errs = append(errs, err)
			continue
		}
		installed = append(installed, plugin.Name)
	}
	if !selection.Keep && !selection.AddOnly {
		for _, plugin := range bundled {
			if slices.Contains(selection.Names, plugin.Name) {
				continue
			}
			wasRemoved, err := uninstallPlugin(userDir, plugin.Name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if wasRemoved {
				removed = append(removed, plugin.Name)
			}
		}
	}
	return installed, removed, errors.Join(errs...)
}

func printBundledPluginList(out io.Writer, userDir string, bundled []bundledPlugin) error {
	for _, plugin := range bundled {
		mark := " "
		if pluginInstalled(userDir, plugin.Name) {
			mark = "*"
		}
		if _, err := fmt.Fprintf(out, "%s %s\n", mark, plugin.Name); err != nil {
			return err
		}
	}
	return nil
}

// copyFileReplacing は src を dst へコピーする。dst の隣の一時ファイルへ書いてから置き換える。
func copyFileReplacing(src string, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		if err := in.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at close source file", "path", src, "error", fmt.Sprintf("%q", err))
		}
	}()
	tmp := dst + ".installing"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
