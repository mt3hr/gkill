package reps

// gitリポジトリを直接読むrep(gitCommitLogRepositoryLocalImpl)のフィルタ判定のテスト。
//
// このrepはSQLを通さずGo側で1コミットずつ判定するので、
// SQL側(GenerateFindSQLCommon)と意味を手動で揃える必要がある。
// 揃っていないと「gitのrepだけ絞り込みが働かない」という形で表に出る。

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// newTempGitCommitLogRepo は2コミットだけ入ったgitリポジトリのrepと、
// その2コミットのハッシュ(古い順)を返す。
// フィルタが見るのは Committer.When なので、そこを固定時刻にする。
func newTempGitCommitLogRepo(t *testing.T) (rep GitCommitLogRepository, firstHash string, secondHash string) {
	t.Helper()

	// go-gitが開いたファイルがWindowsで残ると t.TempDir() の自動削除が失敗するので、
	// 自前で作って後片付けはbest-effortにする
	dir, err := os.MkdirTemp("", "gkill_git_commit_log_rep_test")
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

	commit := func(fileName string, when time.Time) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, fileName), []byte(fileName+"\n"), 0o600); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
		if _, err := worktree.Add(fileName); err != nil {
			t.Fatalf("worktree.Add failed: %v", err)
		}
		signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: when}
		hash, err := worktree.Commit("commit "+fileName, &git.CommitOptions{Author: signature, Committer: signature})
		if err != nil {
			t.Fatalf("worktree.Commit failed: %v", err)
		}
		return hash.String()
	}

	firstHash = commit("first.txt", gitCommitLogFirstTime())
	secondHash = commit("second.txt", gitCommitLogSecondTime())

	rep, err = NewGitRep(dir)
	if err != nil {
		t.Fatalf("NewGitRep failed: %v", err)
	}
	t.Cleanup(func() { _ = rep.Close(context.Background()) })
	return rep, firstHash, secondHash
}

// gitCommitLogFirstTime / gitCommitLogSecondTime は2コミットのコミット時刻。
func gitCommitLogFirstTime() time.Time  { return testTime() }
func gitCommitLogSecondTime() time.Time { return testTime().Add(2 * time.Hour) }

// countGitCommitLogKyous は FindKyous の戻り値のKyou総数を返す。
func countGitCommitLogKyous(kyous map[string][]Kyou) int {
	count := 0
	for _, kyousOfID := range kyous {
		count += len(kyousOfID)
	}
	return count
}

// IDsの意味をSQL側(GenerateFindSQLCommon)と揃える。
// nil=未使用(全件) / 非nil空=明示的な0件指定 / 指定あり=そのIDだけ。
// 以前は非nil空でループが回らず match=true のまま全コミットが返っていた。
func TestGitCommitLogLocalDirFindKyousIDsSemantics(t *testing.T) {
	rep, firstHash, _ := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	nilIDsKyous, err := rep.FindKyous(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindKyous(IDs=nil) failed: %v", err)
	}
	if got := countGitCommitLogKyous(nilIDsKyous); got != 2 {
		t.Errorf("IDs=nil は未使用なので全コミットが返るはず: got %d件", got)
	}

	emptyIDsKyous, err := rep.FindKyous(ctx, &find.FindQuery{IDs: []string{}})
	if err != nil {
		t.Fatalf("FindKyous(IDs=[]) failed: %v", err)
	}
	if got := countGitCommitLogKyous(emptyIDsKyous); got != 0 {
		t.Errorf("IDs=[] は明示的な0件指定なので1件も返してはいけない: got %d件", got)
	}

	oneIDKyous, err := rep.FindKyous(ctx, &find.FindQuery{IDs: []string{firstHash}})
	if err != nil {
		t.Fatalf("FindKyous(IDs=[hash]) failed: %v", err)
	}
	if got := countGitCommitLogKyous(oneIDKyous); got != 1 {
		t.Fatalf("指定した1コミットだけが返るはず: got %d件", got)
	}
	if len(oneIDKyous[firstHash]) != 1 {
		t.Errorf("指定したハッシュのKyouが返っていない: got %v", oneIDKyous)
	}
}

