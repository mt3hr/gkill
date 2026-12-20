package semantic_search

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// 個別の概念（下の階層）を、広い概念へまとめる。
//
//  1. 近いものから順に2つずつまとめて（Ward 法）、決めた数になったところを、いちばん上の概念の下書きにする
//  2. 上の概念ごとに言葉の表から名前を決め、個別の概念を「中身も名前も合う」ところへ入れ直す。変わらなくなるまで繰り返す
//  3. 上の概念の中だけで、もう一度近いものからまとめて、中の階層を作る（だから必ず入れ子になる）。
//     上の概念の名前のほうが合うなら、その中の階層は作らない（開いても、より具体的な話題にならない）
//
// 2 が無いと、まとまりとしては近くても、名前が中身の一部しか表さない概念ができて、子が親の名前に合わない。
// 2回目からは前のまとまりを引き継ぐ（keptGroups）。はじめからまとめ直すと、記録がほとんど同じでも、
// 中の階層の半分以上が別のものに入れ替わってしまう。documents/adr/0124-concept-clusters.md

const noParent = int32(-1)

const (
	// groupingVersion は、まとめ方の世代。まとめ方を変えたら上げる（前のまとまりを引き継がず、一度だけ、はじめからまとめ直す）
	groupingVersion = 2

	// minLeavesToGroup より少なければ、階層を作らない
	minLeavesToGroup = 8
	// minLeavesForMiddle より多ければ、中の階層も作る
	minLeavesForMiddle = 40
	// middleSize は、中の階層の1つに入る、下の階層のおよその数
	middleSize   = 3
	minTopGroups = 6
	maxTopGroups = 18
	// topGroupsFactor は、上の概念の数（個別の概念の数の平方根の何倍か）。少ないと、離れた話題が1つに混ざる
	topGroupsFactor = 1.4

	// nameFitWeight は、個別の概念を入れる先を決めるときの、名前の合い具合の重み（中身の近さを1とする）
	nameFitWeight  = 1
	maxRefineSteps = 15
)

// groupClusters は、下の階層の親を決める。返すのは、下の階層、続いて広い概念の親の番号（noParent ならいちばん上）。
// words が nil なら、中身の近さだけで決める。
func groupClusters(centers []float32, weights []float32, dim int, words *clusterVocabulary) []int32 {
	count := len(weights)
	parents := slices.Repeat([]int32{noParent}, count)
	if count < minLeavesToGroup {
		return parents
	}
	topCount := int(math.Round(math.Sqrt(float64(count))))
	hasMiddles := count >= minLeavesForMiddle
	if hasMiddles {
		topCount = min(maxTopGroups, max(minTopGroups, int(math.Round(topGroupsFactor*math.Sqrt(float64(count))))))
	}
	tops := newWardMerger(centers, weights, dim).mergeUntil(topCount)
	heaviness := leafHeaviness(weights)
	var nameScores []float32
	if words != nil && words.dim == dim {
		nameScores = words.wordScores(centers)
	}
	tops = refineTopGroups(tops, centers, heaviness, dim, nameScores, words)
	var topNames []int
	if nameScores != nil {
		topNames = topGroupNames(tops, nameScores, heaviness, words)
	}

	for t, members := range tops {
		if len(members) == 1 {
			continue // 中身が1つだけの入れ物は作らない
		}
		top := int32(len(parents))
		parents = append(parents, noParent)
		for _, leaf := range members {
			parents[leaf] = top
		}
		if !hasMiddles || len(members) <= middleSize+1 {
			continue
		}
		inside, insideWeights := []float32{}, []float32{}
		for _, leaf := range members {
			inside, insideWeights = append(inside, centers[int(leaf)*dim:(int(leaf)+1)*dim]...), append(insideWeights, weights[leaf])
		}
		middleCount := max(2, int(math.Round(float64(len(members))/middleSize)))
		for _, middle := range newWardMerger(inside, insideWeights, dim).mergeUntil(middleCount) {
			if len(middle) == 1 {
				continue
			}
			for n, at := range middle {
				middle[n] = members[at]
			}
			if topNames != nil && !isMoreSpecific(middle, topNames[t], nameScores, heaviness, words) {
				continue
			}
			group := int32(len(parents))
			parents = append(parents, top)
			for _, leaf := range middle {
				parents[leaf] = group
			}
		}
	}
	return parents
}

