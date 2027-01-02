package sdk

// 差分判定に mtime を使わない理由と、世代の単位をフォルダだけにしない理由:
// documents/adr/0303-plugin-cache-use-crc32-and-size.md

// source.go は Google Takeout のようなZIPで届く書き出しをスキャンする。
//
// **ZIPしか読まない。展開済みのフォルダは読まない。**
// そしてZIPを展開もしない。archive/zip のストリームからそのまま読む。
//
// gkill本体の handle_browse_zip_contents.go はZIPを caches/zip_cache/ へ丸ごと展開するが、
// あれは画面でZIPの中身をたどるための仕組みで、ここでは真似しない。
//   - Takeout は展開後で数 GB あり、ディスクに二重に置くことになる
//   - あちらのキャッシュのキーは sha1(パス) だけなので、中身を差し替えても古い展開が残る
//
// fitbit と位置情報の2つが同じものを必要としたのでSDKに置いた。その後 archived_git_commit_log
// （zip の Git リポジトリ）と chatgpt / claudeai（エクスポート ZIP。ADR-0310）も使うようになり、
// 5本で共通。claudecode だけは JSONL のフォルダを読むので ZIP を扱わない。

import (
	"archive/zip"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-zglob"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

const (
	// maxEntrySize は1エントリの展開後サイズの上限。ヘッダにこれより大きいサイズが書かれたエントリは読まない。
	// 実データの最大は Timeline Edits.json の数 MB、旧形式の Records.json でも 1GB 前後で 2GiB を下回るので、
	// 実データを弾かない位置に置いてある。
	maxEntrySize = 2 << 30 // 2GiB

	// maxEntryCount は1つのZIPから受け取るエントリ数の上限。
	// 実データは万件規模。桁が違うものは、破損しているか細工されているとみなす。
	maxEntryCount = 1 << 20

	// suspiciousExpandRatio は「展開後の合計 ÷ ZIPのサイズ」の警告しきい値。
	// 実データは 数 GB / 数百 MB = 十数倍。展開はしないので止めはせず、知らせるだけ。
	suspiciousExpandRatio = 200

	// zipEntrySeparator はZIPのパスとエントリ名を繋ぐ区切り。
	// Java の jar URL と同じ慣習。この文字列を解析して元に戻すことはしない
	// （ArchivePath / EntryName を別フィールドで持つ）ので、
	// ファイル名に "!" が含まれていても問題にならない。
	zipEntrySeparator = "!/"
)

// SourceEntry は取り込み対象の1エントリ。ZIPの中のファイル1つを指す。
type SourceEntry struct {
	// Path は差分キャッシュのキーにする一意な名前。"<ZIPの絶対パス>!/<ZIP内のパス>"。
	// 設定画面や詳細画面にそのまま出るので読める形にしてある。
	Path string

	// Name はベース名。"steps_2024-04-01.csv" など。
	Name string

	// EntryName はZIP内のパス。区切りは常に "/"（ZIPの仕様）。
	// filepath ではなく path で扱うこと。
	EntryName string

	// ArchivePath はこのエントリを含むZIPの絶対パス。
	ArchivePath string

	// ExportID は取り込み世代の識別子。
	// 「同じ世代（分割された -001 -002 …）の寄与は足す。
	//   違う世代の同じ日は足さずに新しい世代を採る」の単位になる。
	ExportID string

	// MtimeUnix はエントリの更新時刻。
	//
	// Takeout は書き出し時刻を全エントリに同じ値で入れるので、
	// 実質「その世代がいつ作られたか」を表す。世代の新旧はこれで決める。
	// **エントリの中身が変わったかの判定には使えない**（同じ世代の全エントリが同値）。
	// そちらは CRC32 を使うこと。
	MtimeUnix int64

	// Size は展開後のサイズ。中央ディレクトリから取るので展開は要らない。
	Size int64

	// CRC32 は中央ディレクトリに書かれている中身のCRC32。**差分判定はこれで行う。**
	// 汎用フラグ bit 3 が立っていてもローカルヘッダ側が0になるだけで、
	// 中央ディレクトリには入っている。
	CRC32 uint32

	zipFile *zip.File
	archive *archiveReader
}

// Open はエントリの中身を読むReaderを返す。必ず Close すること。
//
// 途中でやめてよい（形式判定は先頭64KBしか読まない）。
// 同じ SourceSet の別のエントリと並行に開いてよい。
// archive/zip は Open ごとに io.SectionReader を作るので、
// 共有している *os.File の読み出し位置は動かない。
func (e SourceEntry) Open() (io.ReadCloser, error) {
	if e.zipFile == nil {
		return nil, fmt.Errorf("source entry %s is not openable", e.Path)
	}
	reader, err := e.zipFile.Open()
	if err != nil {
		return nil, fmt.Errorf("error at open zip entry %s: %w", e.Path, err)
	}
	// ヘッダのサイズが実際と違うZIPを止める。
	// archive/zip は最後まで読んでからでないと食い違いに気づかない。
	return &limitedReadCloser{inner: reader, remain: e.Size + 1}, nil
}

// ReadHead は先頭 n バイトまでを読む。形式判定に使う。
// エントリが n より小さければその長さだけ返る。
func (e SourceEntry) ReadHead(n int) ([]byte, error) {
	if int64(n) > e.Size {
		n = int(e.Size)
	}
	if n <= 0 {
		return nil, nil
	}
	reader, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()

	head := make([]byte, n)
	read, err := io.ReadFull(reader, head)
	if err != nil && read == 0 {
		return nil, err
	}
	return head[:read], nil
}

// ReadAllLimited は中身を全部読む。limit を超えたらエラーにする。
// 丸ごとメモリに載せるパーサ（Timeline Edits.json など）のための上限。
func ReadAllLimited(reader io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("entry is larger than %d bytes", limit)
	}
	return body, nil
}

