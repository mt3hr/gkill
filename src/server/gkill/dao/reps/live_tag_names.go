package reps

// タグ名の一覧を、全部のタグを読まずに作る処理。
//
// 一覧に要るのは「その名前の、消していないタグが1つでもあるか」だけなので、名前ごとに索引で引き、
// 1つ見つかったら次の名前へ進む。画面を開くたびに呼ばれるので、タグの数に応じて待たせない。
// 理由と数値は documents/adr/0112-tag-vocabulary-drops-dead-targets.md の追記。

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// firstLiveTagRead は、1つの名前について最初に読むタグの数。普通は1件目で決まるので小さくする。
	firstLiveTagRead = 4
	// liveTagReadGrowth は、決まらなかったときに、読む数を何倍にするか。
	// 付いた記録が全部消されている名前では、その名前のタグを最後まで読む。
	liveTagReadGrowth = 8
)

// liveTagNamesFinder は、タグ名を索引や map で調べられる rep が実装する任意インタフェースです。
type liveTagNamesFinder interface {
	latestTagRefLookup
	// liveTagNames は、isLive が true を返すタグが1つでもある名前を、重複なしで返します。
	// isLive に渡すのは、この rep で最新で、消されていないタグです（同じ秒に2つのバージョンがあるときの選び方は latestTagRefLookup と同じ）。
	// 1つの名前につき、true が返ったらそれ以上は渡しません（同じタグを2度渡すことはあります）。ロックを持たずに呼びます。
	liveTagNames(ctx context.Context, isLive func(ref TagRef) (bool, error)) ([]string, error)
}

var (
	_ liveTagNamesFinder = (*tagRepositoryCachedSQLite3Impl)(nil)
	_ liveTagNamesFinder = (*pluginTagRepositoryImpl)(nil)
)

