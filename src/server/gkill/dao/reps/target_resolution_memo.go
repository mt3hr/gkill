package reps

// 委譲クエリの正規化を却下した理由（絞り込みが働かなくなり結果が変わる）:
// documents/adr/0107-memoize-rekyou-target-resolution.md

// ReKyou/MiReKyou のワード委譲（ターゲット解決）。
//
// ReKyou も MiReKyou もタイトルを持たないので、ワード検索を
// ターゲットKyouを持つ実データrepへ委譲する。この委譲は入れ子になっている。
//
//	ReKyou   → 実データrep + MiReKyou   (MiReKyouはさらに実データrepへ)
//	MiReKyou → 実データrep
//
// 実データrepへの委譲は、利用者の条件のコピーに IDs = 参照先ID だけを足して検索する
// （narrowWordQueryToTargetIDs。ADR-0107 の続き）。委譲の結果は「参照先IDが当たったか」の
// 一致判定にしか使わないのに、以前は利用者の条件のまま実データrep全部（プラグインの stdio 込み）を
// もう一度順に検索していた。リポストが0件でも走っていた。
// 絞るのは IDs だけで、期間・語・除外語・WordsSkipIDMatch はそのまま渡すので、
// 参照先1件ごとに一致するかどうかは今までと同じ（IDs は委譲先でも共通部分を取る絞り込み）。
//
// MiReKyou ぶん（ReKyou → MiReKyou）は絞らない。IDs を MiReKyou のIDに絞って渡すと、
// MiReKyou がさらに実データrepへ委譲するときにその IDs が積で掛かり、
// MiReKyou の参照先（実データのID）が全部除外される。こちらは利用者の条件のまま、
// 同じ検索の中で1回にまとめるメモ（ADR-0107）を使う。
//
// メモを GkillRepositories に持たせるとリクエストをまたいで古い結果を返すので、
// contextに載せてリクエストごとに捨てる。
// query に載せないのは、repがqueryを書き換えてはいけないという決まりが
// shared_find_query_mutation_test.go で確かめられているため（絞った条件もコピーに作る）。

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// targetResolutionScope はワード委譲検索の対象rep集合を表す。
//
// ReKyou の委譲先は「data + miRekyou」で
// (collectNonReKyouRepositories がその形になっている)、
// MiReKyou の委譲先は「data」のみ。
// data ぶんは参照先IDに絞って呼び出しごとに引き（メモしない）、
// miRekyou ぶんだけを利用者の条件のままメモする。
type targetResolutionScope string

const (
	// targetResolutionScopeMiReKyou はMiReKyou repのみ。
	targetResolutionScopeMiReKyou targetResolutionScope = "mirekyou"
)

type targetResolutionMemoKeyType struct{}

var targetResolutionMemoContextKey = targetResolutionMemoKeyType{}

// wordMatchMemoKey は同じ解決とみなす条件。
// query はポインタで比較する。委譲先には呼び出し元の query が
// そのまま渡るので、同一検索の中では同じポインタになる。
type wordMatchMemoKey struct {
	scope targetResolutionScope
	query *find.FindQuery
}

type wordMatchMemoEntry struct {
	once sync.Once
	ids  map[string]bool
	err  error
}

type targetResolutionMemo struct {
	m           sync.Mutex
	wordMatches map[wordMatchMemoKey]*wordMatchMemoEntry
}

// WithTargetResolutionMemo は1検索ぶんのターゲット解決メモをcontextに載せる。
// すでに載っている場合はそのまま返す。
func WithTargetResolutionMemo(ctx context.Context) context.Context {
	if ctx.Value(targetResolutionMemoContextKey) != nil {
		return ctx
	}
	return context.WithValue(ctx, targetResolutionMemoContextKey, &targetResolutionMemo{
		wordMatches: map[wordMatchMemoKey]*wordMatchMemoEntry{},
	})
}

func targetResolutionMemoFrom(ctx context.Context) *targetResolutionMemo {
	memo, _ := ctx.Value(targetResolutionMemoContextKey).(*targetResolutionMemo)
	return memo
}

// resolveWordMatchTargetIDs はワード委譲検索にヒットしたKyouのID集合を返す。
// contextにメモがあれば、同じ scope と query の組はリクエスト内で1回しか検索しない。
// メモが無ければ今までどおりその場で検索する(repを直接呼び出す経路や単体テスト)。
//
// 返すmapはメモと共有しているので、呼び出し側は書き換えてはいけない。
func resolveWordMatchTargetIDs(ctx context.Context, scope targetResolutionScope, reps Repositories, query *find.FindQuery) (map[string]bool, error) {
	memo := targetResolutionMemoFrom(ctx)
	if memo == nil {
		return findWordMatchTargetIDs(ctx, reps, query)
	}

	key := wordMatchMemoKey{scope: scope, query: query}
	memo.m.Lock()
	entry, exist := memo.wordMatches[key]
	if !exist {
		entry = &wordMatchMemoEntry{}
		memo.wordMatches[key] = entry
	}
	memo.m.Unlock()

	// 解決中はメモのロックを持たない。
	// miRekyou の解決（MiReKyou の FindKyous）から先は実データrepへの絞った委譲だけで、
	// メモを通らずReKyouにも戻らないので、同じ once を再入することはない
	// (ReKyou→MiReKyou→ReKyou→… の無限再帰を防いでいるrep集合の非対称と同じ理由)。
	entry.once.Do(func() {
		entry.ids, entry.err = findWordMatchTargetIDs(ctx, reps, query)
	})
	return entry.ids, entry.err
}

