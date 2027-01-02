package reps

import "time"

// GPSLogRange は、続けて検索条件に合った位置情報の、最初の点と最後の点の時刻です（両端を含む。点が1つなら同じ時刻）。
// 地図の線は、1つの範囲の中の点どうしだけをつなぎます。
type GPSLogRange struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
}

// NormalizeGPSLogPeriod は GPSLogRepository.GetGPSLogs の期間指定を正規化します。
//
// 仕様はインターフェースのdocコメントどおりで、
//   - 両方nilならそのまま (nil, nil) を返します（全件の意味）
//   - 片方だけnilなら残る一方と同じ時刻にします
//   - 逆順で渡されたら入れ替えます
//
// 返る値は引数とは別の実体なので、呼び出し元のポインタは書き換わりません。
// GPXディレクトリ実装・プラグインアダプタ・プラグイン本体の3箇所で
// 同じ判定を別の場所にもコピーして内容がずれるのを防ぐために切り出してあります。
func NormalizeGPSLogPeriod(startTime *time.Time, endTime *time.Time) (*time.Time, *time.Time) {
	if startTime == nil && endTime == nil {
		return nil, nil
	}
	if startTime == nil {
		startTime = endTime
	}
	if endTime == nil {
		endTime = startTime
	}
	start, end := *startTime, *endTime
	if start.After(end) {
		start, end = end, start
	}
	return &start, &end
}
