package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// TestMain は OS の言語を日本語に固定してから走らせる（CI の LANG=C.UTF-8 では英語になり、出力が変わるため）。
func TestMain(m *testing.M) {
	sdk.SetOSLanguageForTesting("ja")
	os.Exit(m.Run())
}

// 合成の値だけを使う。実物の書き出しからコピーした値は置かない。
const (
	testAccountID = "1000000001"
	testPeerID    = "1000000002"
	testDay1      = "2024-01-01T00:00:00.000Z"
	testDay2      = "2024-01-02T00:00:00.000Z"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// tweetIDAt は value の時刻が入った投稿の ID を作る。
func tweetIDAt(t *testing.T, value string) string {
	t.Helper()
	return strconv.FormatInt((at(t, value).UnixMilli()-twitterEpochMillis)<<22, 10)
}

// ytd は data/*.js の中身を作る。
func ytd(t *testing.T, name string, items ...any) string {
	t.Helper()
	if items == nil {
		items = []any{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return "window.YTD." + name + ".part0 = " + string(data)
}

type object = map[string]any

func tweetItem(id, createdAt, text string, more object) object {
	tweet := object{
		"id_str": id, "full_text": text, "created_at": createdAt, "retweet_count": "2", "favorite_count": "3",
	}
	for key, value := range more {
		tweet[key] = value
	}
	return object{"tweet": tweet}
}

func likeItem(id, text string) object {
	return object{"like": object{"tweetId": id, "fullText": text, "expandedUrl": "https://twitter.com/i/web/status/" + id}}
}

func grokItem(chat, createdAt, sender, message string, attachments ...object) object {
	return object{"grokChatItem": object{
		"chatId": chat, "createdAt": createdAt, "message": message, "sender": object{"name": sender}, "attachments": attachments,
	}}
}

func dmItem(id, sender, text string) object {
	return object{"messageCreate": object{
		"id": id, "senderId": sender, "recipientId": testAccountID, "text": text, "createdAt": testDay1, "mediaUrls": []string{},
	}}
}

// headerFiles は書き出しに必ずある、だれの・いつの書き出しかのファイル。
func headerFiles(t *testing.T, generated string) map[string]string {
	t.Helper()
	return map[string]string{
		"data/manifest.js": `window.__THAR_CONFIG = {"archiveInfo":{"generationDate":"` + generated + `"}}`,
		"data/account.js": ytd(t, "account", object{"account": object{
			"accountId": testAccountID, "username": "testuser", "accountDisplayName": "テスト", "email": "never-read",
		}}),
	}
}

func writeZip(t *testing.T, path string, files ...map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), os.ModePerm); err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, group := range files {
		for name, content := range group {
			entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at(t, testDay1)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pngBytes は小さい PNG。
func pngBytes(t *testing.T) string {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

func newTestCache(t *testing.T) (*pluginCache, string) {
	t.Helper()
	// キャッシュの保存先は GKILL_HOME から決まる。実際のホームを使わない
	t.Setenv("GKILL_HOME", t.TempDir())
	c := &pluginCache{}
	t.Cleanup(func() {
		if db := c.conn(); db != nil {
			_ = db.Close()
		}
	})
	return c, filepath.Join(t.TempDir(), appName)
}

// allKinds は全部の種類を取り込む設定。
func allKinds(dirs ...string) pluginConfig {
	return pluginConfig{Patterns: dirs, Language: "ja", Include: map[string]bool{
		configKeyIncludeLikes: true, configKeyIncludeGrok: true, configKeyIncludeDirectMessages: true,
	}}
}

func mustBuild(t *testing.T, c *pluginCache, pluginDir string, config pluginConfig) []record {
	t.Helper()
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	records, err := c.GetRecords(pluginDir, messageQuery{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range records {
		if records[i], err = c.GetRecord(pluginDir, records[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	return records
}

func ofKind(records []record, kind string) []record {
	var kept []record
	for _, r := range records {
		if r.Kind == kind {
			kept = append(kept, r)
		}
	}
	return kept
}

// oneOfKind は kind の記録がちょうど1件あることを確かめて返す。
func oneOfKind(t *testing.T, records []record, kind string) record {
	t.Helper()
	kept := ofKind(records, kind)
	if len(kept) != 1 {
		t.Fatalf("%s の記録が %d 件、want 1", kind, len(kept))
	}
	return kept[0]
}
