// Package semantic_search は意味検索（FindQuery.SemanticText）の本体。
//
//   - 検索: 期間・タグなどで残った記録のうち、検索文との近さがしきい値以上のものを選ぶ（Search）
//   - 作成: まだベクトルの無い文を渡し（PendingTexts）、計算された結果を受け取る（AddVectors）
//
// サーバは記録のベクトルを自分では作らない（重いので、利用者が generate_semantic_cache を動かしたときだけ作る）。
// ファイルに書くのはサーバだけで、generate_semantic_cache は API の向こうで計算だけをする。
//
// 経緯と却下案: documents/adr/0118-semantic-search-runs-in-process.md・
// documents/adr/0120-semantic-search-threshold-and-visibility.md（しきい値・件数・応答に出す近さ）
package semantic_search

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// CacheDirName はベクトルの保存場所（$GKILL_HOME/caches の下）。
const CacheDirName = "semantic_cache"

// DefaultMinScore は、利用者がしきい値を決めていないときの値（文とファイルの中の文）。
//
// 近さの出方はモデルで変わる。今のモデル（ruri-v3-70m）は、関係の無い文どうしでも 0.7 を超える。
// 数万件の記録で測り、関係の無い検索文ではほとんど残らず、語を含む記録の8割ほどが残る値を選んだ。
// モデルを替えたら測り直すこと（ADR-0120）。
const DefaultMinScore = 0.80

// DefaultImageMinScore は画像のしきい値。文のものとはモデルが違うので、値の意味も違う（ADR-0123）。
//
// 公開画像で測ると、説明文の9割は 0.676 以上、関係の無い組の99%は 0.657 以下だった（ベンチの値）。
const DefaultImageMinScore = 0.66

// ErrModelVersionMismatch は、送られてきたベクトルが今のモデルのものではないことを表す。
var ErrModelVersionMismatch = errors.New("semantic model version mismatch")

// Target は意味で探す対象。
type Target string

const (
	// TargetText は記録の文（付いているテキストも）
	TargetText Target = "text"
	// TargetFile はファイルの中の文と、ファイルの名前
	TargetFile Target = "file"
	// TargetImage は画像（文書や zip の中の画像、動画のコマも）
	TargetImage Target = "image"
)

// Targets は対象の全部。
var Targets = []Target{TargetText, TargetFile, TargetImage}

func (t Target) space() space {
	if t == TargetImage {
		return spaceImage
	}
	return spaceText
}

// IsAvailable は意味検索を使えるか（使う設定で、モデルが置いてあるか）を返す。
func IsAvailable() bool {
	_, ok := ModelVersion()
	return ok
}

// ModelVersion は今置いてある文のモデルのバージョンを返す。無いか、意味検索を使わない設定なら false。
func ModelVersion() (string, bool) { return modelVersionOf(spaceText) }

// ImageModelVersion は今置いてある画像用のモデルのバージョンを返す。無いか、意味検索を使わない設定なら false。
func ImageModelVersion() (string, bool) { return modelVersionOf(spaceImage) }

func modelVersionOf(sp space) (string, bool) {
	if !IsEnabled() {
		return "", false
	}
	if sp == spaceImage {
		model, ok := external_tools.LookupSemanticImageModel()
		return model.Version, ok
	}
	model, ok := external_tools.LookupSemanticModel()
	return model.Version, ok
}

// Options は探し方。
type Options struct {
	// Text は検索文（前後の空白は除いてから渡す）。空なら SimilarKyouID で選ぶ
	Text string
	// SimilarKyouID は、この記録に似た記録だけにする（Text とは同時に使えない）。nil なら使わない
	SimilarKyouID *string
	// SimilarKyou は SimilarKyouID の記録。見つからなければ nil
	SimilarKyou *reps.Kyou
	// MinScore は近さの下限（文とファイルの中の文）。この値を含む
	MinScore float64
	// ImageMinScore は画像の近さの下限
	ImageMinScore float64
	// Targets は探す対象。nil なら使えるもの全部、空なら0件
	Targets []Target
	// TopK は残す「違う文・違う画像」の数。0 なら絞らない
	TopK int
	// MaxPerText は同じ文の記録を何件まで残すか（新しいほうから）。0 なら絞らない
	MaxPerText int
	// Diversity は、似たものを避けて選ぶ強さ（0〜1）。0 なら近い順のまま
	Diversity float64
	// KeepsRecordStates は、記録ごとの状態（比べられたか・データが未作成か）を残すか。
	// 組み合わせた条件の数を、同じ記録を重ねて数えずに合わせるために使う（Combine）
	KeepsRecordStates bool
}

const (
	// defaultDiverseCount は、多様性を指定して件数を指定しなかったときに残す数
	defaultDiverseCount = 50
	// minDiversePool と maxDiversePool は、多様性のために比べる候補の数の範囲（残す数の10倍を、この範囲に収める）
	minDiversePool = 200
	maxDiversePool = 2000
	// fusionRankOffset は、対象ごとの順位を合わせるときの定数（Reciprocal Rank Fusion。元の論文の値）
	fusionRankOffset = 60
	// fileLengthPenalty は、長いファイルほど偶然近い部分が見つかりやすい分を差し引く大きさ（部分の数の自然対数に掛ける）
	fileLengthPenalty = 0.004
)

// diverseCount は、多様性を指定したときに残す数。
func (o Options) diverseCount() int {
	if o.TopK > 0 {
		return o.TopK
	}
	return defaultDiverseCount
}

func (o Options) minScoreOf(target Target) float64 {
	if target == TargetImage {
		return o.ImageMinScore
	}
	return o.MinScore
}

// maxPerText は、同じ文（同じ画像）の記録を残す数。0 なら全部。
// 似たものを避けて選ぶときは、指定が無ければ1件にする（同じ文の記録がいちばん似ているので、並べると選んだ意味が無くなる）。
func (o Options) maxPerText() int {
	if o.MaxPerText == 0 && o.Diversity > 0 {
		return 1
	}
	return o.MaxPerText
}

// Status は検索の結果の種類。0件だった理由を呼び出し側が区別できるようにする。
type Status string

