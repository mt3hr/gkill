import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  CHUNK_RELOAD_AT_KEY,
  CHUNK_RELOAD_SUPPRESS_MS,
  handle_vite_preload_error,
  should_reload_after_chunk_error,
} from '@/classes/chunk-load-recovery'

describe('should_reload_after_chunk_error', () => {
  it('前に読み込み直していなければ読み込み直す', () => {
    expect(should_reload_after_chunk_error(null, 1_000_000)).toBe(true)
  })

  it('読み込み直した直後の2回目は読み込み直さない（繰り返さない）', () => {
    expect(should_reload_after_chunk_error('1000000', 1_000_000 + CHUNK_RELOAD_SUPPRESS_MS - 1)).toBe(false)
  })

  it('時間がたてばまた読み込み直す（次のバージョンの入れ替え）', () => {
    expect(should_reload_after_chunk_error('1000000', 1_000_000 + CHUNK_RELOAD_SUPPRESS_MS)).toBe(true)
  })

  it('覚えた値が読めない・時計が戻ったときは読み込み直す', () => {
    expect(should_reload_after_chunk_error('abc', 1_000_000)).toBe(true)
    expect(should_reload_after_chunk_error('2000000', 1_000_000)).toBe(true)
  })
})

describe('handle_vite_preload_error', () => {
  const reload = vi.fn()
  const original_location = window.location

  beforeEach(() => {
    window.sessionStorage.clear()
    reload.mockReset()
    Object.defineProperty(window, 'location', { configurable: true, value: { ...original_location, reload } })
  })

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: original_location })
  })

  it('1回目は既定の動作を止めて読み込み直し、2回目は例外をそのまま通す', () => {
    const first = new Event('vite:preloadError', { cancelable: true })
    handle_vite_preload_error(first)
    expect(first.defaultPrevented).toBe(true)
    expect(reload).toHaveBeenCalledTimes(1)
    expect(window.sessionStorage.getItem(CHUNK_RELOAD_AT_KEY)).not.toBeNull()

    const second = new Event('vite:preloadError', { cancelable: true })
    handle_vite_preload_error(second)
    expect(second.defaultPrevented).toBe(false)
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
