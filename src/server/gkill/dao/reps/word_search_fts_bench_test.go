package reps

// ワード検索の索引（word_search_fts.go。ADR-0231）の効果を、合成データで測るベンチ。
//
//	go test -run '^$' -bench 'BenchmarkWordSearchFTS' -benchtime 20x ./gkill/dao/reps/
//
// 件数は環境変数 GKILL_WORD_SEARCH_FTS_BENCH_SIZES（カンマ区切り。デフォルト 10000）で変える。
// 1万・5万・10万・100万を測るなら GKILL_WORD_SEARCH_FTS_BENCH_SIZES=10000,50000,100000,1000000
// （100万件は準備に数分かかる）。
//
// 時間は、索引なしと索引ありを同じプロセスで1回ずつ交互に流し、合計の比（fts/plain）で見る（ADR-0801 の追記）。
// 準備で測る値: 索引を作り終えるまでの時間（build-ms）と索引の大きさ（index-MB）。

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// wordSearchFTSBenchShapes は本文の形。短文（1行メモ）と長文（数百文字の日記）。
var wordSearchFTSBenchShapes = []struct {
	name  string
	words int
}{
	{"short", 6},
	{"long", 80},
}

// wordSearchFTSBenchWords は検索する語の種類（どれも合成データの語。実データではない）。
var wordSearchFTSBenchWords = []struct {
	name string
	word string
}{
	{"rare", "稀な合言葉"},    // 1万件に1件だけある
	{"frequent", "いつもの"}, // 2割の行にある
	{"nohit", "存在しない語"},  // どの行にもない
	// 7文字以上の語（ID の前方一致も見る長さ。ID に無い文字を含むので索引で絞れる）
	{"long-rare", "稀な合言葉と長い目印"},
	{"long-nohit", "どこにも存在しない長い語"},
}

func wordSearchFTSBenchSizes() []int {
	value := os.Getenv("GKILL_WORD_SEARCH_FTS_BENCH_SIZES")
	if value == "" {
		return []int{10_000}
	}
	sizes := []int{}
	for _, part := range strings.Split(value, ",") {
		size, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil && size > 0 {
			sizes = append(sizes, size)
		}
	}
	return sizes
}

// wordSearchFTSBenchVocabulary は、かなと英字を組み合わせた合成の語彙（2000語）。
func wordSearchFTSBenchVocabulary() []string {
	kana := []rune("あいうえおかきくけこさしすせそたちつてとなにぬねのはひふへほまみむめもやゆよらりるれろわをんがぎぐげござじずぜぞだでどばびぶべぼぱぴぷぺぽ")
	random := rand.New(rand.NewPCG(1, 2))
	vocabulary := make([]string, 0, 2000)
	for i := range 2000 {
		if i%10 == 0 {
			vocabulary = append(vocabulary, fmt.Sprintf("word%d", i))
			continue
		}
		length := 2 + random.IntN(3)
		word := make([]rune, length)
		for j := range word {
			word[j] = kana[random.IntN(len(kana))]
		}
		vocabulary = append(vocabulary, string(word))
	}
	return vocabulary
}

func seedWordSearchFTSBench(b *testing.B, rep KmemoRepository, count int, words int) {
	b.Helper()
	ctx := context.Background()
	vocabulary := wordSearchFTSBenchVocabulary()
	random := rand.New(rand.NewPCG(3, 4))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	var builder strings.Builder
	for i := range count {
		builder.Reset()
		for j := range words {
			if j > 0 {
				builder.WriteByte(' ')
			}
			builder.WriteString(vocabulary[random.IntN(len(vocabulary))])
		}
		if i%5 == 0 {
			builder.WriteString(" いつもの")
		}
		if i%10_000 == 1234 {
			builder.WriteString(" 稀な合言葉と長い目印")
		}
		kmemo := makeKmemo(fmt.Sprintf("bench-%08d", i), builder.String())
		kmemo.RepName = "bench_rep"
		kmemo.RelatedTime = base.Add(time.Duration(i) * time.Minute)
		kmemo.CreateTime, kmemo.UpdateTime = kmemo.RelatedTime, kmemo.RelatedTime
		if err := rep.AddKmemoInfo(ctx, kmemo); err != nil {
			b.Fatalf("seed: %v", err)
		}
	}
}

