/**
 * Edit View Composable tests.
 * Tests loading, validation, and update behavior.
 */
import { vi } from 'vitest'
import { nextTick } from 'vue'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_instance: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
      generate_uuid: vi.fn(() => 'test-uuid'),
    })),
    get_gkill_api: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
    })),
  },
}))

vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
}))

import { createMockGkillAPI } from '../../helpers/mock-api'
import { useEditKmemoView } from '@/classes/use-edit-kmemo-view'
import { useEditMiView } from '@/classes/use-edit-mi-view'
import { useEditNlogView } from '@/classes/use-edit-nlog-view'
import { useEditURLogView } from '@/classes/use-edit-ur-log-view'
import { useEditTimeIsView } from '@/classes/use-edit-time-is-view'
import { useEditLantanaView } from '@/classes/use-edit-lantana-view'
import { useEditKCView } from '@/classes/use-edit-kc-view'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'

function createMockKyou(data: Record<string, unknown> = {}) {
  const base = {
    id: 'test-kyou-id',
    rep_name: 'test-rep',
    data_type: 'kmemo',
    related_time: new Date('2025-03-15T09:00:00+09:00'),
    is_deleted: false,
    create_time: new Date(),
    create_app: 'gkill',
    create_device: 'test-device',
    create_user: 'admin',
    update_time: new Date(),
    update_app: 'gkill',
    update_device: 'test-device',
    update_user: 'admin',
    typed_kmemo: (() => {
      const km: Record<string, unknown> = {
        content: 'テストメモ',
        id: 'test-kmemo-id',
        related_time: new Date('2025-03-15T09:00:00+09:00'),
        create_time: new Date(),
        create_app: 'gkill',
        create_device: 'test-device',
        create_user: 'admin',
        update_time: new Date(),
        update_app: 'gkill',
        update_device: 'test-device',
        update_user: 'admin',
      }
      km.clone = () => ({ ...km, clone: km.clone })
      return km
    })(),
    typed_mi: null,
    attached_tags: [],
    attached_texts: [],
    attached_notifications: [],
    attached_timeis_kyou: [],
    abort_controller: new AbortController(),
    ...data,
  }
  base.clone = () => ({
    ...base,
    clone: base.clone,
    reload: vi.fn().mockResolvedValue(undefined),
    load_typed_datas: vi.fn().mockResolvedValue(undefined),
    load_all: vi.fn().mockResolvedValue(undefined),
    load_attached_tags: vi.fn().mockResolvedValue(undefined),
    load_attached_texts: vi.fn().mockResolvedValue(undefined),
  })
  base.reload = vi.fn().mockResolvedValue(undefined)
  base.load_typed_datas = vi.fn().mockResolvedValue(undefined)
  base.load_all = vi.fn().mockResolvedValue(undefined)
  base.load_attached_tags = vi.fn().mockResolvedValue(undefined)
  base.load_attached_texts = vi.fn().mockResolvedValue(undefined)
  return base
}

function createBaseProps(kyouData = {}) {
  return {
    gkill_api: createMockGkillAPI() as never,
    application_config: {
      device: 'test-device',
      user_id: 'admin',
      mi_default_board: 'Inbox',
      // タグの実在確認(use-confirm-unknown-tag)が参照するタグツリー
      tag_struct: { children: [{ tag_name: '既知タグ', children: [] }] },
      // ボードの実在確認(use-confirm-unknown-mi-board)が参照するボードツリー
      mi_board_struct: {
        board_name: '',
        children: [
          { board_name: 'Inbox', children: [] },
          { board_name: 'Work', children: [] },
        ],
      },
    } as never,
    kyou: createMockKyou(kyouData) as never,
    highlight_targets: [],
    enable_context_menu: true,
    enable_dialog: true,
  }
}

// ========== useEditKmemoView ==========

