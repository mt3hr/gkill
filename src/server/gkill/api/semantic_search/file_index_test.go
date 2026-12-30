package semantic_search

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func openTestFileIndex(t *testing.T, path string) *fileIndex {
	t.Helper()
	index, err := openFileIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func testFileRecord(size int64) fileRecord {
	return fileRecord{size: size, modTime: 1000, version: ExtractorVersion, status: FileStatusOK, segments: []indexedSegment{
		{target: TargetFile, key: keyOfText(fmt.Sprint(size)), locator: "page:1", excerpt: "先頭の文"},
		{target: TargetImage, key: keyOfText("image"), locator: ""},
	}}
}

// putFile は1件ずつ足す。まとめて足すと map の順に書かれ、どれが最後の記録かが決まらない。
func putFile(t *testing.T, index *fileIndex, id string, record fileRecord) {
	t.Helper()
	if err := index.put(map[string]fileRecord{id: record}); err != nil {
		t.Fatal(err)
	}
}

func fileIDsOf(index *fileIndex) []string {
	ids := []string{}
	for id := range index.records {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func TestFileIndexAppendsAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testuser", filesFileName)
	index := openTestFileIndex(t, path)
	failed := fileRecord{size: 3, modTime: -1, version: ExtractorVersion, status: FileStatusBroken}
	putFile(t, index, "a", testFileRecord(1))
	putFile(t, index, "b", failed)
	other := openTestFileIndex(t, path)

	// 同じ ID は後の行が勝つ
	putFile(t, index, "a", testFileRecord(2))
	if index.isStale() {
		t.Error("自分で書いた後に「ほかで変わった」と見ている")
	}
	if !other.isStale() {
		t.Error("ほかで足されたことに気付いていない")
	}
	want := map[string]fileRecord{"a": testFileRecord(2), "b": failed}
	for name, got := range map[string]*fileIndex{"書いた側": index, "開き直した側": openTestFileIndex(t, path)} {
		if !reflect.DeepEqual(got.records, want) {
			t.Errorf("%s: 記録 = %+v, want %+v", name, got.records, want)
		}
	}
}

// 書いている途中で電源が落ちると末尾が切れる。読める所までを使い、次に足すときに続きから書く。
func TestFileIndexRecoversFromBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), filesFileName)
	index := openTestFileIndex(t, path)
	putFile(t, index, "a", testFileRecord(1))
	putFile(t, index, "b", testFileRecord(2))
	second := index.end
	putFile(t, index, "c", testFileRecord(3))
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 1バイトだけを変える。CRC を見なければ、違う中身のまま読めてしまう所（文のキーと、記録の ID）を選ぶ
	flipped := func(at int64) []byte {
		b := bytes.Clone(content)
		b[at] ^= 0xff
		return b
	}
	for name, broken := range map[string]struct {
		content []byte
		want    []string
	}{
		"最後の記録が途中まで":       {content[:len(content)-1], []string{"a", "b"}},
		"最後の記録の長さが途中まで":    {content[:second+3], []string{"a", "b"}},
		"最後の記録の CRC が合わない": {flipped(int64(len(content)) - 3), []string{"a", "b"}},
		"最初の記録の CRC が合わない": {flipped(int64(len(filesMagic)) + 9), []string{}},
		"長さが大きすぎる":         {append(bytes.Clone(content[:second]), bytes.Repeat([]byte{0xff}, 100)...), []string{"a", "b"}},
		"種類を表すバイトの途中まで":    {content[:4], []string{}},
		"空":      {nil, []string{}},
		"別のファイル": {[]byte("this is not a file index at all"), []string{}},
	} {
		if err := os.WriteFile(path, broken.content, 0o600); err != nil {
			t.Fatal(err)
		}
		recovered := openTestFileIndex(t, path)
		if got := fileIDsOf(recovered); !slices.Equal(got, broken.want) {
			t.Errorf("%s: 読めた記録 = %v, want %v", name, got, broken.want)
		}
		// 壊れた部分の後ろではなく、読めた所の続きに書くので、開き直しても足した記録が読める
		putFile(t, recovered, "d", testFileRecord(4))
		reopened := openTestFileIndex(t, path)
		if got, want := fileIDsOf(reopened), append(slices.Clone(broken.want), "d"); !slices.Equal(got, want) {
			t.Errorf("%s: 足した後に読めた記録 = %v, want %v", name, got, want)
		}
		if !reflect.DeepEqual(reopened.records["d"], testFileRecord(4)) {
			t.Errorf("%s: 足した記録の中身が違う: %+v", name, reopened.records["d"])
		}
	}
}

// 要らない行が増えたら、今の記録だけに書き直す。書き直しても中身は変わらず、続きから足せる。
func TestFileIndexSweepRewritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), filesFileName)
	index := openTestFileIndex(t, path)
	records := map[string]fileRecord{}
	for i := range fileIndexRewriteMin - 1 {
		records[fmt.Sprintf("%04d", i)] = testFileRecord(int64(i))
	}
	if err := index.put(records); err != nil {
		t.Fatal(err)
	}
	sizeOf := func() int64 {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	full := sizeOf()

	// 書いた行が少ないうちは、要らない分が多くても書き直さない
	isUsed := func(id string) bool { return id < "0010" }
	if err := index.sweep(isUsed); err != nil {
		t.Fatal(err)
	}
	if len(index.records) != 10 || sizeOf() != full {
		t.Errorf("記録 = %d 件・大きさ = %d, want 10 件・%d のまま", len(index.records), sizeOf(), full)
	}

	putFile(t, index, "0000", testFileRecord(5))
	other := openTestFileIndex(t, path)
	if err := index.sweep(isUsed); err != nil {
		t.Fatal(err)
	}
	if sizeOf() >= full/10 {
		t.Errorf("書き直した後の大きさ = %d（前は %d）", sizeOf(), full)
	}
	if index.isStale() || !other.isStale() {
		t.Errorf("書き直しの後: 自分 = %v・ほか = %v, want false・true", index.isStale(), other.isStale())
	}
	putFile(t, index, "9999", testFileRecord(6))
	reopened := openTestFileIndex(t, path)
	if !reflect.DeepEqual(reopened.records, index.records) || len(reopened.records) != 11 || reopened.records["0000"].size != 5 {
		t.Errorf("書き直した後の記録 = %v", fileIDsOf(reopened))
	}
}

func TestFileRecordIsCurrent(t *testing.T) {
	modTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	record := fileRecord{size: 10, modTime: modTime.UnixNano(), version: ExtractorVersion}
	old := record
	old.version--
	for name, tc := range map[string]struct {
		record  fileRecord
		size    int64
		modTime time.Time
		want    bool
	}{
		"同じ":        {record, 10, modTime, true},
		"大きさが違う":    {record, 11, modTime, false},
		"更新日時が違う":   {record, 10, modTime.Add(time.Second), false},
		"前の調べ方で調べた": {old, 10, modTime, false},
	} {
		if got := tc.record.isCurrent(tc.size, tc.modTime, ExtractorVersion); got != tc.want {
			t.Errorf("%s: isCurrent = %v, want %v", name, got, tc.want)
		}
	}
}
