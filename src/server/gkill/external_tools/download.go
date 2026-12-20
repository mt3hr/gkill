package external_tools

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
)

const (
	// downloadAttempts は、通信の失敗でやり直す回数（最初の1回を含む）
	downloadAttempts = 3
	// maxRedirects は、たどる転送の上限（GitHub のリリースは1回転送される）
	maxRedirects = 5
	// progressStepPercent は、進み具合を何％ごとに1行出すか
	progressStepPercent = 10
	// progressMinBytes より小さいファイルは一瞬で終わるので、進み具合を出さない
	progressMinBytes = 10_000_000
	// maxExtractedFileBytes は、zip から取り出す1ファイルの上限
	maxExtractedFileBytes = 1 << 30
)

// errNotRetryable は、やり直しても同じ結果になる失敗を表す（中身が違う・配布元に無い）。
type errNotRetryable struct{ err error }

func (e errNotRetryable) Error() string { return e.err.Error() }
func (e errNotRetryable) Unwrap() error { return e.err }

// newDownloadClient は、配布物を取るための HTTP クライアント。
//
// api/safefetch を使わないのは、あちらが「利用者が渡した URL から小さな応答をメモリへ取る」ためのもので、
// ここは「表に書いた URL から百 MB 級をファイルへ書き出す」ため。応答全体の時間制限は置かない（遅い回線で必ず失敗する）。
// 代わりに、届かなくなったら stallTimeout で打ち切る（downloadOnce）。
func newDownloadClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 60 * time.Second
	return &http.Client{Transport: transport, CheckRedirect: checkDownloadRedirect}
}

func checkDownloadRedirect(request *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("too many redirects (%d)", len(via))
	}
	if request.URL.Scheme != "https" {
		return fmt.Errorf("redirected to a non-https url: %s", request.URL.Redacted())
	}
	return nil
}

// download は、配布物1本を destPath へダウンロードし、大きさと SHA-256 を確認する。
func (i *installer) download(ctx context.Context, a archive, destPath string) error {
	var err error
	for attempt := 1; attempt <= downloadAttempts; attempt++ {
		err = i.downloadOnce(ctx, a, destPath)
		if err == nil || ctx.Err() != nil || errors.As(err, &errNotRetryable{}) {
			break
		}
		if attempt < downloadAttempts {
			i.printf(cli_lang.Text("通信に失敗したので、もう一度試します（%d / %d 回目）: %v\n", "The download failed. Trying again (attempt %d of %d): %v\n"), attempt+1, downloadAttempts, err)
			if waitErr := sleepContext(ctx, i.retryWait); waitErr != nil {
				break
			}
		}
	}
	if err != nil {
		_ = os.Remove(destPath)
	}
	return err
}

func (i *installer) downloadOnce(ctx context.Context, a archive, destPath string) (err error) {
	parsed, err := url.Parse(a.URL)
	if err != nil || parsed.Scheme != "https" {
		return errNotRetryable{fmt.Errorf("not an https url: %s", a.URL)}
	}

	// 届かなくなったら打ち切る。読めるたびに時計を巻き戻す
	downloadCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	errStalled := fmt.Errorf(cli_lang.Text("%s の間、何も届きませんでした", "nothing arrived for %s"), i.stallTimeout)
	watchdog := time.AfterFunc(i.stallTimeout, func() { cancel(errStalled) })
	defer watchdog.Stop()
	defer func() {
		if err != nil && errors.Is(context.Cause(downloadCtx), errStalled) {
			err = errStalled
		}
	}()

	request, err := http.NewRequestWithContext(downloadCtx, http.MethodGet, a.URL, nil)
	if err != nil {
		return errNotRetryable{err}
	}
	response, err := i.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		statusErr := fmt.Errorf(cli_lang.Text("配布元が %s を返しました: %s", "the download site answered %s: %s"), response.Status, a.URL)
		if response.StatusCode >= 400 && response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests && response.StatusCode != http.StatusRequestTimeout {
			return errNotRetryable{statusErr}
		}
		return statusErr
	}

	file, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return errNotRetryable{err}
	}
	digest := sha256.New()
	progress := &progressPrinter{installer: i, fileName: filepath.Base(parsed.Path), total: a.Size}
	// 表の大きさを1バイトでも超えたら読むのをやめる（違うものが届いているので、最後まで取らない）
	written, copyErr := io.Copy(io.MultiWriter(file, digest), io.LimitReader(&watchedReader{reader: response.Body, onRead: func(n int) {
		watchdog.Reset(i.stallTimeout)
		progress.add(n)
	}}, a.Size+1))
	if closeErr := file.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return copyErr
	}
	if written < a.Size {
		return fmt.Errorf(cli_lang.Text("途中で切れました（%d / %d バイト）", "the download was cut off (%d of %d bytes)"), written, a.Size)
	}
	if got := hex.EncodeToString(digest.Sum(nil)); written > a.Size || !strings.EqualFold(got, a.SHA256) {
		return errNotRetryable{fmt.Errorf(cli_lang.Text("ダウンロードしたファイルのハッシュが一致しないので使いません: %s", "the downloaded file does not match the one that was checked, so it is not used: %s"), a.URL)}
	}
	return nil
}

// watchedReader は、読めるたびに onRead を呼ぶ。
type watchedReader struct {
	reader io.Reader
	onRead func(n int)
}

func (r *watchedReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.onRead(n)
	}
	return n, err
}

// progressPrinter は、進み具合を progressStepPercent ごとに1行出す。
// 行を書き換えず（\r を使わず）改行で出すのは、インストーラーが1行ずつ受け取って画面に出すため。
type progressPrinter struct {
	installer *installer
	fileName  string
	total     int64
	read      int64
	nextStep  int64
}

