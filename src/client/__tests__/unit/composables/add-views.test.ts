/**
 * Add View Composable tests.
 * Tests validation logic and API call behavior for add operations.
 */
import { vi } from 'vitest'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_instance: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
      generate_uuid: vi.fn(() => 'test-uuid-' + Math.random().toString(36).slice(2, 8)),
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
import { useAddMiView } from '@/classes/use-add-mi-view'
import { useAddTagView } from '@/classes/use-add-tag-view'
import { useAddNlogView } from '@/classes/use-add-nlog-view'
import { useAddURLogView } from '@/classes/use-add-ur-log-view'
import { useAddLantanaView } from '@/classes/use-add-lantana-view'
import { useAddTimeIsView } from '@/classes/use-add-time-is-view'
import { useAddKCView } from '@/classes/use-add-kc-view'
import { useAddTextView } from '@/classes/use-add-text-view'
import { useAddNotificationView } from '@/classes/use-add-notification-view'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'

function createBaseProps() {
  return {
    gkill_api: createMockGkillAPI() as never,
    application_config: {
      device: 'test-device',
      user_id: 'admin',
      mi_default_board: 'Inbox',
      tag_struct: { children: [] },
      // ボードの実在確認(use-confirm-unknown-mi-board)が参照するボードツリー
      mi_board_struct: {
        board_name: '',
        children: [
          { board_name: 'Inbox', children: [] },
          { board_name: 'Work', children: [] },
        ],
      },
    } as never,
  }
}

// ========== useAddMiView ==========

describe('useAddMiView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    props.gkill_api.get_mi_board_list.mockResolvedValue({
      boards: ['Inbox', 'Work'],
      messages: [],
      errors: [],
    })
    emits = vi.fn()
  })

  test('initializes with default board from application_config', () => {
    const view = useAddMiView({ props, emits })
    expect(view.mi_board_name.value).toBe('Inbox')
  })

  test('initializes with empty title', () => {
    const view = useAddMiView({ props, emits })
    expect(view.mi_title.value).toBe('')
  })

  test('save() emits received_errors when title is blank', async () => {
    const view = useAddMiView({ props, emits })
    view.mi_title.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('save() calls add_mi API on valid input', async () => {
    props.gkill_api.add_mi.mockResolvedValue({
      messages: [{ message_code: 'OK' }],
      errors: [],
      added_mi: { id: 'new-id' },
    })
    const view = useAddMiView({ props, emits })
    view.mi_title.value = 'テストタスク'
    await view.save()
    expect(props.gkill_api.add_mi).toHaveBeenCalled()
  })

  test('reset() clears title', () => {
    const view = useAddMiView({ props, emits })
    view.mi_title.value = 'something'
    view.reset()
    expect(view.mi_title.value).toBe('')
  })

  test('load_mi_board_names() calls get_mi_board_list API', async () => {
    const view = useAddMiView({ props, emits })
    await view.load_mi_board_names()
    expect(props.gkill_api.get_mi_board_list).toHaveBeenCalled()
  })

  // サーバのボード一覧はマップ反復順で返るので、並び順は ApplicationConfig のボードツリーに従う
  test('ボード名は ApplicationConfig の設定順に並ぶ', async () => {
    props.gkill_api.get_mi_board_list.mockResolvedValue({
      boards: ['Work', 'Inbox'],
      messages: [],
      errors: [],
    })
    const view = useAddMiView({ props, emits })
    await view.load_mi_board_names()
    expect(view.mi_board_names.value).toStrictEqual(['Inbox', 'Work'])
  })

  test('設定に無いボードはAPIの順のまま末尾へ', async () => {
    props.gkill_api.get_mi_board_list.mockResolvedValue({
      boards: ['新ボードB', 'Work', '新ボードA', 'Inbox'],
      messages: [],
      errors: [],
    })
    const view = useAddMiView({ props, emits })
    await view.load_mi_board_names()
    expect(view.mi_board_names.value).toStrictEqual(['Inbox', 'Work', '新ボードB', '新ボードA'])
  })

  // ＋ボタンで作ったボードはまだボードツリーに無いので末尾に出るが、候補には必ず入る
  test('update_board_name() で足したボードが候補に入り選択される', async () => {
    const view = useAddMiView({ props, emits })
    await view.load_mi_board_names()
    view.update_board_name('新しいボード')
    expect(view.mi_board_names.value).toStrictEqual(['Inbox', 'Work', '新しいボード'])
    expect(view.mi_board_name.value).toBe('新しいボード')
  })

  test('returns expected interface', () => {
    const view = useAddMiView({ props, emits })
    expect(view.mi_title).toBeDefined()
    expect(view.mi_board_name).toBeDefined()
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
    expect(typeof view.load_mi_board_names).toBe('function')
  })
})

