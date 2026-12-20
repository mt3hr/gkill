package semantic_search

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// 「この記録に似た記録」（FindQuery.SimilarKyouID）。
//
// 起点の記録の、作成済みのベクトルをそのまま使う。検索のときにモデルを読み込まない。
// 経緯と却下案: documents/adr/0126-similar-records-are-a-search-condition.md

const (
	// DefaultSimilarMinScore は、記録の文どうしの近さの下限。
	// 検索文との近さ（DefaultMinScore）とは出方が違うので、別に決める（ADR-0126）。
	DefaultSimilarMinScore = 0.88
	// DefaultSimilarImageMinScore は、画像どうしの近さの下限。
	DefaultSimilarImageMinScore = 0.76
)

const (
	// StatusSimilarKyouNotFound は、起点の記録が見つからない（無い・消した・ID が空）。どれなのかは区別して返さない
	StatusSimilarKyouNotFound Status = "similar_kyou_not_found"
	// StatusSimilarKyouNotIndexed は、起点の記録の、意味検索用のデータがまだ作られていない
	StatusSimilarKyouNotIndexed Status = "similar_kyou_not_indexed"
	// StatusSimilarKyouNotSearchable は、起点の記録に、比べられる文も画像も無い（気分値など）
	StatusSimilarKyouNotSearchable Status = "similar_kyou_not_searchable"
)

// IsNotSearched は、条件を満たせず、記録を調べなかったか（0件でも「近い記録が無い」ではない）。
func (s Status) IsNotSearched() bool {
	switch s {
	case StatusDisabled, StatusModelUnavailable,
		StatusSimilarKyouNotFound, StatusSimilarKyouNotIndexed, StatusSimilarKyouNotSearchable:
		return true
	}
	return false
}

// IsSimilarAvailable は、「似た記録」で探せるか。モデルは要らないが、作成済みのデータが要る。
// 画面を開くたびに聞かれるので、ファイルの先頭だけを見る（s.mu を待たない）。
func IsSimilarAvailable(userID string) bool {
	dir, err := CacheDir(userID)
	return err == nil && len(comparableVersions(dir)) != 0
}

// comparableVersions は、作成済みのベクトルどうしを比べられる空間と、そのモデルのバージョン。
//
// 計算し直さないので、モデルが置いてなくても比べられる。モデルを入れ替えた後は、新しいモデルのデータができるまで比べない
// （検索文で探すときと、探せる記録をそろえる）。
func comparableVersions(dir string) map[space]string {
	versions := map[space]string{}
	if !IsEnabled() {
		return versions
	}
	for _, sp := range spaces {
		stored := storedModelVersion(filepath.Join(dir, vectorsFileNames[sp]))
		if current, isInstalled := modelVersionOf(sp); stored != "" && (!isInstalled || current == stored) {
			versions[sp] = stored
		}
	}
	return versions
}

// storedModelVersion は、ベクトルのファイルを作ったモデルのバージョン。ファイルが無い・1件も無い・読めないときは空。
func storedModelVersion(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	header := make([]byte, vectorsHeaderBytes)
	if _, err := io.ReadFull(file, header); err != nil || string(header[:len(vectorsMagic)]) != vectorsMagic {
		return ""
	}
	versionBytes := binary.LittleEndian.Uint32(header[len(vectorsMagic)+4:])
	if versionBytes > maxVersionBytes {
		return ""
	}
	version := make([]byte, versionBytes)
	if _, err := io.ReadFull(file, version); err != nil {
		return ""
	}
	if _, err := io.ReadFull(file, make([]byte, 1)); err != nil {
		return ""
	}
	return string(version)
}

// ownVectors は、1つの記録の文や画像のベクトル。
type ownVectors struct {
	// keys は見分け（ベクトルの無いものも入る）、vectors は作成済みのベクトル
	keys    map[space]map[textKey]struct{}
	vectors map[space][][]float32
	// pending は、まだデータの無い対象
	pending map[Target]struct{}
}

// ownVectorsOf は、記録 id の文や画像のベクトルを集める。stores に無い空間は見ない。mu を持った状態で呼ぶ。
func (s *userState) ownVectorsOf(id string, c candidate, sources textSources, stores map[space]*vectorStore) ownVectors {
	own := ownVectors{
		keys:    map[space]map[textKey]struct{}{spaceText: {}, spaceImage: {}},
		vectors: map[space][][]float32{},
		pending: map[Target]struct{}{},
	}
	isFilePending := s.eachUnit(id, c, sources, func(u unit) {
		// ファイルの名前（IMG_0001.jpg など）は中身を表さないので、比べない
		if u.segment != nil && u.segment.isFileName() {
			return
		}
		sp := u.target.space()
		if _, isSeen := own.keys[sp][u.key]; isSeen {
			return
		}
		own.keys[sp][u.key] = struct{}{}
		if stores[sp] == nil {
			own.pending[u.target] = struct{}{}
			return
		}
		if vector := stores[sp].vector(u.key); vector != nil {
			own.vectors[sp] = append(own.vectors[sp], vector)
		} else {
			own.pending[u.target] = struct{}{}
		}
	})
	if isFilePending {
		target := TargetFile
		if s.isMediaRecord(id, c) {
			target = TargetImage
		}
		own.pending[target] = struct{}{}
	}
	return own
}

// maxOwnParts は、元の記録のうち比べるのに使う部分の数。多い文書は、等間隔に選ぶ。
const maxOwnParts = 32

