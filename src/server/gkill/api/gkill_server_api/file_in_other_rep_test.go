package gkill_server_api

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 記録の編集は、いつも書き込み先の rep へ新しいバージョンを足す。ファイルは元の rep のフォルダから動かない。
// そのため「記録が入っている rep」と「ファイルが置いてある rep」が違う記録ができる。
// この2つを取り違えると、編集しただけでファイルが開けなくなるか、書き込み先にある同じ名前の別のファイルが表示される。
// documents/adr/0238-separate-record-rep-from-file-rep.md

const (
	otherFileRepName  = "other_dir"
	originalFileBody  = "original file body"
	sameNameOtherBody = "another file of the same name"
)

// otherRepFileServer は、書き込み先ではない rep にファイルを置いた状態のテスト用サーバ。
type otherRepFileServer struct {
	semanticTestServer
	device       string
	writeRepName string
	otherRep     *user_config.Repository
	now          time.Time
}

func newOtherRepFileServer(t *testing.T, cacheInMemory bool, files map[string][]byte) *otherRepFileServer {
	t.Helper()
	if cacheInMemory {
		useCacheInMemory(t)
	}
	s := &otherRepFileServer{semanticTestServer: newSemanticTestServer(t, false)}
	device, err := s.gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	s.device = device
	s.writeRepName = writableDirectoryRepName(t, s.tsURL, s.sessionID)

	s.otherRep = s.addDirectoryRep(otherFileRepName, files)
	// 取り込んだ記録の更新時刻より後から数える。同じ秒のバージョンは1つにまとまり、どちらが残るか決まらない
	s.now = time.Now().Truncate(time.Second)
	return s
}

// addDirectoryRep は、書き込み先ではない、ファイルの rep を足して読み込む。
func (s *otherRepFileServer) addDirectoryRep(repName string, files map[string][]byte) *user_config.Repository {
	s.t.Helper()
	dir := filepath.Join(gkill_options.GkillHomeDir, "datas", repName)
	if err := os.MkdirAll(filepath.Join(dir, ".gkill"), 0o755); err != nil {
		s.t.Fatal(err)
	}
	// 読み取り専用の rep は索引のファイルを作らないので、空のものを置いておく
	emptyDB, err := sql.Open("sqlite", filepath.Join(dir, ".gkill", "gkill_id.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	if err := emptyDB.Ping(); err != nil {
		s.t.Fatal(err)
	}
	if err := emptyDB.Close(); err != nil {
		s.t.Fatal(err)
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			s.t.Fatal(err)
		}
	}
	repository := &user_config.Repository{
		ID: GenerateNewID(), UserID: "admin", Device: s.device, Type: "directory", File: filepath.ToSlash(dir),
		UseToWrite: false, IsExecuteIDFWhenReload: true, IsEnable: true,
	}
	if _, err := s.gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.AddRepositories(s.t.Context(), []*user_config.Repository{repository}); err != nil {
		s.t.Fatal(err)
	}
	s.reloadRepositories()
	s.updateCache()
	return repository
}

// addVersionTo は、指定した rep に、最新のバージョンをコピーした新しいバージョンを足す。fileRepName はファイルのある rep。
// 以前の書き込み先の rep や、ほかの端末から同期した rep に、新しいバージョンがある状態を作る。
func (s *otherRepFileServer) addVersionTo(repName string, fileRepName string, id string) {
	s.t.Helper()
	version := s.histories(id)[0]
	version.RepName, version.TargetRepName, version.UpdateTime = repName, fileRepName, s.nextTime()
	idfReps, err := s.repositories().IDFKyouReps.UnWrapTyped()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, idfRep := range idfReps {
		if name, err := idfRep.GetRepName(s.t.Context()); err != nil {
			s.t.Fatal(err)
		} else if name != repName {
			continue
		}
		if err := idfRep.AddIDFKyouInfo(s.t.Context(), version); err != nil {
			s.t.Fatal(err)
		}
		s.reloadRepositories()
		s.updateCache()
		return
	}
	s.t.Fatalf("rep %s を読み込んでいない", repName)
}

