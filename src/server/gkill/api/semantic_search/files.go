package semantic_search

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// FileKind は、中身を調べる処理の種類。
type FileKind string

const (
	// FileKindDocument は文として読むもの（PDF・Office・テキスト・zip など）
	FileKindDocument FileKind = "document"
	// FileKindImage は画像と動画。画像用のモデルがあるときだけ調べる
	FileKindImage FileKind = "image"
	// FileKindAudio は録音。画像用のモデルは音声も聞き取れるので、同じモデルで調べ、画像と同じ所に入れる。
	// 計算に録音の長さの半分ほどの時間がかかるので、画像とは分けて最後に作る
	FileKindAudio FileKind = "audio"
	// FileKindPlugin は、画面で HTML として表示するプラグインの記録（ファイルではないが、中身を区切って作るところは同じ）。
	// 文は「記録の文」（TargetText）、埋め込まれた画像は TargetImage として探す
	FileKindPlugin FileKind = "plugin"
)

// NeedsImageModel は、中身を調べるのに画像用のモデルが要るか。
func (k FileKind) NeedsImageModel() bool { return k == FileKindImage || k == FileKindAudio }

func (k FileKind) extractorVersion() uint32 {
	if k == FileKindPlugin {
		return PluginExtractorVersion
	}
	return ExtractorVersion
}

// allows は、その種類の結果に入れてよい区切りか。
func (k FileKind) allows(target Target) bool {
	if k == FileKindPlugin {
		return target == TargetText || target == TargetImage
	}
	return target == TargetFile || target == TargetImage
}

// PendingFile は、まだ中身を調べていない（調べた後に変わった）ファイルか、プラグインの記録。
type PendingFile struct {
	ID   string
	Path string
	// RepName は、プラグインの記録の記録先。ファイルなら空
	RepName     string
	Size        int64
	ModTime     time.Time
	RelatedTime time.Time
	Kind        FileKind
}

// MaxPendingFiles は、まだ調べていないファイルを1回に返す数の上限。
// 1件でも返すには全部のファイルの大きさと更新日時を見るので、小分けにせず、まとめて返す。
const MaxPendingFiles = 20000

// PendingFilesOptions は探し方。
type PendingFilesOptions struct {
	Kind FileKind
	// Since より前の記録は含めない（ゼロなら全部）
	Since time.Time
	// RetryFailed は、前に開けなかったものも含める
	RetryFailed bool
	// Kyous が nil でなければ、その記録だけ
	Kyous []reps.Kyou
	// Limit は返す数の上限。0 なら、数えるだけで1つも返さない
	Limit int
}

func readFiles(ctx context.Context, repositories *reps.GkillRepositories) ([]reps.IDFKyou, error) {
	files, err := repositories.IDFKyouReps.FindIDFKyou(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return nil, fmt.Errorf("error at read files for semantic search: %w", err)
	}
	return slices.DeleteFunc(files, func(file reps.IDFKyou) bool { return file.IsDeleted }), nil
}

// isMediaRecord は、その記録の中身を画像用のモデルで調べるか（画像・動画・録音）。mu を持った状態で呼ぶ。
func (s *userState) isMediaRecord(id string, c candidate) bool {
	_, isAudio := s.audioIDs[id]
	return c.isMedia || isAudio
}

// readAudioIDs は、まだ調べていないファイルの中に初めて見るものがあれば、どれが録音かを調べて覚える。
// 検索で残った記録からは、画像と動画しか見分けられない。
func (s *userState) readAudioIDs(ctx context.Context, repositories *reps.GkillRepositories, candidates map[string]candidate) error {
	unknown := []string{}
	s.mu.Lock()
	err := s.openFiles()
	if err == nil {
		for id, c := range candidates {
			if _, isExamined := s.files.records[id]; isExamined || c.isMedia || kindOfDataType(c.dataType) != kindFile {
				continue
			}
			if _, isKnown := s.knownFileIDs[id]; !isKnown {
				unknown = append(unknown, id)
			}
		}
	}
	s.mu.Unlock()
	if err != nil || len(unknown) == 0 {
		return err
	}
	files, err := readFiles(ctx, repositories)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range unknown {
		s.knownFileIDs[id] = struct{}{}
	}
	for i := range files {
		if fileKindOf(&files[i]) == FileKindAudio {
			s.audioIDs[files[i].ID] = struct{}{}
		}
	}
	return nil
}

func fileKindOf(file *reps.IDFKyou) FileKind {
	if file.IsImage || file.IsVideo {
		return FileKindImage
	}
	if file.IsAudio {
		return FileKindAudio
	}
	return FileKindDocument
}

