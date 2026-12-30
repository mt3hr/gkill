package semantic_search

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ErrInvalidFile は、保存できない形の結果が渡されたことを表す。
var ErrInvalidFile = errors.New("invalid extracted file")

// FileStatus はファイルの中身を調べた結果。FileStatusOK のほかは、検索できない理由。
type FileStatus string

const (
	FileStatusOK FileStatus = "ok"
	// FileStatusEmpty は、開けたが、探せる文も画像も無かった
	FileStatusEmpty FileStatus = "empty"
	// FileStatusPartial は、大きいので途中（上限）までを調べた
	FileStatusPartial     FileStatus = "partial"
	FileStatusUnsupported FileStatus = "unsupported"
	FileStatusEncrypted   FileStatus = "encrypted"
	FileStatusBroken      FileStatus = "broken"
	FileStatusTooLarge    FileStatus = "too_large"
	FileStatusTimeout     FileStatus = "timeout"
	// FileStatusMissingTool は、要る外部ツール（ffmpeg など）が無くて開けなかった。入れれば開けるので、失敗とは分ける
	FileStatusMissingTool FileStatus = "missing_tool"
)

// IsFailure は、ファイルの側に原因があって調べられなかったか（--retry_failed の対象）。
func (s FileStatus) IsFailure() bool {
	return s == FileStatusBroken || s == FileStatusTimeout || s == FileStatusMissingTool
}

// IsKnown は使ってよい値か。
func (s FileStatus) IsKnown() bool {
	switch s {
	case FileStatusOK, FileStatusPartial, FileStatusEmpty, FileStatusUnsupported, FileStatusEncrypted, FileStatusBroken, FileStatusTooLarge, FileStatusTimeout, FileStatusMissingTool:
		return true
	}
	return false
}

// FileSegment は、ファイルの中の1か所。1つのファイルは何か所にも分かれる。
type FileSegment struct {
	// Target は TargetFile（文）か TargetImage（画像）。プラグインの本文の文なら TargetText
	Target Target
	Key    string
	// Locator は、元のファイルのどこか（page:3 / entry:a/b.txt / sheet:表1!A1:F40 / slide:2 / time:12.5。組み合わせは / でつなぐ）。
	// ファイル全体なら空
	Locator string
	// Excerpt は、その場所の文の先頭（画像なら空）。人や AI が、どこで当たったかを見分けるために見せる
	Excerpt string
}

// fileRecord は1つのファイルを調べた結果。
type fileRecord struct {
	// size と modTime が同じなら、中身は変わっていないとみなして開かない
	size     int64
	modTime  int64
	version  uint32
	status   FileStatus
	segments []indexedSegment
}

type indexedSegment struct {
	target  Target
	key     textKey
	locator string
	excerpt string
}

// isFileName は、中身ではなくファイルの名前から作ったものか。
func (s indexedSegment) isFileName() bool { return s.locator == LocatorFileName }

// LocatorFileName は、ファイルの名前から作ったものを表す場所。
const LocatorFileName = "file_name"

// fileIndex は「ファイルの記録の ID → 調べた結果」。ファイルの形:
//
//	ファイルの種類を表す8バイト | 1件（長さ uint32 | CRC32 | 中身）の繰り返し
//
// 末尾に足していき、同じ ID は後のものが勝つ。途中で切れていたら、そこから後ろは無いものとして扱う。
type fileIndex struct {
	path    string
	records map[string]fileRecord
	end     int64
	written int
	stamp   fileStamp
}

const (
	filesFileName = "files.bin"
	// pluginsFileName は、プラグインの記録の本文を調べた結果。形は files.bin と同じ
	pluginsFileName     = "plugin_contents.bin"
	filesMagic          = "GKSFIL01"
	maxFileRecordBytes  = 64 << 20
	maxSegmentsPerFile  = 2000
	maxExcerptBytes     = 600
	maxLocatorBytes     = 1024
	fileIndexRewriteMin = 1000
)

func openFileIndex(path string) (*fileIndex, error) {
	index := &fileIndex{path: path, records: map[string]fileRecord{}, stamp: stampOf(path)}
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return index, nil
		}
		return nil, fmt.Errorf("error at read semantic file index: %w", err)
	}
	if len(content) < len(filesMagic) || string(content[:len(filesMagic)]) != filesMagic {
		return index, nil
	}
	at := len(filesMagic)
	for at+8 <= len(content) {
		size := int(binary.LittleEndian.Uint32(content[at:]))
		if size > maxFileRecordBytes || at+8+size > len(content) {
			break
		}
		body := content[at+8 : at+8+size]
		if crc32.ChecksumIEEE(body) != binary.LittleEndian.Uint32(content[at+4:]) {
			break
		}
		id, record, ok := decodeFileRecord(body)
		if !ok {
			break
		}
		index.records[id] = record
		index.written++
		at += 8 + size
	}
	index.end = int64(at)
	return index, nil
}

func (f *fileIndex) isStale() bool {
	stamp := stampOf(f.path)
	return stamp.size != f.stamp.size || !stamp.modTime.Equal(f.stamp.modTime)
}

func appendText(b []byte, text string) []byte {
	b = binary.AppendUvarint(b, uint64(len(text)))
	return append(b, text...)
}

