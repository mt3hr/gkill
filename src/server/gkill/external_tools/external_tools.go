// Package external_tools は、gkill が別プロセスとして起動する外部ツール（ffmpeg / ffprobe / vips）と、
// 意味検索のモデルを探し、入れる。
//
// 探すのは dao/reps（サムネイルと互換動画）と api/semantic_search、入れるのは install_tools サブコマンド（main/common）で、
// 両方がこの1つの実装を見る。片方だけが場所を知っていると「入れたのに使われない」が起きる。
//
//   - 探す順: $GKILL_HOME/tools/ に install_tools が入れたもの → PATH（モデルは $GKILL_HOME/tools/ だけ）
//   - 探すのは使うたび。起動時に1回だけ見て覚える形にしない（入れた後にサーバの再起動が要るようになる）
//
// 経緯と却下案: documents/adr/1006-install-tools-puts-ffmpeg-under-gkill-home.md、documents/adr/1009-install-tools-all-installs-everything.md
package external_tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 外部ツールの名前。実行ファイル名（Windows の .exe を除く）と同じ。
const (
	FFMPEG  = "ffmpeg"
	FFPROBE = "ffprobe"
	VIPS    = "vips"
)

// 見つかったツールの出どころ（Tool.Source と install_tools --list の source=）。
const (
	// SourceGkill は install_tools が $GKILL_HOME/tools に置いたもの
	SourceGkill = "gkill"
	// SourceSystem は PATH にあるもの（Termux の pkg で入れたものを含む）
	SourceSystem = "system"
	// SourceNone は見つからない
	SourceNone = "none"
)

// Tool は見つかった外部ツール。
type Tool struct {
	Name string
	// Path は実行ファイルの絶対パス。起動するときは名前ではなくこれを渡す
	Path string
	// ID はどのファイルかを見分ける値（場所・大きさ・更新時刻）。「このツールで試した結果」を覚えるときのキーに使う。
	// 入れ替わると変わるので、古いツールの結果を新しいツールに使い回さずに済む
	ID string
	// Source は SourceGkill か SourceSystem
	Source string
	// InstalledAt は install_tools が入れた日時。手動で PATH に置いたものは分からないのでゼロ
	InstalledAt time.Time
}

// installRecordFileName は、今使うバージョンを示すインストール記録のファイル名。
// バージョンごとのフォルダーへ置き終えて、動くことを確かめた後の最後に書く（書きかけのバージョンが使われない）。
const installRecordFileName = "installed.json"

// installRecord はインストール記録の中身。
type installRecord struct {
	Version string `json:"version"`
	// Source は SourceGkill（Dir の下にある）か SourceSystem（OS のパッケージで入れた。実体は PATH）
	Source string `json:"source"`
	// Dir はインストール記録の隣にある、バージョンごとのフォルダーの名前
	Dir string `json:"dir,omitempty"`
	// Files はツール名 → Dir の中のファイル名
	Files       map[string]string `json:"files,omitempty"`
	InstalledAt time.Time         `json:"installed_at"`
	// URLs は取ってきた場所（後から出どころを確かめられるように残す）
	URLs []string `json:"urls,omitempty"`
}

// lookupCacheTTL は、探した結果を使い回す時間。
//
// サムネイルの一括生成は1件ごとにここを通るので、毎回 PATH の全フォルダーを見ない。
// install_tools は別プロセスで走るので、サーバが気付くのは最大でこの時間だけ遅れる。
const lookupCacheTTL = 2 * time.Second

type lookupCacheEntry struct {
	key   string
	at    time.Time
	tool  Tool
	found bool
}

var (
	lookupCacheMu sync.Mutex
	lookupCache   = map[string]lookupCacheEntry{}
)