// ========== useAddTagView ==========

describe('useAddTagView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    const base = createBaseProps()
    props = {
      ...base,
      kyou: {
        id: 'target-kyou-id',
        related_time: new Date(),
        clone: () => ({ id: 'target-kyou-id', related_time: new Date() }),
      },
    }
    emits = vi.fn()
  })

  test('initializes with empty tag name', () => {
    const view = useAddTagView({ props, emits })
    expect(view.tag_name.value).toBe('')
  })

  test('save() emits received_errors when tag text empty', async () => {
    const view = useAddTagView({ props, emits })
    view.tag_name.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('save() with valid input does not emit errors (may show confirmation dialog)', async () => {
    props.gkill_api.add_tag.mockResolvedValue({
      messages: [{ message_code: 'OK' }],
      errors: [],
      added_tag: { tag: 'テスト' },
    })
    const view = useAddTagView({ props, emits })
    view.tag_name.value = 'テストタグ'
    await view.save()
    // save() may show a confirmation dialog for unknown tags before calling API
    // Verify no errors emitted for valid input
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(0)
  })

  test('すでに付いているタグは付けず、知らせて画面を開いたままにする', async () => {
    props.gkill_api.get_tags_by_target_id.mockResolvedValue({ tags: [{ id: 'attached-tag', tag: 'Work' }], messages: [], errors: [] })
    const view = useAddTagView({ props, emits })
    view.tag_name.value = 'work'
    await view.confirm_save()

    expect(props.gkill_api.add_tag).not.toHaveBeenCalled()
    const messages = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_messages').flatMap(c => c[1] as Array<{ message: string }>)
    expect(messages.map(message => message.message)).toEqual(['TAG_IS_ALREADY_ATTACHED_MESSAGE'])
    expect(emits.mock.calls.some((c: unknown[]) => c[0] === 'requested_close_dialog')).toBe(false)
  })

  test('returns expected interface', () => {
    const view = useAddTagView({ props, emits })
    expect(view.tag_name).toBeDefined()
    expect(typeof view.save).toBe('function')
    expect(view.show_kyou).toBeDefined()
  })
})

// ========== useAddNlogView ==========

