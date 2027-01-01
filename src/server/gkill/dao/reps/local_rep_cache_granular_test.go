package reps

// --cache_reps_local=true（本番の gkill_server はこれで動いている）のときに、
// ローカルキャッシュrepが「毎回コピーし直して毎回“変更あり”を返す」状態へ戻っていないかの回帰テスト。
//
// UpdateCache が
//
//	閉じる → os.Remove → os.Stat（消したので必ず失敗）→ 要コピー判定 → コピー → 開き直す
//
// の順で書かれていると、mtime+サイズの判定が意味を持たなくなり、
// LastUpdateCacheChanged() が常に true を返す。
// すると上位のキャッシュrepのフルリビルド抑止（db_file_change_detector.go）がまったく働かなくなり、
// 実データでは update_cache 1回が十数秒から分単位へ戻る。

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// useTempLocalRepCacheDir はローカルキャッシュの保存先をテスト用の一時ディレクトリへ向ける。
func useTempLocalRepCacheDir(t *testing.T) {
	t.Helper()
	orig := gkill_options.CacheDir
	gkill_options.CacheDir = t.TempDir()
	t.Cleanup(func() { gkill_options.CacheDir = orig })
}

// newLocalCachedTestDBFile は元DBファイルを1つ作って、そのパスを返す。
func newLocalCachedTestDBFile(t *testing.T, name string, create func(ctx context.Context, filename string) error) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), name)
	if err := create(context.Background(), filename); err != nil {
		t.Fatalf("failed to create source db %s: %v", name, err)
	}
	return filename
}

func TestLocalCachedReps_SkipRebuildWhenSourceUnchanged(t *testing.T) {
	type trackable interface {
		UpdateCache(ctx context.Context) error
		LastUpdateCacheChanged() bool
	}

	const userID = "localcacheuser"
	ctx := context.Background()

	cases := []struct {
		name string
		repo func(*testing.T) trackable
	}{
		{"kmemo", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "Kmemo.db", func(ctx context.Context, filename string) error {
				rep, err := NewKmemoRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewKmemoRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached kmemo rep: %v", err)
			}
			return rep
		}},
		{"tag", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "Tag.db", func(ctx context.Context, filename string) error {
				rep, err := NewTagRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewTagRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached tag rep: %v", err)
			}
			return rep
		}},
		{"text", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "Text.db", func(ctx context.Context, filename string) error {
				rep, err := NewTextRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewTextRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached text rep: %v", err)
			}
			return rep
		}},
		{"urlog", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "URLog.db", func(ctx context.Context, filename string) error {
				rep, err := NewURLogRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewURLogRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached urlog rep: %v", err)
			}
			return rep
		}},
		{"timeis", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "TimeIs.db", func(ctx context.Context, filename string) error {
				rep, err := NewTimeIsRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewTimeIsRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached timeis rep: %v", err)
			}
			return rep
		}},
		{"notification", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "Notification.db", func(ctx context.Context, filename string) error {
				rep, err := NewNotificationRepositorySQLite3Impl(ctx, filename, true)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewNotificationRepositorySQLite3ImplLocalCached(ctx, userID, filename, false)
			if err != nil {
				t.Fatalf("failed to create local cached notification rep: %v", err)
			}
			return rep
		}},
		{"rekyou", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "ReKyou.db", func(ctx context.Context, filename string) error {
				rep, err := NewReKyouRepositorySQLite3Impl(ctx, filename, true, nil)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewReKyouRepositorySQLite3ImplLocalCached(ctx, userID, filename, false, nil)
			if err != nil {
				t.Fatalf("failed to create local cached rekyou rep: %v", err)
			}
			return rep
		}},
		{"mirekyou", func(t *testing.T) trackable {
			filename := newLocalCachedTestDBFile(t, "MiReKyou.db", func(ctx context.Context, filename string) error {
				rep, err := NewMiReKyouRepositorySQLite3Impl(ctx, filename, true, nil)
				if err != nil {
					return err
				}
				return rep.Close(ctx)
			})
			rep, err := NewMiReKyouRepositorySQLite3ImplLocalCached(ctx, userID, filename, false, nil)
			if err != nil {
				t.Fatalf("failed to create local cached mirekyou rep: %v", err)
			}
			return rep
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useTempLocalRepCacheDir(t)
			repo := c.repo(t)

			// 起動直後は基準が無いので必ず「変更あり」＝キャッシュを構築させる
			if err := repo.UpdateCache(ctx); err != nil {
				t.Fatalf("UpdateCache failed: %v", err)
			}
			if !repo.LastUpdateCacheChanged() {
				t.Fatal("初回は「変更あり」であるべき（キャッシュが構築されなくなる）")
			}

			// 再構築成功を通知するまでは「変更あり」のまま（失敗した回を取りこぼさない）
			if err := repo.UpdateCache(ctx); err != nil {
				t.Fatalf("UpdateCache failed: %v", err)
			}
			if !repo.LastUpdateCacheChanged() {
				t.Fatal("commit前は「変更あり」のままであるべき（再構築に失敗しても古いキャッシュが残る）")
			}

			committer, ok := repo.(cacheRebuildCommitter)
			if !ok {
				t.Fatalf("%s のローカルキャッシュrepが cacheRebuildCommitter を実装していない（フルリビルドを飛ばせない）", c.name)
			}
			committer.CommitCacheRebuild()

			// 元DBが変わっていなければ「変更なし」＝コピーもフルリビルドも飛ばせる
			if err := repo.UpdateCache(ctx); err != nil {
				t.Fatalf("UpdateCache failed: %v", err)
			}
			if repo.LastUpdateCacheChanged() {
				t.Error("元DBが変わっていないのに「変更あり」（毎回コピー＋全rep分のフルリビルドに戻っている）")
			}
		})
	}
}

