package usecase

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// queueTestSearch は、待ち行列を通す検索1本。duration のあいだ実行していることにする。
type queueTestSearch struct {
	name     string
	userID   string
	query    *find.FindQuery
	duration time.Duration
}

// runQueueTestSearches は、searches を並びの順に1ミリ秒ずつずらして届け、始まった時刻と順番を返す。
// synctest の中で呼ぶ（時刻は本物の時計ではない）。
func runQueueTestSearches(t *testing.T, queue *kyouSearchQueue, searches []queueTestSearch) (startedAt map[string]time.Duration, order []string) {
	t.Helper()
	type started struct {
		name string
		at   time.Duration
	}
	begin := time.Now()
	startedCh := make(chan started, len(searches))
	var wg sync.WaitGroup
	for _, search := range searches {
		wg.Go(func() {
			done, err := queue.wait(t.Context(), search.userID, search.query)
			if err != nil {
				t.Errorf("%s: 順番を待てなかった: %v", search.name, err)
				return
			}
			startedCh <- started{search.name, time.Since(begin)}
			time.Sleep(search.duration)
			done()
		})
		synctest.Wait()
		time.Sleep(time.Millisecond)
	}
	wg.Wait()
	close(startedCh)
	startedAt = map[string]time.Duration{}
	for s := range startedCh {
		startedAt[s.name] = s.at
		order = append(order, s.name)
	}
	return startedAt, order
}

func heavyQuery() *find.FindQuery { return &find.FindQuery{} }

func TestKyouSearchQueueRunsHeavySearchesInOrderOfArrival(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const duration = 300 * time.Millisecond
		startedAt, order := runQueueTestSearches(t, &kyouSearchQueue{}, []queueTestSearch{
			{"1", "testuser", heavyQuery(), duration},
			{"2", "testuser", heavyQuery(), duration},
			{"3", "testuser", heavyQuery(), duration},
			{"4", "testuser", heavyQuery(), duration},
		})
		if want := []string{"1", "2", "3", "4"}; !slices.Equal(order, want) {
			t.Errorf("始まった順 = %v, 届いた順 = %v", order, want)
		}
		for i, name := range []string{"1", "2", "3", "4"} {
			if want := time.Duration(i) * duration; startedAt[name] != want {
				t.Errorf("%s 本目が始まった時刻 = %v, want %v", name, startedAt[name], want)
			}
		}
	})
}

func TestKyouSearchQueueDoesNotKeepOthersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		startedAt, _ := runQueueTestSearches(t, &kyouSearchQueue{}, []queueTestSearch{
			{"重い検索", "testuser", heavyQuery(), 500 * time.Millisecond},
			{"軽い検索", "testuser", &find.FindQuery{PlayingTime: &now}, time.Millisecond},
			{"ほかの利用者", "testuser2", heavyQuery(), time.Millisecond},
			{"次の重い検索", "testuser", heavyQuery(), time.Millisecond},
		})
		want := map[string]time.Duration{"重い検索": 0, "軽い検索": time.Millisecond, "ほかの利用者": 2 * time.Millisecond, "次の重い検索": 500 * time.Millisecond}
		for name, at := range want {
			if startedAt[name] != at {
				t.Errorf("%s が始まった時刻 = %v, want %v", name, startedAt[name], at)
			}
		}
	})
}

// 長い検索は、上限の時間が過ぎたら次へ渡す。渡した後に終わったとき、次の検索の順番まで空けてはいけない
// （空けると、2本目がまだ実行中なのに、3本目が始まる）。
func TestKyouSearchQueuePassesTurnOnceWhenSearchIsLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const long = maxKyouSearchTurn + 400*time.Millisecond
		startedAt, _ := runQueueTestSearches(t, &kyouSearchQueue{}, []queueTestSearch{
			{"1", "testuser", heavyQuery(), long}, // 1秒で次へ渡し、1.4秒に終わる
			{"2", "testuser", heavyQuery(), 700 * time.Millisecond},
			{"3", "testuser", heavyQuery(), 100 * time.Millisecond},
			{"4", "testuser", heavyQuery(), 100 * time.Millisecond},
		})
		want := map[string]time.Duration{"1": 0, "2": maxKyouSearchTurn, "3": maxKyouSearchTurn + 700*time.Millisecond, "4": maxKyouSearchTurn + 800*time.Millisecond}
		for name, at := range want {
			if startedAt[name] != at {
				t.Errorf("%s 本目が始まった時刻 = %v, want %v", name, startedAt[name], at)
			}
		}
	})
}

// 重い検索が何本も先に並んでいても、待つ時間の合計は上限まで。本数の分だけ待たせない。
func TestKyouSearchQueueLimitsTotalWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const long = time.Minute
		startedAt, _ := runQueueTestSearches(t, &kyouSearchQueue{}, []queueTestSearch{
			{"1", "testuser", heavyQuery(), long},
			{"2", "testuser", heavyQuery(), long},
			{"3", "testuser", heavyQuery(), long},
			{"4", "testuser", heavyQuery(), long},
			{"5", "testuser", heavyQuery(), long}, // 4ミリ秒に届く
		})
		if want := 4*time.Millisecond + maxKyouSearchWait; startedAt["5"] != want {
			t.Errorf("5 本目が始まった時刻 = %v, want %v", startedAt["5"], want)
		}
	})
}