// どのブランチからもたどれなくなったコミットは、ID を指定した検索でだけ返す。
//
// タグで絞る検索は、タグの付け先を IDs に入れて調べる。付け先が1件だけのときに ID の指定と同じ近道を使うと、
// amend で消えたコミットに付いたタグの検索が、付け先の数によって0件になったり1件になったりする。
func TestGitCommitLogLocalDirFindKyous_CommitNotReachableFromBranches(t *testing.T) {
	ctx := context.Background()
	rep, firstHash, amendedHash := newTempGitCommitLogRepo(t)
	dir, err := rep.GetPath(ctx, "")
	if err != nil {
		t.Fatalf("GetPath failed: %v", err)
	}
	gitRep, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatalf("git.PlainOpen failed: %v", err)
	}
	worktree, err := gitRep.Worktree()
	if err != nil {
		t.Fatalf("Worktree failed: %v", err)
	}
	signature := &object.Signature{Name: "test_user", Email: "test_user@example.com", When: gitCommitLogSecondTime()}
	if _, err := worktree.Commit("amended", &git.CommitOptions{Amend: true, Author: signature, Committer: signature}); err != nil {
		t.Fatalf("amend failed: %v", err)
	}

	for _, tt := range []struct {
		name  string
		query find.FindQuery
		want  int
	}{
		{"ID を指定した", find.FindQuery{IDs: []string{amendedHash}}, 1},
		{"タグの付け先が、消えたコミットの1件", find.FindQuery{IDs: []string{amendedHash}, IsIDsNarrowedByTags: true}, 0},
		{"タグの付け先が、残っているコミットの1件", find.FindQuery{IDs: []string{firstHash}, IsIDsNarrowedByTags: true}, 1},
		{"タグの付け先が2件", find.FindQuery{IDs: []string{firstHash, amendedHash}, IsIDsNarrowedByTags: true}, 1},
	} {
		kyous, err := rep.FindKyous(ctx, &tt.query)
		if err != nil {
			t.Fatalf("%s: FindKyous failed: %v", tt.name, err)
		}
		if got := countGitCommitLogKyous(kyous); got != tt.want {
			t.Errorf("%s: %d件, want %d件", tt.name, got, tt.want)
		}
	}
}

// FindGitCommitLog も、IDs の意味は FindKyous と同じ。
//
// 非nil空のとき全コミットを返していたので、結果が0件の共有ページ（ログイン不要）を、git のキャッシュを
// 作っている間（この rep を直接読む）に開くと、共有していないコミットの中身が全部出ていた。
func TestGitCommitLogLocalDirFindGitCommitLogIDsSemantics(t *testing.T) {
	rep, firstHash, secondHash := newTempGitCommitLogRepo(t)
	const missingHash = "0123456789abcdef0123456789abcdef01234567"

	for _, tt := range []struct {
		name string
		ids  []string
		want []string
	}{
		{"nil は指定なし", nil, []string{firstHash, secondHash}},
		{"空の一覧は0件", []string{}, []string{}},
		{"1件", []string{firstHash}, []string{firstHash}},
		{"1件で、このリポジトリに無い", []string{missingHash}, []string{}},
		{"複数で、順番が違い、重なりと無いものを含む", []string{secondHash, missingHash, firstHash, secondHash}, []string{firstHash, secondHash}},
		{"複数で、当たるのは1件", []string{missingHash, "", secondHash}, []string{secondHash}},
		{"前方一致では当たらない", []string{firstHash[:7], secondHash[:39]}, []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			query := &find.FindQuery{IDs: tt.ids}
			slices.Sort(tt.want)

			commitLogs, err := rep.FindGitCommitLog(ctx, query)
			if err != nil {
				t.Fatalf("FindGitCommitLog failed: %v", err)
			}
			got := []string{}
			for _, commitLog := range commitLogs {
				got = append(got, commitLog.ID)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("FindGitCommitLog(IDs=%q) = %q, want %q", tt.ids, got, tt.want)
			}

			kyous, err := rep.FindKyous(ctx, query)
			if err != nil {
				t.Fatalf("FindKyous failed: %v", err)
			}
			if gotKyous := slices.Sorted(maps.Keys(kyous)); !slices.Equal(gotKyous, tt.want) {
				t.Errorf("FindKyous(IDs=%q) = %q, want %q", tt.ids, gotKyous, tt.want)
			}
		})
	}
}

