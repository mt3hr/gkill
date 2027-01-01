package sdk

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// testBuilder は、1周に took だけかかるビルダと、各1周が始まった時刻（動かし始めてからの経過）。
type testBuilder struct {
	*BackgroundBuilder
	starts []time.Duration
}

// runBuilderTest は synctest の時計でビルダを動かす（実際には待たない）。
func runBuilderTest(t *testing.T, took time.Duration, test func(t *testing.T, b *testBuilder)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		var finished atomic.Bool
		b := &testBuilder{BackgroundBuilder: NewBackgroundBuilder()}
		b.EnsureStarted(func() {
			if finished.Load() {
				runtime.Goexit() // 本番ではプロセスと一緒に終わる。synctest は goroutine が残ると失敗する
			}
			b.starts = append(b.starts, time.Since(began))
			time.Sleep(took)
		})
		synctest.Wait()
		test(t, b)
		finished.Store(true)
		b.RunNow()
		time.Sleep(took + time.Second) // 動いている1周が終わるまで、時計を進める
	})
}

// wantStarts は after たった後に、1周が始まった時刻の一覧を比べる。
func (b *testBuilder) wantStarts(t *testing.T, after time.Duration, want ...time.Duration) {
	t.Helper()
	time.Sleep(after)
	synctest.Wait()
	if !slices.Equal(b.starts, want) {
		t.Errorf("1周が始まった時刻 = %v, want %v", b.starts, want)
	}
}

const testRunTook = 2 * time.Second

func TestBackgroundBuilder_KicksAreSpacedFromTheEndOfTheLastRun(t *testing.T) {
	runBuilderTest(t, testRunTook, func(t *testing.T, b *testBuilder) {
		b.EnsureStarted(func() { t.Error("2本目が動いた") })
		// 検索が続いても、前の1周の終わりから間隔が過ぎるまで始まらず、過ぎたら1回だけ始まる
		for range 100 {
			b.Kick()
			time.Sleep(50 * time.Millisecond)
		}
		second := testRunTook + builderRescanInterval
		b.wantStarts(t, 30*time.Second, 0, second)
		// しばらく頼まれていなければ、頼まれたらすぐに始まる
		b.Kick()
		b.wantStarts(t, time.Second, 0, second, 35*time.Second)
		// 1周の途中で頼まれた分も失われない（読み終えたフォルダに、後から置かれたかもしれない）
		b.Kick()
		b.wantStarts(t, 30*time.Second, 0, second, 35*time.Second, 35*time.Second+second)
	})
}

func TestBackgroundBuilder_RunsWithoutKick(t *testing.T) {
	runBuilderTest(t, testRunTook, func(t *testing.T, b *testBuilder) {
		b.wantStarts(t, 2*builderIdleInterval+time.Second, 0, builderIdleInterval, 2*builderIdleInterval)
	})
}

func TestBackgroundBuilder_RunNowDoesNotWait(t *testing.T) {
	runBuilderTest(t, testRunTook, func(t *testing.T, b *testBuilder) {
		// 1周の途中で頼まれたら、終わってすぐにもう1周する（途中の1周は、古い設定で始めたかもしれない）
		b.RunNow()
		b.wantStarts(t, 5*time.Second, 0, testRunTook)
		// 間隔を空けている途中
		b.RunNow()
		b.wantStarts(t, time.Minute, 0, testRunTook, 5*time.Second)
		// 何も動いていないとき
		b.RunNow()
		b.wantStarts(t, time.Second, 0, testRunTook, 5*time.Second, 65*time.Second)
	})
}

// TestBundledPluginsRescanAfterConfigSaved は、裏で取り込む同梱プラグインが、設定の保存を ConfigSaved で受けることを確かめる。
//
// PostConfig の中で始めると、config.json を書く前の古い設定で1周することがある。ConfigSaved を書き忘れると、
// 保存した設定が次の検索まで取り込まれない。どちらもエラーにならない。
// RunNow は待たずに始めるので、検索のハンドラから呼ぶと、検索のたびに元データを見に行く作りに戻る。
// fitbit とヘルスコネクトは1周が重いので、検索では Kick もしない。
func TestBundledPluginsRescanAfterConfigSaved(t *testing.T) {
	pluginsDir := filepath.Join("..", "..", "..", "..", "plugins")
	builders, err := filepath.Glob(filepath.Join(pluginsDir, "gkill_plugin_*", "builder.go"))
	if err != nil {
		t.Fatal(err)
	}
	configSaved := regexp.MustCompile(`(?m)^\s*ConfigSaved:\s+globalBuilder\.RunNow,`)
	startBuilder := regexp.MustCompile(`(?ms)^func startBuilder\(.*?^\}`)
	withoutKick := map[string]bool{"gkill_plugin_fitbit": true, "gkill_plugin_healthconnect": true}
	postConfig := regexp.MustCompile(`(?ms)^(\s*)PostConfig: func.*?^\s*return cfg, nil\r?\n\s*\},`)
	for _, builderPath := range builders {
		name := filepath.Base(filepath.Dir(builderPath))
		builder, err := os.ReadFile(builderPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(builder), "sdk.NewBackgroundBuilder()") {
			t.Errorf("%s: builder.go が sdk.BackgroundBuilder を使っていない（検索のたびに元データを見に行く作りに戻る）", name)
		}
		main, err := os.ReadFile(filepath.Join(filepath.Dir(builderPath), "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		if !configSaved.Match(main) {
			t.Errorf("%s: sdk.Handler に ConfigSaved: globalBuilder.RunNow が無い", name)
		}
		if n := strings.Count(string(builder)+string(main), ".RunNow"); n != 1 {
			t.Errorf("%s: RunNow を使うのは ConfigSaved の1か所だけにする: %d か所", name, n)
		}
		if body := startBuilder.FindString(string(builder) + "\n" + string(main)); body == "" {
			t.Errorf("%s: startBuilder が見つからない（形が変わったならこのテストを直す）", name)
		} else if kicks := strings.Contains(body, ".Kick()"); kicks == withoutKick[name] {
			t.Errorf("%s: 検索で Kick するかどうかが決まりと違う: Kick=%t", name, kicks)
		}
		if body := postConfig.Find(main); body == nil {
			t.Errorf("%s: PostConfig が見つからない（形が変わったならこのテストを直す）", name)
		} else if strings.Contains(string(body), "globalBuilder.") {
			t.Errorf("%s: PostConfig の中で取り込みを始めている", name)
		}
	}
	if len(builders) < 11 {
		t.Fatalf("スキャンしたプラグインが少なすぎる（スキャンが正しく動いていない）: %d", len(builders))
	}
}
