package gkill_server_api

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeZip は指定エントリを持つZIPを一時ファイルへ書き、そのパスを返す。
func makeZip(t *testing.T, entries map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestExtractZip_NormalExtraction(t *testing.T) {
	zipPath := makeZip(t, map[string][]byte{
		"a.txt":     []byte("hello"),
		"sub/b.txt": []byte("world"),
	})
	cacheDir := filepath.Join(t.TempDir(), "cache")

	if err := extractZip(zipPath, cacheDir); err != nil {
		t.Fatalf("normal zip should extract: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(cacheDir, "a.txt"))
	if err != nil || string(got) != "hello" {
		t.Errorf("a.txt not extracted correctly: %q %v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(cacheDir, "sub", "b.txt"))
	if err != nil || string(got) != "world" {
		t.Errorf("sub/b.txt not extracted correctly: %q %v", got, err)
	}
}

func TestExtractZip_RejectsCompressionBomb(t *testing.T) {
	// 2MB の同一バイトは高圧縮比になり、maxZipCompressRatio(200) を超える。
	bomb := bytes.Repeat([]byte("A"), 2*1024*1024)
	zipPath := makeZip(t, map[string][]byte{"bomb.txt": bomb})
	cacheDir := filepath.Join(t.TempDir(), "cache")

	err := extractZip(zipPath, cacheDir)
	if err == nil || !strings.Contains(err.Error(), "zip bomb") {
		t.Fatalf("compression bomb should be rejected, got: %v", err)
	}
	// 中途半端な展開物（.tmp）を残さない。
	if _, statErr := os.Stat(cacheDir + ".tmp"); statErr == nil {
		t.Error("tmp dir should be cleaned up after rejection")
	}
}

// makeZipDeclaringSize は、中身は空のまま展開後のサイズだけを declared と記録したZIPを作る。
// 上限の判定は宣言サイズで行うので、実際に巨大なファイルを書かずに境界を確かめられる。
func makeZipDeclaringSize(t *testing.T, declared uint64) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "declared.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	if _, err := zw.CreateRaw(&zip.FileHeader{
		Name:               "big.bin",
		Method:             zip.Store,
		UncompressedSize64: declared,
	}); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

// 展開後の総量は 10GB まで。定数を参照せず値を直接書き、意図しない変更で失敗するようにする。
func TestExtractZip_TotalSizeLimitIs10GB(t *testing.T) {
	const tenGB = uint64(10 * 1024 * 1024 * 1024)
	const limitMessage = "total uncompressed size exceeds limit"

	t.Run("10GBを1バイトでも超えたら拒否する", func(t *testing.T) {
		cacheDir := filepath.Join(t.TempDir(), "cache")
		err := extractZip(makeZipDeclaringSize(t, tenGB+1), cacheDir)
		if err == nil || !strings.Contains(err.Error(), limitMessage) {
			t.Fatalf("zip over 10GB should be rejected by total size, got: %v", err)
		}
		if _, statErr := os.Stat(cacheDir + ".tmp"); !os.IsNotExist(statErr) {
			t.Errorf("tmp dir should be cleaned up after rejection: %v", statErr)
		}
	})

	t.Run("ちょうど10GBは総量では拒否しない", func(t *testing.T) {
		cacheDir := filepath.Join(t.TempDir(), "cache")
		// 中身が無いので展開自体は読み取りエラーで終わる。総量の判定を通ったことだけを見る。
		err := extractZip(makeZipDeclaringSize(t, tenGB), cacheDir)
		if err == nil {
			t.Fatal("zip without a body should fail while reading the entry")
		}
		if strings.Contains(err.Error(), limitMessage) {
			t.Fatalf("zip of exactly 10GB should pass the total size check, got: %v", err)
		}
	})
}
