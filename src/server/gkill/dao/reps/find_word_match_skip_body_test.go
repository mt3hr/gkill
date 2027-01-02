package reps

// 語と除外語の判定で、答えが先に決まるときはファイルの本文（.md / .txt）を読まないこと
// （idfKyouMatchesWords）と、それで検索結果が1件も変わらないことの確認。
//
// 結果の比較は「語の欄を使っていれば必ず本文まで読む」以前の判定をテストの中に残し
// （referenceIDFWordMatch）、IDF の検索4つ（元の rep とキャッシュ rep の FindKyous・FindIDFKyou）を
// すべて通して比べる。4つは判定の手前の処理（ファイルの場所の決め方・場所が空の行の扱い）が違うので、
// 判定の関数だけを比べても足りない。
//
// 読んだファイルはパッケージ変数のフック onIDFFileBodyRead で数える。
// パッケージ変数を書き換えるので t.Parallel() は使わない。

import (
	"context"
	sqllib "database/sql"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gorilla_mux "github.com/gorilla/mux"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
)

// idfWordMatchTestFile は比較に使うファイル1つ。
type idfWordMatchTestFile struct {
	id         string
	targetFile string // rep 内の相対パス
	body       string
	notPlaced  bool // ファイルを置かない（開けない）
	asFolder   bool // 同じ名前のフォルダを置く（開けても読めない）
}

// idfWordMatchTestFiles は、名前だけに一致・本文だけに一致・名前と本文の境目をまたぐ一致・ID だけに一致・
// 読めないファイル・本文を読まない拡張子がそろうように並べたテストの値。
func idfWordMatchTestFiles() []idfWordMatchTestFile {
	return []idfWordMatchTestFile{
		{id: "abcdef12-note", targetFile: "memo_alpha.md", body: "Hello Betaword"},
		{id: "bbbbbbb2-note", targetFile: "Notes/Gamma.TXT", body: "Alpha In Body"},
		{id: "ccccccc3-photo", targetFile: "photo_alpha.png", body: "betaword"},
		{id: "ddddddd4-note", targetFile: "joint.md", body: "boundary text"},
		{id: "ABCDEF1-upper", targetFile: "plain.txt", body: "nothing here"},
		{id: "eeeeeee5-missing", targetFile: "missing_alpha.txt", notPlaced: true},
		{id: "fffffff6-folder", targetFile: "folder.md", asFolder: true},
		{id: "0000000-empty", targetFile: "empty.txt", body: ""},
		{id: "1111111-diary", targetFile: "日記/そら.md", body: "川沿いを歩いた betaword"},
	}
}

// idfWordMatchTestWordLists は語・除外語のどちらにも使う一覧。
// 空文字の語は検索の入口（WithNormalizedWords）で取り除かれるが、rep を直接呼ぶと届くので入れてある。
func idfWordMatchTestWordLists() [][]string {
	return [][]string{
		nil,
		{},
		{""},
		{"Alpha"},    // 名前に含むファイルと、本文に含むファイルがある
		{"betaword"}, // 本文だけ
		{"mdbound"},  // joint.md と本文 boundary の境目をまたぐ
		{"ら.md川沿"},   // 同じく日本語で境目をまたぐ
		{"abcdef1"},  // ID の前方一致を見る7文字
		{"abcdef"},   // ID を見ない6文字
		{"zzzz"},     // どこにも無い
		{"Alpha", "betaword"},
		{"Alpha", "zzzz"},
		{"abcdef1", "betaword"},
	}
}

// idfWordMatchTestQueries は、語・除外語・AND/OR・ID を見るかの全組み合わせ。
func idfWordMatchTestQueries() []*find.FindQuery {
	queries := []*find.FindQuery{}
	for _, words := range idfWordMatchTestWordLists() {
		for _, notWords := range idfWordMatchTestWordLists() {
			for _, wordsAnd := range []bool{true, false} {
				for _, wordsSkipIDMatch := range []bool{false, true} {
					queries = append(queries, &find.FindQuery{
						Words:            words,
						NotWords:         notWords,
						WordsAnd:         wordsAnd,
						WordsSkipIDMatch: wordsSkipIDMatch,
						OnlyLatestData:   true,
					})
				}
			}
		}
	}
	return queries
}

