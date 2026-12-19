package api

// miボード向けフィルタ（filterMiForMi / overrideKyous / sortResultKyous）の回帰テスト。
//
// 修正対象のバグ:
//   - MiCheckState未指定(空文字)だとswitchにdefaultが無く、mi検索が無条件0件になっていた
//   - overrideKyousのフォールバックが「_create」としながらUpdateTimeを表示時刻にしていた
//   - miソートのCreateTime同着にタイブレークが無く、不安定ソートで順序が実行毎に変わっていた
//
// 対になるクライアントのテスト:
// src/client/__tests__/unit/classes/kyou-local-insert-mi-parity.test.ts
// （追加した記録を再検索せず列へ差し込むため、クライアントが同じ規則を実装している）

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// MiCheckState未指定(空文字)はAll扱いでmiが返ること
func TestFilterMiForMi_EmptyCheckStateTreatsAsAll(t *testing.T) {
	ctx := context.Background()

	miRep, err := reps.NewMiRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "mi.db"), true)
	if err != nil {
		t.Fatalf("failed to create mi repository: %v", err)
	}
	t.Cleanup(func() { miRep.Close(ctx) })

	baseTime := time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local)
	mi := reps.Mi{
		ID: "mi-1", Title: "タスク", BoardName: "default",
		CreateTime: baseTime, UpdateTime: baseTime,
		CreateApp: "test", CreateDevice: "test", CreateUser: "test",
		UpdateApp: "test", UpdateDevice: "test", UpdateUser: "test",
	}
	if err := miRep.AddMiInfo(ctx, mi); err != nil {
		t.Fatalf("AddMiInfo failed: %v", err)
	}

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			ForMi:           true,
			MiCheckState:    "", // 未指定
			OnlyLatestData:  true,
			IncludeCreateMi: true,
			IncludeCheckMi:  true,
			IncludeLimitMi:  true,
			IncludeStartMi:  true,
			IncludeEndMi:    true,
		},
		Repositories: &reps.GkillRepositories{
			MiReps:       reps.MiRepositories{miRep},
			MiReKyouReps: reps.MiReKyouRepositories{},
		},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"mi-1": {{ID: "mi-1", DataType: "mi_create", RelatedTime: baseTime, UpdateTime: baseTime}},
		},
	}

	f := &FindFilter{}
	if _, err := f.filterMiForMi(ctx, findCtx); err != nil {
		t.Fatalf("filterMiForMi failed: %v", err)
	}

	if _, exist := findCtx.MatchKyousCurrent["mi-1"]; !exist {
		t.Errorf("mi_check_state未指定はAll扱いでmiが残るはず: got %v", keysOfKyouMap(findCtx.MatchKyousCurrent))
	}
}

// ソート基準の時刻が未設定のMiは、_createとし作成日時を表示時刻にすること
// (以前はUpdateTimeが入っており、作成日時ではない時刻が作成として描画されていた)
func TestOverrideKyous_FallbackUsesCreateTime(t *testing.T) {
	createTime := time.Date(2026, 8, 1, 9, 0, 0, 0, time.Local)
	updateTime := time.Date(2026, 8, 5, 21, 0, 0, 0, time.Local)

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			ForMi:      true,
			MiSortType: find.EstimateStartTime,
		},
		MatchMisAtFilterMi: map[string]reps.Mi{
			"mi-1": {ID: "mi-1", CreateTime: createTime, UpdateTime: updateTime, EstimateStartTime: nil},
		},
		MiReKyouIDs: map[string]struct{}{},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"mi-1": {{ID: "mi-1", DataType: "mi", RelatedTime: updateTime, UpdateTime: updateTime}},
		},
	}

	f := &FindFilter{}
	if _, err := f.overrideKyous(context.Background(), findCtx); err != nil {
		t.Fatalf("overrideKyous failed: %v", err)
	}

	kyou := findCtx.MatchKyousCurrent["mi-1"][0]
	if kyou.DataType != "mi_create" {
		t.Errorf("DataType = %q, want mi_create", kyou.DataType)
	}
	if !kyou.RelatedTime.Equal(createTime) {
		t.Errorf("フォールバックの表示時刻は作成日時のはず: got %v, want %v", kyou.RelatedTime, createTime)
	}
}

// miソートのCreateTime同着はIDで決定化されること
func TestSortResultKyous_MiCreateTimeTieBreaksByID(t *testing.T) {
	sameTime := time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local)

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			ForMi:      true,
			MiSortType: find.CreateTime,
		},
		MatchMisAtFilterMi: map[string]reps.Mi{
			"mi-c": {ID: "mi-c", CreateTime: sameTime},
			"mi-a": {ID: "mi-a", CreateTime: sameTime},
			"mi-b": {ID: "mi-b", CreateTime: sameTime},
		},
		ResultKyous: []reps.Kyou{
			{ID: "mi-c", DataType: "mi_create", RelatedTime: sameTime},
			{ID: "mi-a", DataType: "mi_create", RelatedTime: sameTime},
			{ID: "mi-b", DataType: "mi_create", RelatedTime: sameTime},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortResultKyous(context.Background(), findCtx); err != nil {
		t.Fatalf("sortResultKyous failed: %v", err)
	}

	got := []string{}
	for _, kyou := range findCtx.ResultKyous {
		got = append(got, kyou.ID)
	}
	want := []string{"mi-a", "mi-b", "mi-c"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("同着はID昇順で決定化されるはず: got %v, want %v", got, want)
		}
	}
}