// TestLocalCachedRep_DetectsSourceChange は、元DBが変わったときはちゃんと取り込み直すことを確認する。
// 「変更なし」を返せるようにした副作用で更新を取りこぼしていないか、が本題。
func TestLocalCachedRep_DetectsSourceChange(t *testing.T) {
	ctx := context.Background()
	useTempLocalRepCacheDir(t)

	filename := newLocalCachedTestDBFile(t, "Kmemo.db", func(ctx context.Context, filename string) error {
		rep, err := NewKmemoRepositorySQLite3Impl(ctx, filename, true)
		if err != nil {
			return err
		}
		return rep.Close(ctx)
	})

	repo, err := NewKmemoRepositorySQLite3ImplLocalCached(ctx, "localcacheuser", filename, false)
	if err != nil {
		t.Fatalf("failed to create local cached kmemo rep: %v", err)
	}

	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	committer, ok := repo.(cacheRebuildCommitter)
	if !ok {
		t.Fatal("kmemo のローカルキャッシュrepが cacheRebuildCommitter を実装していない")
	}
	committer.CommitCacheRebuild()
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	if repo.LastUpdateCacheChanged() {
		t.Fatal("元DBが変わっていないのに「変更あり」")
	}

	// 元DBへ直接書き込む。
	// mtimeの分解能に依存しないよう、サイズが必ず変わるよう別接続から追記する。
	sourceRep, err := NewKmemoRepositorySQLite3Impl(ctx, filename, true)
	if err != nil {
		t.Fatalf("failed to reopen source kmemo rep: %v", err)
	}
	if err := sourceRep.AddKmemoInfo(ctx, makeKmemo("local-cached-change-001", "hello")); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}
	if err := sourceRep.Close(ctx); err != nil {
		t.Fatalf("failed to close source kmemo rep: %v", err)
	}

	stat, err := os.Stat(filename)
	if err != nil {
		t.Fatalf("failed to stat source db: %v", err)
	}
	if stat.Size() == 0 {
		t.Fatal("元DBが空のまま（テストの前提が崩れている）")
	}

	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	if !repo.LastUpdateCacheChanged() {
		t.Error("元DBが変わったのに「変更なし」（追記した記録が検索に出てこなくなる）")
	}

	kmemos, err := repo.FindKmemo(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindKmemo failed: %v", err)
	}
	found := false
	for _, kmemo := range kmemos {
		if kmemo.ID == "local-cached-change-001" {
			found = true
			break
		}
	}
	if !found {
		t.Error("元DBへ追記した記録がローカルキャッシュ経由で見えない（コピーが飛ばされている）")
	}
}

// TestRepostLocalCachedReps_KeepChangedUntilCopied は、ローカルコピーを更新できなかった回に、ほかの rep が変わったために
// 上位のキャッシュが作り直されても、「取り込み済み」にならないことを確かめる。
// なってしまうと、次の回にコピーできても、リポストの rep のどれかが次に変わるまで一覧に出ない。
func TestRepostLocalCachedReps_KeepChangedUntilCopied(t *testing.T) {
	for name, rep := range map[string]interface {
		LastUpdateCacheChanged() bool
		CommitCacheRebuild()
	}{
		"rekyou":   &reKyouRepositorySQLite3ImplLocalCached{cacheChange: &dbFileChangeDetector{}, skipRebuild: true},
		"mirekyou": &miReKyouRepositorySQLite3ImplLocalCached{cacheChange: &dbFileChangeDetector{}, skipRebuild: true},
	} {
		var cacheChange *dbFileChangeDetector
		var skipRebuild *bool
		switch rep := rep.(type) {
		case *reKyouRepositorySQLite3ImplLocalCached:
			cacheChange, skipRebuild = rep.cacheChange, &rep.skipRebuild
		case *miReKyouRepositorySQLite3ImplLocalCached:
			cacheChange, skipRebuild = rep.cacheChange, &rep.skipRebuild
		}
		filename := newLocalCachedTestDBFile(t, "Repost.db", func(_ context.Context, filename string) error {
			return os.WriteFile(filename, []byte("元DBの代わり"), 0o600)
		})
		cacheChange.refresh(filename)
		if rep.LastUpdateCacheChanged() {
			t.Errorf("%s: コピーを更新できなかった回は、古いコピーから作り直させない", name)
		}
		rep.CommitCacheRebuild()

		*skipRebuild = false
		cacheChange.refresh(filename)
		if !rep.LastUpdateCacheChanged() {
			t.Errorf("%s: コピーを更新できなかった回に、取り込み済みになっている", name)
		}
		rep.CommitCacheRebuild()
		cacheChange.refresh(filename)
		if rep.LastUpdateCacheChanged() {
			t.Errorf("%s: 取り込んだ後も「変更あり」のまま", name)
		}
	}
}