// referenceIDFWordMatch は、語の欄を使っていれば（空の一覧でも）必ず本文まで読む、以前の判定。
//
// findWordTextOfIDFKyou などの本体のヘルパは呼ばない。呼ぶと、ヘルパを間違えたときに期待値も一緒に変わる。
func referenceIDFWordMatch(query *find.FindQuery, targetFile string, absolutePath string, id string) bool {
	if query.Words == nil && query.NotWords == nil {
		return true
	}
	text := strings.ToLower(targetFile)
	extension := strings.ToLower(filepath.Ext(targetFile))
	if absolutePath != "" && (extension == ".md" || extension == ".txt") {
		if body, err := os.ReadFile(absolutePath); err == nil {
			text += strings.ToLower(string(body))
		}
	}
	loweredID := strings.ToLower(id)
	if query.WordsSkipIDMatch {
		loweredID = ""
	}
	return find_word.MatchLoweredWords(text, loweredID, find_word.LowerWords(query.Words), find_word.LowerWords(query.NotWords), query.WordsAnd)
}

// idfWordSearchRow は検索結果の1行。value は FindKyous なら Kyou、FindIDFKyou なら IDFKyou。
type idfWordSearchRow struct {
	id    string
	value any
}

// idfWordSearch は IDF の検索4つのうちの1つ。
type idfWordSearch struct {
	name   string
	search func(query *find.FindQuery) ([]idfWordSearchRow, error)
}

// idfWordSearchesOf は、rep の検索2つ（FindKyous・FindIDFKyou）を同じ形で呼べるようにする。
func idfWordSearchesOf(name string, rep IDFKyouRepository) []idfWordSearch {
	return []idfWordSearch{
		{name: name + "のFindKyous", search: func(query *find.FindQuery) ([]idfWordSearchRow, error) {
			kyous, err := rep.FindKyous(context.Background(), query)
			if err != nil {
				return nil, err
			}
			rows := []idfWordSearchRow{}
			for _, id := range slices.Sorted(maps.Keys(kyous)) {
				for _, kyou := range kyous[id] {
					rows = append(rows, idfWordSearchRow{id: id, value: kyou})
				}
			}
			return rows, nil
		}},
		{name: name + "のFindIDFKyou", search: func(query *find.FindQuery) ([]idfWordSearchRow, error) {
			idfKyous, err := rep.FindIDFKyou(context.Background(), query)
			if err != nil {
				return nil, err
			}
			rows := []idfWordSearchRow{}
			for _, idfKyou := range idfKyous {
				rows = append(rows, idfWordSearchRow{id: idfKyou.ID, value: idfKyou})
			}
			return rows, nil
		}},
	}
}