func wordSearchFTSIndexBytes(b *testing.B, db *sql.DB) int64 {
	b.Helper()
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		b.Fatalf("checkpoint: %v", err)
	}
	var pageCount, pageSize int64
	if err := db.QueryRow(`PRAGMA page_count`).Scan(&pageCount); err != nil {
		b.Fatalf("page_count: %v", err)
	}
	if err := db.QueryRow(`PRAGMA page_size`).Scan(&pageSize); err != nil {
		b.Fatalf("page_size: %v", err)
	}
	return pageCount * pageSize
}

func BenchmarkWordSearchFTS(b *testing.B) {
	for _, size := range wordSearchFTSBenchSizes() {
		for _, shape := range wordSearchFTSBenchShapes {
			b.Run(fmt.Sprintf("%d/%s", size, shape.name), func(b *testing.B) {
				rep := newWordSearchFTSCachedRep(b, newBenchBaseKmemoRepo(b), NewKmemoRepositoryCachedSQLite3Impl, "KMEMO_CACHE").(KmemoRepository)
				seedWordSearchFTSBench(b, rep, size, shape.words)
				for _, mode := range []string{"memory", "disk"} {
					var db *sql.DB
					if mode == "memory" {
						db = openTestWordSearchFTSMemoryDB(b, "KMEMO")
					} else {
						db = openTestWordSearchFTSFileDB(b, "KMEMO")
					}
					started := time.Now()
					fts := attachTestWordSearchFTS(b, rep, db, "KMEMO")
					fts.queryTimeout = wordSearchFTSQueryTimeout // 本番と同じ待ち時間で測る
					buildTime := time.Since(started)
					indexBytes := wordSearchFTSIndexBytes(b, db)
					for _, word := range wordSearchFTSBenchWords {
						b.Run(mode+"/"+word.name, func(b *testing.B) {
							query := makeDefaultFindQuery()
							query.Words = []string{word.word}
							query.WordsAnd = true
							ctx := context.Background()
							var plainTotal, ftsTotal time.Duration
							matched := -1
							for b.Loop() {
								for _, useFTS := range []bool{false, true} {
									if useFTS {
										rep.(wordSearchFTSTarget).setWordSearchFTS(fts)
									} else {
										rep.(wordSearchFTSTarget).setWordSearchFTS(nil)
									}
									started := time.Now()
									result, err := rep.FindKyous(ctx, query)
									elapsed := time.Since(started)
									if err != nil {
										b.Fatalf("FindKyous: %v", err)
									}
									if matched >= 0 && len(result) != matched {
										b.Fatalf("索引の有無で件数が違う: %d / %d", len(result), matched)
									}
									matched = len(result)
									if useFTS {
										ftsTotal += elapsed
									} else {
										plainTotal += elapsed
									}
								}
							}
							b.ReportMetric(float64(plainTotal.Microseconds())/1000/float64(b.N), "plain-ms")
							b.ReportMetric(float64(ftsTotal.Microseconds())/1000/float64(b.N), "fts-ms")
							b.ReportMetric(float64(ftsTotal)/float64(plainTotal), "fts/plain")
							b.ReportMetric(float64(matched), "rows")
							b.ReportMetric(float64(buildTime.Milliseconds()), "build-ms")
							b.ReportMetric(float64(indexBytes)/1e6, "index-MB")
						})
					}
					rep.(wordSearchFTSTarget).setWordSearchFTS(nil)
					fts.close()
				}
			})
		}
	}
}

// newBenchBaseKmemoRepo は空の下層 rep（ベンチはキャッシュ表へ直接書く）。
func newBenchBaseKmemoRepo(b *testing.B) KmemoRepository {
	b.Helper()
	ctx := context.Background()
	repo, err := NewKmemoRepositorySQLite3Impl(ctx, b.TempDir()+"/kmemo.db", true)
	if err != nil {
		b.Fatalf("base: %v", err)
	}
	b.Cleanup(func() { repo.Close(ctx) })
	return repo
}