describe('useAddNlogView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  // 連番の uuid（tx_id と行ごとの id を見分けるため。mock-api のデフォルトは固定値）と、
  // 受け取った id をそのまま返す get_kyou にする
  function use_distinct_ids(): void {
    let n = 0
    props.gkill_api.generate_uuid.mockImplementation(() => `uuid-${++n}`)
    props.gkill_api.get_kyou.mockImplementation((req: { id: string }) =>
      Promise.resolve({ kyou_histories: [{ id: req.id }], messages: [], errors: [] }))
  }

  test('店名は空、品名と金額の行は1行・空で始まる', () => {
    const view = useAddNlogView({ props, emits })
    expect(view.nlog_shop_value.value).toBe('')
    expect(view.nlog_rows.value.length).toBe(1)
    expect(view.nlog_rows.value[0].title).toBe('')
    expect(view.nlog_rows.value[0].amount).toBe('')
    expect(view.nlog_rows.value[0].kind, '最初は支出').toBe('expense')
    expect(view.can_delete_row.value).toBe(false)
  })

  // 検査の順は 金額 → 店名 → 品名。店名と金額を入れて品名だけ空にしないと、店名のエラーで通ってしまい
  // 品名の検査が消えても気づけない
  test('店名と金額を入れて品名だけ空なら nlog_title_is_blank で止め、add_nlog を呼ばない', async () => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].amount = 100
    view.nlog_rows.value[0].title = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
    const errors = errorCalls[0][1] as Array<{ error_code: string }>
    expect(errors.map(error => error.error_code)).toEqual([GkillErrorCodes.nlog_title_is_blank])
    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()
  })

  // v-text-field（type="number"）は空欄を '' で返す。実装は防御として null も空として扱うので、null の行はその防御を試す。
  // どちらも Number() は 0 にするので、空の判定が消えると金額 0 の支出がエラーも出ずに保存される
  test.each([
    ['空文字', ''],
    ['null', null],
  ])('金額が %s の行があれば nlog_amount_is_blank で止め、add_nlog を1回も呼ばない', async (_label, blank_amount) => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = blank_amount as never
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
    const errors = errorCalls[0][1] as Array<{ error_code: string }>
    expect(errors.map(error => error.error_code)).toEqual([GkillErrorCodes.nlog_amount_is_blank])
    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()
    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
  })

  // サーバの書き込みは金額を整数でしか受け付けない（メモ帳の支出と同じ）。小数を送ると書き込みで失敗し、
  // 利用者にはわかりにくいエラーになる。2行目に小数を置き、1行目だけ書かれることも無いことを確かめる
  test.each([
    ['文字列の小数', '1.5'],
    ['数値の小数', 0.5],
    ['負の小数', '-2.5'],
  ])('金額が%sの行があれば nlog_amount_is_not_integer で止め、add_nlog を1回も呼ばない', async (_label, decimal_amount) => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = decimal_amount
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
    const errors = errorCalls[0][1] as Array<{ error_code: string, error_message: string }>
    expect(errors.map(error => error.error_code)).toEqual([GkillErrorCodes.nlog_amount_is_not_integer])
    expect(errors.map(error => error.error_message)).toEqual(['NLOG_AMOUNT_IS_NOT_INTEGER_MESSAGE'])
    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()
    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
  })

  // 「支出」のまま負の数を打つ以前の書き方でも、符号が二重に反転して収入にならないこと
  test('支出に負の整数を打ってもマイナスのまま、数値にして add_nlog へ送る', async () => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].title = '返金'
    view.nlog_rows.value[0].amount = '-300'
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(0)
    const reqs = props.gkill_api.add_nlog.mock.calls.map((call: unknown[]) => call[0] as { nlog: { amount: number } })
    expect(reqs.map(req => req.nlog.amount)).toEqual([-300])
  })

  // 未知タグの確認ダイアログは非モーダルなので、確認している間に金額を小数へ書き換えられる。
  // 確認から来た保存（confirm_save）も検査し直さないと、小数がそのまま送られる
  test('未知タグの確認中に金額を小数へ書き換えたら、confirm_save でも止めて add_nlog を呼ばない', async () => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.kyou_tags_view.value = { get_tag_names: () => ['未知タグ'], reset: () => { } }
    await view.save()
    expect(view.unknown_tags.value).toEqual(['未知タグ'])
    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()

    view.nlog_rows.value[0].amount = '1.5'
    await view.confirm_save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
    const errors = errorCalls[0][1] as Array<{ error_code: string }>
    expect(errors.map(error => error.error_code)).toEqual([GkillErrorCodes.nlog_amount_is_not_integer])
    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()
    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
  })

  test('save() calls add_nlog API on valid input', async () => {
    props.gkill_api.add_nlog.mockResolvedValue({
      messages: [{ message_code: 'OK' }],
      errors: [],
    })
    const view = useAddNlogView({ props, emits })
    view.nlog_rows.value[0].title = 'テスト支出'
    view.nlog_shop_value.value = 'テスト店'
    view.nlog_rows.value[0].amount = 500
    await view.save()
    expect(props.gkill_api.add_nlog).toHaveBeenCalled()
  })

  test('行を足して消せる。最後の1行は消えず、reset で1行に戻る', () => {
    const view = useAddNlogView({ props, emits })
    view.add_row()
    view.add_row()
    expect(view.nlog_rows.value.length).toBe(3)
    expect(new Set(view.nlog_rows.value.map(row => row.row_key)).size).toBe(3)
    expect(view.can_delete_row.value).toBe(true)
    view.nlog_rows.value[1].title = '2行目'
    view.delete_row(0)
    expect(view.nlog_rows.value.map(row => row.title)).toEqual(['2行目', ''])
    view.delete_row(5)
    expect(view.nlog_rows.value.length).toBe(2)
    view.delete_row(0)
    view.delete_row(0)
    expect(view.nlog_rows.value.length).toBe(1)
    view.add_row()
    view.reset()
    expect(view.nlog_rows.value.length).toBe(1)
  })

  // 負の添字を通すと splice(-1, 1) が末尾の行を消す
  test('delete_row(-1) は何も消さない', () => {
    const view = useAddNlogView({ props, emits })
    view.add_row()
    view.add_row()
    view.nlog_rows.value[0].title = '1行目'
    view.nlog_rows.value[1].title = '2行目'
    view.nlog_rows.value[2].title = '3行目'
    view.delete_row(-1)
    expect(view.nlog_rows.value.map(row => row.title)).toEqual(['1行目', '2行目', '3行目'])
  })

  // メモ帳の支出と同じく、店名と関連時刻は全行で共有し、1行が1件になる。
  // 全行を1つの tx に積むので、1件でも失敗したら何も残らない
  test('2行なら同じ tx で add_nlog を2回呼び、店名と関連時刻は共通・id は別', async () => {
    use_distinct_ids()
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = '150'
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = 120
    view.nlog_rows.value[1].kind = 'income'

    await view.save()

    const reqs = props.gkill_api.add_nlog.mock.calls.map((call: unknown[]) => call[0] as {
      nlog: { id: string, shop: string, title: string, amount: number, related_time: Date }, tx_id: string
    })
    expect(reqs.length).toBe(2)
    expect(reqs[0].tx_id).toBe(reqs[1].tx_id)
    expect(reqs[0].nlog.id).not.toBe(reqs[1].nlog.id)
    expect(reqs.map(req => req.nlog.shop)).toEqual(['コンビニ', 'コンビニ'])
    expect(reqs.map(req => req.nlog.title)).toEqual(['おにぎり', 'お茶'])
    // 入力欄が返す文字列の金額は数値にして送る。支出はマイナス、収入はプラス（行ごとに選べる）
    expect(reqs.map(req => req.nlog.amount)).toEqual([-150, 120])
    expect(reqs[0].nlog.related_time.getTime()).toBe(reqs[1].nlog.related_time.getTime())
    expect(props.gkill_api.commit_tx).toHaveBeenCalledTimes(1)
    const registered = emits.mock.calls.filter((c: unknown[]) => c[0] === 'registered_kyou').map((c: unknown[]) => (c[1] as { id: string }).id)
    expect(registered).toEqual(reqs.map(req => req.nlog.id))
  })

  test('タグは全行に付け、registered_tag はタグ名ごとに1回、順序は add_nlog→add_tag→…→commit_tx→registered_kyou', async () => {
    use_distinct_ids()
    const call_order: string[] = []
    props.gkill_api.add_nlog.mockImplementation(() => {
      call_order.push('add_nlog')
      return Promise.resolve({ added_kyou: null, messages: [], errors: [] })
    })
    props.gkill_api.add_tag.mockImplementation(() => {
      call_order.push('add_tag')
      return Promise.resolve({ added_tag: null, messages: [], errors: [] })
    })
    props.gkill_api.commit_tx.mockImplementation(() => {
      call_order.push('commit_tx')
      return Promise.resolve({ committed: [], messages: [], errors: [] })
    })
    const ordered_emits = vi.fn((event: string) => {
      if (event === 'registered_kyou' || event === 'registered_tag') {
        call_order.push(event)
      }
    })
    const view = useAddNlogView({ props, emits: ordered_emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = 120
    view.kyou_tags_view.value = { get_tag_names: () => ['食費'], reset: () => { } }
    props.application_config.tag_struct = { children: [{ tag_name: '食費', children: [] }] }

    await view.save()

    expect(call_order).toEqual([
      'add_nlog', 'add_tag', 'add_nlog', 'add_tag', 'commit_tx',
      'registered_tag', 'registered_kyou', 'registered_kyou',
    ])
  })

  test('2行目が不正なら何も書かない', async () => {
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = ''

    await view.save()

    expect(props.gkill_api.add_nlog).not.toHaveBeenCalled()
    expect(emits.mock.calls.map((c: unknown[]) => c[0])).toContain('received_errors')
  })

  test('2行目の add_nlog が失敗したら discard_tx して registered_kyou を出さない（1行目も残らない）', async () => {
    use_distinct_ids()
    props.gkill_api.add_nlog
      .mockResolvedValueOnce({ added_kyou: null, messages: [], errors: [] })
      .mockResolvedValueOnce({ added_kyou: null, messages: [], errors: [{ error_code: 'ERR_TEST', error_message: 'ng' }] })
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = 120

    await view.save()

    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
    expect(props.gkill_api.discard_tx).toHaveBeenCalledTimes(1)
    const events = emits.mock.calls.map((c: unknown[]) => c[0])
    expect(events).toContain('received_errors')
    expect(events).not.toContain('registered_kyou')
  })

  // commit 後の再取得は行ごと。取得できた行はその場で差し込み、取得できなかった行はエラーを出さずに飛ばし、
  // 一覧全体の再取得（requested_reload_list）は1件も取得できなかったときだけ行う
  test('一部の行だけ Kyou が引けなくても requested_reload_list は出さず、引けた行だけ registered_kyou を出す', async () => {
    use_distinct_ids()
    props.gkill_api.get_kyou.mockImplementation((req: { id: string }) => {
      // 2行目の id だけ引けない（add_nlog に渡した id から取る。連番の何番かには依らない）
      const second_id = (props.gkill_api.add_nlog.mock.calls[1][0] as { nlog: { id: string } }).nlog.id
      if (req.id === second_id) {
        return Promise.resolve({ kyou_histories: [], messages: [], errors: [{ error_code: 'ERR_TEST', error_message: 'ng' }] })
      }
      return Promise.resolve({ kyou_histories: [{ id: req.id }], messages: [], errors: [] })
    })
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = 120

    await view.save()

    expect(props.gkill_api.commit_tx).toHaveBeenCalledTimes(1)
    const first_id = (props.gkill_api.add_nlog.mock.calls[0][0] as { nlog: { id: string } }).nlog.id
    const registered = emits.mock.calls.filter((c: unknown[]) => c[0] === 'registered_kyou').map((c: unknown[]) => (c[1] as { id: string }).id)
    expect(registered).toEqual([first_id])
    const events = emits.mock.calls.map((c: unknown[]) => c[0])
    expect(events).not.toContain('requested_reload_list')
    expect(events).toContain('requested_close_dialog')
  })

  test('全行の Kyou が取得できなければ registered_kyou を出さず requested_reload_list を代わりに出す', async () => {
    // mock-api の get_kyou はデフォルトで kyou_histories が空（= 取得できない）
    const view = useAddNlogView({ props, emits })
    view.nlog_shop_value.value = 'コンビニ'
    view.nlog_rows.value[0].title = 'おにぎり'
    view.nlog_rows.value[0].amount = 150
    view.add_row()
    view.nlog_rows.value[1].title = 'お茶'
    view.nlog_rows.value[1].amount = 120

    await view.save()

    expect(props.gkill_api.commit_tx).toHaveBeenCalledTimes(1)
    const events = emits.mock.calls.map((c: unknown[]) => c[0])
    expect(events).not.toContain('registered_kyou')
    expect(events.filter(event => event === 'requested_reload_list').length).toBe(1)
  })

  test('returns expected interface', () => {
    const view = useAddNlogView({ props, emits })
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
    expect(typeof view.add_row).toBe('function')
    expect(typeof view.delete_row).toBe('function')
  })
})

