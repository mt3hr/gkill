package semantic_search

import (
	"cmp"
	"context"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// SimilarRecord は、意味の近い記録。
type SimilarRecord struct {
	ID          string
	DataType    string
	RelatedTime time.Time
	// Target は比べたもの（画像どうしなら image、文どうしなら text か file）
	Target Target
	Score  float64
	// SameTextCount は、同じ文（同じ画像）の記録の数。例として1件だけを返している
	SameTextCount int
	Text          MatchedText
	located       locatedText
}

// Related は、1つの記録に意味の近い記録。
type Related struct {
	// Status は ok / disabled / model_unavailable / not_indexed / no_searchable_text
	Status Status
	// Similar は近い順（文どうし、画像どうしの順）。それぞれ RelatedOptions.Limit 件まで
	Similar []SimilarRecord
	// TotalCount は、Similar に入りきらなかった分も含む数
	TotalCount int
}

// RelatedOptions は探し方。
type RelatedOptions struct {
	MinScore      float64
	ImageMinScore float64
	Limit         int
}

// FindRelated は、target に意味の近い記録を kyous の中から探す。
//
// target の文や画像のベクトルをそのまま使うので、モデルは動かさない。文と画像は、それぞれ同じ種類のものとだけ比べる。
func FindRelated(ctx context.Context, userID string, repositories *reps.GkillRepositories, target *reps.Kyou, options RelatedOptions, kyous iter.Seq[*reps.Kyou]) (*Related, error) {
	related := &Related{Similar: []SimilarRecord{}}
	if !IsEnabled() {
		related.Status = StatusDisabled
		return related, nil
	}
	versions := map[space]string{}
	for _, sp := range spaces {
		if version, isAvailable := modelVersionOf(sp); isAvailable {
			versions[sp] = version
		}
	}
	if len(versions) == 0 {
		related.Status = StatusModelUnavailable
		return related, nil
	}
	candidates := candidatesOf(kyous)
	targetCandidate := candidatesOf(slices.Values([]*reps.Kyou{target}))[target.ID]
	candidates[target.ID] = targetCandidate
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	sources, err := state.resolveTexts(ctx, repositories, candidates)
	if err != nil {
		return nil, err
	}
	if err := state.findRelated(ctx, versions, target.ID, options, candidates, sources, related); err != nil {
		return nil, err
	}
	wanted, dataTypes := map[string]locatedText{}, map[string]string{}
	for _, similar := range related.Similar {
		wanted[similar.ID], dataTypes[similar.ID] = similar.located, similar.DataType
	}
	texts, err := readLocatedTexts(ctx, repositories, wanted, dataTypes)
	if err != nil {
		return nil, err
	}
	for i := range related.Similar {
		related.Similar[i].Text = texts[related.Similar[i].ID]
	}
	return related, nil
}

func (s *userState) findRelated(ctx context.Context, versions map[space]string, targetID string, options RelatedOptions, candidates map[string]candidate, sources textSources, related *Related) error {
	stores, keys := map[space]*vectorStore{}, map[space][]textKey{}
	var own map[space][][]float32
	collect := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		var err error
		own, err = s.collectRelatedKeys(versions, targetID, candidates, sources, related, stores, keys)
		for sp := range own {
			stores[sp] = stores[sp].snapshot()
		}
		return err
	}
	if err := collect(); err != nil || len(own) == 0 {
		return err
	}
	scoreOfKey, err := nearestScores(ctx, own, stores, keys)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return err
	}
	return s.selectRelated(ctx, own, scoreOfKey, targetID, options, candidates, sources, related)
}

// collectRelatedKeys は、元の記録のベクトルを返し、比べる相手の文と画像（keys）を集める。
// mu を持った状態で呼ぶ。
func (s *userState) collectRelatedKeys(versions map[space]string, targetID string, candidates map[string]candidate, sources textSources, related *Related, stores map[space]*vectorStore, keys map[space][]textKey) (map[space][][]float32, error) {
	if err := s.openFiles(); err != nil {
		return nil, err
	}
	for sp, version := range versions {
		store, err := s.openVectors(sp, version)
		if err != nil {
			return nil, err
		}
		stores[sp] = store
	}
	own := s.ownVectorsOf(targetID, candidates[targetID], sources, stores)
	if len(own.vectors) == 0 {
		related.Status = StatusNotIndexed
		if len(own.keys[spaceText])+len(own.keys[spaceImage]) == 0 {
			related.Status = StatusNoSearchableText
		}
		return nil, nil
	}
	related.Status = StatusOK
	maps.Copy(keys, s.distinctKeys(candidates, sources, own.vectors))
	return own.vectors, nil
}