// newIDFWordSearchTestReps は、files を置いた元の rep と、それを包むキャッシュ rep（構築済み）を作る。
func newIDFWordSearchTestReps(t *testing.T, files []idfWordMatchTestFile) (contentDir string, leafRep IDFKyouRepository, cachedRep IDFKyouRepository) {
	t.Helper()
	ctx := context.Background()

	contentDir = t.TempDir()
	leafRep = newIDFRepForCacheTest(t, contentDir)
	for index, file := range files {
		absolutePath := filepath.Join(contentDir, file.targetFile)
		switch {
		case file.notPlaced:
		case file.asFolder:
			if err := os.MkdirAll(absolutePath, os.ModePerm); err != nil {
				t.Fatalf("make folder %s: %v", file.targetFile, err)
			}
		default:
			if err := os.MkdirAll(filepath.Dir(absolutePath), os.ModePerm); err != nil {
				t.Fatalf("make folder of %s: %v", file.targetFile, err)
			}
			if err := os.WriteFile(absolutePath, []byte(file.body), os.ModePerm); err != nil {
				t.Fatalf("write %s: %v", file.targetFile, err)
			}
		}
		idfKyou := makeIDFKyou(file.id, file.targetFile)
		// 同じ時刻の行どうしの並びが揺れないよう、1分ずつずらす
		idfKyou.RelatedTime = idfKyou.RelatedTime.Add(time.Duration(index) * time.Minute)
		if err := leafRep.AddIDFKyouInfo(ctx, idfKyou); err != nil {
			t.Fatalf("AddIDFKyouInfo(%s) failed: %v", file.targetFile, err)
		}
	}

	cacheDB, err := sqllib.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open cache db: %v", err)
	}
	t.Cleanup(func() { cacheDB.Close() })
	cachedRep, err = NewIDFCachedRep(ctx, IDFKyouRepositories{leafRep}, cacheDB, &sync.RWMutex{}, "IDF_WORD_SEARCH_TEST")
	if err != nil {
		t.Fatalf("NewIDFCachedRep failed: %v", err)
	}
	if err := cachedRep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	return contentDir, leafRep, cachedRep
}

// targetFilesOfRows は失敗したときの表示用に、行を相対パスの一覧にする。
func targetFilesOfRows(rows []idfWordSearchRow, files []idfWordMatchTestFile) []string {
	targetFiles := []string{}
	for _, row := range rows {
		for _, file := range files {
			if file.id == row.id {
				targetFiles = append(targetFiles, file.targetFile)
			}
		}
	}
	return targetFiles
}

// IDF の検索4つの結果が、必ず本文まで読む以前の判定と、語・除外語・AND/OR・ID を見るかの
// 全組み合わせで一致すること。行の中身（Kyou / IDFKyou の全項目）と並びも比べる。
func TestIDFWordSearchMatchesReferenceThatAlwaysReadsBody(t *testing.T) {
	files := idfWordMatchTestFiles()
	contentDir, leafRep, cachedRep := newIDFWordSearchTestReps(t, files)
	queries := idfWordMatchTestQueries()

	// 期待値（その検索条件で返るべき ID）は、ファイルが変わらないので先に1回だけ作る
	wantIDs := make([]map[string]bool, len(queries))
	matchedCount, unmatchedCount, decidedByBodyCount := 0, 0, 0
	for index, query := range queries {
		wantIDs[index] = map[string]bool{}
		for _, file := range files {
			matched := referenceIDFWordMatch(query, file.targetFile, filepath.Join(contentDir, file.targetFile), file.id)
			wantIDs[index][file.id] = matched
			if matched {
				matchedCount++
			} else {
				unmatchedCount++
			}
			if matched != referenceIDFWordMatch(query, file.targetFile, "", file.id) {
				decidedByBodyCount++
			}
		}
	}
	if matchedCount == 0 || unmatchedCount == 0 || decidedByBodyCount == 0 {
		t.Fatalf("テストの値が片寄っている: 一致 %d・不一致 %d・本文で答えが変わる組 %d", matchedCount, unmatchedCount, decidedByBodyCount)
	}

	for _, searchCase := range append(idfWordSearchesOf("元のrep", leafRep), idfWordSearchesOf("キャッシュrep", cachedRep)...) {
		t.Run(searchCase.name, func(t *testing.T) {
			allRows, err := searchCase.search(&find.FindQuery{OnlyLatestData: true})
			if err != nil {
				t.Fatalf("語の条件なしの検索が失敗した: %v", err)
			}
			if len(allRows) != len(files) {
				t.Fatalf("語の条件なしの検索が %d 件、want %d 件（テストの値）", len(allRows), len(files))
			}
			for index, query := range queries {
				want := []idfWordSearchRow{}
				for _, row := range allRows {
					if wantIDs[index][row.id] {
						want = append(want, row)
					}
				}
				got, err := searchCase.search(query)
				if err != nil {
					t.Fatalf("検索が失敗した（語 %q・除外語 %q）: %v", query.Words, query.NotWords, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("語 %#v・除外語 %#v・AND=%v・IDを見ない=%v: got %v, want %v",
						query.Words, query.NotWords, query.WordsAnd, query.WordsSkipIDMatch,
						targetFilesOfRows(got, files), targetFilesOfRows(want, files))
				}
			}
		})
	}
}

// countIDFFileBodyReads は、このテストの間だけ本文を読みに行ったファイルを数える。
// 返す関数は、直前に呼んだとき以降の回数（ファイル名ごと）を返して 0 に戻す。
func countIDFFileBodyReads(t *testing.T) func() map[string]int {
	t.Helper()
	mu := sync.Mutex{}
	counts := map[string]int{}
	previous := onIDFFileBodyRead
	onIDFFileBodyRead = func(path string) {
		mu.Lock()
		defer mu.Unlock()
		counts[filepath.Base(path)]++
	}
	t.Cleanup(func() { onIDFFileBodyRead = previous })
	return func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		taken := counts
		counts = map[string]int{}
		return taken
	}
}

