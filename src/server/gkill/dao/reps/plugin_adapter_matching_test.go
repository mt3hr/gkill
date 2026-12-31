package reps

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
)

// プラグインのアダプタの判定は、時間のかかる語の判定を最後に回し、IDs を集合で調べる。
// このファイルは、その前の書き方（語を先に見る・IDs を先頭から順に比べる）と、
// どの条件の組み合わせでも結果と並びが同じことを確かめる。

// matchWordsOneByOne と matchIDsOneByOne は、書き換える前の判定。
func matchWordsOneByOne(target string, id string, query *find.FindQuery) bool {
	if query == nil || !query.HasWordFilter() {
		return true
	}
	loweredID := strings.ToLower(id)
	if query.WordsSkipIDMatch {
		loweredID = ""
	}
	return find_word.MatchLoweredWords(strings.ToLower(target), loweredID,
		find_word.LowerWords(query.Words), find_word.LowerWords(query.NotWords), query.WordsAnd)
}

func matchIDsOneByOne(id string, query *find.FindQuery) bool {
	return query == nil || query.IDs == nil || slices.Contains(query.IDs, id)
}

func matchCalendarForTest(at time.Time, query *find.FindQuery) bool {
	return query == nil ||
		((query.CalendarStartTime == nil || !at.Before(*query.CalendarStartTime)) &&
			(query.CalendarEndTime == nil || !at.After(*query.CalendarEndTime)))
}

func matchPlayingForTest(timeis *TimeIs, query *find.FindQuery) bool {
	if query == nil || query.PlayingTime == nil {
		return true
	}
	return timeis != nil && !query.PlayingTime.Before(timeis.StartTime) &&
		(timeis.EndTime == nil || !query.PlayingTime.After(*timeis.EndTime))
}

// matchingStubPlugin は、用意した索引をそのまま返すプラグイン。
type matchingStubPlugin struct {
	PluginRepository
	manifest gkill_plugin.PluginManifest
	index    *PluginTypedIndex
}

func (p *matchingStubPlugin) GetManifest() gkill_plugin.PluginManifest { return p.manifest }
func (p *matchingStubPlugin) TypedIndex() *PluginTypedIndex            { return p.index }

func newMatchingStubAdapters(records []*pluginTypedRecord) PluginTypedRepositories {
	snapshot := newEmptyPluginIndexSnapshot(true)
	// テストの途中で作り直しが始まらないようにする
	snapshot.builtAt = time.Now().Add(time.Hour)
	snapshot.records = records
	for _, record := range records {
		snapshot.byID[record.ID] = record
		for _, tag := range record.Tags {
			snapshot.tagsByID[tag.ID] = tag
		}
		for _, text := range record.Texts {
			snapshot.textsByID[text.ID] = text
		}
		for _, notification := range record.Notifications {
			snapshot.notificationsByID[notification.ID] = notification
		}
	}
	index := newPluginTypedIndex(&stubIndexSource{})
	index.snapshot.Store(snapshot)
	return NewPluginTypedRepositories(&matchingStubPlugin{
		manifest: gkill_plugin.PluginManifest{RepName: "StubRep", Provides: gkill_plugin.AllPluginProvidedKinds},
		index:    index,
	})
}

var matchingBaseTime = time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)

