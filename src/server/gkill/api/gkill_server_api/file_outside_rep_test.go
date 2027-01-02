package gkill_server_api

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// ファイルの記録のファイル名は、rep のフォルダからの相対パス。「../」などでフォルダの外を指す名前が入っていても、
// 外のファイルを読まないことを見る。documents/adr/0728-never-read-files-outside-the-rep-folder.md

const outsideFileBody = "body of a file outside the folder"

// outsideFileNames は、rep のフォルダの1つ上にある fileName を指そうとする名前。
func outsideFileNames(t *testing.T, fileName string) map[string]string {
	t.Helper()
	names := map[string]string{
		"親フォルダ":       "../" + fileName,
		"サブフォルダを通る親":  "sub/../../" + fileName,
		"展開すると親になる変数": ".${GKILL_TEST_UNSET_VARIABLE}./" + fileName,
		"絶対パス":        filepath.ToSlash(filepath.Join(gkill_options.GkillHomeDir, "datas", fileName)),
		"存在しないフォルダの親": "missing/../../" + fileName,
	}
	if runtime.GOOS == "windows" {
		names["逆向きの区切り"] = `..\` + fileName
	}
	return names
}

// placeOutsideFile は、rep のフォルダが並んでいるフォルダに、どの rep にも入らないファイルを置く。
func (s *otherRepFileServer) placeOutsideFile(name string, body []byte) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(gkill_options.GkillHomeDir, "datas", name), body, 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// storeFileName は、ファイル名だけを変えたバージョンを、API を通さずに書き込み先の rep の DB へ足す。
// 前のバージョンの gkill で保存された記録や、ほかの端末から同期した記録にあたる。
func (s *otherRepFileServer) storeFileName(id string, fileName string) {
	s.t.Helper()
	version := s.histories(id)[0]
	version.RepName, version.TargetFile, version.UpdateTime = s.writeRepName, fileName, s.nextTime()
	if err := s.repositories().WriteIDFKyouRep.AddIDFKyouInfo(s.t.Context(), version); err != nil {
		s.t.Fatal(err)
	}
	s.reloadRepositories()
	s.updateCache()
	if got := s.histories(id)[0].TargetFile; got != fileName {
		s.t.Fatalf("保存したファイル名 = %q, want %q", got, fileName)
	}
}

// TestFileOutsideRepIsNeverRead は、フォルダの外を指すファイル名が DB に入っていても、どの処理も外のファイルを読まないことと、
// その記録が1件あってもほかの記録の検索・共有・意味検索がエラーにならないことを見る。
func TestFileOutsideRepIsNeverRead(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{
				"note.txt": []byte(originalFileBody), "target.txt": []byte("target"), "target.zip": zipBytes(t, "inside.txt", "inside"),
			})
			s.placeOutsideFile("outside.txt", []byte(outsideFileBody))
			s.placeOutsideFile("outside.zip", zipBytes(t, "secret.txt", "secret"))
			noteID, textID, zipID := s.fileID("note.txt"), s.fileID("target.txt"), s.fileID("target.zip")

			for name, fileName := range outsideFileNames(t, "outside.zip") {
				t.Run("ZIPの中身/"+name, func(t *testing.T) {
					s.storeFileName(zipID, fileName)
					result := req_res.BrowseZipContentsResponse{}
					status := s.post("/api/browse_zip_contents", map[string]any{"session_id": s.sessionID, "locale_name": "en", "target_id": zipID}, &result)
					if status == http.StatusOK || len(result.Errors) == 0 || len(result.Entries) != 0 {
						t.Errorf("status = %d entries = %+v errors = %+v, want エラー", status, result.Entries, result.Errors)
					}
				})
			}
			for name, fileName := range outsideFileNames(t, "outside.txt") {
				t.Run("文のファイル/"+name, func(t *testing.T) {
					s.storeFileName(textID, fileName)

					// 「ファイルを開く」は、編集する前のバージョンが残っていればそのファイルを開く
					if path, err := s.repositories().Reps.GetPath(t.Context(), textID); err == nil {
						if body, _ := os.ReadFile(path); path == "" || string(body) == outsideFileBody {
							t.Errorf("開くファイル = %q, want フォルダの中", path)
						}
					}
					if path, err := s.repositories().WriteIDFKyouRep.GetPath(t.Context(), textID); err == nil {
						if _, statErr := os.Stat(path); path == "" || statErr == nil {
							t.Errorf("書き込み先の記録のパス = %q, want エラーか、存在しないパス", path)
						}
					}
					if found := s.find(&find.FindQuery{OnlyLatestData: true, Words: []string{outsideFileBody}}).Kyous; len(found) != 0 {
						t.Errorf("外のファイルの本文で検索に出た: %+v", found)
					}
					for _, pending := range s.pendingFiles(map[string]any{"kind": "document"}).Files {
						if pending.ID == textID {
							t.Errorf("意味検索が外のファイルを調べようとしている: %+v", pending)
						}
					}
					kyous := s.mcpPages(map[string]any{"ids": []string{textID}}, map[string]any{"include_file_size": true})
					if len(kyous) != 1 {
						t.Fatalf("MCP の記録 = %d 件, want 1 件", len(kyous))
					}
					if payload, ok := kyous[0].Payload.(map[string]any); !ok || payload["file_size"] != nil {
						t.Errorf("MCP の payload = %+v, want ファイルの大きさが無い", kyous[0].Payload)
					} else if path, _ := payload["file_path"].(string); path != "" {
						if _, err := os.Stat(path); err == nil {
							t.Errorf("MCP が外のファイルのパスを返した: %q", path)
						}
					}
					if code, body := s.serve(s.histories(textID)[0].FileURL); code == http.StatusOK || strings.Contains(body, outsideFileBody) {
						t.Errorf("ファイルの配信 = %d %q", code, body)
					}
					payload := minimalExportPayload("none")
					payload.IDFKyous = s.histories(textID)[:1]
					if _, err := s.gkillAPI.collectExportMedia(t.Context(), &req_res.ExportKyouHTMLRequest{MediaMode: req_res.ExportMediaModeNone}, s.repositories(), payload, nil); err != nil {
						t.Fatal(err)
					}
					if body, err := base64.StdEncoding.DecodeString(payload.IDFTextContents[textID].BytesBase64); err != nil || strings.Contains(string(body), outsideFileBody) {
						t.Errorf("HTMLに入る本文 = %q (%v)", body, err)
					}

					// その記録は今までどおり一覧に出て、消せる。ほかの記録にも影響しない
					if found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{textID, noteID}}).Kyous; len(found) != 2 {
						t.Errorf("検索した記録 = %d 件, want 2 件", len(found))
					}
					info := addSharedKyouList(t, s.tsURL, s.sessionID, s.device, fmt.Sprintf(`{"ids":[%q,%q]}`, textID, noteID))
					if shared := getSharedKyous(t, s.tsURL, info.ShareID); len(shared.Errors) != 0 || len(shared.Kyous) != 2 {
						t.Errorf("共有ページ: errors = %+v 記録 = %d 件, want 2 件", shared.Errors, len(shared.Kyous))
					}
				})
			}
			t.Run("削除", func(t *testing.T) {
				s.edit(textID, true)
				s.updateFileRecord(textID, true, s.nextTime(), func(x *reps.IDFKyou) { x.IsDeleted = true })
				if found := s.find(&find.FindQuery{OnlyLatestData: true, IDs: []string{textID}}).Kyous; len(found) != 0 {
					t.Errorf("削除した記録が検索に出る: %+v", found)
				}
			})
		})
	}
}

// TestUpdateIDFKyouRejectsFileNameOutsideRep は、フォルダの外を指すファイル名への変更を保存しないことを見る。
func TestUpdateIDFKyouRejectsFileNameOutsideRep(t *testing.T) {
	forEachSaveMode(t, func(t *testing.T, cacheInMemory bool, inTx bool) {
		s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{"note.txt": []byte(originalFileBody)})
		id := s.fileID("note.txt")
		fileNames := []string{"../outside.txt", "sub/../../outside.txt", "..", "."}
		if runtime.GOOS == "windows" {
			fileNames = append(fileNames, `..\outside.txt`)
		}
		for _, fileName := range fileNames {
			version := s.histories(id)[0]
			version.TargetFile, version.UpdateTime = fileName, s.nextTime()
			request := map[string]any{"session_id": s.sessionID, "locale_name": "en", "idf_kyou": version}
			if inTx {
				request["tx_id"] = "tx-" + id
			}
			response := req_res.UpdateIDFKyouResponse{}
			status := s.post("/api/update_idf_kyou", request, &response)
			if status != http.StatusBadRequest || len(response.Errors) != 1 || response.Errors[0].ErrorCode != message.InvalidUpdateIDFKyouRequestDataError {
				t.Errorf("%q: status = %d errors = %+v, want 400", fileName, status, response.Errors)
			}
			if inTx {
				s.post("/api/commit_tx", map[string]any{"session_id": s.sessionID, "locale_name": "en", "tx_id": request["tx_id"]}, &req_res.CommitTxResponse{})
			}
		}
		if got := len(s.histories(id)); got != 1 {
			t.Errorf("断った後のバージョン = %d 個, want 1 個", got)
		}
		s.edit(id, inTx)
		s.assertOpensOriginal("断った後に編集しても", id)
	})
}

// TestFileInSubfolderStaysReadable は、サブフォルダにあるファイルと、名前に「..」や「$」を含むファイルが、今までどおり読めることを見る。
func TestFileInSubfolderStaysReadable(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			s := newOtherRepFileServer(t, cacheInMemory, map[string][]byte{
				"sub/deep/book.zip": zipBytes(t, "inside.txt", "inside"), "sub/memo..txt": []byte("subfolder text"), "price$HOME.txt": []byte("dollar text"),
			})
			result := req_res.BrowseZipContentsResponse{}
			s.postOK("/api/browse_zip_contents", map[string]any{"target_id": s.fileID("book.zip")}, &result)
			if len(result.Entries) != 1 || result.Entries[0].Path != "inside.txt" {
				t.Errorf("ZIPの中身 = %+v", result.Entries)
			}
			for _, body := range []string{"subfolder text", "dollar text"} {
				if found := s.find(&find.FindQuery{OnlyLatestData: true, Words: []string{body}}).Kyous; len(found) != 1 {
					t.Errorf("本文 %q で検索した記録 = %d 件, want 1 件", body, len(found))
				}
			}
			if pending := s.pendingFiles(map[string]any{"kind": "document"}); pending.TotalCount != 3 {
				t.Errorf("意味検索で調べるファイル = %d 件, want 3 件", pending.TotalCount)
			}
		})
	}
}