func encodeFileRecord(id string, record fileRecord) []byte {
	body := appendText(nil, id)
	body = binary.AppendVarint(body, record.size)
	body = binary.AppendVarint(body, record.modTime)
	body = binary.AppendUvarint(body, uint64(record.version))
	body = appendText(body, string(record.status))
	body = binary.AppendUvarint(body, uint64(len(record.segments)))
	for _, segment := range record.segments {
		body = appendText(body, string(segment.target))
		body = append(body, segment.key[:]...)
		body = appendText(body, segment.locator)
		body = appendText(body, segment.excerpt)
	}
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(body)))
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(body))
	return append(b, body...)
}

// byteReader は、足りなければ failed を立てて空を返す読み手。
type byteReader struct {
	rest   []byte
	failed bool
}

func (r *byteReader) bytes(n uint64) []byte {
	if r.failed || n > uint64(len(r.rest)) {
		r.failed = true
		return nil
	}
	b := r.rest[:n]
	r.rest = r.rest[n:]
	return b
}

func (r *byteReader) uvarint() uint64 {
	v, n := binary.Uvarint(r.rest)
	if n <= 0 {
		r.failed = true
		return 0
	}
	r.rest = r.rest[n:]
	return v
}

func (r *byteReader) varint() int64 {
	v, n := binary.Varint(r.rest)
	if n <= 0 {
		r.failed = true
		return 0
	}
	r.rest = r.rest[n:]
	return v
}

func (r *byteReader) text() string { return string(r.bytes(r.uvarint())) }

func decodeFileRecord(body []byte) (string, fileRecord, bool) {
	r := &byteReader{rest: body}
	id := r.text()
	record := fileRecord{size: r.varint(), modTime: r.varint(), version: uint32(r.uvarint()), status: FileStatus(r.text())}
	count := r.uvarint()
	if count > maxSegmentsPerFile {
		return "", fileRecord{}, false
	}
	for range count {
		segment := indexedSegment{target: Target(r.text())}
		if key := r.bytes(uint64(len(textKey{}))); !r.failed {
			segment.key = textKey(key)
		}
		segment.locator, segment.excerpt = r.text(), r.text()
		if r.failed {
			return "", fileRecord{}, false
		}
		record.segments = append(record.segments, segment)
	}
	return id, record, !r.failed && len(r.rest) == 0
}

// put は調べた結果を末尾に足す。
func (f *fileIndex) put(records map[string]fileRecord) error {
	if len(records) == 0 {
		return nil
	}
	added := []byte{}
	for id, record := range records {
		added = append(added, encodeFileRecord(id, record)...)
	}
	if f.end == 0 {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
			return fmt.Errorf("error at create semantic cache dir: %w", err)
		}
		if err := replaceFile(f.path, append([]byte(filesMagic), added...)); err != nil {
			return err
		}
		f.end = int64(len(filesMagic))
	} else if err := appendAt(f.path, f.end, added); err != nil {
		return err
	}
	f.end += int64(len(added))
	f.written += len(records)
	for id, record := range records {
		f.records[id] = record
	}
	f.stamp = stampOf(f.path)
	return nil
}

// sweep は、記録が無くなったファイルの分を消す。書き直すのは、要らない分が半分を超えたときだけ。
func (f *fileIndex) sweep(isUsed func(id string) bool) error {
	for id := range f.records {
		if !isUsed(id) {
			delete(f.records, id)
		}
	}
	if f.written < fileIndexRewriteMin || f.written < 2*len(f.records) {
		return nil
	}
	content := []byte(filesMagic)
	for id, record := range f.records {
		content = append(content, encodeFileRecord(id, record)...)
	}
	if err := replaceFile(f.path, content); err != nil {
		return err
	}
	f.end, f.written, f.stamp = int64(len(content)), len(f.records), stampOf(f.path)
	return nil
}

// replaceFile は、別の名前で書いてから置き換える（途中で止まっても元のファイルが残る）。
func replaceFile(path string, content []byte) error {
	temporaryPath := path + ".tmp"
	if err := os.WriteFile(temporaryPath, content, 0o600); err != nil {
		return errors.Join(fmt.Errorf("error at write semantic cache: %w", err), os.Remove(temporaryPath))
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return errors.Join(fmt.Errorf("error at replace semantic cache: %w", err), os.Remove(temporaryPath))
	}
	return nil
}

// appendAt は end の位置から書く。前回の書き込みが途中で切れていたら、その切れ端は消える。
func appendAt(path string, end int64, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("error at open semantic cache: %w", err)
	}
	err = file.Truncate(end)
	if err == nil {
		_, err = file.WriteAt(content, end)
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("error at write semantic cache: %w", err)
	}
	return nil
}

// isCurrent は、ファイルの大きさと更新日時が同じで、今の調べ方（version）で調べたものか。
func (r fileRecord) isCurrent(size int64, modTime time.Time, version uint32) bool {
	return r.size == size && r.modTime == modTime.UnixNano() && r.version == version
}

// ExtractorVersion は中身の取り出し方のバージョン。分け方・対応する形式を変えたら上げる（全部のファイルを調べ直す。
// 中身の文が同じ部分のベクトルは、文の見分けで見つかるので計算し直さない）。
const ExtractorVersion = 1

// PluginExtractorVersion は、プラグインの本文の取り出し方のバージョン。変えたら上げる（全部の本文を受け取り直す）。
const PluginExtractorVersion = 2
