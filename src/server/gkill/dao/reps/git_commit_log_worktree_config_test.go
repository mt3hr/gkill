package reps

// extensions.worktreeConfig が立ったgitリポジトリを開けることのテスト。
//
// `git worktree add` の後に worktree ごとの設定（config.worktree）を書くツール
// （Claude のデスクトップアプリの worktree など）は、本体の .git/config に
// `[extensions] worktreeConfig = true` を足す。go-git v5.19.4 はこの拡張を
// 「未対応」として PlainOpen を失敗させるので、`$HOME/Git/*` に並んだ1本が
// rep の読み込み失敗として切り離され、検索のたびに「〈rep名〉の読み込みに失敗しました」
// の警告が出ていた。gkill はコミットログを読むだけで worktree ごとの設定を使わないので、
// この拡張だけは無視して開く。

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// newTempGitRepoWithExtensions は1コミットだけ入ったgitリポジトリを作り、
// .git/config の末尾に extensionsSection を書き足して、そのパスとコミットのハッシュを返す。
func newTempGitRepoWithExtensions(t *testing.T, extensionsSection string) (dir string, hash string) {
	t.Helper()

	// go-gitが開いたファイルがWindowsで残ると t.TempDir() の自動削除が失敗するので、
	// 自前で作って後片付けはbest-effortにする
	dir, err := os.MkdirTemp("", "gkill_git_worktree_config_test")
	if err != nil {
		t.Fatalf("os.MkdirTemp failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	gitRep, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("git.PlainInit failed: %v", err)
	}
	worktree, err := gitRep.Worktree()
	if err != nil {
		t.Fatalf("Worktree failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "first.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if _, err := worktree.Add("first.txt"); err != nil {
		t.Fatalf("worktree.Add failed: %v", err)
	}
	signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: testTime()}
	commitHash, err := worktree.Commit("commit first.txt", &git.CommitOptions{Author: signature, Committer: signature})
	if err != nil {
		t.Fatalf("worktree.Commit failed: %v", err)
	}

	configPath := filepath.Join(dir, ".git", "config")
	configFile, err := os.OpenFile(configPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open .git/config failed: %v", err)
	}
	if _, err := configFile.WriteString(extensionsSection); err != nil {
		_ = configFile.Close()
		t.Fatalf("append .git/config failed: %v", err)
	}
	if err := configFile.Close(); err != nil {
		t.Fatalf("close .git/config failed: %v", err)
	}
	return dir, commitHash.String()
}

// 前提の確認: go-git 単体では worktreeConfig の立ったリポジトリを開けない。
// go-git が対応したらこのテストが失敗するので、そのときは NewGitRep の回避を外してよい。
func TestGoGitPlainOpenRejectsWorktreeConfigExtension(t *testing.T) {
	dir, _ := newTempGitRepoWithExtensions(t, "[extensions]\n\tworktreeConfig = true\n")

	gitRep, err := git.PlainOpen(dir)
	if err == nil {
		_ = gitRep
		t.Fatalf("go-git が worktreeConfig を受け付けるようになった。NewGitRep の openGitRepIgnoringWorktreeConfig は不要になったので外すこと")
	}
}

// worktreeConfig が立っていても NewGitRep は開け、コミットが検索に出る。
func TestNewGitRepOpensRepositoryWithWorktreeConfigExtension(t *testing.T) {
	dir, hash := newTempGitRepoWithExtensions(t, "[extensions]\n\tworktreeConfig = true\n")

	rep, err := NewGitRep(dir)
	if err != nil {
		t.Fatalf("worktreeConfig の立ったリポジトリを開けなかった: %v", err)
	}
	t.Cleanup(func() { _ = rep.Close(context.Background()) })

	kyous, err := rep.FindKyous(context.Background(), &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	if len(kyous[hash]) != 1 {
		t.Fatalf("コミットが検索に出ない: got %v", kyous)
	}

	commitLog, err := rep.GetGitCommitLog(context.Background(), hash, nil)
	if err != nil {
		t.Fatalf("GetGitCommitLog failed: %v", err)
	}
	if commitLog == nil {
		t.Fatalf("GetGitCommitLog がコミットを返さない")
	}
}

// 無視するのは worktreeConfig だけ。他の未対応の拡張は今までどおり開けない
// （オブジェクトや参照の形を変える拡張をエラーを出さずに読むと、誤った中身を返しうる）。
func TestNewGitRepStillRejectsOtherUnknownExtensions(t *testing.T) {
	dir, _ := newTempGitRepoWithExtensions(t, "[extensions]\n\tworktreeConfig = true\n\tunknownForTest = true\n")

	rep, err := NewGitRep(dir)
	if err == nil {
		_ = rep.Close(context.Background())
		t.Fatalf("未知の拡張が残っているのに開けてしまった")
	}
	if errors.Is(err, ErrNotGitRepository) {
		t.Fatalf("未知の拡張は「gitリポジトリでない」ではない（スキップではなく切り離して警告すべき）: %v", err)
	}
}
