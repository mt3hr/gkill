package reps

// PlainOpen のエラー型で分岐しない理由（型が OS で違い Linux だけ正しく動かなかった）:
// documents/adr/0208-git-repo-detect-by-os-stat.md

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// ErrNotGitRepository は、指定パスがgitリポジトリでないことを表します。
// git_commit_logのrep設定は `$HOME/Git/*` のようなglobで書かれ、
// 展開先にgitリポジトリでないディレクトリやファイルが混ざるのは異常ではないため、
// 呼び出し側はこのエラーを「そのrepだけスキップ」として扱ってください。
var ErrNotGitRepository = git.ErrRepositoryNotExists

type gitCommitLogRepositoryLocalImpl struct {
	gitrep                 *git.Repository
	filename               string
	m                      sync.RWMutex
	lastHeadHashes         map[string]string
	lastUpdateCacheChanged bool

	// refsVersion は、最新版アドレスを集め直すべきときに増える（latest_data_address_collection.go）。
	// ref が動いたときと、前に集めたときに読めなかったもの（unreadableHashes）が読めるようになったとき
	refsVersion atomic.Uint64

	// unreadableHashes は、最新版アドレスを前に集めたとき、ref かコミットの親が指しているのに読めなかったもの。
	// UpdateCache が、読めるようになったかを毎回確かめる
	unreadableHashesMutex sync.Mutex
	unreadableHashes      map[plumbing.Hash]struct{}
}