// PendingFiles は、まだ調べていないファイルを新しい記録のものから返す。count は Limit に関わらず全部の数。
//
// ファイルは開かない（大きさと更新日時だけを見る）。読めないファイル（外したディスクなど）は、今は無いものとして飛ばす。
func PendingFiles(ctx context.Context, userID string, repositories *reps.GkillRepositories, options PendingFilesOptions) (pending []PendingFile, count Count, err error) {
	textVersion, _ := ModelVersion()
	imageVersion, isImageAvailable := ImageModelVersion()
	if options.Kind.NeedsImageModel() && !isImageAvailable {
		return []PendingFile{}, Count{}, nil
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, Count{}, err
	}
	// 一部だけを調べたときの数は、全体の進み具合にしない
	isWhole := options.Kyous == nil && options.Since.IsZero()
	if isWhole {
		defer state.beginCounting(WorkKind(options.Kind))()
	}
	var wanted map[string]struct{}
	if options.Kyous != nil {
		wanted = make(map[string]struct{}, len(options.Kyous))
		for i := range options.Kyous {
			wanted[options.Kyous[i].ID] = struct{}{}
		}
	}
	isWanted := func(id string, relatedTime time.Time) bool {
		_, exist := wanted[id]
		return !relatedTime.Before(options.Since) && (wanted == nil || exist)
	}
	// 一覧は、ロックを取る前に作っておく（遅いドライブやプラグインを待つ間、その利用者の検索を待たせない）
	var found []PendingFile
	if options.Kind == FileKindPlugin {
		// 応答しないプラグインの分は、今は無いものとして飛ばす
		found, _ = readPluginRecords(ctx, repositories, isWanted)
	} else if found, err = statFiles(ctx, repositories, options.Kind, isWanted); err != nil {
		return nil, Count{}, err
	}
	if ctx.Err() != nil {
		return nil, Count{}, ctx.Err()
	}
	slices.SortFunc(found, func(a, b PendingFile) int {
		return cmp.Or(b.RelatedTime.Compare(a.RelatedTime), strings.Compare(a.ID, b.ID))
	})

	state.mu.Lock()
	defer state.mu.Unlock()
	if err := state.openFiles(); err != nil {
		return nil, Count{}, err
	}
	texts, err := state.openVectors(spaceText, textVersion)
	if err != nil {
		return nil, Count{}, err
	}
	images, err := state.openVectors(spaceImage, imageVersion)
	if err != nil {
		return nil, Count{}, err
	}
	pending = []PendingFile{}
	count.All = len(found)
	for _, file := range found {
		if record, exist := state.indexOf(options.Kind).records[file.ID]; exist && record.isCurrent(file.Size, file.ModTime, options.Kind.extractorVersion()) && !(options.RetryFailed && record.status.IsFailure()) {
			isMissing := func(segment indexedSegment) bool {
				if segment.target == TargetImage {
					return isImageAvailable && !images.has(segment.key)
				}
				return !texts.has(segment.key)
			}
			if !slices.ContainsFunc(record.segments, isMissing) {
				continue
			}
		}
		count.Pending++
		if len(pending) < options.Limit {
			pending = append(pending, file)
		}
	}
	state.isTextWork = false
	if isWhole {
		state.countWork(WorkKind(options.Kind), count)
	}
	return pending, count, nil
}

// statFiles は、種類が kind のファイルの大きさと更新日時を見る。
func statFiles(ctx context.Context, repositories *reps.GkillRepositories, kind FileKind, isWanted func(id string, relatedTime time.Time) bool) ([]PendingFile, error) {
	files, err := readFiles(ctx, repositories)
	if err != nil {
		return nil, err
	}
	found := []PendingFile{}
	for i := range files {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		file := &files[i]
		if fileKindOf(file) != kind || !isWanted(file.ID, file.RelatedTime) {
			continue
		}
		// 環境変数を展開しない。組み立て済みのパスを展開すると、「.${無い変数}.」という名前が「..」になり、rep のフォルダの外へ出る
		if file.ContentPath == "" {
			continue
		}
		path := file.ContentPath
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		found = append(found, PendingFile{ID: file.ID, Path: path, Size: info.Size(), ModTime: info.ModTime(), RelatedTime: file.RelatedTime, Kind: kind})
	}
	return found, nil
}

// readPluginRecords は、画面で HTML として表示するプラグインの記録を読む。
// 組み込みの種類（kc や timeis）として出す記録は、ほかの記録と同じように読まれるので入れない。
// isComplete が false なら、応答しなかったプラグインがある。
func readPluginRecords(ctx context.Context, repositories *reps.GkillRepositories, isWanted func(id string, relatedTime time.Time) bool) (records []PendingFile, isComplete bool) {
	ctx = reps.WithFindWarnings(ctx)
	latest := map[string]reps.Kyou{}
	for _, plugin := range repositories.PluginReps {
		manifest := plugin.GetManifest()
		if !manifest.EmitsKyouOrDefault() {
			continue
		}
		kyousOfRep, err := plugin.FindKyous(ctx, &find.FindQuery{OnlyLatestData: true})
		if err != nil {
			reps.AppendPluginFindWarning(ctx, manifest.Name)
			continue
		}
		for _, kyous := range kyousOfRep {
			for _, kyou := range kyous {
				if current, exist := latest[kyou.ID]; !exist || kyou.UpdateTime.After(current.UpdateTime) {
					latest[kyou.ID] = kyou
				}
			}
		}
	}
	records = []PendingFile{}
	for id, kyou := range latest {
		if kyou.IsDeleted || find.IsBuiltinKyouDataType(kyou.DataType) || !isWanted(id, kyou.RelatedTime) {
			continue
		}
		records = append(records, PendingFile{ID: id, RepName: kyou.RepName, ModTime: kyou.UpdateTime, RelatedTime: kyou.RelatedTime, Kind: FileKindPlugin})
	}
	return records, len(reps.PluginFindWarnings(ctx)) == 0
}