func (s *otherRepFileServer) updateCache() {
	s.t.Helper()
	s.postOK("/api/update_cache", map[string]any{}, &req_res.UpdateCacheResponse{})
}

func (s *otherRepFileServer) reloadRepositories() {
	s.t.Helper()
	s.postOK("/api/reload_repositories", map[string]any{}, &req_res.ReloadRepositoriesResponse{})
}

// setOtherRepEnabled は、ファイルのある rep を読み込まない状態と、読み込む状態を切り替える。
func (s *otherRepFileServer) setOtherRepEnabled(isEnable bool) {
	s.t.Helper()
	s.otherRep.IsEnable = isEnable
	repositoryDAO := s.gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO
	if _, err := repositoryDAO.DeleteRepository(s.t.Context(), s.otherRep.ID); err != nil {
		s.t.Fatal(err)
	}
	if _, err := repositoryDAO.AddRepositories(s.t.Context(), []*user_config.Repository{s.otherRep}); err != nil {
		s.t.Fatal(err)
	}
	s.reloadRepositories()
	s.updateCache()
}

func (s *otherRepFileServer) repositories() *reps.GkillRepositories {
	s.t.Helper()
	repositories, err := s.gkillAPI.GkillDAOManager.GetRepositories("admin", s.device)
	if err != nil {
		s.t.Fatal(err)
	}
	return repositories
}

// placeSameNameFileInWriteRep は、書き込み先の rep に、同じ名前で中身の違うファイルを置く。
func (s *otherRepFileServer) placeSameNameFileInWriteRep(name string) {
	s.t.Helper()
	path := filepath.Join(gkill_options.GkillHomeDir, "datas", s.writeRepName, name)
	if err := os.WriteFile(path, []byte(sameNameOtherBody), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *otherRepFileServer) fileID(name string) string {
	s.t.Helper()
	found := s.find(&find.FindQuery{OnlyLatestData: true, Words: []string{name}}).Kyous
	if len(found) != 1 {
		s.t.Fatalf("%s の記録 = %+v, want 1 件", name, found)
	}
	return found[0].ID
}

func (s *otherRepFileServer) histories(id string) []reps.IDFKyou {
	s.t.Helper()
	got := req_res.GetIDFKyouResponse{}
	s.postOK("/api/get_idf_kyou", map[string]any{"id": id}, &got)
	if len(got.IDFKyouHistories) == 0 {
		s.t.Fatal("ファイルの記録の履歴が無い")
	}
	return got.IDFKyouHistories
}

func (s *otherRepFileServer) serve(fileURL string) (int, string) {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+fileURL, nil)
	request.RemoteAddr = "127.0.0.1:50000"
	request.AddCookie(&http.Cookie{Name: "gkill_session_id", Value: s.sessionID})
	recorder := httptest.NewRecorder()
	s.gkillAPI.HandleFileServe(recorder, request)
	return recorder.Code, recorder.Body.String()
}

// nextTime は、保存するたびに新しくなる更新時刻を返す（更新時刻は秒までしか残らない）。
func (s *otherRepFileServer) nextTime() time.Time {
	s.now = s.now.Add(time.Second)
	return s.now
}

// edit は、最新のバージョンの日時を変えて保存する。
func (s *otherRepFileServer) edit(id string, inTx bool) {
	s.t.Helper()
	updateTime := s.nextTime()
	s.updateFileRecord(id, inTx, updateTime, func(x *reps.IDFKyou) { x.RelatedTime = x.RelatedTime.Add(time.Hour) })
}

