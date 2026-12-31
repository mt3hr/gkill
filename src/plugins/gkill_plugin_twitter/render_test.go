package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// 写真と動画は添付にして、センシティブの印が付いた投稿と Grok では折りたたむこと。外の画像を指さないこと。
func TestRenderAttachesAndFoldsImages(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "ふつう", nil),
			tweetItem("1002", testDay1Ruby, "<b>見せたくない</b>", object{"possibly_sensitive": true}), tweetItem("1003", testDay1Ruby, "動画", nil)),
		"data/tweets_media/1001-a.jpg": pngBytes(t),
		"data/tweets_media/1002-a.jpg": pngBytes(t),
		"data/tweets_media/1003-a.mp4": "video",
		"data/tweets_media/1003-b.jpg": "not an image",
		"data/grok-chat-item.js": ytd(t, "grok_chat_item", grokItem("chat-1", testDay1, "User", "絵を見て",
			object{"mediaId": "5001", "fileName": "a.jpg"}, object{"mediaId": "5002", "fileName": "missing.pdf"})),
		"data/grok_chat_media/5001-x.jpg": pngBytes(t),
	})
	foldLabel := tr("ja", "RECORD_IMAGES_FOLD", "count", 1)
	for _, r := range mustBuild(t, c, pluginDir, allKinds(dir)) {
		content := renderRecord("ja", r)
		html := content.HTML
		if strings.Contains(html, "twimg.com") || strings.Contains(html, "<b>見せたくない") || strings.Contains(html, "data:image/") {
			t.Errorf("%s: 外の画像・埋め込んだ画像・エスケープされていない本文のどれかがある", r.Text)
		}
		wantImage, wantFold := r.Text != "動画", r.Kind == kindGrok || r.Details.Sensitive
		if strings.Contains(html, "<img ") != wantImage {
			t.Errorf("%s: 画像 = %t, want %t", r.Text, !wantImage, wantImage)
		}
		want := sdk.Attachment{Key: "1003-a.mp4", Name: "1003-a.mp4", MimeType: "video/mp4", SizeBytes: int64(len("video"))}
		if wantImage {
			name := path.Base(r.Details.Media[0].Entry)
			want = sdk.Attachment{Key: name, Name: name, MimeType: "image/png", SizeBytes: int64(len(pngBytes(t))), Folded: wantFold}
		}
		if !slices.Equal(content.Attachments, []sdk.Attachment{want}) || !strings.Contains(html, `data-gkill-attachment="`+want.Key+`"`) {
			t.Errorf("%s: 添付 = %+v, want %+v", r.Text, content.Attachments, want)
		}
		if strings.Contains(html, foldLabel) != wantFold {
			t.Errorf("%s: 折りたたみ = %t, want %t", r.Text, !wantFold, wantFold)
		}
		if r.Text == "動画" && (!strings.Contains(html, tr("ja", "RECORD_VIDEOS", "count", 1)) || !strings.Contains(html, "1003-b.jpg")) {
			t.Error("動画の本数か、画像ではない添付の名前が出ていない")
		}
		if r.Kind == kindGrok && !strings.Contains(html, "missing.pdf") {
			t.Error("ZIP に無い添付の名前が出ていない")
		}
	}
}

// ZIP が無くなっても、本文はそのまま出ること。
func TestRenderWithoutArchive(t *testing.T) {
	html := renderRecord("ja", record{Kind: kindTweet, Text: "本文", URL: statusURL("1001"), Details: recordDetails{
		Media: []mediaFile{{Archive: filepath.Join(t.TempDir(), "gone.zip"), Entry: "data/tweets_media/1001-a.jpg", Size: 10}},
	}}).HTML
	if !strings.Contains(html, "本文") || !strings.Contains(html, tr("ja", "RECORD_IMAGE_UNREADABLE", "name", "1001-a.jpg")) {
		t.Error("本文か、読めなかった画像の名前が出ていない")
	}
}

// 圧縮の有無に関わらず中身が読めて、閉じると ZIP を差し替えられること。
// 一覧に無いキーでは、同じ ZIP の中のファイル（連絡先など）を読めないこと。
func TestOpenAttachment(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "twitter-test.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, method := range map[string]uint16{"data/tweets_media/1-stored.jpg": zip.Store, "data/tweets_media/1-packed.jpg": zip.Deflate, "data/contact.js": zip.Store} {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("中身 " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(writer.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	r := record{Details: recordDetails{Media: []mediaFile{
		{Archive: archive, Entry: "data/tweets_media/1-stored.jpg"}, {Archive: archive, Entry: "data/tweets_media/1-packed.jpg"},
	}}}
	for key, wantSeekable := range map[string]bool{"1-stored.jpg": true, "1-packed.jpg": false} {
		attachment, err := openAttachment(r, key)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(attachment.Body)
		if want := "中身 data/tweets_media/" + key; err != nil || string(body) != want || attachment.SizeBytes != int64(len(want)) {
			t.Errorf("%s: %q（%d）err = %v", key, body, attachment.SizeBytes, err)
		}
		if _, isSeekable := attachment.Body.(io.Seeker); isSeekable != wantSeekable {
			t.Errorf("%s: 途中から読める = %t, want %t", key, isSeekable, wantSeekable)
		}
		if err := attachment.Body.Close(); err != nil {
			t.Error(err)
		}
	}
	for _, key := range []string{"2-other.jpg", "data/contact.js", "../contact.js", "contact.js", ""} {
		if _, err := openAttachment(r, key); !errors.Is(err, sdk.ErrAttachmentNotFound) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	if err := os.Remove(archive); err != nil {
		t.Errorf("ZIP が開いたまま: %v", err)
	}
}