const (
	// StatusOK は1件以上見つかった
	StatusOK Status = "ok"
	// StatusNoCandidates は、ほかの条件に合う記録が無かった
	StatusNoCandidates Status = "no_candidates"
	// StatusNoSearchableText は、ほかの条件に合う記録に、探せる文も画像も無かった（気分値など）
	StatusNoSearchableText Status = "no_searchable_text"
	// StatusNotIndexed は、文や画像はあるが、意味検索用のデータが1件も作られていない
	StatusNotIndexed Status = "not_indexed"
	// StatusBelowMinScore は、比べた記録がどれもしきい値に届かなかった
	StatusBelowMinScore Status = "below_min_score"
	// StatusModelUnavailable は、モデルが無い・読めないので探せなかった
	StatusModelUnavailable Status = "model_unavailable"
	// StatusDisabled は、意味検索を使わない設定なので探さなかった（サーバ設定か --disable_semantic）
	StatusDisabled Status = "disabled"
)

// TargetResult は対象（文・ファイル・画像）ごとの様子。
type TargetResult struct {
	Target Target
	Status Status
	// ModelVersion は近さを計算したモデル
	ModelVersion string
	MinScore     float64
	// PreparedRecords は近さを比べられた記録、PendingRecords はデータが未作成の記録の数
	PreparedRecords int
	PendingRecords  int
	// MatchedRecords はしきい値に届いた記録の数（TopK などで絞る前）
	MatchedRecords int
	BestScore      *float64
}

// Result は検索の結果。
type Result struct {
	Options      Options
	Status       Status
	ModelVersion string
	// Matches は残った記録の ID → その近さ
	Matches map[string]Match
	// CandidateRecords は、ほかの条件に合った記録の数（下の3つの合計以上。一部だけ未作成の記録は両方に数える）
	CandidateRecords int
	// PreparedRecords は、近さを比べられた記録の数
	PreparedRecords int
	// PendingRecords は、まだデータが無くて比べられなかった文・ファイル・画像を持つ記録の数
	PendingRecords int
	// NoTextRecords は、探せる文も画像も持たない記録の数
	NoTextRecords int
	// MatchedTexts は、残った記録の「違う文・違う画像」の数
	MatchedTexts int
	// BestScore は、文とファイルを比べた中でいちばん高かった近さ（しきい値に届かなかったものも含む）。比べていなければ nil
	BestScore *float64
	// Targets は対象ごとの様子（探した対象だけ）
	Targets []TargetResult
	// IsFused は、違う対象の順位を合わせて並べたか（そのときの SortScore は近さではない）
	IsFused bool
	// Conditions は、組み合わせた条件ごとの結果（Combine で作ったときだけ）。このとき Options は空で、
	// 上の数は、同じ記録を1つに数えた全体のもの
	Conditions []Condition
	// similarFingerprint は、起点の記録の中身の見分け
	similarFingerprint string
	// recordStates は記録の ID → 状態（Options.KeepsRecordStates のときだけ）
	recordStates map[string]recordState
}

// Scores は記録の ID → 検索文か起点の記録との近さ（対象ごとの順位を合わせたときは、合わせた値）。画面が手元で同じ順に並べ替えるために返す。
// 意味検索をしていなければ nil。
func (r *Result) Scores() map[string]float64 {
	if r == nil {
		return nil
	}
	scores := make(map[string]float64, len(r.Matches))
	for id, match := range r.Matches {
		scores[id] = match.SortScore
	}
	return scores
}

// maxLocationTextLength は、Location.Text の文字数の上限。一覧の行に添えるだけなので、短くてよい
const maxLocationTextLength = 120

// Location は、検索文か起点の記録にいちばん近かった、ファイルの中の場所。
type Location struct {
	// Locator は場所（FileSegment.Locator）、Text はそこに書いてある文の始めのほう（画像なら空）
	Locator string
	Text    string
}

// Locations は記録の ID → ファイルの中の見つかった場所。ファイル全体やファイル名で見つかった記録は入らない。
// 意味検索をしていなければ nil。
func (r *Result) Locations() map[string]Location {
	if r == nil {
		return nil
	}
	locations := map[string]Location{}
	for id, match := range r.Matches {
		if match.segment == nil || match.segment.locator == "" || match.segment.isFileName() {
			continue
		}
		text := []rune(match.segment.excerpt)
		locations[id] = Location{Locator: match.segment.locator, Text: string(text[:min(len(text), maxLocationTextLength)])}
	}
	return locations
}

// ConditionsForCursor は、変わると残る記録や並びが変わる条件のうち、後から足したもの。どれも使っていなければ nil。
func (r *Result) ConditionsForCursor() []string {
	o := r.Options
	imageModel := ""
	for _, target := range r.Targets {
		if target.Target == TargetImage && target.Status == StatusOK {
			imageModel = target.ModelVersion
		}
	}
	if o.Targets == nil && imageModel == "" && o.Diversity == 0 && o.SimilarKyouID == nil {
		return nil
	}
	conditions := []string{fmt.Sprint(o.Targets), imageModel, fmt.Sprint(o.ImageMinScore), fmt.Sprint(o.Diversity)}
	if o.SimilarKyouID != nil {
		conditions = append(conditions, *o.SimilarKyouID, r.similarFingerprint)
	}
	return conditions
}

// Match は残った1つの記録の近さ。
type Match struct {
	// Target は、いちばん上の順位で見つかった対象
	Target Target
	// Score は近さ（cosine 類似度を小数4桁に丸めたもの）。大きいほど近い。確率ではない。Target が違うものどうしは比べられない
	Score float64
	// Rank は、同じ対象の中で「これより近い違う文の数 + 1」。同じ文・同じ近さの記録は同じ順位になる
	Rank int
	// SortScore は並べ替えに使う値。1つの対象だけなら Score、違う対象を合わせたときは順位から作った値
	SortScore float64
	// FusedRank は SortScore の順の位置（1から。同じ文の記録は同じ）
	FusedRank int
	key       textKey
	// segment はファイルの中のどこか（ファイルでなければ nil）
	segment *indexedSegment
}