// for_mi の期間・時間帯フィルタは mi_sort_type に対応する時刻に対して掛かる。
//
// overrideKyous は sortAndTrimKyousMap(期間判定)の**後**に RelatedTime を
// data_typeごとの時刻(期限・見積開始など)へ上書きするため、refilterOverriddenKyousForMi で
// 上書き後の時刻をもう一度判定しないと「期限で並べているのに作成日時で絞られ、
// 期間の外の時刻を持つ行が返る」（指摘 S1'）。両側（残る/消える）と、
// 期間フィルタ無しのときは何もしないこと（対照）を固定する。
func TestForMi_PeriodFilterAppliesToProjectedTime(t *testing.T) {
	ctx := context.Background()

	createTime := time.Date(2026, 8, 1, 9, 0, 0, 0, time.Local) // 朝に作成
	limitTime := time.Date(2026, 8, 3, 22, 0, 0, 0, time.Local) // 期限は夜

	newFindCtx := func(query *find.FindQuery) *FindKyouContext {
		return &FindKyouContext{
			ParsedFindQuery: query,
			MatchMisAtFilterMi: map[string]reps.Mi{
				"mi-1": {ID: "mi-1", CreateTime: createTime, LimitTime: &limitTime},
			},
			MiReKyouIDs: map[string]struct{}{},
			MatchKyousCurrent: map[string][]reps.Kyou{
				// sortAndTrim を通過した時点の行（まだ作成日時を持っている）
				"mi-1": {{ID: "mi-1", DataType: "mi", RelatedTime: createTime, UpdateTime: createTime}},
			},
		}
	}
	runOverrideAndRefilter := func(t *testing.T, findCtx *FindKyouContext) {
		t.Helper()
		f := &FindFilter{}
		if _, err := f.overrideKyous(ctx, findCtx); err != nil {
			t.Fatalf("overrideKyous failed: %v", err)
		}
		if _, err := f.refilterOverriddenKyousForMi(ctx, findCtx); err != nil {
			t.Fatalf("refilterOverriddenKyousForMi failed: %v", err)
		}
	}

	t.Run("期限の時刻(22時)が21-23時の範囲内なら残る", func(t *testing.T) {
		start := int64(21 * 3600)
		end := int64(23 * 3600)
		findCtx := newFindCtx(&find.FindQuery{
			ForMi: true, MiSortType: find.LimitTime,
			PeriodOfTimeStartTimeSecond: &start, PeriodOfTimeEndTimeSecond: &end,
		})
		runOverrideAndRefilter(t, findCtx)
		if _, exist := findCtx.MatchKyousCurrent["mi-1"]; !exist {
			t.Error("期限(22:00)が21-23時の範囲内なのに消えた")
		}
	})

	t.Run("期限の時刻(22時)が8-10時の範囲外なら消える", func(t *testing.T) {
		start := int64(8 * 3600)
		end := int64(10 * 3600)
		findCtx := newFindCtx(&find.FindQuery{
			ForMi: true, MiSortType: find.LimitTime,
			PeriodOfTimeStartTimeSecond: &start, PeriodOfTimeEndTimeSecond: &end,
		})
		runOverrideAndRefilter(t, findCtx)
		if _, exist := findCtx.MatchKyousCurrent["mi-1"]; exist {
			// 旧実装では作成日時(09:00)で判定され、8-10時に「入っている」と誤判定していた
			t.Error("期限(22:00)が8-10時の範囲外なのに残った（作成日時で判定している）")
		}
	})

	t.Run("カレンダーの期間も期限の時刻で判定する", func(t *testing.T) {
		windowStart := time.Date(2026, 8, 3, 0, 0, 0, 0, time.Local)
		windowEnd := time.Date(2026, 8, 3, 23, 59, 59, 0, time.Local)
		findCtx := newFindCtx(&find.FindQuery{
			ForMi: true, MiSortType: find.LimitTime,
			CalendarStartTime: &windowStart, CalendarEndTime: &windowEnd,
		})
		runOverrideAndRefilter(t, findCtx)
		if _, exist := findCtx.MatchKyousCurrent["mi-1"]; !exist {
			t.Error("期限(8/3)がカレンダーの期間(8/3)の内側なのに消えた")
		}

		// 期間を作成日(8/1)にすると、期限(8/3)は外なので消える
		windowStart2 := time.Date(2026, 8, 1, 0, 0, 0, 0, time.Local)
		windowEnd2 := time.Date(2026, 8, 1, 23, 59, 59, 0, time.Local)
		findCtx2 := newFindCtx(&find.FindQuery{
			ForMi: true, MiSortType: find.LimitTime,
			CalendarStartTime: &windowStart2, CalendarEndTime: &windowEnd2,
		})
		runOverrideAndRefilter(t, findCtx2)
		if _, exist := findCtx2.MatchKyousCurrent["mi-1"]; exist {
			t.Error("期限(8/3)がカレンダーの期間(8/1)の外側なのに残った")
		}
	})

	t.Run("期間フィルタ無しなら何も消えない(対照)", func(t *testing.T) {
		findCtx := newFindCtx(&find.FindQuery{ForMi: true, MiSortType: find.LimitTime})
		runOverrideAndRefilter(t, findCtx)
		if _, exist := findCtx.MatchKyousCurrent["mi-1"]; !exist {
			t.Error("期間フィルタ無しなのに消えた")
		}
	})

	t.Run("空スライスのバケツはキーごと消える(kyous[0] panic 防止)", func(t *testing.T) {
		start := int64(21 * 3600)
		end := int64(23 * 3600)
		findCtx := newFindCtx(&find.FindQuery{
			ForMi: true, MiSortType: find.LimitTime,
			PeriodOfTimeStartTimeSecond: &start, PeriodOfTimeEndTimeSecond: &end,
		})
		findCtx.MatchKyousCurrent["empty-bucket"] = []reps.Kyou{}
		runOverrideAndRefilter(t, findCtx)
		if _, exist := findCtx.MatchKyousCurrent["empty-bucket"]; exist {
			t.Error("空スライスのバケツが残っている（あとの kyous[0] 参照で panic する）")
		}
	})
}