// Lookup は外部ツールを探す。無ければ false。
func Lookup(name string) (Tool, bool) {
	toolsDir := ToolsDir()
	// キーに PATH と保存先を入れるので、どちらかが変わればその場で探し直す
	key := toolsDir + "\x00" + os.Getenv("PATH")

	lookupCacheMu.Lock()
	entry, cached := lookupCache[name]
	lookupCacheMu.Unlock()
	if cached && entry.key == key && time.Since(entry.at) < lookupCacheTTL {
		return entry.tool, entry.found
	}

	tool, found := find(toolsDir, name)
	lookupCacheMu.Lock()
	lookupCache[name] = lookupCacheEntry{key: key, at: time.Now(), tool: tool, found: found}
	lookupCacheMu.Unlock()
	return tool, found
}

// forgetLookups は探した結果を捨てる（入れた・外した直後に、同じプロセスで探し直すため）。
func forgetLookups() {
	lookupCacheMu.Lock()
	defer lookupCacheMu.Unlock()
	lookupCache = map[string]lookupCacheEntry{}
}

// ToolsDir は install_tools の保存先（展開済みの $GKILL_HOME/tools）。
func ToolsDir() string {
	return filepath.Clean(os.ExpandEnv(gkill_options.ToolsDir))
}

func find(toolsDir string, name string) (Tool, bool) {
	record := installRecord{}
	if packageName, installable := packageOfTool[name]; installable {
		packageDir := filepath.Join(toolsDir, packageName)
		// インストール記録が読めないのは「入れていない」と同じ扱い（PATH へ進む）
		record, _ = readInstallRecord(packageDir)
		if path, ok := record.toolPath(packageDir, name); ok {
			if tool, ok := newTool(name, path, SourceGkill, record.InstalledAt); ok {
				return tool, true
			}
		}
	}
	path, ok := findInPath(name)
	if !ok {
		return Tool{}, false
	}
	installedAt := time.Time{}
	if record.Source == SourceSystem {
		installedAt = record.InstalledAt
	}
	return newTool(name, path, SourceSystem, installedAt)
}

func newTool(name string, path string, source string, installedAt time.Time) (Tool, bool) {
	info, err := os.Stat(path)
	if err != nil || !isExecutableFile(info) {
		return Tool{}, false
	}
	return Tool{
		Name:        name,
		Path:        path,
		ID:          fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano()),
		Source:      source,
		InstalledAt: installedAt,
	}, true
}

// toolPath は、インストール記録が示すフォルダーの中の実行ファイルの場所を返す（実在するかは見ない）。
func (r installRecord) toolPath(packageDir string, name string) (string, bool) {
	fileName := r.Files[name]
	if r.Source != SourceGkill || !isPlainFileName(r.Dir) || !isPlainFileName(fileName) {
		return "", false
	}
	return filepath.Join(packageDir, r.Dir, fileName), true
}

// isPlainFileName は、フォルダーの区切りも「上へ」も含まない、ただの名前かを返す。
// インストール記録が破損していたり書き換えられていても、保存先の外にあるファイルを起動しないため。
func isPlainFileName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name && filepath.IsLocal(name)
}

func readInstallRecord(packageDir string) (installRecord, error) {
	recordPath := filepath.Join(packageDir, installRecordFileName)
	var content []byte
	var err error
	// Windows では、差し替えている最中のファイルは一瞬だけ開けない
	for range 3 {
		content, err = os.ReadFile(recordPath)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		return installRecord{}, err
	}
	record := installRecord{}
	if err := json.Unmarshal(content, &record); err != nil {
		return installRecord{}, fmt.Errorf("error at parse %s: %w", recordPath, err)
	}
	return record, nil
}

// findInPath は PATH から実行ファイルを探し、絶対パスを返す。
//
// exec.LookPath を使わないのは、カレントフォルダーに同じ名前のファイルがあるときに、PATH の側を見ずに
// exec.ErrDot を返すため。相対パスの PATH も、どこから起動したかで指す先が変わるので見ない。
func findInPath(name string) (string, bool) {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, ext := range exts {
			path := filepath.Join(dir, name+ext)
			if info, err := os.Stat(path); err == nil && isExecutableFile(info) {
				return path, true
			}
		}
	}
	return "", false
}

func isExecutableFile(info fs.FileInfo) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0
}