func findWordMatchTargetIDs(ctx context.Context, reps Repositories, query *find.FindQuery) (map[string]bool, error) {
	matchKyousMap, err := reps.FindKyousSequential(ctx, query)
	if err != nil {
		err = fmt.Errorf("error at find kyous for word filter: %w", err)
		return nil, err
	}
	targetIDs := map[string]bool{}
	for _, kyous := range matchKyousMap {
		for _, kyou := range kyous {
			targetIDs[kyou.ID] = true
		}
	}
	return targetIDs, nil
}

// narrowWordQueryToTargetIDs は委譲検索の条件を、参照先IDだけを検索するコピーにして返す。
//
// targetIDs は委譲元（ReKyou / MiReKyou）の候補行が指す参照先ID。
// 利用者が IDs を指定していれば共通部分を取る（委譲先でも IDs は共通部分で絞られていたので、一致するかどうかは変わらない）。
// 絞った結果が0件なら nil を返す。委譲は要らず、どれも一致しない。
// 4000件を超える IDs は Repositories.findKyous がチャンクに分けて引く。
func narrowWordQueryToTargetIDs(query *find.FindQuery, targetIDs map[string]struct{}) *find.FindQuery {
	ids := make([]string, 0, len(targetIDs))
	if query.IDs == nil {
		for id := range targetIDs {
			ids = append(ids, id)
		}
	} else {
		seen := make(map[string]struct{}, len(query.IDs))
		for _, id := range query.IDs {
			if _, isTarget := targetIDs[id]; !isTarget {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// 並びは結果に影響しないが、ログと SQL を実行ごとに同じ形にしておく
	slices.Sort(ids)
	narrowed := *query
	narrowed.IDs = ids
	return &narrowed
}

// findNarrowedWordMatchTargetIDs は参照先IDに絞った委譲検索で、語に当たった参照先IDの集合を返す。
func findNarrowedWordMatchTargetIDs(ctx context.Context, dataReps Repositories, query *find.FindQuery, targetIDs map[string]struct{}) (map[string]bool, error) {
	narrowed := narrowWordQueryToTargetIDs(query, targetIDs)
	if narrowed == nil {
		return map[string]bool{}, nil
	}
	return findWordMatchTargetIDs(ctx, dataReps, narrowed)
}

// reKyouCandidateTargetIDs は委譲元の候補になるReKyouの参照先IDを集める。
// rekyouIDs は ReKyou 自身のIDで候補を絞る指定（FindQuery.IDs。nil は絞らない）。
// 候補にならないReKyouの参照先を委譲で検索しても、一致判定に使われないだけで結果は変わらない。
func reKyouCandidateTargetIDs(rekyous []ReKyou, rekyouIDs []string) map[string]struct{} {
	var rekyouIDSet map[string]struct{}
	if rekyouIDs != nil {
		rekyouIDSet = make(map[string]struct{}, len(rekyouIDs))
		for _, id := range rekyouIDs {
			rekyouIDSet[id] = struct{}{}
		}
	}
	targetIDs := make(map[string]struct{}, len(rekyous))
	for _, rekyou := range rekyous {
		if rekyouIDSet != nil {
			if _, ok := rekyouIDSet[rekyou.ID]; !ok {
				continue
			}
		}
		targetIDs[rekyou.TargetID] = struct{}{}
	}
	return targetIDs
}

// resolveReKyouWordMatchTargetIDs はReKyouのワード委譲検索の結果を返す。
//
// ReKyouの委譲先は「実データrep + MiReKyou」。実データrepぶんは参照先IDに絞って引き、
// MiReKyouぶんは利用者の条件のまま（メモ付きで）引く（絞らない理由はファイル冒頭）。
// FindKyousSequential はrepごとの結果を1つのmapにまとめるだけなので、
// 分けて引いて和をとった結果はまとめて引いた結果と同じになる。
// 参照先が1件も無ければ（未削除のReKyouが0件・IDs 指定と交わらない）どちらも引かない。
func resolveReKyouWordMatchTargetIDs(ctx context.Context, dataReps Repositories, miReKyouReps Repositories, query *find.FindQuery, targetIDs map[string]struct{}) (map[string]bool, error) {
	if len(targetIDs) == 0 {
		return map[string]bool{}, nil
	}
	dataIDs, err := findNarrowedWordMatchTargetIDs(ctx, dataReps, query, targetIDs)
	if err != nil {
		return nil, err
	}
	miReKyouIDs, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, query)
	if err != nil {
		return nil, err
	}

	// メモが持っているmapを書き換えないよう、和は新しいmapに作る
	matchIDs := make(map[string]bool, len(dataIDs)+len(miReKyouIDs))
	for id := range dataIDs {
		matchIDs[id] = true
	}
	for id := range miReKyouIDs {
		matchIDs[id] = true
	}
	return matchIDs, nil
}

// resolveMiReKyouWordMatchTargetIDs はMiReKyouのワード委譲検索の結果を返す。
// 委譲先は実データrepのみで、参照先IDに絞って引く。
func resolveMiReKyouWordMatchTargetIDs(ctx context.Context, dataReps Repositories, query *find.FindQuery, targetIDs map[string]struct{}) (map[string]bool, error) {
	return findNarrowedWordMatchTargetIDs(ctx, dataReps, query, targetIDs)
}

// isWordFilterEnabled は、語か除外語が1つでもあるか（判定しないと答えが決まらないか）を返す。
// ReKyou/MiReKyouの3実装のワード委譲検索と、git・プラグインの索引を1行ずつ調べる検索で使う
// （IDF は idfKyouMatchesWords が、小文字にした語の一覧の長さで同じ判定をする）。
// 「語の欄を使っているか」を見る FindQuery.HasWordFilter とは違う（あちらは空の一覧でも true）。
func isWordFilterEnabled(query *find.FindQuery) bool {
	return len(query.Words) > 0 || len(query.NotWords) > 0
}