// ExtractedFile は、ファイルの中身を調べた結果。
type ExtractedFile struct {
	ID       string
	Kind     FileKind
	Size     int64
	ModTime  time.Time
	Status   FileStatus
	Segments []FileSegment
}

// MaxSegmentsPerFile は1つのファイルから取り出す場所の数の上限。
const MaxSegmentsPerFile = maxSegmentsPerFile

// KeyOfText は文から作るキーを返す。
func KeyOfText(text string) string { return keyOfText(text).String() }

// KeyOfContent は画像の中身から作るキーを返す。同じ画像が何枚あっても、計算は1回で済む。
func KeyOfContent(content []byte) string { return keyOfText(string(content)).String() }

// KeyOfReader は KeyOfContent と同じ見分けを、全体をメモリーに置かずに計算する。
func KeyOfReader(r io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, r); err != nil {
		return "", err
	}
	return textKey(hash.Sum(nil)[:len(textKey{})]).String(), nil
}

// AddFiles は調べた結果を保存し、ベクトルがまだ無いもののキーを返す。
func AddFiles(userID string, files []ExtractedFile) (missing []string, err error) {
	if !IsEnabled() {
		return nil, ErrDisabled
	}
	textVersion, isTextAvailable := ModelVersion()
	imageVersion, isImageAvailable := ImageModelVersion()
	if !isTextAvailable {
		return nil, ErrModelVersionMismatch
	}
	// recordsOf は files と同じ順の、保存する形
	recordsOf := make([]fileRecord, len(files))
	for i, file := range files {
		if _, err := ParseFileKind(string(file.Kind)); err != nil {
			return nil, err
		}
		if file.ID == "" || !file.Status.IsKnown() || len(file.Segments) > maxSegmentsPerFile {
			return nil, fmt.Errorf("%w: file %q", ErrInvalidFile, file.ID)
		}
		record := fileRecord{size: file.Size, modTime: file.ModTime.UnixNano(), version: file.Kind.extractorVersion(), status: file.Status}
		for _, segment := range file.Segments {
			key, err := parseTextKey(segment.Key)
			if err != nil {
				return nil, err
			}
			if !file.Kind.allows(segment.Target) {
				return nil, fmt.Errorf("%w: segment target %q", ErrInvalidFile, segment.Target)
			}
			record.segments = append(record.segments, indexedSegment{
				target: segment.Target, key: key,
				locator: clipBytes(segment.Locator, maxLocatorBytes), excerpt: clipBytes(segment.Excerpt, maxExcerptBytes),
			})
		}
		recordsOf[i] = record
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if err := state.openFiles(); err != nil {
		return nil, err
	}
	// ファイルとプラグインの記録は、別のファイルに入れる
	toPut := map[*fileIndex]map[string]fileRecord{state.files: {}, state.plugins: {}}
	for i, file := range files {
		toPut[state.indexOf(file.Kind)][file.ID] = recordsOf[i]
	}
	for index, records := range toPut {
		if err := index.put(records); err != nil {
			return nil, err
		}
	}
	idsByKind := map[WorkKind][]string{}
	for _, file := range files {
		state.fileWork = WorkKind(file.Kind)
		idsByKind[state.fileWork] = append(idsByKind[state.fileWork], file.ID)
	}
	for kind, ids := range idsByKind {
		state.addFileWork(kind, ids)
	}
	texts, err := state.openVectors(spaceText, textVersion)
	if err != nil {
		return nil, err
	}
	images, err := state.openVectors(spaceImage, imageVersion)
	if err != nil {
		return nil, err
	}
	missing = []string{}
	seen := map[unit]struct{}{}
	for _, record := range recordsOf {
		for _, segment := range record.segments {
			u := unit{target: segment.target, key: segment.key}
			if _, exist := seen[u]; exist {
				continue
			}
			seen[u] = struct{}{}
			if (segment.target.space() == spaceText && !texts.has(segment.key)) || (segment.target == TargetImage && isImageAvailable && !images.has(segment.key)) {
				missing = append(missing, segment.key.String())
			}
		}
	}
	return missing, nil
}

// clipBytes は、文字の途中で切らずに max バイトまでにする。
func clipBytes(text string, max int) string {
	if len(text) <= max {
		return text
	}
	for max > 0 && !utf8.RuneStart(text[max]) {
		max--
	}
	return text[:max]
}