// 非Mi列(ForMi=false・PlayingTime=nil)では、Mi/MiReKyou はdata_typeごとの行から代表の1行にまとめられる
// (replaceLatestKyouInfos が「1件が1行でしか出ない型」と同じく newestKyouEntry で選ぶ)。
// 代表は compareKyouEntryPriority の順: `_start` が先 → DataType の辞書順 → RelatedTime の降順。
// クライアントの「1件だけ差し込む処理」(kyou-local-insert.ts の pick_mi_row_for_non_mi_column)が同じ規則を実装していて、
// 条件に合う行をすべて差し込んでいたころは、未完了のタスクが記録ビューで2行に見え、再検索すると1行に戻っていた。
// 規則を変えるときはクライアントも直すこと(ADR-0424 の 2026-12-14 追記)。
func TestReplaceLatestKyouInfos_NonMiColumnCollapsesMiToRepresentative(t *testing.T) {
	const targetID = "mi-1"
	updateTime := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	startTime := time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC)
	limitTime := time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC)
	row := func(dataType string, relatedTime time.Time) reps.Kyou {
		return reps.Kyou{ID: targetID, DataType: dataType, RepName: "Mi", UpdateTime: updateTime, RelatedTime: relatedTime}
	}

	cases := []struct {
		name string
		rows []reps.Kyou
		want string
	}{
		{"未完了で期限ありなら辞書順で先の mi_check", []reps.Kyou{row("mi_limit", limitTime), row("mi_create", updateTime), row("mi_check", updateTime)}, "mi_check"},
		{"開始予定があれば mi_start", []reps.Kyou{row("mi_create", updateTime), row("mi_check", updateTime), row("mi_start", startTime)}, "mi_start"},
		{"カレンダーで期限の行だけが残ればそれ", []reps.Kyou{row("mi_limit", limitTime)}, "mi_limit"},
		{"MiReKyou も同じ規則", []reps.Kyou{row("mirekyou_create", updateTime), row("mirekyou_check", updateTime)}, "mirekyou_check"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repositories := &reps.GkillRepositories{}
			repositories.SetLatestDataRepositoryAddresses(nil)
			findCtx := &FindKyouContext{
				ParsedFindQuery:   &find.FindQuery{},
				Repositories:      repositories,
				MatchKyousCurrent: map[string][]reps.Kyou{targetID: tc.rows},
			}
			f := &FindFilter{}
			if _, err := f.replaceLatestKyouInfos(context.Background(), findCtx); err != nil {
				t.Fatalf("replaceLatestKyouInfos error: %v", err)
			}
			kept := findCtx.MatchKyousCurrent[targetID]
			if len(kept) != 1 {
				t.Fatalf("非Mi列の Mi は代表の1行にまとめられるべき, got %d: %#v", len(kept), kept)
			}
			if kept[0].DataType != tc.want {
				t.Errorf("代表の行 = %q, want %q", kept[0].DataType, tc.want)
			}
		})
	}
}