// selectRelated は、計算した近さから、近い記録を選ぶ。mu を持った状態で呼ぶ。
func (s *userState) selectRelated(ctx context.Context, own map[space][][]float32, scoreOfKey map[space]map[textKey]float64, targetID string, options RelatedOptions, candidates map[string]candidate, sources textSources, related *Related) error {
	best := map[textKey]*SimilarRecord{}
	count := 0
	for id, c := range candidates {
		if count++; count%1024 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if id == targetID || sources.textIDOf(id) == sources.textIDOf(targetID) {
			continue
		}
		found := map[space]SimilarRecord{}
		s.eachUnit(id, c, sources, func(u unit) {
			sp := u.target.space()
			if len(own[sp]) == 0 || (u.segment != nil && u.segment.isFileName()) {
				return
			}
			score, isKnown := scoreOfKey[sp][u.key]
			if !isKnown {
				return // 計算している間に増えたもの
			}
			minScore := options.MinScore
			if sp == spaceImage {
				minScore = options.ImageMinScore
			}
			if current, exist := found[sp]; score >= minScore && (!exist || score > current.Score) {
				found[sp] = SimilarRecord{
					ID: id, DataType: c.dataType, RelatedTime: c.relatedTime, Target: u.target, Score: score,
					SameTextCount: 1, located: locatedText{key: u.key, segment: u.segment},
				}
			}
		})
		for _, similar := range found {
			current := best[similar.located.key]
			if current == nil {
				best[similar.located.key] = &similar
				continue
			}
			similar.SameTextCount = current.SameTextCount + 1
			if c := similar.RelatedTime.Compare(current.RelatedTime); c < 0 || (c == 0 && similar.ID > current.ID) {
				current.SameTextCount++
				continue
			}
			*current = similar
		}
	}
	byTarget := map[space][]SimilarRecord{}
	foundIDs := map[string]struct{}{}
	for _, similar := range best {
		foundIDs[similar.ID] = struct{}{}
		sp := similar.Target.space()
		byTarget[sp] = append(byTarget[sp], *similar)
	}
	for _, sp := range spaces {
		records := byTarget[sp]
		slices.SortFunc(records, func(a, b SimilarRecord) int {
			return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.ID, b.ID))
		})
		related.Similar = append(related.Similar, records[:min(len(records), options.Limit)]...)
	}
	related.TotalCount = len(foundIDs)
	// 同じ記録が文でも画像でも近ければ、文のほうだけにする（読む文を1つに決めるため）
	seen := map[string]struct{}{}
	related.Similar = slices.DeleteFunc(related.Similar, func(similar SimilarRecord) bool {
		_, isSeen := seen[similar.ID]
		seen[similar.ID] = struct{}{}
		return isSeen
	})
	return nil
}

// TextsOf は、記録ごとに、中身の分かる文を1つずつ読む（自分の文 → 付いているテキスト → ファイルの中の文の順）。
// 意味検索のモデルが無くても使える。
func TextsOf(ctx context.Context, userID string, repositories *reps.GkillRepositories, kyous []reps.Kyou) (map[string]MatchedText, error) {
	candidates := candidatesOf(func(yield func(*reps.Kyou) bool) {
		for i := range kyous {
			if !yield(&kyous[i]) {
				return
			}
		}
	})
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	sources, err := state.resolveTexts(ctx, repositories, candidates)
	if err != nil {
		return nil, err
	}
	wanted, dataTypes := map[string]locatedText{}, map[string]string{}
	state.mu.Lock()
	err = state.openFiles()
	if err == nil {
		for id, c := range candidates {
			dataTypes[id] = c.dataType
			state.eachUnit(id, c, sources, func(u unit) {
				if _, exist := wanted[id]; !exist && (u.segment == nil || u.segment.excerpt != "") {
					wanted[id] = locatedText{key: u.key, segment: u.segment}
				}
			})
		}
	}
	state.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return readLocatedTexts(ctx, repositories, wanted, dataTypes)
}
