package api

import (
	"unicode"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 編集前に読む: .claude/skills/gkill-find-query/SKILL.md（この領域で必ず守る条件をまとめたもの）

// tagNameFoldKey は、strings.EqualFold で等しい文字列どうしが必ず同じになるキーを返す。
//
// 1文字ずつ、大文字小文字だけが違う文字（unicode.SimpleFold でたどれる文字）のうち最も小さいものに置き換える。
// strings.ToLower をキーにしてはいけない。EqualFold と食い違う文字がある（たとえばギリシャ文字の σ と ς、
// ケルビン記号 U+212A と k）ので、エラーも出ずに当たるタグが変わる。
// UTF-8 として正しくないバイトは、EqualFold と同じく U+FFFD として扱う。
func tagNameFoldKey(name string) string {
	return string(appendTagNameFoldKey(make([]byte, 0, len(name)), name))
}

func appendTagNameFoldKey(key []byte, name string) []byte {
	for _, r := range name {
		if r < utf8.RuneSelf {
			// ASCII の英字は、SimpleFold でたどれる文字のうち大文字が最も小さい
			if 'a' <= r && r <= 'z' {
				r -= 'a' - 'A'
			}
			key = append(key, byte(r))
			continue
		}
		smallest := r
		for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
			smallest = min(smallest, folded)
		}
		key = utf8.AppendRune(key, smallest)
	}
	return key
}

// tagNameMatcher は、タグが指定した名前のどれかに一致するかを、名前の数によらない手間で判定する。
//
// 判定の規則は「名前とタグ名、または名前とタグの ID が、strings.EqualFold で等しい」。
// 以前は全タグ × 全部の名前で EqualFold を呼んでいた。画面の初期条件は全部のタグ名を並べるので、
// タグの数とタグ名の数の積だけ比べることになり、期間を絞った検索でも大半の時間を使っていた。
//
// タグ名ごとの判定結果を覚えるので、1回の検索の中だけで使う（複数の goroutine から同時に使わない）。
type tagNameMatcher struct {
	foldKeys map[string]struct{}
	// runeCounts は名前の文字数。EqualFold で等しい文字列は文字数も等しいので、
	// 文字数の違うもの（タグの ID のほとんど）はキーを作らずに外せる
	runeCounts map[int]struct{}
	// decided はタグ名ごとの判定結果。同じ名前のタグは多いので、キーを作るのは名前1つにつき1回で済む
	decided map[string]bool
	buf     []byte
}

func newTagNameMatcher(names []string) *tagNameMatcher {
	m := &tagNameMatcher{
		foldKeys:   make(map[string]struct{}, len(names)),
		runeCounts: map[int]struct{}{},
		decided:    map[string]bool{},
	}
	for _, name := range names {
		m.foldKeys[tagNameFoldKey(name)] = struct{}{}
		m.runeCounts[utf8.RuneCountInString(name)] = struct{}{}
	}
	return m
}

func (m *tagNameMatcher) matches(tag reps.TagRef) bool {
	matched, exist := m.decided[tag.Tag]
	if !exist {
		matched = m.equalsAnyName(tag.Tag)
		m.decided[tag.Tag] = matched
	}
	return matched || m.equalsAnyName(tag.ID)
}

func (m *tagNameMatcher) equalsAnyName(s string) bool {
	if _, exist := m.runeCounts[utf8.RuneCountInString(s)]; !exist {
		return false
	}
	m.buf = appendTagNameFoldKey(m.buf[:0], s)
	_, exist := m.foldKeys[string(m.buf)]
	return exist
}

// groupTagNamesByFoldKey は、名前を tagNameFoldKey ごとにまとめる。
// 大文字小文字だけが違う名前が両方指定されることがあるので、1つのキーに複数の名前が入りうる。
func groupTagNamesByFoldKey(names []string) map[string][]string {
	grouped := make(map[string][]string, len(names))
	for _, name := range names {
		key := tagNameFoldKey(name)
		grouped[key] = append(grouped[key], name)
	}
	return grouped
}
