package semantic_search

import (
	"cmp"
	"context"
	"iter"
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

// ClusterOfRecord は、記録の属する概念。
type ClusterOfRecord struct {
	ID       string
	ParentID string
	Name     string
	// Path は、いちばん上の概念から親までの名前
	Path           []string
	IsUnassigned   bool
	CenterDistance float64
}

// Related は、1つの記録に意味の近い記録と、その記録の属する概念。
type Related struct {
	// Status は ok / disabled / model_unavailable / not_indexed / no_searchable_text
	Status   Status
	Similar  []SimilarRecord
	Clusters []ClusterOfRecord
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
	related := &Related{Similar: []SimilarRecord{}, Clusters: []ClusterOfRecord{}}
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

// maxOwnParts は、元の記録のうち比べるのに使う部分の数。多い文書は、等間隔に選ぶ。
const maxOwnParts = 32

func (s *userState) findRelated(ctx context.Context, versions map[space]string, targetID string, options RelatedOptions, candidates map[string]candidate, sources textSources, related *Related) error {
	own, scoreOfKey, err := s.relatedScores(ctx, versions, targetID, candidates, sources, related)
	if err != nil || len(own) == 0 {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return err
	}
	return s.selectRelated(ctx, own, scoreOfKey, targetID, options, candidates, sources, related)
}

// relatedScores は、元の記録と、candidates の中の文と画像の近さを全部計算する。元の記録の属する概念も調べる。
//
// 元が長い文書だと計算に何秒もかかることがあるので、計算の間はロックを持たない。
func (s *userState) relatedScores(ctx context.Context, versions map[space]string, targetID string, candidates map[string]candidate, sources textSources, related *Related) (map[space][][]float32, map[space]map[textKey]float64, error) {
	own := map[space][][]float32{}
	stores, keys := map[space]*vectorStore{}, map[space][]textKey{}
	collect := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.collectRelatedKeys(ctx, versions, targetID, candidates, sources, related, own, stores, keys); err != nil {
			return err
		}
		for sp := range own {
			stores[sp] = stores[sp].snapshot()
		}
		return nil
	}
	if err := collect(); err != nil || len(own) == 0 {
		return nil, nil, err
	}
	scoreOfKey := map[space]map[textKey]float64{spaceText: {}, spaceImage: {}}
	for sp, vectors := range own {
		if len(vectors) > maxOwnParts {
			chosen := make([][]float32, maxOwnParts)
			for i := range chosen {
				chosen[i] = vectors[i*len(vectors)/maxOwnParts]
			}
			vectors = chosen
		}
		scores := make([]float64, len(keys[sp]))
		err := inParallel(ctx, len(scores), 1024, func(from, to int) {
			for i := from; i < to; i++ {
				scores[i] = -1
				for _, vector := range vectors {
					if similarity, exist := stores[sp].similarity(vector, keys[sp][i]); exist {
						scores[i] = max(scores[i], roundScore(similarity))
					}
				}
			}
		})
		if err != nil {
			return nil, nil, err
		}
		for i, key := range keys[sp] {
			scoreOfKey[sp][key] = scores[i]
		}
	}
	return own, scoreOfKey, nil
}

// collectRelatedKeys は、元の記録のベクトル（own）と、比べる相手の文と画像（keys）を集める。mu を持った状態で呼ぶ。
func (s *userState) collectRelatedKeys(ctx context.Context, versions map[space]string, targetID string, candidates map[string]candidate, sources textSources, related *Related, own map[space][][]float32, stores map[space]*vectorStore, keys map[space][]textKey) error {
	if err := s.openFiles(); err != nil {
		return err
	}
	for sp, version := range versions {
		store, err := s.openVectors(sp, version)
		if err != nil {
			return err
		}
		stores[sp] = store
	}

	// own は target の文や画像のベクトル
	ownKeys := map[space]map[textKey]struct{}{spaceText: {}, spaceImage: {}}
	hasUnit := false
	s.eachUnit(targetID, candidates[targetID], sources, func(u unit) {
		if u.segment != nil && u.segment.isFileName() {
			return
		}
		hasUnit = true
		sp := u.target.space()
		if _, isSeen := ownKeys[sp][u.key]; isSeen || stores[sp] == nil {
			return
		}
		ownKeys[sp][u.key] = struct{}{}
		if vector := stores[sp].vector(u.key); vector != nil {
			own[sp] = append(own[sp], vector)
		}
	})
	if len(own) == 0 {
		related.Status = StatusNotIndexed
		if !hasUnit {
			related.Status = StatusNoSearchableText
		}
		return nil
	}
	related.Status = StatusOK
	set, err := s.openClusters(ctx)
	if err != nil {
		return err
	}
	if set != nil {
		related.Clusters = s.clustersOfRecord(set, ownKeys, candidates, sources)
	}

	seen := map[space]map[textKey]struct{}{spaceText: {}, spaceImage: {}}
	for id, c := range candidates {
		s.eachUnit(id, c, sources, func(u unit) {
			sp := u.target.space()
			if _, isSeen := seen[sp][u.key]; isSeen || len(own[sp]) == 0 {
				return
			}
			seen[sp][u.key] = struct{}{}
			keys[sp] = append(keys[sp], u.key)
		})
	}
	return nil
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
	for _, similar := range best {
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
	// 同じ記録が文でも画像でも近ければ、文のほうだけにする（読む文を1つに決めるため）
	seen := map[string]struct{}{}
	related.Similar = slices.DeleteFunc(related.Similar, func(similar SimilarRecord) bool {
		_, isSeen := seen[similar.ID]
		seen[similar.ID] = struct{}{}
		return isSeen
	})
	return nil
}

// clustersOfRecord は、keys の文と画像の属する概念を、件数の多い順に返す。記録から取った名前は、candidates にある語だけを使う。
func (s *userState) clustersOfRecord(set *clusterSet, keys map[space]map[textKey]struct{}, candidates map[string]candidate, sources textSources) []ClusterOfRecord {
	nearest, counts := map[int32]float32{}, map[int32]int{}
	for _, ofSpace := range keys {
		for key := range ofSpace {
			a, isAssigned := set.assigned[key]
			if !isAssigned {
				continue
			}
			a.each(func(leaf int32, distance float32) {
				counts[leaf]++
				if current, exist := nearest[leaf]; !exist || distance < current {
					nearest[leaf] = distance
				}
			})
		}
	}
	if len(counts) > 1 {
		delete(counts, noCluster)
	}
	clusters := []ClusterOfRecord{}
	if len(counts) == 0 {
		return clusters
	}
	visible := map[textKey]struct{}{}
	for id, c := range candidates {
		s.eachUnit(id, c, sources, func(u unit) { visible[u.key] = struct{}{} })
	}
	isVisible := func(key textKey) bool { _, exist := visible[key]; return exist }
	leaves := sortedKeys(counts)
	slices.SortStableFunc(leaves, func(a, b int32) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(nearest[a], nearest[b]))
	})
	for _, leaf := range leaves[:min(len(leaves), maxClustersPerRecord)] {
		cluster := ClusterOfRecord{ID: set.idOf(leaf), CenterDistance: roundScore(nearest[leaf]), IsUnassigned: leaf == noCluster, Path: []string{}}
		if leaf != noCluster {
			cluster.Name = set.nameOf(leaf, isVisible)
			for _, ancestor := range set.ancestorsOf(leaf) {
				cluster.ParentID = set.idOf(ancestor)
				cluster.Path = append(cluster.Path, set.nameOf(ancestor, isVisible))
			}
		}
		clusters = append(clusters, cluster)
	}
	return clusters
}

const (
	// maxClustersPerRecord は1つの記録について返す概念の数（長い文書は多くの概念にまたがる）
	maxClustersPerRecord = 5
)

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
