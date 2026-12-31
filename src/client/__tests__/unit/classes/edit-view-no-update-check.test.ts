/**
 * 編集ビューの「更新がありません」判定のテスト。
 *
 * 判定に関連日時が入っていないと、日時だけ変えたときにエラーになって
 * 保存もクローズもされない（＝ユーザからは操作が効かないように見える）。
 * kmemo / kc / lantana がこの形だった。
 *
 * 履歴の古い行から開いたときは、何も変えていなくても保存できること（前の内容に戻す操作。
 * documents/adr/0435-restore-past-version-as-is.md）も、ここで全部の編集画面について確かめる。
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import moment from 'moment'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_instance: vi.fn(() => ({ get_session_id: vi.fn(() => 'mock-session') })),
    get_gkill_api: vi.fn(() => ({ get_session_id: vi.fn(() => 'mock-session') })),
  },
}))

vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
}))

import { useEditKmemoView } from '@/classes/use-edit-kmemo-view'
import { useEditKCView } from '@/classes/use-edit-kc-view'
import { useEditIDFKyouView } from '@/classes/use-edit-idf-kyou-view'
import { useEditLantanaView } from '@/classes/use-edit-lantana-view'
import { useEditMiView } from '@/classes/use-edit-mi-view'
import { useEditMiReKyouView } from '@/classes/use-edit-mi-re-kyou-view'
import { useEditNlogView } from '@/classes/use-edit-nlog-view'
import { useEditReKyouView } from '@/classes/use-edit-re-kyou-view'
import { useEditTimeIsView } from '@/classes/use-edit-time-is-view'
import { useEditURLogView } from '@/classes/use-edit-ur-log-view'
import { useEditTagView } from '@/classes/use-edit-tag-view'
import { useEditTextView } from '@/classes/use-edit-text-view'
import { useEditNotificationView } from '@/classes/use-edit-notification-view'

const base_time = new Date('2026-01-01T09:00:00')
const application_config = { device: 'test-device', user_id: 'admin', for_share_kyou: false }
const ok_response = { messages: null, errors: null }

function make_typed_stub(extra: Record<string, unknown>) {
  const stub = {
    id: 'kyou-1',
    related_time: base_time,
    is_deleted: false,
    update_time: base_time,
    ...extra,
    clone: () => ({ ...stub, clone: stub.clone }),
  }
  return stub
}

function make_kyou(typed_key: string, typed: Record<string, unknown>) {
  const kyou: Record<string, unknown> = {
    id: 'kyou-1',
    related_time: base_time,
    abort_controller: new AbortController(),
    load_typed_datas: vi.fn().mockResolvedValue([]),
  }
  kyou[typed_key] = typed
  kyou.clone = () => {
    const cloned = { ...kyou }
    cloned.abort_controller = new AbortController()
    cloned.clone = kyou.clone
    return cloned
  }
  return kyou
}

function emitted(emits: ReturnType<typeof vi.fn>, name: string) {
  return emits.mock.calls.filter(call => call[0] === name)
}

/** 「更新がありません」エラーが出たか */
function has_no_update_error(emits: ReturnType<typeof vi.fn>) {
  return emitted(emits, 'received_errors').some(call => {
    const errors = call[1] as Array<{ error_message: string }>
    return errors.some(e => e.error_message.includes('NO_UPDATE'))
  })
}

/** 編集は本体とタグを tx でまとめて commit_tx で確定する（ADR-0410）。そのぶんのモック */
function make_tx_api<T extends Record<string, unknown>>(update: T) {
  return {
    ...update,
    generate_uuid: vi.fn(() => 'tx-1'),
    commit_tx: vi.fn(async () => ({ ...ok_response })),
    discard_tx: vi.fn(async () => ({ ...ok_response })),
    get_kyou: vi.fn(async () => ({ ...ok_response, kyou_histories: [{ id: 'kyou-1' }] })),
  }
}