// refineTopGroups は、上の概念の名前と中身が合うように、個別の概念を入れ直す。中身が全部ほかへ移ったまとまりは無くなる。
// nameScores は、個別の概念ごとの言葉の点（nil なら、中身の近さだけで決める）。
func refineTopGroups(groups [][]int32, centers []float32, heaviness []float32, dim int, nameScores []float32, words *clusterVocabulary) [][]int32 {
	if len(groups) < 2 {
		return groups
	}
	count := len(heaviness)
	groupOf := make([]int, count)
	for g, members := range groups {
		for _, leaf := range members {
			groupOf[leaf] = g
		}
	}
	for range maxRefineSteps {
		sums, sizes := make([]float32, len(groups)*dim), make([]int, len(groups))
		for leaf, g := range groupOf {
			sizes[g]++
			for d, v := range centers[leaf*dim : (leaf+1)*dim] {
				sums[g*dim+d] += v * heaviness[leaf]
			}
		}
		var names []int
		if nameScores != nil {
			names = topGroupNames(membersOf(groupOf, len(groups)), nameScores, heaviness, words)
		}
		isMoved := false
		rest := make([]float32, dim)
		for leaf, current := range groupOf {
			center := centers[leaf*dim : (leaf+1)*dim]
			best, bestFit := current, float32(math.Inf(-1))
			for g := range groups {
				if sizes[g] == 0 {
					continue
				}
				copy(rest, sums[g*dim:(g+1)*dim])
				if g == current {
					// 自分の分を除いて比べる。除かないと、小さなまとまりほど自分に似て見えて、動けない
					for d, v := range center {
						rest[d] -= v * heaviness[leaf]
					}
				}
				fit := float32(0)
				if g != current || sizes[g] > 1 {
					normalize(rest)
					fit = semantic.Dot(center, rest)
				}
				if names != nil {
					fit += nameFitWeight * nameScores[leaf*len(words.words)+names[g]]
				}
				if fit > bestFit {
					best, bestFit = g, fit
				}
			}
			if best == current {
				continue
			}
			// 1つ動かすたびに中心も直す。まとめて動かすと、互いの元の場所へ入れ替わることがある
			isMoved = true
			groupOf[leaf] = best
			sizes[current]--
			sizes[best]++
			for d, v := range center {
				sums[current*dim+d] -= v * heaviness[leaf]
				sums[best*dim+d] += v * heaviness[leaf]
			}
		}
		if !isMoved {
			break
		}
		groups = slices.DeleteFunc(membersOf(groupOf, len(groups)), func(members []int32) bool { return len(members) == 0 })
		for g, members := range groups {
			for _, leaf := range members {
				groupOf[leaf] = g
			}
		}
	}
	return groups
}

func membersOf(groupOf []int, groupCount int) [][]int32 {
	members := make([][]int32, groupCount)
	for leaf, g := range groupOf {
		members[g] = append(members[g], int32(leaf))
	}
	return members
}

// topGroupNames は、まとまりごとの言葉の番号。同じ言葉は使わない。言葉が足りなければ nil。
func topGroupNames(members [][]int32, nameScores []float32, heaviness []float32, words *clusterVocabulary) []int {
	groupCount := len(members)
	if len(words.words) < groupCount {
		return nil
	}
	scores := make([][]float32, groupCount)
	order := make([]int, groupCount)
	for g := range groupCount {
		order[g] = g
		scores[g] = coveringScores(members[g], nameScores, heaviness, len(words.words))
		for w, word := range words.words {
			scores[g][w] += topBreadthBonus[word.breadth-1]
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(slices.Max(scores[b]), slices.Max(scores[a])) })
	names, used := make([]int, groupCount), map[int]struct{}{}
	for _, g := range order {
		best := -1
		for w, score := range scores[g] {
			if _, isUsed := used[w]; !isUsed && (best == -1 || score > scores[g][best]) {
				best = w
			}
		}
		names[g], used[best] = best, struct{}{}
	}
	return names
}