// limitedReadCloser はヘッダに書かれたサイズを超えて読めないようにする。
type limitedReadCloser struct {
	inner  io.ReadCloser
	remain int64
}

func (l *limitedReadCloser) Read(p []byte) (int, error) {
	if l.remain <= 0 {
		return 0, errors.New("zip entry is longer than its header claims")
	}
	if int64(len(p)) > l.remain {
		p = p[:l.remain]
	}
	n, err := l.inner.Read(p)
	l.remain -= int64(n)
	return n, err
}

func (l *limitedReadCloser) Close() error { return l.inner.Close() }

// SourceProblemKind はスキャンで見つかった問題の種類。
type SourceProblemKind string

const (
	// ProblemSpannedArchive は分割ZIP（.z01 .z02 … と .zip の組）。
	ProblemSpannedArchive SourceProblemKind = "spanned_archive"
	// ProblemExtractedFolder はZIPが無く展開済みのファイルだけがある場所。
	ProblemExtractedFolder SourceProblemKind = "extracted_folder"
	// ProblemNestedZip はZIPの中のZIP。中には入らない。
	ProblemNestedZip SourceProblemKind = "nested_zip"
	// ProblemBrokenArchive は開けなかったZIP。
	ProblemBrokenArchive SourceProblemKind = "broken_archive"
	// ProblemEncryptedEntry はパスワード付きのエントリ。
	ProblemEncryptedEntry SourceProblemKind = "encrypted_entry"
	// ProblemHugeEntry は上限を超える大きさがヘッダに書かれたエントリ。
	ProblemHugeEntry SourceProblemKind = "huge_entry"
	// ProblemMixedExports は1つのフォルダに時期の違う書き出しが混ざっている。
	ProblemMixedExports SourceProblemKind = "mixed_exports"
	// ProblemMissingPattern は何にもマッチしなかった指定。
	ProblemMissingPattern SourceProblemKind = "missing_pattern"
)

// SourceProblem はスキャンで見つかった問題。
//
// スキャンは止めずに設定画面に出して知らせる。1つの破損したZIPで全部を止めない。
type SourceProblem struct {
	Kind SourceProblemKind
	Path string
	// Message は OpenSources に渡した言語の文。そのまま設定画面に出せる。
	// キャッシュに保存するプラグインは、言語が変わったらキャッシュごと作り直すこと（古い言語の文が残る）。
	Message string
}

