package gkill_server_api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// TestHandleUploadGPSLogFiles_Base64 は、GPX の大きさ（base64 の末尾の = の数）によらず取り込めることと、
// 読めないファイルを、サーバの故障ではなく送った側の誤りとして断ることを見る。
func TestHandleUploadGPSLogFiles_Base64(t *testing.T) {
	s := newPositionTestServer(t)
	upload := func(t *testing.T, name string, data string) (*req_res.UploadGPSLogFilesResponse, int) {
		t.Helper()
		resp := postJSON(t, s.tsURL+"/api/upload_gpslog_files", &req_res.UploadGPSLogFilesRequest{
			SessionID: s.sessionID, LocaleName: "ja", TargetRepName: "gpslog_dir", ConflictBehavior: req_res.Override,
			GPSLogFiles: []*req_res.FileData{{FileName: name, DataBase64: data}},
		})
		defer resp.Body.Close()
		result := &req_res.UploadGPSLogFilesResponse{}
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			t.Fatalf("decode upload gpslog files response: %v", err)
		}
		return result, resp.StatusCode
	}
	gpx := func(day int, size int) []byte {
		content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="gkill_test" xmlns="http://www.topografix.com/GPX/1/1"><trk><trkseg>
<trkpt lat="35.0" lon="139.0"><time>2026-07-%02dT03:00:00Z</time></trkpt></trkseg></trk></gpx>`, day)
		for len(content)%3 != size {
			content += "\n"
		}
		return []byte(content)
	}

	for remainder, padding := range []int{0, 2, 1} {
		// 画面は拡張子の大文字と小文字を区別しない
		name := []string{"test.gpx", "TEST.GPX", "test.Gpx"}[remainder]
		for _, form := range []struct {
			name   string
			encode func([]byte) string
		}{
			{"画面が送る形", func(content []byte) string {
				return "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(content)
			}},
			{"= を付けない形", base64.RawStdEncoding.EncodeToString},
		} {
			t.Run(fmt.Sprintf("末尾の = が %d 個/%s", padding, form.name), func(t *testing.T) {
				day := 10 + remainder
				encoded := form.encode(gpx(day, remainder))
				if strings.HasPrefix(encoded, "data:") && strings.Count(encoded, "=") != padding {
					t.Fatalf("テストのデータの = の数が違う")
				}
				saved := filepath.Join(gkill_options.GkillHomeDir, "datas", "gpslog_dir", fmt.Sprintf("202607%02d.gpx", day))
				if err := os.Remove(saved); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				result, status := upload(t, name, encoded)
				if status != http.StatusOK || len(result.Errors) != 0 {
					t.Fatalf("status = %d errors = %+v", status, result.Errors)
				}
				if _, err := os.Stat(saved); err != nil {
					t.Errorf("取り込んだファイルが無い: %v", err)
				}
			})
		}
	}

	for name, data := range map[string]string{
		"base64 でない": "data:application/octet-stream;base64,####",
		"GPX でない":    base64.StdEncoding.EncodeToString([]byte("これは GPX ではない")),
	} {
		t.Run(name, func(t *testing.T) {
			result, status := upload(t, "test.gpx", data)
			if status != http.StatusBadRequest || len(result.Errors) != 1 || result.Errors[0].ErrorCode != message.InvalidUploadGPSLogFilesRequestDataError {
				t.Errorf("status = %d errors = %+v", status, result.Errors)
			}
		})
	}
}
