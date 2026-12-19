package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md（この領域で必ず守る条件）

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// --plugin_archive_sources の値。
const (
	pluginArchiveSourcesOn  = "on"
	pluginArchiveSourcesOff = "off"
)

// printPluginConfigFunc はプラグイン1つのデフォルトの config.json を返させる（--gkill-print-config）。
type printPluginConfigFunc func(ctx context.Context, execPath string) (sdk.Config, error)

// parsePluginArchiveSources は --plugin_archive_sources を読む。"" は「触らない」。対応外の値は何かを変える前に止める。
func parsePluginArchiveSources(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return "", nil
	case pluginArchiveSourcesOn:
		return pluginArchiveSourcesOn, nil
	case pluginArchiveSourcesOff:
		return pluginArchiveSourcesOff, nil
	}
	return "", fmt.Errorf("--plugin_archive_sources に使えない値です: %s（使えるのは %s / %s）", value, pluginArchiveSourcesOn, pluginArchiveSourcesOff)
}

// setPluginArchiveSources は、setup が置いた同梱プラグインのうち、取り込み元のログの保管（ADR-0324）に
// 対応するものの config.json に archive_sources を書く。
//
//   - 対応しているかは、プラグインのデフォルトの config.json（--gkill-print-config）にキーがあるかで決める。
//     名前の表を持たないので、対応するプラグインが増えてもここは直さなくてよい
//   - **渡された値で上書きする**。インストーラーはチェックボックスの画面を見せたときだけ渡す
//     （サイレントのインストール・保守では渡さない）ので、利用者がその画面で選んだ値をそのまま書く
//   - config.json が無ければ、先にプラグイン自身に雛形を作らせる（setPluginLanguages と同じ理由。
//     キーだけの config.json を先に書くと、説明とデフォルト値の入った雛形が二度と作られない）
//   - 失敗しても setup は止めない（そのプラグインは雛形か今の設定のまま）。理由は out に出す
func setPluginArchiveSources(ctx context.Context, userDir string, userID string, bundled []bundledPlugin, names []string, enabled bool, lang string, initConfig initPluginConfigFunc, printConfig printPluginConfigFunc, out io.Writer) {
	value := pluginArchiveSourcesOff
	if enabled {
		value = pluginArchiveSourcesOn
	}
	for _, name := range names {
		plugin, ok := bundledPluginNamed(bundled, name)
		if !ok {
			continue
		}
		pluginDir := filepath.Join(userDir, name)
		execPath := filepath.Join(pluginDir, plugin.ExecutableFile)
		written, err := setPluginArchiveSourcesOne(ctx, execPath, pluginDir, userID, enabled, lang, initConfig, printConfig)
		switch {
		case err != nil:
			fmt.Fprintf(out, "archive_sources: %s: %v\n", name, err)
		case written:
			fmt.Fprintf(out, "archive_sources: %s: %s\n", name, value)
		default:
			fmt.Fprintf(out, "archive_sources: %s: not supported\n", name)
		}
	}
}

// setPluginArchiveSourcesOne は1本ぶん。書いたら true、対応していなければ false。
func setPluginArchiveSourcesOne(ctx context.Context, execPath string, pluginDir string, userID string, enabled bool, lang string, initConfig initPluginConfigFunc, printConfig printPluginConfigFunc) (bool, error) {
	defaults, err := printConfig(ctx, execPath)
	if err != nil {
		return false, err
	}
	if _, supported := defaults[sdk.ConfigKeyArchiveSources]; !supported {
		return false, nil
	}
	if err := initConfig(ctx, execPath, pluginDir, userID, lang); err != nil {
		return false, err
	}
	cfg, err := sdk.LoadConfig(pluginDir)
	if err != nil {
		return false, err
	}
	if cfg == nil {
		return false, fmt.Errorf("config.json がありません")
	}
	cfg[sdk.ConfigKeyArchiveSources] = enabled
	if err := sdk.SaveConfig(pluginDir, cfg); err != nil {
		return false, err
	}
	return true, nil
}

// bundledPluginNamed は同梱プラグインの一覧から名前で1本を探す。
func bundledPluginNamed(bundled []bundledPlugin, name string) (bundledPlugin, bool) {
	for _, plugin := range bundled {
		if plugin.Name == name {
			return plugin, true
		}
	}
	return bundledPlugin{}, false
}

// runPluginPrintConfig はプラグインを --gkill-print-config 付きで単独起動し、デフォルトの config.json を読む。
// このフラグを持たないプラグインは sdk.Run の flag.Parse で exit 2 になるので、失敗として返す（書かない）。
func runPluginPrintConfig(ctx context.Context, execPath string) (sdk.Config, error) {
	cmd := exec.CommandContext(ctx, execPath, "--gkill-print-config")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("デフォルトの config.json を読めませんでした（%w）: %s", err, strings.TrimSpace(stderr.String()))
	}
	var cfg sdk.Config
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		return nil, fmt.Errorf("デフォルトの config.json を読めませんでした（--gkill-print-config の出力が JSON でない）: %w", err)
	}
	return cfg, nil
}
