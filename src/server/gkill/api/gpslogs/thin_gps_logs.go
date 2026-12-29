package gpslogs

import (
	"math"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

const (
	metersPerLatitudeDegree = 111320.0
	// 初めに省く距離。GPS のぶれと同じくらいなので、線の形はほとんど変わらない
	initialThinDistanceMeters = 10.0
	// 地球を1周する距離（約4万km）より長い。ここまで広げれば両端しか残らない
	maxThinDistanceMeters = 1e8
)

// ThinGPSLogs は、時刻順に並んだ点を maxPoints 個以下に減らして返します。
//
// 地図に線を引くための間引きです。直前に残した点から近い点を省き、
// 収まるまで省く距離を2倍ずつ広げます。家や職場のように長くいた場所の点から先に減るので、
// 一定の個数おきに省くのと違い、移動した道の形が残ります。
//
// 最初と最後の点は必ず残します（呼び出し側は、両端の時刻を位置情報の期間として使います）。
// そのため maxPoints が1のときも2個返します。
// maxPoints が0以下のときと、もともと maxPoints 個以下のときは、受け取ったスライスをそのまま返します。
// 受け取ったスライスの中身は書き換えません（プラグインの rep は持っている列をそのまま返すため）。
func ThinGPSLogs(gpsLogs []reps.GPSLog, maxPoints int) []reps.GPSLog {
	if maxPoints <= 0 || len(gpsLogs) <= maxPoints || len(gpsLogs) <= 2 {
		return gpsLogs
	}
	maxPoints = max(maxPoints, 2)

	thinned := gpsLogs
	for distance := initialThinDistanceMeters; distance < maxThinDistanceMeters; distance *= 2 {
		// 前の回で残した点だけを見直す。毎回すべての点から選び直すより速い
		thinned = thinGPSLogsByDistance(thinned, distance)
		if len(thinned) <= maxPoints {
			return thinned
		}
	}
	return []reps.GPSLog{gpsLogs[0], gpsLogs[len(gpsLogs)-1]}
}

// thinGPSLogsByDistance は、直前に残した点から distance メートル以上離れた点と、両端の点だけを新しいスライスで返します。
func thinGPSLogsByDistance(gpsLogs []reps.GPSLog, distance float64) []reps.GPSLog {
	last := len(gpsLogs) - 1
	kept := []reps.GPSLog{gpsLogs[0]}
	for i := 1; i < last; i++ {
		if approximateDistanceMeters(kept[len(kept)-1], gpsLogs[i]) >= distance {
			kept = append(kept, gpsLogs[i])
		}
	}
	return append(kept, gpsLogs[last])
}

// approximateDistanceMeters は2点の距離の近似値です。省くかどうかを決めるだけなので、平面とみなした計算で足ります。
func approximateDistanceMeters(a reps.GPSLog, b reps.GPSLog) float64 {
	dy := (a.Latitude - b.Latitude) * metersPerLatitudeDegree
	dx := (a.Longitude - b.Longitude) * metersPerLatitudeDegree * math.Cos(a.Latitude*math.Pi/180)
	return math.Hypot(dx, dy)
}