describe('編集ビューは関連日時だけ変えても保存できる', () => {
  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => { })
  })

  it('kmemo: 本文はそのままで日時だけ変えたら更新リクエストが飛ぶ', async () => {
    const emits = vi.fn()
    const api = make_tx_api({ update_kmemo: vi.fn(async () => ({ ...ok_response })) })
    const kyou = make_kyou('typed_kmemo', make_typed_stub({ content: '本文' }))
    const view = useEditKmemoView({
      props: { kyou: kyou as never, gkill_api: api as never, application_config: application_config as never } as never,
      emits: emits as never,
    })

    // 日時だけ1時間ずらす
    view.related_time_string.value = moment(base_time).add(1, 'hour').format('HH:mm:ss')
    await view.save()

    expect(has_no_update_error(emits), '日時だけ変えたのに「更新なし」になっている').toBe(false)
    expect(api.update_kmemo).toHaveBeenCalledTimes(1)
    expect(emitted(emits, 'requested_close_dialog')).toHaveLength(1)
  })

  it('kmemo: 本文も日時も変えなければ「更新なし」で閉じない', async () => {
    const emits = vi.fn()
    const api = make_tx_api({ update_kmemo: vi.fn(async () => ({ ...ok_response })) })
    const kyou = make_kyou('typed_kmemo', make_typed_stub({ content: '本文' }))
    const view = useEditKmemoView({
      props: { kyou: kyou as never, gkill_api: api as never, application_config: application_config as never } as never,
      emits: emits as never,
    })

    await view.save()

    expect(has_no_update_error(emits)).toBe(true)
    expect(api.update_kmemo).not.toHaveBeenCalled()
    expect(emitted(emits, 'requested_close_dialog')).toHaveLength(0)
  })

  it('kc: タイトルと数値はそのままで日時だけ変えたら更新リクエストが飛ぶ', async () => {
    const emits = vi.fn()
    const api = make_tx_api({ update_kc: vi.fn(async () => ({ ...ok_response })) })
    const kyou = make_kyou('typed_kc', make_typed_stub({ title: 'タイトル', num_value: 1 }))
    const view = useEditKCView({
      props: { kyou: kyou as never, gkill_api: api as never, application_config: application_config as never } as never,
      emits: emits as never,
    })

    view.related_time_string.value = moment(base_time).add(1, 'hour').format('HH:mm:ss')
    await view.save()

    expect(has_no_update_error(emits), '日時だけ変えたのに「更新なし」になっている').toBe(false)
    expect(api.update_kc).toHaveBeenCalledTimes(1)
    expect(emitted(emits, 'requested_close_dialog')).toHaveLength(1)
  })
})

type EditView = { save: () => Promise<void> }
type SavedData = { is_deleted: boolean, update_time: Date } & Record<string, unknown>

const settings = {
  ...application_config,
  mi_default_board: 'Inbox',
  tag_struct: { children: [] },
  mi_board_struct: { board_name: '', children: [{ board_name: 'Inbox', children: [] }] },
}

/** 履歴の行の状態。過去のバージョンか、削除されたときのバージョンか */
interface HistoryRow {
  is_past_version: boolean
  is_deleted: boolean
}

interface EditCase {
  name: string
  api_name: string
  request_key: string
  /** 記録の関連日時・開始日時など、選んだバージョンのまま残るべき日時の項目 */
  time_key: string
  open: (row: HistoryRow, api: unknown, emits: unknown) => EditView
}

/** 記録の編集画面1つぶん。画面は props.kyou だけを受け取る */
function kyou_case(
  name: string,
  time_key: string,
  typed: Record<string, unknown>,
  use_view: (options: { props: never, emits: never }) => unknown,
  prepare?: (view: Record<string, { value: unknown }>) => void,
): EditCase {
  return {
    name,
    api_name: 'update_' + name,
    request_key: name,
    time_key,
    open: (row, api, emits) => {
      const kyou = make_kyou('typed_' + name, make_typed_stub({ ...typed, is_deleted: row.is_deleted }))
      kyou.is_past_version = row.is_past_version
      const view = use_view({
        props: { kyou, gkill_api: api, application_config: settings } as never,
        emits: emits as never,
      })
      prepare?.(view as Record<string, { value: unknown }>)
      return view as EditView
    },
  }
}

/** タグ・テキスト・通知の編集画面1つぶん。過去のバージョンなのは付いている側で、記録ではない */
function attached_case(
  name: string,
  time_key: string,
  data: Record<string, unknown>,
  use_view: (options: { props: never, emits: never }) => unknown,
): EditCase {
  return {
    name,
    api_name: 'update_' + name,
    request_key: name,
    time_key,
    open: (row, api, emits) => use_view({
      props: {
        kyou: make_kyou('typed_kmemo', make_typed_stub({ content: '本文' })),
        [name]: make_typed_stub({ ...data, target_id: 'kyou-1', ...row }),
        gkill_api: api,
        application_config: settings,
      } as never,
      emits: emits as never,
    }) as EditView,
  }
}

