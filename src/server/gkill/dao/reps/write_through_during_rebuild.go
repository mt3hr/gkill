package reps

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"sync"
	"time"
)

// writeThroughDuringRebuild は、キャッシュ表を作り直しているあいだに AddXxxInfo が足した行を覚えておく。
//
// キャッシュ rep の UpdateCache は「元の DB を全件読む（ロックの外）→ ロックを取る → 全行を消して、読んだ行を入れる」
// の順に進む。読み終わってからロックを取るまでに保存された記録は、読んだ行に入っていないので、
// 足した行が消されたまま、次の更新まで一覧に出なくなる。元の DB を読むあいだもロックを持てば起きないが、
// そのあいだ全種類の検索が止まるので、足された行を覚えておいて入れ直しに足す。
//
// 使い方（キャッシュ rep の UpdateCache と AddXxxInfo）:
//   - 元の DB を読み始める前に defer x.duringRebuild.begin()() を呼ぶ（途中で失敗しても必ず終わりにする）
//   - 書き込みロックを取った直後に、読んだ行を merge に通してから入れ直す
//   - AddXxxInfo は INSERT が成功した直後に、書き込みロックを持ったまま add を呼ぶ
//
// ゼロ値で使える。中のロックは、キャッシュ rep の書き込みロックを持ったまま取ってよい（逆の順では取らない）。
type writeThroughDuringRebuild[T any] struct {
	m sync.Mutex
	// rebuilding は作り直し中の UpdateCache の数。作り直しが重なっても、全部が終わるまで added を捨てない
	rebuilding int
	added      []T
}

// begin は作り直しの始まりを記録し、終わりを記録する関数を返す。
func (w *writeThroughDuringRebuild[T]) begin() (end func()) {
	w.m.Lock()
	defer w.m.Unlock()
	w.rebuilding++
	return func() {
		w.m.Lock()
		defer w.m.Unlock()
		w.rebuilding--
		if w.rebuilding == 0 {
			w.added = nil
		}
	}
}

// add は、作り直し中なら row を覚える。作り直し中でなければ何もしない。
func (w *writeThroughDuringRebuild[T]) add(row T) {
	w.m.Lock()
	defer w.m.Unlock()
	if w.rebuilding > 0 {
		w.added = append(w.added, row)
	}
}

// merge は、元の DB から読んだ rows に、作り直し中に足された行を加えたものを返す。
//
// ID と更新時刻（キャッシュ表と同じ秒単位）が同じ行は、あとから足された側を1行だけ残す。
// 読んだ側は、足された行と同じ内容か、それより前の内容なので、捨ててよい。
// 足された行が無ければ rows をそのまま返す。
func (w *writeThroughDuringRebuild[T]) merge(rows []T, versionOf func(T) (id string, updateTime time.Time)) []T {
	w.m.Lock()
	defer w.m.Unlock()
	if len(w.added) == 0 {
		return rows
	}

	type version struct {
		id             string
		updateTimeUnix int64
	}
	versionKey := func(row T) version {
		id, updateTime := versionOf(row)
		return version{id: id, updateTimeUnix: updateTime.Unix()}
	}

	addedIndexes := make(map[version]int, len(w.added))
	added := make([]T, 0, len(w.added))
	for _, row := range w.added {
		key := versionKey(row)
		if index, exist := addedIndexes[key]; exist {
			added[index] = row
			continue
		}
		addedIndexes[key] = len(added)
		added = append(added, row)
	}

	merged := make([]T, 0, len(rows)+len(added))
	for _, row := range rows {
		if _, exist := addedIndexes[versionKey(row)]; !exist {
			merged = append(merged, row)
		}
	}
	return append(merged, added...)
}
