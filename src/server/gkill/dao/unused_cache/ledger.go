package unused_cache

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"strings"
)

const (
	// ledgerFileName は、未使用になった日を記録する管理ファイルの名前です。
	//
	// キャッシュフォルダの中に置くので、clear_cache がフォルダを消せば記録も一緒に消えます。
	ledgerFileName = ".gkill_unused_cache"
	// ledgerTmpPrefix は、書きかけの管理ファイルの名前の先頭です。
	ledgerTmpPrefix = ledgerFileName + ".tmp"
	// ledgerHeader は先頭行です。形式を変えたら数字を上げます（古い形式は「記録なし」として扱われ、猶予をやり直します）。
	ledgerHeader = "gkill_unused_cache 1"
)

// ledgerFile は管理ファイルの中身です。使用中の名前は書かないので、大きさは未使用の件数で決まります。
type ledgerFile struct {
	// LastCheckedDay は最後に確認した日です。
	LastCheckedDay int64 `json:"last_checked_day"`
	// Unused は、名前から未使用と分かった日への対応です。
	Unused map[string]int64 `json:"unused"`
}

// isExpired は、未使用になってから猶予の日数がたったかどうかを返します。
func (l *ledgerFile) isExpired(name string, today int64) bool {
	since, isMarked := l.Unused[name]
	return isMarked && since > 0 && today >= since+GraceDays
}

// readLedger は管理ファイルを読みます。
//
// 無い・読めない・壊れているときは「記録なし」を返します。猶予を最初からやり直すだけで、早く消えることはありません。
func readLedger(root *os.Root) ledgerFile {
	empty := ledgerFile{Unused: map[string]int64{}}
	data, err := root.ReadFile(ledgerFileName)
	if err != nil {
		return empty
	}
	header, body, ok := bytes.Cut(data, []byte("\n"))
	if !ok || string(header) != ledgerHeaderOf(body) {
		return empty
	}
	ledger := ledgerFile{}
	if err := json.Unmarshal(body, &ledger); err != nil || ledger.Unused == nil {
		return empty
	}
	return ledger
}

// writeLedger は管理ファイルを書きます。途中で止まっても前の内容が残るよう、別の名前で書いてから置き換えます。
func writeLedger(root *os.Root, ledger ledgerFile) error {
	body, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	// 前の実行が残した書きかけは、プロセス番号が違っても片付ける（Lock を取っているので、ほかに書いている者はいない）
	if entries, err := fs.ReadDir(root.FS(), "."); err == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ledgerTmpPrefix) {
				_ = root.Remove(entry.Name())
			}
		}
	}
	tmpName := fmt.Sprintf("%s.%d", ledgerTmpPrefix, os.Getpid())
	file, err := root.Create(tmpName)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append([]byte(ledgerHeaderOf(body)+"\n"), body...))
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		_ = root.Remove(tmpName)
		return err
	}
	if err := root.Rename(tmpName, ledgerFileName); err != nil {
		_ = root.Remove(tmpName)
		return err
	}
	return nil
}

func ledgerHeaderOf(body []byte) string {
	return fmt.Sprintf("%s %08x", ledgerHeader, crc32.ChecksumIEEE(body))
}
