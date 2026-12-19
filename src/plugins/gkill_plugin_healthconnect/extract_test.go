package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// openSingleEntry は ZIP を開いて health_connect_export.db のエントリを1つ返す。
func openSingleEntry(t *testing.T, dir string) sdk.SourceEntry {
	t.Helper()
	sources, err := openSources("ja", []string{filepath.ToSlash(dir)})
	if err != nil {
		t.Fatalf("openSources: %v", err)
	}
	t.Cleanup(func() { _ = sources.Close() })
	if len(sources.Entries()) != 1 {
		t.Fatalf("エントリ数 = %d, want 1", len(sources.Entries()))
	}
	return sources.Entries()[0]
}

// 取り込んだあと、展開したファイルは残らない。
func TestIngestSnapshotLeavesNoExtractedFiles(t *testing.T) {
	f := newHCFixture(t)
	f.interval("steps_record_table", "count", "s1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 10000, appPhone, 1)
	source := writeExport(t, t.TempDir(), "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	dir := filepath.Join(t.TempDir(), "extract", "1")

	result, err := ingestSnapshot(openSingleEntry(t, source), dir)
	if err != nil {
		t.Fatalf("ingestSnapshot: %v", err)
	}
	if days := daysOf(result); days[seriesSteps+"|2024-01-01"] != 10000 {
		t.Errorf("歩数 = %v", days)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read extract dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("展開したファイルが残っている: %v", entries)
	}
}

// SQLite でない中身は展開しない。
func TestExtractSnapshotRejectsNonSQLite(t *testing.T) {
	source := filepath.Join(t.TempDir(), "HealthConnect_TestPhone_20240101")
	writeExportZip(t, source, "export.zip", exportDBName, []byte("this is not a database, just text padding"), testExportTime)
	dir := filepath.Join(t.TempDir(), "extract")
	_, err := extractSnapshot(openSingleEntry(t, source), dir)
	if !errors.Is(err, errNotSQLite) {
		t.Fatalf("err = %v, want errNotSQLite", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("展開したファイルが残っている: %v", entries)
	}
}

// ZIP の CRC32 が合わない（中身が破損した）ときはエラーにし、途中のファイルを消す。
func TestExtractSnapshotRemovesPartialFileOnChecksumError(t *testing.T) {
	f := newHCFixture(t)
	body := f.bytes()
	// 無圧縮（Store）で書き、中身の後ろのほうを1バイト書き換える。先頭のヘッダは正しいままなので、
	// 読み終わりの CRC32 の確認で初めて食い違いに気づく
	buffer := &bytes.Buffer{}
	writer := zip.NewWriter(buffer)
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: exportDBName, Method: zip.Store, Modified: testExportTime})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if _, err := entry.Write(body); err != nil {
		t.Fatalf("write entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	broken := buffer.Bytes()
	index := bytes.Index(broken, body[:64])
	if index < 0 {
		t.Fatal("ZIP の中に中身が見つからない")
	}
	broken[index+len(body)-10] ^= 0xff
	source := filepath.Join(t.TempDir(), "HealthConnect_TestPhone_20240101")
	if err := os.MkdirAll(source, os.ModePerm); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "export.zip"), broken, 0o600); err != nil {
		t.Fatalf("write zip: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "extract")
	if _, err := extractSnapshot(openSingleEntry(t, source), dir); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("err = %v, want zip.ErrChecksum", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("途中のファイルが残っている: %v", entries)
	}
}

// 構築の始めに、自分のプロセスの展開フォルダは無条件に、他のプロセスのものは古いものだけ消す。
func TestCleanupExtractDirs(t *testing.T) {
	t.Setenv("GKILL_HOME", "")
	pluginDir := t.TempDir()
	root := extractRoot(pluginDir)
	own := ownExtractDir(pluginDir)
	fresh := filepath.Join(root, strconv.Itoa(os.Getpid()+1))
	stale := filepath.Join(root, strconv.Itoa(os.Getpid()+2))
	for _, dir := range []string{own, fresh, stale} {
		if err := os.MkdirAll(dir, os.ModePerm); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "export-1.db"), []byte("x"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	old := time.Now().Add(-staleExtractAge - time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	cleanupExtractDirs(pluginDir, time.Now())
	for dir, want := range map[string]bool{own: false, fresh: true, stale: false} {
		_, err := os.Stat(dir)
		if exists := err == nil; exists != want {
			t.Errorf("%s: exists = %v, want %v", filepath.Base(dir), exists, want)
		}
	}
}