// 列を検索し直すと、前の検索は待っているあいだに中断される。順番を取ったままにすると、後ろの検索が余分に待つ。
func TestKyouSearchQueueCanceledSearchLeavesQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &kyouSearchQueue{}
		done, err := queue.wait(t.Context(), "testuser", heavyQuery())
		if err != nil {
			t.Fatal(err)
		}
		begin := time.Now()

		ctx, cancel := context.WithCancel(t.Context())
		canceled := make(chan error, 1)
		go func() {
			_, err := queue.wait(ctx, "testuser", heavyQuery())
			canceled <- err
		}()
		synctest.Wait()
		next := make(chan time.Duration, 1)
		go func() {
			nextDone, err := queue.wait(t.Context(), "testuser", heavyQuery())
			if err != nil {
				t.Error(err)
				return
			}
			next <- time.Since(begin)
			nextDone()
		}()
		synctest.Wait()

		cancel()
		if err := <-canceled; !errors.Is(err, context.Canceled) {
			t.Errorf("中断した検索のエラー = %v, want context.Canceled", err)
		}
		time.Sleep(100 * time.Millisecond)
		done()
		if at := <-next; at != 100*time.Millisecond {
			t.Errorf("次の検索が始まった時刻 = %v, want 100ms（中断した検索が順番を取っている）", at)
		}
	})
}

// 画面の検索（GetKyous）が順番を待つことと、待っているあいだに中断されたら、検索せずに「中断」のエラーを返すこと。
// DAO が無いので、順番を待たずに検索すると panic する。
func TestGetKyousWaitsForTurnAndReportsCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := NewUsecaseContext(nil, &api.FindFilter{})
		done, err := uc.kyouSearchQueue.wait(t.Context(), "testuser", heavyQuery())
		if err != nil {
			t.Fatal(err)
		}
		defer done()

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(100*time.Millisecond, cancel)
		kyous, _, gkillErrors, err := uc.GetKyous(ctx, "testuser", "testdevice", "ja", heavyQuery())
		if err != nil || len(kyous) != 0 || len(gkillErrors) != 1 {
			t.Fatalf("kyous = %d 件, gkillErrors = %d 件, err = %v, want 0件・1件・nil", len(kyous), len(gkillErrors), err)
		}
		if got := gkillErrors[0]; got.ErrorCode != message.FindKyousError || message.ReasonOf(got.Cause) != message.ReasonCanceled {
			t.Errorf("エラー = %s（理由 %q）, want %s（理由 %q）", got.ErrorCode, message.ReasonOf(got.Cause), message.FindKyousError, message.ReasonCanceled)
		}
	})
}

// 検索の途中で panic しても（recoverMiddleware が500にして続ける）、次の検索がすぐ始まること。
func TestKyouSearchQueuePassesTurnWhenSearchPanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := NewUsecaseContext(nil, &api.FindFilter{})
		func() {
			defer func() {
				if recover() == nil {
					t.Error("DAO の無い検索が panic しなかった（このテストは panic する検索で確かめる）")
				}
			}()
			_, _, _ = uc.findKyousInTurn(t.Context(), "testuser", "testdevice", heavyQuery())
		}()
		begin := time.Now()
		done, err := uc.kyouSearchQueue.wait(t.Context(), "testuser", heavyQuery())
		if err != nil {
			t.Fatal(err)
		}
		done()
		if waited := time.Since(begin); waited != 0 {
			t.Errorf("panic した検索の後に %v 待った", waited)
		}
	})
}

func TestNeedsKyouSearchTurn(t *testing.T) {
	day := func(d int) *time.Time {
		at := time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC)
		return &at
	}
	period := func(from, to int) find.FindQuery {
		return find.FindQuery{CalendarStartTime: day(from), CalendarEndTime: day(to)}
	}
	tests := []struct {
		name  string
		query find.FindQuery
		want  bool
	}{
		{"条件なし", find.FindQuery{}, true},
		{"1か月", period(1, 31), true},
		{"開始だけ", find.FindQuery{CalendarStartTime: day(1)}, true},
		{"終了だけ", find.FindQuery{CalendarEndTime: day(1)}, true},
		{"3日ちょうど", period(1, 4), false},
		{"4日", period(1, 5), true},
		{"タスク", find.FindQuery{ForMi: true}, false},
		{"実行中の打刻", find.FindQuery{PlayingTime: day(1)}, false},
		{"ID の指定", find.FindQuery{IDs: []string{"kyou-1"}}, false},
		{"キャッシュの更新つき", find.FindQuery{UpdateCache: true}, false},
		{"組み合わせ: どれも短い", find.FindQuery{Or: []find.FindQuery{period(1, 2), period(3, 4)}}, false},
		{"組み合わせ: 1つだけ期間なし", find.FindQuery{Or: []find.FindQuery{period(1, 2), {Words: []string{"メモ"}}}}, true},
		{"組み合わせ: 全体を短い期間に絞る", find.FindQuery{And: []find.FindQuery{period(1, 2), {Words: []string{"メモ"}}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := needsKyouSearchTurn(&tt.query); got != tt.want {
				t.Errorf("needsKyouSearchTurn = %v, want %v", got, tt.want)
			}
			// メモリ上の DB を使わない設定では、どの検索も待たない
			gkill_options.IsCacheInMemory = false
			defer func() { gkill_options.IsCacheInMemory = true }()
			if needsKyouSearchTurn(&tt.query) {
				t.Error("メモリ上の DB を使わない設定なのに、順番を待つ")
			}
		})
	}
}
