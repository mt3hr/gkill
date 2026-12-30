package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const testDay1Ruby = "Mon Jan 01 00:00:00 +0000 2024"

// 4種類の記録が、それぞれの時刻・本文・添付で入ること。
func TestBuildReadsEveryKind(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	tweetID, likeID, dmID := tweetIDAt(t, testDay1), tweetIDAt(t, testDay2), tweetIDAt(t, "2024-01-03T00:00:00.000Z")
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem(tweetID, testDay1Ruby, "A &amp; B https://t.co/aaa https://t.co/bbb", object{
			"in_reply_to_screen_name": "testuser2", "possibly_sensitive": true,
			"entities": object{
				"urls":  []object{{"url": "https://t.co/aaa", "expanded_url": "https://example.com/page"}},
				"media": []object{{"url": "https://t.co/bbb", "type": "photo"}},
			},
		})),
		"data/tweets_media/" + tweetID + "-photo.png": pngBytes(t),
		"data/like.js": ytd(t, "like", likeItem(likeID, "いいねした投稿"), likeItem("12", "日時の分からない古い投稿")),
		"data/grok-chat-item.js": ytd(t, "grok_chat_item",
			grokItem("chat-1", testDay1, "Grok", "返事です"),
			grokItem("chat-1", testDay1, "User", "質問です"),
		),
		"data/direct-messages.js": ytd(t, "direct_messages", object{"dmConversation": object{
			"conversationId": testAccountID + "-" + testPeerID,
			"messages":       []object{dmItem(dmID, testPeerID, "こんにちは"), {"joinConversation": object{}}},
		}}),
	})
	records := mustBuild(t, c, pluginDir, allKinds(dir))
	if len(records) != 5 {
		t.Fatalf("記録が %d 件、want 5", len(records))
	}

	tweet := oneOfKind(t, records, kindTweet)
	if tweet.Text != "A & B https://example.com/page" {
		t.Errorf("本文 = %q（短縮 URL は元の URL に戻し、写真の URL は取り除く）", tweet.Text)
	}
	d := tweet.Details
	if tweet.RelatedUnix != at(t, testDay1).Unix() || d.Sender != "テスト @testuser" || !d.IsReply || d.ReplyTo != "testuser2" ||
		!d.Sensitive || d.Retweets != 2 || d.Likes != 3 || len(d.Media) != 1 {
		t.Errorf("投稿 = %+v", tweet)
	}

	like := oneOfKind(t, records, kindLike)
	if like.RelatedUnix != at(t, testDay2).Unix() || like.URL != "https://x.com/i/web/status/"+likeID {
		t.Errorf("いいね = %+v（時刻は投稿の ID から計算する）", like)
	}
	if undated := c.GetStats(pluginDir).UndatedLikes; undated != 1 {
		t.Errorf("日時の分からないいいね = %d、want 1", undated)
	}

	// 同じ秒の質問と返事は、書き出しの順のまま1秒ずらして並ぶ
	grok := ofKind(records, kindGrok)
	if len(grok) != 2 || grok[0].RelatedUnix-grok[1].RelatedUnix != 1 {
		t.Fatalf("Grok = %+v", grok)
	}
	for _, r := range grok {
		if r.Details.ConvTitle != "質問です" || r.Details.Mine != (r.Text == "質問です") {
			t.Errorf("Grok の発言 = %+v", r)
		}
	}

	dm := oneOfKind(t, records, kindDM)
	if dm.Text != "こんにちは" || dm.Details.Mine || dm.Details.Peer != testPeerID || dm.Details.Sender != testPeerID {
		t.Errorf("DM = %+v", dm)
	}
}

// 分かれたファイル（-part1）と、昔の名前（tweet.js）も読むこと。
func TestBuildReadsSplitFilesAndOldNames(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js":       ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "1つ目", nil)),
		"data/tweets-part1.js": strings.Replace(ytd(t, "tweets", tweetItem("1002", testDay1Ruby, "2つ目", nil)), "part0", "part1", 1),
		"data/tweet.js":        "\ufeff" + ytd(t, "tweet", tweetItem("1003", testDay1Ruby, "3つ目", nil)),
	})
	if records := mustBuild(t, c, pluginDir, allKinds(dir)); len(records) != 3 {
		t.Errorf("記録が %d 件、want 3", len(records))
	}
}

