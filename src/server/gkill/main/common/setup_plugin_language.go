package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md（この領域で必ず守る条件）

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// initPluginConfigFunc はプラグイン1本の config.json の雛形を置かせる（無ければ lang の説明で作る。あれば何もしない）。
type initPluginConfigFunc func(ctx context.Context, execPath string, pluginDir string, userID string, lang string) error

// setPluginLanguages は、setup が置いた同梱プラグインの config.json に language を書く。
//
//   - **language が既にあれば触らない**（再インストール・修復で、利用者が設定画面で選んだ言語を戻さない）。
//     空文字（OS の言語に合わせる）も「選んだ」とみなして残す
//   - config.json が無ければ、先にプラグイン自身に雛形を作らせてから書き足す（--gkill-init-config）。
//     language だけの config.json を先に書くと、説明とデフォルト値の入った雛形が二度と作られない。
//     雛形の説明も同じ言語で書かせる（--gkill-language）。設定画面は config.json をそのまま見せるので、
//     OS の言語で書かせると、日本語の Windows に英語で入れたとき英語の画面に日本語の説明が混ざる
//   - 失敗しても setup は止めない（そのプラグインは OS の言語で表示されるだけ）。理由は out に出す
func setPluginLanguages(ctx context.Context, userDir string, userID string, bundled []bundledPlugin, names []string, lang string, initConfig initPluginConfigFunc, out io.Writer) {
	for _, name := range names {
		index := -1
		for i, plugin := range bundled {
			if plugin.Name == name {
				index = i
				break
			}
		}
		if index < 0 {
			continue
		}
		pluginDir := filepath.Join(userDir, name)
		execPath := filepath.Join(pluginDir, bundled[index].ExecutableFile)
		changed, err := setPluginLanguageIfAbsent(ctx, execPath, pluginDir, userID, lang, initConfig)
		switch {
		case err != nil:
			fmt.Fprintf(out, "language: %s: %v\n", name, err)
		case changed:
			fmt.Fprintf(out, "language: %s: %s\n", name, lang)
		default:
			fmt.Fprintf(out, "language: %s: kept\n", name)
		}
	}
}

// setPluginLanguageIfAbsent は1本ぶん。書いたら true。
func setPluginLanguageIfAbsent(ctx context.Context, execPath string, pluginDir string, userID string, lang string, initConfig initPluginConfigFunc) (bool, error) {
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
	if _, ok := cfg[sdk.ConfigKeyLanguage]; ok {
		return false, nil
	}
	if err := sdk.SaveConfig(pluginDir, sdk.ApplyLanguage(cfg, lang)); err != nil {
		return false, err
	}
	return true, nil
}

// runPluginInitConfig はプラグインを --gkill-init-config 付きで単独起動し、雛形を置かせる（generate_plugin_cache と同じ型）。
// stdout の全文が sdk.InitConfigResultReady のときだけ成功。古い SDK のバイナリは未知のフラグで exit 2 になる。
func runPluginInitConfig(ctx context.Context, execPath string, pluginDir string, userID string, lang string) error {
	cmd := exec.CommandContext(ctx, execPath,
		"--gkill-plugin-dir", pluginDir,
		"--gkill-user-id", userID,
		"--gkill-init-config",
		"--gkill-language", lang,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if strings.TrimSpace(stdout.String()) == sdk.InitConfigResultReady && err == nil {
		return nil
	}
	detail := strings.TrimSpace(stderr.String())
	if err != nil {
		return fmt.Errorf("config.json の雛形を作れませんでした（%w）: %s", err, detail)
	}
	return fmt.Errorf("config.json の雛形を作れませんでした（--gkill-init-config に対応していないプラグイン）: %s", detail)
}
