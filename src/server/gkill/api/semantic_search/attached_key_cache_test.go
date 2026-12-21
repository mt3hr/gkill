package semantic_search

import (
	"fmt"
	"strings"
	"testing"
	"unsafe"
)

// 付随テキストの文のキーは、覚えた値でも計算し直した値と同じで、直した文には直した文のキーが返る
func TestAttachedKeyLocked_SameAsKeyOfText(t *testing.T) {
	s := &userState{}
	for _, text := range []string{"旅の思い出", "仕事の記録", "旅の思い出", ""} {
		if got, want := s.attachedKeyLocked(text), keyOfText(text); got != want {
			t.Errorf("attachedKeyLocked(%q) = %v, want %v", text, got, want)
		}
	}
	if len(s.attachedKeys) != 3 {
		t.Errorf("覚えた文の数 = %d, want 3（同じ文は1つ）", len(s.attachedKeys))
	}
}

// 2回目は計算し直さず、覚えた値を使う（検索のたびに読み直す新しい文字列でも、中身が同じなら当たる）
func TestAttachedKeyLocked_ReusesRememberedKey(t *testing.T) {
	s := &userState{}
	first := strings.Clone("旅の思い出")
	s.attachedKeyLocked(first)
	// 覚えた値を書き換えておき、それが返れば計算し直していない
	marker := keyOfText("覚えた値の目印")
	s.attachedKeys[first] = marker
	second := strings.Clone("旅の思い出")
	if unsafe.StringData(first) == unsafe.StringData(second) {
		t.Fatal("前提: Clone した2つの文字列は別のバイト列のはず")
	}
	if got := s.attachedKeyLocked(second); got != marker {
		t.Errorf("中身が同じ文で、覚えた値が使われていない")
	}
}

// 覚えた文が今の付随テキストの数の倍を超えたら全部忘れる（直された・消された文がたまり続けない）
func TestForgetUnusedAttachedKeysLocked(t *testing.T) {
	s := &userState{}
	for i := range 100 {
		s.attachedKeyLocked(fmt.Sprintf("文%d", i))
	}
	s.forgetUnusedAttachedKeysLocked(50)
	if len(s.attachedKeys) != 100 {
		t.Errorf("倍＋64 以下なら忘れないはず: %d", len(s.attachedKeys))
	}
	s.forgetUnusedAttachedKeysLocked(10)
	if s.attachedKeys != nil {
		t.Errorf("倍＋64 を超えたら忘れるはず: %d", len(s.attachedKeys))
	}
	if got, want := s.attachedKeyLocked("文1"), keyOfText("文1"); got != want {
		t.Errorf("忘れた後も正しいキーが返るはず")
	}
}

// 覚えた値を使うと、文のコピーとハッシュの計算が要らなくなる
func BenchmarkAttachedKeys(b *testing.B) {
	texts := make([]string, 1000)
	for i := range texts {
		texts[i] = strings.Repeat(fmt.Sprintf("付随テキスト%d ", i), 20)
	}
	b.Run("keyOfText", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for _, text := range texts {
				_ = keyOfText(text)
			}
		}
	})
	b.Run("remembered", func(b *testing.B) {
		s := &userState{}
		for _, text := range texts {
			s.attachedKeyLocked(text)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			for _, text := range texts {
				_ = s.attachedKeyLocked(text)
			}
		}
	})
}