// カレンダー範囲は両端を含む(SQL側のunixepoch >= / <= と同じ)。
// 以前は排他で、境界ちょうどのコミットが除外されていた。
func TestGitCommitLogLocalDirFindKyousCalendarRangeIncludesBothEnds(t *testing.T) {
	rep, firstHash, secondHash := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	firstTime := gitCommitLogFirstTime()
	secondTime := gitCommitLogSecondTime()

	// 両端がそれぞれのコミット時刻ちょうど。2件とも含まれる
	bothKyous, err := rep.FindKyous(ctx, makeCalendarFindQuery(firstTime, secondTime))
	if err != nil {
		t.Fatalf("FindKyous(両端ちょうど) failed: %v", err)
	}
	if got := countGitCommitLogKyous(bothKyous); got != 2 {
		t.Errorf("範囲の両端は含むはず: got %d件", got)
	}

	// startだけがコミット時刻ちょうど(幅ゼロ)。古い方だけが含まれる
	firstOnlyKyous, err := rep.FindKyous(ctx, makeCalendarFindQuery(firstTime, firstTime))
	if err != nil {
		t.Fatalf("FindKyous(古い方ちょうど) failed: %v", err)
	}
	if len(firstOnlyKyous[firstHash]) != 1 || countGitCommitLogKyous(firstOnlyKyous) != 1 {
		t.Errorf("開始=終了=古い方のコミット時刻なら古い方だけが返るはず: got %v", firstOnlyKyous)
	}

	// endだけがコミット時刻ちょうど(幅ゼロ)。新しい方だけが含まれる
	secondOnlyKyous, err := rep.FindKyous(ctx, makeCalendarFindQuery(secondTime, secondTime))
	if err != nil {
		t.Fatalf("FindKyous(新しい方ちょうど) failed: %v", err)
	}
	if len(secondOnlyKyous[secondHash]) != 1 || countGitCommitLogKyous(secondOnlyKyous) != 1 {
		t.Errorf("開始=終了=新しい方のコミット時刻なら新しい方だけが返るはず: got %v", secondOnlyKyous)
	}
}