// 同じ投稿が2つの書き出しにあれば新しいほうの値になり、古い書き出しにしか無い投稿も残ること。
// Kyou の ID は変わらない（変わると、記録に付けたタグやテキストが外れる）。
func TestNewerExportWinsAndIDsAreStable(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	// ファイル名の順では古いほうが後になる名前にして、書き出した日時で決めていることを見る
	writeZip(t, filepath.Join(dir, "z-old.zip"), headerFiles(t, testDay1), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "古い", nil), tweetItem("1002", testDay1Ruby, "消した投稿", nil)),
	})
	before := map[string]string{}
	for _, r := range mustBuild(t, c, pluginDir, allKinds(dir)) {
		before[r.URL] = r.ID
	}
	writeZip(t, filepath.Join(dir, "a-new.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "新しい", nil)),
	})
	after := mustBuild(t, c, pluginDir, allKinds(dir))
	if len(after) != 2 {
		t.Fatalf("記録が %d 件、want 2", len(after))
	}
	for _, r := range after {
		if before[r.URL] != r.ID {
			t.Errorf("%s の ID が変わった", r.URL)
		}
		if r.URL == statusURL("1001") && r.Text != "新しい" {
			t.Errorf("古い書き出しの値が残っている: %q", r.Text)
		}
	}
}

// 複数の ZIP に分かれた書き出しでは、account.js の無い ZIP も同じアカウントの記録になること。
func TestSplitArchiveUsesAccountOfSameFolder(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "part-1.zip"), headerFiles(t, testDay2))
	writeZip(t, filepath.Join(dir, "part-2.zip"), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "本文", nil)),
	})
	r := oneOfKind(t, mustBuild(t, c, pluginDir, allKinds(dir)), kindTweet)
	if want := kyouIDOf(kindTweet, testAccountID, "1001"); r.ID != want {
		t.Errorf("ID = %s, want %s", r.ID, want)
	}
}

// 長文の投稿は、途中で切れた本文が全文に差し替わること。
func TestLongTweetUsesNoteText(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "長い文の\n先頭… https://t.co/ccc", nil), tweetItem("1002", testDay1Ruby, "別の投稿", nil)),
		"data/note-tweet.js": ytd(t, "note_tweet", object{"noteTweet": object{
			"createdAt": testDay1, "core": object{"text": "長い文の 先頭と、その続き https://t.co/ddd",
				"urls": []object{{"shortUrl": "https://t.co/ddd", "expandedUrl": "https://example.com/long"}}},
		}}),
	})
	var texts []string
	for _, r := range mustBuild(t, c, pluginDir, allKinds(dir)) {
		texts = append(texts, r.Text)
	}
	slices.Sort(texts)
	if want := []string{"別の投稿", "長い文の 先頭と、その続き https://example.com/long"}; !slices.Equal(texts, want) {
		t.Errorf("本文 = %q, want %q", texts, want)
	}
}

// オフの種類は取り込まず、切り替えると作り直すこと。
func TestSwitchingKindsRebuilds(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "本文", nil)),
		"data/like.js":   ytd(t, "like", likeItem(tweetIDAt(t, testDay1), "いいね")),
	})
	defaults := pluginConfig{Patterns: []string{dir}, Language: "ja"}
	for _, step := range []struct {
		config pluginConfig
		likes  int
	}{{defaults, 0}, {allKinds(dir), 1}, {defaults, 0}} {
		records := mustBuild(t, c, pluginDir, step.config)
		if got := len(ofKind(records, kindLike)); got != step.likes || len(ofKind(records, kindTweet)) != 1 {
			t.Errorf("いいね = %d、want %d（投稿 = %d）", got, step.likes, len(ofKind(records, kindTweet)))
		}
	}
}

