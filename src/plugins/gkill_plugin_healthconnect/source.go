package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// openSources は取り込み元の ZIP を開き、health_connect_export.db のエントリだけを列挙する。
//
// ZIP の名前（「ヘルスコネクト.zip」）は端末の言語で変わるので見ない。中のファイル名で取り込む。
// 返した *sdk.SourceSet は必ず Close すること（エントリを読み終わるまで ZIP を開いたままにする必要がある）。
// lang はスキャンの警告（SourceProblem.Message）の言語。
func openSources(lang string, patterns []string) (*sdk.SourceSet, error) {
	return sdk.OpenSources(lang, patterns, func(entryName string) bool {
		return strings.EqualFold(pathBase(entryName), exportDBName)
	})
}

// pathBase は ZIP 内のパス（区切りは常に "/"）からベース名を取り出す。
func pathBase(entryName string) string {
	if index := strings.LastIndexByte(entryName, '/'); index >= 0 {
		return entryName[index+1:]
	}
	return entryName
}

// snapshotIDOf は書き出し1つの識別子。DB エントリの CRC32 と展開後のサイズ。
//
// SDK の ExportID（ExportIDOf）は使わない。あれは Takeout 以外の名前だとフォルダ単位で世代を決めるので、
// 同じ書き出しを2か所に置くと2つの世代になり、同じ全量を2回読むことになる。
// 中身で決めれば、同じ ZIP が何か所にあっても1つとして1回だけ読む。
func snapshotIDOf(entry sdk.SourceEntry) string {
	return fmt.Sprintf("%08x:%d", entry.CRC32, entry.Size)
}

// snapshotSource は書き出し1つと、それが見つかった場所の一覧。
type snapshotSource struct {
	ID string
	// MtimeUnix はエントリの更新時刻（ZIP に書かれた DB の時刻）。同じ中身が何か所にもあれば最大。
	MtimeUnix int64
	Size      int64
	// Entries は Path の昇順。読むのは先頭の1つだけ。
	Entries []sdk.SourceEntry
}

// groupSnapshots は見つかったエントリを中身ごとにまとめる。エントリ時刻の新しい順。
func groupSnapshots(entries []sdk.SourceEntry) []snapshotSource {
	byID := map[string]*snapshotSource{}
	for _, entry := range entries {
		id := snapshotIDOf(entry)
		snapshot, ok := byID[id]
		if !ok {
			snapshot = &snapshotSource{ID: id, Size: entry.Size}
			byID[id] = snapshot
		}
		snapshot.MtimeUnix = max(snapshot.MtimeUnix, entry.MtimeUnix)
		snapshot.Entries = append(snapshot.Entries, entry)
	}
	snapshots := make([]snapshotSource, 0, len(byID))
	for _, snapshot := range byID {
		slices.SortFunc(snapshot.Entries, func(a, b sdk.SourceEntry) int { return cmp.Compare(a.Path, b.Path) })
		snapshots = append(snapshots, *snapshot)
	}
	slices.SortFunc(snapshots, func(a, b snapshotSource) int {
		if c := cmp.Compare(b.MtimeUnix, a.MtimeUnix); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return snapshots
}
