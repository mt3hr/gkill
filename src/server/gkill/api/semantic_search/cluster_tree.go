package semantic_search

import (
	"cmp"
	"context"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// いちばん細かい概念の分け方（Spherical K-means）。広い概念へのまとめ方は cluster_groups.go。
//
// 経緯と却下案（HDBSCAN など）: documents/adr/0124-concept-clusters.md
const (
	// clusterSampleSize は、中心を決めるのに使うベクトルの数の上限。残りは、決まった中心へ割り当てるだけにする
	clusterSampleSize = 20000
	// clusterIterations は、中心の計算をくり返す回数の上限（動かなくなったら先にやめる）
	clusterIterations = 20
	// minClusterSize より少ないまとまりは作らず、ほかのまとまりか未分類へ回す
	minClusterSize = 4
	// maxLeafClusters は、いちばん細かい概念の数の上限
	maxLeafClusters = 256
	// maxImageLeafClusters は、画像だけの概念の数の上限
	maxImageLeafClusters = 64
	// mergeSimilarity より中心が近いまとまりは、人にも AI にも区別できないので1つにする
	mergeSimilarity = 0.9
	// unassignedDeviations は、中心との近さが「平均 - この値 × 標準偏差」より遠いものを未分類にする目安
	unassignedDeviations = 2.0
	// surelyMemberSimilarity より中心に近いものは、ほかがもっと近くに集まっていても未分類にしない
	surelyMemberSimilarity = float32(0.8)
	// noCluster は未分類
	noCluster = int32(-1)
)

// clusterInput は分けるもの。vectors は長さ1のベクトルを並べたもの。
type clusterInput struct {
	vectors []float32
	dim     int
	// weights は1本ごとの重み。同じ形の自動記録や、1つのファイルの大量の部分が、分け方を決めてしまわないように小さくする
	weights []float32
}

func (in clusterInput) count() int { return len(in.vectors) / in.dim }
func (in clusterInput) vector(i int) []float32 {
	return in.vectors[i*in.dim : (i+1)*in.dim]
}

// clusterLeaves は分けた結果（いちばん細かい概念の中心）。番号は 0 から count()-1。
type clusterLeaves struct {
	// mean は全体の平均。今の文のモデルは、関係の無い文どうしでも近さが高い（向きが偏っている）ので、引いてから比べる
	mean []float32
	// centers は中心（平均を引いて長さ1に揃えたもの）
	centers []float32
	// minSimilarity より中心に近くないものは未分類
	minSimilarity float32
}

func (l *clusterLeaves) count() int { return len(l.centers) / max(1, len(l.mean)) }

// centerVector は、平均を引いて長さ1に揃えたものを dst へ書く。
func centerVector(dst, vector, mean []float32) {
	for i, v := range vector {
		dst[i] = v - mean[i]
	}
	normalize(dst)
}

func normalize(v []float32) {
	length := float32(math.Sqrt(float64(semantic.Dot(v, v))))
	if length == 0 {
		return
	}
	for i := range v {
		v[i] /= length
	}
}

// clusterWorkers は分けるときに使う CPU の数。サーバの中で動くので、ほかの操作を待たせないように4分の1まで。
func clusterWorkers() int { return max(1, runtime.NumCPU()/4) }

// inParallel は 0 から n-1 を batch 個ずつに分けて do を呼ぶ。
func inParallel(ctx context.Context, n int, batch int, do func(from, to int)) error {
	starts := make(chan int)
	wg := sync.WaitGroup{}
	for range clusterWorkers() {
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

// buildClusterLeaves は sample（sampleForClusters で選んだもの）を分ける。total は選ぶ前の数、maxLeaves は分ける数の上限。
// 分けるには少なすぎるときは nil。同じ入力からは毎回同じ結果になる。
//
// previous は、1本ごとの、前の分け方での番号（無ければ noCluster。nil なら前の分け方が無い）。前の中心から始めるので、
// 記録が少し増えただけなら、ほとんど同じ分け方になる（最初から選び直すと、同じ記録でも半分ほどが別の分かれ方をする）。
// mean は引く平均。nil なら sample の平均。
func buildClusterLeaves(ctx context.Context, sample clusterInput, total int, maxLeaves int, previous []int32, mean []float32) (*clusterLeaves, error) {
	if sample.dim == 0 || sample.count() < 2*minClusterSize {
		return nil, nil
	}
	random := rand.New(rand.NewPCG(1, 2))
	if mean == nil {
		mean = weightedMean(sample)
	}
	leaves := &clusterLeaves{mean: mean}
	centered := clusterInput{vectors: make([]float32, len(sample.vectors)), dim: sample.dim, weights: sample.weights}
	for i := range sample.count() {
		centerVector(centered.vector(i), sample.vector(i), mean)
	}

	// 数の平方根に合わせて増やす。多すぎると似たものが並び、少なすぎると小さな話題が埋もれる
	leafCount := min(maxLeaves, max(2, int(math.Sqrt(float64(total))*0.9)))
	centers, assigned, err := sphericalKMeans(ctx, centered, leafCount, random, centersOfLabels(centered, previous))
	if err != nil {
		return nil, err
	}
	centers = dropAndMergeClusters(centers, assigned, centered)
	if len(centers) == 0 {
		return nil, nil
	}
	// 小さいものを捨ててまとめた分、中心がずれているので、残った中心で割り当て直してから計算し直す。
	// 直さないと、移ってきた記録だけが中心から遠くなり、同じ話題なのに未分類になる
	if err := nearestClusters(ctx, centered, centers, assigned, make([]float32, centered.count())); err != nil {
		return nil, err
	}
	leaves.centers = moveCenters(centered, centers, assigned)

	// どの中心からも遠いものを見分ける境目。全体の近さの散らばりから決める
	similarities := make([]float32, centered.count())
	if err := nearestClusters(ctx, centered, leaves.centers, nil, similarities); err != nil {
		return nil, err
	}
	leaves.minSimilarity = min(lowerBound(similarities), surelyMemberSimilarity)
	return leaves, nil
}

// centersOfLabels は、番号ごとの中心。1つも無い番号は入らない。
func centersOfLabels(input clusterInput, labels []int32) []float32 {
	if len(labels) == 0 || slices.Max(labels) < 0 {
		return nil
	}
	sums := make([]float32, (int(slices.Max(labels))+1)*input.dim)
	for i, label := range labels {
		if label < 0 {
			continue
		}
		center := sums[int(label)*input.dim : (int(label)+1)*input.dim]
		for d, v := range input.vector(i) {
			center[d] += v * input.weights[i]
		}
	}
	centers := make([]float32, 0, len(sums))
	for center := range slices.Chunk(sums, input.dim) {
		if semantic.Dot(center, center) != 0 {
			normalize(center)
			centers = append(centers, center...)
		}
	}
	return centers
}

func lowerBound(similarities []float32) float32 {
	sum, squares := 0.0, 0.0
	for _, s := range similarities {
		sum += float64(s)
		squares += float64(s) * float64(s)
	}
	n := float64(len(similarities))
	mean := sum / n
	return float32(mean - unassignedDeviations*math.Sqrt(max(0, squares/n-mean*mean)))
}

// sampleForClusters は、中心を決めるのに使うものの番号を選ぶ。多すぎなければ全部。
// 重みの大きいものほど選ばれやすい並べ方（Efraimidis–Spirakis）なので、選んだ後の重みは等しく扱う。
func sampleForClusters(weights []float32) (indexes []int, sampledWeights []float32) {
	indexes = make([]int, len(weights))
	for i := range indexes {
		indexes[i] = i
	}
	if len(weights) <= clusterSampleSize {
		return indexes, weights
	}
	random := rand.New(rand.NewPCG(3, 4))
	keys := make([]float64, len(weights))
	for i, weight := range weights {
		keys[i] = math.Log(1-random.Float64()) / float64(max(weight, 1e-6))
	}
	slices.SortFunc(indexes, func(a, b int) int { return cmp.Or(cmp.Compare(keys[b], keys[a]), cmp.Compare(a, b)) })
	return indexes[:clusterSampleSize], slices.Repeat([]float32{1}, clusterSampleSize)
}

func weightedMean(input clusterInput) []float32 {
	sum, total := make([]float64, input.dim), 0.0
	for i := range input.count() {
		weight := float64(input.weights[i])
		total += weight
		for d, v := range input.vector(i) {
			sum[d] += weight * float64(v)
		}
	}
	mean := make([]float32, input.dim)
	for d := range mean {
		mean[d] = float32(sum[d] / total)
	}
	return mean
}

// sphericalKMeans は中心と、1本ごとの所属を返す。initial があれば、その中心に足りない分だけを足して始める。
func sphericalKMeans(ctx context.Context, input clusterInput, k int, random *rand.Rand, initial []float32) ([]float32, []int32, error) {
	n := input.count()
	centers := initialCenters(input, min(k, n), random, initial)
	assigned := slices.Repeat([]int32{noCluster}, n)
	similarities := make([]float32, n)
	for range clusterIterations {
		previous := slices.Clone(assigned)
		if err := nearestClusters(ctx, input, centers, assigned, similarities); err != nil {
			return nil, nil, err
		}
		changed := 0
		for i := range assigned {
			if assigned[i] != previous[i] {
				changed++
			}
		}
		if changed*1000 < n {
			break
		}
		centers = moveCenters(input, centers, assigned)
	}
	return centers, assigned, nil
}

// moveCenters は、今の所属から計算し直した中心を返す。
func moveCenters(input clusterInput, centers []float32, assigned []int32) []float32 {
	dim := input.dim
	moved := make([]float32, len(centers))
	for i, c := range assigned {
		center := moved[int(c)*dim : (int(c)+1)*dim]
		for d, v := range input.vector(i) {
			center[d] += v * input.weights[i]
		}
	}
	for from := 0; from < len(moved); from += dim {
		center := moved[from : from+dim]
		if semantic.Dot(center, center) == 0 { // 誰もいなくなった中心は、前の場所に残す
			copy(center, centers[from:from+dim])
			continue
		}
		normalize(center)
	}
	return moved
}

// initialCenters は、互いに離れたものを最初の中心に選ぶ（k-means++）。initial があれば、それから離れたものを足す。
func initialCenters(input clusterInput, k int, random *rand.Rand, initial []float32) []float32 {
	n, dim := input.count(), input.dim
	centers := append(make([]float32, 0, max(k*dim, len(initial))), initial...)
	distances := make([]float64, n)
	for i := range distances {
		distances[i] = float64(input.weights[i])
	}
	nearest := slices.Repeat([]float32{-2}, n)
	similarities := make([]float32, n)
	use := func(center []float32) {
		semantic.MultiplyVectors(similarities, input.vectors, center, n, dim, 1)
		for i, s := range similarities {
			nearest[i] = max(nearest[i], s)
			distances[i] = float64(input.weights[i]) * max(0, 1-float64(nearest[i]))
		}
	}
	for center := range slices.Chunk(initial, dim) {
		use(center)
	}
	for len(centers) < k*dim {
		total := 0.0
		for _, d := range distances {
			total += d
		}
		target, chosen := random.Float64()*total, n-1
		for i, d := range distances {
			if target -= d; target <= 0 && d > 0 {
				chosen = i
				break
			}
		}
		center := input.vector(chosen)
		centers = append(centers, center...)
		use(center)
	}
	return centers
}

// nearestClusters は1本ごとに、いちばん近い中心と、その近さを書く。assigned は nil でもよい。
func nearestClusters(ctx context.Context, input clusterInput, centers []float32, assigned []int32, similarities []float32) error {
	return inParallel(ctx, input.count(), 256, func(from, to int) {
		part := clusterInput{vectors: input.vectors[from*input.dim : to*input.dim], dim: input.dim}
		var labels []int32
		if assigned != nil {
			labels = assigned[from:to]
		}
		nearestInBatch(part, centers, labels, similarities[from:to])
	})
}

// similaritiesInBatch は、1本ごとに、中心の全部との近さを並べたもの。
func similaritiesInBatch(input clusterInput, centers []float32) []float32 {
	n, k := input.count(), len(centers)/input.dim
	dots := make([]float32, n*k)
	semantic.MultiplyVectors(dots, input.vectors, centers, n, input.dim, k)
	return dots
}

func nearestInBatch(input clusterInput, centers []float32, assigned []int32, similarities []float32) {
	k := len(centers) / input.dim
	dots := similaritiesInBatch(input, centers)
	for i := range input.count() {
		best, bestSimilarity := 0, float32(-2)
		for c, s := range dots[i*k : (i+1)*k] {
			if s > bestSimilarity {
				best, bestSimilarity = c, s
			}
		}
		if assigned != nil {
			assigned[i] = int32(best)
		}
		similarities[i] = bestSimilarity
	}
}

// dropAndMergeClusters は、小さすぎるものを捨て、区別できないほど近いものを1つにした中心を返す。
func dropAndMergeClusters(centers []float32, assigned []int32, input clusterInput) []float32 {
	dim := input.dim
	k := len(centers) / dim
	sizes, weights := make([]int, k), make([]float32, k)
	for i, c := range assigned {
		sizes[c]++
		weights[c] += input.weights[i]
	}
	// 小さいものから1つずつ捨て、そのメンバーを残りのうち近いところへ移す。
	// 一度に捨てると、1つの話題が小さく割れていたときに、その話題の中心が1つも残らない
	order := make([]int, k)
	for c := range order {
		order[c] = c
	}
	members := slices.Clone(assigned)
	for len(order) != 0 {
		at := 0
		for i, c := range order {
			if sizes[c] < sizes[order[at]] {
				at = i
			}
		}
		smallest := order[at]
		if sizes[smallest] >= minClusterSize {
			break
		}
		order = slices.Delete(order, at, at+1)
		if len(order) == 0 {
			break
		}
		for i, c := range members {
			if int(c) != smallest {
				continue
			}
			nearest, similarity := order[0], float32(-2)
			for _, other := range order {
				if dot := semantic.Dot(input.vector(i), centers[other*dim:(other+1)*dim]); dot > similarity {
					nearest, similarity = other, dot
				}
			}
			members[i] = int32(nearest)
			sizes[nearest]++
			weights[nearest] += input.weights[i]
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(sizes[b], sizes[a]) })
	kept, keptWeights := []float32{}, []float32{}
	for _, c := range order {
		center := centers[c*dim : (c+1)*dim]
		merged := false
		for i := range keptWeights {
			target := kept[i*dim : (i+1)*dim]
			if semantic.Dot(target, center) < mergeSimilarity {
				continue
			}
			for d := range target {
				target[d] = target[d]*keptWeights[i] + center[d]*weights[c]
			}
			normalize(target)
			keptWeights[i] += weights[c]
			merged = true
			break
		}
		if !merged {
			kept = append(kept, center...)
			keptWeights = append(keptWeights, weights[c])
		}
	}
	return kept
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
