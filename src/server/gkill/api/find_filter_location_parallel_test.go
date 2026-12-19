package api

// 地図条件の GPS の読み込みを、本検索と並行に行うことの確認（startGPSLogLoadForMapFilter）。
//
// 以前は本検索・あとの絞り込みが終わってから filterLocationKyous が順番に読んでいた。
// GPS の点は検索結果に依らないので先に読み始めてよい。ここでは「並行に動いている」ことを毎回同じ結果になるように確かめる:
// スタブの GPS rep は「本検索の rep に入った」合図を待ち、スタブの本検索 rep は「GPS を読み始めた」合図を待つ。
// 順番に読む実装なら互いに待ち合って時間切れで失敗する。
// 地図条件の結果そのもの（実際の GPX と rep。キャッシュ ON/OFF）は gkill_server_api/get_kyous_map_filter_test.go。

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// handshakeTimeout は「並行なら即座に、順番に読むなら永遠に来ない」合図を待つ上限。
const handshakeTimeout = 5 * time.Second

// stubHandshakeGPSRep は読み込みの最初に「読み始めた」を通知し、「本検索に入った」を待ってから点を返す。
type stubHandshakeGPSRep struct {
	reps.GPSLogRepository
	gpsStarted   chan struct{}
	mainEntered  chan struct{}
	logs         []reps.GPSLog
	sawMainFirst bool
	calls        int
	mu           sync.Mutex
}

func (s *stubHandshakeGPSRep) load() []reps.GPSLog {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	close(s.gpsStarted)
	select {
	case <-s.mainEntered:
		s.mu.Lock()
		s.sawMainFirst = true
		s.mu.Unlock()
	case <-time.After(handshakeTimeout):
	}
	return s.logs
}

func (s *stubHandshakeGPSRep) GetAllGPSLogs(_ context.Context) ([]reps.GPSLog, error) {
	return s.load(), nil
}

func (s *stubHandshakeGPSRep) GetGPSLogs(_ context.Context, _ *time.Time, _ *time.Time) ([]reps.GPSLog, error) {
	return s.load(), nil
}

func TestFindKyous_MapFilterLoadsGPSInParallelWithMainSearch(t *testing.T) {
	ctx := context.Background()
	at := func(hour int) time.Time { return time.Date(2026, 9, 1, hour, 0, 0, 0, time.UTC) }
	latitude, longitude, radius := 35.0, 139.0, 300.0

	gpsRep := &stubHandshakeGPSRep{
		gpsStarted:  make(chan struct{}),
		mainEntered: make(chan struct{}),
		logs: []reps.GPSLog{
			{RelatedTime: at(9), Latitude: 35.1, Longitude: 139.1},
			{RelatedTime: at(10), Latitude: latitude, Longitude: longitude},
			{RelatedTime: at(11), Latitude: 35.1, Longitude: 139.1},
		},
	}
	gpsStartedBeforeMain := false
	mainRep := &stubKyouSearchRep{byQuery: func(q *find.FindQuery) map[string][]reps.Kyou {
		if q.IDs != nil {
			return map[string][]reps.Kyou{}
		}
		close(gpsRep.mainEntered)
		select {
		case <-gpsRep.gpsStarted:
			gpsStartedBeforeMain = true
		case <-time.After(handshakeTimeout):
		}
		return map[string][]reps.Kyou{
			"near": {{ID: "near", DataType: "kmemo", RelatedTime: at(10).Add(30 * time.Minute)}},
			"far":  {{ID: "far", DataType: "kmemo", RelatedTime: at(12)}},
		}
	}}

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			MapLatitude:    &latitude,
			MapLongitude:   &longitude,
			MapRadius:      &radius,
			OnlyLatestData: true,
		},
		Repositories: &reps.GkillRepositories{GPSLogReps: reps.GPSLogRepositories{gpsRep}},
		MatchReps:    map[string]reps.Repository{"stub-search-rep": mainRep},
		MatchTexts:   map[string]reps.Text{},
	}

	f := &FindFilter{}
	startGPSLogLoadForMapFilter(ctx, findCtx)
	if findCtx.gpsLogsForMapFilter == nil {
		t.Fatalf("地図条件があるのに GPS の読み込みを始めていない")
	}
	if _, err := f.findKyous(ctx, findCtx); err != nil {
		t.Fatalf("findKyous failed: %v", err)
	}
	if _, err := f.filterLocationKyous(ctx, findCtx); err != nil {
		t.Fatalf("filterLocationKyous failed: %v", err)
	}

	if !gpsStartedBeforeMain || !gpsRep.sawMainFirst {
		t.Errorf("GPS の読み込みと本検索が並行に走っていない（本検索の中で GPS 開始を見た=%v、GPS の中で本検索を見た=%v）",
			gpsStartedBeforeMain, gpsRep.sawMainFirst)
	}
	if gpsRep.calls != 1 {
		t.Errorf("GPS は1回だけ読むはず: %d回", gpsRep.calls)
	}
	if _, ok := findCtx.MatchKyousCurrent["near"]; !ok || len(findCtx.MatchKyousCurrent) != 1 {
		t.Errorf("圏内の区間の記録だけが残るはず: %v", findCtx.MatchKyousCurrent)
	}
}

