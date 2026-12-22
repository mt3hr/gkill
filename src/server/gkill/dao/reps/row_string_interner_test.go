package reps

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// 同じ中身の文字列は、先に覚えたほうが返る（中身のバイト列を共有する）
func TestRowStringInterner_ReturnsFirstStringForSameValue(t *testing.T) {
	in := newRowStringInterner()
	first := strings.Clone("gkill")
	second := strings.Clone("gkill")
	if unsafe.StringData(first) == unsafe.StringData(second) {
		t.Fatal("前提: Clone した2つの文字列は別のバイト列のはず")
	}
	if got := in.intern(first); unsafe.StringData(got) != unsafe.StringData(first) {
		t.Error("初めての値は渡したものがそのまま返るはず")
	}
	if got := in.intern(second); got != "gkill" || unsafe.StringData(got) != unsafe.StringData(first) {
		t.Error("2回目以降は、先に覚えた文字列が返るはず")
	}
}

// 上限を超えた値は覚えないが、値はそのまま返す（結果は変わらない）
func TestRowStringInterner_StopsRememberingAtLimit(t *testing.T) {
	in := newRowStringInterner()
	for i := range rowStringInternerMaxEntries + 10 {
		v := fmt.Sprintf("value-%d", i)
		if got := in.intern(v); got != v {
			t.Fatalf("intern(%q) = %q", v, got)
		}
	}
	if len(in.values) != rowStringInternerMaxEntries {
		t.Errorf("覚えた値の数 = %d、上限 %d", len(in.values), rowStringInternerMaxEntries)
	}
}

// 実際の検索で、作成・更新の欄と rep 名が行をまたいで1つの文字列にまとまり、値は変わらない
func TestCachedKmemoFindKyous_SharesAuditFieldStrings(t *testing.T) {
	const rowCount = 50
	repo := newBenchCachedKmemoRepo(t, rowCount)
	kyousByID, err := repo.FindKyous(context.Background(), &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		t.Fatalf("FindKyous: %v", err)
	}
	var all []Kyou
	for _, kyous := range kyousByID {
		all = append(all, kyous...)
	}
	if len(all) != rowCount {
		t.Fatalf("件数 = %d", len(all))
	}
	want := makeKmemo("x", "x")
	first := all[0]
	for _, kyou := range all {
		if kyou.CreateApp != want.CreateApp || kyou.UpdateUser != want.UpdateUser || kyou.RepName != "bench_rep" {
			t.Fatalf("値が変わった: %+v", kyou)
		}
		for _, pair := range [][2]string{
			{kyou.CreateApp, first.CreateApp}, {kyou.CreateDevice, first.CreateDevice}, {kyou.CreateUser, first.CreateUser},
			{kyou.UpdateApp, first.UpdateApp}, {kyou.UpdateDevice, first.UpdateDevice}, {kyou.UpdateUser, first.UpdateUser},
			{kyou.RepName, first.RepName},
		} {
			if unsafe.StringData(pair[0]) != unsafe.StringData(pair[1]) {
				t.Fatalf("同じ値の文字列が行ごとに別に残っている: %q", pair[0])
			}
		}
	}
	runtime.KeepAlive(all)
}

// 件数の多い検索の行ループには必ず入れ、1件だけ引く Get 系・履歴には入れない。
// 入れ忘れても結果は変わらずテストも失敗しないので、ソースで確かめる。
func TestCachedRepsInternAuditFieldsInBulkScans(t *testing.T) {
	bulkExtra := map[string]bool{"GetReKyousAllLatest": true, "GetAllTags": true, "GetTagsByTagName": true, "GetNotificationsBetweenNotificationTime": true, "findLatestTimeIsOverlapping": true}
	funcPattern := regexp.MustCompile(`(?m)^func \(\w+ \*\w+\) (\w+)\(`)
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, entry := range files {
		if !strings.HasSuffix(entry.Name(), "_cached_sqlite3_impl.go") {
			continue
		}
		src, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(src), "\r\n", "\n")
		locs := funcPattern.FindAllStringSubmatchIndex(text, -1)
		for i, loc := range locs {
			end := len(text)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			body := text[loc[0]:end]
			name := text[loc[2]:loc[3]]
			if !strings.Contains(body, "rows.Scan(") || !strings.Contains(body, ".CreateApp,") {
				continue
			}
			bulk := strings.HasPrefix(name, "Find") || bulkExtra[name]
			has := strings.Contains(body, "interner.internAuditFields(")
			if bulk && !has {
				t.Errorf("%s の %s: 件数の多い検索なのに internAuditFields を呼んでいない", entry.Name(), name)
			}
			if !bulk && has {
				t.Errorf("%s の %s: 1件だけ引く関数で internAuditFields を呼んでいる（map を作るぶん損）", entry.Name(), name)
			}
			if bulk {
				checked++
			}
		}
	}
	// 2026-12-21 時点で 26 関数（コード由来）。大きく減っていたら関数の見分け方が壊れている
	if checked < 20 {
		t.Errorf("調べた関数が少なすぎる: %d", checked)
	}
}