// ExportInfo は取り込み世代1つぶん。
type ExportInfo struct {
	// ExportID は世代の識別子。
	ExportID string
	// Dir はZIPを含むフォルダ。
	Dir string
	// ArchivePaths はこの世代に属するZIP（分割なら複数）。
	ArchivePaths []string
	// NewestMtimeUnix はエントリ更新時刻の最大。世代の新旧はこれで決める。
	NewestMtimeUnix int64
	// EntryCount は採用したエントリ数。
	EntryCount int
}

// SourceSet は開いたZIP一式。
// エントリを読み終わるまでZIPを開いたままにする必要があるので、必ず Close すること。
type SourceSet struct {
	lang     string
	entries  []SourceEntry
	exports  []ExportInfo
	problems []SourceProblem
	closers  []io.Closer
	// source は展開した取り込み元。スキャンで読めなかった場所も覚えている（SplitMissing）。
	source ExpandedSource
}

// Entries は見つかった全エントリを返す。
func (s *SourceSet) Entries() []SourceEntry { return s.entries }

// Exports は世代ごとの情報を新しい順に返す。
func (s *SourceSet) Exports() []ExportInfo { return s.exports }

// Problems はスキャンで見つかった問題を返す。
func (s *SourceSet) Problems() []SourceProblem { return s.problems }

// Close は開いたZIPを全部閉じる。
func (s *SourceSet) Close() error {
	if s == nil {
		return nil
	}
	var closeErrors []error
	for _, closer := range s.closers {
		if err := closer.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	s.closers = nil
	return errors.Join(closeErrors...)
}

// OpenSources は取り込み元のパターンからZIPを探して開き、中のエントリを列挙する。
//
// patterns はワイルドカード・先頭の ~ ・環境変数を展開したうえで解決する
// （ExpandSourcePatterns と同じ）。フォルダは再帰的にスキャンし、
// ファイルはそれ自体がZIPのときだけ使う。**ZIP以外は読まない。**
//
// accept が非nilならZIP内のパスを渡して選別する。万件規模のうち必要なのは2割弱、
// といった絞り込みをここでやると持つ構造体が減る。
//
// 返した *SourceSet は必ず Close すること。
//
// lang は警告（SourceProblem.Message）の言語（LanguageOf(cfg)）。
func OpenSources(lang string, patterns []string, accept func(entryName string) bool) (*SourceSet, error) {
	expanded := ExpandSourcePatterns(patterns)
	set := &SourceSet{lang: lang, source: expanded}
	for _, missing := range expanded.Missing {
		set.problems = append(set.problems, SourceProblem{
			Kind:    ProblemMissingPattern,
			Path:    missing,
			Message: T(lang, "SOURCE_PROBLEM_MISSING_PATTERN"),
		})
	}

	archives, walkErr := set.findArchives(expanded.Dirs, expanded.Files)
	for _, archivePath := range archives {
		set.openArchive(archivePath, accept)
	}
	set.buildExports()
	return set, walkErr
}

// findArchives はスキャン対象のZIPを集める。
// ついでに「ZIPが無いのにデータらしきファイルがある場所」を見つけて報告する。
func (s *SourceSet) findArchives(dirs []string, files []string) ([]string, error) {
	found := map[string]bool{}
	archives := []string{}
	var walkErrors []error

	add := func(candidate string) {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			abs = candidate
		}
		if found[abs] {
			return
		}
		found[abs] = true
		archives = append(archives, abs)
	}

	for _, dir := range dirs {
		zipCount, looseCount := 0, 0
		err := filepath.WalkDir(dir, func(walkPath string, entry fs.DirEntry, err error) error {
			if err != nil {
				s.source.MarkUnreadable(walkPath)
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(walkPath)) {
			case ".zip":
				zipCount++
				add(walkPath)
			case ".csv", ".json":
				looseCount++
			}
			return nil
		})
		if err != nil {
			walkErrors = append(walkErrors, err)
		}
		if zipCount == 0 && looseCount != 0 {
			abs, absErr := filepath.Abs(dir)
			if absErr != nil {
				abs = dir
			}
			s.problems = append(s.problems, SourceProblem{
				Kind:    ProblemExtractedFolder,
				Path:    abs,
				Message: T(s.lang, "SOURCE_PROBLEM_EXTRACTED_FOLDER"),
			})
		}
	}

	for _, file := range files {
		if strings.EqualFold(filepath.Ext(file), ".zip") {
			add(file)
			continue
		}
		s.problems = append(s.problems, SourceProblem{
			Kind:    ProblemExtractedFolder,
			Path:    file,
			Message: T(s.lang, "SOURCE_PROBLEM_NOT_ZIP"),
		})
	}

	slices.Sort(archives)
	return archives, errors.Join(walkErrors...)
}