// 時間帯を指定した検索で曜日フィルタが正しく働くことを確認する。
//
// PeriodOfTimeWeekOfDays の意味:
//
//	nil     = 曜日で絞らない（全件残る）
//	非nil空 = 0件指定（全部消える）
//	全7曜日 = 曜日で絞らない（全件残る）
//	部分指定 = 該当曜日のコミットだけ残る
//
// HasPeriodOfTimeFilter() は start/end のどちらかが非nilならtrueになるので、
// 時間帯だけ指定しても曜日の分岐へ入る。そこで nil を len==0 の分岐へ進めると
// 候補0個のループになって全コミットが捨てられ、「時間帯を指定しただけで
// gitのコミットが1件も返らない」という形で表に出る。必ず nil を先に外すこと。
// 同じ取り決めを api/find_filter.go と dao/sqlite3impl/sqlite3impl_util.go も守っている。
func TestGitCommitLogLocalDirFindKyousPeriodOfTimeWeekOfDays(t *testing.T) {
	rep, _, _ := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	// 時間帯は2コミットの当日1日ぶんを丸ごと覆う。こうすると曜日フィルタだけが働く。
	// 2コミットは2時間差なのでローカルタイムゾーンが何であれ同じ日に載る
	commitDay := gitCommitLogFirstTime().In(time.Local)
	dayStart := time.Date(commitDay.Year(), commitDay.Month(), commitDay.Day(), 0, 0, 0, 0, time.Local).Unix()
	dayEnd := time.Date(commitDay.Year(), commitDay.Month(), commitDay.Day(), 23, 59, 59, 0, time.Local).Unix()
	commitWeekOfDay := find.WeekOfDays(int(commitDay.Weekday()))

	allWeekOfDays := []find.WeekOfDays{find.SunDay, find.MonDay, find.TuesDay, find.WednesDay, find.ThursDay, find.FriDay, find.SaturDay}
	otherWeekOfDays := []find.WeekOfDays{}
	for _, weekOfDay := range allWeekOfDays {
		if weekOfDay != commitWeekOfDay {
			otherWeekOfDays = append(otherWeekOfDays, weekOfDay)
		}
	}

	for _, c := range []struct {
		name       string
		weekOfDays []find.WeekOfDays
		wantCount  int
	}{
		{name: "nilは曜日で絞らない", weekOfDays: nil, wantCount: 2},
		{name: "非nil空は0件指定", weekOfDays: []find.WeekOfDays{}, wantCount: 0},
		{name: "全7曜日は曜日で絞らない", weekOfDays: allWeekOfDays, wantCount: 2},
		{name: "コミット曜日を含む部分指定は残る", weekOfDays: []find.WeekOfDays{commitWeekOfDay}, wantCount: 2},
		{name: "コミット曜日を含まない部分指定は消える", weekOfDays: otherWeekOfDays, wantCount: 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			query := &find.FindQuery{
				PeriodOfTimeStartTimeSecond: &dayStart,
				PeriodOfTimeEndTimeSecond:   &dayEnd,
				PeriodOfTimeWeekOfDays:      c.weekOfDays,
			}

			kyous, err := rep.FindKyous(ctx, query)
			if err != nil {
				t.Fatalf("FindKyous failed: %v", err)
			}
			if got := countGitCommitLogKyous(kyous); got != c.wantCount {
				t.Errorf("FindKyous: got %d件, want %d件", got, c.wantCount)
			}

			// FindGitCommitLog は FindKyous と同じ判定を通すこと。
			// 揃っていないと、キャッシュrepを挟むかどうかで検索結果が変わる
			gitCommitLogs, err := rep.FindGitCommitLog(ctx, query)
			if err != nil {
				t.Fatalf("FindGitCommitLog failed: %v", err)
			}
			if got := len(gitCommitLogs); got != c.wantCount {
				t.Errorf("FindGitCommitLog: got %d件, want %d件", got, c.wantCount)
			}
		})
	}
}

