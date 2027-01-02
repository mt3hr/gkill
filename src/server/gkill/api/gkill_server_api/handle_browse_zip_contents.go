package gkill_server_api

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

var (
	zipExtractGroup sync.Map // key: cacheDir, value: *sync.Mutex
)

// HandleBrowseZipContents は、ZIPのIDFファイルをキャッシュディレクトリへ展開して、
// 中身のエントリ一覧を返します。
//
// POST /api/browse_zip_contents（wrapNoAuth）
// req_res.BrowseZipContentsRequest / req_res.BrowseZipContentsResponse
//
// wrapNoAuth登録ですが、ハンドラ内でSessionIDからアカウントを解決するので未認証では使えません。
// TargetIDのIDFKyouがZIP (IsZip) でなければエラーになります。
// 展開先は caches/zip_cache/{userID}/{repName}/{sha1(ZIPの絶対パス)}_{大きさ}_{更新時刻} で、
// 同一ディレクトリへの同時展開はmutexで1回に抑えられ、既に存在すれば再展開しません。
// 大きさと更新時刻が入っているので、同じ名前のままZIPを差し替えると別の展開先になります（reps.ZipCacheFolderName）。
// 返すエントリのFileURLは HandleZipCacheFileServe が配信する /zip_cache/... のパスです。
func (g *GkillServerAPI) HandleBrowseZipContents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.BrowseZipContentsRequest{}
	response := &req_res.BrowseZipContentsResponse{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	defer func() {
		writeErrorStatus(r.Context(), w, response.Errors)
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			err = fmt.Errorf("error at parse browse zip contents response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse browse zip contents response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidBrowseZipContentsRequestDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse browse zip contents request from json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse browse zip contents request from json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidBrowseZipContentsRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// アカウントを取得
	account, gkillError, err := g.getAccountFromSessionID(r.Context(), request.SessionID, request.LocaleName)
	if err != nil {
		response.Errors = append(response.Errors, gkillError)
		return
	}

	userID := account.UserID
	device, err := g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetDeviceError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	repositories, err := g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get repositories user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.RepositoriesGetError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// IDFKyouを検索
	idfKyou, err := findIDFKyouByID(r.Context(), repositories, request.TargetID)
	if err != nil || idfKyou == nil {
		if err != nil {
			err = fmt.Errorf("error at find idf kyou by id = %s: %w", request.TargetID, err)
		} else {
			err = fmt.Errorf("idf kyou not found id = %s", request.TargetID)
		}
		slog.Log(r.Context(), gkill_log.Debug, "error at errorf", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.BrowseZipContentsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// ZIPファイルかチェック
	if !idfKyou.IsZip {
		err = fmt.Errorf("target idf kyou is not a zip file id = %s", request.TargetID)
		slog.Log(r.Context(), gkill_log.Debug, "target idf kyou is not a zip file id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.BrowseZipContentsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 物理ファイルパスを解決
	zipFilePath := idfKyou.ContentPath
	if zipFilePath == "" {
		err = fmt.Errorf("content path is empty for idf kyou id = %s", request.TargetID)
		slog.Log(r.Context(), gkill_log.Debug, "content path is empty for idf kyou id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.BrowseZipContentsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// キャッシュディレクトリを決定する。
	// 利用者ごとに分けるのは配信側 (HandleZipCacheFileServe) の都合。
	// 配信はセッションから引いたユーザのディレクトリを起点に固定するので、
	// URLに他人のパスを書いても届かない。ここで同じ構成にしておく必要がある。
	repName := idfKyou.TargetRepName
	cacheRootDir := os.ExpandEnv(filepath.Join(gkill_options.CacheDir, reps.ZipCacheDirName, userID, repName))
	hash, extractErr := reps.ZipCacheFolderName(zipFilePath)
	cacheDir := filepath.Join(cacheRootDir, hash)
	if extractErr == nil {
		// singleflight的に一度だけ展開
		extractErr = extractZipOnce(zipFilePath, cacheDir)
	}
	if extractErr != nil {
		err = fmt.Errorf("error at extract zip file %s: %w", zipFilePath, extractErr)
		slog.Log(r.Context(), gkill_log.Debug, "error at extract zip file", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.BrowseZipContentsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
			Cause:        extractErr,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// キャッシュディレクトリをwalkしてエントリを構築
	entries, err := buildZipEntries(cacheDir, repName, hash)
	if err != nil {
		err = fmt.Errorf("error at build zip entries from cache dir %s: %w", cacheDir, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at build zip entries from cache dir", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.BrowseZipContentsError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_BROWSE_ZIP_CONTENTS_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	response.Entries = entries
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.BrowseZipContentsSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_BROWSE_ZIP_CONTENTS_MESSAGE"}),
	})
}

func findIDFKyouByID(ctx context.Context, repositories *reps.GkillRepositories, targetID string) (*reps.IDFKyou, error) {
	idfKyou, err := repositories.IDFKyouReps.GetIDFKyou(ctx, targetID, nil)
	if err != nil {
		return nil, fmt.Errorf("error at get idf kyou id = %s: %w", targetID, err)
	}
	return idfKyou, nil
}

func extractZipOnce(zipFilePath string, cacheDir string) error {
	// 同じcacheDirへの同時展開を防止するmutex
	muVal, _ := zipExtractGroup.LoadOrStore(cacheDir, &sync.Mutex{})
	mu := muVal.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	// 既にキャッシュが存在する場合はスキップ
	if _, err := os.Stat(cacheDir); err == nil {
		return nil
	}

	return extractZip(zipFilePath, cacheDir)
}

// ZIP展開の上限（zip bomb / ディスク枯渇対策）。正当な大きい .cbz 漫画等を弾かない値にする。
const (
	maxZipEntries       = 65536                   // エントリ数
	maxZipTotalBytes    = 10 * 1024 * 1024 * 1024 // 展開後の総バイト数（10GB）
	maxZipCompressRatio = 200                     // 1エントリの (展開/圧縮) 比
)

func extractZip(zipFilePath string, cacheDir string) error {
	reader, err := zip.OpenReader(zipFilePath)
	if err != nil {
		return fmt.Errorf("error at open zip file %s: %w", zipFilePath, err)
	}
	defer reader.Close()

	// エントリ数の上限
	if len(reader.File) > maxZipEntries {
		return fmt.Errorf("zip has too many entries: %d (limit %d)", len(reader.File), maxZipEntries)
	}

	// 一時ディレクトリに展開してからリネーム（展開途中の状態を見せないため）
	tmpDir := cacheDir + ".tmp"
	os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, os.ModePerm); err != nil {
		return fmt.Errorf("error at create tmp dir %s: %w", tmpDir, err)
	}
	// 途中で上限に引っかかったら中途半端な展開物を残さない
	cleanupTmp := func() { os.RemoveAll(tmpDir) }

	var totalUncompressed uint64
	for _, f := range reader.File {
		// シンボリックリンクはスキップ
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}

		// ファイル名のエンコーディング変換
		// ZIP仕様: Flags bit 11 (0x800) が立っていればUTF-8、そうでなければレガシーエンコーディング
		entryName := decodeZipEntryName(f)

		// パストラバーサル防止: tmpDir配下に収まるエントリのみ展開する
		destPath, ok := reps.SecureJoin(tmpDir, entryName)
		if !ok || filepath.IsAbs(filepath.FromSlash(entryName)) {
			continue
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, os.ModePerm); err != nil {
				cleanupTmp()
				return fmt.Errorf("error at create dir %s: %w", destPath, err)
			}
			continue
		}

		// 宣言サイズによる zip bomb 判定（圧縮比・総展開量）。宣言値は詐称されうるので、
		// 実際の書き込みは extractZipFile 側で宣言サイズにクランプして二重に守る。
		if f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > maxZipCompressRatio {
			cleanupTmp()
			return fmt.Errorf("zip entry %s compression ratio too high (possible zip bomb)", f.Name)
		}
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > maxZipTotalBytes {
			cleanupTmp()
			return fmt.Errorf("zip total uncompressed size exceeds limit %d", uint64(maxZipTotalBytes))
		}

		// 親ディレクトリを作成
		if err := os.MkdirAll(filepath.Dir(destPath), os.ModePerm); err != nil {
			cleanupTmp()
			return fmt.Errorf("error at create parent dir for %s: %w", destPath, err)
		}

		if err := extractZipFile(f, destPath); err != nil {
			cleanupTmp()
			return err
		}
	}

	// リネームで一度に切り替える
	os.RemoveAll(cacheDir)
	if err := os.Rename(tmpDir, cacheDir); err != nil {
		return fmt.Errorf("error at rename tmp dir to cache dir: %w", err)
	}

	return nil
}

// decodeZipEntryName はZIPエントリのファイル名をUTF-8に変換する。
// ZIP仕様ではFlags bit 11 (0x800) が立っていればUTF-8。
// そうでない場合、日本語環境ではShift_JIS (CP932) が使われることが多いため、
// UTF-8でなければShift_JISとしてデコードを試みる。
func decodeZipEntryName(f *zip.File) string {
	name := f.Name

	// UTF-8フラグが立っている場合はそのまま
	if f.Flags&0x800 != 0 {
		return name
	}

	// 既にvalid UTF-8ならそのまま
	if utf8.ValidString(name) {
		// pure ASCIIや既にUTF-8なケース
		return name
	}

	// Shift_JIS → UTF-8 変換を試みる
	decoded, _, err := transform.String(japanese.ShiftJIS.NewDecoder(), name)
	if err != nil {
		return name // 変換失敗時は元のまま
	}
	return decoded
}

func extractZipFile(f *zip.File, destPath string) error {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("error at open zip entry %s: %w", f.Name, err)
	}
	defer rc.Close()

	outFile, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("error at create file %s: %w", destPath, err)
	}
	defer outFile.Close()

	// 宣言サイズ+1 でクランプして実書き込みを制限する。宣言サイズを超えたら
	// ヘッダのサイズ詐称（zip bomb）なので中断する。
	limit := int64(f.UncompressedSize64) + 1
	written, err := io.Copy(outFile, io.LimitReader(rc, limit))
	if err != nil {
		return fmt.Errorf("error at write file %s: %w", destPath, err)
	}
	if written >= limit {
		return fmt.Errorf("zip entry %s is larger than its declared size (possible zip bomb)", f.Name)
	}

	return nil
}

func buildZipEntries(cacheDir string, repName string, hash string) ([]*req_res.ZipEntry, error) {
	var entries []*req_res.ZipEntry

	err := filepath.Walk(cacheDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// キャッシュディレクトリ自体はスキップ
		if path == cacheDir {
			return nil
		}

		rel, err := filepath.Rel(cacheDir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		// ファイルURLを構築
		segments := strings.Split(rel, "/")
		escapedSegments := make([]string, len(segments))
		for i, seg := range segments {
			escapedSegments[i] = url.PathEscape(seg)
		}
		fileURL := "/zip_cache/" + url.PathEscape(repName) + "/" + hash + "/" + strings.Join(escapedSegments, "/")

		entry := &req_res.ZipEntry{
			Path:    rel,
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			IsImage: reps.IsImagePublic(rel),
			IsText:  reps.IsTextPublic(rel),
			IsVideo: reps.IsVideoPublic(rel),
			IsAudio: reps.IsAudioPublic(rel),
			IsPdf:   strings.ToLower(filepath.Ext(rel)) == ".pdf",
			FileURL: fileURL,
		}
		entries = append(entries, entry)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return entries, nil
}

// HandleZipCacheFileServe は、HandleBrowseZipContents が展開したZIPキャッシュの
// ファイルを配信します。
//
// GET /zip_cache/{repName}/{hash}/{ZIP内相対パス}（PathPrefixルート・wrapNoAuth）
// req_res は使わず、ファイル本体をそのまま返します。
//
// リクエストボディを読まないので、認証はクッキー gkill_session_id で行います
// （共有ID経由では読めません）。解決できなければ403です。
// 配信の起点はセッションから引いた利用者のキャッシュディレクトリに固定されるため、
// URLに他人のrep名やハッシュを書いても他人のキャッシュには届きません。
// ディレクトリそのものを要求された場合は404になります。
func (g *GkillServerAPI) HandleZipCacheFileServe(w http.ResponseWriter, r *http.Request) {
	// クッキーを見て認証する
	sessionIDCookie, err := r.Cookie("gkill_session_id")
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		err = fmt.Errorf("error at handle zip cache file serve: %w", err)
		slog.Log(r.Context(), gkill_log.Warn, "zip cache file serve denied: no session cookie", "error", fmt.Sprintf("%q", err))
		return
	}
	sessionID := sessionIDCookie.Value

	// アカウントを取得
	account, _, err := g.getAccountFromSessionID(r.Context(), sessionID, "")
	if account == nil || err != nil {
		w.WriteHeader(http.StatusForbidden)
		err = fmt.Errorf("error at handle zip cache file serve: %w", err)
		slog.Log(r.Context(), gkill_log.Warn, "zip cache file serve denied: invalid session", "error", fmt.Sprintf("%q", err))
		return
	}

	// zip_cacheディレクトリからファイルを配信（ディレクトリ一覧は拒否）。
	//
	// 起点をセッションから引いたユーザのディレクトリに固定することで、他人のキャッシュを
	// 読めないようにしている。URLは /zip_cache/<repName>/<hash>/... のままで、
	// ユーザIDはURLに現れない。つまりクライアントは他人のディレクトリを指名できない。
	// (rep名の比較で済ませないのは、rep名が利用者間で重複しうるため。
	//  ハッシュはrepに紐づいていないので、rep名だけ合っていれば通ってしまう)
	// http.Dir は path.Clean("/"+name) でルート化してからjoinするので ".." では抜けられない。
	cacheRootDir := os.ExpandEnv(filepath.Join(gkill_options.CacheDir, reps.ZipCacheDirName, account.UserID))
	http.StripPrefix("/zip_cache/", http.FileServer(noDirFS{http.Dir(cacheRootDir)})).ServeHTTP(w, r)
}

// noDirFS はディレクトリへのアクセスを拒否する http.FileSystem ラッパー。
// ディレクトリが要求された場合は os.ErrNotExist を返し、
// http.FileServer が 404 を返すようにする。
// キャッシュの整理が作るもの（未使用になった日の記録・消している途中のフォルダ）も、無いものとして扱う。
type noDirFS struct {
	base http.FileSystem
}

func (n noDirFS) Open(name string) (http.File, error) {
	// name は /{repName}/{展開先}/... の形
	if parts := strings.Split(strings.Trim(name, "/"), "/"); len(parts) >= 2 && unused_cache.IsOwnName(parts[1]) {
		return nil, os.ErrNotExist
	}
	f, err := n.base.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if stat.IsDir() {
		f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}