// TestRepostLocalCachedReps_UpdateCacheFollowsSource は、リポストとリポストタスクのローカルコピーの rep が、
// 元 DB の変更に気づくことと、コピーできなかった回の変更を次の回に取り込むことを、実際の UpdateCache で確かめる。
// ローカルコピーのほうの変化を見ると、元 DB が変わった回に「変更なし」と答え、同期されたリポストの反映が1回遅れる。
func TestRepostLocalCachedReps_UpdateCacheFollowsSource(t *testing.T) {
	type localCachedRep interface {
		UpdateCache(ctx context.Context) error
		LastUpdateCacheChanged() bool
		CommitCacheRebuild()
	}
	ctx := context.Background()
	tests := []struct {
		name string
		// open は、ローカルコピーの rep と、元 DB へバージョンを1つ足す関数と、コピーのファイル名を返す関数を作る。
		open func(t *testing.T, filename string) (localCachedRep, func(version int) error, func() string)
	}{
		{"rekyou", func(t *testing.T, filename string) (localCachedRep, func(version int) error, func() string) {
			source, err := NewReKyouRepositorySQLite3Impl(ctx, filename, true, nil)
			if err != nil {
				t.Fatalf("failed to create source rep: %v", err)
			}
			t.Cleanup(func() { _ = source.Close(ctx) })
			rep, err := NewReKyouRepositorySQLite3ImplLocalCached(ctx, "testuser", filename, false, nil)
			if err != nil {
				t.Fatalf("failed to create local cached rep: %v", err)
			}
			t.Cleanup(func() { _ = rep.Close(ctx) })
			localCached := rep.(*reKyouRepositorySQLite3ImplLocalCached)
			return localCached, func(version int) error {
				rekyou := makeReKyou("rekyou-1", "target")
				rekyou.UpdateTime = rekyou.UpdateTime.Add(time.Duration(version) * time.Hour)
				return source.AddReKyouInfo(ctx, rekyou)
			}, func() string { return localCached.localCacheDBFileName }
		}},
		{"mirekyou", func(t *testing.T, filename string) (localCachedRep, func(version int) error, func() string) {
			source, err := NewMiReKyouRepositorySQLite3Impl(ctx, filename, true, nil)
			if err != nil {
				t.Fatalf("failed to create source rep: %v", err)
			}
			t.Cleanup(func() { _ = source.Close(ctx) })
			rep, err := NewMiReKyouRepositorySQLite3ImplLocalCached(ctx, "testuser", filename, false, nil)
			if err != nil {
				t.Fatalf("failed to create local cached rep: %v", err)
			}
			t.Cleanup(func() { _ = rep.Close(ctx) })
			localCached := rep.(*miReKyouRepositorySQLite3ImplLocalCached)
			return localCached, func(version int) error {
				mirekyou := makeMiReKyou("mirekyou-1", "target")
				mirekyou.UpdateTime = mirekyou.UpdateTime.Add(time.Duration(version) * time.Hour)
				return source.AddMiReKyouInfo(ctx, mirekyou)
			}, func() string { return localCached.localCacheDBFileName }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempLocalRepCacheDir(t)
			filename := filepath.Join(t.TempDir(), "Repost.db")
			rep, addVersion, copyFileName := tt.open(t, filename)
			changeSource := func(version int) {
				t.Helper()
				if err := addVersion(version); err != nil {
					t.Fatalf("failed to add version %d: %v", version, err)
				}
				// ファイルの更新時刻の細かさに結果が左右されないように、はっきり新しくする
				modTime := time.Now().Add(time.Duration(version) * time.Hour)
				if err := os.Chtimes(filename, modTime, modTime); err != nil {
					t.Fatalf("os.Chtimes failed: %v", err)
				}
			}
			update := func(when string, want bool) {
				t.Helper()
				if err := rep.UpdateCache(ctx); err != nil {
					t.Fatalf("%s: UpdateCache failed: %v", when, err)
				}
				if got := rep.LastUpdateCacheChanged(); got != want {
					t.Errorf("%s: 変わったか = %v, want %v", when, got, want)
				}
			}

			update("最初の回", true)
			rep.CommitCacheRebuild()
			changeSource(1)
			update("元 DB が変わった回", true)
			rep.CommitCacheRebuild()
			update("取り込んだ後の回", false)

			if runtime.GOOS != "windows" {
				t.Skip("開いているファイルを消せるので、コピーできなかった回を作れない")
			}
			changeSource(2)
			held, err := os.Open(copyFileName())
			if err != nil {
				t.Fatalf("os.Open failed: %v", err)
			}
			update("コピーできなかった回", false)
			rep.CommitCacheRebuild()
			if err := held.Close(); err != nil {
				t.Fatalf("Close failed: %v", err)
			}
			update("コピーできた次の回", true)
		})
	}
}