describe('useEditKmemoView', () => {
  let props: ReturnType<typeof createBaseProps>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  test('initializes form fields from kyou prop', () => {
    const view = useEditKmemoView({ props, emits })
    expect(view.kmemo_value.value).toBe('テストメモ')
  })

  test('save() emits received_errors when content is blank', async () => {
    const view = useEditKmemoView({ props, emits })
    view.kmemo_value.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('save() calls update_kmemo with modified content', async () => {
    props.gkill_api.update_kmemo.mockResolvedValue({
      messages: [{ message_code: 'OK' }],
      errors: [],
      updated_kmemo: { content: '更新メモ' },
    })
    const view = useEditKmemoView({ props, emits })
    view.kmemo_value.value = '更新メモ'
    await view.save()
    expect(props.gkill_api.update_kmemo).toHaveBeenCalled()
  })

  test('save() emits received_errors on API failure', async () => {
    props.gkill_api.update_kmemo.mockResolvedValue({
      messages: [],
      errors: [{ error_code: 'ERR001', error_message: 'failed' }],
    })
    const view = useEditKmemoView({ props, emits })
    view.kmemo_value.value = '更新メモ'
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('returns expected interface', () => {
    const view = useEditKmemoView({ props, emits })
    expect(view.kmemo_value).toBeDefined()
    expect(typeof view.save).toBe('function')
  })

  // ── タグ欄 ──
  //
  // タグを足しただけで「更新されていません」で弾かれると保存できない。
  // かといって update_kmemo を呼ぶと、中身の同じ新しいバージョンが1つ増えてしまう

  test('本文を変えずタグだけ足しても KMEMO_IS_NO_UPDATE で弾かれない', async () => {
    props.gkill_api.add_tag.mockImplementation((req: { tag: { tag: string } }) => Promise.resolve({
      added_tag: req.tag, messages: [], errors: [],
    }))
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => true,
      get_tag_names: () => ['既知タグ'],
      get_removed_tags: () => [],
      reset: () => { },
    }

    await view.save()

    const error_calls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(error_calls).toHaveLength(0)
    expect(props.gkill_api.add_tag).toHaveBeenCalledTimes(1)
  })

  test('本文を変えずタグだけ足したときは update_kmemo を呼ばない', async () => {
    props.gkill_api.add_tag.mockImplementation((req: { tag: { tag: string } }) => Promise.resolve({
      added_tag: req.tag, messages: [], errors: [],
    }))
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => true,
      get_tag_names: () => ['既知タグ'],
      get_removed_tags: () => [],
      reset: () => { },
    }

    await view.save()

    expect(props.gkill_api.update_kmemo).not.toHaveBeenCalled()
    // タグだけでも tx を通す（経路を1本にする）
    expect(props.gkill_api.add_tag.mock.calls[0][0].tx_id).not.toBeNull()
    expect(props.gkill_api.commit_tx).toHaveBeenCalledTimes(1)
  })

  // 本文とタグは1つの tx に積む。タグが積めなければ discard_tx して本文の更新も残らない
  test('タグの追加が失敗したら discard_tx して updated_kyou も requested_reload_kyou も出さない', async () => {
    props.gkill_api.add_tag.mockResolvedValue({ added_tag: null, messages: [], errors: [{ error_code: 'ERR_TEST', error_message: 'ng' }] })
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => true,
      get_tag_names: () => ['既知タグ'],
      get_removed_tags: () => [],
      reset: () => { },
    }
    view.kmemo_value.value = '更新メモ'

    await view.save()

    expect(props.gkill_api.update_kmemo).toHaveBeenCalledTimes(1)
    expect(props.gkill_api.update_kmemo.mock.calls[0][0].tx_id).not.toBeNull()
    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
    expect(props.gkill_api.discard_tx).toHaveBeenCalledTimes(1)
    const events = emits.mock.calls.map((call: unknown[]) => call[0])
    expect(events).toContain('received_errors')
    expect(events).not.toContain('updated_kyou')
    expect(events).not.toContain('requested_reload_kyou')
  })

  // タグの変更は updated_kyou を出さないので、これが唯一の反映信号になる
  test('タグだけ変えても requested_reload_kyou を出す', async () => {
    props.gkill_api.update_tag.mockImplementation((req: { tag: { tag: string } }) => Promise.resolve({
      updated_tag: req.tag, messages: [], errors: [],
    }))
    const removed_tag = { id: 'tag-1', tag: '買い物', target_id: 'test-kyou-id', is_deleted: false }
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => true,
      get_tag_names: () => [],
      get_removed_tags: () => [{ ...removed_tag, clone: () => ({ ...removed_tag }) }],
      reset: () => { },
    }

    await view.save()

    expect(props.gkill_api.update_tag).toHaveBeenCalledTimes(1)
    expect(emits.mock.calls.filter((c: unknown[]) => c[0] === 'requested_reload_kyou')).toHaveLength(1)
    expect(emits.mock.calls.filter((c: unknown[]) => c[0] === 'deleted_tag')).toHaveLength(1)
  })

  test('本文もタグも変えていなければ従来どおりエラー', async () => {
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => false,
      get_tag_names: () => [],
      get_removed_tags: () => [],
      reset: () => { },
    }

    await view.save()

    const error_calls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(error_calls.length).toBeGreaterThan(0)
    expect(props.gkill_api.update_kmemo).not.toHaveBeenCalled()
  })

  test('タグ名が新しいときは保存せず確認ダイアログを開く', async () => {
    const view = useEditKmemoView({ props, emits })
    view.kyou_tags_view.value = {
      has_pending_changes: () => true,
      get_tag_names: () => ['新しいタグ'],
      get_removed_tags: () => [],
      reset: () => { },
    }

    await view.save()

    expect(view.unknown_tags.value).toEqual(['新しいタグ'])
    expect(props.gkill_api.add_tag).not.toHaveBeenCalled()
    expect(props.gkill_api.update_kmemo).not.toHaveBeenCalled()
  })
})