// 関係のない ZIP・読まないファイルは開かないこと。
func TestAcceptEntry(t *testing.T) {
	accept := acceptEntry(allKinds())
	for name, want := range map[string]bool{
		"data/tweets.js": true, "twitter-test/data/like-part12.js": true, "data/account.js": true,
		"data/tweets_media/1-a.jpg": true, "data/direct_messages_group_media/1-a.jpg": true,
		"data/ip-audit.js": false, "data/phone-number.js": false, "data/ad-impressions.js": false,
		"data/deleted-tweets.js": false, "data/profile_media/1-a.jpg": false, "assets/js/tweets.js": false, "tweets.js": false,
	} {
		if got := accept(name); got != want {
			t.Errorf("accept(%q) = %t, want %t", name, got, want)
		}
	}
	if acceptEntry(pluginConfig{})("data/like.js") {
		t.Error("いいねがオフなのに like.js を開く")
	}
}

// 書き出しが見つからないときはエラーを残し、取り込み済みの記録は消さないこと。
// X のものではない ZIP に同じ名前のファイルがあってもエラーにしない。
func TestMissingSourceKeepsRecords(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir, other := t.TempDir(), t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "本文", nil)),
	})
	mustBuild(t, c, pluginDir, allKinds(dir))
	writeZip(t, filepath.Join(other, "other.zip"), map[string]string{"data/manifest.js": "export default {}", "data/account.js": "[]"})
	if err := c.build(pluginDir, allKinds(other)); err == nil || err.Error() != tr("ja", "ERROR_NO_SOURCE") {
		t.Errorf("err = %v", err)
	}
	if records, err := c.GetRecords(pluginDir, messageQuery{}); err != nil || len(records) != 1 {
		t.Errorf("記録 = %d 件 (%v)、want 1", len(records), err)
	}
}

// 途中のファイルが正しくないときはエラーにし、前の記録を残すこと。
func TestBrokenFileKeepsPreviousRecords(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "twitter-test.zip")
	writeZip(t, file, headerFiles(t, testDay2), map[string]string{
		"data/tweets.js": ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "本文", nil)),
	})
	mustBuild(t, c, pluginDir, allKinds(dir))
	writeZip(t, file, headerFiles(t, testDay2), map[string]string{"data/tweets.js": `window.YTD.tweets.part0 = [{"tweet":`})
	if err := c.build(pluginDir, allKinds(dir)); err == nil || !strings.Contains(err.Error(), "tweets.js") {
		t.Errorf("err = %v（どのファイルかを書く）", err)
	}
	if records, _ := c.GetRecords(pluginDir, messageQuery{}); len(records) != 1 {
		t.Errorf("記録 = %d 件、want 1", len(records))
	}
}

// 取り込みの途中で失敗しても、次の構築で全部そろい、古い行が残らないこと。
func TestInterruptedBuildIsCompletedNextTime(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	items := []any{}
	for _, id := range []string{"1001", "1002", "1003"} {
		items = append(items, tweetItem(id, testDay1Ruby, id, nil))
	}
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{"data/tweets.js": ytd(t, "tweets", items...)})

	originalSize := buildBatchSize
	t.Cleanup(func() { buildBatchSize, ingestHook = originalSize, nil })
	buildBatchSize = 1
	count := 0
	ingestHook = func(string) error {
		if count++; count == 3 {
			return errors.New("stopped")
		}
		return nil
	}
	if err := c.build(pluginDir, allKinds(dir)); err == nil {
		t.Fatal("失敗しない")
	}
	ingestHook = nil
	if records := mustBuild(t, c, pluginDir, allKinds(dir)); len(records) != 3 {
		t.Errorf("記録 = %d 件、want 3", len(records))
	}
}

func TestTweetTime(t *testing.T) {
	if got, ok := tweetTime(tweetIDAt(t, testDay1)); !ok || !got.Equal(at(t, testDay1)) {
		t.Errorf("tweetTime = %v %t", got, ok)
	}
	for _, id := range []string{"", "12", "abc", "-1"} {
		if got, ok := tweetTime(id); ok {
			t.Errorf("tweetTime(%q) = %v、want 分からない", id, got.In(time.UTC))
		}
	}
}
