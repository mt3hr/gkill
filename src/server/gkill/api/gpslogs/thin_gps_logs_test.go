package gpslogs

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 1分おきに、緯度方向へ stepMeters ずつ進む点を作る。
func straightGPSLogs(count int, stepMeters float64) []reps.GPSLog {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	gpsLogs := make([]reps.GPSLog, 0, count)
	for i := range count {
		gpsLogs = append(gpsLogs, reps.GPSLog{
			RelatedTime: start.Add(time.Duration(i) * time.Minute),
			Latitude:    35.0 + float64(i)*stepMeters/metersPerLatitudeDegree,
			Longitude:   135.0,
		})
	}
	return gpsLogs
}

func TestThinGPSLogs_ReturnsAsIsWhenNotOverLimit(t *testing.T) {
	gpsLogs := straightGPSLogs(100, 1)
	for _, maxPoints := range []int{-1, 0, 100, 1000} {
		if got := ThinGPSLogs(gpsLogs, maxPoints); !slices.Equal(got, gpsLogs) {
			t.Errorf("maxPoints=%d: 減らさなくてよいのに %d 個になった", maxPoints, len(got))
		}
	}
	if got := ThinGPSLogs(nil, 10); len(got) != 0 {
		t.Errorf("0件のとき: got %d", len(got))
	}
}

func TestThinGPSLogs_KeepsLimitOrderAndBothEnds(t *testing.T) {
	gpsLogs := straightGPSLogs(10000, 7)
	original := slices.Clone(gpsLogs)
	for _, maxPoints := range []int{1, 2, 3, 50, 9999} {
		got := ThinGPSLogs(gpsLogs, maxPoints)
		if len(got) > max(maxPoints, 2) {
			t.Errorf("maxPoints=%d: 上限を超えて %d 個返した", maxPoints, len(got))
		}
		if got[0] != original[0] || got[len(got)-1] != original[len(original)-1] {
			t.Errorf("maxPoints=%d: 両端の点が残っていない（期間が短く見える）", maxPoints)
		}
		if !slices.IsSortedFunc(got, func(a, b reps.GPSLog) int { return a.RelatedTime.Compare(b.RelatedTime) }) {
			t.Errorf("maxPoints=%d: 時刻の順が変わった", maxPoints)
		}
	}
	if !slices.Equal(gpsLogs, original) {
		t.Error("受け取ったスライスを書き換えている")
	}
}

// 長くいた場所の点が大半でも、移動した道の点が残ること。一定の個数おきに省くと、短い移動は消える。
func TestThinGPSLogs_DropsStayBeforeMove(t *testing.T) {
	move := straightGPSLogs(100, 100)
	stay := make([]reps.GPSLog, 10000)
	for i := range stay {
		stay[i] = move[len(move)-1]
		stay[i].RelatedTime = stay[i].RelatedTime.Add(time.Duration(i+1) * time.Minute)
	}
	got := ThinGPSLogs(append(slices.Clone(move), stay...), 200)
	// 移動の100点と、最後の点
	if len(got) != len(move)+1 {
		t.Errorf("移動の点が減っているか、滞在の点が残っている: got %d, want %d", len(got), len(move)+1)
	}
}

// 距離を計算できない値が混ざっていても、終わらないループにならないこと。
func TestThinGPSLogs_FinishesWithInvalidPosition(t *testing.T) {
	gpsLogs := straightGPSLogs(100, 1)
	for i := range gpsLogs {
		if i%2 == 0 {
			gpsLogs[i].Latitude = math.Inf(1)
		}
	}
	if got := ThinGPSLogs(gpsLogs, 10); len(got) > 10 {
		t.Errorf("上限を超えて %d 個返した", len(got))
	}
}
