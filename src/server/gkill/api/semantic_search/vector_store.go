package semantic_search

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"time"
)

// textKey は文の見分け（SHA-256 の先頭16バイト）。
//
// ベクトルを記録の ID ではなく文そのもので引くので、編集・削除・遅れて届いた記録を特別扱いしなくてよい。
// 「今ある文のうち、まだベクトルが無いもの」を作れば、いつでも揃う。同じ文の記録は1つで済む。
type textKey [16]byte

func keyOfText(text string) textKey {
	sum := sha256.Sum256([]byte(text))
	return textKey(sum[:len(textKey{})])
}

// ErrInvalidVector は、受け取ったベクトルや文の見分けの形が違うことを表す。
var ErrInvalidVector = errors.New("invalid semantic vector")

// EncodeVector はベクトルを API で送る形（float32 のリトルエンディアン）にする。
func EncodeVector(vector []float32) []byte {
	b := make([]byte, 0, len(vector)*4)
	for _, v := range vector {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

// DecodeVector は EncodeVector の逆。
func DecodeVector(b []byte) ([]float32, error) {
	if len(b) == 0 || len(b)%4 != 0 {
		return nil, fmt.Errorf("%w: %d bytes", ErrInvalidVector, len(b))
	}
	vector := make([]float32, len(b)/4)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return vector, nil
}

func (k textKey) String() string { return hex.EncodeToString(k[:]) }

func parseTextKey(s string) (textKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(textKey{}) {
		return textKey{}, fmt.Errorf("%w: text key = %q", ErrInvalidVector, s)
	}
	return textKey(b), nil
}

// ベクトルのファイルの形（全部リトルエンディアン）:
//
//	識別用の8バイト | ベクトルの長さ uint32 | モデルのバージョンの長さ uint32 | モデルのバージョン
//	記録（固定長の繰り返し）: 文の見分け16 | 倍率 float32 | 値 int8×長さ | CRC32 | 使われなくなった日 uint32
//
// SQLite にしないのは、検索のたびに全部のベクトルと比べるので、1回の読み込みで配列になるほうが速く、
// 書くのも「末尾に足す」だけだから。開きっぱなしにもしない（clear_cache が別のプロセスで消せるように）。
const (
	vectorsMagic       = "GKSVEC01"
	vectorsHeaderBytes = len(vectorsMagic) + 8
	maxVectorDim       = 4096
	maxVersionBytes    = 1024

	recordScaleOffset  = len(textKey{})
	recordValuesOffset = recordScaleOffset + 4
)

// vectorsFileNames は空間 → ベクトルのファイル。文のほうは、画像を探せるようにする前からの名前と形のまま
// （作るのに時間のかかったデータを、そのまま使い続けるため）。
var vectorsFileNames = map[space]string{spaceText: "vectors.bin", spaceImage: "image_vectors.bin"}

// vectorStore は1利用者ぶんのベクトル。ファイルの記録の部分をそのままメモリに持つ。
type vectorStore struct {
	path         string
	modelVersion string
	dim          int // 0 はまだ1件も無い
	records      []byte
	index        map[textKey]int32
	// stamp は最後に読み書きしたときのファイルの大きさと更新時刻。違っていたら読み直す
	stamp fileStamp
}

type fileStamp struct {
	size    int64
	modTime time.Time
}

func stampOf(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{size: -1}
	}
	return fileStamp{size: info.Size(), modTime: info.ModTime()}
}

// openVectorStore はファイルを読む。無い・別のバージョンのモデルのもの・破損しているときは、空として返す
// （作り直せるデータなので、エラーにして検索を止めるより作り直すほうがよい）。
func openVectorStore(path string, modelVersion string) (*vectorStore, error) {
	s := &vectorStore{path: path, modelVersion: modelVersion, index: map[textKey]int32{}, stamp: stampOf(path)}
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("error at read semantic vectors: %w", err)
	}
	if len(content) < vectorsHeaderBytes || string(content[:len(vectorsMagic)]) != vectorsMagic {
		return s, nil
	}
	dim := binary.LittleEndian.Uint32(content[len(vectorsMagic):])
	versionBytes := binary.LittleEndian.Uint32(content[len(vectorsMagic)+4:])
	body := content[vectorsHeaderBytes:]
	if dim == 0 || dim > maxVectorDim || versionBytes > maxVersionBytes || int(versionBytes) > len(body) ||
		string(body[:versionBytes]) != modelVersion {
		return s, nil
	}
	s.dim = int(dim)
	body = body[versionBytes:]

	// 書いている途中で止まると、末尾が切れる。破損した記録から後ろは無いものとして扱い、次に足すときに切り詰める
	count := 0
	for ; (count+1)*s.recordBytes() <= len(body); count++ {
		record := body[count*s.recordBytes() : (count+1)*s.recordBytes()]
		if crc32.ChecksumIEEE(record[:s.crcOffset()]) != binary.LittleEndian.Uint32(record[s.crcOffset():]) {
			break
		}
		s.index[textKey(record[:recordScaleOffset])] = int32(count)
	}
	s.records = body[:count*s.recordBytes()]
	return s, nil
}

