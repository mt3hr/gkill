package semantic_search

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// 言葉の表とベクトルがそろっていること。表だけを直して、ベクトルを作り直し忘れると失敗する。
func TestClusterVocabularyMatchesVectors(t *testing.T) {
	words, err := readVocabularyWords()
	if err != nil {
		t.Fatal(err)
	}
	seen, breadths := map[string]bool{}, map[int]int{}
	for _, word := range words {
		if seen[word.word] {
			t.Errorf("同じ言葉が2つある: %s", word.word)
		}
		seen[word.word] = true
		breadths[word.breadth]++
	}
	// 同じ階層の名前を重ならせないので、いちばん上の概念の数より十分に多いこと
	if breadths[wordWide] < 2*maxTopGroups {
		t.Errorf("広い言葉が足りない: %d 語", breadths[wordWide])
	}
	for _, sp := range spaces {
		vocabulary, version, err := readVocabulary(sp)
		if err != nil {
			t.Fatalf("%s: %v（言葉を直したら TestWriteClusterVocabulary でベクトルを作り直す）", sp, err)
		}
		if vocabularyFor(sp, version) == nil || vocabularyFor(sp, version+"x") != nil {
			t.Errorf("%s: モデルの版の違う表を使っている", sp)
		}
		if self := semantic.Dot(vocabulary.vector(0), vocabulary.vector(0)); self < 0.999 || self > 1.001 {
			t.Errorf("%s: 長さ = %v", sp, self)
		}
	}
}

// TestWriteClusterVocabulary は、words.tsv を直したときに、言葉のベクトルを作り直す。
//
//	GKILL_WRITE_CLUSTER_VOCABULARY=<install_tools semantic_image で入れたモデルのある tools フォルダー> go test ./gkill/api/semantic_search/ -run WriteClusterVocabulary -timeout 30m
func TestWriteClusterVocabulary(t *testing.T) {
	toolsDir := os.Getenv("GKILL_WRITE_CLUSTER_VOCABULARY")
	if toolsDir == "" {
		t.Skip("GKILL_WRITE_CLUSTER_VOCABULARY が無い")
	}
	before := gkill_options.ToolsDir
	gkill_options.ToolsDir = toolsDir
	defer func() { gkill_options.ToolsDir = before }()
	words, err := readVocabularyWords()
	if err != nil {
		t.Fatal(err)
	}
	write := func(sp space, version string, workers int, embed func(ctx context.Context, word string) ([]float32, error)) {
		vectors, jobs, wg := make([][]float32, len(words)), make(chan int), sync.WaitGroup{}
		for range workers {
			wg.Go(func() {
				for i := range jobs {
					vector, err := embed(t.Context(), words[i].word)
					if err != nil {
						t.Error(err)
						continue
					}
					vectors[i] = vector
				}
			})
		}
		for i := range words {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		if t.Failed() {
			return
		}
		if err := os.WriteFile(filepath.Join(vocabularyDir, vocabularyFileOf[sp]), encodeVocabulary(version, words, vectors), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if installed, ok := external_tools.LookupSemanticModel(); !ok {
		t.Fatal("文のモデルが無い")
	} else {
		model, err := semantic.Load(installed.Dir)
		if err != nil {
			t.Fatal(err)
		}
		defer model.Close()
		write(spaceText, installed.Version, max(1, runtime.NumCPU()/2), func(ctx context.Context, word string) ([]float32, error) {
			// 書き方を変えた3つの平均にする（1つだけだと、言葉の長さや書き方の癖が混ざる）
			document, err := model.EmbedDocument(ctx, word)
			if err != nil {
				return nil, err
			}
			about, err := model.EmbedDocument(ctx, word+"について")
			if err != nil {
				return nil, err
			}
			query, err := model.EmbedQuery(ctx, word)
			if err != nil {
				return nil, err
			}
			for d := range document {
				document[d] += about[d] + query[d]
			}
			normalize(document)
			return document, nil
		})
	}
	installed, ok := external_tools.LookupSemanticImageModel()
	if !ok {
		t.Fatal("画像のモデルが無い")
	}
	engine, err := semantic_engine.Start(t.Context(), installed.EngineConfig(max(1, runtime.NumCPU()/2), false))
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	write(spaceImage, installed.Version, 1, engine.EmbedQuery)
}
