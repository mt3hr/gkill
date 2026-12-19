package reps

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/twpayne/go-gpx"
)

// maxCachedGPXPoints は、GPX のパース結果を表に持つ点の総数の上限（デフォルト値）。
// GPSLog は1点 40 バイト（time.Time 24 ＋ float64×2。コード由来）なので、上限いっぱいでおよそ 80 MB。
//
// 上限に達したら、新しいファイルは表に載せず読むたびにパースする（今までと同じで、速くならないだけ。結果は同じ）。
// 使っていないものから追い出す方式（LRU）は採らない: 期間の無い地図条件は全ファイルを順に読むので、
// 上限を超える量があると毎回すべてが入れ替わり、表が1回も使われなくなる。
//
// テストから小さくできるよう定数ではなく変数にしている。
var maxCachedGPXPoints = 2_000_000

// gpxFileCacheEntry は GPX ファイル1つのパース結果。サイズと更新時刻が同じあいだだけ使う。
type gpxFileCacheEntry struct {
	size    int64
	modTime time.Time
	logs    []GPSLog
}

// onGPXFileParsed はテストがパースした回数を数えるためのフック。本番では nil。
var onGPXFileParsed func(path string)

type gpsLogRepositoryDirectoryImpl struct {
	dirname string

	// gpxCache はファイルのパス → パース結果（readGPXFile）。
	// 地図条件の検索は GPX を毎回読み直していて、期間が無いと全ファイルをパースしていた。
	// rep の作り直し（reload_repositories）でインスタンスごと捨てられる。
	gpxCacheMu      sync.Mutex
	gpxCache        map[string]gpxFileCacheEntry
	gpxCachedPoints int
}

func NewGPXDirRep(dirname string) GPSLogRepository {
	return &gpsLogRepositoryDirectoryImpl{dirname: dirname}
}

func (g *gpsLogRepositoryDirectoryImpl) GetAllGPSLogs(ctx context.Context) ([]GPSLog, error) {
	gpsLogs := []GPSLog{}
	dirEntries, err := os.ReadDir(g.dirname)
	if err != nil {
		err = fmt.Errorf("error at get all gps logs:%w", err)
		return nil, err
	}
	seen := map[string]struct{}{}
	for _, dirEntry := range dirEntries {
		if dirEntry.Type().IsDir() {
			continue
		}
		fileInfo, err := dirEntry.Info()
		if err != nil {
			err = fmt.Errorf("error at get file info: %w", err)
			return nil, err
		}
		// 読むのは拡張子が.gpxのものだけ。部分一致にすると、書きかけの
		// yyyyMMdd.gpx.tmp のように隣へ置かれただけのファイルまで読み込んでしまう。
		if !strings.EqualFold(filepath.Ext(fileInfo.Name()), ".gpx") {
			continue
		}
		gpxFileName := filepath.Join(g.dirname, fileInfo.Name())
		seen[gpxFileName] = struct{}{}
		gpsLogsFromFile, err := g.readGPXFile(gpxFileName, fileInfo, g.gpxFileToGPSLogs)
		if err != nil {
			// 1ファイルの失敗でこのrepぶんをすべて失敗にしない。破損した1件のために
			// 隣に並ぶ数百日ぶんが返らなくなるほうが実害が大きい。
			slog.Log(ctx, gkill_log.Warn, "skip broken gpx file at get all gps logs", "file", gpxFileName, "error", fmt.Sprintf("%q", err))
			continue
		}
		gpsLogs = append(gpsLogs, gpsLogsFromFile...)
	}
	// 消えたファイルの分は表から捨てる（置いておくと上限の枠を使い続ける）
	g.forgetGPXFilesExcept(seen)
	return gpsLogs, nil
}