// NewGitRep は、reppathのgitリポジトリを読むGitCommitLogRepositoryを生成します。
//
// reppathがgitリポジトリでない場合はErrNotGitRepositoryを含むエラーを返します。
func NewGitRep(reppath string) (GitCommitLogRepository, error) {
	// **gitリポジトリは必ずディレクトリ。ファイルはここで除外する。**
	//
	// ファイルを渡すと go-git は `lstat <reppath>/.git` を試みるが、
	// その失敗の型が **OSで違う**:
	//   Windows … ErrRepositoryNotExists になる（判別できる）
	//   Linux   … ENOTDIR の *fs.PathError（"not a directory"）になり、
	//             ErrRepositoryNotExists を包まない
	// つまり Linux では下の %w で包んでも errors.Is(err, ErrNotGitRepository) が false になる。
	//
	// git_commit_log のrep設定は `$HOME/Git/*` のようなglobで、zglobは**ファイルも返す**。
	// 呼び出し側（gkill_dao_manager.go）は ErrNotGitRepository のときだけそのrepを
	// スキップし、それ以外は GetRepositories を丸ごと失敗させる。
	// したがってこの判定が漏れると、Gitフォルダに紛れたファイル1つ
	// （Git Bash の bash.exe.stackdump 等）で**そのユーザの全APIがERR000018になる**。
	// Windows では再現せず、Linux / Android のサーバ配布物でだけ起きる。
	if info, statErr := os.Stat(reppath); statErr == nil && !info.IsDir() {
		return nil, fmt.Errorf("error at open git repository %s: not a directory: %w", reppath, ErrNotGitRepository)
	}

	gitrep, err := git.PlainOpen(reppath)
	if err != nil && isGitExtensionRejected(err) {
		gitrep, err = openGitRepIgnoringWorktreeConfig(reppath, err)
	}
	if err != nil {
		// ErrNotGitRepositoryを判別できるよう%wで包む
		return nil, fmt.Errorf("error at open git repository %s: %w", reppath, err)
	}

	return &gitCommitLogRepositoryLocalImpl{
		gitrep:   gitrep,
		filename: reppath,
	}, nil
}
func (g *gitCommitLogRepositoryLocalImpl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {

	var err error
	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = g.UpdateCache(ctx)
		if err != nil {
			repName, _ := g.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	g.m.RLock()
	defer g.m.RUnlock()

	repName, err := g.GetRepName(ctx)
	if err != nil {
		return nil, err
	}

	// 判定OKであればKyouを作る
	kyous := map[string][]Kyou{}

	var logs object.CommitIter
	if canStartFromSpecifiedCommit(query) {
		logs, err = g.gitrep.Log(&git.LogOptions{From: plumbing.NewHash((query.IDs)[0])})
		if err != nil {
			// IDがこのリポジトリに無いだけでもLogはエラーを返すため、
			// 全件スキャンで切り分ける（該当なしならIDフィルタで自然に0件になる）
			logs, err = g.gitrep.Log(&git.LogOptions{All: true})
		}
	} else {
		logs, err = g.gitrep.Log(&git.LogOptions{All: true})
	}
	if err != nil {
		// 全件スキャンも失敗する場合はgitリポジトリ自体の障害
		return nil, fmt.Errorf("error at git log %s: %w", repName, err)
	}
	defer func() { logs.Close() }()

	timeFilter := buildCommitTimeFilter(query)
	ids := newQueryIDFilter(query)

loop:
	for commit, err := logs.Next(); commit != nil; commit, err = logs.Next() {
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			// 判定
			match := true

			// ID検索。IDs が非nilで空なら0件（SQL 側の GenerateFindSQLCommon と同じ意味）
			if ids != nil && !ids.matches(commit.Hash.String()) {
				continue
			}

			// 語も除外語も無ければ必ず一致するので、判定しない（空の一覧も「無い」に含む）
			if isWordFilterEnabled(query) {
				words := find_word.LowerWords(query.Words)
				notWords := find_word.LowerWords(query.NotWords)
				findWordText := findWordTextOfGitCommit(commit.Message)
				match = match && find_word.MatchLoweredWords(findWordText, findWordIDOf(query, commit.ID().String()), words, notWords, query.WordsAnd)
			}

			if !match {
				continue
			}

			// 日付範囲・時間帯・曜日の判定
			if !timeFilter.match(commit.Committer.When) {
				continue
			}

			kyou := Kyou{}
			kyou.IsDeleted = false
			kyou.ID = commit.Hash.String()
			kyou.RepName = repName
			kyou.RelatedTime = commit.Committer.When
			kyou.DataType = "git_commit_log"
			kyou.CreateTime = commit.Committer.When
			kyou.CreateApp = "git"
			kyou.CreateDevice = ""
			kyou.CreateUser = commit.Author.Name
			kyou.UpdateTime = commit.Committer.When
			kyou.UpdateApp = "git"
			kyou.UpdateDevice = ""
			kyou.UpdateUser = commit.Author.Name

			// 空スライスの事前確保はしない。存在しないキーへのappendはnilスライスに対して働くので
			// 結果は同じで、レコード1件につき1回の無駄な確保(実データで数十万回)が消える。
			// 同じ整理は dao/reps/repositories.go の集約側では既に済んでいる。
			kyous[kyou.ID] = append(kyous[kyou.ID], kyou)

			if len(query.IDs) == 1 {
				break loop
			}
		}
	}
	return kyous, nil
}

// canStartFromSpecifiedCommit は、履歴の先頭からではなく、IDs で指定された1件のコミットから読み始めてよいかを返す。
// 速いが、どのブランチからもたどれないコミットも返る（find.FindQuery.IsIDsNarrowedByTags を参照）。
func canStartFromSpecifiedCommit(query *find.FindQuery) bool {
	return len(query.IDs) == 1 && !query.IsIDsNarrowedByTags
}

// hasCommit は id のコミットがこのリポジトリに在るかを、履歴を歩かずに答える。
//
// Log(From: hash) はハッシュが無いだけでもエラーになり、呼び出し側は Log(All: true) の全件スキャンで
// 切り分けていた。archived プラグインのコミットや別リポジトリのハッシュを引かれるたびに
// 全履歴をデコードしていたので、先に packfile の索引で存在を確かめる（コミット数に比例しない）。
// ErrObjectNotFound 以外の失敗は「分からない」として true を返し、従来の Log 経路に任せる
// （Android 環境などで Log(From) が別の理由で失敗する想定を残す）。
// 経緯と実測: documents/adr/0221-git-cache-miss-does-not-fall-back-to-raw-walk.md
func (g *gitCommitLogRepositoryLocalImpl) hasCommit(id string) bool {
	_, err := g.gitrep.CommitObject(plumbing.NewHash(id))
	return commitLookupMayExist(err)
}

// commitLookupMayExist は CommitObject の結果から「このリポジトリに無い」と断定してよいかを返す。
// 断定できるのは ErrObjectNotFound だけ。それ以外のエラー（オブジェクトが読めない・破損している）は
// 断定できないので true を返し、従来どおり Log の経路に任せる（知らせずに 0 件にしない）。
func commitLookupMayExist(err error) bool {
	return !errors.Is(err, plumbing.ErrObjectNotFound)
}

func (g *gitCommitLogRepositoryLocalImpl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	g.m.RLock()
	defer g.m.RUnlock()

	var err error

	repName, err := g.GetRepName(ctx)
	if err != nil {
		return nil, err
	}

	// このリポジトリに無いハッシュはここで終わる（下の Log(All: true) は全履歴のデコードになる）
	if !g.hasCommit(id) {
		return nil, nil
	}

	// 判定OKであればKyouを作る
	var matchKyou *Kyou
	logs, err := g.gitrep.Log(&git.LogOptions{From: plumbing.NewHash(id)})
	if err != nil {
		// IDがこのリポジトリに無いだけでもLogはエラーを返すため、
		// 全件スキャンで切り分ける（該当なしならIDフィルタで自然にnilになる）
		logs, err = g.gitrep.Log(&git.LogOptions{All: true})
	}
	if err != nil {
		// 全件スキャンも失敗する場合はgitリポジトリ自体の障害
		return nil, fmt.Errorf("error at git log %s: %w", repName, err)
	}
	defer func() { logs.Close() }()
loop:
	for commit, err := logs.Next(); commit != nil; commit, err = logs.Next() {
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			// 判定
			if id != commit.Hash.String() {
				continue
			}

			kyou := Kyou{}
			kyou.IsDeleted = false
			kyou.ID = commit.Hash.String()
			kyou.RepName = repName
			kyou.RelatedTime = commit.Committer.When
			kyou.DataType = "git_commit_log"
			kyou.CreateTime = commit.Committer.When
			kyou.CreateApp = "git"
			kyou.CreateDevice = ""
			// FindKyous / GetGitCommitLog と同じく名前だけを入れる。fmt.Sprintf("%s", commit.Author) は
			// Signature.String() がポインタレシーバなので呼ばれず、「{名前 メール 時刻}」の構造体表記が入っていた。
			kyou.CreateUser = commit.Author.Name
			kyou.UpdateTime = commit.Committer.When
			kyou.UpdateApp = "git"
			kyou.UpdateDevice = ""
			kyou.UpdateUser = commit.Author.Name

			matchKyou = &kyou
			break loop
		}
	}
	return matchKyou, nil
}

