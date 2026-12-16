// Package semantic_search は意味検索（FindQuery.SemanticText）の本体。
//
//   - 検索: 期間・タグなどで残った記録を、検索文との近さで上位だけに絞る（Filter）
//   - 作成: まだベクトルの無い文を渡し（PendingTexts）、計算された結果を受け取る（AddVectors）
//
// サーバは記録のベクトルを自分では作らない（重いので、利用者が generate_semantic_cache を動かしたときだけ作る）。
// ファイルに書くのはサーバだけで、generate_semantic_cache は API の向こうで計算だけをする。
//
// 経緯と却下案: documents/adr/0118-semantic-search-runs-in-process.md
package semantic_search

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// CacheDirName はベクトルの置き場所（$GKILL_HOME/caches の下）。
const CacheDirName = "semantic_cache"

const (
	// maxMatchedTexts は残す文の数。意味検索には「一致しない」が無く、どの記録にも近さが付くので、数で切る。
	// 違う文で数える（同じ文の打刻が何百件あっても、ほかの文が押し出されない）
	maxMatchedTexts = 30
	// maxRecordsPerText は同じ文の記録を何件まで出すか（新しいほうから）
	maxRecordsPerText = 5
)

// ErrModelVersionMismatch は、送られてきたベクトルが今のモデルのものではないことを表す。
var ErrModelVersionMismatch = errors.New("semantic model version mismatch")

// IsAvailable は意味検索を使えるか（モデルが置いてあるか）を返す。
func IsAvailable() bool {
	_, ok := external_tools.LookupSemanticModel(semantic.FileNames)
	return ok
}

// ModelVersion は今置いてあるモデルの版を返す。無ければ false。
func ModelVersion() (string, bool) {
	model, ok := external_tools.LookupSemanticModel(semantic.FileNames)
	return model.Version, ok
}

// Filter は、ほかの条件で残った記録 kyous のうち、query に意味の近いものだけを返す。
//
// モデルが無い・読めないときは0件を返し、理由は WithReport の記録に残す（検索全体は失敗にしない）。
func Filter(ctx context.Context, userID string, repositories *reps.GkillRepositories, query string, kyous map[string][]reps.Kyou) (map[string][]reps.Kyou, error) {
	if len(kyous) == 0 {
		// 検索文の計算を省く。モデルが無いことだけは伝える
		if !IsAvailable() {
			reportUnavailable(ctx)
		}
		return map[string][]reps.Kyou{}, nil
	}
	vector, modelVersion, err := sharedModel.embedQuery(ctx, query)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		if !errors.Is(err, errNoModel) {
			slog.Log(ctx, gkill_log.Error, "error at load or run semantic model", "error", fmt.Sprintf("%q", err))
		}
		reportUnavailable(ctx)
		return map[string][]reps.Kyou{}, nil
	}

	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	textsOfRecord, err := state.resolveTexts(ctx, repositories, kyous)
	if err != nil {
		return nil, err
	}

	state.mu.Lock()
	defer state.mu.Unlock()
	vectors, err := state.openVectors(modelVersion)
	if err != nil {
		return nil, err
	}
	matches := make([]match, 0, len(textsOfRecord))
	pendingRecords := 0
	for id, keys := range textsOfRecord {
		best := match{id: id, relatedTime: kyous[id][0].RelatedTime}
		isFound, isPending := false, false
		for _, key := range keys {
			similarity, exist := vectors.similarity(vector, key)
			if !exist {
				isPending = true
				continue
			}
			if !isFound || similarity > best.similarity {
				best.key, best.similarity, isFound = key, similarity, true
			}
		}
		if isPending {
			pendingRecords++
		}
		if isFound {
			matches = append(matches, best)
		}
	}
	reportPendingRecords(ctx, pendingRecords)

	selected := map[string][]reps.Kyou{}
	for _, id := range selectNearest(matches) {
		// 選んだ記録の射影（打刻の開始と終了など）は全部残す
		selected[id] = kyous[id]
	}
	return selected, nil
}

// match は1つの記録と、その中でいちばん近かった文。
type match struct {
	id          string
	key         textKey
	similarity  float32
	relatedTime time.Time
}