const schedule = { board_name: 'Inbox', estimate_start_time: base_time, estimate_end_time: null, limit_time: null, is_checked: false }

const edit_cases: Array<EditCase> = [
  kyou_case('kmemo', 'related_time', { content: '本文' }, useEditKmemoView),
  kyou_case('kc', 'related_time', { title: 'タイトル', num_value: 1 }, useEditKCView),
  kyou_case('nlog', 'related_time', { title: '品名', shop: '店', amount: -100 }, useEditNlogView),
  // 気分の値は、花の部品に聞いて読む
  kyou_case('lantana', 'related_time', { mood: 5 }, useEditLantanaView,
    view => { view.edit_lantana_flowers.value = { get_mood: async () => 5 } }),
  kyou_case('urlog', 'related_time', { title: '題名', url: 'https://example.com/' }, useEditURLogView),
  kyou_case('timeis', 'start_time', { title: '打刻', start_time: base_time, end_time: null }, useEditTimeIsView),
  kyou_case('mi', 'estimate_start_time', { title: 'タスク', ...schedule }, useEditMiView),
  kyou_case('mirekyou', 'estimate_start_time', { target_id: 'target-1', ...schedule }, useEditMiReKyouView),
  kyou_case('rekyou', 'related_time', { target_id: 'target-1' }, useEditReKyouView),
  kyou_case('idf_kyou', 'related_time', { file_name: 'a.png' }, useEditIDFKyouView),
  attached_case('tag', 'related_time', { tag: 'タグ' }, useEditTagView),
  attached_case('text', 'related_time', { text: 'テキスト' }, useEditTextView),
  attached_case('notification', 'notification_time', { content: '通知', notification_time: base_time }, useEditNotificationView),
]

describe('履歴の行から開いた編集画面', () => {
  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => { })
  })

  async function open_and_save(edit_case: EditCase, row: HistoryRow) {
    const update = vi.fn(async (_req: Record<string, SavedData>) => ({ ...ok_response }))
    const api = {
      ...make_tx_api({ [edit_case.api_name]: update }),
      get_mi_board_list: vi.fn(async () => ({ ...ok_response, boards: ['Inbox'] })),
    }
    const emits = vi.fn()
    const view = edit_case.open(row, api, emits)
    // 画面を開いたときの読み込みが終わってから押す
    await new Promise(resolve => setTimeout(resolve, 0))
    await view.save()
    return { update, emits }
  }

  it.each(edit_cases)('$name: 過去のバージョンは、何も変えずに保存でき、日時もそのバージョンのままになる', async (edit_case) => {
    const before_save = Date.now()
    const { update, emits } = await open_and_save(edit_case, { is_past_version: true, is_deleted: false })

    expect(has_no_update_error(emits), '前の内容に戻せない').toBe(false)
    expect(update).toHaveBeenCalledTimes(1)
    const saved = update.mock.calls[0][0][edit_case.request_key]
    expect((saved[edit_case.time_key] as Date).getTime(), '記録の日時が変わっている').toBe(base_time.getTime())
    expect(saved.update_time.getTime(), '更新日時は保存した時刻になる').toBeGreaterThanOrEqual(before_save)
    expect(emitted(emits, 'requested_close_dialog')).toHaveLength(1)
  })

  it.each(edit_cases)('$name: 削除されたときのバージョンから戻しても、削除した状態にならない', async (edit_case) => {
    const { update } = await open_and_save(edit_case, { is_past_version: true, is_deleted: true })

    expect(update).toHaveBeenCalledTimes(1)
    expect(update.mock.calls[0][0][edit_case.request_key].is_deleted).toBe(false)
  })

  it.each(edit_cases)('$name: 最新版は、何も変えなければ「更新なし」で閉じない', async (edit_case) => {
    const { update, emits } = await open_and_save(edit_case, { is_past_version: false, is_deleted: false })

    expect(has_no_update_error(emits)).toBe(true)
    expect(update).not.toHaveBeenCalled()
    expect(emitted(emits, 'requested_close_dialog')).toHaveLength(0)
  })
})