// openArchive はZIPを1つ開いてエントリを取り込む。
func (s *SourceSet) openArchive(archivePath string, accept func(entryName string) bool) {
	// 分割ZIP（.z01 .z02 … と .zip の組）は archive/zip では読めない。
	// 最後の .zip だけは開けてしまうことがあり、そのときエントリの中身は
	// 前のボリュームにあるので読むと不正な値が返る。開く前に見分けて丸ごと拒否する。
	//
	// Google Takeout の -001 -002 は分割ZIPではない。
	// あれはそれぞれ単独で開ける完全なZIPなのでここには引っかからない。
	if siblings := spannedSiblings(archivePath); len(siblings) != 0 {
		s.problems = append(s.problems, SourceProblem{
			Kind:    ProblemSpannedArchive,
			Path:    archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_SPANNED_ARCHIVE", "sibling", filepath.Base(siblings[0])),
		})
		return
	}

	file, err := os.Open(archivePath)
	if err != nil {
		s.source.MarkUnreadable(archivePath)
		s.problems = append(s.problems, SourceProblem{
			Kind: ProblemBrokenArchive, Path: archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_OPEN_FAILED", "error", err.Error()),
		})
		return
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		s.source.MarkUnreadable(archivePath)
		s.problems = append(s.problems, SourceProblem{
			Kind: ProblemBrokenArchive, Path: archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_STAT_FAILED", "error", err.Error()),
		})
		return
	}
	archive := &archiveReader{inner: file}
	reader, err := zip.NewReader(archive, info.Size())
	if err != nil {
		_ = file.Close()
		// 書きかけ・同期の途中のこともあるので、前に読めた中身の行は残す
		s.source.MarkUnreadable(archivePath)
		s.problems = append(s.problems, SourceProblem{
			Kind: ProblemBrokenArchive, Path: archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_BROKEN_ZIP", "error", err.Error()),
		})
		return
	}
	if len(reader.File) > maxEntryCount {
		_ = file.Close()
		s.problems = append(s.problems, SourceProblem{
			Kind: ProblemBrokenArchive, Path: archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_TOO_MANY_ENTRIES", "count", len(reader.File)),
		})
		return
	}
	archive.opened.Store(true)
	// ここから先、file は SourceSet が閉じる。エントリを読むのに要る。
	s.closers = append(s.closers, file)

	exportID := ExportIDOf(archivePath)
	declaredTotal := int64(0)

	for _, zipFile := range reader.File {
		entryName := DecodeZipEntryName(zipFile)

		// ディレクトリのエントリ。Takeout には1件も無いが、他のZIPには有る。
		if strings.HasSuffix(entryName, "/") || zipFile.FileInfo().IsDir() {
			continue
		}
		// 通常ファイル以外は読まない。シンボリックリンクはこれで除外される
		// （中身はリンク先の文字列で、たどるとZIPの外に出られる）。
		if !zipFile.Mode().IsRegular() {
			continue
		}
		// パスワード付きは読めない。
		if zipFile.Flags&0x1 != 0 {
			s.problems = append(s.problems, SourceProblem{
				Kind: ProblemEncryptedEntry, Path: archivePath + zipEntrySeparator + entryName,
				Message: T(s.lang, "SOURCE_PROBLEM_ENCRYPTED_ENTRY"),
			})
			continue
		}
		// ZIPの中のZIPには入らない。
		// 入るには内側を丸ごとメモリかディスクに置く必要があり、
		// 「展開しない」方針に合わない。見つけたことだけ知らせる。
		if strings.EqualFold(path.Ext(entryName), ".zip") {
			s.problems = append(s.problems, SourceProblem{
				Kind: ProblemNestedZip, Path: archivePath + zipEntrySeparator + entryName,
				Message: T(s.lang, "SOURCE_PROBLEM_NESTED_ZIP"),
			})
			continue
		}
		if zipFile.UncompressedSize64 > maxEntrySize {
			s.problems = append(s.problems, SourceProblem{
				Kind: ProblemHugeEntry, Path: archivePath + zipEntrySeparator + entryName,
				Message: T(s.lang, "SOURCE_PROBLEM_HUGE_ENTRY", "bytes", zipFile.UncompressedSize64),
			})
			continue
		}
		declaredTotal += int64(zipFile.UncompressedSize64)

		baseName := path.Base(entryName)
		if baseName == "" || baseName == "." || baseName == "/" {
			continue
		}
		if accept != nil && !accept(entryName) {
			continue
		}

		s.entries = append(s.entries, SourceEntry{
			Path:        archivePath + zipEntrySeparator + entryName,
			Name:        baseName,
			EntryName:   entryName,
			ArchivePath: archivePath,
			ExportID:    exportID,
			MtimeUnix:   zipFile.Modified.Unix(),
			Size:        int64(zipFile.UncompressedSize64),
			CRC32:       zipFile.CRC32,
			zipFile:     zipFile,
			archive:     archive,
		})
	}

	if info.Size() > 0 && declaredTotal/info.Size() > suspiciousExpandRatio {
		s.problems = append(s.problems, SourceProblem{
			Kind: ProblemHugeEntry, Path: archivePath,
			Message: T(s.lang, "SOURCE_PROBLEM_EXPAND_RATIO", "ratio", declaredTotal/info.Size()),
		})
	}
}

