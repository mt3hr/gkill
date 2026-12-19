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

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// CacheDirName はベクトルの置き場所（$GKILL_HOME/caches の下）。
const CacheDirName = "semantic_cache"

// DefaultMinScore は、利用者がしきい値を決めていないときの値。
//
// 近さの出方はモデルで変わる。今のモデル（ruri-v3-70m）は、関係の無い文どうしでも 0.7 を超える。
// 数万件の記録で測り、関係の無い検索文ではほとんど残らず、語を含む記録の8割ほどが残る値を選んだ。
// モデルを替えたら測り直すこと（ADR-0120）。
const DefaultMinScore = 0.80

// ErrModelVersionMismatch は、送られてきたベクトルが今のモデルのものではないことを表す。
var ErrModelVersionMismatch = errors.New("semantic model version mismatch")

// IsAvailable は意味検索を使えるか（モデルが置いてあるか）を返す。
func IsAvailable() bool {
	_, ok := external_tools.LookupSemanticModel()
	return ok
}

// ModelVersion は今置いてあるモデルの版を返す。無ければ false。
func ModelVersion() (string, bool) {
	model, ok := external_tools.LookupSemanticModel()
	return model.Version, ok
}

// Options は探し方。
type Options struct {
	// Text は検索文（前後の空白は除いてから渡す）
	Text string
	// MinScore は近さの下限。この値を含む
	MinScore float64
	// TopK は残す「違う文」の数。0 なら絞らない
	TopK int
	// MaxPerText は同じ文の記録を何件まで残すか（新しいほうから）。0 なら絞らない
	MaxPerText int
}

// Status は検索の結果の種類。0件だった理由を呼び出し側が区別できるようにする。
type Status string

const (
	// StatusOK は1件以上見つかった
	StatusOK Status = "ok"
	// StatusNoCandidates は、ほかの条件に合う記録が無かった
	StatusNoCandidates Status = "no_candidates"
	// StatusNoSearchableText は、ほかの条件に合う記録に文が1つも無かった（気分値・ファイルなど）
	StatusNoSearchableText Status = "no_searchable_text"
	// StatusNotIndexed は、文はあるが、意味検索用のデータが1件も作られていない
	StatusNotIndexed Status = "not_indexed"
	// StatusBelowMinScore は、比べた記録がどれもしきい値に届かなかった
	StatusBelowMinScore Status = "below_min_score"
	// StatusModelUnavailable は、モデルが無い・読めないので探せなかった
	StatusModelUnavailable Status = "model_unavailable"
)

// Result は検索の結果。
type Result struct {
	Options      Options
	Status       Status
	ModelVersion string
	// Matches は残った記録の ID → その近さ
	Matches map[string]Match
	// CandidateRecords は、ほかの条件に合った記録の数（下の3つの合計以上。一部の文だけ未作成の記録は両方に数える）
	CandidateRecords int
	// PreparedRecords は、近さを比べられた記録の数
	PreparedRecords int
	// PendingRecords は、まだベクトルが無くて比べられなかった文を持つ記録の数
	PendingRecords int
	// NoTextRecords は、文を持たない記録の数
	NoTextRecords int
	// MatchedTexts は、残った記録の「違う文」の数
	MatchedTexts int
	// BestScore は、比べた中でいちばん高かった近さ（しきい値に届かなかったものも含む）。比べていなければ nil
	BestScore *float64
}

// Scores は記録の ID → 近さ。画面が手元で近い順に並べ替えるために返す。意味検索をしていなければ nil。
func (r *Result) Scores() map[string]float64 {
	if r == nil {
		return nil
	}
	scores := make(map[string]float64, len(r.Matches))
	for id, match := range r.Matches {
		scores[id] = match.Score
	}
	return scores
}

// Match は残った1つの記録の近さ。
type Match struct {
	// Score は近さ（cosine 類似度を小数4桁に丸めたもの）。大きいほど近い。確率ではない
	Score float64
	// Rank は「これより近い違う文の数 + 1」。同じ文・同じ近さの記録は同じ順位になる
	Rank int
	key  textKey
}

// roundScore は近さを、応答に出す桁にそろえる。しきい値とも、並べ替えでも、この値で比べる
// （画面や AI に見えている値と、選ばれたかどうかが食い違わないように）。
func roundScore(similarity float32) float64 {
	return math.Round(float64(similarity)*10000) / 10000
}

// candidate は、ほかの条件で残った1つの記録。射影（打刻の開始と終了など）は1つにまとめる。
type candidate struct {
	dataType    string
	updatedAt   int64
	relatedTime time.Time
}