// saveVersion は、画面の履歴から開いたときのように、指定したバージョンをそのまま送って保存する。
func (s *otherRepFileServer) saveVersion(version reps.IDFKyou, inTx bool) {
	s.t.Helper()
	version.UpdateTime, version.UpdateApp = s.nextTime(), "test"
	request := map[string]any{"idf_kyou": version}
	if inTx {
		request["tx_id"] = "tx-" + version.ID
	}
	s.postOK("/api/update_idf_kyou", request, &req_res.UpdateIDFKyouResponse{})
	if inTx {
		s.postOK("/api/commit_tx", map[string]any{"tx_id": request["tx_id"]}, &req_res.CommitTxResponse{})
	}
}

// storedFileReps は、書き込み先の rep の DB に保存された、ファイルの rep 名を新しい順に返す。
func (s *otherRepFileServer) storedFileReps(id string) []string {
	s.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(gkill_options.GkillHomeDir, "datas", s.writeRepName, ".gkill", "gkill_id.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT TARGET_REP_NAME FROM IDF WHERE ID = ? ORDER BY datetime(UPDATE_TIME) DESC", id)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			s.t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		s.t.Fatal(err)
	}
	return names
}

// assertOpensOriginal は、最新のバージョンが元のファイルを指していて、検索にも1件だけ出ることを見る。
func (s *otherRepFileServer) assertOpensOriginal(step string, id string) {
	s.t.Helper()
	latest := s.histories(id)[0]
	if code, body := s.serve(latest.FileURL); code != http.StatusOK || body != originalFileBody {
		s.t.Errorf("%s: %s = %d %q, want 元のファイル", step, latest.FileURL, code, body)
	}
	found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{id}}).Kyous
	if len(found) != 1 {
		s.t.Errorf("%s: 検索した記録 = %d 件, want 1 件", step, len(found))
	}
}

func forEachSaveMode(t *testing.T, test func(t *testing.T, cacheInMemory bool, inTx bool)) {
	for _, cacheInMemory := range []bool{false, true} {
		for _, inTx := range []bool{true, false} {
			t.Run(fmt.Sprintf("cache_in_memory=%v/tx=%v", cacheInMemory, inTx), func(t *testing.T) {
				test(t, cacheInMemory, inTx)
			})
		}
	}
}

// TestFileInOtherRepStaysOpenAfterEdit は、書き込み先ではない rep にあるファイルの記録を、何回編集しても、
// 削除して元に戻しても、キャッシュを作り直しても、同じファイルが開けることを見る。
func TestFileInOtherRepStaysOpenAfterEdit(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		for _, hasSameNameFile := range []bool{false, true} {
			t.Run(fmt.Sprintf("same_name_file=%v", hasSameNameFile), func(t *testing.T) {
				s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
				id := s.fileID("note.txt")
				if hasSameNameFile {
					s.placeSameNameFileInWriteRep("note.txt")
				}
				s.assertOpensOriginal("編集する前", id)
				for n := 1; n <= 2; n++ {
					s.edit(id, inTx)
					s.assertOpensOriginal(fmt.Sprintf("%d回目の編集の後", n), id)
				}
				if got, want := s.storedFileReps(id), []string{otherFileRepName, otherFileRepName}; !slices.Equal(got, want) {
					t.Errorf("保存したファイルの rep = %q, want %q", got, want)
				}
				// 記録の入っている rep は、書き込み先のまま（ファイルの rep と混ぜない）
				if latest := s.histories(id)[0]; latest.RepName != s.writeRepName {
					t.Errorf("記録の rep = %q, want %q", latest.RepName, s.writeRepName)
				}
				if found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{id}, Reps: []string{s.writeRepName}}).Kyous; len(found) != 1 {
					t.Errorf("記録の rep で絞った検索 = %d 件, want 1 件", len(found))
				}

				s.updateCache()
				s.assertOpensOriginal("キャッシュの更新の後", id)
				s.reloadRepositories()
				s.assertOpensOriginal("再読込の後", id)

				// 連鎖削除の更新時刻はサーバの今の時刻なので、編集の更新時刻を過ぎるまで待つ
				time.Sleep(time.Until(s.now.Add(time.Second)))
				if result := postDeleteKyouCascade(t, s.tsURL, s.sessionID, id, "idf", ""); len(result.Errors) > 0 {
					t.Fatalf("cascade delete: %+v", result.Errors)
				}
				if found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{id}}).Kyous; len(found) != 0 {
					t.Fatalf("削除した記録が検索に出る: %+v", found)
				}
				s.now = time.Now().Truncate(time.Second)
				s.updateFileRecord(id, inTx, s.nextTime(), func(x *reps.IDFKyou) { x.IsDeleted = false })
				s.assertOpensOriginal("削除して元に戻した後", id)
				s.reloadRepositories()
				s.assertOpensOriginal("元に戻して再読込した後", id)
			})
		}
	})
}