// buildExports は世代ごとの情報をまとめ、新しい順に並べる。
func (s *SourceSet) buildExports() {
	byID := map[string]*ExportInfo{}
	for _, entry := range s.entries {
		export, exist := byID[entry.ExportID]
		if !exist {
			export = &ExportInfo{ExportID: entry.ExportID, Dir: filepath.Dir(entry.ArchivePath)}
			byID[entry.ExportID] = export
		}
		export.EntryCount++
		if entry.MtimeUnix > export.NewestMtimeUnix {
			export.NewestMtimeUnix = entry.MtimeUnix
		}
		if !slices.Contains(export.ArchivePaths, entry.ArchivePath) {
			export.ArchivePaths = append(export.ArchivePaths, entry.ArchivePath)
		}
	}
	for _, export := range byID {
		slices.Sort(export.ArchivePaths)
		s.exports = append(s.exports, *export)
	}
	// 新しい書き出しが先。同着はIDの降順（日付入りのフォルダ名で新しい方が勝つ）。
	slices.SortFunc(s.exports, func(a, b ExportInfo) int {
		if a.NewestMtimeUnix != b.NewestMtimeUnix {
			return cmp.Compare(b.NewestMtimeUnix, a.NewestMtimeUnix)
		}
		return cmp.Compare(b.ExportID, a.ExportID)
	})

	// 1つのフォルダに時期の違う書き出しが混ざっていたら知らせる。
	// 世代の識別子に書き出し時刻を混ぜてあるので合算はされないが、
	// 置き方としては分けたほうが分かりやすい。
	dirExports := map[string]int{}
	for _, export := range s.exports {
		dirExports[export.Dir]++
	}
	for dir, count := range dirExports {
		if count > 1 {
			s.problems = append(s.problems, SourceProblem{
				Kind:    ProblemMixedExports,
				Path:    dir,
				Message: T(s.lang, "SOURCE_PROBLEM_MIXED_EXPORTS", "count", count),
			})
		}
	}
}

