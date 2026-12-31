package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// タグの絞り込みは、条件によって読み方が変わる（全部読む・名前で絞る・残った記録に付いたタグだけ読む）。
// どの読み方でも、「タグの条件を外して検索し、決まりどおりに1件ずつ選んだ結果」と、記録も並びも同じになること。
// ずれてもエラーは出ない（タグの付いた記録が消える、「タグなし」に混ざる）ので、条件を乱数で作って比べる（種は固定）。
func TestFindKyous_TagConditionsSameAsPickingOneByOne(t *testing.T) {
	for _, isCached := range []bool{true, false} {
		t.Run(fmt.Sprintf("isCached=%v", isCached), func(t *testing.T) {
			if isCached {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
			device, err := gkillAPI.GetDevice()
			if err != nil {
				t.Fatalf("GetDevice: %v", err)
			}
			random := rand.New(rand.NewPCG(4, 1))
			firstDay := time.Date(2024, 1, 1, 9, 0, 0, 0, time.Local)

			targetIDs := []string{}
			for i := range 40 {
				at := firstDay.AddDate(0, 0, i).Add(time.Duration(i) * time.Minute)
				targetIDs = append(targetIDs, addTestKmemoAtTime(t, tsURL, sessionID, fmt.Sprintf("メモ%d word%d", i, i%3), at))
			}
			for i := range 4 {
				at := firstDay.AddDate(0, 0, 10*i).Add(time.Hour)
				end := at.Add(time.Hour)
				targetIDs = append(targetIDs,
					addTestTimeIsWithPeriod(t, tsURL, sessionID, fmt.Sprintf("打刻%d", i), at, &end),
					addTestReKyouTo(t, tsURL, sessionID, targetIDs[7*i], at),
					addTestMi(t, tsURL, sessionID, fmt.Sprintf("タスク%d", i), "Inbox"),
					addTestMiReKyou(t, tsURL, sessionID, targetIDs[9*i], "Inbox"))
			}

			// 名前や付け先を変えたタグ、削除したタグを混ぜる
			names := []string{"TagA", "TagB", "TagC", "TagD", "TagE", "taga"}
			tags := map[string]reps.Tag{}
			for i := range 100 {
				tag := reps.Tag{
					ID: GenerateNewID(), TargetID: targetIDs[random.IntN(len(targetIDs))], Tag: names[random.IntN(len(names))],
					RelatedTime: firstDay, CreateTime: firstDay, CreateApp: "test", CreateUser: "admin",
					UpdateTime: firstDay, UpdateApp: "test", UpdateUser: "admin",
				}
				postTestTag(t, tsURL+"/api/add_tag", &req_res.AddTagRequest{SessionID: sessionID, LocaleName: "ja", Tag: tag})
				if i%2 == 0 {
					switch random.IntN(3) {
					case 0:
						tag.Tag = names[random.IntN(len(names))]
					case 1:
						tag.TargetID = targetIDs[random.IntN(len(targetIDs))]
					case 2:
						tag.IsDeleted = true
					}
					tag.UpdateTime = tag.UpdateTime.Add(time.Hour)
					postTestTag(t, tsURL+"/api/update_tag", &req_res.UpdateTagRequest{SessionID: sessionID, LocaleName: "ja", Tag: tag})
				}
				tags[tag.ID] = tag
			}

			search := func(query find.FindQuery) []string {
				query.OnlyLatestData = true // usecase.GetKyous と同じ
				kyous, gkillErrs, err := (&api.FindFilter{}).FindKyous(context.Background(), "admin", device, gkillAPI.GkillDAOManager, &query)
				if err != nil || len(gkillErrs) != 0 {
					t.Fatalf("FindKyous: %v %v", err, gkillErrs)
				}
				rows := []string{}
				for _, kyou := range kyous {
					rows = append(rows, kyou.ID+" "+kyou.DataType)
				}
				return rows
			}

			resultCount := 0
			for i := range 120 {
				base := find.FindQuery{}
				if random.IntN(3) != 0 {
					start := firstDay.AddDate(0, 0, random.IntN(40)).Truncate(time.Hour)
					end := start.AddDate(0, 0, 1+random.IntN(14))
					base.CalendarStartTime, base.CalendarEndTime = &start, &end
				}
				switch random.IntN(8) {
				case 0:
					base.Words = []string{"word1"}
				case 1:
					base.NotWords = []string{"word1"}
				case 2:
					base.ForMi, base.MiCheckState = true, find.All
				case 3:
					base.IDs = targetIDs[:25]
				}

				query := base
				query.TagsAnd = random.IntN(3) == 0
				if random.IntN(6) != 0 {
					query.Tags = []string{}
					for _, name := range append(names, api.NoTags, "存在しない名前") {
						if random.IntN(3) == 0 {
							query.Tags = append(query.Tags, name)
						}
					}
				}
				if !query.TagsAnd && query.Tags != nil && random.IntN(3) == 0 {
					// 名前が33個以上だと、「タグなし」を含まなくても全部のタグを読む
					for i := range 33 {
						query.Tags = append(query.Tags, fmt.Sprintf("使っていない名前%d", i))
					}
				}
				if random.IntN(3) == 0 {
					query.HideTags = []string{names[random.IntN(len(names))]}
				}

				want := []string{}
				for _, row := range search(base) {
					if isPickedByTags(&query, strings.Fields(row)[0], tags) {
						want = append(want, row)
					}
				}
				if got := search(query); !slices.Equal(got, want) {
					queryJSON, _ := json.Marshal(query)
					t.Fatalf("%d回目: 1件ずつ選んだ結果と違う %s\n got = %d件 %v\nwant = %d件 %v", i, queryJSON, len(got), got, len(want), want)
				}
				resultCount += len(want)
			}
			if resultCount == 0 {
				t.Error("どの条件でも0件だった（テストの前提が崩れている）")
			}
		})
	}
}

// setUpTagReadTest は、キャッシュを使う設定で、TagA を付けた記録とタグの無い記録を1件ずつ持つサーバを用意する。
func setUpTagReadTest(t *testing.T) (repositories *reps.GkillRepositories, taggedID string, findKyous func(query find.FindQuery) ([]string, error)) {
	t.Helper()
	useCacheInMemory(t)
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	t.Cleanup(cleanup)
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	repositories, err = gkillAPI.GkillDAOManager.GetRepositories("admin", device)
	if err != nil {
		t.Fatalf("GetRepositories: %v", err)
	}
	taggedID = addTestKmemo(t, tsURL, sessionID, "タグの付いたメモ")
	addTestKmemo(t, tsURL, sessionID, "タグの無いメモ")
	addTestTagTo(t, tsURL, sessionID, taggedID, "TagA")
	return repositories, taggedID, func(query find.FindQuery) ([]string, error) {
		query.OnlyLatestData = true // usecase.GetKyous と同じ
		kyous, gkillErrs, err := (&api.FindFilter{}).FindKyous(context.Background(), "admin", device, gkillAPI.GkillDAOManager, &query)
		if err == nil && len(gkillErrs) != 0 {
			t.Fatalf("FindKyous: %v", gkillErrs)
		}
		ids := []string{}
		for _, kyou := range kyous {
			ids = append(ids, kyou.ID)
		}
		return ids, err
	}
}

// 本検索の後のタグの読み取りに失敗したら、検索もエラーにする。
// 捨てると、タグの付いた記録まで「タグなし」として、エラーも出ずに返る。
func TestFindKyous_TagReadAfterMainSearchFails(t *testing.T) {
	repositories, _, findKyous := setUpTagReadTest(t)
	query := find.FindQuery{Tags: []string{api.NoTags}}
	if ids, err := findKyous(query); err != nil || len(ids) != 1 {
		t.Fatalf("タグの表を消す前: %d件 err = %v, want 1件（テストの前提が崩れている）", len(ids), err)
	}
	if _, err := repositories.CacheMemoryDB.Exec(`DROP TABLE "admin_TAG"`); err != nil {
		t.Fatalf("DROP TABLE: %v", err)
	}
	if ids, err := findKyous(query); err == nil {
		t.Errorf("タグを読めないのに、エラーなしで %d件返した", len(ids))
	}
}

// findTagsCountingRep は、全部のタグを読んだ回数を数える rep。付け先から引けない rep として扱われる。
type findTagsCountingRep struct {
	reps.TagRepository
	count *int
}

func (r findTagsCountingRep) FindTags(ctx context.Context, query *find.FindQuery) ([]reps.Tag, error) {
	*r.count++
	return r.TagRepository.FindTags(ctx, query)
}

// 記録のタグと打刻のタグの両方が全部のタグを使う検索でも、読むのは1回だけ。
func TestFindKyous_ReadsAllTagsOnceForKyousAndTimeIs(t *testing.T) {
	repositories, _, findKyous := setUpTagReadTest(t)
	count := 0
	for i, rep := range repositories.TagReps {
		repositories.TagReps[i] = findTagsCountingRep{rep, &count}
	}
	manyNames := []string{"TagA"}
	for i := range 33 {
		manyNames = append(manyNames, fmt.Sprintf("使っていない名前%d", i))
	}
	if _, err := findKyous(find.FindQuery{Tags: manyNames, TimeIsWords: []string{"打刻"}, TimeIsTags: manyNames}); err != nil {
		t.Fatalf("FindKyous: %v", err)
	}
	if want := len(repositories.TagReps); count != want {
		t.Errorf("FindTags を%d回呼んだ, want %d回（rep ごとに1回）", count, want)
	}
}

// idsRecordingRep は、本検索が渡した IDs を覚える rep。
type idsRecordingRep struct {
	reps.Repository
	ids *[][]string
}

func (r idsRecordingRep) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]reps.Kyou, error) {
	*r.ids = append(*r.ids, query.IDs)
	return r.Repository.FindKyous(ctx, query)
}

