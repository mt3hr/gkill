package reps

// 編集前に読む: .claude/skills/gkill-plugin/SKILL.md（この領域で必ず守る条件）

import "os"

// PluginUserDataEnv はプラグインへ利用者のデータのフォルダを渡す環境変数。
// 取り込み元のデフォルト（$GKILL_USER_DATA/Twitter など）が使う。SDK の sdk.UserDataEnv と同じ綴りにすること。
//
// gkill 自身の環境変数には入れない。1つの gkill に利用者が何人もいるので、
// os.Setenv すると、ほかの利用者のプラグインが別の人のフォルダを読む（ADR-0327）。
const PluginUserDataEnv = "GKILL_USER_DATA"

// PluginProcessEnv はプラグインのプロセスに渡す環境変数。gkill の環境変数に、利用者のデータのフォルダを足したもの。
// userDataDir が空なら足さず、gkill の環境から同名の変数も取り除く（SDK が $GKILL_HOME/datas/〈利用者ID〉 とみなす）。
func PluginProcessEnv(userDataDir string) []string {
	// 同じ名前が2つあると、後ろにあるほうが使われる（os/exec の仕様）。空の値は SDK が「渡されていない」とみなす
	return append(os.Environ(), PluginUserDataEnv+"="+userDataDir)
}
