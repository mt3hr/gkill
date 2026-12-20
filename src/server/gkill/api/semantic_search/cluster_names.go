package semantic_search

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 概念の名前の付け方。
//
// 名前と特徴語は別のもの。特徴語（clusterNode.Terms）は、その概念の記録に多い語をそのまま並べたもので、名前にはしない。
// 名前は、言葉の表から中心にいちばん近い言葉を選ぶ。細かい概念で、その言葉をほかの概念がもう使っているときだけ、
// 記録に実際に出てくる特徴的な1語を使う。測った結果と却下案: documents/adr/0124-concept-clusters.md

// breadthBonus は、階層ごとの、言葉の広さ（wordWide・wordMiddle・wordSpecific）による加点。
var (
	topBreadthBonus    = [3]float32{0.05, 0, -0.12}
	middleBreadthBonus = [3]float32{-0.03, 0.02, -0.04}
	leafBreadthBonus   = [3]float32{-0.12, 0, 0}
)

const (
	// keepWordBonus は、作り直す前と同じ言葉への加点。わずかな差で名前が変わり続けないようにする
	keepWordBonus = 0.03
	// minNameTermShare より少ない割合の文にしか出ない語は、名前にしない
	minNameTermShare = 0.15
	maxNameTermRunes = 14
)

// isNameLike は、名前として読める語か。数字や記号の混ざる語（型番・ファイルの名前・ハッシュなど）は名前にしない。
func isNameLike(term string) bool {
	if n := utf8.RuneCountInString(term); n < 2 || n > maxNameTermRunes {
		return false
	}
	return !strings.ContainsFunc(term, func(r rune) bool { return !unicode.IsLetter(r) && r != 'ー' && r != '々' })
}

// nameTermOf は、名前にできる特徴語のうち、いちばん特徴的なもの。taken（もう使っている名前）と重なる語は選ばない。無ければ空。
// 作り直す前の名前（previous）がまだ使えれば、それを続ける。
func (n *clusterNode) nameTermOf(taken map[string]struct{}, previous string) string {
	first := ""
	for _, term := range n.Terms {
		if _, isTaken := taken[term.Term]; isTaken || term.Share < minNameTermShare || !isNameLike(term.Term) {
			continue
		}
		if term.Term == previous {
			return previous
		}
		if first == "" {
			first = term.Term
		}
	}
	return first
}