// roundScore は近さを、応答に出す桁にそろえる。しきい値とも、並べ替えでも、この値で比べる
// （画面や AI に見えている値と、選ばれたかどうかが食い違わないように）。
func roundScore(similarity float32) float64 {
	return math.Round(float64(similarity)*10000) / 10000
}

// candidate は、ほかの条件で残った1つの記録。同じ記録から作られる複数の結果（打刻の開始と終了など）は1つにまとめる。
type candidate struct {
	dataType    string
	updatedAt   int64
	relatedTime time.Time
	isMedia     bool
}

func candidatesOf(kyous iter.Seq[*reps.Kyou]) map[string]candidate {
	candidates := map[string]candidate{}
	for kyou := range kyous {
		current, exist := candidates[kyou.ID]
		if !exist || kyou.RelatedTime.After(current.relatedTime) {
			candidates[kyou.ID] = candidate{dataType: kyou.DataType, updatedAt: kyou.UpdateTime.Unix(), relatedTime: kyou.RelatedTime, isMedia: kyou.IsImage || kyou.IsVideo}
		}
	}
	return candidates
}

// Search は、ほかの条件で残った記録 kyous のうち、検索文に意味の近いもの（起点の記録に似たもの）を選ぶ。
// 記録はコピーしない。起点の記録そのものは、kyous にあっても選ばない。
//
// 起点の記録に似たものを探すときは、作成済みのデータだけを使い、モデルを読み込まない。
//
// モデルが無い・読めないときは StatusModelUnavailable、使わない設定のときは StatusDisabled で、どちらも0件を返す
// （検索全体は失敗にしない）。画像用のモデルだけが無いときは、文とファイルだけを探し、Targets でそれを伝える。
func Search(ctx context.Context, userID string, repositories *reps.GkillRepositories, options Options, kyous iter.Seq[*reps.Kyou]) (*Result, error) {
	result := &Result{Options: options, Matches: map[string]Match{}}
	candidates := candidatesOf(kyous)
	if options.SimilarKyou != nil {
		delete(candidates, options.SimilarKyou.ID)
	}
	result.CandidateRecords = len(candidates)
	if options.KeepsRecordStates {
		result.recordStates = make(map[string]recordState, len(candidates))
		for id := range candidates {
			result.recordStates[id] = 0
		}
	}
	if !IsEnabled() {
		result.Status = StatusDisabled
		return result, nil
	}
	if options.SimilarKyouID != nil && options.SimilarKyou == nil {
		result.Status = StatusSimilarKyouNotFound
		return result, nil
	}
	targets := options.Targets
	if targets == nil {
		targets = Targets
	}
	if len(candidates) == 0 || len(targets) == 0 {
		// 検索文の計算を省く。モデルが無いことだけは伝える
		result.Status = StatusNoCandidates
		modelVersion, isAvailable := ModelVersion()
		if !isAvailable && options.SimilarKyouID == nil {
			result.Status = StatusModelUnavailable
		}
		result.ModelVersion = modelVersion
		return result, nil
	}

	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	// 起点の記録は候補に残さないが、文はほかの候補と一緒に読む
	var origin candidate
	if options.SimilarKyou != nil {
		origin = candidatesOf(slices.Values([]*reps.Kyou{options.SimilarKyou}))[options.SimilarKyou.ID]
		candidates[options.SimilarKyou.ID] = origin
	}
	sources, err := state.resolveTexts(ctx, repositories, candidates)
	if err != nil {
		return nil, err
	}
	if options.SimilarKyou != nil {
		delete(candidates, options.SimilarKyou.ID)
	}

	var queries map[Target]targetQuery
	if options.SimilarKyouID != nil {
		queries, err = state.querySimilar(ctx, options, targets, origin, candidates, sources, result)
	} else {
		queries, err = state.embedQueries(ctx, options, targets, candidates, sources, result)
	}
	if err != nil {
		return nil, err
	}
	if result.Status != "" {
		return result, nil
	}
	hits, err := state.score(ctx, queries, candidates, sources, result)
	if err != nil {
		return nil, err
	}
	if err := state.selectMatches(hits, candidates, result); err != nil {
		return nil, err
	}
	switch {
	case len(result.Matches) != 0:
		result.Status = StatusOK
	case result.PreparedRecords != 0:
		result.Status = StatusBelowMinScore
	case result.PendingRecords != 0:
		result.Status = StatusNotIndexed
	default:
		result.Status = StatusNoSearchableText
	}
	return result, nil
}

// targetQuery は1つの対象の探し方。
type targetQuery struct {
	// vector は検索文のベクトル。scoreOfKey があれば使わない
	vector []float32
	// scoreOfKey は計算済みの近さ（起点の記録に似たものを探すとき）。無いものは、データが未作成
	scoreOfKey map[textKey]float64
	// result は Result.Targets の番号
	result int
}

// embedQueries は、対象ごとに検索文を計算する。文とファイルは同じモデルなので1回で済む。
// 全部の対象が使えないときは result.Status に理由を入れる。
func (s *userState) embedQueries(ctx context.Context, options Options, targets []Target, candidates map[string]candidate, sources textSources, result *Result) (map[Target]targetQuery, error) {
	queries := map[Target]targetQuery{}
	statuses := map[Status]int{}
	for _, target := range Targets {
		if !slices.Contains(targets, target) {
			continue
		}
		targetResult := TargetResult{Target: target, MinScore: options.MinScore}
		holder := embedQueryFunc(sharedModel.embedQuery)
		if target == TargetImage {
			targetResult.MinScore = options.ImageMinScore
			holder = sharedImageModel.embedQuery
			// 比べる画像が1枚も無ければ、重いモデルを起動しない
			if version, isAvailable := ImageModelVersion(); isAvailable {
				hasImages, err := s.hasImageUnits(version, candidates, sources)
				if err != nil {
					return nil, err
				}
				if !hasImages {
					targetResult.ModelVersion = version
					result.Targets = append(result.Targets, targetResult)
					queries[target] = targetQuery{result: len(result.Targets) - 1}
					continue
				}
			}
		}
		vector, modelVersion, err := holder(ctx, options.Text)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			switch {
			case errors.Is(err, ErrDisabled):
				targetResult.Status = StatusDisabled
			case errors.Is(err, errNoModel):
				targetResult.Status = StatusModelUnavailable
			default:
				slog.Log(ctx, gkill_log.Error, "error at load or run semantic model", "target", string(target), "error", fmt.Sprintf("%q", err))
				targetResult.Status = StatusModelUnavailable
			}
			statuses[targetResult.Status]++
			result.Targets = append(result.Targets, targetResult)
			continue
		}
		targetResult.ModelVersion = modelVersion
		if target.space() == spaceText || result.ModelVersion == "" {
			result.ModelVersion = modelVersion
		}
		result.Targets = append(result.Targets, targetResult)
		queries[target] = targetQuery{vector: vector, result: len(result.Targets) - 1}
	}
	// 文のモデルが無いのに画像だけで答えると、「文には無かった」と読まれる。文も探す指定なら、使えないと伝える
	isTextMissing := false
	for _, t := range result.Targets {
		isTextMissing = isTextMissing || (t.Target.space() == spaceText && t.Status != "")
	}
	if len(queries) == 0 || isTextMissing {
		result.Status = StatusModelUnavailable
		if statuses[StatusDisabled] != 0 {
			result.Status = StatusDisabled
		}
	}
	return queries, nil
}