func (s *vectorStore) crcOffset() int   { return recordValuesOffset + s.dim }
func (s *vectorStore) recordBytes() int { return s.crcOffset() + 8 }
func (s *vectorStore) count() int       { return len(s.records) / s.recordBytes() }
func (s *vectorStore) headerBytes() int { return vectorsHeaderBytes + len(s.modelVersion) }
func (s *vectorStore) record(i int32) []byte {
	return s.records[int(i)*s.recordBytes() : (int(i)+1)*s.recordBytes()]
}

// isStale は、読んだ後に別のプロセスがファイルを消した・差し替えたかを返す。
func (s *vectorStore) isStale() bool {
	stamp := stampOf(s.path)
	return stamp.size != s.stamp.size || !stamp.modTime.Equal(s.stamp.modTime)
}

// snapshot は、ロックを放した後も読める今の形を返す。
// 記録の部分は後ろに足されるか丸ごと差し替わるだけなので共有できるが、index は add が書き換えるのでコピーする。
func (s *vectorStore) snapshot() *vectorStore {
	return &vectorStore{modelVersion: s.modelVersion, dim: s.dim, records: s.records[:len(s.records):len(s.records)], index: maps.Clone(s.index)}
}

func (s *vectorStore) has(key textKey) bool {
	_, exist := s.index[key]
	return exist
}

// similarity は検索文との近さを返す。ベクトルがまだ無ければ false。
func (s *vectorStore) similarity(query []float32, key textKey) (float32, bool) {
	i, exist := s.index[key]
	if !exist || len(query) != s.dim {
		return 0, false
	}
	record := s.record(i)
	values := record[recordValuesOffset:s.crcOffset()]
	// 境界検査を外す書き換え（query = query[:len(values)]・semantic.Dot の形）は、Go 1.26 では query[j] の検査が
	// 残って効果が無かった（-gcflags='-d=ssa/check_bce/debug=1' で確かめた）。外せるのは2つの合計を交互に足す形を
	// 崩す書き方だけで、足す順が変わると合計がわずかに変わり、近さの順が今と一致しなくなるので入れない
	var sum0, sum1 float32
	j := 0
	for ; j+2 <= len(values); j += 2 {
		sum0 += query[j] * float32(int8(values[j]))
		sum1 += query[j+1] * float32(int8(values[j+1]))
	}
	for ; j < len(values); j++ {
		sum0 += query[j] * float32(int8(values[j]))
	}
	return (sum0 + sum1) * math.Float32frombits(binary.LittleEndian.Uint32(record[recordScaleOffset:])), true
}

// decodeRecord は1件のベクトルを、長さ1に揃えて dst へ書く。
func decodeRecord(dst []float32, record []byte) {
	values := record[recordValuesOffset : recordValuesOffset+len(dst)]
	for i, v := range values {
		dst[i] = float32(int8(v))
	}
	normalize(dst)
}

// vector は文のベクトルを返す。まだ無ければ nil。
func (s *vectorStore) vector(key textKey) []float32 {
	i, exist := s.index[key]
	if !exist {
		return nil
	}
	vector := make([]float32, s.dim)
	decodeRecord(vector, s.record(i))
	return vector
}