// SplitZipEntryPath は SourceEntry.Path をZIPのパスとエントリ名に分ける。
// ZIP内のエントリでなければ ok=false。表示用で、取り込みの判定には使わない。
func SplitZipEntryPath(entryPath string) (archivePath string, entryName string, ok bool) {
	index := strings.LastIndex(entryPath, zipEntrySeparator)
	if index < 0 {
		return "", "", false
	}
	return entryPath[:index], entryPath[index+len(zipEntrySeparator):], true
}

// DecodeZipEntryName はZIPエントリのファイル名をUTF-8に変換する。
//
// ZIP仕様では汎用フラグ bit 11 (0x800) が立っていればUTF-8。
// そうでない場合、日本語環境では Shift_JIS (CP932) が使われることが多いため、
// UTF-8でなければ Shift_JIS としてデコードを試みる。
// gkill本体の handle_browse_zip_contents.go と同じ判定にしてある。
//
// なお Google Takeout は bit 11 を立てて書くので、実データではこの変換は走らない。
func DecodeZipEntryName(zipFile *zip.File) string {
	name := zipFile.Name

	// UTF-8フラグが立っている場合はそのまま
	if !zipFile.NonUTF8 {
		return name
	}
	// 既にvalid UTF-8ならそのまま（pure ASCIIを含む）
	if utf8.ValidString(name) {
		return name
	}
	decoded, _, err := transform.String(japanese.ShiftJIS.NewDecoder(), name)
	if err != nil {
		return name // 変換失敗時は元のまま
	}
	return decoded
}

// spannedSiblings は分割ZIPの相棒（.z01 .z02 …）を探す。
//
// 拡張子が .z<数字> のものだけを相棒とみなす。
// Google Takeout の -001 -002 は拡張子が .zip なので引っかからない。
func spannedSiblings(archivePath string) []string {
	base := strings.TrimSuffix(archivePath, filepath.Ext(archivePath))
	siblings := []string{}
	for i := 1; i <= 99; i++ {
		candidate := fmt.Sprintf("%s.z%02d", base, i)
		if _, err := os.Stat(candidate); err != nil {
			break
		}
		siblings = append(siblings, candidate)
	}
	return siblings
}

// ExportIDOf はZIPのパスから取り込み世代の識別子を作る。
//
// 基本はフォルダで、利用者の ~/Kyou/GoogleTakeout_<端末>_<日付>/ という慣習に合う。
// 名前から書き出し時刻が読めるときは、それも混ぜる。
//
// **フォルダだけを世代の単位にしてはいけない。** 同じフォルダに翌月の書き出しを
// 足したときに両方が同じ世代になり、歩数のような合計する指標が2倍になる。
// 分割された -1-001 -1-002 … は書き出し時刻が同じなので、正しく1つの世代にまとまる。
func ExportIDOf(archivePath string) string {
	dir := filepath.Dir(archivePath)
	if stamp := TakeoutStamp(filepath.Base(archivePath)); stamp != "" {
		return dir + "|" + stamp
	}
	return dir
}

// TakeoutStamp は "takeout-20260601T000000Z-1-001.zip" から "20260601T000000Z" を取り出す。
// Takeout の名前でなければ空を返す。
func TakeoutStamp(baseName string) string {
	const prefix = "takeout-"
	const stampLen = len("20260601T000000Z")
	if len(baseName) < len(prefix)+stampLen {
		return ""
	}
	if !strings.EqualFold(baseName[:len(prefix)], prefix) {
		return ""
	}
	stamp := baseName[len(prefix) : len(prefix)+stampLen]
	for i := range stampLen {
		switch i {
		case 8:
			if stamp[i] != 'T' && stamp[i] != 't' {
				return ""
			}
		case stampLen - 1:
			if stamp[i] != 'Z' && stamp[i] != 'z' {
				return ""
			}
		default:
			if stamp[i] < '0' || stamp[i] > '9' {
				return ""
			}
		}
	}
	return strings.ToUpper(stamp)
}

