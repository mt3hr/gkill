package semantic_search

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// queryEngineThreads は、検索文の計算に使う CPU の数の上限。1文は1秒もかからないので、多くしない
// （gkill のほかの操作を待たせない）。
const queryEngineThreads = 4

// sharedImageModel は、画像を探す検索文を計算するもの。画像そのものの計算は generate_semantic_cache がする。
var sharedImageModel imageModelHolder

// imageModelHolder は、最初に使うときに llama-server を起動して持っておく。画像の部品は読まない（メモリが半分で済む）。
type imageModelHolder struct {
	mu      sync.Mutex
	engine  *semantic_engine.Engine
	model   external_tools.SemanticImageModel
	queries map[string][]float32
	// retryAfter は、起動に失敗した後、次に試すまで待つ時刻（検索のたびに何十秒も待たせない）
	retryAfter time.Time
	lastErr    error
}

const imageEngineRetryInterval = time.Minute

// embedQuery は検索文のベクトルと、計算したモデルのバージョンを返す。モデルが無ければ errNoModel、使わない設定なら ErrDisabled。
func (h *imageModelHolder) embedQuery(ctx context.Context, text string) ([]float32, string, error) {
	installed, ok := external_tools.LookupSemanticImageModel()
	if !ok {
		return nil, "", errors.Join(errNoModel, h.release())
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !IsEnabled() {
		return nil, "", ErrDisabled
	}
	if h.model != installed {
		if err := h.releaseLocked(); err != nil {
			return nil, "", err
		}
		h.model, h.queries, h.retryAfter = installed, map[string][]float32{}, time.Time{}
	}
	if vector, exist := h.queries[text]; exist {
		return vector, installed.Version, nil
	}
	if time.Now().Before(h.retryAfter) {
		return nil, "", h.lastErr
	}
	// 動いていたものが外から止められていることもあるので、1回だけ起動し直す
	for attempt := range 2 {
		if h.engine == nil {
			engine, err := semantic_engine.Start(ctx, installed.EngineConfig(min(queryEngineThreads, max(1, runtime.NumCPU()/2)), false))
			if err != nil {
				if ctx.Err() == nil {
					h.lastErr, h.retryAfter = err, time.Now().Add(imageEngineRetryInterval)
				}
				return nil, "", err
			}
			h.engine = engine
		}
		vector, err := h.engine.EmbedQuery(ctx, text)
		if err == nil {
			if len(h.queries) >= maxCachedQueries {
				clear(h.queries)
			}
			h.queries[text] = vector
			return vector, installed.Version, nil
		}
		if ctx.Err() != nil || errors.Is(err, semantic_engine.ErrRejected) || attempt == 1 {
			return nil, "", fmt.Errorf("error at embed image search query: %w", err)
		}
		if err := h.engine.Close(); err != nil {
			return nil, "", err
		}
		h.engine = nil
	}
	return nil, "", errNoModel // ここには来ない
}

func (h *imageModelHolder) release() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	err := h.releaseLocked()
	h.model = external_tools.SemanticImageModel{}
	return err
}

func (h *imageModelHolder) releaseLocked() error {
	if h.engine == nil {
		return nil
	}
	err := h.engine.Close()
	h.engine = nil
	return err
}