// 読み込みを始めるのは、地図条件があり半径が正のときだけ（半径0以下は絞り込まない）。
func TestStartGPSLogLoadForMapFilter_OnlyWithPositiveRadius(t *testing.T) {
	latitude, longitude := 35.0, 139.0
	zero := 0.0
	positive := 300.0
	repositories := &reps.GkillRepositories{GPSLogReps: reps.GPSLogRepositories{}}

	cases := []struct {
		name  string
		query *find.FindQuery
		want  bool
	}{
		{name: "地図条件なし", query: &find.FindQuery{}, want: false},
		{name: "緯度経度だけ", query: &find.FindQuery{MapLatitude: &latitude, MapLongitude: &longitude}, want: false},
		{name: "半径0", query: &find.FindQuery{MapLatitude: &latitude, MapLongitude: &longitude, MapRadius: &zero}, want: false},
		{name: "半径が正", query: &find.FindQuery{MapLatitude: &latitude, MapLongitude: &longitude, MapRadius: &positive}, want: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			findCtx := &FindKyouContext{ParsedFindQuery: c.query, Repositories: repositories}
			startGPSLogLoadForMapFilter(context.Background(), findCtx)
			if got := findCtx.gpsLogsForMapFilter != nil; got != c.want {
				t.Errorf("読み込みを始めたか: got %v, want %v", got, c.want)
			}
			if findCtx.gpsLogsForMapFilter != nil {
				<-findCtx.gpsLogsForMapFilter
			}
		})
	}
}

// 読む期間の規則（開始だけ・開始と終了・それ以外は全日）は、切り出す前の filterLocationKyous と同じ。
func TestMapFilterGPSWindow(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	endOfDay := 23*time.Hour + 59*time.Minute + 59*time.Second

	t.Run("開始だけ", func(t *testing.T) {
		s, e, all := mapFilterGPSWindow(&find.FindQuery{CalendarStartTime: &start})
		if all || !s.Equal(start) || !e.Equal(start.Add(endOfDay)) {
			t.Errorf("開始日の終わりまでのはず: %v %v %v", s, e, all)
		}
	})
	t.Run("開始と終了", func(t *testing.T) {
		s, e, all := mapFilterGPSWindow(&find.FindQuery{CalendarStartTime: &start, CalendarEndTime: &end})
		if all || !s.Equal(start) || !e.Equal(end.Add(endOfDay)) {
			t.Errorf("終了日の終わりまでのはず: %v %v %v", s, e, all)
		}
	})
	t.Run("終了だけは全日", func(t *testing.T) {
		if _, _, all := mapFilterGPSWindow(&find.FindQuery{CalendarEndTime: &end}); !all {
			t.Errorf("終了だけは全日を読むはず")
		}
	})
	t.Run("期間なしは全日", func(t *testing.T) {
		if _, _, all := mapFilterGPSWindow(&find.FindQuery{}); !all {
			t.Errorf("期間なしは全日を読むはず")
		}
	})
}
