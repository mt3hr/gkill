package semantic_search

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// 件数が増えたときの時間とメモリを測る。実データは使わず、話題の向きに散らばる合成ベクトルで測る。
//
//	go test ./gkill/api/semantic_search -run '^$' -bench Scale -benchmem -benchtime 5x

const benchDim = 384 // 今の文のモデルと同じ

var benchSizes = []int{1_000, 10_000, 100_000}

// benchStore は、100個の話題に散らばる count 件のベクトルを入れたもの。
func benchStore(b *testing.B, count int) *vectorStore {
	b.Helper()
	random := rand.New(rand.NewPCG(1, 2))
	topics := make([][]float32, 100)
	gaussian := func(scale float32) []float32 {
		vector := make([]float32, benchDim)
		for d := range vector {
			vector[d] = float32(random.NormFloat64()) * scale
		}
		return vector
	}
	common := gaussian(1.5)
	for i := range topics {
		topics[i] = gaussian(1)
	}
	store, err := openVectorStore(filepath.Join(b.TempDir(), "testuser", "vectors.bin"), "bench")
	if err != nil {
		b.Fatal(err)
	}
	vectors := make(map[textKey][]float32, count)
	for i := range count {
		vector := gaussian(0.8)
		for d := range vector {
			vector[d] += topics[i%len(topics)][d] + common[d]
		}
		normalize(vector)
		var key textKey
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		vectors[key] = vector
	}
	if err := store.add(vectors); err != nil {
		b.Fatal(err)
	}
	return store
}

func benchSizesOf(b *testing.B, run func(b *testing.B, store *vectorStore)) {
	for _, count := range benchSizes {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			store := benchStore(b, count)
			b.ResetTimer()
			run(b, store)
		})
	}
}

// BenchmarkScaleOpen は、ファイルを読む時間とメモリ（起動後の最初の検索と、10分使わなかった後の検索）。
func BenchmarkScaleOpen(b *testing.B) {
	benchSizesOf(b, func(b *testing.B, store *vectorStore) {
		info, err := os.Stat(store.path)
		if err != nil {
			b.Fatal(err)
		}
		for range b.N {
			opened, err := openVectorStore(store.path, "bench")
			if err != nil || opened.count() != store.count() {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(info.Size())/float64(store.count()), "file-B/item")
	})
}

// BenchmarkScaleScore は、1つの検索文と全部を比べて、近い順に並べて選ぶ時間。
func BenchmarkScaleScore(b *testing.B) {
	for _, diversity := range []float64{0, 0.5} {
		b.Run(fmt.Sprintf("diversity=%v", diversity), func(b *testing.B) {
			benchSizesOf(b, func(b *testing.B, store *vectorStore) {
				state := &userState{vectors: map[space]*vectorStore{spaceText: store}}
				query := store.vector(textKey{})
				for range b.N {
					hits := make([]hit, 0, store.count())
					for i := range int32(store.count()) {
						key := textKey(store.record(i)[:recordScaleOffset])
						similarity, _ := store.similarity(query, key)
						hits = append(hits, hit{id: string(key[:]), key: key, score: roundScore(similarity)})
					}
					result := &Result{
						Matches: map[string]Match{}, Options: Options{TopK: 50, Diversity: diversity},
						Targets: []TargetResult{{Target: TargetText, ModelVersion: "bench"}},
					}
					if err := state.selectMatches(map[Target][]hit{TargetText: hits}, map[string]candidate{}, result); err != nil || len(result.Matches) != 50 {
						b.Fatal(len(result.Matches), err)
					}
				}
			})
		})
	}
}

// BenchmarkScaleBuildClusters は、概念を分けて、全部を割り当てる時間。
func BenchmarkScaleBuildClusters(b *testing.B) {
	benchSizesOf(b, func(b *testing.B, store *vectorStore) {
		weights, indexes := make([]float32, store.count()), make([]int32, store.count())
		for i := range weights {
			weights[i], indexes[i] = 1, int32(i)
		}
		leafCount := 0
		for range b.N {
			sampled, sampledWeights := sampleForClusters(weights)
			sample := clusterInput{dim: store.dim, weights: sampledWeights, vectors: make([]float32, len(sampled)*store.dim)}
			for n, i := range sampled {
				decodeRecord(sample.vector(n), store.record(int32(i)))
			}
			leaves, err := buildClusterLeaves(context.Background(), sample, store.count(), maxLeafClusters, nil, nil)
			if err != nil {
				b.Fatal(err)
			}
			set := &clusterSet{
				mean: leaves.mean, leaves: leaves.centers, assigned: map[textKey]assignment{},
				meta: clusterMeta{Dim: store.dim, TextLeafCount: leaves.count(), MinSimilarity: leaves.minSimilarity},
			}
			if err := set.assign(context.Background(), spaceText, store, indexes, false); err != nil {
				b.Fatal(err)
			}
			groupClusters(leaves.centers, slices.Repeat([]float32{1}, leaves.count()), store.dim, nil)
			leafCount = leaves.count()
		}
		b.ReportMetric(float64(leafCount), "concepts")
	})
}

// BenchmarkScaleAdd は、64件（1回に送る数）を足す時間。件数が増えても変わらないはず（末尾に足すだけ）。
func BenchmarkScaleAdd(b *testing.B) {
	benchSizesOf(b, func(b *testing.B, store *vectorStore) {
		vector := store.vector(textKey{})
		for n := range b.N {
			added := map[textKey][]float32{}
			for i := range 64 {
				var key textKey
				binary.LittleEndian.PutUint64(key[8:], uint64(1+n*64+i))
				added[key] = vector
			}
			if err := store.add(added); err != nil {
				b.Fatal(err)
			}
		}
	})
}