type embedQueryFunc func(ctx context.Context, text string) ([]float32, string, error)

// unit は、近さを比べる単位（1つの文・ファイルの1か所・1枚の画像）。
type unit struct {
	target  Target
	key     textKey
	segment *indexedSegment
}

// eachUnit は1つの記録の単位を全部たどる。s.mu を持った状態で呼ぶ。
// pending は、ファイルの中身やプラグインの本文をまだ調べていないとき、調べればできるはずの対象。調べ終えていれば空。
func (s *userState) eachUnit(id string, c candidate, sources textSources, visit func(unit)) (pending Target) {
	ownID := sources.textIDOf(id)
	if text := s.texts[ownID]; text.hasText {
		visit(unit{target: TargetText, key: text.key})
	}
	for _, key := range sources.attached[id] {
		visit(unit{target: TargetText, key: key})
	}
	record, exist := s.files.records[ownID]
	if !exist {
		record, exist = s.plugins.records[ownID]
	}
	switch {
	case exist:
		for i := range record.segments {
			visit(unit{target: record.segments[i].target, key: record.segments[i].key, segment: &record.segments[i]})
		}
	case ownID != id:
	case kindOfDataType(c.dataType) == kindFile:
		if s.isMediaRecord(id, c) {
			return TargetImage
		}
		return TargetFile
	case !find.IsBuiltinKyouDataType(c.dataType):
		return TargetText
	}
	return ""
}

// hit は、ある対象でしきい値に届いた1つの記録と、その中でいちばん近かったところ。
type hit struct {
	id      string
	target  Target
	key     textKey
	segment *indexedSegment
	score   float64
	rank    int
}

// score は全部の候補の近さを計算し、対象ごとに、しきい値に届いた記録を返す。数えた件数は result に入れる。
func (s *userState) score(ctx context.Context, queries map[Target]targetQuery, candidates map[string]candidate, sources textSources, result *Result) (map[Target][]hit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return nil, err
	}
	stores := map[Target]*vectorStore{}
	for target, query := range queries {
		store, err := s.openVectors(target.space(), result.Targets[query.result].ModelVersion)
		if err != nil {
			return nil, err
		}
		stores[target] = store
	}
	hits := map[Target][]hit{}
	// 同じ文の記録（毎日の打刻・通知など）は多いので、1つの文の計算は1回で済ませる
	scoreOfKey := map[space]map[textKey]float64{spaceText: {}, spaceImage: {}}
	count := 0
	for id, c := range candidates {
		if count++; count%1024 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		best := map[Target]hit{}
		// parts は、ファイルの中やプラグインの本文を区切った数
		parts := map[Target]int{}
		pending := map[Target]bool{}
		hasUnit := false
		notExamined := s.eachUnit(id, c, sources, func(u unit) {
			query, isSearched := queries[u.target]
			if !isSearched {
				return
			}
			hasUnit = true
			score, isKnown := scoreOfKey[u.target.space()][u.key]
			switch {
			case isKnown:
			case query.scoreOfKey != nil:
				if score, isKnown = query.scoreOfKey[u.key]; !isKnown {
					pending[u.target] = true
					return
				}
			default:
				similarity, exist := stores[u.target].similarity(query.vector, u.key)
				if !exist {
					pending[u.target] = true
					return
				}
				score = roundScore(similarity)
				scoreOfKey[u.target.space()][u.key] = score
			}
			if u.segment != nil {
				parts[u.target]++
			}
			if current, exist := best[u.target]; !exist || score > current.score {
				best[u.target] = hit{id: id, target: u.target, key: u.key, segment: u.segment, score: score}
			}
		})
		// まだ調べていないファイルやプラグインの記録。画像と動画は、画像用のモデルが無ければ待っても作られないので数えない
		if _, isSearched := queries[notExamined]; isSearched {
			hasUnit, pending[notExamined] = true, true
		}
		for _, target := range []Target{TargetText, TargetFile} {
			if long, exist := best[target]; exist && long.segment != nil && parts[target] > 1 {
				long.score = roundScore(float32(long.score - fileLengthPenalty*math.Log(float64(parts[target]))))
				best[target] = long
			}
		}
		if !hasUnit {
			result.NoTextRecords++
		}
		if len(pending) != 0 {
			result.PendingRecords++
		}
		if len(best) != 0 {
			result.PreparedRecords++
		}
		if result.recordStates != nil {
			result.recordStates[id] = recordStateOf(hasUnit, len(best) != 0, len(pending) != 0)
		}
		for target := range pending {
			result.Targets[queries[target].result].PendingRecords++
		}
		for target, h := range best {
			targetResult := &result.Targets[queries[target].result]
			targetResult.PreparedRecords++
			targetResult.BestScore = largerScore(targetResult.BestScore, h.score)
			if target.space() == spaceText || len(queries) == 1 {
				result.BestScore = largerScore(result.BestScore, h.score)
			}
			if h.score >= targetResult.MinScore {
				targetResult.MatchedRecords++
				hits[target] = append(hits[target], h)
			}
		}
	}
	for i := range result.Targets {
		t := &result.Targets[i]
		switch {
		case t.Status != "":
		case t.MatchedRecords != 0:
			t.Status = StatusOK
		case t.PreparedRecords != 0:
			t.Status = StatusBelowMinScore
		case t.PendingRecords != 0:
			t.Status = StatusNotIndexed
		default:
			t.Status = StatusNoSearchableText
		}
	}
	return hits, nil
}