// git_commit_logのrep設定は `$HOME/Git/*` のようなglobで書かれ、
// zglobはディレクトリだけでなくファイルも返すため、
// 展開先にgitリポジトリでないエントリが混ざるのは異常ではない。
// 呼び出し側がそれを「そのrepだけスキップ」と判断できるよう、
// NewGitRepはErrNotGitRepositoryを包んだエラーを返さなければならない。
// (これを包まない元のエラーに戻すとGetRepositories全体が失敗し、
// 対象ユーザの全APIがERR000018になって何もできなくなる)
func TestNewGitRepReturnsErrNotGitRepositoryForNonGitPath(t *testing.T) {
	dir, err := os.MkdirTemp("", "gkill_git_commit_log_not_a_repo_test")
	if err != nil {
		t.Fatalf("os.MkdirTemp failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// gitリポジトリでないファイル(Git Bashのクラッシュダンプ等が実際に混ざる)
	strayFile := filepath.Join(dir, "bash.exe.stackdump")
	if err := os.WriteFile(strayFile, []byte("stack trace\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// gitリポジトリでないディレクトリ
	strayDir := filepath.Join(dir, "not_a_git_repository")
	if err := os.MkdirAll(strayDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	for _, path := range []string{strayFile, strayDir, filepath.Join(dir, "not_exist")} {
		rep, err := NewGitRep(path)
		if err == nil {
			_ = rep.Close(context.Background())
			t.Errorf("gitリポジトリでない %s でエラーにならなかった", path)
			continue
		}
		if !errors.Is(err, ErrNotGitRepository) {
			t.Errorf("gitリポジトリでない %s のエラーはErrNotGitRepositoryを包むはず: got %v", path, err)
		}
	}
}

// 正しいgitリポジトリではErrNotGitRepositoryにならないこと。
// (常にErrNotGitRepository扱いにしてしまうと、全部スキップされて
// gitのコミットログが1件も出なくなるのに気づけない)
func TestNewGitRepSuccessForGitRepository(t *testing.T) {
	rep, _, _ := newTempGitCommitLogRepo(t)
	if rep == nil {
		t.Fatal("gitリポジトリなのにrepが生成されなかった")
	}
}

// 時間帯フィルタの秒値が「その日の何秒目か(0..86399)」でも「絶対epoch秒」でも同じ時間の範囲に
// 正規化されることを、gitのSQLを通らない経路(buildPeriodOfTimeSeconds)で確かめる。
// 解釈の定義元: find.NormalizeSecondOfDay / documents/adr/0108-period-of-time-second-of-day.md
func TestBuildPeriodOfTimeSecondsSecondOfDayInput(t *testing.T) {
	secOfDayStart := int64(9 * 3600)
	epochStart := time.Date(2026, 1, 1, 9, 0, 0, 0, time.Local).Unix()
	secOfDayEnd := int64(10 * 3600)
	epochEnd := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()

	for _, c := range []struct {
		name       string
		start, end int64
	}{
		{name: "その日の何秒目かの指定(MCPの仕様)", start: secOfDayStart, end: secOfDayEnd},
		{name: "epoch表現(Webの仕様)", start: epochStart, end: epochEnd},
	} {
		t.Run(c.name, func(t *testing.T) {
			query := &find.FindQuery{
				PeriodOfTimeStartTimeSecond: &c.start,
				PeriodOfTimeEndTimeSecond:   &c.end,
			}
			use, stOK, stSec, etOK, etSec := buildPeriodOfTimeSeconds(query)
			if !use || !stOK || !etOK {
				t.Fatalf("use=%v stOK=%v etOK=%v, want all true", use, stOK, etOK)
			}
			if stSec != 9*3600 || etSec != 10*3600 {
				t.Errorf("正規化後の範囲 = %d..%d, want %d..%d", stSec, etSec, 9*3600, 10*3600)
			}

			// 実際の判定でも境界（両端含む）が同じであること
			day := time.Date(2026, 8, 19, 0, 0, 0, 0, time.Local)
			for _, p := range []struct {
				at   time.Time
				want bool
			}{
				{at: day.Add(8*time.Hour + 59*time.Minute + 59*time.Second), want: false},
				{at: day.Add(9 * time.Hour), want: true},
				{at: day.Add(10 * time.Hour), want: true},
				{at: day.Add(10*time.Hour + 1*time.Second), want: false},
			} {
				if got := matchPeriodOfTime(p.at, stOK, stSec, etOK, etSec); got != p.want {
					t.Errorf("matchPeriodOfTime(%v) = %v, want %v", p.at.Format("15:04:05"), got, p.want)
				}
			}
		})
	}
}

// ワード検索は SQL 側（GenerateFindSQLCommon）と同じ規則で Go 側が判定する（find_word パッケージ）:
// 対象はコミットメッセージだけ（作者名・ファイル名は見ない）、ID（ハッシュ）は肯定語の前方一致だけ、
// 除外語は ID を見ない。git の rep だけ規則がずれると「短縮ハッシュで引けない」「-1 で消える」の形で出る。
func TestGitCommitLogLocalDirFindKyousWordFilter(t *testing.T) {
	rep, firstHash, secondHash := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	tests := []struct {
		name  string
		query *find.FindQuery
		want  []string
	}{
		{"本文の部分一致", &find.FindQuery{Words: []string{"second"}}, []string{secondHash}},
		{"大小無視", &find.FindQuery{Words: []string{"SECOND"}}, []string{secondHash}},
		{"OR は片方でも一致", &find.FindQuery{Words: []string{"first.txt", "second.txt"}}, []string{firstHash, secondHash}},
		{"AND は両方を含む行だけ（両方を含む行は無い）", &find.FindQuery{Words: []string{"first.txt", "second.txt"}, WordsAnd: true}, nil},
		{"除外語は本文で除外する", &find.FindQuery{NotWords: []string{"first"}}, []string{secondHash}},
		{"ID は短縮ハッシュの前方一致で引ける", &find.FindQuery{Words: []string{firstHash[:8]}}, []string{firstHash}},
		{"ID の途中の文字列では引けない", &find.FindQuery{Words: []string{firstHash[4:12]}}, nil},
		{"WordsSkipIDMatch なら ID の一致判定をしない", &find.FindQuery{Words: []string{firstHash[:8]}, WordsSkipIDMatch: true}, nil},
		{"除外語は ID を見ない", &find.FindQuery{NotWords: []string{firstHash[:8]}}, []string{firstHash, secondHash}},
		{"作者名は対象外", &find.FindQuery{Words: []string{"test_user"}}, nil},
		{"IDs との AND", &find.FindQuery{Words: []string{"commit"}, IDs: []string{secondHash}}, []string{secondHash}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kyous, err := rep.FindKyous(ctx, tt.query)
			if err != nil {
				t.Fatalf("FindKyous failed: %v", err)
			}
			got := make([]string, 0, len(kyous))
			for id := range kyous {
				got = append(got, id)
			}
			slices.Sort(got)
			want := slices.Clone(tt.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("FindKyous = %v, want %v", got, want)
			}

			// FindGitCommitLog（型別取得）も同じ判定を通る
			commitLogs, err := rep.FindGitCommitLog(ctx, tt.query)
			if err != nil {
				t.Fatalf("FindGitCommitLog failed: %v", err)
			}
			gotLogs := make([]string, 0, len(commitLogs))
			for _, commitLog := range commitLogs {
				gotLogs = append(gotLogs, commitLog.ID)
			}
			slices.Sort(gotLogs)
			if !slices.Equal(gotLogs, want) {
				t.Errorf("FindGitCommitLog = %v, want %v", gotLogs, want)
			}
		})
	}
}

// このリポジトリに無いハッシュは、履歴を歩かずに nil で返ること。
//
// Log(From: hash) は無いハッシュでもエラーになり、Log(All: true) の全件スキャンで切り分けていた。
// キャッシュ包装の外れ時フォールバックと合わさって、archived プラグインのコミットや
// 別リポジトリのハッシュを検索されるたびに全 leaf で全履歴をデコードしていた（ADR-0221）。
// 存在確認（hasCommit）は packfile の索引を引くだけで、ErrObjectNotFound のときだけ false になる。
func TestGitCommitLogLocalDirMissingHashReturnsNil(t *testing.T) {
	ctx := context.Background()
	rep, firstHash, _ := newTempGitCommitLogRepo(t)
	impl := rep.(*gitCommitLogRepositoryLocalImpl)

	if !impl.hasCommit(firstHash) {
		t.Fatalf("hasCommit(%s) = false, want true", firstHash)
	}
	found, err := rep.GetGitCommitLog(ctx, firstHash, nil)
	if err != nil {
		t.Fatalf("GetGitCommitLog(%s) error: %v", firstHash, err)
	}
	if found == nil || found.ID != firstHash {
		t.Fatalf("GetGitCommitLog(%s) = %v, want the commit", firstHash, found)
	}

	for _, id := range []string{
		"0123456789abcdef0123456789abcdef01234567", // 形は正しいがこのリポジトリに無い
		"not-a-commit-hash",                        // 別種別の ID（GkillRepositories.GetKyou は全 leaf へ配る）
		"",                                         // 空。Log(From: zero) は HEAD 起点の全件スキャンになる
	} {
		if impl.hasCommit(id) {
			t.Errorf("hasCommit(%q) = true, want false", id)
		}
		log, err := rep.GetGitCommitLog(ctx, id, nil)
		if err != nil {
			t.Fatalf("GetGitCommitLog(%q) error: %v", id, err)
		}
		if log != nil {
			t.Errorf("GetGitCommitLog(%q) = %v, want nil", id, log)
		}
		kyou, err := rep.GetKyou(ctx, id, nil)
		if err != nil {
			t.Fatalf("GetKyou(%q) error: %v", id, err)
		}
		if kyou != nil {
			t.Errorf("GetKyou(%q) = %v, want nil", id, kyou)
		}
		histories, err := rep.GetKyouHistories(ctx, id)
		if err != nil {
			t.Fatalf("GetKyouHistories(%q) error: %v", id, err)
		}
		if len(histories) != 0 {
			t.Errorf("GetKyouHistories(%q) len = %d, want 0", id, len(histories))
		}
	}
}

// hasCommit が「無い」と断定するのは ErrObjectNotFound（包んであっても）だけ。
// 読めない・破損しているなど別種のエラーでは断定せず、従来の Log の経路に任せる（知らせずに 0 件にしない）。
func TestCommitLookupMayExistOnlyTrustsObjectNotFound(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"nil (found)":          {err: nil, want: true},
		"ErrObjectNotFound":    {err: plumbing.ErrObjectNotFound, want: false},
		"wrapped not found":    {err: fmt.Errorf("lookup: %w", plumbing.ErrObjectNotFound), want: false},
		"other error (unsure)": {err: errors.New("packfile corrupted"), want: true},
	}
	for name, c := range cases {
		if got := commitLookupMayExist(c.err); got != c.want {
			t.Errorf("%s: commitLookupMayExist = %v, want %v", name, got, c.want)
		}
	}
}

// コミットログの作成者・更新者はどの読み取り関数でも author の名前だけ。
// GetKyou（と、それを呼ぶ GetKyouHistories）だけ fmt.Sprintf("%s", commit.Author) で、Signature.String() が
// ポインタレシーバのため呼ばれず「{名前 メール 時刻}」の構造体表記が入っていた（キャッシュ構築中・未構築で通る）。
func TestGitCommitLogLocalDirAuthorIsNameOnlyOnAllReads(t *testing.T) {
	rep, firstHash, _ := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	assertAuthor := func(t *testing.T, readName string, createUser, updateUser string) {
		t.Helper()
		if createUser != "test_user" || updateUser != "test_user" {
			t.Errorf("%s の create_user / update_user = %q / %q, want test_user / test_user", readName, createUser, updateUser)
		}
	}

	kyou, err := rep.GetKyou(ctx, firstHash, nil)
	if err != nil || kyou == nil {
		t.Fatalf("GetKyou failed: kyou=%v err=%v", kyou, err)
	}
	assertAuthor(t, "GetKyou", kyou.CreateUser, kyou.UpdateUser)

	histories, err := rep.GetKyouHistories(ctx, firstHash)
	if err != nil || len(histories) != 1 {
		t.Fatalf("GetKyouHistories failed: histories=%v err=%v", histories, err)
	}
	assertAuthor(t, "GetKyouHistories", histories[0].CreateUser, histories[0].UpdateUser)

	kyous, err := rep.FindKyous(ctx, &find.FindQuery{IDs: []string{firstHash}})
	if err != nil || len(kyous[firstHash]) != 1 {
		t.Fatalf("FindKyous failed: kyous=%v err=%v", kyous, err)
	}
	assertAuthor(t, "FindKyous", kyous[firstHash][0].CreateUser, kyous[firstHash][0].UpdateUser)

	gitCommitLog, err := rep.GetGitCommitLog(ctx, firstHash, nil)
	if err != nil || gitCommitLog == nil {
		t.Fatalf("GetGitCommitLog failed: log=%v err=%v", gitCommitLog, err)
	}
	assertAuthor(t, "GetGitCommitLog", gitCommitLog.CreateUser, gitCommitLog.UpdateUser)
}
