package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// buildSample は投稿・いいね・Grok を1件ずつ持つキャッシュを作る。
func buildSample(t *testing.T) (*pluginCache, string) {
	t.Helper()
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "twitter-test.zip"), headerFiles(t, testDay2), map[string]string{
		"data/tweets.js":         ytd(t, "tweets", tweetItem("1001", testDay1Ruby, "りんごの話", nil)),
		"data/like.js":           ytd(t, "like", likeItem(tweetIDAt(t, testDay2), "みかんの話\n2行目")),
		"data/grok-chat-item.js": ytd(t, "grok_chat_item", grokItem("chat-1", "2024-01-03T00:00:00.000Z", "User", "ぶどうの話")),
	})
	mustBuild(t, c, pluginDir, allKinds(dir))
	return c, pluginDir
}

func findKyous(t *testing.T, c *pluginCache, pluginDir string, q sdk.Query) []sdk.Kyou {
	t.Helper()
	records, err := c.GetRecords(pluginDir, messageQueryOf(q))
	if err != nil {
		t.Fatal(err)
	}
	kyous, _ := kyousOfRecords("ja", records, q)
	return kyous
}

func dataTypesOf(kyous []sdk.Kyou) []string {
	types := []string{}
	for _, kyou := range kyous {
		types = append(types, kyou.DataType)
	}
	return types
}

func TestFindKyousFilters(t *testing.T) {
	c, pluginDir := buildSample(t)
	day1, day2 := at(t, testDay1), at(t, testDay2)
	tweetKyouID := kyouIDOf(kindTweet, testAccountID, "1001")
	for name, test := range map[string]struct {
		query sdk.Query
		want  []string
	}{
		"条件なし（新しい順）": {sdk.Query{}, []string{dataTypeGrok, dataTypeLike, dataTypeTweet}},
		"語":          {sdk.Query{Words: []string{"みかん"}}, []string{dataTypeLike}},
		"表示名":        {sdk.Query{Words: []string{"@testuser"}}, []string{dataTypeTweet}},
		"除外語":        {sdk.Query{NotWords: []string{"りんご"}}, []string{dataTypeGrok, dataTypeLike}},
		"開始":         {sdk.Query{CalendarStartTime: &day2}, []string{dataTypeGrok, dataTypeLike}},
		"終了":         {sdk.Query{CalendarEndTime: &day1}, []string{dataTypeTweet}},
		"ID":         {sdk.Query{IDs: []string{tweetKyouID}}, []string{dataTypeTweet}},
		"IDが0件の指定":   {sdk.Query{IDs: []string{}}, []string{}},
		"件数の上限は絞ってから適用する": {sdk.Query{Words: []string{"りんご"}, Limit: 1}, []string{dataTypeTweet}},
	} {
		if got := dataTypesOf(findKyous(t, c, pluginDir, test.query)); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// いいねは標準のブックマークになり、時刻の意味を説明の先頭に書くこと。タグは種類ごと。
func TestLikeBecomesURLog(t *testing.T) {
	c, pluginDir := buildSample(t)
	for _, kyou := range findKyous(t, c, pluginDir, sdk.Query{}) {
		if kyou.DataType != dataTypeLike {
			if kyou.Typed != nil {
				t.Errorf("%s に型別のデータが付いている", kyou.DataType)
			}
			continue
		}
		urlog := kyou.Typed.URLog
		if urlog.Title != "みかんの話" || !strings.HasPrefix(urlog.Description, tr("ja", "RECORD_LIKE_TIME_NOTE")+"\n") ||
			!strings.HasSuffix(urlog.Description, "2行目") || !strings.HasPrefix(urlog.URL, "https://x.com/i/web/status/") {
			t.Errorf("URLog = %+v", urlog)
		}
		if !slices.Equal(kyou.Tags, []string{"Twitter_like"}) || kyou.RepName != repName {
			t.Errorf("Kyou = %+v", kyou)
		}
	}
}

// 応答が大きすぎるときは、古い「いいね」だけを省くこと（超えると gkill が応答を丸ごと捨てる）。
func TestResponseSizeLimitDropsOldLikes(t *testing.T) {
	original := maxResponseBytes
	t.Cleanup(func() { maxResponseBytes = original })
	maxResponseBytes = 20_000
	start := at(t, testDay1)
	records := []record{}
	for i := range 100 {
		kind := kindLike
		if i%10 == 9 {
			kind = kindTweet
		}
		records = append(records, record{
			ID: kyouIDOf(kind, testAccountID, string(rune('A'+i))), Kind: kind, URL: statusURL("1001"),
			RelatedUnix: start.Add(-time.Duration(i) * time.Hour).Unix(), Text: strings.Repeat("<本文>", 10),
		})
	}
	kyous, trimmed := kyousOfRecords("ja", records, sdk.Query{})
	if trimmed == 0 || len(kyous)+trimmed != len(records) {
		t.Fatalf("Kyou = %d 件、省いた数 = %d", len(kyous), trimmed)
	}
	tweets, oldestLike := 0, start
	for _, kyou := range kyous {
		if kyou.DataType == dataTypeTweet {
			tweets++
		} else {
			oldestLike = kyou.RelatedTime
		}
	}
	if tweets != 10 {
		t.Errorf("投稿 = %d 件、want 10（投稿は省かない）", tweets)
	}
	if want := start.Add(-time.Duration(len(kyous)-tweets) * time.Hour); oldestLike.Before(want.Add(-3 * time.Hour)) {
		t.Errorf("新しい順に残っていない: いちばん古いいいね = %v", oldestLike)
	}
	if encoded, err := json.Marshal(kyous); err != nil || len(encoded) > maxResponseBytes {
		t.Errorf("応答 = %d バイト（%v）、上限 %d", len(encoded), err, maxResponseBytes)
	}
	// 言語で変わらないもの: ID・時刻・タグ
	english, _ := kyousOfRecords("en", records, sdk.Query{})
	if english[0].ID != kyous[0].ID || !english[0].RelatedTime.Equal(kyous[0].RelatedTime) || !slices.Equal(english[0].Tags, kyous[0].Tags) {
		t.Error("言語を変えると ID・時刻・タグが変わる")
	}
}

// 見積もりが少なすぎると応答が上限を超えて1件も出なくなり、多すぎると収まるはずの「いいね」まで省く。
func TestKyouBaseBytesIsCloseToActualSize(t *testing.T) {
	kyou := kyouOf("ja", record{ID: "00000000-0000-0000-0000-000000000000", Kind: kindLike, RelatedUnix: 1704067200})
	kyou.Typed.URLog.Title, kyou.Typed.URLog.Description = "", ""
	encoded, err := json.Marshal(kyou)
	if err != nil {
		t.Fatal(err)
	}
	// 配列の区切りのカンマ1つを足す
	if actual := len(encoded) + 1; kyouBaseBytes < actual || kyouBaseBytes > actual+40 {
		t.Errorf("kyouBaseBytes = %d、実際 = %d", kyouBaseBytes, actual)
	}
}
