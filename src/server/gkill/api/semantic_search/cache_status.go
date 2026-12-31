package semantic_search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// WorkKind は、意味検索用のデータを作る仕事の種類。
type WorkKind string

const (
	WorkText     WorkKind = "text"
	WorkDocument WorkKind = "document"
	WorkImage    WorkKind = "image"
	WorkAudio    WorkKind = "audio"
	WorkPlugin   WorkKind = "plugin"
)

// WorkKinds は仕事の種類の全部。
var WorkKinds = []WorkKind{WorkText, WorkPlugin, WorkDocument, WorkImage, WorkAudio}

// Work は1種類の仕事の進み具合。数えるのは、文なら違う文の数、プラグインなら記録の数、ほかはファイルの数。
type Work struct {
	// Total は、最後に数えたときの全部の数（作り終えたものも含む）。0 なら、まだ数えていない
	Total int `json:"total"`
	// Pending は、最後に数えたときの未処理の数、CountedAt はその日時。Done は、その後に終わった数
	Pending   int       `json:"pending"`
	CountedAt time.Time `json:"counted_at"`
	Done      int       `json:"done"`
	// FirstDoneAt と LastDoneAt は、CountedAt の後に終わったものの最初と最後の日時
	FirstDoneAt time.Time `json:"first_done_at"`
	LastDoneAt  time.Time `json:"last_done_at"`
	// LastActiveAt は、1件の途中（ページの多い PDF など）でも、最後にデータが増えた日時
	LastActiveAt time.Time `json:"last_active_at"`
	// SecondsPerItem は、最近の1件あたりの時間。分からなければ 0
	SecondsPerItem float64 `json:"seconds_per_item"`
	// IsCounting は、今ちょうど数え直しているところか（数え終わるまで、ほかの値は前に数えたときのもの）。StatusOfUser だけが入れる
	IsCounting bool `json:"-"`
}

// Remaining は残りの数。
func (w Work) Remaining() int { return max(0, w.Pending-w.Done) }

// runningWindow のあいだに終わったものがあれば、今も動いているとみなす。
const runningWindow = 3 * time.Minute

// IsRunning は、今もデータを作っているところか。
func (w Work) IsRunning(now time.Time) bool {
	return now.Sub(w.LastDoneAt) < runningWindow || now.Sub(w.LastActiveAt) < runningWindow
}

// CacheStatus は、意味検索の様子。記録は調べず、前に数えた値とキャッシュの見出しだけから作る。
type CacheStatus struct {
	IsEnabled bool
	// ModelVersion と ImageModelVersion は入っているモデル。無ければ空
	ModelVersion      string
	ImageModelVersion string
	TextVectors       int
	ImageVectors      int
	// Files は調べたファイルの数（状態ごと）
	Files map[FileStatus]int
	// FailedFiles は、開けなかったファイルの記録の ID と理由（新しく調べたものとは限らない。FailedFilesLimit 件まで）
	FailedFiles []FailedFile
	Works       map[WorkKind]Work
	CacheBytes  int64
}

// FailedFile は中身を調べられなかったファイル。
type FailedFile struct {
	ID     string
	Status FileStatus
}

// FailedFilesLimit は CacheStatus.FailedFiles の数の上限。
const FailedFilesLimit = 100

const statusFileName = "status.json"

// StatusOfUser は利用者の意味検索の様子を返す。
func StatusOfUser(ctx context.Context, userID string) (*CacheStatus, error) {
	status := &CacheStatus{IsEnabled: IsEnabled(), Files: map[FileStatus]int{}, FailedFiles: []FailedFile{}, Works: map[WorkKind]Work{}}
	if !status.IsEnabled {
		return status, nil
	}
	status.ModelVersion, _ = ModelVersion()
	status.ImageModelVersion, _ = ImageModelVersion()
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if err := state.openFiles(); err != nil {
		return nil, err
	}
	for _, id := range sortedKeys(state.files.records) {
		fileStatus := state.files.records[id].status
		status.Files[fileStatus]++
		if fileStatus.IsFailure() && len(status.FailedFiles) < FailedFilesLimit {
			status.FailedFiles = append(status.FailedFiles, FailedFile{ID: id, Status: fileStatus})
		}
	}
	for _, sp := range spaces {
		version, isAvailable := modelVersionOf(sp)
		if !isAvailable {
			continue
		}
		vectors, err := state.openVectors(sp, version)
		if err != nil {
			return nil, err
		}
		if sp == spaceImage {
			status.ImageVectors = vectors.count()
		} else {
			status.TextVectors = vectors.count()
		}
	}
	state.loadWorks()
	for kind, work := range state.works {
		// 作っている途中で消されると、数え直すまで全部の数が分からない。「残り 0件」に見えるので出さない
		if !work.CountedAt.IsZero() {
			status.Works[kind] = *work
		}
	}
	for kind := range state.counting {
		work := status.Works[kind]
		work.IsCounting = true
		status.Works[kind] = work
	}
	err = filepath.WalkDir(state.dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if info, err := entry.Info(); err == nil {
			status.CacheBytes += info.Size()
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("error at measure semantic cache: %w", err)
	}
	return status, nil
}

// loadWorks は前の進み具合を読む。mu を持った状態で呼ぶ。読めなければ空から始める（数え直せば済む）。
// 読んだ後や保存した後にファイルが消されていたら、覚えていた分も捨てる（出し続けると、作り終えたように見える）。
func (s *userState) loadWorks() {
	path := filepath.Join(s.dir, statusFileName)
	if s.works != nil {
		if !s.isWorksOnDisk {
			return
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			return
		}
		s.isWorksOnDisk, s.worksSavedAt = false, time.Time{}
		clear(s.doneFiles)
	}
	s.works = map[WorkKind]*Work{}
	if b, err := os.ReadFile(path); err == nil {
		s.isWorksOnDisk = true
		if json.Unmarshal(b, &s.works) != nil {
			clear(s.works)
		}
	}
}

func (s *userState) work(kind WorkKind) *Work {
	s.loadWorks()
	if s.works[kind] == nil {
		s.works[kind] = &Work{}
	}
	return s.works[kind]
}

// saveWorks は進み具合を保存する。進み具合が残らなくてもデータの作成は続けられるので、失敗は記録するだけにする。
func (s *userState) saveWorks() {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at create semantic cache directory", "error", fmt.Sprintf("%q", err))
		return
	}
	b, err := json.Marshal(s.works)
	if err == nil {
		err = replaceFile(filepath.Join(s.dir, statusFileName), b)
	}
	if err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at save semantic cache progress", "error", fmt.Sprintf("%q", err))
	} else {
		s.isWorksOnDisk = true
	}
	s.worksSavedAt = time.Now()
}