// liveTagNames は、付け先が isCounted を満たす、消していないタグの名前を、重複なしで名前の順に返します。
// 新旧の決め方と削除済みの扱いは latestTagRefs と同じです。
func (t TagRepositories) liveTagNames(ctx context.Context, isCounted func(targetID string) bool) ([]string, error) {
	names := []string{}
	finders, ok := t.liveTagNamesFinders()
	if !ok {
		refs, err := t.latestTagRefs(ctx)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			if isCounted(ref.TargetID) {
				names = append(names, ref.Tag)
			}
		}
	}
	for i, finder := range finders {
		found, err := finder.liveTagNames(ctx, func(ref TagRef) (bool, error) {
			if !isCounted(ref.TargetID) {
				return false, nil
			}
			return isLatestTagRefInAll(ctx, finders, i, ref)
		})
		if err != nil {
			return nil, fmt.Errorf("error at find live tag names: %w", err)
		}
		names = append(names, found...)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (t TagRepositories) liveTagNamesFinders() ([]liveTagNamesFinder, bool) {
	finders := make([]liveTagNamesFinder, 0, len(t))
	for _, rep := range t {
		finder, ok := rep.(liveTagNamesFinder)
		if !ok {
			return nil, false
		}
		finders = append(finders, finder)
	}
	return finders, true
}

// isLatestTagRefInAll は、finders[index] で最新の ref が、全 rep を通しても最新かを返します。
// 更新時刻が同じなら、先に並んでいる rep のものを最新とします（latestTagRefs と同じ）。
func isLatestTagRefInAll(ctx context.Context, finders []liveTagNamesFinder, index int, ref TagRef) (bool, error) {
	for i, finder := range finders {
		if i == index {
			continue
		}
		others, err := finder.latestTagRefsByIDs(ctx, []string{ref.ID})
		if err != nil {
			return false, err
		}
		for _, other := range others {
			if other.UpdateTime.After(ref.UpdateTime) || (i < index && other.UpdateTime.Equal(ref.UpdateTime)) {
				return false, nil
			}
		}
	}
	return true, nil
}

// latestTagRefsNamedSQL は、キャッシュのタグ表から、その名前の最新で消していないタグを、件数を限って引く SQL。
// LOWER(TAG) は索引の式と同じにする（少しでも違うと、エラーも出ずに全行を調べる形になる。live_tag_names_test.go が確かめる）。
func latestTagRefsNamedSQL(dbName string) string {
	return `
SELECT
  ID,
  TARGET_ID,
  UPDATE_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(dbName) + ` AS TAG1
WHERE LOWER(TAG) = LOWER(?)
  AND TAG = ?
  AND IS_DELETED = 0` + isLatestTagVersionSQL(dbName) + `
LIMIT ?
`
}

// liveTagNames は liveTagNamesFinder の実装です。
func (t *tagRepositoryCachedSQLite3Impl) liveTagNames(ctx context.Context, isLive func(ref TagRef) (bool, error)) ([]string, error) {
	// 前のバージョンだけにある名前も混ざる。下で1つずつ確かめる
	candidates, err := t.allVersionTagNames(ctx)
	if err != nil {
		return nil, err
	}

	query := latestTagRefsNamedSQL(t.dbName)
	gkill_log.LogSQL(ctx, query)
	stmt, err := t.cachedDB.PrepareContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error at prepare latest tag refs by name: %w", err)
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	// ロックは読むあいだだけ取る。isLive がほかの rep やアドレス表のロックを取るので、持ったまま呼ぶと互いに待って止まりうる
	read := func(name string, limit int) ([]TagRef, error) {
		t.m.RLock()
		defer t.m.RUnlock()
		rows, err := stmt.QueryContext(ctx, name, name, limit)
		if err != nil {
			return nil, fmt.Errorf("error at select latest tag refs by name from TAG: %w", err)
		}
		defer func() {
			err := rows.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
			}
		}()
		refs := []TagRef{}
		for rows.Next() {
			ref, updateTimeUnix := TagRef{Tag: name}, int64(0)
			if err := rows.Scan(&ref.ID, &ref.TargetID, &updateTimeUnix); err != nil {
				return nil, fmt.Errorf("error at read rows at find latest tag refs by name: %w", err)
			}
			ref.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			refs = append(refs, ref)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("error at iterate rows: %w", err)
		}
		return refs, nil
	}
	hasLive := func(name string) (bool, error) {
		// 続きからではなく先頭から読み直す。読む合間に表が入れ直されても、飛ばす行が出ない
		for limit := firstLiveTagRead; ; limit *= liveTagReadGrowth {
			refs, err := read(name, limit)
			if err != nil {
				return false, err
			}
			for _, ref := range refs {
				if live, err := isLive(ref); err != nil || live {
					return live, err
				}
			}
			if len(refs) < limit {
				return false, nil
			}
		}
	}

	names := []string{}
	for _, name := range candidates {
		live, err := hasLive(name)
		if err != nil {
			return nil, err
		}
		if live {
			names = append(names, name)
		}
	}
	return names, nil
}

// allVersionTagNames は、表にある名前を、古いバージョンや削除済みのものも含めて重複なしで返します。
func (t *tagRepositoryCachedSQLite3Impl) allVersionTagNames(ctx context.Context) ([]string, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	query := `SELECT DISTINCT TAG FROM ` + sqlite3impl.QuoteIdent(t.dbName)
	gkill_log.LogSQL(ctx, query)
	rows, err := t.cachedDB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error at select distinct tag names from TAG: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()
	names := []string{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("error at read rows at select distinct tag names: %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows: %w", err)
	}
	return names, nil
}

// liveTagNames は liveTagNamesFinder の実装です。プラグインのタグは、もうメモリにある。
func (p *pluginTagRepositoryImpl) liveTagNames(ctx context.Context, isLive func(ref TagRef) (bool, error)) ([]string, error) {
	isFound := map[string]bool{}
	names := []string{}
	for _, tag := range p.index.Ensure(ctx).tagsByID {
		if tag.IsDeleted || isFound[tag.Tag] {
			continue
		}
		live, err := isLive(tagRefsOf([]Tag{tag})[0])
		if err != nil {
			return nil, err
		}
		if live {
			isFound[tag.Tag] = true
			names = append(names, tag.Tag)
		}
	}
	return names, nil
}