// matchingRecords は、1つの記録が複数の種別を持つもの・持たないものを混ぜた記録。
//
// TimeIs・Kmemo・GitCommitLog の本文は、1つの記録の中でも変えておく（同じにすると、別の種別の本文を見る間違いに気づけない）。
// ID と除外語には大文字を入れておく（小文字だけだと、小文字にそろえる処理が抜けても気づけない）。
func matchingRecords() []*pluginTypedRecord {
	texts := []string{"牛乳を買う MILK", "milk and bread", "Bread", "", "abcdef0 という語"}
	records := []*pluginTypedRecord{}
	for i, text := range texts {
		at := matchingBaseTime.Add(time.Duration(i) * time.Hour)
		end := at.Add(90 * time.Minute)
		id := fmt.Sprintf("ABCDEF%02d-0000-0000-0000-000000000000", i)
		record := &pluginTypedRecord{ID: id}
		addKyou := func(dataType string, relatedTime time.Time) {
			record.Kyous = append(record.Kyous, Kyou{ID: id, DataType: dataType, RelatedTime: relatedTime})
		}
		record.TimeIs = &TimeIs{ID: id, Title: text, StartTime: at}
		addKyou("timeis_start", at)
		if i%2 == 0 {
			record.TimeIs.EndTime = &end
			addKyou(pluginDataTypeTimeIsEnd, end)
		}
		if i != 1 {
			record.Kmemo = &Kmemo{ID: id, Content: texts[(i+1)%len(texts)], RelatedTime: at}
			record.KC = &KC{ID: id, Title: text, NumValue: json.Number("10"), RelatedTime: at}
			addKyou("kmemo", at)
		}
		if i != 2 {
			record.URLog = &URLog{ID: id, Title: text, RelatedTime: at}
			record.Nlog = &Nlog{ID: id, Shop: text, Amount: json.Number("100"), RelatedTime: at}
			record.Lantana = &Lantana{ID: id, Mood: i, RelatedTime: at}
		}
		record.Mi = &Mi{ID: id, Title: text, BoardName: []string{"Inbox", "Bread"}[i%2]}
		addKyou("mi_create", at)
		record.GitCommitLog = &GitCommitLog{ID: id, CommitMessage: texts[(i+2)%len(texts)], RelatedTime: at}
		record.Tags = []Tag{{ID: "tag-" + id, TargetID: id, Tag: text}}
		record.Texts = []Text{{ID: "text-" + id, TargetID: id, Text: text}}
		record.Notifications = []Notification{{ID: "notification-" + id, TargetID: id, Content: text}}
		records = append(records, record)
	}
	return records
}

// matchingQueries は、判定に使う条件の全部の組み合わせ。先頭は条件なし（nil）。
func matchingQueries(records []*pluginTypedRecord) []*find.FindQuery {
	first, second := records[0].ID, records[1].ID
	start, end := matchingBaseTime.Add(time.Hour), matchingBaseTime.Add(2*time.Hour)
	playing := matchingBaseTime.Add(75 * time.Minute)
	board := "Bread"
	queries := []*find.FindQuery{nil}
	for _, words := range [][]string{nil, {}, {"milk"}, {"MILK", "Bread"}, {"abcdef0"}, {"10"}} {
		for _, notWords := range [][]string{nil, {}, {"Bread"}} {
			for _, wordsAnd := range []bool{false, true} {
				for _, skipID := range []bool{false, true} {
					for _, ids := range [][]string{nil, {}, {first}, {second, second, "not-exist", first, "tag-" + first, "text-" + second, "notification-" + first}} {
						for _, calendar := range [][2]*time.Time{{nil, nil}, {&start, nil}, {nil, &end}, {&start, &end}} {
							for _, playingTime := range []*time.Time{nil, &playing} {
								for _, repTypes := range [][]string{nil, {"timeis", "kmemo"}} {
									queries = append(queries, &find.FindQuery{
										Words: words, NotWords: notWords, WordsAnd: wordsAnd, WordsSkipIDMatch: skipID,
										IDs: ids, CalendarStartTime: calendar[0], CalendarEndTime: calendar[1], PlayingTime: playingTime,
										RepTypes: repTypes, IncludeEndTimeIs: len(repTypes) != 0,
										MiBoardName: map[bool]*string{true: &board}[wordsAnd],
									})
								}
							}
						}
					}
				}
			}
		}
	}
	return queries
}

func describeMatchingQuery(query *find.FindQuery) string {
	b, _ := json.Marshal(query)
	return string(b)
}

