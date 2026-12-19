package rep_cache_updater

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const defaultDebounce = 300 * time.Millisecond

// --- global watcher hub (single watcher, single event loop) ---

var (
	globalOnce sync.Once
	globalHub  *watcherHub
	globalErr  error

	instanceSeq uint64
)

type watcherHub struct {
	w *fsnotify.Watcher

	m       sync.RWMutex
	targets map[string]*watchTargetEntry // keySlash -> entry
	states  map[string]*targetState      // keySlash -> state

	debounce time.Duration
}

type targetState struct {
	timer    *time.Timer
	updating bool
	dirty    bool

	// skippedWhilePaused は、skip(一時停止)中にファイル変更イベントを無視したことを覚えておくフラグ。
	// 再開時(SetSkipIDFのカウント0復帰)のcatch-upでこのターゲットだけ更新スキャンをキックするために使う。
	// 停止中でない全ターゲットを毎回作り直す不要なフルリビルドを避けるためのフラグ。
	skippedWhilePaused bool
}

func getHub() (*watcherHub, error) {
	globalOnce.Do(func() {
		w, err := fsnotify.NewWatcher()
		if err != nil {
			globalErr = err
			return
		}
		h := &watcherHub{
			w:        w,
			targets:  map[string]*watchTargetEntry{},
			states:   map[string]*targetState{},
			debounce: defaultDebounce,
		}
		globalHub = h
		go h.runEventLoop()
	})
	return globalHub, globalErr
}

func normalizeKey(p string) string {
	return filepath.ToSlash(filepath.Clean(p))
}

func normalizeOSPath(p string) string {
	// filename may be slash-based; convert to OS style just in case.
	return filepath.Clean(filepath.FromSlash(p))
}

// --- public ctor ---

func NewFileRepCacheUpdater(skip *atomic.Int64) (FileRepCacheUpdater, error) {
	h, err := getHub()
	if err != nil {
		return nil, err
	}
	id := atomic.AddUint64(&instanceSeq, 1)

	return &fileRepCacheUpdaterImpl{
		hub:     h,
		skip:    skip,
		instID:  id,
		entries: map[string]struct{}{}, // local bookkeeping: "keySlash|userID"
	}, nil
}

// --- updater instance (thin wrapper over global hub) ---

type fileRepCacheUpdaterImpl struct {
	m sync.RWMutex

	hub    *watcherHub
	skip   *atomic.Int64
	instID uint64

	// local bookkeeping (so Register double-call in same instance doesn't multiply owners)
	entries map[string]struct{} // "keySlash|userID"
}

func (f *fileRepCacheUpdaterImpl) ownerKey(userID string) string {
	// distinct per NewFileRepCacheUpdater() instance
	return fmt.Sprintf("%d|%s", f.instID, userID)
}

func (f *fileRepCacheUpdaterImpl) localKey(keySlash, userID string) string {
	return keySlash + "|" + userID
}

func (f *fileRepCacheUpdaterImpl) RegisterWatchFileRep(rep CacheUpdatable, filename string, ignoreFilePrefixes []string, userID string) error {
	key := normalizeKey(filename)

	f.m.Lock()
	lk := f.localKey(key, userID)
	if _, ok := f.entries[lk]; ok {
		f.m.Unlock()
		return nil
	}
	f.entries[lk] = struct{}{}
	f.m.Unlock()

	return f.hub.register(f.ownerKey(userID), rep, filename, ignoreFilePrefixes, f.skip)
}

func (f *fileRepCacheUpdaterImpl) RemoveWatchFileRep(filename string, userID string) error {
	key := normalizeKey(filename)

	f.m.Lock()
	lk := f.localKey(key, userID)
	if _, ok := f.entries[lk]; !ok {
		f.m.Unlock()
		return nil
	}
	delete(f.entries, lk)
	f.m.Unlock()

	return f.hub.unregister(f.ownerKey(userID), filename)
}

// KickAllPendingUpdates は、skip中に無視した変更を持つターゲットだけ更新スキャンを1回キックする。
// SetSkipIDFがカウント0へ戻ったときの取りこぼし防止catch-upから呼ばれる。
func (f *fileRepCacheUpdaterImpl) KickAllPendingUpdates() {
	f.hub.kickAllPendingUpdates()
}

// Close は「このインスタンスが登録した分を解除する」だけ。
// グローバル watcher は Close しない（＝ private で運用）。
func (f *fileRepCacheUpdaterImpl) Close() error {
	f.m.Lock()
	keys := make([]string, 0, len(f.entries))
	for lk := range f.entries {
		keys = append(keys, lk)
	}
	f.entries = map[string]struct{}{}
	f.m.Unlock()

	// lk = "keySlash|userID"
	for _, lk := range keys {
		// split last '|'
		sep := -1
		for i := len(lk) - 1; i >= 0; i-- {
			if lk[i] == '|' {
				sep = i
				break
			}
		}
		if sep <= 0 {
			continue
		}
		keySlash := lk[:sep]
		userID := lk[sep+1:]

		// keySlash is normalized; but hub.unregister expects filename-ish.
		_ = f.hub.unregister(f.ownerKey(userID), keySlash)
	}

	return nil
}

// --- hub operations ---

