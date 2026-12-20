package semantic_search

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

var errNoModel = errors.New("semantic model is not installed")

// maxCachedQueries は、計算した検索文を覚えておく数。画面は同じ条件で何度も検索し直す
// （記録を足した後・列を開き直したとき）ので、そのたびに計算しない。
const maxCachedQueries = 32

// sharedModel は、プロセスで1つだけ持つモデル。検索文の計算にしか使わない。
var sharedModel modelHolder

// modelHolder は、最初に使うときにモデルを読み込んで持っておく。
// 検索文は短く1つ1秒もかからないので、同時に来たときは順番に計算する。
type modelHolder struct {
	mu      sync.Mutex
	model   *semantic.Model
	version string
	dir     string
	queries map[string][]float32
}

// embedQuery は検索文のベクトルと、計算したモデルのバージョンを返す。モデルが無ければ errNoModel、使わない設定なら ErrDisabled。
func (h *modelHolder) embedQuery(ctx context.Context, text string) ([]float32, string, error) {
	installed, ok := external_tools.LookupSemanticModel()
	if !ok {
		return nil, "", errors.Join(errNoModel, h.release())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	// 動いている間に「使わない」に変わったとき、手放した直後に読み込み直さない
	if !IsEnabled() {
		return nil, "", ErrDisabled
	}
	if h.model == nil || h.version != installed.Version || h.dir != installed.Dir {
		if err := h.releaseLocked(); err != nil {
			return nil, "", err
		}
		model, err := semantic.Load(installed.Dir)
		if err != nil {
			return nil, "", fmt.Errorf("error at load semantic model: %w", err)
		}
		h.model, h.version, h.dir, h.queries = model, installed.Version, installed.Dir, map[string][]float32{}
	}
	if vector, exist := h.queries[text]; exist {
		return vector, h.version, nil
	}
	vector, err := h.model.EmbedQuery(ctx, text)
	if err != nil {
		return nil, "", fmt.Errorf("error at embed semantic query: %w", err)
	}
	if len(h.queries) >= maxCachedQueries {
		clear(h.queries)
	}
	h.queries[text] = vector
	return vector, h.version, nil
}

func (h *modelHolder) release() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.releaseLocked()
}

func (h *modelHolder) releaseLocked() error {
	if h.model == nil {
		return nil
	}
	err := h.model.Close()
	h.model, h.queries = nil, nil
	return err
}
