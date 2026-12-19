package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	_ "modernc.org/sqlite"
)

// readConversationSummaries は conversation_summaries.db から 会話ID -> タイトル/プロジェクト名 を読む。
//
// あくまで補助。Codex の session_index.jsonl と同じ扱いで、
// 読めなくても取り込みは続ける(呼び出し側が警告だけ出す)。
//
// 読み取り専用で開き、fts5 の仮想テーブル(conversations_fts)には触らない。
// 本家は WAL を使っているので、同期でコピーしたファイルには直近の数件が載っていないことがある
// —— そのときタイトルは最初の発言の冒頭で代用する(loader.go)。
func readConversationSummaries(filePath string) (map[string]conversationMeta, error) {
	rows, err := readConversationSummaryRows(filePath)
	metas := map[string]conversationMeta{}
	for _, row := range rows {
		metas[strings.ToLower(row.ConversationID)] = conversationMeta{
			ConversationID: strings.ToLower(row.ConversationID),
			Title:          strings.TrimSpace(row.Title),
			Project:        projectNameOf(row.WorkspaceURIs),
		}
	}
	return metas, err
}

// summaryRow は conversation_summaries の1行（読む3列だけ。値は書いてあるまま）。
type summaryRow struct {
	ConversationID string
	Title          string
	WorkspaceURIs  string
}

// readConversationSummaryRows は conversation_summaries の行を読む（会話 ID が空の行は除外する）。
func readConversationSummaryRows(filePath string) ([]summaryRow, error) {
	// immutable=1 は使わない(WAL の残りを読めなくなる)。mode=ro で開く。
	db, err := sql.Open("sqlite", sdk.SQLiteFileURI(filepath2uri(filePath))+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		return nil, fmt.Errorf("error at open conversation summaries %s: %w", filePath, err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.Query(`SELECT conversation_id, COALESCE(title, ''), COALESCE(workspace_uris, '')
FROM conversation_summaries`)
	if err != nil {
		return nil, fmt.Errorf("error at select conversation_summaries %s: %w", filePath, err)
	}
	defer func() { _ = rows.Close() }()

	var result []summaryRow
	for rows.Next() {
		var row summaryRow
		if err := rows.Scan(&row.ConversationID, &row.Title, &row.WorkspaceURIs); err != nil {
			return result, fmt.Errorf("error at scan conversation_summaries %s: %w", filePath, err)
		}
		if row.ConversationID == "" {
			continue
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// mergeConversationSummaries は conversation_summaries.db の行を保管先のコピーへ反映する（sdk.ArchiveMerge）。
//
// コピーは読む3列だけの小さな DB（全文検索の仮想テーブルなどはコピーしない）。値が変わった行だけを書き、
// 元から消えた行はコピーに残す。readConversationSummaries はこのコピーもそのまま読める。
// 1つのトランザクションで書くので、常駐ビルダと generate_plugin_cache が同時に反映してもファイルは破損しない。
func mergeConversationSummaries(src string, archived string) (bool, error) {
	rows, err := readConversationSummaryRows(src)
	if err != nil {
		return false, err
	}
	db, err := sql.Open("sqlite", sdk.SQLiteFileURI(filepath2uri(archived))+"?_txlock=immediate&_pragma=busy_timeout(6000)")
	if err != nil {
		return false, fmt.Errorf("error at open archived conversation summaries %s: %w", archived, err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS conversation_summaries (
  conversation_id TEXT PRIMARY KEY,
  title           TEXT,
  workspace_uris  TEXT
)`); err != nil {
		return false, fmt.Errorf("error at create archived conversation_summaries: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return false, fmt.Errorf("error at begin archived conversation_summaries tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	changed := false
	for _, row := range rows {
		title, workspaces := "", ""
		err := tx.QueryRow(`SELECT COALESCE(title, ''), COALESCE(workspace_uris, '') FROM conversation_summaries WHERE conversation_id = ?`,
			row.ConversationID).Scan(&title, &workspaces)
		if err == nil && title == row.Title && workspaces == row.WorkspaceURIs {
			continue
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO conversation_summaries (conversation_id, title, workspace_uris) VALUES (?, ?, ?)`,
			row.ConversationID, row.Title, row.WorkspaceURIs); err != nil {
			return false, fmt.Errorf("error at store archived conversation_summaries: %w", err)
		}
		changed = true
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("error at commit archived conversation_summaries: %w", err)
	}
	committed = true
	return changed, nil
}

// filepath2uri は Windows のパスを SQLite の file: URI に通る形へ直す。
func filepath2uri(filePath string) string {
	return strings.ReplaceAll(filePath, `\`, "/")
}

// projectNameOf は workspace_uris(JSON配列の文字列)からプロジェクト名を作る。
//
// 中身は ["file:///c:/path/to/repo"] で、パーセントエンコードされているバージョンもある。
// 開いているフォルダの名前だけをチップに出す(絶対パスは端末固有なので出さない)。
// プロジェクトに属さない会話では空文字や空配列になる。
func projectNameOf(workspaceURIs string) string {
	trimmed := strings.TrimSpace(workspaceURIs)
	if trimmed == "" {
		return ""
	}
	var uris []string
	if json.Unmarshal([]byte(trimmed), &uris) != nil {
		// 配列でなく1本のURIが直接入っていることもありうる
		uris = []string{trimmed}
	}
	for _, uri := range uris {
		name := lastPathElement(decodeURIPath(uri))
		if name != "" {
			return name
		}
	}
	return ""
}

// decodeURIPath は file:// の URI からパス部分を取り出してパーセントデコードする。
func decodeURIPath(uri string) string {
	path := strings.TrimSpace(uri)
	path = strings.TrimPrefix(path, "file://")
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	return path
}

// lastPathElement はパスの末尾の要素を返す。区切りは / と \ の両方。
func lastPathElement(p string) string {
	trimmed := strings.TrimRight(p, `/\`)
	if trimmed == "" {
		return ""
	}
	if i := strings.LastIndexAny(trimmed, `/\`); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}
