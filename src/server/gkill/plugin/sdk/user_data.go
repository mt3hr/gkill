package sdk

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// 取り込み元のデフォルトの場所。
//
// 同梱プラグインのデフォルトは、利用者ごとのデータのフォルダの下に置く:
//
//	$GKILL_USER_DATA/Twitter    … プラグインとインストーラーが、無ければ作る
//	$GKILL_USER_DATA/Twitter_*  … 利用者が日付などを付けて分けたフォルダ（作らない。無くても警告しない）
//
// $GKILL_USER_DATA は、その利用者の Kmemo.db などと同じフォルダ（デフォルトでは $GKILL_HOME/datas/〈利用者ID〉）。
// gkill がプラグインを起動するときに環境変数で渡す。1つの gkill に利用者が何人もいるので、
// gkill 自身の環境変数には入れない（ADR-0327）。

// UserDataEnv は利用者のデータのフォルダを渡す環境変数。gkill 側（dao/reps/plugin_process_env.go）と同じ綴りにすること。
const UserDataEnv = "GKILL_USER_DATA"

// ConfigKeySourceDirs は取り込み元を書く config.json のキー。
const ConfigKeySourceDirs = "source_dirs"

// UserDataSourceDirs は folder（"Twitter" など）を使うプラグインの、デフォルトの取り込み元の指定を返す。
// config.json に書くので、環境変数は展開しない。
func UserDataSourceDirs(folder string) []string {
	return []string{"$" + UserDataEnv + "/" + folder, "$" + UserDataEnv + "/" + folder + "_*"}
}

// setUserDataEnv は環境変数 GKILL_USER_DATA を決める。gkill が渡していれば、それをそのまま使う。
// 渡さない古い gkill や、手動で起動したときは $GKILL_HOME/datas/〈利用者ID〉 とみなす。
func setUserDataEnv(pluginDir string, userID string) {
	if os.Getenv(UserDataEnv) != "" {
		return
	}
	home := gkillHomeDir(pluginDir)
	if home == "" || !IsSafePathElement(userID) {
		return
	}
	if err := os.Setenv(UserDataEnv, filepath.Join(home, "datas", userID)); err != nil {
		LogWarn("could not set %s: %v", UserDataEnv, err)
	}
}

// expandSourceDir は指定の先頭の ~ と環境変数を展開する。
//
// GKILL_USER_DATA が分からないときは、書いたままにする（設定画面に「見つからない指定」として出る）。
// 空文字に展開すると "/Twitter" になり、ドライブの直下を読みに行ってしまう。
func expandSourceDir(value string) string {
	return ExpandHome(os.Expand(value, func(name string) string {
		if expanded := os.Getenv(name); expanded != "" || name != UserDataEnv {
			return expanded
		}
		return "$" + UserDataEnv
	}))
}

// isOptionalUserDataPattern は、一致するものが無くても警告しなくてよい指定かを返す。
// 「$GKILL_USER_DATA/Twitter_*」のように、名前の後ろに何かを付けたフォルダの指定で、
// 元の名前のフォルダ（Twitter）があるときだけ true。元のフォルダも無ければ、書き間違いかもしれないので警告を残す。
func isOptionalUserDataPattern(pattern string) bool {
	root := os.Getenv(UserDataEnv)
	base, found := strings.CutSuffix(filepath.Clean(pattern), "_*")
	if root == "" || !found || filepath.Dir(base) != filepath.Clean(root) {
		return false
	}
	info, err := os.Stat(base)
	return err == nil && info.IsDir()
}

// ensureDataFolder は取り込み元のデフォルトのフォルダを、無ければ作る。
// 取り込み元を別の場所にしている利用者には作らない（使わない空のフォルダができるだけなので）。
// フォルダのパスと、この設定が読む場所に入っているかを返す。
func ensureDataFolder(folder string, cfg Config) (string, bool, error) {
	root := os.Getenv(UserDataEnv)
	if folder == "" || root == "" {
		return "", false, nil
	}
	target := filepath.Join(root, folder)
	patterns := ParseSourcePatterns(cfg[ConfigKeySourceDirs])
	used := len(patterns) == 0 || slices.ContainsFunc(patterns, func(pattern string) bool { return filepath.Clean(pattern) == target })
	if !used {
		return target, false, nil
	}
	if err := os.MkdirAll(target, os.ModePerm); err != nil {
		return target, true, fmt.Errorf("error at create data folder %s: %w", target, err)
	}
	return target, true, nil
}

// DataFolderResult は単独モード（--gkill-prepare-data-folder）が stdout に書く JSON。
// gkill 側（main/common/setup_plugin_data_folder.go）が読む。
type DataFolderResult struct {
	// Name は説明の見出しに出す名前（Handler.RepName）。
	Name string `json:"name"`
	// Folder は取り込み元のフォルダ。データを自分で置く場所が無いプラグインは空。
	Folder string `json:"folder"`
	// Guide はデータの入れ方の説明（--gkill-language の言語。無ければ config.json の言語）。無ければ空。
	Guide string `json:"guide"`
}

// runPrepareDataFolder はデフォルトのフォルダを作り、データの入れ方を JSON で out に書く。成功なら true。
// lang は説明の言語（インストーラーの画面の言語）。空か対応外なら config.json の言語で書く。
func runPrepareDataFolder(h Handler, cfg Config, lang string, out io.Writer) bool {
	folder, used, err := ensureDataFolder(h.DataFolder, cfg)
	if err != nil {
		LogError("prepare data folder: %v", err)
		return false
	}
	if folder != "" && !used {
		// 取り込み元を変えている利用者には、変えた場所を案内する
		folder = strings.Join(ParseSourcePatterns(cfg[ConfigKeySourceDirs]), "\n")
	}
	result := DataFolderResult{Name: h.RepName, Folder: folder}
	if h.DataGuide != nil {
		if lang = NormalizeLanguage(lang); lang == "" {
			lang = LanguageOf(cfg)
		}
		result.Guide = h.DataGuide(lang)
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(result); err != nil {
		LogError("prepare data folder: %v", err)
		return false
	}
	return true
}