func TestCatalogIsComplete(t *testing.T) {
	if err := sdk.CheckCatalog(localeFiles, "locales"); err != nil {
		t.Fatal(err)
	}
}

// 日本語以外の本文・設定画面・config.json の説明に、日本語が混ざらないこと。
func TestOtherLanguagesHaveNoJapanese(t *testing.T) {
	kana := regexp.MustCompile(`[ぁ-んァ-ヶ]+`)
	languageField := regexp.MustCompile(`(?s)<select.*?</select>`)
	stats := cacheStats{Counts: map[string]int{kindTweet: 1}, UndatedLikes: 1, TrimmedLikes: 1, BuildError: "x", SourceProblems: []sourceProblemRow{{Path: "a", Message: "b"}}}
	details := recordDetails{Sender: "s", IsReply: true, ReplyTo: "r", Files: []string{"a.pdf"}, Media: []mediaFile{{Entry: "a.mp4"}, {Entry: "b.jpg", Size: 1 << 40}, {Entry: "c.jpg"}}}
	for _, lang := range []string{"en", "zh", "ko", "es", "fr", "de"} {
		config := pluginConfig{Language: lang, Patterns: []string{"a"}}
		outputs := map[string]string{
			"設定画面":     languageField.ReplaceAllString(renderConfigHTML("p", config, stats, sdk.ExpandSourcePatterns(nil)), ""),
			"設定画面（0件）": languageField.ReplaceAllString(renderConfigHTML("p", config, cacheStats{}, sdk.ExpandSourcePatterns(nil)), ""),
			"説明":       configview.SampleJSON(defaultConfigIn(lang)),
			"データの入れ方":  dataGuide(lang),
		}
		for _, kind := range []string{kindTweet, kindGrok, kindDM} {
			outputs[kind] = renderRecord(lang, record{Kind: kind, Text: "text", Details: details}).HTML
		}
		kyou := kyouOf(lang, record{Kind: kindLike})
		outputs["いいね"] = kyou.Typed.URLog.Title + kyou.Typed.URLog.Description
		for name, output := range outputs {
			if found := kana.FindString(output); found != "" {
				t.Errorf("%s の%sに日本語がある: %q", lang, name, found)
			}
			if name != "説明" && regexp.MustCompile(`\b(RECORD|STAT|NOTE|FORM|STATUS|NOTICE|EXPORT)_[A-Z_]+`).MatchString(output) {
				t.Errorf("%s の%sに訳のキーがそのまま出ている", lang, name)
			}
		}
	}
}

func TestManifestMatchesCode(t *testing.T) {
	var manifest struct {
		ProtocolVersion string   `json:"protocol_version"`
		Name            string   `json:"name"`
		DataType        string   `json:"data_type"`
		RepName         string   `json:"rep_name"`
		Executable      string   `json:"executable"`
		MinGkillVersion string   `json:"min_gkill_version"`
		Provides        []string `json:"provides"`
	}
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ProtocolVersion != "1" || manifest.Name != appName || manifest.Executable != appName || manifest.RepName != repName ||
		manifest.DataType != dataTypeLike || manifest.MinGkillVersion == "" {
		t.Errorf("manifest = %+v", manifest)
	}
	// 宣言していない種類は gkill に捨てられる
	if !slices.Equal(manifest.Provides, []string{"urlog", "tag"}) {
		t.Errorf("provides = %v", manifest.Provides)
	}
}

// デフォルトの設定と、設定画面からの保存。
func TestConfigDefaultsAndForm(t *testing.T) {
	pluginDir := t.TempDir()
	// config.json に書いて読み直す（gkill が保存するときと同じ形）
	reload := func(cfg sdk.Config) pluginConfig {
		encoded, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "config.json"), encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		return configOf(pluginDir, nil)
	}
	root := t.TempDir()
	t.Setenv(sdk.UserDataEnv, root)
	config := reload(defaultConfig())
	want := sdk.ParseSourcePatterns([]string{root + "/Twitter", root + "/Twitter_*"})
	if !slices.Equal(config.Patterns, want) {
		t.Errorf("Patterns = %v, want %v", config.Patterns, want)
	}
	if !config.includes(kindTweet) || config.includes(kindLike) || !config.includes(kindGrok) || !config.includes(kindDM) {
		t.Errorf("取り込む種類のデフォルト = %v（いいねだけオフ）", config.Include)
	}

	cfg := applyForm(defaultConfig(), map[string]string{configKeySourceDirs: " /a \r\n\n/b", configKeyIncludeLikes: "1", configKeyIncludeGrok: ""})
	config = reload(cfg)
	if !slices.Equal(cfg[configKeySourceDirs].([]string), []string{"/a", "/b"}) || !config.includes(kindLike) || config.includes(kindGrok) || !config.includes(kindDM) {
		t.Errorf("保存した設定 = %v", cfg)
	}
}