// Search は、ほかの条件で残った記録 kyous のうち、検索文に意味の近いものを選ぶ。記録はコピーしない。
//
// モデルが無い・読めないときは0件で StatusModelUnavailable を返す（検索全体は失敗にしない）。
func Search(ctx context.Context, userID string, repositories *reps.GkillRepositories, options Options, kyous iter.Seq[*reps.Kyou]) (*Result, error) {
	result := &Result{Options: options, Matches: map[string]Match{}}
	candidates := map[string]candidate{}
	for kyou := range kyous {
		current, exist := candidates[kyou.ID]
		if !exist || kyou.RelatedTime.After(current.relatedTime) {
			candidates[kyou.ID] = candidate{dataType: kyou.DataType, updatedAt: kyou.UpdateTime.Unix(), relatedTime: kyou.RelatedTime}
		}
	}
	result.CandidateRecords = len(candidates)
	if len(candidates) == 0 {
		// 検索文の計算を省く。モデルが無いことだけは伝える
		result.Status = StatusNoCandidates
		modelVersion, isAvailable := ModelVersion()
		if !isAvailable {
			result.Status = StatusModelUnavailable
		}
		result.ModelVersion = modelVersion
		return result, nil
	}
	vector, modelVersion, err := sharedModel.embedQuery(ctx, options.Text)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		if !errors.Is(err, errNoModel) {
			slog.Log(ctx, gkill_log.Error, "error at load or run semantic model", "error", fmt.Sprintf("%q", err))
		}
		result.Status = StatusModelUnavailable
		return result, nil
	}
	result.ModelVersion = modelVersion

	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	sources, err := state.resolveTexts(ctx, repositories, candidates)
	if err != nil {
		return nil, err
	}

	scored, err := state.score(ctx, modelVersion, vector, candidates, sources, result)
	if err != nil {
		return nil, err
	}
	result.selectNearest(scored)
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

// scoredRecord は、しきい値に届いた1つの記録と、その中でいちばん近かった文。
type scoredRecord struct {
	id          string
	key         textKey
	score       float64
	relatedTime time.Time
}

// score は全部の候補の近さを計算し、しきい値に届いた記録を返す。数えた件数は result に入れる。
func (s *userState) score(ctx context.Context, modelVersion string, query []float32, candidates map[string]candidate, sources textSources, result *Result) ([]scoredRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vectors, err := s.openVectors(modelVersion)
	if err != nil {
		return nil, err
	}
	scored := []scoredRecord{}
	best := -math.MaxFloat64
	// 同じ文の記録（毎日の打刻・通知など）は多いので、1つの文の計算は1回で済ませる
	scoreOfText := map[textKey]float64{}
	count := 0
	for id, c := range candidates {
		if count++; count%1024 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		record := scoredRecord{id: id, relatedTime: c.relatedTime}
		hasText, isFound, isPending := false, false, false
		compare := func(key textKey) {
			hasText = true
			score, isKnown := scoreOfText[key]
			if !isKnown {
				similarity, exist := vectors.similarity(query, key)
				if !exist {
					isPending = true
					return
				}
				score = roundScore(similarity)
				scoreOfText[key] = score
			}
			if !isFound || score > record.score {
				record.key, record.score, isFound = key, score, true
			}
		}
		if text := s.texts[sources.textIDOf(id)]; text.hasText {
			compare(text.key)
		}
		for _, key := range sources.attached[id] {
			compare(key)
		}
		if !hasText {
			result.NoTextRecords++
		}
		if isPending {
			result.PendingRecords++
		}
		if !isFound {
			continue
		}
		result.PreparedRecords++
		best = max(best, record.score)
		if record.score >= result.Options.MinScore {
			scored = append(scored, record)
		}
	}
	if result.PreparedRecords != 0 {
		result.BestScore = &best
	}
	return scored, nil
}

// selectNearest は、近い順に並べて順位を付け、TopK と MaxPerText で絞って Matches に入れる。
func (r *Result) selectNearest(scored []scoredRecord) {
	slices.SortFunc(scored, func(a, b scoredRecord) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			slices.Compare(a.key[:], b.key[:]),
			b.relatedTime.Compare(a.relatedTime),
			strings.Compare(a.id, b.id))
	})
	rank, recordsOfText := 0, 0
	for i, record := range scored {
		if i == 0 || record.key != scored[i-1].key {
			if r.Options.TopK > 0 && r.MatchedTexts >= r.Options.TopK {
				break
			}
			r.MatchedTexts++
			recordsOfText = 0
			if i == 0 || record.score != scored[i-1].score {
				rank = r.MatchedTexts
			}
		}
		if recordsOfText++; r.Options.MaxPerText > 0 && recordsOfText > r.Options.MaxPerText {
			continue
		}
		r.Matches[record.id] = Match{Score: record.score, Rank: rank, key: record.key}
	}
}

// PendingText は、まだベクトルの無い文。
type PendingText struct {
	Key  string
	Text string
}

