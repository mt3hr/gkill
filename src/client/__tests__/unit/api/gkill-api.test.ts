import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest'
import { readFileSync } from 'node:fs'
import { i18n } from '../../helpers/setup-i18n'
import { makeKmemo, makeMi, makeTag, makeURLog, makeNlog, makeLantana, makeText, makeShareKyousInfo } from '../../helpers/factory'

// Mock @/i18n before importing GkillAPI
vi.mock('@/i18n', () => ({ i18n }))

// Mock delete-gkill-cache to avoid Cache API / Request issues in jsdom
vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_all_tag_names_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_attached_datas_cache: vi.fn().mockResolvedValue(undefined),
}))

import { GkillAPI } from '@/classes/api/gkill-api'
import { delete_gkill_all_tag_names_cache, delete_gkill_attached_datas_cache } from '@/classes/delete-gkill-cache'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { ServerConfig } from '@/classes/datas/config/server-config'

describe('GkillAPI', () => {
  describe('singleton access', () => {
    test('get_instance returns a GkillAPI instance', () => {
      const api = GkillAPI.get_instance()
      expect(api).toBeInstanceOf(GkillAPI)
    })

    test('get_gkill_api returns a GkillAPI instance', () => {
      const api = GkillAPI.get_gkill_api()
      expect(api).toBeInstanceOf(GkillAPI)
    })

    test('get_instance returns the same instance on multiple calls', () => {
      const a = GkillAPI.get_instance()
      const b = GkillAPI.get_instance()
      expect(a).toBe(b)
    })
  })

  // エンドポイントのURLとHTTPメソッドは TypeScript 側(gkill-api.ts)と Go 側
  // (gkill_server_api_address.go の apiRoutes 表)で独立に書かれている。
  // 片方だけリネームするとビルドも type-check も通り、実行して 404 になって初めて気付く。
  // Go 側の表を基準にして、両者の集合を比較して防ぐ（ADR-0709）。
  //
  // かつては Go 側もアドレス定義と serve.go の登録が別々で、「定義はあるが未登録」の
  // 使われない定義（get_kftl_template / get_gkill_info）が TS 側にも揃って残り、この比較を
  // 通り抜けていた。表は登録そのものなので、表に載っている = 実行時に応答する。
  //
  // 「login_address は /api/login である」といった個別テストは定数の言い換えでしかなく、
  // このズレを検出できないので置き換えた。
  describe('endpoint address parity with Go', () => {
    const GO_ROUTES_FILE = 'src/server/gkill/api/gkill_server_api/gkill_server_api_address.go'
    const TS_API_FILE = 'src/client/classes/api/gkill-api.ts'

    // Webクライアント以外から呼び出されるため gkill-api.ts に無いのが正しいアドレス。
    const NON_WEB_CLIENT_ADDRESSES = [
      '/api/get_kyous_mcp', // MCPサーバ専用
      '/api/get_rep_infos_mcp', // MCPサーバ専用
      '/api/update_cache', // CLI の update_cache サブコマンド専用（main/common/common.go）
      '/api/get_semantic_pending_texts', // CLI の generate_semantic_cache サブコマンド専用（main/common/generate_semantic_cache.go）
      '/api/add_semantic_vectors', // 同上
      '/api/get_semantic_pending_files', // 同上（ファイルの中身。main/common/generate_semantic_files.go）
      '/api/add_semantic_files', // 同上
      '/api/report_semantic_cache_run', // 同上
      '/api/get_related_kyous', // MCPサーバ専用
      '/api/write_skill_file', // MCPサーバ専用（画面は upload_skill の丸ごと置き換えだけ。ADR-0634）
    ]

    // Go の表の1行 `{Path: "/api/login", Method: "POST", Auth: ..., Body: ..., Handler: g.HandleLogin},`
    // からパスとメソッドを読む。書式は gkill_server_api_address.go の冒頭コメントで決めている。
    function goRoutes(): Map<string, string> {
      const source = readFileSync(GO_ROUTES_FILE, 'utf8')
      const routes = new Map<string, string>()
      for (const m of source.matchAll(/\{Path:\s*"([^"]+)",\s*Method:\s*"(GET|POST)"/g)) {
        routes.set(m[1], m[2])
      }
      return routes
    }

    // クライアント側は `xxx_address` / `xxx_method` のフィールド対。
    // `/serviceWorker.js` だけは API ではない配信パスで、Go 側も表に載せていない。
    function clientRoutes(): Map<string, { address: string; method: string | undefined; prefix: string }> {
      const api = GkillAPI.get_instance() as unknown as Record<string, unknown>
      const routes = new Map<string, { address: string; method: string | undefined; prefix: string }>()
      for (const [key, value] of Object.entries(api)) {
        if (key.endsWith('_address') && typeof value === 'string' && value.startsWith('/api/')) {
          const prefix = key.slice(0, -'_address'.length)
          const method = api[`${prefix}_method`]
          routes.set(value, { address: value, method: typeof method === 'string' ? method : undefined, prefix })
        }
      }
      return routes
    }

    function clientMethodFieldPrefixes(): string[] {
      const api = GkillAPI.get_instance() as unknown as Record<string, unknown>
      return Object.keys(api)
        .filter((key) => key.endsWith('_method') && typeof api[key] === 'string')
        .map((key) => key.slice(0, -'_method'.length))
    }

    test('Goの表を読み取れている', () => {
      // 抽出の正規表現が実装の書き方とズレていないことの確認。
      // ここが0件のまま下のテストが通ると、何も検証していないことになる。
      expect(goRoutes().size).toBeGreaterThan(80)
    })

    test('クライアントのアドレスがすべてGoの表にも存在する', () => {
      const go = goRoutes()
      const missingInGo = [...clientRoutes().keys()].filter((address) => !go.has(address))

      expect(missingInGo, 'クライアントが呼び出すのにサーバが登録していないアドレス（404になる）').toEqual([])
    })

    test('Goの表のアドレスがすべてクライアントにも存在する', () => {
      const client = clientRoutes()
      const missingInClient = [...goRoutes().keys()]
        .filter((address) => !client.has(address))
        .filter((address) => !NON_WEB_CLIENT_ADDRESSES.includes(address))

      expect(missingInClient, 'サーバが登録しているのにクライアントが持っていないアドレス').toEqual([])
    })

    // 許容リストが古いまま残るのを防ぐ。サーバ側のルートが消えたら、リストも更新する必要がある。
    test('Webクライアント以外向けの許容リストが実在するアドレスだけを指している', () => {
      const go = goRoutes()
      const stale = NON_WEB_CLIENT_ADDRESSES.filter((address) => !go.has(address))

      expect(stale, 'サーバから消えたのでリストからも消すこと').toEqual([])
    })

    // xxx_address には同名の xxx_method が対になっている。
    // 相方の無い _method は、かつて存在したエンドポイントの残骸
    // （update_tag_struct_method 等が6件残っていた）。
    test('xxx_address と xxx_method が対になっている', () => {
      const routes = clientRoutes()
      const addressWithoutMethod = [...routes.values()]
        .filter((r) => r.method === undefined)
        .map((r) => `${r.prefix}_address`)
      expect(addressWithoutMethod, '対になる _method が無い').toEqual([])

      const api = GkillAPI.get_instance() as unknown as Record<string, unknown>
      const methodWithoutAddress = clientMethodFieldPrefixes()
        .filter((prefix) => typeof api[`${prefix}_address`] !== 'string')
        .map((prefix) => `${prefix}_method`)
      expect(methodWithoutAddress, '対になる _address が無い（消えたエンドポイントの残骸）').toEqual([])
    })

    test('クライアントのHTTPメソッドがGoの表と一致する', () => {
      const go = goRoutes()
      const mismatched = [...clientRoutes().values()]
        .filter((r) => go.has(r.address) && go.get(r.address) !== r.method)
        .map((r) => `${r.address}: client=${r.method} go=${go.get(r.address)}`)

      expect(mismatched, 'メソッドが違うと gorilla/mux が 405 を返す').toEqual([])
    })

    // gkill_fetch(this.X_address, { 'method': this.Y_method ... }) の X と Y が同じであること。
    // 別のメソッドをコピーして address だけ直した、を検出する（型は両方 string なので TS は通る）。
    test('gkill_fetch の address と method の指定が同じエンドポイントを指す', () => {
      const source = readFileSync(TS_API_FILE, 'utf8')
      const wired = [...source.matchAll(/gkill_fetch\(this\.(\w+)_address,\s*\{\s*'method':\s*this\.(\w+)_method/g)]
      expect(wired.length, '指定の抽出が0件（正規表現が実装の書き方とズレている）').toBeGreaterThan(80)

      const crossed = wired.filter((m) => m[1] !== m[2]).map((m) => `${m[1]}_address × ${m[2]}_method`)
      expect(crossed, 'address と method が別のエンドポイントを指している').toEqual([])
    })
  })

  // ServerConfig のフィールド名もエンドポイントと同じで、Go側(server_config.go の jsonタグ)と
  // TypeScript側(server-config.ts のフィールド)が独立に書かれている。
  // 片方だけ直すとビルドもtype-checkも通り、値が undefined で入ってこないことに実行するまで気付かない。
  // 実際 ur_log_timeout/ur_log_user_agent と mi_notification_* がこれで長期間ズレていて、
  // 設定画面の2欄が空になり、保存のたびVAPID鍵が作り直されていた。
  describe('ServerConfig field parity with Go', () => {
    const GO_SERVER_CONFIG_FILE = 'src/server/gkill/dao/server_config/server_config.go'
    const TS_SERVER_CONFIG_FILE = 'src/client/classes/datas/config/server-config.ts'

    // サーバに送らないクライアント専用のフィールド
    const CLIENT_ONLY_FIELDS = ['is_loaded']

    function goFields(): Set<string> {
      const source = readFileSync(GO_SERVER_CONFIG_FILE, 'utf8')
      const fields = new Set<string>()
      for (const m of source.matchAll(/`json:"([^",]+)"`/g)) {
        fields.add(m[1])
      }
      return fields
    }

    function tsFields(): Set<string> {
      const source = readFileSync(TS_SERVER_CONFIG_FILE, 'utf8')
      const body = source.slice(source.indexOf('export class ServerConfig'), source.indexOf('async clone()'))
      const fields = new Set<string>()
      for (const m of body.matchAll(/^\s{4}(\w+)\s*:\s*[^=\n]+$/gm)) {
        fields.add(m[1])
      }
      for (const field of CLIENT_ONLY_FIELDS) {
        fields.delete(field)
      }
      return fields
    }

    test('両側のフィールドを読み取れている', () => {
      // 抽出の正規表現が実装の書き方とズレていないことの確認。
      // ここが0件のまま下のテストが通ると、何も検証していないことになる。
      expect(goFields().size).toBeGreaterThan(15)
      expect(tsFields().size).toBeGreaterThan(15)
    })

    test('Goのjsonタグがすべてクライアントにも存在する', () => {
      const ts = tsFields()
      const missingInTS = [...goFields()].filter((field) => !ts.has(field))

      expect(missingInTS, 'サーバが送るのにクライアントが受け取れないフィールド（undefinedになる）').toEqual([])
    })

    test('クライアントのフィールドがすべてGoにも存在する', () => {
      const go = goFields()
      const missingInGo = [...tsFields()].filter((field) => !go.has(field))

      expect(missingInGo, 'クライアントが送るのにサーバが読まないフィールド（保存時に消える）').toEqual([])
    })
  })

  // fetch が返すのはメソッドを持たないただのオブジェクト。
  // 受け取り側(useServerConfigView)は clone() を呼ぶので、ここで詰め直しておかないと
  // TypeError が nextTick の中で無視され、設定画面がデフォルト値の空フォームになる。
  describe('get_server_configs response hydration', () => {
    const originalFetch = globalThis.fetch

    // Go の server_config.go が実際に出力する形式
    const GO_JSON = {
      enable_this_device: true,
      device: 'desktop',
      is_local_only_access: false,
      address: ':9999',
      enable_tls: true,
      tls_cert_file: '$HOME/gkill/tls/cert.cer',
      tls_key_file: '$HOME/gkill/tls/key.pem',
      open_directory_command: 'explorer /select,$filename',
      open_file_command: 'rundll32 url.dll,FileProtocolHandler $filename',
      urlog_timeout: 60000000000,
      urlog_useragent: 'Mozilla/5.0',
      upload_size_limit_month: -1,
      user_data_directory: '$HOME/gkill/datas',
      gkill_notification_public_key: 'public-key',
      gkill_notification_private_key: 'private-key',
      use_gkill_notification: true,
      google_map_api_key: 'map-key',
      lan_hostname: 'lan.example',
      global_hostname: 'global.example',
      repositories: [],
      accounts: [],
    }

    beforeEach(() => {
      globalThis.fetch = vi.fn()
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve({ server_configs: [GO_JSON], messages: null, errors: null }),
      })
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('生JSONではなく ServerConfig のインスタンスを返す', async () => {
      const api = GkillAPI.get_instance()
      const res = await api.get_server_configs({} as never)

      expect(res.server_configs).toHaveLength(1)
      expect(res.server_configs[0]).toBeInstanceOf(ServerConfig)
      expect(
        typeof res.server_configs[0].clone,
        '生オブジェクトのまま返している（useServerConfigView の clone() が TypeError になる）',
      ).toBe('function')
      expect(res.server_configs[0].is_loaded).toBe(true)
    })

    test('Goが送った値が欠落せず載っている', async () => {
      const api = GkillAPI.get_instance()
      const res = await api.get_server_configs({} as never)
      const config = res.server_configs[0]

      // コンストラクタのデフォルト値で上書きされていないこと
      expect(config.device).toBe('desktop')
      expect(config.is_local_only_access).toBe(false)
      expect(config.address).toBe(':9999')
      expect(config.open_directory_command).toBe('explorer /select,$filename')
      // キー名がズレていた4件
      expect(config.urlog_timeout).toBe(60000000000)
      expect(config.urlog_useragent).toBe('Mozilla/5.0')
      expect(config.gkill_notification_public_key).toBe('public-key')
      expect(
        config.gkill_notification_private_key,
        '空だと保存のたびサーバがVAPID鍵を作り直し、既存の購読が全部無効になる',
      ).toBe('private-key')
    })

    test('clone() が全フィールドを引き継ぐ', async () => {
      const api = GkillAPI.get_instance()
      const res = await api.get_server_configs({} as never)
      const cloned = await res.server_configs[0].clone()

      expect(cloned).not.toBe(res.server_configs[0])
      for (const key of Object.keys(GO_JSON) as Array<keyof typeof GO_JSON>) {
        expect(cloned[key], `clone() が ${key} をコピーしていない`).toEqual(GO_JSON[key])
      }
    })
  })

  describe('generate_uuid', () => {
    test('returns a string', () => {
      const api = GkillAPI.get_instance()
      const uuid = api.generate_uuid()
      expect(typeof uuid).toBe('string')
    })

    test('returns UUID v4 format', () => {
      const api = GkillAPI.get_instance()
      const uuid = api.generate_uuid()
      // UUID v4 format: 8-4-4-4-12 hex characters
      expect(uuid).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
    })

    test('generates unique UUIDs', () => {
      const api = GkillAPI.get_instance()
      const uuids = new Set<string>()
      for (let i = 0; i < 100; i++) {
        uuids.add(api.generate_uuid())
      }
      expect(uuids.size).toBe(100)
    })
  })

  describe('login method with mocked fetch', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('calls fetch with correct URL and method', async () => {
      const mockResponse = {
        messages: [],
        errors: [],
      }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        user_id: 'test_user',
        password_sha256: 'abc123',
      }
      await api.login(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/login',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('returns parsed JSON response', async () => {
      const mockResponse = {
        session_id: 'test-session-123',
        messages: [],
        errors: [],
      }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const result = await api.login({ user_id: 'u', password_sha256: 'p' } as never)
      expect(result.session_id).toBe('test-session-123')
    })
  })

  describe('data write methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('add_kmemo sends POST to /api/add_kmemo with session_id and kmemo', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const kmemo = makeKmemo()
      const req = {
        session_id: 'test-session',
        kmemo,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_kmemo(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_kmemo',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_mi sends POST to /api/add_mi with session_id and mi', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const mi = makeMi()
      const req = {
        session_id: 'test-session',
        mi,
        tx_id: null,
        want_response_kyou: false,
        added_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_mi(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_mi',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_tag sends POST to /api/add_tag with session_id and tag', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const tag = makeTag()
      const req = {
        session_id: 'test-session',
        tag,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_tag(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_tag',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    // タグを付けたKyouのタグ一覧キャッシュを捨てないと、
    // リネーム前のタグ名が付いたまま表示され続ける
    test('add_tag drops the cached tag list of the tagged kyou', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })
      vi.mocked(delete_gkill_attached_datas_cache).mockClear()

      const api = GkillAPI.get_instance()
      const tag = makeTag()
      const req = {
        session_id: 'test-session',
        tag,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_tag(req as never)

      expect(delete_gkill_attached_datas_cache).toHaveBeenCalledWith(tag.target_id)
    })

    // メモ帳の「。タグ」はサーバ側で付き、add_tag を通らない。タグ名一覧のキャッシュを捨てないと
    // 作ったタグがタグツリーに出ず、列のデフォルトの条件からも漏れる
    test('submit_kftl_text は成功したらタグ名一覧のキャッシュを捨てる', async () => {
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve({ messages: [], errors: [] }),
      })
      vi.mocked(delete_gkill_all_tag_names_cache).mockClear()

      await GkillAPI.get_instance().submit_kftl_text({ session_id: 'test-session' } as never)

      expect(delete_gkill_all_tag_names_cache).toHaveBeenCalledTimes(1)
    })

    test('submit_kftl_text が失敗したらタグ名一覧のキャッシュは捨てない', async () => {
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve({ messages: [], errors: [{ error_code: 'ERR000001', error_message: 'x' }] }),
      })
      vi.mocked(delete_gkill_all_tag_names_cache).mockClear()

      await GkillAPI.get_instance().submit_kftl_text({ session_id: 'test-session' } as never)

      expect(delete_gkill_all_tag_names_cache).not.toHaveBeenCalled()
    })
  })

  describe('data read methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_kyous sends POST to /api/get_kyous with session_id and query', async () => {
      const mockResponse = { kyous: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        query: { query_id: 'q1', words: null, tags: [], reps: [], playing_time: null },
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_kyous(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_kyous',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    // 大量の応答をクラスのインスタンスにする処理はチャンクに分割される。応答全件がKyouクラスになり日付が変換されること
    test('get_kyous materializes every kyou across multiple chunks', async () => {
      const kyou_count = 12000 // chunk_size 5000 の3チャンク分
      const raw_kyous = Array.from({ length: kyou_count }, (_, i) => ({
        id: `kyou-${i}`,
        related_time: '2026-08-05T10:00:00.000Z',
        data_type: 'kmemo',
      }))
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve({ kyous: raw_kyous, messages: [], errors: [] }),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        query: { query_id: 'q1', words: null, tags: [], reps: [], playing_time: null },
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      const res = await api.get_kyous(req as never)

      expect(res.kyous).toHaveLength(kyou_count)
      expect(res.kyous[0].related_time).toBeInstanceOf(Date)
      expect(res.kyous[kyou_count - 1].related_time).toBeInstanceOf(Date)
      expect(typeof res.kyous[kyou_count - 1].load_all).toBe('function')
    })

    // 検索やり直しで中断されたらインスタンスへの変換を続けない。
    // 例外はfetch中断と同型(name === "AbortError")で、main.tsのunhandledrejectionの処理で無視できること
    test('get_kyous rejects with AbortError when the request is already aborted', async () => {
      const raw_kyous = Array.from({ length: 12000 }, (_, i) => ({ id: `kyou-${i}` }))
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve({ kyous: raw_kyous, messages: [], errors: [] }),
      })

      const api = GkillAPI.get_instance()
      const abort_controller = new AbortController()
      abort_controller.abort()
      const req = {
        session_id: 'test-session',
        query: { query_id: 'q1', words: null, tags: [], reps: [], playing_time: null },
        abort_controller,
        force_reget: false,
        locale_name: 'ja',
      }

      await expect(api.get_kyous(req as never)).rejects.toMatchObject({ name: 'AbortError' })
    })

    test('get_kmemo sends POST to /api/get_kmemo with session_id and id', async () => {
      const mockResponse = { kmemo_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-kmemo-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_kmemo(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_kmemo',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_mi sends POST to /api/get_mi with session_id and id', async () => {
      const mockResponse = { mi_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-mi-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_mi(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_mi',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('update methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('update_kmemo sends POST to /api/update_kmemo with session_id and kmemo', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const kmemo = makeKmemo({ content: 'updated content' })
      const req = {
        session_id: 'test-session',
        kmemo,
        tx_id: null,
        want_response_kyou: false,
        updated_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_kmemo(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_kmemo',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_mi sends POST to /api/update_mi with session_id and mi', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const mi = makeMi({ title: 'updated task', is_checked: true })
      const req = {
        session_id: 'test-session',
        mi,
        tx_id: null,
        want_response_kyou: false,
        updated_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_mi(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_mi',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('error handling', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('network failure (fetch throws Error) propagates the error', async () => {
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockRejectedValue(
        new Error('Network error')
      )

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }

      await expect(api.get_kmemo(req as never)).rejects.toThrow('Network error')
    })

    test('HTTP 500 response still attempts to parse JSON', async () => {
      const errorResponse = {
        messages: [],
        errors: [{ error_code: 'INTERNAL', error_message: 'Server error' }],
      }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: 500,
        json: () => Promise.resolve(errorResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }

      // The API does not check HTTP status; it parses JSON regardless
      const result = await api.get_kmemo(req as never)
      expect(result.errors).toEqual([
        { error_code: 'INTERNAL', error_message: 'Server error' },
      ])
    })

    test('malformed JSON response causes an error', async () => {
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.reject(new SyntaxError('Unexpected token')),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }

      await expect(api.get_kmemo(req as never)).rejects.toThrow(SyntaxError)
    })
  })

  describe('session management', () => {
    test('set_session_id / get_session_id round-trip', () => {
      const api = GkillAPI.get_instance()
      api.set_session_id('round-trip-session-123')
      const result = api.get_session_id()
      expect(result).toBe('round-trip-session-123')

      // Clean up
      api.set_session_id('')
    })

    test('set_session_id with empty string clears the session', () => {
      const api = GkillAPI.get_instance()
      api.set_session_id('some-session')
      api.set_session_id('')
      const result = api.get_session_id()
      expect(result).toBe('')
    })

    test('logout clears session by calling the logout endpoint', async () => {
      const originalFetch = globalThis.fetch
      globalThis.fetch = vi.fn()

      // Mock the Cache API (used by delete_gkill_cache inside logout)
      const originalCaches = globalThis.caches
      const mockCache = { keys: vi.fn().mockResolvedValue([]), delete: vi.fn().mockResolvedValue(true) }
      globalThis.caches = {
        open: vi.fn().mockResolvedValue(mockCache),
        keys: vi.fn().mockResolvedValue([]),
        delete: vi.fn().mockResolvedValue(true),
        has: vi.fn().mockResolvedValue(false),
        match: vi.fn().mockResolvedValue(undefined),
      } as CacheStorage

      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      api.set_session_id('session-to-clear')

      const req = {
        session_id: 'session-to-clear',
        close_database: false,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      const result = await api.logout(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/logout',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
      expect(result.messages).toEqual([])
      expect(result.errors).toEqual([])

      // Clean up
      api.set_session_id('')
      globalThis.fetch = originalFetch
      if (originalCaches) {
        globalThis.caches = originalCaches
      }
    })
  })

  describe('additional write methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('add_timeis sends POST to /api/add_timeis with session_id and timeis', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const timeis = {
        is_deleted: false,
        id: 'test-timeis-id',
        rep_name: 'test-rep',
        related_time: '2025-03-15T09:00:00+09:00',
        start_time: '2025-03-15T09:00:00+09:00',
        end_time: '2025-03-15T10:00:00+09:00',
        create_time: '2025-03-15T09:00:00+09:00',
        create_app: 'gkill',
        create_device: 'test-device',
        create_user: 'admin',
        update_time: '2025-03-15T09:00:00+09:00',
        update_app: 'gkill',
        update_device: 'test-device',
        update_user: 'admin',
      }
      const req = {
        session_id: 'test-session',
        timeis,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_timeis(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_timeis',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_lantana sends POST to /api/add_lantana with session_id and lantana', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const lantana = makeLantana()
      const req = {
        session_id: 'test-session',
        lantana,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_lantana(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_lantana',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_nlog sends POST to /api/add_nlog with session_id and nlog', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const nlog = makeNlog()
      const req = {
        session_id: 'test-session',
        nlog,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_nlog(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_nlog',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_urlog sends POST to /api/add_urlog with session_id and urlog', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const urlog = makeURLog()
      const req = {
        session_id: 'test-session',
        urlog,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_urlog(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_urlog',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_kc sends POST to /api/add_kc with session_id and kc', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const kc = {
        is_deleted: false,
        id: 'test-kc-id',
        rep_name: 'test-rep',
        related_time: '2025-03-15T09:00:00+09:00',
        value: 42,
        create_time: '2025-03-15T09:00:00+09:00',
        create_app: 'gkill',
        create_device: 'test-device',
        create_user: 'admin',
        update_time: '2025-03-15T09:00:00+09:00',
        update_app: 'gkill',
        update_device: 'test-device',
        update_user: 'admin',
      }
      const req = {
        session_id: 'test-session',
        kc,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_kc(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_kc',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_text sends POST to /api/add_text with session_id and text', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const text = makeText()
      const req = {
        session_id: 'test-session',
        text,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_text(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_text',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_rekyou sends POST to /api/add_rekyou with session_id and re_kyou', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const re_kyou = {
        is_deleted: false,
        id: 'test-rekyou-id',
        rep_name: 'test-rep',
        related_time: '2025-03-15T09:00:00+09:00',
        target_id: 'test-target-id',
        create_time: '2025-03-15T09:00:00+09:00',
        create_app: 'gkill',
        create_device: 'test-device',
        create_user: 'admin',
        update_time: '2025-03-15T09:00:00+09:00',
        update_app: 'gkill',
        update_device: 'test-device',
        update_user: 'admin',
      }
      const req = {
        session_id: 'test-session',
        re_kyou,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_rekyou(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_rekyou',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('additional read methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_kyou sends POST to /api/get_kyou with session_id and id', async () => {
      const mockResponse = { kyou_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-kyou-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_kyou(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_kyou',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_tags_by_target_id sends POST to /api/get_tags_by_id with session_id and target_id', async () => {
      const mockResponse = { tags: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        target_id: 'test-target-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_tags_by_target_id(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_tags_by_id',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_texts_by_target_id sends POST to /api/get_texts_by_id with session_id and target_id', async () => {
      const mockResponse = { texts: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        target_id: 'test-target-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_texts_by_target_id(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_texts_by_id',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_mi_board_list sends POST to /api/get_mi_board_list with session_id', async () => {
      const mockResponse = { mi_board_list: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_mi_board_list(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_mi_board_list',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_all_tag_names sends POST to /api/get_all_tag_names with session_id', async () => {
      const mockResponse = { tag_names: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_all_tag_names(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_all_tag_names',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('additional update methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('update_tag sends POST to /api/update_tag with session_id and tag', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const tag = makeTag({ tag: 'updated-tag' })
      const req = {
        session_id: 'test-session',
        tag,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_tag(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_tag',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    // タグリネーム後にKyouのタグ一覧キャッシュを捨てないと、リネーム前の名前が残り続ける
    test('update_tag drops the cached tag list of the tagged kyou', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })
      vi.mocked(delete_gkill_attached_datas_cache).mockClear()

      const api = GkillAPI.get_instance()
      const tag = makeTag({ tag: 'updated-tag' })
      const req = {
        session_id: 'test-session',
        tag,
        tx_id: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_tag(req as never)

      expect(delete_gkill_attached_datas_cache).toHaveBeenCalledWith(tag.target_id)
    })

    test('update_timeis sends POST to /api/update_timeis with session_id and timeis', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const timeis = {
        is_deleted: false,
        id: 'test-timeis-id',
        rep_name: 'test-rep',
        related_time: '2025-03-15T09:00:00+09:00',
        start_time: '2025-03-15T09:00:00+09:00',
        end_time: '2025-03-15T11:00:00+09:00',
        create_time: '2025-03-15T09:00:00+09:00',
        create_app: 'gkill',
        create_device: 'test-device',
        create_user: 'admin',
        update_time: '2025-03-15T10:00:00+09:00',
        update_app: 'gkill',
        update_device: 'test-device',
        update_user: 'admin',
      }
      const req = {
        session_id: 'test-session',
        timeis,
        tx_id: null,
        want_response_kyou: false,
        updated_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_timeis(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_timeis',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_lantana sends POST to /api/update_lantana with session_id and lantana', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const lantana = makeLantana({ mood: 8 })
      const req = {
        session_id: 'test-session',
        lantana,
        tx_id: null,
        want_response_kyou: false,
        updated_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_lantana(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_lantana',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_nlog sends POST to /api/update_nlog with session_id and nlog', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const nlog = makeNlog({ amount: 2500, title: 'updated expense' })
      const req = {
        session_id: 'test-session',
        nlog,
        tx_id: null,
        want_response_kyou: false,
        updated_kyou: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_nlog(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_nlog',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('HTTP 403 error handling', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('HTTP 403 response returns error in errors array', async () => {
      const forbiddenResponse = {
        messages: [],
        errors: [{ error_code: 'ERR000013', error_message: 'Account session not found' }],
      }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        status: 403,
        json: () => Promise.resolve(forbiddenResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'invalid-session',
        id: 'test-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }

      const result = await api.get_kmemo(req as never)
      expect(result.errors).toEqual([
        { error_code: 'ERR000013', error_message: 'Account session not found' },
      ])
    })
  })

  describe('additional get methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_kc sends POST to /api/get_kc with session_id and id', async () => {
      const mockResponse = { kc_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-kc-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_kc(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_kc',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_urlog sends POST to /api/get_urlog with session_id and id', async () => {
      const mockResponse = { urlog_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-urlog-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_urlog(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_urlog',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_nlog sends POST to /api/get_nlog with session_id and id', async () => {
      const mockResponse = { nlog_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-nlog-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_nlog(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_nlog',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_timeis sends POST to /api/get_timeis with session_id and id', async () => {
      const mockResponse = { timeis_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-timeis-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_timeis(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_timeis',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_lantana sends POST to /api/get_lantana with session_id and id', async () => {
      const mockResponse = { lantana_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-lantana-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_lantana(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_lantana',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_git_commit_log sends POST to /api/get_git_commit_log with session_id and id', async () => {
      const mockResponse = { git_commit_log_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-gcl-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_git_commit_log(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_git_commit_log',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_idf_kyou sends POST to /api/get_idf_kyou with session_id and id', async () => {
      const mockResponse = { idf_kyou_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-idf-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_idf_kyou(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_idf_kyou',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_rekyou sends POST to /api/get_rekyou with session_id and id', async () => {
      const mockResponse = { rekyou_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-rekyou-id',
        update_time: null,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_rekyou(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_rekyou',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('history methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_tag_histories_by_tag_id sends POST to /api/get_tag_histories_by_tag_id', async () => {
      const mockResponse = { tag_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-tag-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_tag_histories_by_tag_id(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_tag_histories_by_tag_id',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_text_history_by_text_id sends POST to /api/get_text_histories_by_text_id', async () => {
      const mockResponse = { text_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-text-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_text_history_by_text_id(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_text_histories_by_text_id',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('get_notification_history_by_notification_id sends POST to /api/get_gkill_notification_histories_by_notification_id', async () => {
      const mockResponse = { notification_histories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        id: 'test-notif-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_notification_history_by_notification_id(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_gkill_notification_histories_by_notification_id',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('server config and application config methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_server_configs sends POST to /api/get_server_configs', async () => {
      const mockResponse = { server_configs: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_server_configs(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_server_configs',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_application_config sends POST to /api/update_application_config', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        application_config: { use_dark_theme: false },
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_application_config(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_application_config',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_user_reps sends POST to /api/update_user_reps', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        user_reps: [],
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_user_reps(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_user_reps',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('update_server_config sends POST to /api/update_server_configs', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        server_configs: [],
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.update_server_config(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/update_server_configs',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('repository and upload methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_repositories sends POST to /api/get_repositories', async () => {
      const mockResponse = { repositories: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_repositories(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_repositories',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('upload_files sends POST to /api/upload_files', async () => {
      const mockResponse = { uploaded_kyous: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        files: [],
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.upload_files(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/upload_files',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('share methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_share_kyou_list_infos sends POST to /api/get_share_kyou_list_infos', async () => {
      const mockResponse = { share_kyou_list_infos: [], messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_share_kyou_list_infos(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_share_kyou_list_infos',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('add_share_kyou_list_info sends POST to /api/add_share_kyou_list_info', async () => {
      const mockResponse = { share_kyou_list_info: {}, messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const share_kyou_list_info = makeShareKyousInfo()
      const req = {
        session_id: 'test-session',
        share_kyou_list_info,
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.add_share_kyou_list_info(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/add_share_kyou_list_info',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('delete_share_kyou_list_infos sends POST to /api/delete_share_kyou_list_infos', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        share_kyou_list_infos: [makeShareKyousInfo()],
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.delete_share_kyou_list_infos(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/delete_share_kyou_list_infos',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('transaction methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('commit_tx sends POST to /api/commit_tx', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        tx_id: 'test-tx-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.commit_tx(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/commit_tx',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('discard_tx sends POST to /api/discard_tx', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        tx_id: 'test-tx-id',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.discard_tx(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/discard_tx',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('notification registration methods', () => {
    const originalFetch = globalThis.fetch

    beforeEach(() => {
      globalThis.fetch = vi.fn()
    })

    afterEach(() => {
      globalThis.fetch = originalFetch
    })

    test('get_gkill_notification_public_key sends POST to /api/get_gkill_notification_public_key', async () => {
      const mockResponse = { public_key: '', messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.get_gkill_notification_public_key(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/get_gkill_notification_public_key',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })

    test('register_gkill_notification sends POST to /api/register_gkill_notification', async () => {
      const mockResponse = { messages: [], errors: [] }
      ;(globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValue({
        json: () => Promise.resolve(mockResponse),
      })

      const api = GkillAPI.get_instance()
      const req = {
        session_id: 'test-session',
        subscription: {},
        abort_controller: new AbortController(),
        force_reget: false,
        locale_name: 'ja',
      }
      await api.register_gkill_notification(req as never)

      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/register_gkill_notification',
        expect.objectContaining({
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(req),
        })
      )
    })
  })

  describe('additional endpoint addresses', () => {
    const api = GkillAPI.get_instance()

    test('get_kc_address is /api/get_kc', () => {
      expect(api.get_kc_address).toBe('/api/get_kc')
    })

    test('get_urlog_address is /api/get_urlog', () => {
      expect(api.get_urlog_address).toBe('/api/get_urlog')
    })

    test('get_nlog_address is /api/get_nlog', () => {
      expect(api.get_nlog_address).toBe('/api/get_nlog')
    })

    test('get_timeis_address is /api/get_timeis', () => {
      expect(api.get_timeis_address).toBe('/api/get_timeis')
    })

    test('get_lantana_address is /api/get_lantana', () => {
      expect(api.get_lantana_address).toBe('/api/get_lantana')
    })

    test('get_rekyou_address is /api/get_rekyou', () => {
      expect(api.get_rekyou_address).toBe('/api/get_rekyou')
    })

    test('get_git_commit_log_address is /api/get_git_commit_log', () => {
      expect(api.get_git_commit_log_address).toBe('/api/get_git_commit_log')
    })

    test('get_idf_kyou_address is /api/get_idf_kyou', () => {
      expect(api.get_idf_kyou_address).toBe('/api/get_idf_kyou')
    })

    test('get_tag_histories_by_tag_id_address is /api/get_tag_histories_by_tag_id', () => {
      expect(api.get_tag_histories_by_tag_id_address).toBe('/api/get_tag_histories_by_tag_id')
    })

    test('get_text_histories_by_text_id_address is /api/get_text_histories_by_text_id', () => {
      expect(api.get_text_histories_by_text_id_address).toBe('/api/get_text_histories_by_text_id')
    })

    test('get_notification_histories_by_notification_id_address is /api/get_gkill_notification_histories_by_notification_id', () => {
      expect(api.get_notification_histories_by_notification_id_address).toBe('/api/get_gkill_notification_histories_by_notification_id')
    })

    test('get_server_configs_address is /api/get_server_configs', () => {
      expect(api.get_server_configs_address).toBe('/api/get_server_configs')
    })

    test('update_application_config_address is /api/update_application_config', () => {
      expect(api.update_application_config_address).toBe('/api/update_application_config')
    })

    test('update_user_reps_address is /api/update_user_reps', () => {
      expect(api.update_user_reps_address).toBe('/api/update_user_reps')
    })

    test('update_server_configs_address is /api/update_server_configs', () => {
      expect(api.update_server_configs_address).toBe('/api/update_server_configs')
    })

    test('upload_files_address is /api/upload_files', () => {
      expect(api.upload_files_address).toBe('/api/upload_files')
    })

    test('get_repositories_address is /api/get_repositories', () => {
      expect(api.get_repositories_address).toBe('/api/get_repositories')
    })

    test('get_share_kyou_list_infos_address is /api/get_share_kyou_list_infos', () => {
      expect(api.get_share_kyou_list_infos_address).toBe('/api/get_share_kyou_list_infos')
    })

    test('add_share_kyou_list_info_address is /api/add_share_kyou_list_info', () => {
      expect(api.add_share_kyou_list_info_address).toBe('/api/add_share_kyou_list_info')
    })

    test('delete_share_kyou_list_infos_address is /api/delete_share_kyou_list_infos', () => {
      expect(api.delete_share_kyou_list_infos_address).toBe('/api/delete_share_kyou_list_infos')
    })

    test('commit_tx_address is /api/commit_tx', () => {
      expect(api.commit_tx_address).toBe('/api/commit_tx')
    })

    test('discard_tx_address is /api/discard_tx', () => {
      expect(api.discard_tx_address).toBe('/api/discard_tx')
    })

    test('get_gkill_notification_public_key_address is /api/get_gkill_notification_public_key', () => {
      expect(api.get_gkill_notification_public_key_address).toBe('/api/get_gkill_notification_public_key')
    })

    test('register_gkill_notification_address is /api/register_gkill_notification', () => {
      expect(api.register_gkill_notification_address).toBe('/api/register_gkill_notification')
    })
  })

  // query_idは列の変わらないID。過去の不具合で重複・空のまま localStorage に保存されている
  // 場合があり、放置すると query_id→列の逆引きが別の列へ間違って届ける。
  // 読み込み時に修復されることを固定する。
  describe('saved find kyou querys の query_id 修復', () => {
    function makeSavedQuery(query_id: string): FindKyouQuery {
      const query = new FindKyouQuery()
      query.query_id = query_id
      return query
    }

    beforeEach(() => {
      window.localStorage.removeItem('rykv_find_kyou_querys')
      window.localStorage.removeItem('mi_find_kyou_querys')
    })

    test.each([
      { key: 'rykv_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_rykv_find_kyou_querys('') },
      { key: 'mi_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_mi_find_kyou_querys('') },
    ])('$key: 重複query_idは読み込み時に振り直され、保存内容も直る', ({ key, load }) => {
      window.localStorage.setItem(key, JSON.stringify([makeSavedQuery('dup'), makeSavedQuery('dup'), makeSavedQuery('unique')]))

      const loaded = load()

      expect(loaded.length).toBe(3)
      // 先勝ちで最初の列がIDを保持し、以降の重複だけ振り直される
      expect(loaded[0].query_id).toBe('dup')
      expect(loaded[1].query_id).not.toBe('dup')
      expect(loaded[2].query_id).toBe('unique')
      const ids = loaded.map((query) => query.query_id)
      expect(new Set(ids).size).toBe(ids.length)

      // 修復結果は即座に書き戻される(リロードしても直った状態が続く)
      const persisted = JSON.parse(window.localStorage.getItem(key)!) as Array<{ query_id: string }>
      expect(persisted.map((query) => query.query_id)).toEqual(ids)
    })

    test.each([
      { key: 'rykv_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_rykv_find_kyou_querys('') },
      { key: 'mi_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_mi_find_kyou_querys('') },
    ])('$key: 空のquery_idも振り直される', ({ key, load }) => {
      window.localStorage.setItem(key, JSON.stringify([makeSavedQuery(''), makeSavedQuery('a')]))

      const loaded = load()

      expect(loaded[0].query_id).not.toBe('')
      expect(loaded[1].query_id).toBe('a')
    })

    test('重複も旧形式もなければ書き戻さない', () => {
      const stored = JSON.stringify([makeSavedQuery('a'), makeSavedQuery('b')])
      window.localStorage.setItem('rykv_find_kyou_querys', stored)

      const loaded = GkillAPI.get_instance().get_saved_rykv_find_kyou_querys('')

      expect(loaded.map((query) => query.query_id)).toEqual(['a', 'b'])
      expect(window.localStorage.getItem('rykv_find_kyou_querys')).toBe(stored)
    })

    // 保存クエリは parse_find_kyou_query 経由で読まれ、旧形式(use_*入り)は
    // 正規化のうえ新形式で書き戻される。旧キーがインスタンスに追加されると
    // deep_equals のキー数比較が合わなくなり、サイドバーの機械的なemitを捨てるガードが働かなくなる
    test.each([
      { key: 'rykv_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_rykv_find_kyou_querys('') },
      { key: 'mi_find_kyou_querys', load: () => GkillAPI.get_instance().get_saved_mi_find_kyou_querys('') },
    ])('$key: 旧形式(use_*入り)は正規化して読まれ、新形式で書き戻される', ({ key, load }) => {
      const legacy_query = {
        query_id: 'legacy-col',
        keywords: 'old',
        use_words: false,
        words: ['old'],
        use_tags: true,
        tags: null,
        use_playing: false,
        playing_time: '2020-01-01T00:00:00.000Z',
        use_update_time: true,
        update_time: '2020-01-01T00:00:00.000Z',
      }
      window.localStorage.setItem(key, JSON.stringify([legacy_query]))

      const loaded = load()

      expect(loaded).toHaveLength(1)
      // インスタンスに旧キーが追加されない
      expect(Object.keys(loaded[0]).filter((field) => field.startsWith('use_'))).toEqual([])
      expect(Object.keys(loaded[0])).not.toContain('update_time')
      // use_X=false の値は null 化、use_X=true の null は [] にする
      expect(loaded[0].query_id).toBe('legacy-col')
      expect(loaded[0].keywords).toBe('old')
      expect(loaded[0].words).toBeNull()
      expect(loaded[0].tags).toEqual([])
      expect(loaded[0].playing_time).toBeNull()

      // 旧形式を検出したら新形式で書き戻す(次回以降の読み込みで正規化が不要になる)
      const persisted = JSON.parse(window.localStorage.getItem(key)!) as Array<Record<string, unknown>>
      expect(persisted).toHaveLength(1)
      expect(Object.keys(persisted[0]).filter((field) => field.startsWith('use_'))).toEqual([])
      expect(Object.keys(persisted[0])).not.toContain('update_time')
      expect(persisted[0].words).toBeNull()
      expect(persisted[0].tags).toEqual([])
      expect(persisted[0].playing_time).toBeNull()
    })
  })

  /**
   * ポート(rudbeckia)は同じ画面を複数枚開ける。列の検索条件とスクロール位置は
   * 単一の localStorage キーに入っていたので、2枚目が1枚目を上書きしていた。
   * 枝番で分けることをここで固定する。
   */
  describe('列状態の保存キーのインスタンス分離', () => {
    const base_keys = [
      { base: 'rykv_find_kyou_querys', set: (v: unknown, k: string) => GkillAPI.get_instance().set_saved_rykv_find_kyou_querys(v as never, k), get: (k: string) => GkillAPI.get_instance().get_saved_rykv_find_kyou_querys(k) },
      { base: 'mi_find_kyou_querys', set: (v: unknown, k: string) => GkillAPI.get_instance().set_saved_mi_find_kyou_querys(v as never, k), get: (k: string) => GkillAPI.get_instance().get_saved_mi_find_kyou_querys(k) },
    ]

    beforeEach(() => {
      window.localStorage.clear()
    })

    function make_query(query_id: string): FindKyouQuery {
      const query = new FindKyouQuery()
      query.query_id = query_id
      return query
    }

    // 空文字は従来キーそのまま。単独ページと1枚目が今までの保存内容を引き継ぐ
    test.each(base_keys)('$base: 空の枝番は従来キーへ書く', ({ base, set }) => {
      set([make_query('a')], '')
      expect(window.localStorage.getItem(base), '従来キーに書かれていない').not.toBeNull()
    })

    test.each(base_keys)('$base: 枝番つきは別のキーへ書く', ({ base, set }) => {
      set([make_query('a')], '2')
      expect(window.localStorage.getItem(`${base}_2`), '枝番つきのキーに書かれていない').not.toBeNull()
      expect(window.localStorage.getItem(base), '枝番つきの保存が従来キーを汚している').toBeNull()
    })

    test.each(base_keys)('$base: 別インスタンスの保存は互いを上書きしない', ({ set, get }) => {
      set([make_query('first')], '')
      set([make_query('second')], '2')

      expect(get('').map((query) => query.query_id)).toEqual(['first'])
      expect(get('2').map((query) => query.query_id)).toEqual(['second'])
    })

    // 2枚目は最初まっさら。ここで1枚目の内容を種付けすると query_id が重複し、
    // query_id→列の逆引きが別インスタンスへ誤配送する
    test.each(base_keys)('$base: 未保存の枝番は空で返る（1枚目から種付けしない）', ({ set, get }) => {
      set([make_query('first')], '')
      expect(get('2')).toEqual([])
    })

    // 列の条件を保存したときのタグ名の一覧（saved-column-tag-reconcile.ts）
    test('保存時のタグ一覧は画面と枝番ごとに分かれ、未保存なら旧データ扱いになる', () => {
      const api = GkillAPI.get_instance()
      expect(api.get_saved_column_known_tag_names('rykv', '')).toEqual({ kind: 'legacy' })

      api.set_saved_column_known_tag_names('rykv', ['no tags', 'TagA'], '')
      api.set_saved_column_known_tag_names('rykv', ['TagB'], '2')
      api.set_saved_column_known_tag_names('mi', ['TagC'], '')

      expect(window.localStorage.getItem('rykv_find_kyou_querys_known_tag_names')).not.toBeNull()
      expect(window.localStorage.getItem('rykv_find_kyou_querys_known_tag_names_2')).not.toBeNull()
      expect(api.get_saved_column_known_tag_names('rykv', '')).toEqual({ kind: 'snapshot', tag_names: ['no tags', 'TagA'] })
      expect(api.get_saved_column_known_tag_names('rykv', '2')).toEqual({ kind: 'snapshot', tag_names: ['TagB'] })
      expect(api.get_saved_column_known_tag_names('mi', '')).toEqual({ kind: 'snapshot', tag_names: ['TagC'] })
    })

    test('保存時のタグ一覧が正しく読めなければ旧データ扱いにする', () => {
      window.localStorage.setItem('rykv_find_kyou_querys_known_tag_names', '{not json')
      expect(GkillAPI.get_instance().get_saved_column_known_tag_names('rykv', '')).toEqual({ kind: 'legacy' })
      window.localStorage.setItem('rykv_find_kyou_querys_known_tag_names', '[1, 2]')
      expect(GkillAPI.get_instance().get_saved_column_known_tag_names('rykv', '')).toEqual({ kind: 'legacy' })
    })

    test('スクロール位置も枝番で分かれる', () => {
      const api = GkillAPI.get_instance()
      api.set_saved_rykv_scroll_indexs([10], '')
      api.set_saved_rykv_scroll_indexs([20], '2')
      api.set_saved_mi_scroll_indexs([30], '')
      api.set_saved_mi_scroll_indexs([40], '2')

      expect(api.get_saved_rykv_scroll_indexs('')).toEqual([10])
      expect(api.get_saved_rykv_scroll_indexs('2')).toEqual([20])
      expect(api.get_saved_mi_scroll_indexs('')).toEqual([30])
      expect(api.get_saved_mi_scroll_indexs('2')).toEqual([40])
    })

    // 旧形式JSONの移行は「読んだキーへ」書き戻すこと。従来キーへ書き戻すと
    // 2枚目を開くたびに1枚目の保存内容が上書きされる
    test('枝番つきでも修復結果は同じ枝番のキーへ書き戻る', () => {
      window.localStorage.setItem('rykv_find_kyou_querys_2', JSON.stringify([make_query('dup'), make_query('dup')]))

      const loaded = GkillAPI.get_instance().get_saved_rykv_find_kyou_querys('2')

      expect(new Set(loaded.map((query) => query.query_id)).size).toBe(2)
      const persisted = JSON.parse(window.localStorage.getItem('rykv_find_kyou_querys_2')!) as Array<{ query_id: string }>
      expect(persisted.map((query) => query.query_id)).toEqual(loaded.map((query) => query.query_id))
      expect(window.localStorage.getItem('rykv_find_kyou_querys'), '従来キーへ書き戻している').toBeNull()
    })
  })

})