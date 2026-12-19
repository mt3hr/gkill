package reps

// extensions.worktreeConfig の立ったgitリポジトリを開くための回避。
//
// `git worktree add` の後に worktree ごとの設定（`.git/worktrees/<名前>/config.worktree`）を書くツールは、
// 本体の .git/config に `[extensions] worktreeConfig = true` を足す（Claude のデスクトップアプリの
// worktree がそうする）。go-git v5.19.4 の verifyExtensions は拡張名を小文字にしてから
// 大文字混じりの許可表（"worktreeConfig"）と比べるので、本来 repositoryformatversion 0 で
// 許される拡張なのに「未対応」として PlainOpen を失敗させる。そのリポジトリは rep の読み込み失敗として
// 切り離され、検索のたびに「〈rep名〉の読み込みに失敗しました」の警告が出る。
//
// worktreeConfig は「worktree ごとの config.worktree も読め」という指示で、オブジェクトや参照の形は
// 変えない。gkill は本体のコミット・参照を読むだけで worktree ごとの設定を使わないので、
// 設定を読む口でこの拡張だけを取り除いて開く。他の拡張（オブジェクト形式・参照の格納形式など、
// エラーを出さずに読むと誤った中身を返しうるもの）は取り除かず、今までどおり開けないまま切り離させる。
//
// 守るテストは git_commit_log_worktree_config_test.go。go-git が直ったら
// TestGoGitPlainOpenRejectsWorktreeConfigExtension が失敗するので、そのときこのファイルごと外す。

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// isGitExtensionRejected は、PlainOpen の失敗が .git/config の [extensions] を理由にしたものかを返す。
// go-git の判定用の特別な値で判定する（設定の文面だけで決まり、OS によって型が変わらない）。
func isGitExtensionRejected(err error) bool {
	return errors.Is(err, git.ErrUnsupportedExtensionRepositoryFormatVersion) ||
		errors.Is(err, git.ErrUnknownExtension)
}

// openGitRepIgnoringWorktreeConfig は、worktreeConfig を除いた設定で reppath を開き直す。
//
// 開き直せないとき（.git がディレクトリでない、worktreeConfig 以外の拡張も残っている等）は
// PlainOpen の元のエラー originalErr を返す。PlainOpen と同じく、.git のディレクトリを
// そのまま格納先にし、worktree は reppath に置く（commondir はたどらない。PlainOpen のデフォルトと同じ）。
func openGitRepIgnoringWorktreeConfig(reppath string, originalErr error) (*git.Repository, error) {
	absPath, err := filepath.Abs(reppath)
	if err != nil {
		return nil, originalErr
	}
	info, err := os.Stat(filepath.Join(absPath, git.GitDirName))
	if err != nil || !info.IsDir() {
		return nil, originalErr
	}

	worktreeFS := osfs.New(absPath)
	dotGitFS, err := worktreeFS.Chroot(git.GitDirName)
	if err != nil {
		return nil, originalErr
	}
	storage := &worktreeConfigIgnoringStorage{
		Storage: filesystem.NewStorage(dotGitFS, cache.NewObjectLRUDefault()),
	}
	gitrep, err := git.Open(storage, worktreeFS)
	if err != nil {
		return nil, errors.Join(originalErr, err)
	}
	return gitrep, nil
}

// worktreeConfigIgnoringStorage は、設定を読むときだけ extensions.worktreeConfig を取り除く格納先。
// それ以外の読み書きは包んだ filesystem.Storage にそのまま任せる。
type worktreeConfigIgnoringStorage struct {
	*filesystem.Storage
}

// Config は .git/config を読み、[extensions] から worktreeConfig を取り除いて返す。
// 取り除いた結果 [extensions] が空になったら節ごと消す（空の節も「拡張あり」と見なされないように）。
// filesystem.Storage の Config は呼ぶたびにファイルから作り直すので、書き換えても他へは波及しない。
func (s *worktreeConfigIgnoringStorage) Config() (*config.Config, error) {
	cfg, err := s.Storage.Config()
	if err != nil || cfg == nil || cfg.Raw == nil || !cfg.Raw.HasSection("extensions") {
		return cfg, err
	}
	extensions := cfg.Raw.Section("extensions")
	extensions.RemoveOption("worktreeConfig")
	if len(extensions.Options) == 0 && len(extensions.Subsections) == 0 {
		cfg.Raw.RemoveSection("extensions")
	}
	return cfg, nil
}