func (g *gitCommitLogRepositoryLocalImpl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyou, err := g.GetKyou(ctx, id, nil)
	if err != nil {
		err = fmt.Errorf("error at get kyou histories git commit log repositories %s: %w", id, err)
		return nil, err
	}
	if kyou == nil {
		return nil, err
	}
	return []Kyou{*kyou}, nil
}

func (g *gitCommitLogRepositoryLocalImpl) GetPath(ctx context.Context, id string) (string, error) {
	return filepath.Abs(g.filename)
}

func (g *gitCommitLogRepositoryLocalImpl) UpdateCache(ctx context.Context) error {
	currentHeadHashes := map[string]string{}

	refs, err := g.gitrep.References()
	if err != nil {
		return fmt.Errorf("error at get references: %w", err)
	}
	defer refs.Close()

	err = refs.ForEach(func(ref *plumbing.Reference) error {
		if ref.Type() == plumbing.HashReference {
			currentHeadHashes[ref.Name().String()] = ref.Hash().String()
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("error at iterate references: %w", err)
	}

	// 前回と比較
	changed := false
	if len(currentHeadHashes) != len(g.lastHeadHashes) {
		changed = true
	} else {
		for name, hash := range currentHeadHashes {
			if g.lastHeadHashes[name] != hash {
				changed = true
				break
			}
		}
	}

	g.lastUpdateCacheChanged = changed
	if changed {
		g.lastHeadHashes = currentHeadHashes
	}
	if changed || g.isUnreadableHashArrived() {
		g.refsVersion.Add(1)
	}

	return nil
}

// latestDataAddressVersion は latestDataAddressVersioner の実装です。
// この rep の最新版アドレスは全コミットから作るので、ref が動いたときだけ変わります。
// 例外は、ref が先に届き、コミットのオブジェクトが後から届いたとき（.git をファイル同期で受け取っている途中など）です。
// 読めなかったコミットを GetLatestDataRepositoryAddress が覚えておき、読めるようになった回に UpdateCache が数を増やします。
func (g *gitCommitLogRepositoryLocalImpl) latestDataAddressVersion() uint64 {
	return g.refsVersion.Load()
}

func (g *gitCommitLogRepositoryLocalImpl) LastUpdateCacheChanged() bool {
	return g.lastUpdateCacheChanged
}

func (g *gitCommitLogRepositoryLocalImpl) GetRepName(ctx context.Context) (string, error) {
	return filepath.Base(g.filename), nil
}

func (g *gitCommitLogRepositoryLocalImpl) Close(ctx context.Context) error {
	return nil
}

func (g *gitCommitLogRepositoryLocalImpl) FindGitCommitLog(ctx context.Context, query *find.FindQuery) ([]GitCommitLog, error) {

	var err error

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = g.UpdateCache(ctx)
		if err != nil {
			repName, _ := g.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	timeFilter := buildCommitTimeFilter(query)
	ids := newQueryIDFilter(query)

	g.m.RLock()
	defer g.m.RUnlock()

	// Phase 1: フィルタに一致するコミットを収集（StatsContextなし）
	var matchedCommits []*object.Commit
	var logs object.CommitIter
	if canStartFromSpecifiedCommit(query) {
		logs, err = g.gitrep.Log(&git.LogOptions{From: plumbing.NewHash((query.IDs)[0])})
		if err != nil {
			// IDがこのリポジトリに無いだけでもLogはエラーを返すため、
			// 全件スキャンで切り分ける（該当なしならIDフィルタで自然に0件になる）
			logs, err = g.gitrep.Log(&git.LogOptions{All: true})
		}
	} else {
		logs, err = g.gitrep.Log(&git.LogOptions{All: true})
	}
	if err != nil {
		// 全件スキャンも失敗する場合はgitリポジトリ自体の障害
		repName, _ := g.GetRepName(ctx)
		return nil, fmt.Errorf("error at git log %s: %w", repName, err)
	}
	defer func() { logs.Close() }()
loop:
	for commit, err := logs.Next(); commit != nil; commit, err = logs.Next() {
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			// 判定
			match := true

			// ID検索。IDs が非nilで空なら0件（FindKyous と同じ）
			if ids != nil && !ids.matches(commit.Hash.String()) {
				continue
			}

			// 語も除外語も無ければ必ず一致するので、判定しない（空の一覧も「無い」に含む）
			if isWordFilterEnabled(query) {
				words := find_word.LowerWords(query.Words)
				notWords := find_word.LowerWords(query.NotWords)
				findWordText := findWordTextOfGitCommit(commit.Message)
				match = match && find_word.MatchLoweredWords(findWordText, findWordIDOf(query, commit.ID().String()), words, notWords, query.WordsAnd)
			}

			if !match {
				continue
			}

			// 日付範囲・時間帯・曜日の判定。FindKyous と同じ判定を通す
			if !timeFilter.match(commit.Committer.When) {
				continue
			}

			matchedCommits = append(matchedCommits, commit)

			if len(query.IDs) == 1 {
				break loop
			}
		}
	}

	// Phase 2: StatsContextを並列実行してGitCommitLogを構築
	return g.buildGitCommitLogsParallel(ctx, matchedCommits)
}

// FindGitCommitLogByIDs 指定されたIDのコミットだけをStatsContext付きで取得する（差分更新用）
func (g *gitCommitLogRepositoryLocalImpl) FindGitCommitLogByIDs(ctx context.Context, ids []string) ([]GitCommitLog, error) {
	g.m.RLock()
	defer g.m.RUnlock()

	if len(ids) == 0 {
		return nil, nil
	}

	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	// 全コミットをイテレートし、指定IDに一致するものだけ収集
	var matchedCommits []*object.Commit
	logs, err := g.gitrep.Log(&git.LogOptions{All: true})
	if err != nil {
		// 全件スキャンが失敗する場合はgitリポジトリ自体の障害
		repName, _ := g.GetRepName(ctx)
		return nil, fmt.Errorf("error at git log %s: %w", repName, err)
	}
	defer logs.Close()

	for commit, err := logs.Next(); commit != nil; commit, err = logs.Next() {
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		if idSet[commit.Hash.String()] {
			matchedCommits = append(matchedCommits, commit)
			delete(idSet, commit.Hash.String())
			if len(idSet) == 0 {
				break
			}
		}
	}

	// StatsContextを並列実行
	return g.buildGitCommitLogsParallel(ctx, matchedCommits)
}

// buildGitCommitLogsParallel コミットのStatsContextをワーカープールで並列実行してGitCommitLogスライスを構築する
func (g *gitCommitLogRepositoryLocalImpl) buildGitCommitLogsParallel(ctx context.Context, commits []*object.Commit) ([]GitCommitLog, error) {
	if len(commits) == 0 {
		return nil, nil
	}

	repName, _ := g.GetRepName(ctx)

	results := make([]GitCommitLog, len(commits))
	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup

	numWorkers := runtime.NumCPU()
	if numWorkers > len(commits) {
		numWorkers = len(commits)
	}
	sem := make(chan struct{}, numWorkers)

	for i, commit := range commits {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		wg.Add(1)
		go func(idx int, c *object.Commit) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			addition, deletion := 0, 0
			stats, err := c.StatsContext(ctx)
			if err != nil {
				errOnce.Do(func() {
					firstErr = fmt.Errorf("error at get stat from commit: %w", err)
				})
				return
			}
			for _, stat := range stats {
				addition += stat.Addition
				deletion += stat.Deletion
			}

			results[idx] = GitCommitLog{
				IsDeleted:     false,
				ID:            c.Hash.String(),
				RepName:       repName,
				RelatedTime:   c.Committer.When,
				DataType:      "git_commit_log",
				CreateTime:    c.Committer.When,
				CreateApp:     "git",
				CreateDevice:  "",
				CreateUser:    c.Author.Name,
				UpdateTime:    c.Committer.When,
				UpdateApp:     "git",
				UpdateDevice:  "",
				UpdateUser:    c.Author.Name,
				CommitMessage: c.Message,
				Addition:      addition,
				Deletion:      deletion,
			}
		}(i, commit)
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

func (g *gitCommitLogRepositoryLocalImpl) GetGitCommitLog(ctx context.Context, id string, updateTime *time.Time) (*GitCommitLog, error) {
	g.m.RLock()
	defer g.m.RUnlock()

	var err error

	repName, err := g.GetRepName(ctx)
	if err != nil {
		return nil, err
	}

	// このリポジトリに無いハッシュはここで終わる（下の Log(All: true) は全履歴のデコードになる）
	if !g.hasCommit(id) {
		return nil, nil
	}

	// 判定OKであればKyouを作る
	var matchGitCommitLog *GitCommitLog
	logs, err := g.gitrep.Log(&git.LogOptions{From: plumbing.NewHash(id)})
	if err != nil {
		// Log(From: hash) が失敗した場合（Android環境など）は Log(All: true) でフォールバック
		logs, err = g.gitrep.Log(&git.LogOptions{All: true})
		if err != nil {
			// 全件スキャンも失敗する場合はgitリポジトリ自体の障害
			return nil, fmt.Errorf("error at git log %s: %w", repName, err)
		}
	}
	defer func() { logs.Close() }()

loop:
	for commit, err := logs.Next(); commit != nil; commit, err = logs.Next() {
		if err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			// 判定
			match := false
			if id == commit.Hash.String() {
				match = true
			}
			if updateTime != nil && updateTime.Format(sqlite3impl.TimeLayout) != commit.Committer.When.Format(sqlite3impl.TimeLayout) {
				match = false
			}
			if !match {
				continue
			}

			addition, deletion := 0, 0
			stats, err := commit.StatsContext(ctx)
			if err != nil {
				err = fmt.Errorf("error at get stat from commit: %w", err)
				return nil, err
			}

			for _, stat := range stats {
				addition += stat.Addition
				deletion += stat.Deletion
			}

			gitCommitLog := &GitCommitLog{}
			gitCommitLog.IsDeleted = false
			gitCommitLog.ID = commit.Hash.String()
			gitCommitLog.RepName = repName
			gitCommitLog.RelatedTime = commit.Committer.When
			gitCommitLog.DataType = "git_commit_log"
			gitCommitLog.CreateTime = commit.Committer.When
			gitCommitLog.CreateApp = "git"
			gitCommitLog.CreateDevice = ""
			gitCommitLog.CreateUser = commit.Author.Name
			gitCommitLog.UpdateTime = commit.Committer.When
			gitCommitLog.UpdateApp = "git"
			gitCommitLog.UpdateDevice = ""
			gitCommitLog.UpdateUser = commit.Author.Name
			gitCommitLog.CommitMessage = commit.Message
			gitCommitLog.Addition = addition
			gitCommitLog.Deletion = deletion

			matchGitCommitLog = gitCommitLog
			break loop
		}
	}
	return matchGitCommitLog, nil
}

// GetLatestDataRepositoryAddress は、ref からたどれる全部のコミットのアドレスを返します。
//
// go-git の Log(All) は使いません。先に集めたコミットに当たるとその ref をたどるのをやめるので、返すコミットが、
// HEAD の指すブランチや ref を読む順番でも変わるからです。ref のハッシュが同じまま、ブランチを切り替えただけでも変わるので、
// 「ref が動いた回だけ集め直す」と取りこぼします。自分でたどれば、集まるものは「ref のハッシュ」と「読めるかどうか」だけで決まります。
//
// 読めないものは unreadableHashes に覚えます。ref だけが先に届き、コミットのオブジェクトが後から届くことがあるからです。
// ずっと読めないもの（指す先の無い ref や、浅いクローンの境目の親など）もあるので、読めないあいだは集め直しません。
func (g *gitCommitLogRepositoryLocalImpl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	g.m.RLock()
	defer g.m.RUnlock()

	repName, err := g.GetRepName(ctx)
	if err != nil {
		return nil, err
	}

	refs, err := g.gitrep.References()
	if err != nil {
		return nil, fmt.Errorf("error at get references %s: %w", repName, err)
	}
	defer refs.Close()
	hashes := []plumbing.Hash{}
	err = refs.ForEach(func(ref *plumbing.Reference) error {
		if ref.Type() == plumbing.HashReference {
			hashes = append(hashes, ref.Hash())
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("error at iterate references %s: %w", repName, err)
	}

	latestDataRepositoryAddresses := []gkill_cache.LatestDataRepositoryAddress{}
	visited, unreadableHashes := map[plumbing.Hash]struct{}{}, map[plumbing.Hash]struct{}{}
	for len(hashes) != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		hash := hashes[len(hashes)-1]
		hashes = hashes[:len(hashes)-1]
		if _, exist := visited[hash]; exist {
			continue
		}
		visited[hash] = struct{}{}

		encodedObject, err := g.gitrep.Storer.EncodedObject(plumbing.AnyObject, hash)
		if err != nil {
			unreadableHashes[hash] = struct{}{}
			continue
		}
		if encodedObject.Type() != plumbing.CommitObject {
			// 注釈付きタグの ref など。検索（Log）と同じく、その先はたどらない
			continue
		}
		commit, err := object.DecodeCommit(g.gitrep.Storer, encodedObject)
		if errors.Is(err, object.ErrMalformedCommit) {
			// 中身の形が正しくないコミット。何度読んでも同じなので、読めなかったものには入れない
			continue
		}
		if err != nil {
			unreadableHashes[hash] = struct{}{}
			continue
		}
		hashes = append(hashes, commit.ParentHashes...)
		latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, gkill_cache.LatestDataRepositoryAddress{
			IsDeleted:                false,
			TargetID:                 hash.String(),
			LatestDataRepositoryName: repName,
			DataUpdateTime:           commit.Committer.When,
		})
	}

	g.unreadableHashesMutex.Lock()
	defer g.unreadableHashesMutex.Unlock()
	g.unreadableHashes = unreadableHashes
	return latestDataRepositoryAddresses, nil
}

// isUnreadableHashArrived は、前に最新版アドレスを集めたときに読めなかったもののどれかが、読めるようになったかを返します。
func (g *gitCommitLogRepositoryLocalImpl) isUnreadableHashArrived() bool {
	g.unreadableHashesMutex.Lock()
	defer g.unreadableHashesMutex.Unlock()
	for hash := range g.unreadableHashes {
		// ファイルがあるかではなく、読めるかで判断する（書きかけのファイルを読めたことにしない）
		if _, err := g.gitrep.Storer.EncodedObject(plumbing.AnyObject, hash); err == nil {
			return true
		}
	}
	return false
}

func (g *gitCommitLogRepositoryLocalImpl) UnWrapTyped() ([]GitCommitLogRepository, error) {
	return []GitCommitLogRepository{g}, nil
}

func (g *gitCommitLogRepositoryLocalImpl) UnWrap() ([]Repository, error) {
	return []Repository{g}, nil
}

func buildPeriodOfTimeSeconds(query *find.FindQuery) (use bool, stOK bool, stSec int, etOK bool, etSec int) {
	if !query.HasPeriodOfTimeFilter() {
		return false, false, 0, false, 0
	}
	use = true

	// 秒の解釈（epoch か、その日の何秒目か）は find パッケージのアクセサが定義元:
	// documents/adr/0108-period-of-time-second-of-day.md
	stSec, stOK = query.PeriodStartSecondOfDay()
	etSec, etOK = query.PeriodEndSecondOfDay()
	return
}

// commitTimeFilter は「日付範囲 + 時間帯 + 曜日」の判定に必要な値を1回だけ計算して持つ。
//
// FindKyous と FindGitCommitLog が同じ規則で判定するために共有する。
// 以前は FindGitCommitLog がこの3つを一切適用しておらず、
// 同じインタフェースのキャッシュrep実装(GenerateFindSQLCommon を通す)と結果が食い違っていた。
type commitTimeFilter struct {
	useCalendar       bool
	calendarStartTime *time.Time
	calendarEndTime   *time.Time
	usePeriodOfTime   bool
	startOK           bool
	startSecond       int
	endOK             bool
	endSecond         int
	filterWeekdays    bool
	allowedWeekdays   [7]bool
}

// buildCommitTimeFilter はクエリから判定用の値を1回だけ組み立てる。
// コミット1件ごとに組み立て直すと全件スキャンのたびに同じ計算を繰り返すことになる。
func buildCommitTimeFilter(query *find.FindQuery) commitTimeFilter {
	filter := commitTimeFilter{
		useCalendar:       query.HasCalendarFilter(),
		calendarStartTime: query.CalendarStartTime,
		calendarEndTime:   query.CalendarEndTime,
	}
	filter.usePeriodOfTime, filter.startOK, filter.startSecond, filter.endOK, filter.endSecond = buildPeriodOfTimeSeconds(query)
	filter.filterWeekdays, filter.allowedWeekdays = buildAllowedWeekdays(query)
	return filter
}

// match はコミット1件ぶんの判定。
func (f commitTimeFilter) match(commitTime time.Time) bool {
	// SQL側(unixepoch >= / <=)と同じく両端を含む(以前は排他で境界ちょうどのコミットが除外されていた)
	if f.useCalendar {
		if f.calendarStartTime != nil && commitTime.Before(*f.calendarStartTime) {
			return false
		}
		if f.calendarEndTime != nil && commitTime.After(*f.calendarEndTime) {
			return false
		}
	}
	if f.usePeriodOfTime {
		if !matchPeriodOfTime(commitTime, f.startOK, f.startSecond, f.endOK, f.endSecond) {
			return false
		}
		if !matchWeekOfDays(commitTime, f.filterWeekdays, f.allowedWeekdays) {
			return false
		}
	}
	return true
}

// buildAllowedWeekdays は曜日フィルタの状態を作る。
//
// nil=曜日制限なし / 非nilの空=0件 / 全7曜日=制限なし。
// nil を len==0 や len!=7 の分岐へ進めると全件が消えるので、必ず nil を先に外すこと。
// 同じ取り決めを api/find_filter.go の sortAndTrimKyousMap と
// dao/sqlite3impl/sqlite3impl_util.go の generateFindSQLCommon も守っている。
func buildAllowedWeekdays(query *find.FindQuery) (filter bool, allowed [7]bool) {
	if query.PeriodOfTimeWeekOfDays == nil || len(query.PeriodOfTimeWeekOfDays) == 7 {
		return false, allowed
	}
	for _, weekday := range query.PeriodOfTimeWeekOfDays {
		if weekday >= find.SunDay && weekday <= find.SaturDay {
			allowed[weekday] = true
		}
	}
	return true, allowed
}

// matchWeekOfDays は t のローカル曜日が allowed に含まれるかを返す。
// filter が false なら曜日制限なしなので常に true。
func matchWeekOfDays(t time.Time, filter bool, allowed [7]bool) bool {
	if !filter {
		return true
	}
	weekday := int(t.In(time.Local).Weekday())
	if weekday < 0 || weekday >= len(allowed) {
		return false
	}
	return allowed[weekday]
}

func matchPeriodOfTime(t time.Time, stOK bool, stSec int, etOK bool, etSec int) bool {
	if !stOK && !etOK {
		return true
	}
	lt := t.In(time.Local)
	sec := lt.Hour()*3600 + lt.Minute()*60 + lt.Second()

	if stOK && etOK {
		if stSec <= etSec {
			// 通常: start <= time <= end
			return sec >= stSec && sec <= etSec
		}
		// 夜またぎ: time >= start OR time <= end
		return sec >= stSec || sec <= etSec
	}
	if stOK {
		return sec >= stSec
	}
	return sec <= etSec
}
