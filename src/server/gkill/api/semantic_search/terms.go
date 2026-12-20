package semantic_search

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// clusterTerm は、ある概念に特徴的な語と、その語を含む文の見分け（maxKeysPerTerm 件まで）。
//
// 応答に出すのは、今の検索条件に合う記録の文に含まれる語だけ。Keys はその確かめに使う
// （非表示のタグが付いた記録にしか出てこない語を、概念の名前として見せないため）。
type clusterTerm struct {
	Term string `json:"term"`
	Keys []byte `json:"keys"`
	// Share は、その語を含む文の割合（重みつき）
	Share float64 `json:"share"`
}

// isVisible は、その語が、isVisible な文に含まれるか。
func (t clusterTerm) isVisible(isVisible func(textKey) bool) bool {
	for keys := range slices.Chunk(t.Keys, len(textKey{})) {
		if len(keys) == len(textKey{}) && isVisible(textKey(keys)) {
			return true
		}
	}
	return false
}

// visibleTerms は、isVisible な文に含まれる特徴語だけを、特徴の強い順に count 個まで返す。
func visibleTerms(terms []clusterTerm, isVisible func(textKey) bool, count int) []string {
	visible := []string{}
	for _, term := range terms {
		if len(visible) == count {
			break
		}
		if term.isVisible(isVisible) {
			visible = append(visible, term.Term)
		}
	}
	return visible
}

const (
	maxTermsPerCluster = 16
	maxKeysPerTerm     = 24
	maxTermRunes       = 20
)

var urlPattern = regexp.MustCompile(`https?://\S+`)

func charClass(r rune) int {
	switch {
	case unicode.Is(unicode.Han, r) || r == '々':
		return 1
	case unicode.Is(unicode.Katakana, r) || r == 'ー':
		return 2
	case unicode.Is(unicode.Hangul, r):
		return 3
	case unicode.Is(unicode.Hiragana, r):
		return 0
	case unicode.IsLetter(r):
		return 4
	case unicode.IsDigit(r):
		return 5
	}
	return 0
}

// termsOf は文から語の候補を取り出す（重複なし）。同じ種類の文字（漢字・カタカナ・ハングル・英字など）の続きを1語とみなす。
// 辞書を使う分割にしないのは、それだけのために大きな辞書を持ちたくないから。ひらがなだけの語と数だけの語は、中身を表さないので除く。
func termsOf(text string) []string {
	runes := []rune(strings.ToLower(urlPattern.ReplaceAllString(text, " ")))
	terms := []string{}
	for from := 0; from < len(runes); {
		class := charClass(runes[from])
		to := from + 1
		for to < len(runes) && (charClass(runes[to]) == class || (class == 4 && charClass(runes[to]) == 5)) {
			to++
		}
		minimum := 2
		if class == 4 {
			minimum = 3
		}
		if class != 0 && class != 5 && to-from >= minimum && to-from <= maxTermRunes {
			terms = append(terms, string(runes[from:to]))
		}
		from = to
	}
	slices.Sort(terms)
	return slices.Compact(terms)
}

// termCounter は、概念ごとに語の数を数える。
type termCounter struct {
	// counts は概念の番号 → 語 → 重みつきの数
	counts []map[string]float64
	totals []float64
	keys   []map[string][]byte
}

func newTermCounter(nodes int) *termCounter {
	c := &termCounter{counts: make([]map[string]float64, nodes), totals: make([]float64, nodes), keys: make([]map[string][]byte, nodes)}
	for i := range nodes {
		c.counts[i], c.keys[i] = map[string]float64{}, map[string][]byte{}
	}
	return c
}

func (c *termCounter) add(node int, key textKey, terms []string, weight float64) {
	c.totals[node] += weight
	for _, term := range terms {
		c.counts[node][term] += weight
		if len(c.keys[node][term]) < maxKeysPerTerm*len(key) {
			c.keys[node][term] = append(c.keys[node][term], key[:]...)
		}
	}
}

// top は nodes のそれぞれについて、ほかの概念に少ない語から順に返す（class-based TF-IDF）。
func (c *termCounter) top(nodes []int) [][]clusterTerm {
	everywhere, total := map[string]float64{}, 0.0
	for _, node := range nodes {
		total += c.totals[node]
		for term, count := range c.counts[node] {
			everywhere[term] += count
		}
	}
	tops := make([][]clusterTerm, len(nodes))
	for i, node := range nodes {
		type scored struct {
			term  string
			score float64
		}
		list := []scored{}
		for term, count := range c.counts[node] {
			// 1つの文にしか出ない語は、その記録の言葉であって概念の言葉ではない
			if len(c.keys[node][term]) < 2*len(textKey{}) {
				continue
			}
			list = append(list, scored{term: term, score: count / c.totals[node] * math.Log(1+total/float64(len(nodes))/everywhere[term])})
		}
		slices.SortFunc(list, func(a, b scored) int {
			if a.score != b.score {
				if a.score > b.score {
					return -1
				}
				return 1
			}
			return strings.Compare(a.term, b.term)
		})
		for _, s := range list[:min(len(list), maxTermsPerCluster)] {
			tops[i] = append(tops[i], clusterTerm{Term: s.term, Keys: c.keys[node][s.term], Share: c.counts[node][s.term] / c.totals[node]})
		}
	}
	return tops
}

// repeatedShape は、数字だけが違う文（自動の記録・通知など）を同じものとして数えるための見分け。
func repeatedShape(text string) string {
	shape := make([]rune, 0, 40)
	for _, r := range text {
		if unicode.IsDigit(r) || unicode.IsSpace(r) {
			continue
		}
		if shape = append(shape, r); len(shape) == cap(shape) {
			break
		}
	}
	return string(shape)
}