func (p *progressPrinter) add(n int) {
	p.read += int64(n)
	if p.total < progressMinBytes {
		return
	}
	percent := min(p.read*100/p.total, 100)
	if percent < p.nextStep {
		return
	}
	p.nextStep = (percent/progressStepPercent + 1) * progressStepPercent
	p.installer.printf(cli_lang.Text("%s をダウンロードしています: %d%%（%s / %s）\n", "Downloading %s: %d%% (%s of %s)\n"), p.fileName, percent, megabytes(p.read), megabytes(p.total))
}

func megabytes(bytes int64) string {
	return fmt.Sprintf("%d MB", (bytes+500_000)/1_000_000)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// extract は、zip から表に書いたファイルだけを destDir へ取り出す。
// 置く名前は表の Name だけで決め、zip の中の名前は一致を見るためにしか使わない。
func extract(zipPath string, files []archiveFile, destDir string) (err error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("error at open zip %s: %w", zipPath, err)
	}
	defer func() { err = errors.Join(err, reader.Close()) }()

	entries := map[string]*zip.File{}
	for _, file := range reader.File {
		entries[file.Name] = file
	}
	for _, wanted := range files {
		entry, exists := entries[wanted.Entry]
		if !exists {
			if wanted.Optional {
				continue
			}
			return fmt.Errorf(cli_lang.Text("zip の中に %s がありません", "%s is not in the zip"), wanted.Entry)
		}
		if !isPlainFileName(wanted.Name) {
			return fmt.Errorf("invalid file name in the catalog: %q", wanted.Name)
		}
		perm := fs.FileMode(0o644)
		if wanted.Tool != "" {
			perm = 0o755
		}
		if err := extractFile(entry, filepath.Join(destDir, wanted.Name), perm); err != nil {
			return fmt.Errorf("error at extract %s: %w", wanted.Entry, err)
		}
	}
	return nil
}

func extractFile(entry *zip.File, destPath string, perm fs.FileMode) (err error) {
	if !entry.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()

	return writeExtracted(source, destPath, perm)
}

func writeExtracted(source io.Reader, destPath string, perm fs.FileMode) (err error) {
	dest, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dest.Close()) }()

	written, err := io.Copy(dest, io.LimitReader(source, maxExtractedFileBytes+1))
	if err != nil {
		return err
	}
	if written > maxExtractedFileBytes {
		return fmt.Errorf("larger than %d bytes", int64(maxExtractedFileBytes))
	}
	return nil
}

// extractFolder は、zip か tar.gz の中のフォルダー1つから、名前が合うファイルを destDir へ取り出す。
// 区切りを含まない名前だけを置くので、中身で置き場所の外へは書けない。
func extractFolder(archivePath string, folder *archiveFolder, destDir string) error {
	names := map[string]struct{}{}
	wantedName := func(entry string) (string, bool) {
		name := entry
		if folder.Path != "" {
			var isInFolder bool
			if name, isInFolder = strings.CutPrefix(entry, folder.Path+"/"); !isInFolder {
				return "", false
			}
		}
		return name, isPlainFileName(name) && folder.Wanted.MatchString(name)
	}
	perm := func(name string) fs.FileMode {
		if name == folder.ToolFile {
			return 0o755
		}
		return 0o644
	}
	extractAll := extractFolderOfZip
	if folder.IsTar {
		extractAll = extractFolderOfTar
	}
	if err := extractAll(archivePath, destDir, wantedName, perm, names); err != nil {
		return err
	}
	if _, exists := names[folder.ToolFile]; !exists {
		return fmt.Errorf(cli_lang.Text("配布物の中に %s がありません", "%s is not in the downloaded archive"), folder.ToolFile)
	}
	return nil
}

func extractFolderOfZip(archivePath string, destDir string, wantedName func(string) (string, bool), perm func(string) fs.FileMode, names map[string]struct{}) (err error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("error at open zip %s: %w", archivePath, err)
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	for _, entry := range reader.File {
		name, isWanted := wantedName(entry.Name)
		if !isWanted {
			continue
		}
		if err := extractFile(entry, filepath.Join(destDir, name), perm(name)); err != nil {
			return fmt.Errorf("error at extract %s: %w", entry.Name, err)
		}
		names[name] = struct{}{}
	}
	return nil
}

func extractFolderOfTar(archivePath string, destDir string, wantedName func(string) (string, bool), perm func(string) fs.FileMode, names map[string]struct{}) (err error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("error at open tar.gz %s: %w", archivePath, err)
	}
	reader := tar.NewReader(unzipped)
	for {
		entry, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("error at read tar.gz %s: %w", archivePath, err)
		}
		name, isWanted := wantedName(entry.Name)
		if !isWanted {
			continue
		}
		destPath := filepath.Join(destDir, name)
		switch entry.Typeflag {
		case tar.TypeReg:
			err = writeExtracted(reader, destPath, perm(name))
		case tar.TypeSymlink:
			// 共有ライブラリの別名（libllama.so.1 → libllama.so.1.2.0）。同じフォルダーの中を指すものだけを作る
			if !isPlainFileName(entry.Linkname) {
				return fmt.Errorf("unexpected link in tar.gz: %s -> %s", entry.Name, entry.Linkname)
			}
			err = os.Symlink(entry.Linkname, destPath)
		default:
			continue
		}
		if err != nil {
			return fmt.Errorf("error at extract %s: %w", entry.Name, err)
		}
		names[name] = struct{}{}
	}
}