// ---- 取り込み元の指定の展開 ----
//
// fitbit と位置情報で完全に同じものを持っていたのでここへ移した。

// ExpandedSource はパターンを展開した結果。
type ExpandedSource struct {
	// Dirs は再帰的にスキャンするディレクトリ。
	Dirs []string
	// Files は直接対象にするファイル。
	Files []string
	// Missing は実在しなかった、あるいは何にもマッチしなかったパターン。
	Missing []string
	// Exclude はスキャンで中に入らないフォルダ（PrepareSources が入れる保管先。ShouldSkipDir で見る）。
	Exclude []string

	// patterns は展開する前の指定（絶対パス）。presence は確かめられなかった場所の記録（source_presence.go）。
	patterns []string
	presence *sourcePresence
}

// ParseSourcePatterns は設定値をパターンのリストにする。
// 設定は文字列(改行区切り)でも配列でも書ける。
//
//	"source_dirs": "C:\\a\nC:\\b"
//	"source_dirs": ["C:\\a", "C:\\b"]
//
// 先頭の ~ と環境変数を展開する。空なら defaults を使う（空文字の要素は無視する）。
func ParseSourcePatterns(value any, defaults ...string) []string {
	written := splitSourcePatterns(value)
	if len(written) == 0 {
		written = splitSourcePatterns(defaults)
	}
	var patterns []string
	for _, pattern := range written {
		patterns = append(patterns, expandSourceDir(pattern))
	}
	return patterns
}

// ConfiguredSourceDirs は config.json に書かれた取り込み元を、書かれたまま返す。無い・空なら空。
//
// 設定画面の取り込み元の欄には、ParseSourcePatterns ではなくこちらの値を入れる。保存は欄の値をそのまま書き戻すので、
// 展開した値を入れると $GKILL_USER_DATA/… や ~/… が絶対パスに変わり、データを別の場所へ移したあとの新しいファイルを取り込めない（ADR-0331）。
func ConfiguredSourceDirs(cfg Config) []string {
	return splitSourcePatterns(cfg[ConfigKeySourceDirs])
}

// splitSourcePatterns は設定値を1指定ずつに分ける。前後の空白と空行は除き、~ と環境変数は展開しない。
func splitSourcePatterns(value any) []string {
	var patterns []string
	add := func(text string) {
		for line := range strings.SplitSeq(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				patterns = append(patterns, line)
			}
		}
	}
	switch v := value.(type) {
	case string:
		add(v)
	case []string:
		for _, s := range v {
			add(s)
		}
	case []any:
		for _, e := range v {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	}
	return patterns
}