// 本文を読まなくても答えが決まるファイルは開かないこと。開くファイルも1回の検索で1度だけ。
//
// とくに、語の欄が空の検索と、除外語だけの検索の本検索（find_filter.go が除外語を外して全体を取る。
// 語は空の一覧のまま）では、1つも開かない。
func TestIDFWordSearchReadsBodyOnlyWhenNeeded(t *testing.T) {
	files := idfWordMatchTestFiles()
	_, leafRep, cachedRep := newIDFWordSearchTestReps(t, files)
	takeReads := countIDFFileBodyReads(t)

	// 本文を持つファイル（idfWordMatchTestFiles の .md / .txt。開けないもの・読めないものも開きには行く）
	bodyFiles := []string{"memo_alpha.md", "Gamma.TXT", "joint.md", "plain.txt", "missing_alpha.txt", "folder.md", "empty.txt", "そら.md"}

	for _, testCase := range []struct {
		name       string
		query      find.FindQuery
		wantUnread []string // 本文を持つのに開かないファイル
	}{
		{name: "語の条件なし", query: find.FindQuery{}, wantUnread: bodyFiles},
		{name: "語も除外語も空の一覧", query: find.FindQuery{Words: []string{}, NotWords: []string{}}, wantUnread: bodyFiles},
		{name: "除外語だけの検索の本検索と同じ条件", query: find.FindQuery{Words: []string{}}, wantUnread: bodyFiles},
		{name: "除外語だけの検索の、除外語を語として探す検索と同じ条件", query: find.FindQuery{Words: []string{"Alpha"}, WordsSkipIDMatch: true},
			wantUnread: []string{"memo_alpha.md", "missing_alpha.txt"}},
		{name: "語が名前に含まれる", query: find.FindQuery{Words: []string{"Alpha"}, WordsAnd: true},
			wantUnread: []string{"memo_alpha.md", "missing_alpha.txt"}},
		{name: "ORなら1つの語が名前に含まれれば決まる", query: find.FindQuery{Words: []string{"zzzz", "Alpha"}},
			wantUnread: []string{"memo_alpha.md", "missing_alpha.txt"}},
		{name: "ANDは全部の語が名前に無いと決まらない", query: find.FindQuery{Words: []string{"zzzz", "Alpha"}, WordsAnd: true}},
		{name: "7文字の語がIDの先頭に一致", query: find.FindQuery{Words: []string{"abcdef1"}},
			wantUnread: []string{"memo_alpha.md", "plain.txt"}},
		{name: "IDを見ない検索ではIDで決めない", query: find.FindQuery{Words: []string{"abcdef1"}, WordsSkipIDMatch: true}},
		{name: "6文字の語はIDで決めない", query: find.FindQuery{Words: []string{"abcdef"}}},
		{name: "除外語が名前に含まれる", query: find.FindQuery{NotWords: []string{"zzzz", "Alpha"}},
			wantUnread: []string{"memo_alpha.md", "missing_alpha.txt"}},
		{name: "語が名前に含まれても除外語が本文にあるかは読まないと決まらない", query: find.FindQuery{Words: []string{"Alpha"}, NotWords: []string{"zzzz"}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			want := map[string]int{}
			for _, bodyFile := range bodyFiles {
				if !slices.Contains(testCase.wantUnread, bodyFile) {
					want[bodyFile] = 1
				}
			}
			query := testCase.query
			query.OnlyLatestData = true
			for _, searchCase := range append(idfWordSearchesOf("元のrep", leafRep), idfWordSearchesOf("キャッシュrep", cachedRep)...) {
				takeReads()
				if _, err := searchCase.search(&query); err != nil {
					t.Fatalf("%s が失敗した: %v", searchCase.name, err)
				}
				if got := takeReads(); !maps.Equal(got, want) {
					t.Errorf("%s が本文を読んだファイルと回数: got %v, want %v（テストの値）", searchCase.name, got, want)
				}
			}
		})
	}
}

