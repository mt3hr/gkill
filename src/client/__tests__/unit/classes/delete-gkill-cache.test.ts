/**
 * delete-gkill-cache.ts tests.
 * Mocks the Cache API (globalThis.caches).
 */
import { vi } from 'vitest'

// jsdom Request requires absolute URLs; patch to accept relative
const OriginalRequest = globalThis.Request
globalThis.Request = class extends OriginalRequest {
  constructor(input: RequestInfo | URL, init?: RequestInit) {
    const url = typeof input === 'string' && !input.startsWith('http') ? `http://localhost${input}` : input
    super(url, init)
  }
} as typeof Request

// Mock the Cache API
const mockCacheDelete = vi.fn().mockResolvedValue(true)
const mockCacheMatch = vi.fn().mockResolvedValue(undefined)
const mockCache = {
  delete: mockCacheDelete,
  match: mockCacheMatch,
  put: vi.fn(),
  add: vi.fn(),
  addAll: vi.fn(),
  keys: vi.fn(),
  matchAll: vi.fn(),
}
const mockCachesOpen = vi.fn().mockResolvedValue(mockCache)
const mockCachesDelete = vi.fn().mockResolvedValue(true)

Object.defineProperty(globalThis, 'caches', {
  configurable: true,
  value: {
    open: mockCachesOpen,
    delete: mockCachesDelete,
    has: vi.fn(),
    keys: vi.fn(),
    match: vi.fn(),
  },
  writable: true,
})

import delete_gkill_kyou_cache, {
  delete_gkill_all_tag_names_cache,
  delete_gkill_attached_datas_cache,
  delete_gkill_config_cache,
  delete_gkill_kyou_caches,
} from '@/classes/delete-gkill-cache'

beforeEach(() => {
  vi.clearAllMocks()
})

describe('delete_gkill_kyou_cache', () => {
  test('deletes cache entries for all 16 data types when id provided', async () => {
    await delete_gkill_kyou_cache('test-id')
    expect(mockCachesOpen).toHaveBeenCalledWith('gkill-post-kyou-cache')
    expect(mockCacheDelete).toHaveBeenCalledTimes(16)
  })

  test('constructs correct cache key format /cache/api/{type}/{id}', async () => {
    await delete_gkill_kyou_cache('abc-123')
    const firstCallArg = mockCacheDelete.mock.calls[0][0]
    expect(firstCallArg).toBeInstanceOf(Request)
    expect(firstCallArg.url).toContain('/cache/api/kyou/abc-123')
  })

  test('deletes entire cache when id is null', async () => {
    await delete_gkill_kyou_cache(null)
    expect(mockCachesDelete).toHaveBeenCalledWith('gkill-post-kyou-cache')
    expect(mockCacheDelete).not.toHaveBeenCalled()
  })

  // 待たずに返すと、呼び出し元が始めた再取得が消し終わる前にキャッシュへ
  // 書き戻し、その新しい応答ごと消える
  test('awaits the whole-cache deletion before resolving', async () => {
    let finish_delete: (value: boolean) => void = () => { }
    mockCachesDelete.mockReturnValueOnce(new Promise<boolean>((resolve) => { finish_delete = resolve }))

    let settled = false
    const deleting = delete_gkill_kyou_cache(null).then(() => { settled = true })
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(settled).toBe(false)

    finish_delete(true)
    await deleting
    expect(settled).toBe(true)
  })
})

describe('delete_gkill_config_cache', () => {
  test('deletes cache entries for all 4 config types', async () => {
    await delete_gkill_config_cache()
    expect(mockCacheDelete).toHaveBeenCalledTimes(4)
  })

  test('opens gkill-post-config-cache', async () => {
    await delete_gkill_config_cache()
    expect(mockCachesOpen).toHaveBeenCalledWith('gkill-post-config-cache')
  })

  test('constructs correct cache key format /cache/api/{type}', async () => {
    await delete_gkill_config_cache()
    const firstCallArg = mockCacheDelete.mock.calls[0][0]
    expect(firstCallArg).toBeInstanceOf(Request)
    expect(firstCallArg.url).toContain('/cache/api/application_config')
  })
})

// HTTPS でも localhost でもない URL で開いたブラウザには Cache API が無い（変数 caches が定義されない）。
// 例外にすると、設定のキャッシュを消すログイン画面を開いただけで、エラーが画面に出る
describe('Cache API が無いブラウザ', () => {
  const original_caches = Object.getOwnPropertyDescriptor(globalThis, 'caches')!

  beforeEach(() => {
    Object.defineProperty(globalThis, 'caches', { value: undefined, configurable: true, writable: true })
  })
  afterEach(() => {
    Object.defineProperty(globalThis, 'caches', original_caches)
  })

  test.each<[string, () => Promise<void>]>([
    ['1件の Kyou', () => delete_gkill_kyou_cache('test-id')],
    ['全部の Kyou', () => delete_gkill_kyou_cache(null)],
    ['複数の Kyou', () => delete_gkill_kyou_caches(['id-a', 'id-b'])],
    ['設定', () => delete_gkill_config_cache()],
    ['タグ名一覧', () => delete_gkill_all_tag_names_cache()],
    ['付随データ', () => delete_gkill_attached_datas_cache('target-id')],
  ])('%s のキャッシュの削除は何もせずに終わる', async (_name, delete_cache) => {
    await expect(delete_cache()).resolves.toBeUndefined()
    expect(mockCachesOpen).not.toHaveBeenCalled()
    expect(mockCachesDelete).not.toHaveBeenCalled()
  })
})