func largerScore(current *float64, score float64) *float64 {
	if current != nil && *current >= score {
		return current
	}
	return &score
}

// rankHits は近い順に並べて順位を付ける。
func rankHits(hits []hit, candidates map[string]candidate) {
	slices.SortFunc(hits, func(a, b hit) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			slices.Compare(a.key[:], b.key[:]),
			candidates[b.id].relatedTime.Compare(candidates[a.id].relatedTime),
			strings.Compare(a.id, b.id))
	})
	rank, texts := 0, 0
	for i := range hits {
		if i == 0 || hits[i].key != hits[i-1].key {
			texts++
			if i == 0 || hits[i].score != hits[i-1].score {
				rank = texts
			}
		}
		hits[i].rank = rank
	}
}

// selectMatches は、対象ごとの順位を1つの並びに合わせ、多様性・TopK・MaxPerText で絞って Matches に入れる。
//
// 違うモデルの近さは比べられないので、対象が2つ以上あるときは順位だけを使って合わせる（Reciprocal Rank Fusion）。
// 各対象の1位どうしが並ぶので、1種類の記録だけで上位が埋まらない。
func (s *userState) selectMatches(hits map[Target][]hit, candidates map[string]candidate, result *Result) error {
	if result.Options.SimilarKyouID != nil {
		hits = bestOfSameModel(hits)
	}
	result.IsFused = len(hits) > 1
	matches := map[string]Match{}
	for _, target := range Targets {
		rankHits(hits[target], candidates)
		for _, h := range hits[target] {
			sortScore := h.score
			if result.IsFused {
				sortScore = 1 / float64(fusionRankOffset+h.rank)
			}
			match, exist := matches[h.id]
			if !exist || h.rank < match.Rank {
				match.Target, match.Score, match.Rank, match.key, match.segment = h.target, h.score, h.rank, h.key, h.segment
			}
			match.SortScore += sortScore
			matches[h.id] = match
		}
	}
	ids := make([]string, 0, len(matches))
	for id := range matches {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		ma, mb := matches[a], matches[b]
		return cmp.Or(
			cmp.Compare(mb.SortScore, ma.SortScore),
			slices.Compare(ma.key[:], mb.key[:]),
			candidates[b].relatedTime.Compare(candidates[a].relatedTime),
			strings.Compare(a, b))
	})

	// distinct は違う文・違う画像を、上の順に並べたもの
	distinct, positions := []Match{}, map[textKey]int{}
	for _, id := range ids {
		match := matches[id]
		if _, exist := positions[match.key]; !exist {
			distinct = append(distinct, match)
			positions[match.key] = len(distinct)
		}
	}
	isKept := func(key textKey) bool { return result.Options.TopK == 0 || positions[key] <= result.Options.TopK }
	if result.Options.Diversity > 0 {
		kept, err := s.diverseKeys(distinct, result)
		if err != nil {
			return err
		}
		isKept = func(key textKey) bool { _, exist := kept[key]; return exist }
	}
	recordsOfText, maxPerText := map[textKey]int{}, result.Options.maxPerText()
	for _, id := range ids {
		match := matches[id]
		if !isKept(match.key) {
			continue
		}
		if recordsOfText[match.key]++; maxPerText > 0 && recordsOfText[match.key] > maxPerText {
			continue
		}
		match.FusedRank = positions[match.key]
		result.Matches[id] = match
	}
	result.MatchedTexts = len(recordsOfText)
	return nil
}

// diverseKeys は、近い順に並んだ distinct の上のほうから、似たものを避けて選ぶ。
func (s *userState) diverseKeys(distinct []Match, result *Result) (map[textKey]struct{}, error) {
	count := result.Options.diverseCount()
	pool := distinct[:min(len(distinct), min(maxDiversePool, max(minDiversePool, 10*count)))]
	kept := map[textKey]struct{}{}
	if len(pool) == 0 {
		return kept, nil
	}
	keys := make([]unit, len(pool))
	relevance := make([]float64, len(pool))
	lowest, highest := pool[len(pool)-1].SortScore, pool[0].SortScore
	for i, match := range pool {
		keys[i] = unit{target: match.Target, key: match.key}
		relevance[i] = 1
		if highest > lowest {
			relevance[i] = (match.SortScore - lowest) / (highest - lowest)
		}
	}
	versions := map[space]string{}
	for _, t := range result.Targets {
		versions[t.Target.space()] = t.ModelVersion
	}
	similarity, err := s.similarityAmong(keys, versions)
	if err != nil {
		return nil, err
	}
	for _, i := range selectDiverse(relevance, similarity, result.Options.Diversity, count) {
		kept[pool[i].key] = struct{}{}
	}
	return kept, nil
}

// similarityAmong は、units のうち2つの近さを返す関数を作る。違うモデルのものどうしは 0（似ていない）。
//
// 今の文のモデルはどの文どうしでも近さが高いので、この集まりの平均を引いて、集まりの中での違いを見る。
func (s *userState) similarityAmong(units []unit, versions map[space]string) (func(a, b int) float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vectors := make([][]float32, len(units))
	for _, sp := range spaces {
		if versions[sp] == "" {
			continue
		}
		store, err := s.openVectors(sp, versions[sp])
		if err != nil {
			return nil, err
		}
		mean, count := make([]float32, store.dim), 0
		for i, u := range units {
			if u.target.space() != sp {
				continue
			}
			if vectors[i] = store.vector(u.key); vectors[i] == nil {
				continue
			}
			count++
			for d, v := range vectors[i] {
				mean[d] += v
			}
		}
		for i, u := range units {
			if u.target.space() != sp || vectors[i] == nil || count < 3 {
				continue
			}
			for d := range vectors[i] {
				vectors[i][d] -= mean[d] / float32(count)
			}
			normalize(vectors[i])
		}
	}
	return func(a, b int) float64 {
		if units[a].target.space() != units[b].target.space() || vectors[a] == nil || vectors[b] == nil {
			return 0
		}
		return float64(semantic.Dot(vectors[a], vectors[b]))
	}, nil
}

