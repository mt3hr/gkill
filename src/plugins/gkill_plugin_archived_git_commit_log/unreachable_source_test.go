package main

import (
	"os"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/sdktest"
)

// 取り込み元が今は確かめられないとき（外付けのドライブを外しているなど）は行を残し、
// 本当に消えたときは次の構築で消す（ADR-0325）。

func TestUnpluggedArchiveKeepsCommits(t *testing.T) {
	c, pluginDir := newTestCache(t)
	drive := sdktest.NewDrive(t)
	drive.Mkdir("other") // ドライブが空だと、外れているのと見分けられない
	dir, local := drive.Mkdir("archive"), t.TempDir()
	zipPath, hashes := makeRepoZip(t, dir, "repo-alpha", twoCommits())
	localZip, _ := makeRepoZip(t, local, "repo-beta", []testCommit{
		{Message: "beta", When: testTimeUTC, Files: map[string]*string{"beta.txt": str("beta\n")}},
	})
	check := func(step string, wantAlpha int, wantTotal int, patterns ...string) {
		t.Helper()
		mustBuild(t, c, pluginDir, patterns...)
		commits := commitsByHash(t, c, pluginDir)
		alpha := 0
		for _, hash := range hashes {
			if commit, ok := commits[hash]; ok && commit.RepName == "repo-alpha" {
				alpha++
			}
		}
		if alpha != wantAlpha || len(commits) != wantTotal {
			t.Errorf("%s: repo-alpha のコミット = %d, 全体 = %d, want %d, %d", step, alpha, len(commits), wantAlpha, wantTotal)
		}
	}
	check("取り込んだ", 2, 3, dir, local)
	drive.Unplug()
	check("外した", 2, 3, dir, local)
	// ほかの zip の削除は、外している間も反映する。rep 名も決め直されて変わらない
	if err := os.Remove(localZip); err != nil {
		t.Fatal(err)
	}
	check("外したまま、手元の zip を消した", 2, 2, dir, local)
	check("外したまま、設定から外した", 0, 0, local)
	drive.Plug()
	check("つなぎ直した", 2, 2, dir, local)
	if err := os.Remove(zipPath); err != nil {
		t.Fatal(err)
	}
	check("zip を消した", 0, 0, dir, local)
}

// 読んでいる途中でドライブが外れたら、前回のコミットを残し、次の構築で読み直す
func TestArchiveReadFailureKeepsCommits(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	makeRepoZip(t, dir, "repo-alpha", twoCommits())
	mustBuild(t, c, pluginDir, dir)

	_, replaced := makeRepoZip(t, dir, "repo-alpha", []testCommit{
		{Message: "replaced", When: testTimeUTC, Files: map[string]*string{"new.txt": str("new\n")}},
	})
	restore := sdk.SetArchiveReadErrorForTesting(os.ErrClosed)
	mustBuild(t, c, pluginDir, dir)
	restore()
	if got := len(commitsByHash(t, c, pluginDir)); got != 2 {
		t.Errorf("読めなかったらコミットが変わった: %d 件, want 2", got)
	}
	mustBuild(t, c, pluginDir, dir)
	commits := commitsByHash(t, c, pluginDir)
	if _, ok := commits[replaced[0]]; !ok || len(commits) != 1 {
		t.Errorf("読めるようになったのに新しい中身に入れ替わらない: %v", commits)
	}
}
