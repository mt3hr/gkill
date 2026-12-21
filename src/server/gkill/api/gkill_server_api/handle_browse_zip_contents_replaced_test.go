package gkill_server_api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
)

func zipBytes(t *testing.T, name string, content string) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	writer := zip.NewWriter(buf)
	entry, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 同じ名前のままZIPを差し替えたら、新しい中身が表示されること。
// 展開先の名前がパスだけで決まっていたときは、最初に開いたときの中身が表示され続けていた。
func TestHandleBrowseZipContents_ShowsReplacedZip(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")

	resp := postJSON(t, tsURL+"/api/upload_files", &req_res.UploadFilesRequest{
		SessionID: sessionID,
		Files: []*req_res.FileData{{
			FileName:     "book.zip",
			DataBase64:   base64.StdEncoding.EncodeToString(zipBytes(t, "old.txt", "old")),
			LastModified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), // テストの固定時刻
		}},
		TargetRepName:    writableDirectoryRepName(t, tsURL, sessionID),
		ConflictBehavior: req_res.Rename,
		LocaleName:       "en",
	})
	defer resp.Body.Close()
	var uploaded req_res.UploadFilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&uploaded); err != nil || len(uploaded.Errors) != 0 || len(uploaded.UploadedKyous) != 1 {
		t.Fatalf("upload: %v %+v", err, uploaded.Errors)
	}
	targetID := uploaded.UploadedKyous[0].ID

	browse := func() *req_res.ZipEntry {
		t.Helper()
		resp := postJSON(t, tsURL+"/api/browse_zip_contents", &req_res.BrowseZipContentsRequest{SessionID: sessionID, TargetID: targetID, LocaleName: "en"})
		defer resp.Body.Close()
		var result req_res.BrowseZipContentsResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || len(result.Errors) != 0 || len(result.Entries) != 1 {
			t.Fatalf("browse: %v %+v %+v", err, result.Errors, result.Entries)
		}
		return result.Entries[0]
	}
	before := browse()
	if again := browse(); before.Path != "old.txt" || again.FileURL != before.FileURL {
		t.Fatalf("差し替える前 = %+v, %+v", before, again)
	}

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	repositories, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device)
	if err != nil {
		t.Fatal(err)
	}
	idfKyou, err := findIDFKyouByID(t.Context(), repositories, targetID)
	if err != nil || idfKyou == nil {
		t.Fatalf("findIDFKyouByID: %v %v", idfKyou, err)
	}
	if err := os.WriteFile(idfKyou.ContentPath, zipBytes(t, "new.txt", "new"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 大きさが同じでも、更新時刻だけで見分けられること
	modTime := time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local) // テストの固定時刻
	if err := os.Chtimes(idfKyou.ContentPath, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	// 整理は、今のZIPの展開先を使用中と判定する（名前を作る側と見分ける側が合っていること）
	sweepAt := func(day int) unused_cache.Result {
		t.Helper()
		reports, err := gkillAPI.GkillDAOManager.RemoveUnusedCaches(t.Context(), dao.UnusedCacheRequest{
			UserID: "admin", Device: device, Kinds: []dao.UnusedCacheKind{dao.UnusedCacheZip}, Options: unused_cache.Options{Now: time.Now().AddDate(0, 0, day)},
		})
		if err != nil || len(reports) != 1 {
			t.Fatalf("RemoveUnusedCaches: %+v %v", reports, err)
		}
		return reports[0].Result
	}
	after := browse()
	if after.Path != "new.txt" || after.FileURL == before.FileURL {
		t.Fatalf("差し替えた後も前の中身が出ている = %+v", after)
	}
	if got := sweepAt(0); got.InUse != 1 || got.NewlyUnused != 1 {
		t.Fatalf("差し替えた直後の整理 = %+v", got)
	}
	if got := sweepAt(30); got.InUse != 1 || got.Deleted != 1 {
		t.Fatalf("30日後の整理 = %+v", got)
	}
	if again := browse(); again.FileURL != after.FileURL {
		t.Fatalf("今のZIPの展開先が変わった = %+v", again)
	}
}

// 展開先フォルダの隣にある管理用のものは、配信しないこと。
func TestZipCacheFileServeHidesUnusedCacheLedger(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"rep/.gkill_unused_cache", "rep/.gkill_removing_abc/page.txt", "rep/abc/.gkill_unused_cache"} {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := errors.Join(os.MkdirAll(filepath.Dir(full), os.ModePerm), os.WriteFile(full, []byte("x"), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.FileServer(noDirFS{http.Dir(dir)}))
	defer server.Close()
	for path, want := range map[string]int{
		"/rep/.gkill_unused_cache":          http.StatusNotFound,
		"/rep/.gkill_removing_abc/page.txt": http.StatusNotFound,
		"/rep/abc/.gkill_unused_cache":      http.StatusOK, // ZIPの中に同じ名前のファイルがあっても見られる
	} {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s = %d; want %d", path, resp.StatusCode, want)
		}
	}
}