// PendingText は、まだベクトルの無い文。
type PendingText struct {
	Key  string
	Text string
}

// Count は、データを作る対象の数。
type Count struct {
	// All は作り終えたものも含めた数、Pending はまだ作っていない数
	All     int
	Pending int
}

// PendingTexts は、まだベクトルの無い文を新しい記録のものから limit 件まで返す。count は limit に関わらず全部の数。
//
// kyous が nil なら利用者の全部の記録、そうでなければその記録だけが対象。
func PendingTexts(ctx context.Context, userID string, repositories *reps.GkillRepositories, modelVersion string, kyous []reps.Kyou, limit int) (pending []PendingText, count Count, err error) {
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, Count{}, err
	}
	if kyous == nil {
		defer state.beginCounting(WorkText)()
	}
	texts, err := readAllTexts(ctx, repositories, kyous)
	if err != nil {
		return nil, Count{}, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	vectors, err := state.openVectors(spaceText, modelVersion)
	if err != nil {
		return nil, Count{}, err
	}
	slices.SortFunc(texts, func(a, b recordText) int {
		return cmp.Or(b.RelatedTime.Compare(a.RelatedTime), strings.Compare(a.ID, b.ID), strings.Compare(a.Text, b.Text))
	})
	seen := map[textKey]struct{}{}
	pending = []PendingText{}
	state.isTextWork = true
	for _, text := range texts {
		key := keyOfText(text.Text)
		if _, exist := seen[key]; exist {
			continue
		}
		seen[key] = struct{}{}
		if vectors.has(key) {
			continue
		}
		count.Pending++
		if len(pending) < limit {
			pending = append(pending, PendingText{Key: key.String(), Text: text.Text})
		}
	}
	count.All = len(seen)
	if kyous == nil {
		state.countWork(WorkText, count)
	}
	return pending, count, nil
}

// readAllTexts は対象の文を全部読む。kyous が nil でなければ、その記録のものだけに絞る。
func readAllTexts(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou) ([]recordText, error) {
	texts, err := readAttachedTexts(ctx, repositories)
	if err != nil {
		return nil, err
	}
	isWanted := func(string) bool { return true }
	isWantedBody := isWanted
	if kyous != nil {
		wanted := make(map[string]struct{}, len(kyous))
		for i := range kyous {
			wanted[kyous[i].ID] = struct{}{}
		}
		isWanted = func(id string) bool { _, exist := wanted[id]; return exist }
		targets, err := readRepostTargets(ctx, repositories, isWanted)
		if err != nil {
			return nil, err
		}
		wantedTargets := make(map[string]struct{}, len(targets))
		for _, targetID := range targets {
			wantedTargets[targetID] = struct{}{}
		}
		isWantedBody = func(id string) bool { _, exist := wantedTargets[id]; return exist || isWanted(id) }
	}
	texts = slices.DeleteFunc(texts, func(text recordText) bool { return !isWanted(text.ID) })
	for kind := range textReaders {
		textsOfKind, err := readTexts(ctx, repositories, kind, nil)
		if err != nil {
			return nil, err
		}
		for _, text := range textsOfKind {
			if !text.IsDeleted && isWantedBody(text.ID) {
				texts = append(texts, text)
			}
		}
	}
	return texts, nil
}

