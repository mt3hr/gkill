package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

// revisionHexLength は revision に使う SHA-256 の hex の桁数。
// 楽観ロックの比較に使うだけなので、AI が引数にコピーしやすい長さに切る。
const revisionHexLength = 16

// DigestOf は中身の SHA-256 を "sha256:<hex 64桁>" で返す（MCP の Skills 拡張の形）。
// revision と違って切り詰めない。受け取った側が中身の確認に使う。
func DigestOf(content []byte) string {
	return formatDigest(sha256.Sum256(content))
}

func formatDigest(sum [sha256.Size]byte) string {
	return "sha256:" + hex.EncodeToString(sum[:])
}

// RevisionOf は中身の revision（SHA-256 の hex 先頭 16 桁）を返す。
func RevisionOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])[:revisionHexLength]
}

// IsText は中身がテキストか（UTF-8 として正しく、NUL を含まない）を返す。拡張子では判定しない。
func IsText(content []byte) bool {
	return utf8.Valid(content) && bytes.IndexByte(content, 0) < 0
}

// inspection はファイルを読み通して得た revision・全桁のダイジェストとテキスト判定。
type inspection struct {
	revision string
	digest   string
	isText   bool
	size     int64
}

// inspectFile はファイルを先頭から順に読んで revision とテキスト判定を求める（中身は保持しない）。
func inspectFile(path string) (inspection, error) {
	file, err := os.Open(path)
	if err != nil {
		return inspection{}, fmt.Errorf("error at open skill file %s: %w", path, err)
	}
	defer file.Close()
	return inspectReader(file)
}

// inspectReader は r を読み通して revision とテキスト判定を求める。
// UTF-8 の判定はチャンク境界で文字が割れても誤らないよう、未完の末尾を次へ持ち越す。
func inspectReader(r io.Reader) (inspection, error) {
	hasher := sha256.New()
	buf := make([]byte, 64*1024)
	var carry []byte
	isText := true
	var size int64
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			hasher.Write(chunk)
			size += int64(n)
			if isText {
				data := append(carry, chunk...)
				complete, tail := splitIncompleteTail(data)
				if !utf8.Valid(complete) || bytes.IndexByte(complete, 0) >= 0 {
					isText = false
				}
				carry = append([]byte(nil), tail...)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return inspection{}, fmt.Errorf("error at read skill file: %w", err)
		}
	}
	if len(carry) != 0 {
		isText = false
	}
	sum := [sha256.Size]byte(hasher.Sum(nil))
	return inspection{
		revision: hex.EncodeToString(sum[:])[:revisionHexLength],
		digest:   formatDigest(sum),
		isText:   isText,
		size:     size,
	}, nil
}

// splitIncompleteTail は b の末尾で途中まで来ている UTF-8 の文字を切り分ける。
func splitIncompleteTail(b []byte) ([]byte, []byte) {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i], b[i:]
			}
			break
		}
	}
	return b, nil
}