// isMoreSpecific は、中の階層の名前のほうが、上の概念の名前（topName）より中身に合うか。
func isMoreSpecific(members []int32, topName int, nameScores []float32, heaviness []float32, words *clusterVocabulary) bool {
	scores := coveringScores(members, nameScores, heaviness, len(words.words))
	best, bestScore := -1, float32(0)
	for w, word := range words.words {
		if score := scores[w] + middleBreadthBonus[word.breadth-1]; w != topName && (best == -1 || score > bestScore) {
			best, bestScore = w, score
		}
	}
	if best == -1 {
		return false
	}
	gain := float32(0)
	for _, leaf := range members {
		gain += nameScores[int(leaf)*len(words.words)+best] - nameScores[int(leaf)*len(words.words)+topName]
	}
	return gain > 0
}

// coveringScores は、まとまりの中身の全体に合う言葉ほど高くなる点。中身の平均と、いちばん合わない3分の1の平均を、半分ずつ見る。
// まとまりの中心に近いだけの言葉を選ぶと、いちばん大きい中身だけを表す名前になり、ほかの子が親の名前に合わなくなる。
func coveringScores(members []int32, leafScores []float32, heaviness []float32, wordCount int) []float32 {
	scores := make([]float32, wordCount)
	column := make([]float32, len(members))
	lowest := max(1, len(members)/3)
	for w := range wordCount {
		mean, total := float32(0), float32(0)
		for n, leaf := range members {
			column[n] = leafScores[int(leaf)*wordCount+w]
			mean += column[n] * heaviness[leaf]
			total += heaviness[leaf]
		}
		slices.Sort(column)
		low := float32(0)
		for _, score := range column[:lowest] {
			low += score / float32(lowest)
		}
		scores[w] = (mean/total + low) / 2
	}
	return scores
}

// leafHeaviness は、まとめるときの個別の概念の重み。大きさの平方根で量る。
// そのままだと、大きな概念どうしがいつまでもまとまらず、小さな概念が1つの入れ物に集まる
func leafHeaviness(sizes []float32) []float32 {
	heaviness := make([]float32, len(sizes))
	for i, size := range sizes {
		heaviness[i] = float32(math.Sqrt(max(1e-6, float64(size))))
	}
	return heaviness
}

// maxMovedLeafRatio を超えて個別の概念が入れ替わったら、まとまりを引き継がず、はじめからまとめ直す
const maxMovedLeafRatio = 0.25

// keptGroups は、前のまとまりを引き継いで、個別の概念の親を決める（番号の付け方は groupClusters と同じ）。
// oldLeaves は、個別の概念ごとの、前の分類での番号（新しくできたものは noCluster）。新しいものは、いちばん近い広い概念へ入れる。
// どれからも minSimilarity より遠ければ、いちばん上に置く。
func keptGroups(previous *clusterSet, oldLeaves []int32, centers []float32, weights []float32, dim int, minSimilarity float32) []int32 {
	// 広い概念（前の番号）→ 中心の合計
	rootCenters := map[int32][]float32{}
	parentOf := make([]int32, len(oldLeaves)) // 前の番号
	for i, old := range oldLeaves {
		parentOf[i] = noParent
		if old == noCluster {
			continue
		}
		parentOf[i] = previous.meta.Nodes[old].Parent
		if ancestors := previous.ancestorsOf(old); len(ancestors) != 0 {
			sum := rootCenters[ancestors[0]]
			if sum == nil {
				sum = make([]float32, dim)
				rootCenters[ancestors[0]] = sum
			}
			for d, v := range centers[i*dim : (i+1)*dim] {
				sum[d] += v * weights[i]
			}
		}
	}
	roots := slices.Sorted(maps.Keys(rootCenters))
	for _, root := range roots {
		normalize(rootCenters[root])
	}
	for i, old := range oldLeaves {
		if old != noCluster {
			continue
		}
		best := minSimilarity
		for _, root := range roots {
			if similarity := semantic.Dot(centers[i*dim:(i+1)*dim], rootCenters[root]); similarity >= best {
				best, parentOf[i] = similarity, root
			}
		}
	}

	// 中身が1つだけになった入れ物は外す。外すと、その親の中身も減ることがあるので、無くなるまで繰り返す
	above := map[int32]int32{}
	for _, parent := range parentOf {
		for group := parent; group != noParent; group = previous.meta.Nodes[group].Parent {
			above[group] = previous.meta.Nodes[group].Parent
		}
	}
	for {
		children := map[int32]int{}
		for _, parent := range parentOf {
			children[parent]++
		}
		for _, parent := range above {
			children[parent]++
		}
		single := noParent
		for _, group := range slices.Sorted(maps.Keys(above)) {
			if children[group] < 2 {
				single = group
				break
			}
		}
		if single == noParent {
			break
		}
		for i, parent := range parentOf {
			if parent == single {
				parentOf[i] = above[single]
			}
		}
		for group, parent := range above {
			if parent == single {
				above[group] = above[single]
			}
		}
		delete(above, single)
	}

	numbers := map[int32]int32{noParent: noParent}
	groups := slices.Sorted(maps.Keys(above))
	for n, group := range groups {
		numbers[group] = int32(len(parentOf) + n)
	}
	parents := make([]int32, 0, len(parentOf)+len(groups))
	for _, parent := range parentOf {
		parents = append(parents, numbers[parent])
	}
	for _, group := range groups {
		parents = append(parents, numbers[above[group]])
	}
	return parents
}