// AddVectors は計算されたベクトルを保存する。キーは PendingText.Key。
//
// modelVersion が画像用のモデルのバージョンなら画像のベクトルとして保存する。
func AddVectors(userID string, modelVersion string, vectors map[string][]float32) error {
	if !IsEnabled() {
		return ErrDisabled
	}
	sp := spaceText
	if current, ok := ImageModelVersion(); ok && current == modelVersion {
		sp = spaceImage
	} else if current, ok := ModelVersion(); !ok || current != modelVersion {
		return ErrModelVersionMismatch
	}
	byKey := make(map[textKey][]float32, len(vectors))
	for s, vector := range vectors {
		key, err := parseTextKey(s)
		if err != nil {
			return err
		}
		byKey[key] = vector
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	store, err := state.openVectors(sp, modelVersion)
	if err != nil {
		return err
	}
	before := store.count()
	if err := store.add(byKey); err != nil {
		return err
	}
	if state.isTextWork {
		state.addWork(WorkText, store.count()-before)
	} else if sp == spaceImage && state.fileWork != "" {
		state.work(state.fileWork).LastActiveAt = time.Now()
	}
	return nil
}

// RemoveUnused は、どの記録のものでもなくなって長く経ったベクトルと、無くなったファイルの分を消し、消したベクトルの数を返す。
//
// 読み込めていない rep が1つでもあれば、何も消さず、「使われていない」日付も付けない。
// 切り離された rep（ADR-0216）の記録は一覧に出ないので、無くなったものと見分けられない。
func RemoveUnused(ctx context.Context, userID string, repositories *reps.GkillRepositories) (int, error) {
	if failures := repositories.LoadFailures(); len(failures) != 0 {
		slog.Log(ctx, gkill_log.Info, "removing unused semantic cache is skipped because some repositories are not loaded", "count", len(failures))
		return 0, nil
	}
	texts, err := readAllTexts(ctx, repositories, nil)
	if err != nil {
		return 0, err
	}
	files, err := readFiles(ctx, repositories)
	if err != nil {
		return 0, err
	}
	used := map[space]map[textKey]struct{}{spaceText: make(map[textKey]struct{}, len(texts)), spaceImage: {}}
	for _, text := range texts {
		used[spaceText][keyOfText(text.Text)] = struct{}{}
	}
	// 応答しないプラグインの記録は一覧に出ないので、無くなったものと見分けられない。1つでもあれば、プラグインの分は消さない
	pluginRecords, isPluginsComplete := readPluginRecords(ctx, repositories, func(string, time.Time) bool { return true })
	pluginIDs := make(map[string]struct{}, len(pluginRecords))
	for _, record := range pluginRecords {
		pluginIDs[record.ID] = struct{}{}
	}
	fileIDs := make(map[string]struct{}, len(files))
	for i := range files {
		fileIDs[files[i].ID] = struct{}{}
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return 0, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if err := state.openFiles(); err != nil {
		return 0, err
	}
	if err := state.files.sweep(func(id string) bool { _, exist := fileIDs[id]; return exist }); err != nil {
		return 0, err
	}
	if isPluginsComplete {
		if err := state.plugins.sweep(func(id string) bool { _, exist := pluginIDs[id]; return exist }); err != nil {
			return 0, err
		}
	}
	for _, index := range []*fileIndex{state.files, state.plugins} {
		for _, record := range index.records {
			for _, segment := range record.segments {
				used[segment.target.space()][segment.key] = struct{}{}
			}
		}
	}
	removed := 0
	for _, sp := range spaces {
		modelVersion, isAvailable := modelVersionOf(sp)
		if !isAvailable {
			continue
		}
		store, err := state.openVectors(sp, modelVersion)
		if err != nil {
			return removed, err
		}
		removedOfSpace, err := store.sweep(used[sp], time.Now())
		if err != nil {
			return removed, err
		}
		removed += removedOfSpace
	}
	return removed, nil
}

// CacheDir は利用者のベクトルの保存場所を返す。
func CacheDir(userID string) (string, error) {
	return reps.UserCacheDir(CacheDirName, userID)
}

// userState は1利用者ぶんの、メモリに持っているもの。どれも作り直せるので、使わなくなったら捨てる。
type userState struct {
	mu      sync.Mutex
	dir     string
	vectors map[space]*vectorStore
	// files はファイルの中を、plugins はプラグインの本文を調べた結果
	files   *fileIndex
	plugins *fileIndex
	// texts は記録の ID → その記録の文。更新時刻が変わっていなければ読み直さない
	texts map[string]cachedText
	// works は、データを作る仕事の進み具合。nil なら、まだ status.json を読んでいない
	works        map[WorkKind]*Work
	worksSavedAt time.Time
	// isWorksOnDisk は、status.json を読めたか、保存できたか。true なのにファイルが無ければ、clear_cache などで消されている
	isWorksOnDisk bool
	// counting は、今数え直している仕事（同時に数えている数）。doneFiles は、最後に数えた後に調べ終えたファイル
	counting  map[WorkKind]int
	doneFiles map[WorkKind]map[string]struct{}
	// isTextWork は、最後に渡した仕事が記録の文か（ファイルの中の文のベクトルを、記録の文の進み具合に数えないため）
	isTextWork bool
	// fileWork は、最後に結果を受け取ったファイルの仕事の種類
	fileWork WorkKind
	// audioIDs は録音の記録、knownFileIDs は録音かどうかを調べ終えた記録
	audioIDs     map[string]struct{}
	knownFileIDs map[string]struct{}
	// attachedKeys は付随テキストの文 → その文のキー（sha256 の先頭）。検索のたびに全部の付随テキストを読むので、
	// 同じ文のハッシュを計算し直さない。キーにするのは文そのもので、行の ID と更新時刻ではない
	// （キャッシュの更新時刻は秒単位なので、同じ秒に2回直すと古いキーを使ってしまう）。
	// 付随テキストを付いている先の記録の更新時刻で覚えてはいけない理由は readAttachedTexts のコメント
	attachedKeys map[string]textKey
}

type cachedText struct {
	updatedAt int64
	key       textKey
	hasText   bool
}

// textSources は、記録の ID からその記録の文をたどるための対応。自分の文そのものは userState.texts にある。
type textSources struct {
	// repostTargets はリポストの ID → 元の記録の ID
	repostTargets map[string]string
	// attached は記録の ID → 付いているテキスト
	attached map[string][]textKey
}

// textIDOf は、自分の文を userState.texts のどの ID で引くかを返す。
func (t textSources) textIDOf(id string) string {
	if targetID, isRepost := t.repostTargets[id]; isRepost {
		return targetID
	}
	return id
}

var (
	statesMu sync.Mutex
	states   = map[string]*userState{}
)

func stateOfUser(userID string) (*userState, error) {
	dir, err := CacheDir(userID)
	if err != nil {
		return nil, err
	}
	statesMu.Lock()
	defer statesMu.Unlock()
	state, exist := states[dir]
	if !exist {
		state = &userState{dir: dir, vectors: map[space]*vectorStore{}, texts: map[string]cachedText{},
			audioIDs: map[string]struct{}{}, knownFileIDs: map[string]struct{}{}}
		states[dir] = state
	}
	releaseWhenIdle()
	return state, nil
}

// idleReleaseDuration のあいだ意味検索が使われなければ、モデルとベクトルをメモリから解放する
// （合わせて数百 MB になるので、持ったままにしない。次に使うときに読み直しても1秒ほど）。
const idleReleaseDuration = 10 * time.Minute

var idleTimer *time.Timer

// releaseWhenIdle は解放する時刻を先へ延ばす。statesMu を持った状態で呼ぶ。
func releaseWhenIdle() {
	if idleTimer == nil {
		idleTimer = time.AfterFunc(idleReleaseDuration, ReleaseMemory)
		return
	}
	idleTimer.Reset(idleReleaseDuration)
}

// ReleaseMemory は、メモリに持っているものを全部解放する。使っている最中の検索はそのまま終わる。
func ReleaseMemory() {
	statesMu.Lock()
	clear(states)
	statesMu.Unlock()
	if err := errors.Join(sharedModel.release(), sharedImageModel.release()); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at close semantic model", "error", fmt.Sprintf("%q", err))
	}
}

// openVectors はファイルのベクトルを返す。ファイルが変わっていなければ読み直さない。mu を持った状態で呼ぶ。
func (s *userState) openVectors(sp space, modelVersion string) (*vectorStore, error) {
	if vectors := s.vectors[sp]; vectors != nil && vectors.modelVersion == modelVersion && !vectors.isStale() {
		return vectors, nil
	}
	vectors, err := openVectorStore(filepath.Join(s.dir, vectorsFileNames[sp]), modelVersion)
	if err != nil {
		return nil, err
	}
	s.vectors[sp] = vectors
	return vectors, nil
}

// openFiles は s.files と s.plugins を読む。ファイルが変わっていなければ読み直さない。mu を持った状態で呼ぶ。
func (s *userState) openFiles() error {
	for name, index := range map[string]**fileIndex{filesFileName: &s.files, pluginsFileName: &s.plugins} {
		if *index != nil && !(*index).isStale() {
			continue
		}
		opened, err := openFileIndex(filepath.Join(s.dir, name))
		if err != nil {
			return err
		}
		*index = opened
	}
	return nil
}

// indexOf は、kind の結果を入れるところ。openFiles の後に呼ぶ。
func (s *userState) indexOf(kind FileKind) *fileIndex {
	if kind == FileKindPlugin {
		return s.plugins
	}
	return s.files
}

// hasImageUnits は、候補の中に、ベクトルのある画像が1枚でもあるかを返す。
func (s *userState) hasImageUnits(modelVersion string, candidates map[string]candidate, sources textSources) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return false, err
	}
	images, err := s.openVectors(spaceImage, modelVersion)
	if err != nil || images.count() == 0 {
		return false, err
	}
	for id := range candidates {
		// プラグインの本文に埋め込まれた画像も数える。見落とすと、ほかに画像が無いとき、エラーも出ずに0件になる
		for _, index := range []*fileIndex{s.files, s.plugins} {
			for _, segment := range index.records[sources.textIDOf(id)].segments {
				if segment.target == TargetImage && images.has(segment.key) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// attachedKeyLocked は付随テキストの文のキーを返す。前に計算した文なら覚えた値を使う。s.mu を持って呼ぶ。
func (s *userState) attachedKeyLocked(text string) textKey {
	if key, exist := s.attachedKeys[text]; exist {
		return key
	}
	if s.attachedKeys == nil {
		s.attachedKeys = map[string]textKey{}
	}
	key := keyOfText(text)
	s.attachedKeys[text] = key
	return key
}

// forgetUnusedAttachedKeysLocked は、覚えた文が今の付随テキストの数の倍を超えたら全部忘れる。
// 直された・消された付随テキストの文がたまり続けないようにする。忘れても次の検索で計算し直すだけで、結果は変わらない。
func (s *userState) forgetUnusedAttachedKeysLocked(currentCount int) {
	if len(s.attachedKeys) > 2*currentCount+64 {
		s.attachedKeys = nil
	}
}

// resolveTexts は、候補の記録の文を s.texts にそろえ、記録から文をたどるための対応を返す。
func (s *userState) resolveTexts(ctx context.Context, repositories *reps.GkillRepositories, candidates map[string]candidate) (textSources, error) {
	sources := textSources{repostTargets: map[string]string{}, attached: map[string][]textKey{}}
	isRepost := func(id string) bool {
		c, exist := candidates[id]
		if !exist {
			return false
		}
		kind := kindOfDataType(c.dataType)
		return kind == kindReKyou || kind == kindMiReKyou
	}
	for id := range candidates {
		if isRepost(id) {
			var err error
			if sources.repostTargets, err = readRepostTargets(ctx, repositories, isRepost); err != nil {
				return textSources{}, err
			}
			break
		}
	}

	if err := s.readAudioIDs(ctx, repositories, candidates); err != nil {
		return textSources{}, err
	}

	// missing は文を読み直す記録の ID → 更新時刻
	missing := map[string]int64{}
	idsByKind := map[string][]string{}
	s.mu.Lock()
	isCached := func(id string, updatedAt int64) bool {
		text, exist := s.texts[id]
		return exist && text.updatedAt == updatedAt
	}
	for id, c := range candidates {
		kind := kindOfDataType(c.dataType)
		if textReaders[kind] != nil && !isCached(id, c.updatedAt) {
			missing[id] = c.updatedAt
			idsByKind[kind] = append(idsByKind[kind], id)
		}
	}
	for _, targetID := range sources.repostTargets {
		if c, exist := candidates[targetID]; exist && textReaders[kindOfDataType(c.dataType)] != nil {
			continue
		}
		// 元の記録が直されてもリポストの更新時刻は変わらないので、元の記録の更新時刻で見る。
		// 最新版の表に無いとき（プラグインの記録や、まだアドレスを集めていないとき）は 0 として扱う
		updatedAt := int64(0)
		if address, exist := repositories.GetLatestDataRepositoryAddress(targetID); exist {
			updatedAt = address.DataUpdateTime.Unix()
		}
		if _, exist := missing[targetID]; exist || isCached(targetID, updatedAt) {
			continue
		}
		missing[targetID] = updatedAt
		// 元の記録は種類が分からないので、どの種類からも探す
		for kind := range textReaders {
			idsByKind[kind] = append(idsByKind[kind], targetID)
		}
	}
	s.mu.Unlock()

	// 読むあいだはロックを持たない（初回は全部の記録を読むので、ほかの検索を待たせない）
	read := map[string]textKey{}
	for kind, ids := range idsByKind {
		texts, err := readTexts(ctx, repositories, kind, ids)
		if err != nil {
			return textSources{}, err
		}
		for _, text := range texts {
			if _, exist := missing[text.ID]; exist {
				read[text.ID] = keyOfText(text.Text)
			}
		}
	}
	attachedTexts, err := readAttachedTexts(ctx, repositories)
	if err != nil {
		return textSources{}, err
	}
	s.mu.Lock()
	for _, text := range attachedTexts {
		if _, exist := candidates[text.ID]; exist {
			sources.attached[text.ID] = append(sources.attached[text.ID], s.attachedKeyLocked(text.Text))
		}
	}
	s.forgetUnusedAttachedKeysLocked(len(attachedTexts))
	s.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	for id, updatedAt := range missing {
		// 文の無い記録も「無かった」と覚える（覚えないと、検索のたびに読み直す）
		key, hasText := read[id]
		s.texts[id] = cachedText{updatedAt: updatedAt, key: key, hasText: hasText}
	}
	return sources, nil
}
