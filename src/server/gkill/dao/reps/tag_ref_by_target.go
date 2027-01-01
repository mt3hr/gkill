package reps

// 決まった記録に付いたタグだけを、付け先の索引で読む処理。
//
// 画面の初期条件は「タグなし」と全部のタグ名を並べるので、1日分の検索でも毎回すべてのタグを読んでいた（tag_ref.go）。
// 期間などで残った記録が決まってから読めば、その記録に付いたタグだけで足りる。
// 理由と数値は documents/adr/0138-narrow-tags-and-main-search-by-each-other.md。

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// tagRowsPerTargetLookup は、付け先1件を索引で引く手間が、タグを全部読むときの何行分に当たるか。
// ベンチ（BenchmarkTagReadOfTargets）では2〜3行分なので、境目の近くで遅くならないよう大きめにしてある。
const tagRowsPerTargetLookup = 4

// latestTagRefLookup は、付け先とタグの ID のどちらからでもタグを引ける rep が実装する任意インタフェースです。
//
// どちらの関数も、1つの ID につき、その rep の FindLatestTagRefs が最初に返すものと同じ1件だけを返します
// （同じ秒に2つのバージョンがあると FindLatestTagRefs は両方を返し、受け取る側は先に来たほうを残す）。
// 削除済みのバージョンも返します。理由は FindLatestTagRefs と同じです。
type latestTagRefLookup interface {
	// approximateTagRowCount はタグの行数の目安を返します。読み方を選ぶためだけに使うので、正確でなくてもかまいません。
	approximateTagRowCount(ctx context.Context) (int, error)
	// latestTagRefsByTargetIDs は、最新のバージョンの付け先が targetIDs のどれかであるタグを返します。
	latestTagRefsByTargetIDs(ctx context.Context, targetIDs []string) ([]TagRef, error)
	// latestTagRefsByIDs は、ID が ids のどれかであるタグを返します。
	latestTagRefsByIDs(ctx context.Context, ids []string) ([]TagRef, error)
}

var (
	_ latestTagRefLookup = (*tagRepositoryCachedSQLite3Impl)(nil)
	_ latestTagRefLookup = (*pluginTagRepositoryImpl)(nil)
)

// CanLookUpByTarget は、FindLatestTagRefsOfTargets を使えるかを返します。
// 1つでも付け先から引けない rep（キャッシュを使わない設定の rep）があれば false です。
func (t TagRepositories) CanLookUpByTarget() bool {
	_, ok := t.latestTagRefLookups()
	return ok
}

func (t TagRepositories) latestTagRefLookups() ([]latestTagRefLookup, bool) {
	lookups := make([]latestTagRefLookup, 0, len(t))
	for _, rep := range t {
		lookup, ok := rep.(latestTagRefLookup)
		if !ok {
			return nil, false
		}
		lookups = append(lookups, lookup)
	}
	return lookups, true
}