// TestFileInOtherRepIsUsedEverywhereAfterEdit は、編集した後も、ファイルを使う処理がどれも元のファイルを使うことを見る。
func TestFileInOtherRepIsUsedEverywhereAfterEdit(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{
				"note.txt": []byte(originalFileBody), "linked.txt": []byte("linked"), "book.zip": zipBytes(t, "inside.txt", "inside"),
			})
			id, zipID, linkedID := s.fileID("note.txt"), s.fileID("book.zip"), s.fileID("linked.txt")
			s.edit(id, true)
			s.edit(zipID, true)
			s.placeSameNameFileInWriteRep("note.txt")
			s.updateCache()

			t.Run("共有ページ", func(t *testing.T) {
				info := addSharedKyouList(t, s.tsURL, s.sessionID, s.device, fmt.Sprintf(`{"ids":[%q]}`, id))
				shared := getSharedKyous(t, s.tsURL, info.ShareID)
				if len(shared.Errors) != 0 || len(shared.IDFKyous) == 0 {
					t.Fatalf("共有ページ: errors = %+v ファイル = %d 件", shared.Errors, len(shared.IDFKyous))
				}
				want := map[string]struct{}{}
				for _, idfKyou := range shared.IDFKyous {
					want[strings.TrimPrefix(idfKyou.FileURL, "/files/")] = struct{}{}
				}
				allowed, err := s.gkillAPI.collectSharedIDFFilePaths(t.Context(), &share_kyou_info.ShareKyouInfo{
					UserID: "admin", Device: s.device, ViewType: "kyou", FindQueryJSON: info.FindQueryJSON,
				}, s.repositories())
				if err != nil {
					t.Fatal(err)
				}
				got := map[string]struct{}{}
				for repName, paths := range allowed {
					for path := range paths {
						got[repName+"/"+path] = struct{}{}
					}
				}
				if !maps.Equal(got, want) || !isSharedFileAllowed(allowed, otherFileRepName, "note.txt") {
					t.Errorf("許可したファイル = %v, want 共有一覧の file_url と同じ %v", got, want)
				}
				if isSharedFileAllowed(allowed, s.writeRepName, "note.txt") {
					t.Error("書き込み先の rep にある、同じ名前の別のファイルまで許可している")
				}
			})
			t.Run("ZIPの中身", func(t *testing.T) {
				result := req_res.BrowseZipContentsResponse{}
				s.postOK("/api/browse_zip_contents", map[string]any{"target_id": zipID}, &result)
				if len(result.Entries) != 1 || result.Entries[0].Path != "inside.txt" || !strings.Contains(result.Entries[0].FileURL, "/"+otherFileRepName+"/") {
					t.Errorf("ZIPの中身 = %+v", result.Entries)
				}
			})
			t.Run("相対リンク", func(t *testing.T) {
				result := req_res.GetIDFKyouByRelativePathResponse{}
				s.postOK("/api/get_idf_kyou_by_relative_path", map[string]any{"target_id": id, "relative_path": "./linked.txt"}, &result)
				if result.KyouID != linkedID {
					t.Errorf("リンク先 = %q, want %q", result.KyouID, linkedID)
				}
			})
			t.Run("MCP", func(t *testing.T) {
				kyous := s.mcpPages(map[string]any{"ids": []string{id}}, map[string]any{"include_file_size": true})
				if len(kyous) != 1 {
					t.Fatalf("MCP の記録 = %d 件, want 1 件", len(kyous))
				}
				payload, ok := kyous[0].Payload.(map[string]any)
				if !ok || payload["rep_name"] != otherFileRepName || payload["file_size"] != float64(len(originalFileBody)) {
					t.Errorf("MCP の payload = %+v, want ファイルの rep と元のファイルの大きさ", kyous[0].Payload)
				}
				if kyous[0].RepName != s.writeRepName {
					t.Errorf("MCP の記録の rep = %q, want %q", kyous[0].RepName, s.writeRepName)
				}
			})
			t.Run("ファイルを開く", func(t *testing.T) {
				path, err := s.repositories().Reps.GetPath(t.Context(), id)
				if err != nil || filepath.Base(filepath.Dir(path)) != otherFileRepName {
					t.Errorf("開くファイル = %q (%v), want %s のファイル", path, err, otherFileRepName)
				}
			})
			t.Run("HTML出力", func(t *testing.T) {
				payload := minimalExportPayload("none")
				payload.IDFKyous = s.histories(id)[:1]
				if _, err := s.gkillAPI.collectExportMedia(t.Context(), &req_res.ExportKyouHTMLRequest{MediaMode: req_res.ExportMediaModeNone}, s.repositories(), payload, nil); err != nil {
					t.Fatal(err)
				}
				body, err := base64.StdEncoding.DecodeString(payload.IDFTextContents[id].BytesBase64)
				if err != nil || string(body) != originalFileBody {
					t.Errorf("HTMLに入る本文 = %q (%v), want 元のファイル", body, err)
				}
			})
			t.Run("本文の検索", func(t *testing.T) {
				if found := s.find(&find.FindQuery{OnlyLatestData: true, Words: []string{"original file"}}).Kyous; len(found) != 1 || found[0].ID != id {
					t.Errorf("本文で検索した記録 = %+v, want 編集した1件", found)
				}
			})
		})
	}
}