// ファイルの場所が分からない（空の）ときは、.md / .txt でも名前と ID だけで判定すること。
// 検索の4つは空の場所をここまで渡さないので、判定の関数を直接呼んで比べる。
func TestIDFKyouMatchesWordsWithoutPathMatchesReference(t *testing.T) {
	takeReads := countIDFFileBodyReads(t)
	for _, query := range idfWordMatchTestQueries() {
		words := find_word.LowerWords(query.Words)
		notWords := find_word.LowerWords(query.NotWords)
		for _, file := range idfWordMatchTestFiles() {
			want := referenceIDFWordMatch(query, file.targetFile, "", file.id)
			got := idfKyouMatchesWords(context.Background(), query, file.targetFile, "", file.id, words, notWords)
			if got != want {
				t.Errorf("%s 語 %#v・除外語 %#v・AND=%v・IDを見ない=%v: got %v, want %v",
					file.targetFile, query.Words, query.NotWords, query.WordsAnd, query.WordsSkipIDMatch, got, want)
			}
		}
	}
	if reads := takeReads(); len(reads) != 0 {
		t.Errorf("場所が空なのに本文を読みに行った: %v", reads)
	}
}

// ファイルの場所が空の行（場所の分からない記録や、rep のフォルダの外を指す記録）は、本文なしとして名前だけで判定する。
// キャッシュ rep の FindKyous と FindIDFKyou で同じ結果になり、1行あるだけで全体がエラーになることも無い。
func TestIDFCachedWordSearchTreatsRowsWithoutPathAsNoBody(t *testing.T) {
	ctx := context.Background()
	_, _, cachedRep := newIDFWordSearchTestReps(t, []idfWordMatchTestFile{
		{id: "abcdef12-note", targetFile: "memo_alpha.md", body: "Hello Betaword"},
	})
	withoutPath := makeIDFKyou("ddddddd4-note", "other_alpha.md")
	withoutPath.ContentPath = ""
	if err := cachedRep.AddIDFKyouInfo(ctx, withoutPath); err != nil {
		t.Fatalf("AddIDFKyouInfo failed: %v", err)
	}

	both := []string{"abcdef12-note", "ddddddd4-note"}
	for name, test := range map[string]struct {
		query *find.FindQuery
		want  []string
	}{
		"語の条件なし":  {&find.FindQuery{OnlyLatestData: true}, both},
		"語が空":     {&find.FindQuery{OnlyLatestData: true, Words: []string{}, NotWords: []string{}}, both},
		"名前に一致":   {&find.FindQuery{OnlyLatestData: true, Words: []string{"alpha"}}, both},
		"本文だけに一致": {&find.FindQuery{OnlyLatestData: true, Words: []string{"betaword"}}, []string{"abcdef12-note"}},
	} {
		t.Run(name, func(t *testing.T) {
			kyous, err := cachedRep.FindKyous(ctx, test.query)
			if err != nil {
				t.Fatalf("FindKyous failed: %v", err)
			}
			if got := slices.Sorted(maps.Keys(kyous)); !slices.Equal(got, test.want) {
				t.Errorf("FindKyous = %v, want %v", got, test.want)
			}
			idfKyous, err := cachedRep.FindIDFKyou(ctx, test.query)
			if err != nil {
				t.Fatalf("FindIDFKyou failed: %v", err)
			}
			got := []string{}
			for _, idfKyou := range idfKyous {
				got = append(got, idfKyou.ID)
			}
			slices.Sort(got)
			if !slices.Equal(got, test.want) {
				t.Errorf("FindIDFKyou = %v, want %v", got, test.want)
			}
		})
	}
}