// ExpandHome は先頭の ~ をホームディレクトリに展開する。
//
// Windowsサービスとして動くgkillでは実行アカウントのホームになる点に注意
// (LocalSystemなら systemprofile)。確実に指定したいときは絶対パスを使う。
func ExpandHome(pathValue string) string {
	if pathValue != "~" && !strings.HasPrefix(pathValue, "~/") && !strings.HasPrefix(pathValue, `~\`) {
		return pathValue
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return pathValue
	}
	if pathValue == "~" {
		return home
	}
	return filepath.Join(home, pathValue[2:])
}

// HasGlobMeta はパターンにワイルドカードが含まれるかを判定する。
func HasGlobMeta(pattern string) bool {
	return strings.ContainsAny(pattern, "*?[")
}

// globWalk は下のフォルダまで全部たどる展開（テストで、使われたかを見るために差し替える）。
var globWalk = zglob.Glob

// expandGlob は、ワイルドカードを含む指定に一致するパスを返す。
//
// go-zglob は「〈フォルダ〉/Name_*」のような指定でも、〈フォルダ〉の下を全部たどる。
// * は / をまたがないので、深い所に一致するものは無い。最後の区切りにだけ * がある指定は、
// 〈フォルダ〉の一覧を1回読むだけにする（本体の rep の展開と同じ。ADR-0211）。
func expandGlob(pattern string) ([]string, error) {
	parent, ok := singleLevelGlobParent(pattern)
	if !ok {
		return globWalk(pattern)
	}
	// 大文字と小文字の扱いなどの規則を変えないように、一致の判定は go-zglob の正規表現を使う
	matcher, err := zglob.New(pattern)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(parent)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || filepath.Dir(parent) == parent {
		// ドライブやルートの直下の指定は、go-zglob では全部たどったうえで必ず0件になる。0件のままにして、たどるのだけをやめる
		return nil, nil
	}
	// 読めないフォルダを「0件」とみなさない（〈名前〉_* の指定では、0件だと警告が出ず、読めないことに気づけない）
	entries, err := readDir(parent)
	if err != nil {
		return nil, err
	}
	matches := []string{}
	for _, entry := range entries {
		if candidate := filepath.ToSlash(filepath.Join(parent, entry.Name())); matcher.Match(candidate) {
			matches = append(matches, candidate)
		}
	}
	return matches, nil
}

// singleLevelGlobParent は、指定がフォルダ1つの一覧を読むだけで展開できるとき、そのフォルダを返す。
// 展開できるのは、* が最後の区切りにだけある絶対パス。
// 階層をまたぐ書き方（** と、/ にも一致しうる { } [ ] !( )）と、go-zglob が特別に扱うもの（環境変数・.. ・
// エスケープの \ ・ネットワークの共有）は対象にしない。迷うものは false を返せば、今までどおり全部たどる。
func singleLevelGlobParent(pattern string) (string, bool) {
	slashed := filepath.ToSlash(pattern)
	if !filepath.IsAbs(pattern) || strings.HasPrefix(slashed, "//") || strings.ContainsAny(slashed, `{}[$\`) ||
		strings.Contains(slashed, "**") || strings.Contains(slashed, "!(") || strings.Contains(slashed, "..") {
		return "", false
	}
	parent, name := filepath.Split(filepath.Clean(pattern))
	if strings.Contains(parent, "*") || !strings.Contains(name, "*") {
		return "", false
	}
	return filepath.Clean(parent), true
}

// ExpandSourcePatterns はパターンを実在するパスへ展開する。
//
// ワイルドカード(* ** ? [])を含むパターンはグロブ展開し、
// マッチしたものがディレクトリなら再帰スキャンの対象、ファイルならそのまま対象にする。
//
// ただし * を含まないパターンは、書いたとおりの名前が実在すればそれを使う。
// [ ] はフォルダ名にも使える文字で、go-zglob は 0.0.9 から [ だけでも文字の範囲と見なすため、
// 先に見ないと実在する「logs[old]」が0件になる。
func ExpandSourcePatterns(patterns []string) ExpandedSource {
	result := ExpandedSource{presence: newSourcePresence()}
	seen := map[string]bool{}

	classify := func(candidate string) bool {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			abs = candidate
		}
		if seen[abs] {
			return true
		}
		info, err := os.Stat(abs)
		if err != nil {
			return false
		}
		seen[abs] = true
		if info.IsDir() {
			result.Dirs = append(result.Dirs, abs)
		} else {
			result.Files = append(result.Files, abs)
		}
		return true
	}

	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		result.patterns = append(result.patterns, absolutePath(pattern))
		if !strings.Contains(pattern, "*") && classify(pattern) {
			continue
		}
		if !HasGlobMeta(pattern) {
			result.Missing = append(result.Missing, pattern)
			continue
		}
		matches, err := expandGlob(pattern)
		if err == nil && len(matches) == 0 && isOptionalUserDataPattern(pattern) {
			continue
		}
		if err != nil || len(matches) == 0 {
			result.Missing = append(result.Missing, pattern)
			continue
		}
		matched := false
		for _, match := range matches {
			if classify(match) {
				matched = true
			}
		}
		if !matched {
			result.Missing = append(result.Missing, pattern)
		}
	}
	return result
}