func (h *watcherHub) register(ownerKey string, rep CacheUpdatable, filename string, ignoreFilePrefixes []string, skip *atomic.Int64) error {
	key := normalizeKey(filename)
	osPath := normalizeOSPath(filename)

	h.m.Lock()
	defer h.m.Unlock()

	target, ok := h.targets[key]
	if !ok {
		// start watch
		if err := h.w.Add(osPath); err != nil {
			return fmt.Errorf("error at add watch file. filename = %s: %w", filename, err)
		}
		target = newWatchTargetEntry(filename, ignoreFilePrefixes)
		h.targets[key] = target
	}
	target.addOwner(ownerKey, rep, skip, ignoreFilePrefixes)

	if _, ok := h.states[key]; !ok {
		h.states[key] = &targetState{}
	}
	return nil
}

func (h *watcherHub) unregister(ownerKey string, filename string) error {
	key := normalizeKey(filename)

	h.m.Lock()
	defer h.m.Unlock()

	target, ok := h.targets[key]
	if !ok {
		return nil
	}

	empty := target.removeOwner(ownerKey)
	if !empty {
		return nil
	}

	// stop timer
	if st, ok := h.states[key]; ok && st != nil && st.timer != nil {
		st.timer.Stop()
	}
	delete(h.states, key)

	// stop watch
	_ = h.w.Remove(normalizeOSPath(target.filename))
	delete(h.targets, key)

	return nil
}

// --- single event loop ---

func (h *watcherHub) runEventLoop() {
	for {
		select {
		case event, ok := <-h.w.Events:
			if !ok {
				return
			}

			// Normalize routing key
			evKey := normalizeKey(event.Name)

			h.m.Lock()
			target := h.targets[evKey]
			h.m.Unlock()
			if target == nil {
				continue
			}

			// ignore paths
			if target.shouldIgnore(event.Name) {
				continue
			}

			// meaningful ops only
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename|fsnotify.Remove) == 0 {
				continue
			}

			// if all active owners are skipping, do nothing
			// ただし「無視した」ことは覚えておき、再開時のcatch-upで反映できるようにする
			if target.shouldSkipAll() {
				h.markSkippedWhilePaused(evKey)
				continue
			}

			h.scheduleUpdate(evKey)

		case err, ok := <-h.w.Errors:
			if !ok {
				return
			}
			slog.Log(context.Background(), gkill_log.Warn, "fsnotify error", "error", fmt.Sprintf("%q", err))
		}
	}
}

// markSkippedWhilePaused は、skip中に無視したイベントのターゲットにフラグを付ける。
func (h *watcherHub) markSkippedWhilePaused(key string) {
	h.m.Lock()
	defer h.m.Unlock()

	// 監視対象でなくなっていたら何もしない
	if _, ok := h.targets[key]; !ok {
		return
	}
	st, ok := h.states[key]
	if !ok {
		st = &targetState{}
		h.states[key] = st
	}
	st.skippedWhilePaused = true
}

// kickAllPendingUpdates は、skip中に無視した変更を持つターゲットだけ更新スキャンをキックする。
// フラグの付いていないターゲットは触らないので、変わっていないrepまでフルリビルドすることはない。
func (h *watcherHub) kickAllPendingUpdates() {
	h.m.Lock()
	keys := []string{}
	for key, st := range h.states {
		if st != nil && st.skippedWhilePaused {
			st.skippedWhilePaused = false
			keys = append(keys, key)
		}
	}
	h.m.Unlock()

	for _, key := range keys {
		h.scheduleUpdate(key)
	}
}

func (h *watcherHub) scheduleUpdate(key string) {
	h.m.Lock()
	defer h.m.Unlock()

	target := h.targets[key]
	if target == nil {
		return
	}

	st, ok := h.states[key]
	if !ok {
		st = &targetState{}
		h.states[key] = st
	}

	// If currently updating, just mark dirty (coalesce).
	if st.updating {
		st.dirty = true
		return
	}

	if st.timer != nil {
		st.timer.Reset(h.debounce)
		return
	}

	st.timer = time.AfterFunc(h.debounce, func() {
		h.triggerUpdate(key)
	})
}

func (h *watcherHub) triggerUpdate(key string) {
	go func() {
		h.runUpdateCoalesced(key)
	}()
}

func (h *watcherHub) runUpdateCoalesced(key string) {
	for {
		// snapshot
		h.m.Lock()
		target := h.targets[key]
		st := h.states[key]
		if target == nil || st == nil {
			h.m.Unlock()
			return
		}

		// timer fired
		st.timer = nil

		if st.updating {
			st.dirty = true
			h.m.Unlock()
			return
		}
		st.updating = true
		st.dirty = false

		reps := target.repsToUpdate() // already filtered by skip
		filename := target.filename
		h.m.Unlock()

		// execute UpdateCache outside lock
		for _, rep := range reps {
			if rep == nil {
				continue
			}
			if err := rep.UpdateCache(context.TODO()); err != nil {
				slog.Log(context.Background(), gkill_log.Debug, "error at update cache", "filename", fmt.Sprintf("%q", filename), "error", fmt.Sprintf("%q", err))
				// 継続するかは好み。ここは「他repは続ける」運用にしてる
			}
		}

		// finish & maybe rerun once
		h.m.Lock()
		st = h.states[key]
		if st == nil {
			h.m.Unlock()
			return
		}
		st.updating = false
		again := st.dirty
		st.dirty = false
		h.m.Unlock()

		if !again {
			return
		}
	}
}