// ========== useAddURLogView ==========

describe('useAddURLogView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  test('initializes with empty URL', () => {
    const view = useAddURLogView({ props, emits })
    expect(view.url.value).toBe('')
  })

  test('save() emits received_errors when URL is blank', async () => {
    const view = useAddURLogView({ props, emits })
    view.url.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('returns expected interface', () => {
    const view = useAddURLogView({ props, emits })
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
  })

  // その場で差し込む処理(use-registered-kyou-local-insert.ts)は渡されたKyouをそのまま使わず
  // refresh_kyou で取得し直すので、その時点でサーバにタグが入っていれば
  // attached_tags 込みで差し込まれる。逆に registered_kyou を先に emit すると、
  // タグで絞り込んだ列が空のタグ列を見て「一致しない」と判定し、
  // エラーも出ないまま行が現れない。順序が唯一の対策
  // 2026-09-15 からは本体とタグを1つの tx に積み、commit_tx が通ってから取得し直して emit する。
  // 「タグが付いてから」という決まりは「commit が終わってから」に変わった（ADR-0410）
  test('registered_kyou は add_tag と commit_tx が終わってから emit される', async () => {
    const call_order: string[] = []
    props.gkill_api.add_urlog.mockImplementation((req: { tx_id: string | null }) => {
      call_order.push('add_urlog')
      expect(req.tx_id).not.toBeNull()
      // tx 中は added_kyou が返らない（一時リポジトリにしか無い）
      return Promise.resolve({ added_kyou: null, messages: [], errors: [] })
    })
    // 遅延させて「先にemitしていないか」を確実に捕まえる
    props.gkill_api.add_tag.mockImplementation((req: { tag: { tag: string }, tx_id: string | null }) => new Promise(resolve => {
      setTimeout(() => {
        call_order.push('add_tag')
        expect(req.tx_id).not.toBeNull()
        resolve({ added_tag: null, messages: [], errors: [] })
      }, 10)
    }))
    props.gkill_api.commit_tx.mockImplementation(() => new Promise(resolve => {
      setTimeout(() => {
        call_order.push('commit_tx')
        resolve({ committed: [], messages: [], errors: [] })
      }, 10)
    }))
    props.gkill_api.get_kyou.mockResolvedValue({ kyou_histories: [{ id: 'new-urlog-id' }], messages: [], errors: [] })
    // emitされた瞬間に記録する。save()が返ってから mock.calls を読むと
    // 実際の順序に関わらず registered_kyou が最後に積まれて検査にならない
    const ordered_emits = vi.fn((event: string) => {
      if (event === 'registered_kyou') {
        call_order.push('registered_kyou')
      }
    })
    const view = useAddURLogView({ props, emits: ordered_emits })
    view.url.value = 'https://example.com/'
    // タグ欄の子ビューは親から見ると template ref。値を返すだけのスタブで十分
    view.kyou_tags_view.value = { get_tag_names: () => ['既知タグ'], reset: () => { } }
    // 未知タグ確認を挟ませないため、タグツリーに入れておく
    props.application_config.tag_struct = { children: [{ tag_name: '既知タグ', children: [] }] }

    await view.save()

    expect(call_order).toEqual(['add_urlog', 'add_tag', 'commit_tx', 'registered_kyou'])
    expect(props.gkill_api.discard_tx).not.toHaveBeenCalled()
  })

  test('タグの追加が失敗したら discard_tx して registered_kyou を出さない（何も保存されていない）', async () => {
    props.gkill_api.add_urlog.mockResolvedValue({ added_kyou: null, messages: [], errors: [] })
    props.gkill_api.add_tag.mockResolvedValue({ added_tag: null, messages: [], errors: [{ error_code: 'ERR_TEST', error_message: 'ng' }] })
    const view = useAddURLogView({ props, emits })
    view.url.value = 'https://example.com/'
    view.kyou_tags_view.value = { get_tag_names: () => ['既知タグ'], reset: () => { } }
    props.application_config.tag_struct = { children: [{ tag_name: '既知タグ', children: [] }] }

    await view.save()

    expect(props.gkill_api.commit_tx).not.toHaveBeenCalled()
    expect(props.gkill_api.discard_tx).toHaveBeenCalledTimes(1)
    const events = emits.mock.calls.map(call => call[0])
    expect(events).toContain('received_errors')
    expect(events).not.toContain('registered_kyou')
    expect(events).not.toContain('registered_tag')
  })

  test('commit_tx が失敗したら discard_tx して registered_kyou を出さない', async () => {
    props.gkill_api.add_urlog.mockResolvedValue({ added_kyou: null, messages: [], errors: [] })
    props.gkill_api.commit_tx.mockResolvedValue({ committed: [], messages: [], errors: [{ error_code: 'ERR000419', error_message: 'rolled back' }] })
    const view = useAddURLogView({ props, emits })
    view.url.value = 'https://example.com/'

    await view.save()

    expect(props.gkill_api.discard_tx).toHaveBeenCalledTimes(1)
    const events = emits.mock.calls.map(call => call[0])
    expect(events).toContain('received_errors')
    expect(events).not.toContain('registered_kyou')
  })

  test('タグ名が新しいときは保存せず確認ダイアログを開く', async () => {
    const view = useAddURLogView({ props, emits })
    view.url.value = 'https://example.com/'
    view.kyou_tags_view.value = { get_tag_names: () => ['新しいタグ'], reset: () => { } }

    await view.save()

    expect(view.unknown_tags.value).toEqual(['新しいタグ'])
    expect(props.gkill_api.add_urlog).not.toHaveBeenCalled()
    expect(props.gkill_api.add_tag).not.toHaveBeenCalled()
  })

  test('タグを書かなければ add_tag は呼ばれない', async () => {
    props.gkill_api.add_urlog.mockResolvedValue({ added_kyou: { id: 'new-urlog-id' }, messages: [], errors: [] })
    const view = useAddURLogView({ props, emits })
    view.url.value = 'https://example.com/'
    view.kyou_tags_view.value = { get_tag_names: () => [], reset: () => { } }

    await view.save()

    expect(props.gkill_api.add_urlog).toHaveBeenCalledTimes(1)
    expect(props.gkill_api.add_tag).not.toHaveBeenCalled()
  })
})