// wardMerger は、まとめたときに散らばりの増えがいちばん小さい2つから、順にまとめる。
type wardMerger struct {
	dim     int
	centers []float32
	weights []float64
	members [][]int32
	costs   []float64
}

func newWardMerger(centers []float32, weights []float32, dim int) *wardMerger {
	n := len(weights)
	m := &wardMerger{dim: dim, centers: slices.Clone(centers), weights: make([]float64, n), members: make([][]int32, n), costs: make([]float64, n*n)}
	for i, heaviness := range leafHeaviness(weights) {
		m.weights[i] = float64(heaviness)
		m.members[i] = []int32{int32(i)}
	}
	for i := range n {
		for j := range i {
			m.setCost(i, j)
		}
	}
	return m
}

func (m *wardMerger) center(i int) []float32 { return m.centers[i*m.dim : (i+1)*m.dim] }

func (m *wardMerger) setCost(i, j int) {
	a, b := m.center(i), m.center(j)
	distance := float64(semantic.Dot(a, a)) + float64(semantic.Dot(b, b)) - 2*float64(semantic.Dot(a, b))
	m.costs[max(i, j)*len(m.weights)+min(i, j)] = distance * m.weights[i] * m.weights[j] / (m.weights[i] + m.weights[j])
}

// mergeUntil は、count 個になるまでまとめて、そのときの中身を返す。
func (m *wardMerger) mergeUntil(count int) [][]int32 {
	n := len(m.weights)
	alive := 0
	for _, members := range m.members {
		if members != nil {
			alive++
		}
	}
	for ; alive > count; alive-- {
		bestI, bestJ, best := -1, -1, math.Inf(1)
		for i := range n {
			if m.members[i] == nil {
				continue
			}
			for j := range i {
				if m.members[j] != nil && m.costs[i*n+j] < best {
					bestI, bestJ, best = i, j, m.costs[i*n+j]
				}
			}
		}
		into, from := m.center(bestJ), m.center(bestI)
		total := m.weights[bestI] + m.weights[bestJ]
		for d := range into {
			into[d] = float32((float64(into[d])*m.weights[bestJ] + float64(from[d])*m.weights[bestI]) / total)
		}
		m.weights[bestJ] = total
		m.members[bestJ] = append(m.members[bestJ], m.members[bestI]...)
		m.members[bestI] = nil
		for other := range n {
			if other != bestJ && m.members[other] != nil {
				m.setCost(bestJ, other)
			}
		}
	}
	groups := [][]int32{}
	for _, members := range m.members {
		if members != nil {
			group := slices.Clone(members)
			slices.Sort(group)
			groups = append(groups, group)
		}
	}
	return groups
}