// 別の rep のファイルを指す記録では、FindKyous も FindIDFKyou も、指した先の rep のフォルダの本文を読むこと。
func TestIDFWordSearchReadsBodyFromFileRep(t *testing.T) {
	ctx := context.Background()
	rootDir := t.TempDir()
	repositories := &GkillRepositories{}
	newRep := func(repName string, body string) IDFKyouRepository {
		t.Helper()
		contentDir := filepath.Join(rootDir, repName)
		if err := os.MkdirAll(filepath.Join(contentDir, ".gkill"), os.ModePerm); err != nil {
			t.Fatalf("make folder: %v", err)
		}
		if err := os.WriteFile(filepath.Join(contentDir, "shared.md"), []byte(body), os.ModePerm); err != nil {
			t.Fatalf("write shared.md: %v", err)
		}
		ignorePatterns := []string{}
		rep, err := NewIDFDirRep(ctx, "", contentDir, filepath.Join(contentDir, ".gkill", "gkill_id.db"), true, gorilla_mux.NewRouter(), false, &ignorePatterns, repositories)
		if err != nil {
			t.Fatalf("NewIDFDirRep failed: %v", err)
		}
		t.Cleanup(func() { rep.Close(ctx) })
		return rep
	}
	ownRep := newRep("Box_TestPC_20240101", "own body")
	otherRep := newRep("Box_TestPC_20240201", "other body")
	repositories.IDFKyouReps = IDFKyouRepositories{ownRep, otherRep}

	idfKyou := makeIDFKyou("abcdef12-note", "shared.md")
	idfKyou.TargetRepName = "Box_TestPC_20240201"
	if err := ownRep.AddIDFKyouInfo(ctx, idfKyou); err != nil {
		t.Fatalf("AddIDFKyouInfo failed: %v", err)
	}

	for _, testCase := range []struct {
		word         string
		wantKyous    int
		wantIDFKyous int
		description  string
	}{
		{word: "other body", wantKyous: 1, wantIDFKyous: 1, description: "指した先の rep の本文に当たる"},
		{word: "own body", wantKyous: 0, wantIDFKyous: 0, description: "自分の rep にある同じ名前のファイルの本文には当たらない"},
	} {
		query := &find.FindQuery{OnlyLatestData: true, Words: []string{testCase.word}}
		kyous, err := ownRep.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("FindKyous failed: %v", err)
		}
		idfKyous, err := ownRep.FindIDFKyou(ctx, query)
		if err != nil {
			t.Fatalf("FindIDFKyou failed: %v", err)
		}
		if len(kyous) != testCase.wantKyous || len(idfKyous) != testCase.wantIDFKyous {
			t.Errorf("%s: 語 %q で FindKyous %d 件・FindIDFKyou %d 件、want %d 件・%d 件（テストの値）",
				testCase.description, testCase.word, len(kyous), len(idfKyous), testCase.wantKyous, testCase.wantIDFKyous)
		}
	}
}