func (g *gpsLogRepositoryDirectoryImpl) GetGPSLogs(ctx context.Context, startTime *time.Time, endTime *time.Time) ([]GPSLog, error) {
	var err error
	gpsLogs := []GPSLog{}

	if startTime == nil && endTime == nil {
		gpsLogs, err = g.GetAllGPSLogs(ctx)
		if err != nil {
			repName, _ := g.GetRepName(ctx)
			err = fmt.Errorf("error at get all gps logs at %s: %w", repName, err)
			return nil, err
		}
	} else {
		// nil解決と逆順の入れ替えは NormalizeGPSLogPeriod に集約してある
		startTime, endTime = NormalizeGPSLogPeriod(startTime, endTime)

		// ファイル名をリストアップ
		dates := []string{}
		TimeLayout := "20060102"

		startDateMargin := startTime.Add(time.Hour * -24).Format(TimeLayout)
		endDateMargin := endTime.Add(time.Hour * 24).Format(TimeLayout)

		currentDate, err := time.Parse(TimeLayout, startDateMargin)
		if err != nil {
			err = fmt.Errorf("error at parse date at get gps logs %s: %w", currentDate, err)
			return nil, err
		}
		for {
			currentDateStr := currentDate.Format(TimeLayout)
			dates = append(dates, currentDateStr)
			if currentDateStr == endDateMargin {
				break
			}
			currentDate = currentDate.Add(time.Hour * 24)
		}

		// gpsLogs集約
		for _, date := range dates {
			gpxFileName, err := g.findGPXFileByDate(ctx, date)
			if err != nil {
				err = fmt.Errorf("failed to find gpx file by date %s. %w", date, err)
				return nil, err
			}

			fileInfo, err := os.Stat(gpxFileName)
			if err != nil {
				continue
			}
			matchGPSLogs, err := g.readGPXFile(gpxFileName, fileInfo, g.gpxFileToPoints)
			if err != nil {
				err = fmt.Errorf("error at gpx file to points %s: %w", gpxFileName, err)
				return nil, err
			}

			for _, gpslog := range matchGPSLogs {
				// 他の時刻フィルタと同じく両端を含む(以前は排他で境界ちょうどの点が除外されていた)
				if !gpslog.RelatedTime.Before(*startTime) && !gpslog.RelatedTime.After(*endTime) {
					gpsLogs = append(gpsLogs, gpslog)
				}
			}
		}
	}
	return gpsLogs, nil
}

func (g *gpsLogRepositoryDirectoryImpl) GetPath(ctx context.Context, id string) (string, error) {
	if id == "" {
		return g.dirname, nil
	}
	return filepath.Abs(g.dirname)
}

func (g *gpsLogRepositoryDirectoryImpl) GetRepName(ctx context.Context) (string, error) {
	return filepath.Base(g.dirname), nil
}

func (g *gpsLogRepositoryDirectoryImpl) UpdateCache(ctx context.Context) error {
	return nil
}

func (g *gpsLogRepositoryDirectoryImpl) gpxFileToGPSLogs(gpxfilename string) (gpsLogs []GPSLog, err error) {
	gpxFile, err := os.OpenFile(gpxfilename, os.O_RDONLY, os.ModePerm)
	if err != nil {
		err = fmt.Errorf("failed to open file %s. %w", gpxfilename, err)
		return nil, err
	}
	defer func() {
		err := gpxFile.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
		}
	}()

	gpxData, err := gpx.Read(gpxFile)
	if err != nil {
		err = fmt.Errorf("error in reading file %s. %w", gpxfilename, err)
		return nil, err
	}

	for _, trk := range gpxData.Trk {
		for _, trkseg := range trk.TrkSeg {
			for _, pt := range trkseg.TrkPt {
				gpsLog := GPSLog{}
				gpsLog.RelatedTime = pt.Time
				gpsLog.Longitude = pt.Lon
				gpsLog.Latitude = pt.Lat
				gpsLogs = append(gpsLogs, gpsLog)
			}
		}
	}
	return gpsLogs, nil
}

