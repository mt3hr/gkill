package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 全部の文字で、tagNameFoldKey が同じになることと strings.EqualFold で等しいことが一致すること。
//
// 全部の組を比べると多すぎるので、次の2つに分ける。
//   - EqualFold で等しい組は同じキーになる: 1文字ずつ SimpleFold でたどれる相手だけを見れば足りる
//   - 同じキーになる組は EqualFold で等しい: キーごとに集めた文字の中だけを見れば足りる
func TestTagNameFoldKey_AgreesWithEqualFoldForEveryRune(t *testing.T) {
	runesByKey := map[string][]rune{}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		key := tagNameFoldKey(string(r))
		runesByKey[key] = append(runesByKey[key], r)
		for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
			if got := tagNameFoldKey(string(folded)); got != key {
				t.Errorf("%U と %U は EqualFold で等しいのに、キーが違う: %q %q", r, folded, key, got)
			}
		}
	}
	for key, runes := range runesByKey {
		for _, r := range runes[1:] {
			if !strings.EqualFold(string(runes[0]), string(r)) {
				t.Errorf("%U と %U は EqualFold で等しくないのに、キーが同じ: %q", runes[0], r, key)
			}
		}
	}
}

// foldTestTexts は、EqualFold と ToLower が食い違う文字・正しくない UTF-8・長さの変わる文字を含む文字列。
var foldTestTexts = []string{
	"", "TagA", "taga", "TAGA", "tagb", "tag a", "ＴａｇＡ", "ｔａｇａ", "タグ", "タグA", "タグa", "ﾀｸﾞ",
	"k", "K", "\u212a", "s", "S", "ſ", "σ", "ς", "Σ", "ß", "ẞ", "ss", "SS", "İ", "i", "I", "ı", "i̇",
	"Ǆ", "ǅ", "ǆ", "é", "É", "e\u0301", "😀", "\ufffd", "\xff", "\xfe", "\xff\xfe", "a\xff", "A\xfe", "\xe3\x82", "\xe3\x82\xff",
	"no tags", "NO TAGS", "00000000-0000-0000-0000-00000000000a", "00000000-0000-0000-0000-00000000000A",
}

func TestTagNameFoldKey_AgreesWithEqualFoldForTexts(t *testing.T) {
	for _, a := range foldTestTexts {
		for _, b := range foldTestTexts {
			want := strings.EqualFold(a, b)
			if got := tagNameFoldKey(a) == tagNameFoldKey(b); got != want {
				t.Errorf("%q と %q: キーが同じか = %v, EqualFold = %v", a, b, got, want)
			}
		}
	}
}

// matchesByEqualFold は、置き換える前の判定（名前を1つずつ EqualFold で比べる）。
func matchesByEqualFold(names []string, tag reps.TagRef) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return strings.EqualFold(name, tag.Tag) || strings.EqualFold(name, tag.ID)
	})
}

func TestTagNameMatcher_AgreesWithEqualFold(t *testing.T) {
	nameSets := [][]string{nil, {}, {""}, foldTestTexts}
	for _, name := range foldTestTexts {
		nameSets = append(nameSets, []string{name}, []string{"other", name})
	}
	for _, names := range nameSets {
		matcher := newTagNameMatcher(names)
		for _, tagName := range foldTestTexts {
			for _, id := range foldTestTexts {
				tag := reps.TagRef{ID: id, Tag: tagName}
				want := matchesByEqualFold(names, tag)
				// 2回目は覚えた結果を使うので、両方確かめる
				for range 2 {
					if got := matcher.matches(tag); got != want {
						t.Fatalf("names=%q tag=%q id=%q: matches = %v, want %v", names, tagName, id, got, want)
					}
				}
			}
		}
	}
}

func TestGroupTagNamesByFoldKey_KeepsNamesThatDifferOnlyInCase(t *testing.T) {
	grouped := groupTagNamesByFoldKey([]string{"TagA", "TagB", "taga"})
	if got := grouped[tagNameFoldKey("TAGA")]; !slices.Equal(got, []string{"TagA", "taga"}) {
		t.Errorf("TAGA と等しい名前 = %q, want [TagA taga]", got)
	}
	if got := grouped[tagNameFoldKey("tagb")]; !slices.Equal(got, []string{"TagB"}) {
		t.Errorf("tagb と等しい名前 = %q, want [TagB]", got)
	}
}

// 全タグの名前の比較にかかる時間を、置き換える前の方法と比べる。
// go test ./gkill/api/ -run '^$' -bench TagNameMatcher -benchmem
func BenchmarkTagNameMatcher(b *testing.B) {
	const tagCount = 20000
	for _, nameCount := range []int{40, 400} {
		names := make([]string, nameCount)
		for i := range names {
			names[i] = fmt.Sprintf("タグ%03d", i)
		}
		tags := make([]reps.TagRef, tagCount)
		for i := range tags {
			tags[i] = reps.TagRef{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), Tag: names[i%nameCount]}
		}
		b.Run(fmt.Sprintf("名前%d個/EqualFold", nameCount), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, tag := range tags {
					matchesByEqualFold(names, tag)
				}
			}
		})
		b.Run(fmt.Sprintf("名前%d個/map", nameCount), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				matcher := newTagNameMatcher(names)
				for _, tag := range tags {
					matcher.matches(tag)
				}
			}
		})
	}
}
