package reps

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"iter"
	"sync"
	"time"
)

// writeThroughDuringRebuild は、キャッシュ表を作り直しているあいだに AddXxxInfo が足した行を覚えておく。
//
// キャッシュ rep の UpdateCache は「元の DB を全件読む（ロックの外）→ 表と比べる → ロックを取って、違う行か全行を書く」
// の順に進む。読み終わってからロックを取るまでに保存された記録は、読んだ行に入っていないので、そのまま書くと
// 足した行が消されて、次の更新まで一覧に出なくなる。元の DB を読むあいだもロックを持てば起きないが、
// そのあいだ全種類の検索が止まるので、足された行を覚えておいて入れ直しに足す。
//
// 使い方（キャッシュ rep の UpdateCache と AddXxxInfo）:
//   - 元の DB を読み始める前に defer x.duringRebuild.begin()() を呼ぶ（途中で失敗しても必ず終わりにする）
//   - 読んだ行は withAdded に通して cacheTable.update に渡す（cache_table.go）。足された行があれば、違う行だけを書くのをやめ、
//     書き込みロックを取った後にもう一度 merge して、全行を入れ直す
//   - ファイルの記録（IDF）だけは、件数が多いので全行を持たない。全行を入れ直すときは、ロックを取った後に元の DB を読み直し、
//     そこに無かった行だけを withUnreadAdded で足す（元の DB のローカルコピーを読む rep では、読み直しても入っていない）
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

// cacheRowVersion は、キャッシュ表の中で同じバージョンとみなす行のキー（更新時刻は、キャッシュ表と同じ秒単位）。
type cacheRowVersion struct {
	id             string
	updateTimeUnix int64
}

func cacheRowVersionOf(id string, updateTime time.Time) cacheRowVersion {
	return cacheRowVersion{id: id, updateTimeUnix: updateTime.Unix()}
}

// latestAdded は、作り直し中に足された行を足された順に返す。同じバージョンの行は、後から足された内容を1行だけ残す。
// indexes は、バージョンから added の位置を引く表。
func (w *writeThroughDuringRebuild[T]) latestAdded(versionOf func(T) (id string, updateTime time.Time)) (added []T, indexes map[cacheRowVersion]int) {
	w.m.Lock()
	defer w.m.Unlock()
	indexes = make(map[cacheRowVersion]int, len(w.added))
	for _, row := range w.added {
		version := cacheRowVersionOf(versionOf(row))
		if index, exist := indexes[version]; exist {
			added[index] = row
			continue
		}
		indexes[version] = len(added)
		added = append(added, row)
	}
	return added, indexes
}

// hasAdded は、作り直し中に足された行があるかを返す。
func (w *writeThroughDuringRebuild[T]) hasAdded() bool {
	w.m.Lock()
	defer w.m.Unlock()
	return len(w.added) != 0
}

// withAdded は、元の DB から読んだ rows に、作り直し中に足された行を加えて順に返す。足された行は、読み始めるときに merge で加える。
func (w *writeThroughDuringRebuild[T]) withAdded(rows []T, versionOf func(T) (id string, updateTime time.Time)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for _, row := range w.merge(rows, versionOf) {
			if !yield(row, nil) {
				return
			}
		}
	}
}

// merge は、元の DB から読んだ rows に、作り直し中に足された行を加えたものを返す。
//
// ID と更新時刻（キャッシュ表と同じ秒単位）が同じ行は、あとから足された側を1行だけ残す。
// 読んだ側は、足された行と同じ内容か、それより前の内容なので、捨ててよい。
// 足された行が無ければ rows をそのまま返す。
func (w *writeThroughDuringRebuild[T]) merge(rows []T, versionOf func(T) (id string, updateTime time.Time)) []T {
	added, addedIndexes := w.latestAdded(versionOf)
	if len(added) == 0 {
		return rows
	}
	merged := make([]T, 0, len(rows)+len(added))
	for _, row := range rows {
		if _, exist := addedIndexes[cacheRowVersionOf(versionOf(row))]; !exist {
			merged = append(merged, row)
		}
	}
	return append(merged, added...)
}

// withUnreadAdded は、rows を順に返した後、作り直し中に足された行のうち、同じバージョンの行が rows に無かったものを返す。
// withAdded と違い、読んだ側の行は除かず、全部の行を1つのスライスに持たない。
func (w *writeThroughDuringRebuild[T]) withUnreadAdded(rows iter.Seq2[T, error], versionOf func(T) (id string, updateTime time.Time)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		added, unreadIndexes := w.latestAdded(versionOf)
		for row, err := range rows {
			if !yield(row, err) || err != nil {
				return
			}
			if len(unreadIndexes) != 0 {
				delete(unreadIndexes, cacheRowVersionOf(versionOf(row)))
			}
		}
		for _, row := range added {
			if _, isUnread := unreadIndexes[cacheRowVersionOf(versionOf(row))]; isUnread && !yield(row, nil) {
				return
			}
		}
	}
}
