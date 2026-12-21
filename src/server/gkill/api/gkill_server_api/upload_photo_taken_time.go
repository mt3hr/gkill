package gkill_server_api

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

// photoTakenTimeExtensions は撮影日時（EXIF）を読みに行くファイルの拡張子。
// EXIF を読む部品（goexif）が読めるのは JPEG と TIFF だけなので、ほかの形式（動画・HEIC など）は開かない。
var photoTakenTimeExtensions = map[string]bool{".jpg": true, ".jpeg": true, ".jpe": true, ".tif": true, ".tiff": true}

// uploadedFileRelatedTime は、上げたファイルの記録の日時を決める。
//
// 写真に撮影日時（EXIF の DateTimeOriginal。無ければ DateTime）があればそれを使い、
// 無ければ今までどおりファイルの更新日時（ブラウザが送ってくる lastModified）を使う。
// スマホから共有した写真は、更新日時が「共有した日時」になっていることが多く、撮った日に並ばなかった。
// EXIF の日時は時間帯を持たないので、サーバの時間帯の日時として読む（goexif の DateTime と同じ）。
func uploadedFileRelatedTime(filename string, lastModified time.Time) time.Time {
	if taken, ok := photoTakenTime(filename); ok {
		return taken
	}
	return lastModified
}

func photoTakenTime(filename string) (time.Time, bool) {
	if !photoTakenTimeExtensions[strings.ToLower(filepath.Ext(filename))] {
		return time.Time{}, false
	}
	f, err := os.Open(filename)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return time.Time{}, false
	}
	taken, err := x.DateTime()
	// 時計が合っていないカメラは 0000:00:00 や 1970 年などを書くので、ありえない日時は使わない
	if err != nil || taken.Year() < 1990 || taken.After(time.Now().Add(24*time.Hour)) {
		return time.Time{}, false
	}
	return taken, true
}