// FindLatestTagRefsOfTargets は、targetIDs の記録に付いたタグを、全部のタグを読まずに集めます。
//
// 全 rep の FindLatestTagRefs の結果を、付け先が targetIDs のタグについてだけ抜き出したものと同じ答えになります
// （rep をまたいで最新版を決めるのは、どちらも受け取る側）。最新版を決めるのに要るので、付け先が targetIDs に無いものも混ざります。
//
// 記録の数がタグの行数に比べて多く、全部読むほうが速いときは、何も読まずに false を返します。
func (t TagRepositories) FindLatestTagRefsOfTargets(ctx context.Context, targetIDs []string) ([]TagRef, bool, error) {
	lookups, ok := t.latestTagRefLookups()
	if !ok {
		return nil, false, nil
	}
	if len(targetIDs) == 0 {
		return nil, true, nil
	}
	rowCount := 0
	for _, lookup := range lookups {
		count, err := lookup.approximateTagRowCount(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("error at approximate tag row count: %w", err)
		}
		rowCount += count
	}
	if len(targetIDs)*tagRowsPerTargetLookup > rowCount {
		return nil, false, nil
	}

	refs := []TagRef{}
	foundByLookup := make([]map[string]struct{}, len(lookups))
	for i, lookup := range lookups {
		found, err := lookup.latestTagRefsByTargetIDs(ctx, targetIDs)
		if err != nil {
			return nil, false, fmt.Errorf("error at find latest tag refs by target ids: %w", err)
		}
		foundByLookup[i] = make(map[string]struct{}, len(found))
		for _, ref := range found {
			foundByLookup[i][ref.ID] = struct{}{}
		}
		refs = append(refs, found...)
	}

	// ほかの rep で見つかったタグは、この rep にもっと新しいバージョンがあるかもしれない。
	// 付け先を変えたバージョンは上では見つからないので、ID で聞き直す（しないと、変える前の付け先に付いたままに見える）。
	// 普通は、プラグインが付けたタグのぶんだけ
	foundRefs := refs
	for i, lookup := range lookups {
		missingIDs := []string{}
		for _, ref := range foundRefs {
			if _, exist := foundByLookup[i][ref.ID]; !exist {
				foundByLookup[i][ref.ID] = struct{}{}
				missingIDs = append(missingIDs, ref.ID)
			}
		}
		if len(missingIDs) == 0 {
			continue
		}
		others, err := lookup.latestTagRefsByIDs(ctx, missingIDs)
		if err != nil {
			return nil, false, fmt.Errorf("error at find latest tag refs by ids: %w", err)
		}
		refs = append(refs, others...)
	}
	return refs, true, nil
}

// latestTagRefsInSQL は、キャッシュのタグ表から、columnName（TARGET_ID か ID）が指定の値のどれかで、
// その ID の最新であるタグを引く SQL。1つの ID につき1行だけ返す。
//
// 同じ秒に2つのバージョンがあるときに選ぶ行は、findLatestTagRefs の並び（RELATED_TIME_UNIX の新しい順、同じなら rowid の順）で
// 先に来るほうと同じにする。違うと、読み方によって選ばれる名前が変わる（tag_ref_by_target_test.go が確かめる）。
func latestTagRefsInSQL(dbName string, columnName string, valueCount int) string {
	tableName := sqlite3impl.QuoteIdent(dbName)
	return `
SELECT
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  UPDATE_TIME_UNIX
FROM ` + tableName + ` AS TAG1
WHERE ` + columnName + ` IN (?` + strings.Repeat(", ?", valueCount-1) + `)` + isLatestTagVersionSQL(dbName) + `
`
}

// isLatestTagVersionSQL は、キャッシュのタグ表（別名 TAG1）の行が、その ID の最新であるという条件。1つの ID につき1行だけが当てはまる。
func isLatestTagVersionSQL(dbName string) string {
	tableName := sqlite3impl.QuoteIdent(dbName)
	return `
  AND NOT EXISTS (
    SELECT 1
    FROM ` + tableName + ` AS TAG2
    WHERE TAG2.ID = TAG1.ID
      AND TAG2.UPDATE_TIME_UNIX > TAG1.UPDATE_TIME_UNIX
  )
  AND NOT EXISTS (
    SELECT 1
    FROM ` + tableName + ` AS TAG3
    WHERE TAG3.ID = TAG1.ID
      AND TAG3.UPDATE_TIME_UNIX = TAG1.UPDATE_TIME_UNIX
      AND TAG3.rowid <> TAG1.rowid
      AND (
        TAG3.RELATED_TIME_UNIX > TAG1.RELATED_TIME_UNIX
        OR (TAG3.RELATED_TIME_UNIX = TAG1.RELATED_TIME_UNIX AND TAG3.rowid < TAG1.rowid)
      )
  )`
}

func (t *tagRepositoryCachedSQLite3Impl) latestTagRefsByTargetIDs(ctx context.Context, targetIDs []string) ([]TagRef, error) {
	return t.latestTagRefsIn(ctx, "TARGET_ID", targetIDs)
}

