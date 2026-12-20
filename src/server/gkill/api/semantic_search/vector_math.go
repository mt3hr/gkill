package semantic_search

import (
	"cmp"
	"context"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// space はベクトルの空間。違うモデルのベクトルどうしは、長さが同じでも比べられない。
type space string

const (
	// spaceText は文（記録の文・ファイルの中の文）
	spaceText space = "t"
	// spaceImage は画像
	spaceImage space = "i"
)

var spaces = []space{spaceText, spaceImage}

func normalize(v []float32) {
	length := float32(math.Sqrt(float64(semantic.Dot(v, v))))
	if length == 0 {
		return
	}
	for i := range v {
		v[i] /= length
	}
}

// parallelWorkers は、多くのベクトルを比べるときに使う CPU の数。サーバの中で動くので、ほかの操作を待たせないように4分の1まで。
func parallelWorkers() int { return max(1, runtime.NumCPU()/4) }

// inParallel は 0 から n-1 を batch 個ずつに分けて do を呼ぶ。
func inParallel(ctx context.Context, n int, batch int, do func(from, to int)) error {
	starts := make(chan int)
	wg := sync.WaitGroup{}
	for range parallelWorkers() {
		wg.Go(func() {
			for from := range starts {
				do(from, min(from+batch, n))
			}
		})
	}
	var err error
	for from := 0; from < n && err == nil; from += batch {
		select {
		case starts <- from:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	close(starts)
	wg.Wait()
	return err
}

// selectDiverse は、候補から count 件を、検索文との関連と「もう選んだものと似ていないこと」の両方を見て選ぶ（MMR）。
//
// relevance は 0〜1（大きいほど関連が高い）。similarity は2つの候補の近さ（-1〜1）。diversity は 0 で関連だけ、1 で違いだけを見る。
// 選んだ順の番号を返す。
func selectDiverse(relevance []float64, similarity func(a, b int) float64, diversity float64, count int) []int {
	n := len(relevance)
	count = min(count, n)
	chosen := make([]int, 0, count)
	isChosen := make([]bool, n)
	closest := slices.Repeat([]float64{-1}, n) // 選んだものとの近さの最大
	for len(chosen) < count {
		best, bestValue := -1, math.Inf(-1)
		for i := range n {
			if isChosen[i] {
				continue
			}
			value := (1 - diversity) * relevance[i]
			if len(chosen) != 0 {
				value -= diversity * closest[i]
			}
			if value > bestValue {
				best, bestValue = i, value
			}
		}
		isChosen[best] = true
		chosen = append(chosen, best)
		for i := range n {
			if !isChosen[i] {
				closest[i] = max(closest[i], similarity(best, i))
			}
		}
	}
	return chosen
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