// add はベクトルを足す。すでにある文は飛ばす。
func (s *vectorStore) add(vectors map[textKey][]float32) (err error) {
	isNewFile := s.dim == 0
	if isNewFile {
		// 1件目の長さに合わせる。書けなかったら元に戻す（「ファイルがある」扱いのまま残さない）
		for _, vector := range vectors {
			s.dim = len(vector)
			break
		}
		defer func() {
			if err != nil {
				s.dim = 0
			}
		}()
	}

	added := []byte{}
	keys := []textKey{}
	for key, vector := range vectors {
		if s.has(key) {
			continue
		}
		if len(vector) != s.dim || s.dim == 0 || s.dim > maxVectorDim {
			return fmt.Errorf("%w: length = %d", ErrInvalidVector, len(vector))
		}
		record, err := s.encodeRecord(key, vector)
		if err != nil {
			return err
		}
		added = append(added, record...)
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil
	}

	if isNewFile {
		// 別のバージョンのモデルのファイルも、ここで置き換わる
		if err := s.rewrite(added); err != nil {
			return err
		}
	} else if err := s.appendToFile(added); err != nil {
		return err
	}
	for i, key := range keys {
		s.index[key] = int32(s.count() + i)
	}
	s.records = append(s.records, added...)
	return nil
}

// encodeRecord は、いちばん大きい値が127になる倍率で int8 に縮める。
// 1件あたり4分の1になり、近い順の並びは元の値とほぼ変わらない（ADR-0118）。
func (s *vectorStore) encodeRecord(key textKey, vector []float32) ([]byte, error) {
	largest, squares := float32(0), float64(0)
	for _, v := range vector {
		largest = max(largest, v, -v)
		squares += float64(v) * float64(v)
	}
	if math.Abs(squares-1) > 0.01 { // NaN は次の比較で除かれる
		return nil, fmt.Errorf("%w: not normalized", ErrInvalidVector)
	}
	if !(largest > 0) {
		return nil, fmt.Errorf("%w: not a number", ErrInvalidVector)
	}
	scale := largest / 127
	record := make([]byte, 0, s.recordBytes())
	record = append(record, key[:]...)
	record = binary.LittleEndian.AppendUint32(record, math.Float32bits(scale))
	for _, v := range vector {
		record = append(record, byte(int8(math.Round(float64(v/scale)))))
	}
	record = binary.LittleEndian.AppendUint32(record, crc32.ChecksumIEEE(record))
	return binary.LittleEndian.AppendUint32(record, 0), nil
}

// rewrite はファイルを作り直す。途中で止まっても元のファイルが残るよう、別の名前で書いてから置き換える。
func (s *vectorStore) rewrite(records []byte) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("error at create semantic cache dir: %w", err)
	}
	content := make([]byte, 0, s.headerBytes()+len(records))
	content = append(content, vectorsMagic...)
	content = binary.LittleEndian.AppendUint32(content, uint32(s.dim))
	content = binary.LittleEndian.AppendUint32(content, uint32(len(s.modelVersion)))
	content = append(content, s.modelVersion...)
	content = append(content, records...)
	if err := replaceFile(s.path, content); err != nil {
		return err
	}
	s.stamp = stampOf(s.path)
	return nil
}

func (s *vectorStore) appendToFile(records []byte) error {
	if err := appendAt(s.path, int64(s.headerBytes()+len(s.records)), records); err != nil {
		return err
	}
	s.stamp = stampOf(s.path)
	return nil
}

// sweep は、使われなくなって unusedVectorGraceDays 日が過ぎたベクトルを消す。消した件数を返す。
//
// すぐに消さないのは、外付けのディスクの rep が一時的に見えないだけのときに、長い時間をかけて作った
// ベクトルを捨てないため。消した記録を戻したときも、作り直さずに済む。
func (s *vectorStore) sweep(used map[textKey]struct{}, now time.Time) (int, error) {
	today := uint32(now.Unix() / (24 * 60 * 60))
	kept := make([]byte, 0, len(s.records))
	changed := false
	removed := 0
	for i := range int32(s.count()) {
		record := bytes.Clone(s.record(i))
		since := record[s.crcOffset()+4:]
		unusedSince := binary.LittleEndian.Uint32(since)
		_, isUsed := used[textKey(record[:recordScaleOffset])]
		switch {
		case isUsed && unusedSince != 0:
			binary.LittleEndian.PutUint32(since, 0)
			changed = true
		case !isUsed && unusedSince == 0:
			binary.LittleEndian.PutUint32(since, today)
			changed = true
		case !isUsed && today >= unusedSince+unusedVectorGraceDays:
			changed = true
			removed++
			continue
		}
		kept = append(kept, record...)
	}
	if !changed {
		return 0, nil
	}
	if err := s.rewrite(kept); err != nil {
		return 0, err
	}
	s.records = kept
	clear(s.index)
	for i := range int32(s.count()) {
		s.index[textKey(s.record(i)[:recordScaleOffset])] = i
	}
	return removed, nil
}

const unusedVectorGraceDays = 30