// nearestScores は、own のどれかと、keys のそれぞれとの、いちばん高い近さを計算する。ベクトルの無いものは入らない。
//
// 元が長い文書だと何秒もかかることがあるので、ロックを持たずに呼ぶ（stores は vectorStore.snapshot で作ったもの）。
func nearestScores(ctx context.Context, own map[space][][]float32, stores map[space]*vectorStore, keys map[space][]textKey) (map[space]map[textKey]float64, error) {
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
				scores[i] = unknownScore
				for _, vector := range vectors {
					if similarity, exist := stores[sp].similarity(vector, keys[sp][i]); exist {
						scores[i] = max(scores[i], roundScore(similarity))
					}
				}
			}
		})
		if err != nil {
			return nil, err
		}
		scoreOfKey[sp] = make(map[textKey]float64, len(scores))
		for i, key := range keys[sp] {
			if scores[i] != unknownScore {
				scoreOfKey[sp][key] = scores[i]
			}
		}
	}
	return scoreOfKey, nil
}

// unknownScore は、近さとしてありえない値。
const unknownScore = -2

// distinctKeys は、candidates の文と画像のうち、own と比べられるもの。mu を持った状態で呼ぶ。
func (s *userState) distinctKeys(candidates map[string]candidate, sources textSources, own map[space][][]float32) map[space][]textKey {
	keys := map[space][]textKey{}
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
	return keys
}

// querySimilar は、起点の記録と candidates との近さを計算し、対象ごとの探し方を返す（検索文のときの embedQueries に当たる）。
// 比べられないときは result.Status に理由を入れる。
func (s *userState) querySimilar(ctx context.Context, options Options, targets []Target, origin candidate, candidates map[string]candidate, sources textSources, result *Result) (map[Target]targetQuery, error) {
	versions := comparableVersions(s.dir)
	stores, keys := map[space]*vectorStore{}, map[space][]textKey{}
	var own ownVectors
	collect := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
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
		own = s.ownVectorsOf(options.SimilarKyou.ID, origin, sources, stores)
		for sp := range own.vectors {
			if !slices.ContainsFunc(targets, func(t Target) bool { return t.space() == sp }) {
				delete(own.vectors, sp)
			}
		}
		keys = s.distinctKeys(candidates, sources, own.vectors)
		for sp := range own.vectors {
			stores[sp] = stores[sp].snapshot()
		}
		return nil
	}
	if err := collect(); err != nil {
		return nil, err
	}
	result.similarFingerprint = fingerprintOf(own)

	queries := map[Target]targetQuery{}
	isPending := false
	for _, target := range Targets {
		if !slices.Contains(targets, target) {
			continue
		}
		_, isTargetPending := own.pending[target]
		isPending = isPending || isTargetPending
		targetResult := TargetResult{Target: target, MinScore: options.minScoreOf(target)}
		if sp := target.space(); len(own.vectors[sp]) != 0 {
			targetResult.ModelVersion = versions[sp]
			if sp == spaceText || result.ModelVersion == "" {
				result.ModelVersion = versions[sp]
			}
			queries[target] = targetQuery{result: len(result.Targets)}
		} else {
			targetResult.Status = StatusSimilarKyouNotSearchable
			if isTargetPending {
				targetResult.Status = StatusSimilarKyouNotIndexed
			}
		}
		result.Targets = append(result.Targets, targetResult)
	}
	if len(queries) == 0 {
		result.Status = StatusSimilarKyouNotSearchable
		if isPending {
			result.Status = StatusSimilarKyouNotIndexed
		}
		return nil, nil
	}
	scores, err := nearestScores(ctx, own.vectors, stores, keys)
	if err != nil {
		return nil, err
	}
	for target, query := range queries {
		query.scoreOfKey = scores[target.space()]
		queries[target] = query
	}
	return queries, nil
}

// fingerprintOf は、起点の文と画像から作るハッシュ値。ページの途中で起点が書き換えられたことに気付くためのもの。
func fingerprintOf(own ownVectors) string {
	h := sha256.New()
	for _, sp := range spaces {
		keys := slices.SortedFunc(maps.Keys(own.keys[sp]), func(a, b textKey) int { return slices.Compare(a[:], b[:]) })
		_, _ = fmt.Fprintf(h, "%s %x %d\n", sp, keys, len(own.vectors[sp]))
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// bestOfSameModel は、同じモデルで計算した対象（文とファイル）を1つにまとめ、記録ごとに近いほうだけを残す。
//
// 検索文で探すときは対象ごとの順位を合わせるが、似た記録を探すときは「起点にどれだけ近いか」がそのまま並びの意味になるので、
// 値を比べられるものは値で並べる。文と画像のように比べられないものだけ、順位を合わせる。
func bestOfSameModel(hits map[Target][]hit) map[Target][]hit {
	best := map[Target]map[string]hit{}
	for _, target := range Targets {
		group := target
		if target.space() == spaceText {
			group = TargetText
		}
		for _, h := range hits[target] {
			if best[group] == nil {
				best[group] = map[string]hit{}
			}
			if current, exist := best[group][h.id]; !exist || h.score > current.score {
				best[group][h.id] = h
			}
		}
	}
	merged := map[Target][]hit{}
	for group, ofRecord := range best {
		merged[group] = slices.Collect(maps.Values(ofRecord))
	}
	return merged
}