// ========== useEditMiView ==========

describe('useEditMiView', () => {
  let props: ReturnType<typeof createBaseProps>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps({
      data_type: 'mi',
      typed_mi: (() => {
        const mi: Record<string, unknown> = {
          id: 'test-mi-id',
          title: 'テストタスク',
          board_name: 'Inbox',
          is_checked: false,
          limit_time: null,
          estimate_start_time: null,
          estimate_end_time: null,
          related_time: new Date('2025-03-15T09:00:00+09:00'),
          create_time: new Date(),
          create_app: 'gkill',
          create_device: 'test-device',
          create_user: 'admin',
          update_time: new Date(),
          update_app: 'gkill',
          update_device: 'test-device',
          update_user: 'admin',
        }
        mi.clone = () => ({ ...mi, clone: mi.clone })
        return mi
      })(),
      typed_kmemo: null,
    })
    props.gkill_api.get_mi_board_list.mockResolvedValue({
      boards: ['Inbox', 'Work'],
      messages: [],
      errors: [],
    })
    emits = vi.fn()
  })

  test('initializes fields from mi data', () => {
    const view = useEditMiView({ props, emits })
    expect(view.mi_title.value).toBe('テストタスク')
    expect(view.mi_board_name.value).toBe('Inbox')
  })

  test('save() validates title not blank', async () => {
    const view = useEditMiView({ props, emits })
    view.mi_title.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('save() calls update_mi API with modified data', async () => {
    props.gkill_api.update_mi.mockResolvedValue({
      messages: [{ message_code: 'OK' }],
      errors: [],
      updated_mi: { title: '更新タスク' },
    })
    const view = useEditMiView({ props, emits })
    view.mi_title.value = '更新タスク'
    await view.save()
    expect(props.gkill_api.update_mi).toHaveBeenCalled()
  })

  test('returns expected interface', () => {
    const view = useEditMiView({ props, emits })
    expect(view.mi_title).toBeDefined()
    expect(view.mi_board_name).toBeDefined()
    expect(typeof view.save).toBe('function')
  })
})

// ========== Helper for other edit views ==========