// 少ないタグだけで絞る検索では、本検索がタグの付いた記録だけを調べる。全部を調べても結果は同じなので、渡した条件で確かめる。
func TestFindKyous_SearchesOnlyTaggedKyous(t *testing.T) {
	repositories, taggedID, findKyous := setUpTagReadTest(t)
	passedIDs := [][]string{}
	repositories.Reps[0] = idsRecordingRep{repositories.Reps[0], &passedIDs}
	for _, tt := range []struct {
		tag  string
		want []string
	}{
		{"TagA", []string{taggedID}},
		{"使っていない名前", []string{}},
	} {
		passedIDs = nil
		ids, err := findKyous(find.FindQuery{Tags: []string{tt.tag}})
		if err != nil {
			t.Fatalf("%s: FindKyous: %v", tt.tag, err)
		}
		if !slices.Equal(ids, tt.want) {
			t.Errorf("%s: 結果 = %v, want %v", tt.tag, ids, tt.want)
		}
		if len(passedIDs) != 1 || passedIDs[0] == nil || !slices.Equal(passedIDs[0], tt.want) {
			t.Errorf("%s: 本検索に渡した IDs = %#v, want %v を1回", tt.tag, passedIDs, tt.want)
		}
	}
}

// isPickedByTags は、記録がタグの条件に合うかを、付いているタグを1つずつ見て決める。
func isPickedByTags(query *find.FindQuery, targetID string, tags map[string]reps.Tag) bool {
	attached := []string{}
	for _, tag := range tags {
		if tag.TargetID == targetID && !tag.IsDeleted {
			attached = append(attached, tag.Tag)
		}
	}
	isAttached := func(name string) bool {
		return slices.ContainsFunc(attached, func(tagName string) bool { return strings.EqualFold(tagName, name) })
	}
	for _, tagName := range attached {
		// 非表示にするタグでも、同じ名前を tags で選んでいれば消さない
		if slices.ContainsFunc(query.HideTags, func(name string) bool { return strings.EqualFold(tagName, name) }) && !slices.Contains(query.Tags, tagName) {
			return false
		}
	}
	if query.Tags == nil {
		return true
	}
	matches := func(name string) bool {
		if name == api.NoTags {
			return len(attached) == 0
		}
		return isAttached(name)
	}
	if query.TagsAnd {
		return len(query.Tags) != 0 && !slices.ContainsFunc(query.Tags, func(name string) bool { return !matches(name) })
	}
	return slices.ContainsFunc(query.Tags, matches)
}

func postTestTag(t *testing.T, url string, request any) {
	t.Helper()
	resp := postJSON(t, url, request)
	defer resp.Body.Close()
	var result struct {
		Errors []any `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("%s: %v", url, result.Errors)
	}
}