func (t *tagRepositoryCachedSQLite3Impl) latestTagRefsByIDs(ctx context.Context, ids []string) ([]TagRef, error) {
	return t.latestTagRefsIn(ctx, "ID", ids)
}

func (t *tagRepositoryCachedSQLite3Impl) latestTagRefsIn(ctx context.Context, columnName string, values []string) ([]TagRef, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	refs := []TagRef{}
	interner := newRowStringInterner()
	// 値を渡しすぎると SQL の変数の上限を超える（maxIDsPerFindQuery）
	for chunk := range slices.Chunk(values, maxIDsPerFindQuery) {
		queryArgs := make([]any, 0, len(chunk))
		for _, value := range chunk {
			queryArgs = append(queryArgs, value)
		}
		var err error
		refs, err = t.appendTagRefs(ctx, refs, interner, latestTagRefsInSQL(t.dbName, columnName, len(chunk)), queryArgs)
		if err != nil {
			return nil, err
		}
	}
	return refs, nil
}

// appendTagRefs は sql の結果（findLatestTagRefs と同じ5列）を refs に足して返します。呼び出し側が t.m を取っておきます。
func (t *tagRepositoryCachedSQLite3Impl) appendTagRefs(ctx context.Context, refs []TagRef, interner *rowStringInterner, sql string, queryArgs []any) ([]TagRef, error) {
	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := t.cachedDB.QueryContext(ctx, sql, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("error at select latest tag refs from TAG: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ref := TagRef{}
		updateTimeUnix := int64(0)
		if err := rows.Scan(&ref.IsDeleted, &ref.ID, &ref.TargetID, &ref.Tag, &updateTimeUnix); err != nil {
			return nil, fmt.Errorf("error at read rows at find latest tag refs: %w", err)
		}
		// 同じ名前のタグが何行もあるので、名前の文字列を1つにまとめる
		ref.Tag = interner.intern(ref.Tag)
		ref.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows: %w", err)
	}
	return refs, nil
}

// approximateTagRowCount は rowid の最大値を返します。更新で消すのは、元の DB から無くなった行などだけで、
// タグを直しても消しても行は増えるだけなので、行数とほぼ同じです（消した行の分だけ大きくなりえます）。
// COUNT(*) は全部の行を数えるので使いません。
func (t *tagRepositoryCachedSQLite3Impl) approximateTagRowCount(ctx context.Context) (int, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	sql := `SELECT IFNULL(MAX(rowid), 0) FROM ` + sqlite3impl.QuoteIdent(t.dbName)
	gkill_log.LogSQL(ctx, sql)
	count := 0
	if err := t.cachedDB.QueryRowContext(ctx, sql).Scan(&count); err != nil {
		return 0, fmt.Errorf("error at get max rowid from TAG: %w", err)
	}
	return count, nil
}

// プラグインのタグは1つの ID につき1つだけで、付け先からも ID からも map で引ける。

func (p *pluginTagRepositoryImpl) latestTagRefsByTargetIDs(ctx context.Context, targetIDs []string) ([]TagRef, error) {
	snapshot := p.index.Ensure(ctx)
	refs := []TagRef{}
	for _, targetID := range targetIDs {
		refs = append(refs, tagRefsOf(snapshot.tagsByTarget[targetID])...)
	}
	return refs, nil
}

func (p *pluginTagRepositoryImpl) latestTagRefsByIDs(ctx context.Context, ids []string) ([]TagRef, error) {
	snapshot := p.index.Ensure(ctx)
	tags := []Tag{}
	for _, id := range ids {
		if tag, exist := snapshot.tagsByID[id]; exist {
			tags = append(tags, tag)
		}
	}
	return tagRefsOf(tags), nil
}

func (p *pluginTagRepositoryImpl) approximateTagRowCount(ctx context.Context) (int, error) {
	return len(p.index.Ensure(ctx).tagsByID), nil
}
