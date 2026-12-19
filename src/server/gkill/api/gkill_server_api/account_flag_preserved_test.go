package gkill_server_api

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestAccountLiteralsCarryPasswordlessFlag は、account.Account{...} を項目ごとに組み直している製品コードが
// すべて AllowPasswordlessLocalLogin を書いていることを確かめる（ソーススキャン）。
//
// 組み直す箇所（パスワードの再発行・設定、有効・無効の切り替えなど）で欄を書き忘れると、
// UpdateAccount のたびに「同じ PC ならパスワード不要」のフラグが消える。コンパイルも通り、
// エラーも警告も出ない（ADR-0715）。新しく組み直す箇所を足したら、そこでもフラグを引き継ぐか、意図して false を書くこと。
func TestAccountLiteralsCarryPasswordlessFlag(t *testing.T) {
	root := filepath.Join("..", "..")
	missing := []string{}
	count := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(content)
		for offset := 0; ; {
			index := strings.Index(text[offset:], "account.Account{")
			if index < 0 {
				break
			}
			start := offset + index
			end := strings.Index(text[start:], "\n\t}")
			if end < 0 {
				end = len(text) - start
			}
			literal := text[start : start+end]
			count++
			if !strings.Contains(literal, "AllowPasswordlessLocalLogin") {
				line := strings.Count(text[:start], "\n") + 1
				missing = append(missing, path+":"+strconv.Itoa(line))
			}
			offset = start + len("account.Account{")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir failed: %v", err)
	}
	if count == 0 {
		t.Fatal("account.Account{...} が1つも見つからない（スキャンの開始位置が間違っている）")
	}
	if len(missing) != 0 {
		t.Errorf("AllowPasswordlessLocalLogin を書いていない account.Account{...}（%d件）:\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}