// nameNodes は from 番から後ろの概念に名前を付ける。previous は、作り直す前の ID → 概念。
func (s *clusterSet) nameNodes(from int, textWords, imageWords *clusterVocabulary, previous map[string]clusterNode) {
	scores := make([][]float32, len(s.meta.Nodes))
	vocabularies := make([]*clusterVocabulary, len(s.meta.Nodes))
	score := func(vocabulary *clusterVocabulary, isTarget func(node *clusterNode) bool, centerOf func(node int32) []float32) {
		if vocabulary == nil {
			return
		}
		nodes, centers := []int32{}, []float32{}
		for i := range s.meta.Nodes {
			if !isTarget(&s.meta.Nodes[i]) {
				continue
			}
			if center := centerOf(int32(i)); len(center) == vocabulary.dim {
				nodes, centers = append(nodes, int32(i)), append(centers, center...)
			}
		}
		if len(nodes) == 0 {
			return
		}
		all := vocabulary.wordScores(centers)
		s.coverGroupNames(nodes, all, len(vocabulary.words))
		for n, node := range nodes {
			scores[node], vocabularies[node] = all[n*len(vocabulary.words):(n+1)*len(vocabulary.words)], vocabulary
			bonus := leafBreadthBonus
			if len(s.children[node]) != 0 {
				bonus = middleBreadthBonus
				if s.meta.Nodes[node].Parent == noParent {
					bonus = topBreadthBonus
				}
			}
			for w, word := range vocabulary.words {
				scores[node][w] += bonus[word.breadth-1]
			}
			if before, exist := previous[s.meta.Nodes[node].ID]; exist {
				if w, isKnown := vocabulary.numbers[before.Word]; isKnown {
					scores[node][w] += keepWordBonus
				}
			}
		}
	}
	score(textWords, func(node *clusterNode) bool { return !node.IsImage }, s.textCenterOf)
	score(imageWords, func(node *clusterNode) bool { return node.IsImage }, s.imageCenterOf)

	// 広い概念から先に決める。同じ階層では、前からある概念を先に（新しい概念に名前を取られない）、次に、言葉がよく合っているものから決める
	isNew := func(node int32) int {
		if _, exist := previous[s.meta.Nodes[node].ID]; exist {
			return 0
		}
		return 1
	}
	order := []int32{}
	for i := from; i < len(s.meta.Nodes); i++ {
		order = append(order, int32(i))
	}
	best := func(node int32) float32 {
		if scores[node] == nil {
			return 0
		}
		return slices.Max(scores[node])
	}
	depth := func(node int32) int {
		if len(s.children[node]) == 0 {
			return 9
		}
		return len(s.ancestorsOf(node))
	}
	slices.SortStableFunc(order, func(a, b int32) int {
		return cmp.Or(cmp.Compare(depth(a), depth(b)), cmp.Compare(isNew(a), isNew(b)), cmp.Compare(best(b), best(a)))
	})
	used := map[string]struct{}{}
	for i := range s.meta.Nodes[:from] {
		used[s.meta.Nodes[i].Word], used[s.meta.Nodes[i].NameTerm] = struct{}{}, struct{}{}
	}
	for _, node := range order {
		taken := s.namesAround(node)
		n := &s.meta.Nodes[node]
		n.Word, n.NameTerm = "", ""
		if scores[node] == nil {
			n.NameTerm = n.nameTermOf(taken, previous[n.ID].NameTerm)
			used[n.NameTerm] = struct{}{}
			continue
		}
		words := vocabularies[node].words
		chosen, isBestTaken := -1, false
		for rank := 0; rank == 0 || (chosen == -1 && rank < len(words)); rank++ {
			at := 0
			for w := range scores[node] {
				if scores[node][w] > scores[node][at] {
					at = w
				}
			}
			if _, isTaken := taken[words[at].word]; isTaken {
				isBestTaken = true
				scores[node][at] = -9
				continue
			}
			chosen = at
		}
		if chosen != -1 {
			n.Word = words[chosen].word
		}
		// 離れた場所にある概念とも、できれば名前を分ける（使える語が無ければ同じ名前のまま。場所で見分けられる）
		if _, isUsed := used[n.Word]; (isBestTaken || isUsed) && len(s.children[node]) == 0 {
			maps.Copy(taken, used)
			taken[n.Word] = struct{}{}
			n.NameTerm = n.nameTermOf(taken, previous[n.ID].NameTerm)
		}
		used[cmp.Or(n.NameTerm, n.Word)] = struct{}{}
	}
}

// coverGroupNames は、広い概念の点を、中の個別の概念の全体に合うかで付け直す（まとめ方と同じ決め方）。
func (s *clusterSet) coverGroupNames(nodes []int32, scores []float32, wordCount int) {
	rowOf := make(map[int32]int32, len(nodes))
	sizes := make([]float32, len(nodes))
	for row, node := range nodes {
		rowOf[node], sizes[row] = int32(row), s.meta.Nodes[node].Size
	}
	heaviness := leafHeaviness(sizes)
	for row, node := range nodes {
		if len(s.children[node]) == 0 {
			continue
		}
		rows := []int32{}
		for _, leaf := range s.leavesOf(node) {
			if leafRow, exist := rowOf[leaf]; exist {
				rows = append(rows, leafRow)
			}
		}
		if len(rows) != 0 {
			copy(scores[row*wordCount:], coveringScores(rows, scores, heaviness, wordCount))
		}
	}
}

// namesAround は、同じ名前にすると見分けられない概念（先祖・兄弟・いちばん上の概念）の名前。
func (s *clusterSet) namesAround(node int32) map[string]struct{} {
	taken := map[string]struct{}{}
	add := func(other int32) {
		if other != node {
			n := &s.meta.Nodes[other]
			taken[n.Word], taken[n.NameTerm] = struct{}{}, struct{}{}
		}
	}
	for _, ancestor := range s.ancestorsOf(node) {
		add(ancestor)
	}
	for _, sibling := range s.siblingsOf(node) {
		add(sibling)
	}
	for _, root := range s.roots {
		add(root)
	}
	delete(taken, "")
	return taken
}

// nameOf は概念の名前。記録から取った語は、渡された記録に含まれるときだけ使う
// （非表示のタグで隠した記録にしか出てこない語を見せないため）。付けられる名前が無ければ空。
func (s *clusterSet) nameOf(node int32, isVisible func(textKey) bool) string {
	n := &s.meta.Nodes[node]
	if name, exist := s.customNames[n.ID]; exist {
		return name.Name
	}
	if n.NameTerm != "" {
		for _, term := range n.Terms {
			if term.Term == n.NameTerm && term.isVisible(isVisible) {
				return term.Term
			}
		}
	}
	return n.Word
}