// ========== useAddLantanaView ==========

describe('useAddLantanaView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  test('initializes with default mood value', () => {
    const view = useAddLantanaView({ props, emits })
    expect(view.mood).toBeDefined()
  })

  test('returns expected interface', () => {
    const view = useAddLantanaView({ props, emits })
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
  })
})

// ========== useAddTimeIsView ==========

describe('useAddTimeIsView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  test('initializes with empty title', () => {
    const view = useAddTimeIsView({ props, emits })
    expect(view.timeis_title.value).toBe('')
  })

  test('save() emits received_errors when title is blank', async () => {
    const view = useAddTimeIsView({ props, emits })
    view.timeis_title.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  test('returns expected interface', () => {
    const view = useAddTimeIsView({ props, emits })
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
  })
})

// ========== useAddKCView ==========

describe('useAddKCView', () => {
  let props: Record<string, unknown>
  let emits: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createBaseProps()
    emits = vi.fn()
  })

  test('initializes with empty title', () => {
    const view = useAddKCView({ props, emits })
    expect(view.title.value).toBe('')
  })

  test('save() emits received_errors when title is blank', async () => {
    const view = useAddKCView({ props, emits })
    view.title.value = ''
    await view.save()
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBeGreaterThan(0)
  })

  // 0 を入れておくと、消さずに打ったときに「064.2」になり、文字列のまま送られて保存できなかった
  test('数値欄は空で始まり、空のままなら kc_num_value_is_blank で止める', async () => {
    const view = useAddKCView({ props, emits })
    expect(view.num_value.value).toBe('')
    view.title.value = '体重'
    await view.save()
    const errors = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors').map((c: unknown[]) => (c[1] as Array<{ error_code: string }>)[0].error_code)
    expect(errors).toEqual([GkillErrorCodes.kc_num_value_is_blank])
    expect(props.gkill_api.add_kc).not.toHaveBeenCalled()
  })

  test('欄が返す文字列は数値にして add_kc へ送る', async () => {
    const view = useAddKCView({ props, emits })
    view.title.value = '体重'
    view.num_value.value = '064.2'
    await view.save()
    expect(props.gkill_api.add_kc.mock.calls.map((call: unknown[]) => (call[0] as { kc: { num_value: unknown } }).kc.num_value)).toEqual([64.2])
  })

  test('returns expected interface', () => {
    const view = useAddKCView({ props, emits })
    expect(typeof view.save).toBe('function')
    expect(typeof view.reset).toBe('function')
  })
})

