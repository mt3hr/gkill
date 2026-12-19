package main

// FindKyous が期間と ID を SQL に渡し、語が無ければ本文を読まないこと（messageQuery）の固定。
//
// 基準は以前の経路（全メッセージを本文込みで読んで kyousOfMessages で絞る）。同じキャッシュに対して
// 期間（秒未満の境界・関連時刻 0・1970年より前）・ID（nil / [] / 一部 / 上限超え）・語の有無を組み合わせ、
// 返る Kyou が1件も変わらないことを見る。時刻・本文・ID は合成値。

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// sqlTestBaseUnix はテストの基準時刻（合成値）。
var sqlTestBaseUnix = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

// sqlTestBeforeEpochUnix は1970年より前の時刻（合成値）。関連時刻 0 の扱いの境目を見るのに使う。
var sqlTestBeforeEpochUnix = time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

// insertSQLTestMessages はキャッシュに合成のメッセージを直接書く。
func insertSQLTestMessages(t *testing.T, c *pluginCache, pluginDir string) {
	t.Helper()
	if err := c.openDB(pluginDir); err != nil {
		t.Fatalf("openDB: %v", err)
	}
	db := c.conn()
	for _, conv := range []struct{ id, title string }{
		{"conv-1", "gamma の会話"},
		{"conv-2", "雑談"},
		// conv-3 は会話の行が無い（タイトルは空になる）
	} {
		if _, err := db.Exec(`INSERT INTO conv_cache(conv_id, title, create_time_unix) VALUES(?,?,?)`,
			conv.id, conv.title, sqlTestBaseUnix); err != nil {
			t.Fatalf("insert conv: %v", err)
		}
	}
	for _, m := range []struct {
		id, convID, text, attachments string
		related                       int64
	}{
		{"msg-zero-0001", "conv-1", "関連時刻が不明 alpha", "", 0},
		{"msg-old-0001", "conv-2", "1970年より前 beta", "", sqlTestBeforeEpochUnix},
		{"msg-early-0001", "conv-1", "alpha と beta", "", sqlTestBaseUnix},
		{"msg-mid-0001", "conv-2", "alpha だけ", "delta.png", sqlTestBaseUnix + 3600},
		{"msg-late-0001", "conv-3", "beta だけ", "", sqlTestBaseUnix + 7200},
	} {
		if _, err := db.Exec(`INSERT INTO msg_cache(msg_id, conv_id, sender, text, attachments, related_time_unix, create_time_unix) VALUES(?,?,?,?,?,?,?)`,
			m.id, m.convID, "user", m.text, m.attachments, m.related, m.related); err != nil {
			t.Fatalf("insert msg: %v", err)
		}
	}
}

func sortedKyousByID(kyous []sdk.Kyou) []sdk.Kyou {
	sorted := slices.Clone(kyous)
	slices.SortFunc(sorted, func(a, b sdk.Kyou) int { return strings.Compare(a.ID, b.ID) })
	return sorted
}

func TestFindKyousSQLMatchesGoFilter(t *testing.T) {
	c, pluginDir := newTestCache(t)
	insertSQLTestMessages(t, c, pluginDir)
	all, err := c.GetMessages(pluginDir, messageQuery{})
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}

	at := func(unix int64, nanos int64) *time.Time {
		value := time.Unix(unix, nanos)
		return &value
	}
	starts := []*time.Time{nil, at(sqlTestBaseUnix+3600, 0), at(sqlTestBaseUnix+3600, 500_000_000), at(sqlTestBeforeEpochUnix-3600, 0)}
	ends := []*time.Time{nil, at(sqlTestBaseUnix+3600, 0), at(sqlTestBaseUnix+3600, 500_000_000), at(sqlTestBeforeEpochUnix+3600, 0)}
	overLimitIDs := []string{"msg-mid-0001", "msg-late-0001"}
	for i := range maxSQLIDs {
		overLimitIDs = append(overLimitIDs, fmt.Sprintf("filler-%d", i))
	}
	idSets := [][]string{nil, {}, {"msg-mid-0001", "msg-zero-0001", "msg-unknown"}, overLimitIDs}
	wordQueries := []sdk.Query{
		{},
		{Words: []string{"alpha"}},
		{NotWords: []string{"alpha"}},
		{Words: []string{"gamma"}},
		{Words: []string{"delta"}},
		{Words: []string{"alpha", "beta"}, WordsAnd: true},
		{Words: []string{"msg-late"}},
	}

	for si, start := range starts {
		for ei, end := range ends {
			for ii, ids := range idSets {
				for wi, wordQuery := range wordQueries {
					q := wordQuery
					q.CalendarStartTime = start
					q.CalendarEndTime = end
					q.IDs = ids
					want := sortedKyousByID(kyousOfMessages(all, q))
					msgs, err := c.GetMessages(pluginDir, messageQueryOf(q))
					if err != nil {
						t.Fatalf("GetMessages: %v", err)
					}
					got := sortedKyousByID(kyousOfMessages(msgs, q))
					if len(want) == 0 && len(got) == 0 {
						continue
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("start#%d end#%d ids#%d words#%d: SQL で絞った結果が以前の経路と違う\n got  %v\n want %v",
							si, ei, ii, wi, got, want)
					}
				}
			}
		}
	}
}

// 絞り込みが本当に SQL で行われていること（読む量が減ること）。結果が同じなだけでは、全件読みに戻っても気づけない。
func TestGetMessagesReadsLess(t *testing.T) {
	c, pluginDir := newTestCache(t)
	insertSQLTestMessages(t, c, pluginDir)

	t.Run("語が無ければ本文・添付名・タイトルを読まない", func(t *testing.T) {
		msgs, err := c.GetMessages(pluginDir, messageQueryOf(sdk.Query{}))
		if err != nil || len(msgs) != 5 {
			t.Fatalf("GetMessages = %d件, err=%v", len(msgs), err)
		}
		for _, msg := range msgs {
			if msg.Text != "" || msg.Attachments != "" || msg.ConvTitle != "" {
				t.Errorf("本文・添付名・タイトルのどれかを読んでいる: %+v", msg)
			}
		}
	})
	t.Run("除外語だけでも本文を読む", func(t *testing.T) {
		msgs, err := c.GetMessages(pluginDir, messageQueryOf(sdk.Query{NotWords: []string{"alpha"}}))
		if err != nil {
			t.Fatalf("GetMessages: %v", err)
		}
		if !slices.ContainsFunc(msgs, func(msg cachedMessage) bool { return msg.Text != "" && msg.ConvTitle != "" }) {
			t.Errorf("除外語の判定に要る本文とタイトルを読んでいない: %+v", msgs)
		}
	})
	t.Run("期間と ID は SQL で絞る", func(t *testing.T) {
		start := time.Unix(sqlTestBaseUnix+3600, 0)
		msgs, err := c.GetMessages(pluginDir, messageQueryOf(sdk.Query{CalendarStartTime: &start, IDs: []string{"msg-mid-0001", "msg-early-0001"}}))
		if err != nil || len(msgs) != 1 || msgs[0].MsgID != "msg-mid-0001" {
			t.Errorf("期間と ID の両方に入る1件だけのはず: %+v, err=%v", msgs, err)
		}
	})
	t.Run("IDs が [] なら読まない", func(t *testing.T) {
		msgs, err := c.GetMessages(pluginDir, messageQueryOf(sdk.Query{IDs: []string{}}))
		if err != nil || len(msgs) != 0 {
			t.Errorf("0件のはず: %+v, err=%v", msgs, err)
		}
	})
}
