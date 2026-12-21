package gkill_server_api

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// jpegWithDateTimeOriginal は EXIF の DateTimeOriginal だけを持つ最小の JPEG（テスト用に組み立てる）。
func jpegWithDateTimeOriginal(dateTime string) []byte {
	le := binary.LittleEndian
	tiff := &bytes.Buffer{}
	tiff.WriteString("II")
	binary.Write(tiff, le, uint16(42))
	binary.Write(tiff, le, uint32(8)) // IFD0 の位置
	// IFD0: Exif IFD への位置だけ
	binary.Write(tiff, le, uint16(1))
	binary.Write(tiff, le, uint16(0x8769)) // ExifIFDPointer
	binary.Write(tiff, le, uint16(4))      // LONG
	binary.Write(tiff, le, uint32(1))
	binary.Write(tiff, le, uint32(26)) // Exif IFD の位置（8 + 2 + 12 + 4）
	binary.Write(tiff, le, uint32(0))  // 次の IFD なし
	// Exif IFD: DateTimeOriginal（ASCII 20 バイト）
	binary.Write(tiff, le, uint16(1))
	binary.Write(tiff, le, uint16(0x9003))
	binary.Write(tiff, le, uint16(2)) // ASCII
	binary.Write(tiff, le, uint32(20))
	binary.Write(tiff, le, uint32(44)) // 値の位置（26 + 2 + 12 + 4）
	binary.Write(tiff, le, uint32(0))
	tiff.WriteString(dateTime)
	tiff.WriteByte(0)

	app1 := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	jpeg := &bytes.Buffer{}
	jpeg.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	binary.Write(jpeg, binary.BigEndian, uint16(len(app1)+2))
	jpeg.Write(app1)
	jpeg.Write([]byte{0xFF, 0xD9})
	return jpeg.Bytes()
}

func TestUploadedFileRelatedTime(t *testing.T) {
	dir := t.TempDir()
	lastModified := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("写真に撮影日時があればそれを使う", func(t *testing.T) {
		got := uploadedFileRelatedTime(write("photo.jpg", jpegWithDateTimeOriginal("2023:05:01 12:00:00")), lastModified)
		if want := time.Date(2023, 5, 1, 12, 0, 0, 0, time.Local); !got.Equal(want) {
			t.Errorf("got %v, want 撮影日時 %v", got, want)
		}
	})
	t.Run("拡張子が大文字でも読む", func(t *testing.T) {
		got := uploadedFileRelatedTime(write("PHOTO.JPEG", jpegWithDateTimeOriginal("2023:05:01 12:00:00")), lastModified)
		if got.Equal(lastModified) {
			t.Errorf("got 更新日時 %v, want 撮影日時", got)
		}
	})
	t.Run("撮影日時が無い・ありえない日時・写真でないときは更新日時", func(t *testing.T) {
		for _, path := range []string{
			write("no_exif.jpg", []byte{0xFF, 0xD8, 0xFF, 0xD9}),
			write("zero.jpg", jpegWithDateTimeOriginal("0000:00:00 00:00:00")),
			write("old.jpg", jpegWithDateTimeOriginal("1970:01:01 00:00:00")),
			write("text.txt", jpegWithDateTimeOriginal("2023:05:01 12:00:00")),
			filepath.Join(dir, "missing.jpg"),
		} {
			if got := uploadedFileRelatedTime(path, lastModified); !got.Equal(lastModified) {
				t.Errorf("%s: got %v, want 更新日時 %v", filepath.Base(path), got, lastModified)
			}
		}
	})
}