// ========== 必須の欄 ==========

// 欄を離れただけで「必須です」と出ると、書いている途中の画面が赤くなる
describe('必須の欄のエラーは、保存を押したあとだけ欄の下に出る', () => {
  type Field = { errors: () => Array<string>, input: () => void, message?: string }
  type Opened = { view: { save: () => Promise<void>, reset?: () => void }, fields: Array<Field> }
  const REQUIRED = 'REQUIRED_FIELD_MESSAGE'

  function open(name: string): Opened {
    const props = { ...createBaseProps(), kyou: { id: 'target-kyou-id' } } as never
    const emits = vi.fn() as never
    switch (name) {
      case 'タスク': {
        ;(props as { gkill_api: { get_mi_board_list: ReturnType<typeof vi.fn> } }).gkill_api.get_mi_board_list.mockResolvedValue({ boards: [], messages: [], errors: [] })
        const view = useAddMiView({ props, emits })
        return { view, fields: [{ errors: () => view.mi_title_errors.value, input: () => { view.mi_title.value = 'a' } }] }
      }
      case 'タグ': {
        const view = useAddTagView({ props, emits })
        return { view, fields: [{ errors: () => view.tag_name_errors.value, input: () => { view.tag_name.value = 'a' } }] }
      }
      case 'テキスト': {
        const view = useAddTextView({ props, emits })
        return { view, fields: [{ errors: () => view.text_errors.value, input: () => { view.text_value.value = 'a' } }] }
      }
      case '通知': {
        const view = useAddNotificationView({ props, emits })
        return { view, fields: [{ errors: () => view.content_errors.value, input: () => { view.content_value.value = 'a' } }] }
      }
      case '打刻': {
        const view = useAddTimeIsView({ props, emits })
        return { view, fields: [{ errors: () => view.timeis_title_errors.value, input: () => { view.timeis_title.value = 'a' } }] }
      }
      case 'ブックマーク': {
        const view = useAddURLogView({ props, emits })
        return { view, fields: [{ errors: () => view.url_errors.value, input: () => { view.url.value = 'https://example.com/' } }] }
      }
      case '数値': {
        const view = useAddKCView({ props, emits })
        return {
          view, fields: [
            { errors: () => view.title_errors.value, input: () => { view.title.value = 'a' } },
            { errors: () => view.num_value_errors.value, input: () => { view.num_value.value = '64.2' }, message: 'KC_NUM_VALUE_IS_BLANK_MESSAGE' },
          ],
        }
      }
      default: {
        const view = useAddNlogView({ props, emits })
        const row = () => view.nlog_rows.value[0]
        return {
          view: { save: view.save }, fields: [
            { errors: () => view.shop_errors.value, input: () => { view.nlog_shop_value.value = 'a' } },
            { errors: () => view.row_title_errors(row()), input: () => { row().title = 'a' } },
            { errors: () => view.row_amount_errors(row()), input: () => { row().amount = '100' }, message: 'NLOG_AMOUNT_IS_BLANK_MESSAGE' },
          ],
        }
      }
    }
  }

  test.each(['タスク', 'タグ', 'テキスト', '通知', '打刻', 'ブックマーク', '数値', '支出'])('%s', async (name) => {
    const { view, fields } = open(name)
    for (const field of fields) {
      expect(field.errors(), '保存を押す前から出ている').toEqual([])
    }
    await view.save()
    for (const field of fields) {
      expect(field.errors()).toEqual([field.message ?? REQUIRED])
      field.input()
      expect(field.errors(), '入力したのに消えない').toEqual([])
    }
  })

  test.each(['タスク', '打刻', 'ブックマーク', '数値'])('%s: リセットすると消える', async (name) => {
    const { view, fields } = open(name)
    await view.save()
    view.reset?.()
    for (const field of fields) {
      expect(field.errors()).toEqual([])
    }
  })

  test('支出: 小数の金額は整数で書くよう出し、行を足した直後は空の行をエラーにしない', async () => {
    const view = useAddNlogView({ props: createBaseProps() as never, emits: vi.fn() as never })
    view.nlog_rows.value[0].amount = '1.5'
    await view.save()
    expect(view.row_amount_errors(view.nlog_rows.value[0])).toEqual(['NLOG_AMOUNT_IS_NOT_INTEGER_MESSAGE'])

    view.add_row()
    expect(view.row_title_errors(view.nlog_rows.value[1])).toEqual([])
    await view.save()
    expect(view.row_title_errors(view.nlog_rows.value[1])).toEqual([REQUIRED])
  })
})