// beginCounting は、数えている間だけ StatusOfUser に「数えている」と出す。返した関数を、数え終わったら呼ぶ。mu を持たない状態で呼ぶ。
func (s *userState) beginCounting(kind WorkKind) (end func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counting == nil {
		s.counting = map[WorkKind]int{}
	}
	s.counting[kind]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.counting[kind]--; s.counting[kind] <= 0 {
			delete(s.counting, kind)
		}
	}
}

// countWork は、数え直した結果を覚える。mu を持った状態で呼ぶ。
func (s *userState) countWork(kind WorkKind, count Count) {
	work := s.work(kind)
	delete(s.doneFiles, kind)
	*work = Work{Total: count.All, Pending: count.Pending, CountedAt: time.Now(), LastDoneAt: work.LastDoneAt, LastActiveAt: work.LastActiveAt, SecondsPerItem: work.SecondsPerItem}
	s.saveWorks()
}

// maxWorkGap より間が空いたら、止まっていたとみなして、速さの計算に入れない。
const maxWorkGap = 10 * time.Minute

// addWork は、終わった数を足す。mu を持った状態で呼ぶ。
func (s *userState) addWork(kind WorkKind, done int) {
	if done == 0 {
		return
	}
	now := time.Now()
	work := s.work(kind)
	// 作り始めるときは必ず数え直すので、前に終わったのが数え直すより前なら、その間は止まっていた。
	// 止まっていた時間を入れると、再開した直後の残り時間が長く出すぎる
	startedAt := work.LastDoneAt
	if work.CountedAt.After(startedAt) {
		startedAt = work.CountedAt
	}
	if gap := now.Sub(startedAt); gap < maxWorkGap {
		perItem := gap.Seconds() / float64(done)
		if work.SecondsPerItem == 0 {
			work.SecondsPerItem = perItem
		}
		// 1件ごとの差が大きいので、ならして見積もる
		work.SecondsPerItem += (perItem - work.SecondsPerItem) * 0.1
	}
	if work.Done == 0 {
		work.FirstDoneAt = now
	}
	work.Done += done
	work.LastDoneAt = now
	if now.Sub(s.worksSavedAt) > 30*time.Second || work.Remaining() == 0 {
		s.saveWorks()
	}
}

// addFileWork は、調べ終えたファイルを数える。mu を持った状態で呼ぶ。
//
// 開けなかった画像を外すときなど、同じファイルの結果は何度か届く。毎回数えると、残りが実際より少なく出て、数え直したときに増える。
func (s *userState) addFileWork(kind WorkKind, ids []string) {
	if s.doneFiles == nil {
		s.doneFiles = map[WorkKind]map[string]struct{}{}
	}
	if s.doneFiles[kind] == nil {
		s.doneFiles[kind] = map[string]struct{}{}
	}
	before := len(s.doneFiles[kind])
	for _, id := range ids {
		s.doneFiles[kind][id] = struct{}{}
	}
	s.addWork(kind, len(s.doneFiles[kind])-before)
}

// ParseFileKind は、API で渡された種類を読む。
func ParseFileKind(kind string) (FileKind, error) {
	switch FileKind(strings.TrimSpace(kind)) {
	case FileKindDocument:
		return FileKindDocument, nil
	case FileKindImage:
		return FileKindImage, nil
	case FileKindAudio:
		return FileKindAudio, nil
	case FileKindPlugin:
		return FileKindPlugin, nil
	}
	return "", fmt.Errorf("%w: kind %q is not one of document, image, audio, plugin", ErrInvalidFile, kind)
}