// PendingTexts は、まだベクトルの無い文を新しい記録のものから limit 件まで返す。total は全部の数。
//
// kyous が nil なら利用者の全部の記録、そうでなければその記録だけが対象。
func PendingTexts(ctx context.Context, userID string, repositories *reps.GkillRepositories, modelVersion string, kyous []reps.Kyou, limit int) (pending []PendingText, total int, err error) {
	texts, err := readAllTexts(ctx, repositories, kyous)
	if err != nil {
		return nil, 0, err
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, 0, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	vectors, err := state.openVectors(modelVersion)
	if err != nil {
		return nil, 0, err
	}
	slices.SortFunc(texts, func(a, b recordText) int {
		return cmp.Or(b.RelatedTime.Compare(a.RelatedTime), strings.Compare(a.ID, b.ID), strings.Compare(a.Text, b.Text))
	})
	seen := map[textKey]struct{}{}
	pending = []PendingText{}
	for _, text := range texts {
		key := keyOfText(text.Text)
		if _, exist := seen[key]; exist || vectors.has(key) {
			continue
		}
		seen[key] = struct{}{}
		if len(pending) < limit {
			pending = append(pending, PendingText{Key: key.String(), Text: text.Text})
		}
	}
	return pending, len(seen), nil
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

// AddVectors は計算されたベクトルを保存する。鍵は PendingText.Key。
func AddVectors(userID string, modelVersion string, vectors map[string][]float32) error {
	if current, ok := ModelVersion(); !ok || current != modelVersion {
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
	store, err := state.openVectors(modelVersion)
	if err != nil {
		return err
	}
	return store.add(byKey)
}

// RemoveUnusedVectors は、どの記録の文でもなくなって長く経ったベクトルを消し、消した件数を返す。
func RemoveUnusedVectors(ctx context.Context, userID string, repositories *reps.GkillRepositories, modelVersion string) (int, error) {
	texts, err := readAllTexts(ctx, repositories, nil)
	if err != nil {
		return 0, err
	}
	used := make(map[textKey]struct{}, len(texts))
	for _, text := range texts {
		used[keyOfText(text.Text)] = struct{}{}
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return 0, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	store, err := state.openVectors(modelVersion)
	if err != nil {
		return 0, err
	}
	return store.sweep(used, time.Now())
}

// CacheDir は利用者のベクトルの置き場所を返す。
func CacheDir(userID string) (string, error) {
	return reps.UserCacheDir(CacheDirName, userID)
}

// userState は1利用者ぶんの、メモリに持っているもの。どれも作り直せるので、使わなくなったら捨てる。
type userState struct {
	mu      sync.Mutex
	dir     string
	vectors *vectorStore
	// texts は記録の ID → その記録の文。更新時刻が変わっていなければ読み直さない
	texts map[string]cachedText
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
		state = &userState{dir: dir, texts: map[string]cachedText{}}
		states[dir] = state
	}
	releaseWhenIdle()
	return state, nil
}

// idleReleaseDuration のあいだ意味検索が使われなければ、モデルとベクトルをメモリから手放す
// （合わせて数百 MB になるので、持ったままにしない。次に使うときに読み直しても1秒ほど）。
const idleReleaseDuration = 10 * time.Minute

var idleTimer *time.Timer

// releaseWhenIdle は手放す時刻を先へ延ばす。statesMu を持った状態で呼ぶ。
func releaseWhenIdle() {
	if idleTimer == nil {
		idleTimer = time.AfterFunc(idleReleaseDuration, ReleaseMemory)
		return
	}
	idleTimer.Reset(idleReleaseDuration)
}

// ReleaseMemory は、メモリに持っているものを全部手放す。使っている最中の検索はそのまま終わる。
func ReleaseMemory() {
	statesMu.Lock()
	clear(states)
	statesMu.Unlock()
	if err := sharedModel.release(); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at close semantic model", "error", fmt.Sprintf("%q", err))
	}
}

// openVectors はファイルのベクトルを返す。ファイルが変わっていなければ読み直さない。mu を持った状態で呼ぶ。
func (s *userState) openVectors(modelVersion string) (*vectorStore, error) {
	if s.vectors != nil && s.vectors.modelVersion == modelVersion && !s.vectors.isStale() {
		return s.vectors, nil
	}
	vectors, err := openVectorStore(filepath.Join(s.dir, vectorsFileName), modelVersion)
	if err != nil {
		return nil, err
	}
	s.vectors = vectors
	return vectors, nil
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
		// 最新版の表に載らない種類（git のコミット）は、書き換わらないので 0 でよい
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
	for _, text := range attachedTexts {
		if _, exist := candidates[text.ID]; exist {
			sources.attached[text.ID] = append(sources.attached[text.ID], keyOfText(text.Text))
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for id, updatedAt := range missing {
		// 文の無い記録も「無かった」と覚える（覚えないと、検索のたびに読み直す）
		key, hasText := read[id]
		s.texts[id] = cachedText{updatedAt: updatedAt, key: key, hasText: hasText}
	}
	return sources, nil
}