func selectNearest(matches []match) []string {
	byText := map[textKey][]match{}
	for _, m := range matches {
		byText[m.key] = append(byText[m.key], m)
	}
	texts := make([][]match, 0, len(byText))
	for _, records := range byText {
		texts = append(texts, records)
	}
	slices.SortFunc(texts, func(a, b []match) int {
		return cmp.Or(cmp.Compare(b[0].similarity, a[0].similarity), slices.Compare(a[0].key[:], b[0].key[:]))
	})
	ids := []string{}
	for _, records := range texts[:min(len(texts), maxMatchedTexts)] {
		slices.SortFunc(records, func(a, b match) int {
			return cmp.Or(b.relatedTime.Compare(a.relatedTime), strings.Compare(a.id, b.id))
		})
		for _, record := range records[:min(len(records), maxRecordsPerText)] {
			ids = append(ids, record.id)
		}
	}
	return ids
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

// resolveTexts は記録の ID → その記録の文（自分の文と、付いているテキスト）を返す。文の無い記録は載らない。
func (s *userState) resolveTexts(ctx context.Context, repositories *reps.GkillRepositories, kyous map[string][]reps.Kyou) (map[string][]textKey, error) {
	// 文を読む記録の ID → 更新時刻。リポストは元の記録のほうを読む
	wanted := make(map[string]int64, len(kyous))
	idsByKind := map[string][]string{}
	repostIDs := map[string]struct{}{}
	for id, entries := range kyous {
		if len(entries) == 0 {
			continue
		}
		kind := kindOfDataType(entries[0].DataType)
		switch {
		case kind == kindReKyou || kind == kindMiReKyou:
			repostIDs[id] = struct{}{}
		case textReaders[kind] != nil:
			wanted[id] = entries[0].UpdateTime.Unix()
			idsByKind[kind] = append(idsByKind[kind], id)
		}
	}
	targets := map[string]string{}
	if len(repostIDs) != 0 {
		var err error
		targets, err = readRepostTargets(ctx, repositories, func(id string) bool { _, exist := repostIDs[id]; return exist })
		if err != nil {
			return nil, err
		}
	}
	targetIDs := []string{}
	for _, targetID := range targets {
		if _, exist := wanted[targetID]; exist {
			continue
		}
		// 元の記録が直されてもリポストの更新時刻は変わらないので、元の記録の更新時刻で見る。
		// 最新版の表に載らない種類（git のコミット）は、書き換わらないので 0 でよい
		updatedAt := int64(0)
		if address, exist := repositories.GetLatestDataRepositoryAddress(targetID); exist {
			updatedAt = address.DataUpdateTime.Unix()
		}
		wanted[targetID] = updatedAt
		targetIDs = append(targetIDs, targetID)
	}
	// リポストの元の記録は種類が分からないので、どの種類からも探す
	for kind := range textReaders {
		idsByKind[kind] = append(idsByKind[kind], targetIDs...)
	}

	s.mu.Lock()
	isCached := func(id string) bool {
		text, exist := s.texts[id]
		return exist && text.updatedAt == wanted[id]
	}
	missing := map[string]struct{}{}
	for kind, ids := range idsByKind {
		idsByKind[kind] = slices.DeleteFunc(ids, isCached)
		for _, id := range idsByKind[kind] {
			missing[id] = struct{}{}
		}
	}
	s.mu.Unlock()

	// 読むあいだはロックを持たない（初回は全部の記録を読むので、ほかの検索を待たせない）
	read := map[string]textKey{}
	for kind, ids := range idsByKind {
		if len(ids) == 0 {
			continue
		}
		texts, err := readTexts(ctx, repositories, kind, ids)
		if err != nil {
			return nil, err
		}
		for _, text := range texts {
			if _, exist := missing[text.ID]; exist {
				read[text.ID] = keyOfText(text.Text)
			}
		}
	}
	attachedTexts, err := readAttachedTexts(ctx, repositories)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range missing {
		// 文の無い記録も「無かった」と覚える（覚えないと、検索のたびに読み直す）
		key, hasText := read[id]
		s.texts[id] = cachedText{updatedAt: wanted[id], key: key, hasText: hasText}
	}
	keysOfRecord := make(map[string][]textKey, len(kyous))
	for id, entries := range kyous {
		if len(entries) == 0 {
			continue
		}
		textID := id
		if targetID, isRepost := targets[id]; isRepost {
			textID = targetID
		}
		if text := s.texts[textID]; text.hasText {
			keysOfRecord[id] = append(keysOfRecord[id], text.key)
		}
	}
	for _, text := range attachedTexts {
		if entries := kyous[text.ID]; len(entries) != 0 {
			keysOfRecord[text.ID] = append(keysOfRecord[text.ID], keyOfText(text.Text))
		}
	}
	return keysOfRecord, nil
}
