package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md（この領域で必ず守る条件）

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// preparePluginDataFolderFunc はプラグイン1本の取り込み元のフォルダを作らせ、データの入れ方の説明を lang で受け取る。
type preparePluginDataFolderFunc func(ctx context.Context, execPath string, pluginDir string, userID string, userDataDir string, lang string) (sdk.DataFolderResult, error)

// preparePluginDataFolders は、setup が置いた同梱プラグインの取り込み元のフォルダ（$GKILL_USER_DATA/Twitter など）を作り、
// データの入れ方の説明をつなげて返す（インストーラーが最後の画面に出す）。
//
//   - **利用者を作り終えてから呼ぶ。**先に利用者のフォルダができると、gkill が新しい利用者の初期化をエラーで止める
//   - フォルダの名前も説明もプラグイン自身が持つ。ここには書かない（プラグインを足したときに、直す場所を増やさない）
//   - 失敗しても setup は止めない（プラグインが起動したときにもう一度作る）。理由は out に出す
func preparePluginDataFolders(ctx context.Context, userDir string, userID string, userDataDir string, bundled []bundledPlugin, names []string, lang string, prepare preparePluginDataFolderFunc, out io.Writer) string {
	sections := []string{}
	for _, name := range names {
		plugin, ok := bundledPluginNamed(bundled, name)
		if !ok {
			continue
		}
		pluginDir := filepath.Join(userDir, name)
		result, err := prepare(ctx, filepath.Join(pluginDir, plugin.ExecutableFile), pluginDir, userID, userDataDir, lang)
		if err != nil {
			fmt.Fprintf(out, "data_folder: %s: %v\n", name, err)
			continue
		}
		fmt.Fprintf(out, "data_folder: %s: %s\n", name, strings.ReplaceAll(result.Folder, "\n", ", "))
		if result.Guide == "" {
			continue
		}
		title := result.Name
		if title == "" {
			title = name
		}
		section := []string{"■ " + title}
		if result.Folder != "" {
			section = append(section, filepath.FromSlash(result.Folder))
		}
		sections = append(sections, strings.Join(append(section, strings.TrimSpace(result.Guide)), "\n"))
	}
	return strings.Join(sections, "\n\n")
}

// writePluginGuideFile は説明を path に書く。Inno の画面はメモ帳と同じ改行（CRLF）でないと1行につながる。
func writePluginGuideFile(path string, guide string) error {
	content := strings.ReplaceAll(guide, "\n", "\r\n") + "\r\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("プラグインのデータの入れ方を書き出せませんでした: %w", err)
	}
	return nil
}

// runPluginPrepareDataFolder はプラグインを --gkill-prepare-data-folder 付きで単独起動する。
// このフラグを持たないプラグインは sdk.Run の flag.Parse で exit 2 になるので、失敗として返す。
func runPluginPrepareDataFolder(ctx context.Context, execPath string, pluginDir string, userID string, userDataDir string, lang string) (sdk.DataFolderResult, error) {
	cmd := exec.CommandContext(ctx, execPath,
		"--gkill-plugin-dir", pluginDir,
		"--gkill-user-id", userID,
		"--gkill-prepare-data-folder",
		"--gkill-language", lang,
	)
	cmd.Env = reps.PluginProcessEnv(userDataDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	result := sdk.DataFolderResult{}
	if err := cmd.Run(); err != nil {
		return result, fmt.Errorf("取り込み元のフォルダを用意できませんでした（%w）: %s", err, strings.TrimSpace(stderr.String()))
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return result, fmt.Errorf("取り込み元のフォルダを用意できませんでした（--gkill-prepare-data-folder の出力が JSON でない）: %w", err)
	}
	return result, nil
}
