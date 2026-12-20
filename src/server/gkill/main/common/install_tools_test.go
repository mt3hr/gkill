package common

// install_tools の、コマンドとしての動作のテスト。入れる・探す・消す中身は external_tools のテストが見る。

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// isolateInstallToolsTest は、ホーム・PATH・フラグを一時的なものにする。
func isolateInstallToolsTest(t *testing.T) {
	t.Helper()
	isolateGkillOptionsForSkillsDirTest(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PREFIX", "")
	originalList, originalRemove, originalIgnorePath := installToolsList, installToolsRemove, installToolsIgnorePath
	t.Cleanup(func() {
		installToolsList, installToolsRemove, installToolsIgnorePath = originalList, originalRemove, originalIgnorePath
	})
	installToolsList, installToolsRemove, installToolsIgnorePath = false, false, false
}

// 保存先は --gkill_home_dir の下。環境変数 GKILL_HOME は使わない（サーバが使わないので、
// 採ると、サーバの見ない場所へ入れて「入れたのに使われない」になる）。
func TestInstallToolsHomeFollowsServer(t *testing.T) {
	isolateInstallToolsTest(t)
	home := t.TempDir()
	t.Setenv("GKILL_HOME", filepath.Join(t.TempDir(), "other"))
	gkill_options.GkillHomeDir = home

	if InstallToolsCmd.PersistentPreRun == nil {
		t.Fatal("PersistentPreRun が無い（親のものが走り、--list だけでホームにログとフォルダーを作る）")
	}
	InstallToolsCmd.PersistentPreRun(InstallToolsCmd, nil)
	if got, want := external_tools.ToolsDir(), filepath.Join(home, "tools"); got != want {
		t.Errorf("ToolsDir = %q, want %q", got, want)
	}
}

// --list は1件1行で出し、ホームには何も作らない（インストーラーが、入れる前の状態を見るために呼ぶ）。
func TestInstallToolsListDoesNotTouchHome(t *testing.T) {
	isolateInstallToolsTest(t)
	home := filepath.Join(t.TempDir(), "not_created")
	gkill_options.GkillHomeDir = home
	InstallToolsCmd.PersistentPreRun(InstallToolsCmd, nil)

	installToolsList = true
	out := &bytes.Buffer{}
	if err := runInstallTools(t.Context(), out, nil); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	// インストーラーはこの結果をそのまま並べるので、all に入らないものも出す
	if len(lines) != len(external_tools.PackageNames) || !strings.HasPrefix(lines[0], "tool=ffmpeg installed=0 source=none ") {
		t.Errorf("--list の出力がおかしい:\n%s", out)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--list だけでホームを作っている: %v", err)
	}
}

func TestInstallToolsRemoveWithoutInstallation(t *testing.T) {
	isolateInstallToolsTest(t)
	home := filepath.Join(t.TempDir(), "not_created")
	gkill_options.GkillHomeDir = home
	InstallToolsCmd.PersistentPreRun(InstallToolsCmd, nil)

	installToolsRemove = true
	if err := runInstallTools(t.Context(), &bytes.Buffer{}, []string{"ffmpeg"}); err != nil {
		t.Errorf("入れていないものを消して失敗している: %v", err)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("消すだけでホームを作っている: %v", err)
	}
}

func TestInstallToolsRejectsUnknownName(t *testing.T) {
	isolateInstallToolsTest(t)
	gkill_options.GkillHomeDir = t.TempDir()
	InstallToolsCmd.PersistentPreRun(InstallToolsCmd, nil)
	if err := runInstallTools(t.Context(), &bytes.Buffer{}, []string{"unknown"}); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("未対応の名前を受け付けている: %v", err)
	}
}

// 状態を見る・消す・入れるを一度に頼めないこと（どれが実行されたのか分からなくなる）。
func TestInstallToolsFlagsAreMutuallyExclusive(t *testing.T) {
	isolateInstallToolsTest(t)
	flags := InstallToolsCmd.Flags()
	t.Cleanup(func() {
		for _, name := range []string{"list", "remove", "ignore_path"} {
			flags.Lookup(name).Changed = false
		}
	})
	for _, name := range []string{"list", "remove"} {
		if err := flags.Set(name, "true"); err != nil {
			t.Fatal(err)
		}
	}
	if err := InstallToolsCmd.ValidateFlagGroups(); err == nil {
		t.Error("--list と --remove を同時に受け取っている")
	}
}