func (g *gpsLogRepositoryDirectoryImpl) findGPXFileByDate(ctx context.Context, date string) (filename string, err error) {
	parsedDate, err := time.Parse("20060102", date)
	if err != nil {
		err = fmt.Errorf("failed to parse time %s. %w", date, err)
		return "", err
	}
	filenameBase := parsedDate.Format("20060102.gpx")
	filename = filepath.Join(g.dirname, filenameBase)
	return filename, nil
}

func (g *gpsLogRepositoryDirectoryImpl) gpxFileToPoints(gpxfilename string) (gpsLogs []GPSLog, err error) {
	gpxFile, err := os.OpenFile(gpxfilename, os.O_RDONLY, os.ModePerm)
	if err != nil {
		err = fmt.Errorf("failed to open file %s. %w", gpxfilename, err)
		return nil, err
	}
	defer func() {
		err := gpxFile.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
		}
	}()

	gpxData, err := gpx.Read(gpxFile)
	if err != nil {
		err = fmt.Errorf("error in reading file %s. %w", gpxfilename, err)
		return nil, err
	}

	for _, trk := range gpxData.Trk {
		for _, trkseg := range trk.TrkSeg {
			for _, pt := range trkseg.TrkPt {
				gpsLog := GPSLog{}
				gpsLog.RelatedTime = pt.Time
				gpsLog.Longitude = pt.Lon
				gpsLog.Latitude = pt.Lat
				gpsLogs = append(gpsLogs, gpsLog)
			}
		}
	}
	return gpsLogs, nil
}

// readGPXFile は GPX ファイル1つの点を返す。サイズと更新時刻が表と同じなら、パースせずに表の結果を返す。
//
// **返す列は表の中身そのもの。呼び出し側は読むだけにする**（GetAllGPSLogs も GetGPSLogs も、
// 新しいスライスへ詰め直してから返すので、表の列が外へ出ることは無い）。
// 読んでいる最中に書き換えられたファイルは、次に見たときにサイズか更新時刻が変わっているので読み直される。
func (g *gpsLogRepositoryDirectoryImpl) readGPXFile(path string, info fs.FileInfo, parse func(string) ([]GPSLog, error)) ([]GPSLog, error) {
	size := info.Size()
	modTime := info.ModTime()

	g.gpxCacheMu.Lock()
	entry, ok := g.gpxCache[path]
	g.gpxCacheMu.Unlock()
	if ok && entry.size == size && entry.modTime.Equal(modTime) {
		return entry.logs, nil
	}

	logs, err := parse(path)
	if onGPXFileParsed != nil {
		onGPXFileParsed(path)
	}

	g.gpxCacheMu.Lock()
	defer g.gpxCacheMu.Unlock()
	if old, exist := g.gpxCache[path]; exist {
		g.gpxCachedPoints -= len(old.logs)
		delete(g.gpxCache, path)
	}
	if err != nil {
		return nil, err
	}
	if g.gpxCachedPoints+len(logs) <= maxCachedGPXPoints {
		if g.gpxCache == nil {
			g.gpxCache = map[string]gpxFileCacheEntry{}
		}
		g.gpxCache[path] = gpxFileCacheEntry{size: size, modTime: modTime, logs: logs}
		g.gpxCachedPoints += len(logs)
	}
	return logs, nil
}

// forgetGPXFilesExcept は、seen に無いファイルの分を表から捨てる。
func (g *gpsLogRepositoryDirectoryImpl) forgetGPXFilesExcept(seen map[string]struct{}) {
	g.gpxCacheMu.Lock()
	defer g.gpxCacheMu.Unlock()
	for path, entry := range g.gpxCache {
		if _, ok := seen[path]; ok {
			continue
		}
		g.gpxCachedPoints -= len(entry.logs)
		delete(g.gpxCache, path)
	}
}

func (g *gpsLogRepositoryDirectoryImpl) UnWrapTyped() ([]GPSLogRepository, error) {
	return []GPSLogRepository{g}, nil
}