// TestEditWhileFileRepIsNotLoaded は、ファイルのある rep を読み込めない間（外付けドライブを外したときなど）に編集しても、
// ファイルの場所を失わないことを見る。
func TestEditWhileFileRepIsNotLoaded(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
		id := s.fileID("note.txt")
		s.edit(id, inTx)
		s.placeSameNameFileInWriteRep("note.txt")

		s.setOtherRepEnabled(false)
		s.edit(id, inTx)
		s.edit(id, inTx)
		s.setOtherRepEnabled(true)

		if got, want := s.storedFileReps(id), []string{otherFileRepName, otherFileRepName, otherFileRepName}; !slices.Equal(got, want) {
			t.Errorf("保存したファイルの rep = %q, want %q", got, want)
		}
		s.assertOpensOriginal("rep を読み込み直した後", id)
	})
}

// TestEditVersionInAnotherRepWhileFileRepIsNotLoaded は、最新のバージョンが書き込み先ではない rep にあるとき
// （書き込み先を変えた後や、ほかの端末で編集して同期した後）も、読み込んでいないファイルの rep を失わないことを見る。
func TestEditVersionInAnotherRepWhileFileRepIsNotLoaded(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		const syncedRepName = "synced_dir"
		s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
		id := s.fileID("note.txt")
		s.addDirectoryRep(syncedRepName, nil)
		s.addVersionTo(syncedRepName, otherFileRepName, id)

		s.setOtherRepEnabled(false)
		s.edit(id, inTx)
		s.setOtherRepEnabled(true)

		if got, want := s.storedFileReps(id), []string{otherFileRepName}; !slices.Equal(got, want) {
			t.Errorf("保存したファイルの rep = %q, want %q", got, want)
		}
		s.assertOpensOriginal("rep を読み込み直した後", id)
	})
}