// git の rep（作業フォルダを直接読む）の FindKyous・FindGitCommitLog が、語の欄を使っていれば
// 必ず判定する以前の実装と、語・除外語・AND/OR・ID を見るかの全組み合わせで一致すること。
// 語も除外語も空の一覧なら、語の条件なしと同じ結果になる。
func TestGitCommitLogLocalDirWordFilterMatchesReference(t *testing.T) {
	rep, firstHash, secondHash := newTempGitCommitLogRepo(t)
	ctx := context.Background()

	// newTempGitCommitLogRepo が作る2つのコミット（テストの値）
	messageOfHash := map[string]string{
		firstHash:  "commit first.txt",
		secondHash: "commit second.txt",
	}
	allKyous, err := rep.FindKyous(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	allCommitLogs, err := rep.FindGitCommitLog(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindGitCommitLog failed: %v", err)
	}
	if len(allKyous) != 2 || len(allCommitLogs) != 2 {
		t.Fatalf("語の条件なしの検索が %d 件・%d 件、want 2 件ずつ（テストの値）", len(allKyous), len(allCommitLogs))
	}

	// 以前の実装: Words か NotWords が nil でなければ、空の一覧でも判定する
	referenceMatch := func(query *find.FindQuery, hash string) bool {
		if query.Words == nil && query.NotWords == nil {
			return true
		}
		loweredID := hash
		if query.WordsSkipIDMatch {
			loweredID = ""
		}
		return find_word.MatchLoweredWords(strings.ToLower(messageOfHash[hash]), loweredID,
			find_word.LowerWords(query.Words), find_word.LowerWords(query.NotWords), query.WordsAnd)
	}

	wordLists := [][]string{
		nil,
		{},
		{"FIRST"},
		{firstHash[:7]},
		{"first", "second"},
	}
	for _, words := range wordLists {
		for _, notWords := range wordLists {
			for _, wordsAnd := range []bool{true, false} {
				for _, wordsSkipIDMatch := range []bool{false, true} {
					query := &find.FindQuery{Words: words, NotWords: notWords, WordsAnd: wordsAnd, WordsSkipIDMatch: wordsSkipIDMatch}

					wantKyous := map[string][]Kyou{}
					for hash, kyous := range allKyous {
						if referenceMatch(query, hash) {
							wantKyous[hash] = kyous
						}
					}
					gotKyous, err := rep.FindKyous(ctx, query)
					if err != nil {
						t.Fatalf("FindKyous failed: %v", err)
					}
					if !reflect.DeepEqual(gotKyous, wantKyous) {
						t.Errorf("FindKyous 語 %#v・除外語 %#v・AND=%v・IDを見ない=%v: got %v, want %v",
							words, notWords, wordsAnd, wordsSkipIDMatch, slices.Sorted(maps.Keys(gotKyous)), slices.Sorted(maps.Keys(wantKyous)))
					}

					wantCommitLogs := []GitCommitLog{}
					for _, commitLog := range allCommitLogs {
						if referenceMatch(query, commitLog.ID) {
							wantCommitLogs = append(wantCommitLogs, commitLog)
						}
					}
					gotCommitLogs, err := rep.FindGitCommitLog(ctx, query)
					if err != nil {
						t.Fatalf("FindGitCommitLog failed: %v", err)
					}
					// 0件のときに nil と空のスライスのどちらが返るかは比べない
					if !slices.EqualFunc(gotCommitLogs, wantCommitLogs, func(got GitCommitLog, want GitCommitLog) bool {
						return reflect.DeepEqual(got, want)
					}) {
						t.Errorf("FindGitCommitLog 語 %#v・除外語 %#v・AND=%v・IDを見ない=%v: got %d 件, want %d 件",
							words, notWords, wordsAnd, wordsSkipIDMatch, len(gotCommitLogs), len(wantCommitLogs))
					}
				}
			}
		}
	}
}