func TestPluginTypedAdapters_MatchingAgreesWithOneByOne(t *testing.T) {
	ctx := context.Background()
	records := matchingRecords()
	adapters := newMatchingStubAdapters(records)

	// 種別ごとの、書き換える前の判定（語・IDs のほかに見る条件は、種別ごとに違う）
	at := func(record *pluginTypedRecord) time.Time { return record.TimeIs.StartTime }
	calendar := func(record *pluginTypedRecord, query *find.FindQuery) bool {
		return matchCalendarForTest(at(record), query)
	}
	finders := []struct {
		kind  gkill_plugin.PluginProvidedKind
		has   func(*pluginTypedRecord) bool
		other func(*pluginTypedRecord, *find.FindQuery) bool
		find  func(*find.FindQuery) ([]string, error)
	}{
		{gkill_plugin.PluginProvidesKmemo, func(r *pluginTypedRecord) bool { return r.Kmemo != nil }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.Kmemo.FindKmemo(ctx, q)
			return idsOf(found, func(v Kmemo) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesKC, func(r *pluginTypedRecord) bool { return r.KC != nil }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.KC.FindKC(ctx, q)
			return idsOf(found, func(v KC) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesURLog, func(r *pluginTypedRecord) bool { return r.URLog != nil }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.URLog.FindURLog(ctx, q)
			return idsOf(found, func(v URLog) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesNlog, func(r *pluginTypedRecord) bool { return r.Nlog != nil }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.Nlog.FindNlog(ctx, q)
			return idsOf(found, func(v Nlog) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesLantana, func(r *pluginTypedRecord) bool { return r.Lantana != nil }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.Lantana.FindLantana(ctx, q)
			return idsOf(found, func(v Lantana) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesTimeIs, func(*pluginTypedRecord) bool { return true }, func(r *pluginTypedRecord, q *find.FindQuery) bool {
			return calendar(r, q) && matchPlayingForTest(r.TimeIs, q)
		}, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.TimeIs.FindTimeIs(ctx, q)
			return idsOf(found, func(v TimeIs) string { return v.ID }), err
		}},
		// FindMi は期間を見ない。見るようにすると、期間つきの共有ページで、期間の外に作ったタスクの中身が空になる
		{gkill_plugin.PluginProvidesMi, func(*pluginTypedRecord) bool { return true }, func(r *pluginTypedRecord, q *find.FindQuery) bool {
			return q == nil || q.MiBoardName == nil || *q.MiBoardName == r.Mi.BoardName
		}, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.Mi.FindMi(ctx, q)
			return idsOf(found, func(v Mi) string { return v.ID }), err
		}},
		{gkill_plugin.PluginProvidesGitCommitLog, func(*pluginTypedRecord) bool { return true }, calendar, func(q *find.FindQuery) ([]string, error) {
			found, err := adapters.GitCommitLog.FindGitCommitLog(ctx, q)
			return idsOf(found, func(v GitCommitLog) string { return v.ID }), err
		}},
	}
	hits := map[gkill_plugin.PluginProvidedKind]int{}
	for _, query := range matchingQueries(records) {
		for _, finder := range finders {
			want := []string{}
			for _, record := range records {
				if finder.has(record) && matchWordsOneByOne(pluginTypedFindWordText(record, finder.kind), record.ID, query) &&
					matchIDsOneByOne(record.ID, query) && finder.other(record, query) {
					want = append(want, record.ID)
				}
			}
			got, err := finder.find(query)
			if err != nil {
				t.Fatalf("%s: %v", finder.kind, err)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("%s: got %v, want %v\n条件: %s", finder.kind, got, want, describeMatchingQuery(query))
			}
			hits[finder.kind] += len(want)
		}
	}
	for _, finder := range finders {
		if hits[finder.kind] == 0 {
			t.Errorf("%s: 1件も当たる条件が無く、比べたことにならない", finder.kind)
		}
	}
}

func TestPluginTypedAdapters_FindKyousMatchingAgreesWithOneByOne(t *testing.T) {
	ctx := context.Background()
	records := matchingRecords()
	adapters := newMatchingStubAdapters(records)
	hits := 0
	for _, query := range matchingQueries(records) {
		kinds := map[gkill_plugin.PluginProvidedKind]struct{}{gkill_plugin.PluginProvidesTimeIs: {}}
		if query != nil && query.RepTypes != nil {
			kinds[gkill_plugin.PluginProvidesKmemo] = struct{}{}
		}
		want := []string{}
		for _, record := range records {
			if !matchWordsOneByOne(pluginTypedFindWordTextForKinds(record, kinds), record.ID, query) || !matchPlayingForTest(record.TimeIs, query) {
				continue
			}
			for _, kyou := range record.Kyous {
				if matchIDsOneByOne(kyou.ID, query) && matchCalendarForTest(kyou.RelatedTime, query) &&
					(query == nil || query.IncludeEndTimeIs || kyou.DataType != pluginDataTypeTimeIsEnd) {
					want = append(want, kyou.ID+" "+kyou.DataType)
				}
			}
		}
		found, err := adapters.TimeIs.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("FindKyous: %v", err)
		}
		got := idsOf(found["StubRep"], func(v Kyou) string { return v.ID + " " + v.DataType })
		if !slices.Equal(got, want) {
			t.Fatalf("FindKyous: got %v, want %v\n条件: %s", got, want, describeMatchingQuery(query))
		}
		hits += len(want)
	}
	if hits == 0 {
		t.Error("1件も当たる条件が無く、比べたことにならない")
	}
}

func TestPluginAttachedAdapters_MatchingAgreesWithOneByOne(t *testing.T) {
	ctx := context.Background()
	records := matchingRecords()
	adapters := newMatchingStubAdapters(records)
	hits := map[string]int{}
	for _, query := range matchingQueries(records) {
		want := map[string][]string{}
		add := func(kind string, id string, text string) {
			if matchIDsOneByOne(id, query) && matchWordsOneByOne(text, id, query) {
				want[kind] = append(want[kind], id)
			}
		}
		for _, record := range records {
			add("tag", record.Tags[0].ID, record.Tags[0].Tag)
			add("text", record.Texts[0].ID, record.Texts[0].Text)
			add("notification", record.Notifications[0].ID, record.Notifications[0].Content)
		}
		tags, err := adapters.Tag.FindTags(ctx, query)
		if err != nil {
			t.Fatalf("FindTags: %v", err)
		}
		texts, err := adapters.Text.FindTexts(ctx, query)
		if err != nil {
			t.Fatalf("FindTexts: %v", err)
		}
		notifications, err := adapters.Notification.FindNotifications(ctx, query)
		if err != nil {
			t.Fatalf("FindNotifications: %v", err)
		}
		for kind, got := range map[string][]string{
			"tag":          idsOf(tags, func(v Tag) string { return v.ID }),
			"text":         idsOf(texts, func(v Text) string { return v.ID }),
			"notification": idsOf(notifications, func(v Notification) string { return v.ID }),
		} {
			// 付随データは map から集めるので、並びは決まっていない
			slices.Sort(got)
			if !slices.Equal(got, want[kind]) {
				t.Fatalf("%s: got %v, want %v\n条件: %s", kind, got, want[kind], describeMatchingQuery(query))
			}
			hits[kind] += len(got)
		}
	}
	for _, kind := range []string{"tag", "text", "notification"} {
		if hits[kind] == 0 {
			t.Errorf("%s: 1件も当たる条件が無く、比べたことにならない", kind)
		}
	}
}

func idsOf[T any](values []T, id func(T) string) []string {
	ids := make([]string, 0, len(values))
	for _, value := range values {
		ids = append(ids, id(value))
	}
	return ids
}

// ID で1件に絞った検索で、ほかの記録の本文を読まない（小文字にしない）こと。
// リポストの参照先を探す検索が、参照先の ID だけを渡してこの形になる。
func TestPluginTypedAdapters_ReadsOnlyRecordsNarrowedByOtherConditions(t *testing.T) {
	const recordCount = 1000
	records := make([]*pluginTypedRecord, recordCount)
	for i := range records {
		id := fmt.Sprintf("%08d-0000-0000-0000-000000000000", i)
		records[i] = &pluginTypedRecord{
			ID:    id,
			Kmemo: &Kmemo{ID: id, Content: "MILK", RelatedTime: matchingBaseTime},
			Kyous: []Kyou{{ID: id, DataType: "kmemo", RelatedTime: matchingBaseTime}},
		}
	}
	adapters := newMatchingStubAdapters(records)
	query := &find.FindQuery{Words: []string{"milk"}, IDs: []string{records[0].ID}}
	allocs := testing.AllocsPerRun(10, func() {
		found, err := adapters.Kmemo.FindKyous(context.Background(), query)
		if err != nil || len(found["StubRep"]) != 1 {
			t.Fatalf("FindKyous: %v件, %v", len(found["StubRep"]), err)
		}
	})
	// 本文を小文字にするたびに1回確保する。全部の記録で行えば recordCount 回を超える
	if allocs > recordCount/10 {
		t.Errorf("確保 = %v回。ID で絞る前に、ほかの記録の本文まで読んでいる", allocs)
	}
}