function createTypedKyouProps(dataType: string, typedField: string, typedData: Record<string, unknown>) {
  const td = { ...typedData }
  td.clone = () => ({ ...td, clone: td.clone })
  return createBaseProps({
    data_type: dataType,
    [typedField]: td,
    typed_kmemo: typedField === 'typed_kmemo' ? td : null,
    typed_mi: typedField === 'typed_mi' ? td : null,
  })
}

// ========== useEditNlogView ==========

describe('useEditNlogView', () => {
  test('initializes from nlog data', () => {
    const props = createTypedKyouProps('nlog', 'typed_nlog', {
      id: 'nlog-1', shop: 'テスト店', title: 'テスト支出', amount: 500,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    expect(view.nlog_title_value.value).toBe('テスト支出')
    expect(view.nlog_shop_value.value).toBe('テスト店')
  })

  test('returns expected interface', () => {
    const props = createTypedKyouProps('nlog', 'typed_nlog', {
      id: 'nlog-1', shop: '', title: '', amount: 0,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    expect(typeof view.save).toBe('function')
  })

  function createNlogProps(amount: number) {
    return createTypedKyouProps('nlog', 'typed_nlog', {
      id: 'nlog-1', shop: 'テスト店', title: 'テスト支出', amount,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
  }

  // サーバの書き込みは金額を整数でしか受け付けない。以前は Number.isNaN だけを見ていたので、
  // 欄が返す文字列の小数も空欄もそのまま送っていた
  test.each([
    ['文字列の小数', '1.5', GkillErrorCodes.nlog_amount_is_not_integer],
    ['数値の小数', 0.5, GkillErrorCodes.nlog_amount_is_not_integer],
    ['空欄', '', GkillErrorCodes.nlog_amount_is_blank],
  ])('金額が%sなら止めて update_nlog を呼ばない', async (_label, amount, error_code) => {
    const props = createNlogProps(500)
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    view.nlog_amount_value.value = amount
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
    const errors = errorCalls[0][1] as Array<{ error_code: string }>
    expect(errors.map(error => error.error_code)).toEqual([error_code])
    expect(props.gkill_api.update_nlog).not.toHaveBeenCalled()
    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
  })

  // 欄は書き換えると文字列を返す。文字列のまま送らず数値へ直す。負の金額（返金）は従来どおり通す
  test('文字列の負の整数は数値にして update_nlog へ送る', async () => {
    const props = createNlogProps(-500)
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    // 欄には符号の無い金額を出し、使ったお金か入ったお金かは切り替えで出す
    expect(view.nlog_amount_value.value).toBe(500)
    expect(view.nlog_kind.value).toBe('expense')
    view.nlog_amount_value.value = '-300'
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(0)
    const reqs = props.gkill_api.update_nlog.mock.calls.map((call: unknown[]) => call[0] as { nlog: { amount: unknown } })
    expect(reqs.map(req => req.nlog.amount)).toEqual([-300])
  })

  test('支出から収入へ切り替えるだけで更新になり、プラスで送る', async () => {
    const props = createNlogProps(-500)
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    view.nlog_kind.value = 'income'
    await view.save()
    const reqs = props.gkill_api.update_nlog.mock.calls.map((call: unknown[]) => call[0] as { nlog: { amount: unknown } })
    expect(reqs.map(req => req.nlog.amount)).toEqual([500])
  })

  test('空の欄のエラーは、保存を押してから欄の下に出し、入力すると消える', async () => {
    const view = useEditNlogView({ props: createNlogProps(-500), emits: vi.fn() })
    await vi.waitFor(() => expect(view.is_loading.value).toBe(false))
    view.nlog_shop_value.value = ''
    view.nlog_title_value.value = ''
    view.nlog_amount_value.value = ''
    const errors = () => [view.shop_errors.value, view.title_errors.value, view.amount_errors.value]
    expect(errors(), '保存を押す前から赤くなる').toEqual([[], [], []])
    await view.save()
    expect(errors()).toEqual([['REQUIRED_FIELD_MESSAGE'], ['REQUIRED_FIELD_MESSAGE'], ['NLOG_AMOUNT_IS_BLANK_MESSAGE']])
    view.nlog_shop_value.value = 'テスト店'
    expect(view.shop_errors.value).toEqual([])
    view.reset()
    expect(errors(), 'リセットしても残っている').toEqual([[], [], []])
  })

  test('保存済みの金額を触らずに保存すると、更新なしとして止まる', async () => {
    const props = createNlogProps(-500)
    // 記録本体と支出で日時がずれていると、日時の変更として更新になってしまう
    props.kyou.typed_nlog.related_time = props.kyou.related_time
    const emits = vi.fn()
    const view = useEditNlogView({ props, emits })
    await view.save()
    expect(props.gkill_api.update_nlog).not.toHaveBeenCalled()
  })
})

// ========== useEditURLogView ==========

describe('useEditURLogView', () => {
  test('initializes from urlog data', () => {
    const props = createTypedKyouProps('urlog', 'typed_urlog', {
      id: 'urlog-1', url: 'https://example.com', title: 'Example',
      favicon_image: '', thumbnail_image: '',
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditURLogView({ props, emits })
    expect(view.url.value).toBe('https://example.com')
  })

  describe('再取得', () => {
    // 開いた直後は記録を読み込んでいて、終わると入力欄が元の値になる。それを待ってから操作する
    async function create_view() {
      const time = new Date('2025-03-15T09:00:00')
      const props = createTypedKyouProps('urlog', 'typed_urlog', {
        id: 'urlog-1', url: 'https://example.com', title: 'Example', description: '説明',
        favicon_image: 'icon', thumbnail_image: 'thumbnail',
        related_time: time, create_time: time, update_time: time,
        create_app: 'gkill', create_device: 'test', create_user: 'admin',
        update_app: 'gkill', update_device: 'test', update_user: 'admin',
      })
      const view = useEditURLogView({ props, emits: vi.fn() })
      await vi.waitFor(() => expect(view.url.value).toBe('https://example.com'))
      await vi.waitFor(() => expect(view.is_loading.value).toBe(false))
      const sent = () => props.gkill_api.update_urlog.mock.calls.map((call: unknown[]) => call[0] as { re_get_urlog_content: boolean, urlog: Record<string, unknown> })
      return { view, sent }
    }

    test('最初はオフで、日時だけ直しても説明と画像を消さず、取り直しも頼まない', async () => {
      const { view, sent } = await create_view()
      expect(view.re_get_urlog_content.value).toBe(false)
      view.related_time_string.value = '10:00:00'
      await view.save()
      expect(sent()).toHaveLength(1)
      expect(sent()[0].re_get_urlog_content).toBe(false)
      expect(sent()[0].urlog).toMatchObject({ description: '説明', favicon_image: 'icon', thumbnail_image: 'thumbnail' })
    })

    test('URL を変えると自動でオンになり、元に戻すとオフになる', async () => {
      const { view, sent } = await create_view()
      view.url.value = 'https://example.com/new'
      await nextTick()
      expect(view.re_get_urlog_content.value).toBe(true)
      view.url.value = 'https://example.com'
      await nextTick()
      expect(view.re_get_urlog_content.value).toBe(false)
      view.url.value = 'https://example.com/new'
      await nextTick()
      await view.save()
      expect(sent()[0].re_get_urlog_content).toBe(true)
      // 取れなかった項目に前の値を残せるよう、今の値も一緒に送る
      expect(sent()[0].urlog).toMatchObject({ description: '説明', favicon_image: 'icon', thumbnail_image: 'thumbnail' })
    })

    test('利用者が外したあとに URL を変えても、勝手に入れ直さない', async () => {
      const { view } = await create_view()
      view.url.value = 'https://example.com/new'
      await nextTick()
      view.re_get_urlog_content.value = false
      view.onChangedReGetURLogContent()
      view.url.value = 'https://example.com/new2'
      await nextTick()
      expect(view.re_get_urlog_content.value).toBe(false)
    })

    test('チェックを入れただけでも保存できる', async () => {
      const { view, sent } = await create_view()
      view.re_get_urlog_content.value = true
      view.onChangedReGetURLogContent()
      await view.save()
      expect(sent()[0].re_get_urlog_content).toBe(true)
    })
  })

  test('returns expected interface', () => {
    const props = createTypedKyouProps('urlog', 'typed_urlog', {
      id: 'urlog-1', url: '', title: '', favicon_image: '', thumbnail_image: '',
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditURLogView({ props, emits })
    expect(typeof view.save).toBe('function')
  })
})

// ========== useEditTimeIsView ==========

describe('useEditTimeIsView', () => {
  test('initializes from timeis data', () => {
    const props = createTypedKyouProps('timeis', 'typed_timeis', {
      id: 'timeis-1', title: 'テスト時間',
      start_time: new Date('2025-03-15T09:00:00'), end_time: null,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditTimeIsView({ props, emits })
    expect(view.timeis_title.value).toBe('テスト時間')
  })

  test('returns expected interface', () => {
    const props = createTypedKyouProps('timeis', 'typed_timeis', {
      id: 'timeis-1', title: '',
      start_time: new Date(), end_time: null,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditTimeIsView({ props, emits })
    expect(typeof view.save).toBe('function')
  })
})

// ========== useEditLantanaView ==========

describe('useEditLantanaView', () => {
  test('initializes mood from lantana data', () => {
    const props = createTypedKyouProps('lantana', 'typed_lantana', {
      id: 'lantana-1', mood: 7,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditLantanaView({ props, emits })
    expect(view.mood.value).toBe(7)
  })

  test('returns expected interface', () => {
    const props = createTypedKyouProps('lantana', 'typed_lantana', {
      id: 'lantana-1', mood: 0,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditLantanaView({ props, emits })
    expect(typeof view.save).toBe('function')
  })
})

// ========== useEditKCView ==========

describe('useEditKCView', () => {
  test('initializes from kc data', () => {
    const props = createTypedKyouProps('kc', 'typed_kc', {
      id: 'kc-1', title: 'テストKC', num_value: 42,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditKCView({ props, emits })
    expect(view.title.value).toBe('テストKC')
  })

  test('空の欄のエラーは、保存を押してから欄の下に出し、リセットで消える', async () => {
    const props = createTypedKyouProps('kc', 'typed_kc', {
      id: 'kc-1', title: 'テストKC', num_value: 42,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const view = useEditKCView({ props, emits: vi.fn() })
    await vi.waitFor(() => expect(view.is_loading.value).toBe(false))
    view.title.value = ''
    view.num_value.value = ''
    expect([view.title_errors.value, view.num_value_errors.value], '保存を押す前から赤くなる').toEqual([[], []])
    await view.save()
    expect([view.title_errors.value, view.num_value_errors.value])
      .toEqual([['REQUIRED_FIELD_MESSAGE'], ['KC_NUM_VALUE_IS_BLANK_MESSAGE']])
    view.reset()
    expect([view.title_errors.value, view.num_value_errors.value]).toEqual([[], []])
  })

  test('欄が返す文字列は数値にして update_kc へ送り、リセットで数値も元に戻る', async () => {
    const props = createTypedKyouProps('kc', 'typed_kc', {
      id: 'kc-1', title: 'テストKC', num_value: 42,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const view = useEditKCView({ props, emits: vi.fn() })
    view.num_value.value = '064.2'
    await view.save()
    const sent = props.gkill_api.update_kc.mock.calls.map((call: unknown[]) => (call[0] as { kc: { num_value: unknown } }).kc.num_value)
    expect(sent).toEqual([64.2])
    view.reset()
    expect(view.num_value.value).toBe(42)
  })

  test('returns expected interface', () => {
    const props = createTypedKyouProps('kc', 'typed_kc', {
      id: 'kc-1', title: '', num_value: 0,
      related_time: new Date(), create_time: new Date(), update_time: new Date(),
      create_app: 'gkill', create_device: 'test', create_user: 'admin',
      update_app: 'gkill', update_device: 'test', update_user: 'admin',
    })
    const emits = vi.fn()
    const view = useEditKCView({ props, emits })
    expect(typeof view.save).toBe('function')
  })
})