// TestRecoverFileRecordUsesImportedVersion は、場所を失った記録を直すとき、途中のバージョンが指す、同じ名前の別のファイルではなく、
// 取り込んだときのファイルを選ぶことを見る。途中のバージョンは、以前の gkill の編集で、違う rep を指していることがある。
func TestRecoverFileRecordUsesImportedVersion(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		const syncedRepName = "synced_dir"
		s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
		id := s.fileID("note.txt")
		s.addDirectoryRep(syncedRepName, nil)
		s.addVersionTo(syncedRepName, syncedRepName, id)
		path := filepath.Join(gkill_options.GkillHomeDir, "datas", syncedRepName, "note.txt")
		if err := os.WriteFile(path, []byte(sameNameOtherBody), 0o600); err != nil {
			t.Fatal(err)
		}
		s.addVersionTo(s.writeRepName, s.writeRepName, id)

		s.edit(id, inTx)
		s.assertOpensOriginal("もう一度編集した後", id)
	})
}

// TestRecoverFileRecordWithoutFileRep は、以前のバージョンで編集して、ファイルの rep を失った記録を直せることを見る。
func TestRecoverFileRecordWithoutFileRep(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		// loseFileRep は、以前のバージョンの編集と同じ行（ファイルの rep が空、または一時テーブルの名前）を足す
		loseFileRep := func(s *otherRepFileServer, id string, storedName string) {
			lost := s.histories(id)[0]
			lost.RepName, lost.TargetRepName, lost.UpdateTime = storedName, storedName, s.nextTime()
			if err := s.repositories().WriteIDFKyouRep.AddIDFKyouInfo(t.Context(), lost); err != nil {
				t.Fatal(err)
			}
			s.reloadRepositories()
			s.updateCache()
			if code, body := s.serve(s.histories(id)[0].FileURL); code == http.StatusOK && body == originalFileBody {
				t.Fatal("ファイルの rep を失った状態を作れていない")
			}
		}
		for _, storedName := range []string{"", "IDF_TEMP"} {
			t.Run(fmt.Sprintf("同じ名前のファイルが無ければ、もう一度編集すると直る/%q", storedName), func(t *testing.T) {
				s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
				id := s.fileID("note.txt")
				loseFileRep(s, id, storedName)
				s.edit(id, inTx)
				s.assertOpensOriginal("もう一度編集した後", id)
			})
		}
		t.Run("同じ名前のファイルがあれば、履歴の編集前のバージョンを保存すると直る", func(t *testing.T) {
			s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
			id := s.fileID("note.txt")
			s.placeSameNameFileInWriteRep("note.txt")
			loseFileRep(s, id, "")

			histories := s.histories(id)
			s.saveVersion(histories[len(histories)-1], inTx)
			s.assertOpensOriginal("履歴から保存した後", id)
		})
	})
}

// TestUpdateIDFKyouIgnoresUnknownFileURL は、要求の file_url で、保存したことの無い rep を指せないことを見る。
func TestUpdateIDFKyouIgnoresUnknownFileURL(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
		id := s.upload("mine.txt", []byte("mine"))
		version := s.histories(id)[0]
		version.RepName, version.FileURL = otherFileRepName, "/files/"+otherFileRepName+"/mine.txt"
		s.saveVersion(version, inTx)
		if got, want := s.storedFileReps(id), []string{"", ""}; !slices.Equal(got, want) {
			t.Errorf("保存したファイルの rep = %q, want %q", got, want)
		}
		if code, body := s.serve(s.histories(id)[0].FileURL); code != http.StatusOK || body != "mine" {
			t.Errorf("ファイル = %d %q, want 元のファイル", code, body)
		}
	})
}
