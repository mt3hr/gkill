/**
 * Context Menu Composable tests.
 * Tests the representative useKmemoContextMenu deeply.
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
      generate_uuid: vi.fn(() => 'mock-uuid'),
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
import { makeKyouWithKmemo } from '../../helpers/factory'
import { useKmemoContextMenu } from '@/classes/use-kmemo-context-menu'
import { useMiContextMenu } from '@/classes/use-mi-context-menu'
import { useNlogContextMenu } from '@/classes/use-nlog-context-menu'
import { useKCContextMenu } from '@/classes/use-kc-context-menu'
import { useURLogContextMenu } from '@/classes/use-ur-log-context-menu'
import { useTimeIsContextMenu } from '@/classes/use-time-is-context-menu'
import { useLantanaContextMenu } from '@/classes/use-lantana-context-menu'
import { useIDFKyouContextMenu } from '@/classes/use-idf-kyou-context-menu'
import { useReKyouContextMenu } from '@/classes/use-re-kyou-context-menu'
import { useMiReKyouContextMenu } from '@/classes/use-mi-re-kyou-context-menu'
import { useGitCommitLogContextMenu } from '@/classes/use-git-commit-log-context-menu'
import { usePluginHtmlContextMenu } from '@/classes/use-plugin-html-context-menu'
import { useAttachedTextContextMenu } from '@/classes/use-attached-text-context-menu'
import { useAttachedNotificationContextMenu } from '@/classes/use-attached-notification-context-menu'

// Mock clipboard
Object.assign(navigator, {
  clipboard: { writeText: vi.fn().mockResolvedValue(undefined) },
})

function createMockProps() {
  return {
    gkill_api: createMockGkillAPI() as never,
    application_config: {
      device: 'test-device',
      user_id: 'admin',
      mi_default_board: 'Inbox',
      session_is_local: false,
    } as never,
    kyou: {
      ...makeKyouWithKmemo('テストメモ'),
      clone: () => ({ ...makeKyouWithKmemo('テストメモ') }),
    } as never,
    highlight_targets: [],
    enable_context_menu: true,
    enable_dialog: true,
  }
}

describe('useKmemoContextMenu', () => {
  let props: ReturnType<typeof createMockProps>
  let emits: ReturnType<typeof vi.fn>
  let menu: ReturnType<typeof useKmemoContextMenu>

  beforeEach(() => {
    vi.clearAllMocks()
    props = createMockProps()
    emits = vi.fn()
    menu = useKmemoContextMenu({ props, emits })
  })

  test('initial state: is_show is false', () => {
    expect(menu.is_show.value).toBe(false)
  })

  test('show() sets is_show=true', async () => {
    const event = new MouseEvent('contextmenu', { clientX: 100, clientY: 200 }) as never
    await menu.show(event)
    expect(menu.is_show.value).toBe(true)
  })

  test('show() loads tag history from gkill_api', async () => {
    props.gkill_api.get_saved_tag_history.mockReturnValue(['tag1', 'tag2'])
    await menu.show(new MouseEvent('contextmenu') as never)
    expect(menu.tag_history.value).toEqual(['tag1', 'tag2'])
  })

  test('copy_id() calls clipboard.writeText with kyou.id', async () => {
    await menu.copy_id()
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(props.kyou.id)
  })

  test('copy_id() emits received_messages', async () => {
    await menu.copy_id()
    const calls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_messages')
    expect(calls.length).toBe(1)
  })

  test('show_edit_kmemo_dialog() emits requested_open_rykv_dialog with edit_kmemo', async () => {
    await menu.show_edit_kmemo_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'edit_kmemo', props.kyou)
  })

  test('show_add_tag_dialog() emits with add_tag kind', async () => {
    await menu.show_add_tag_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'add_tag', props.kyou)
  })

  test('show_add_text_dialog() emits with add_text kind', async () => {
    await menu.show_add_text_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'add_text', props.kyou)
  })

  test('show_confirm_delete_kyou_dialog() emits with confirm_delete_kyou', async () => {
    await menu.show_confirm_delete_kyou_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'confirm_delete_kyou', props.kyou)
  })

  test('show_confirm_rekyou_dialog() emits with confirm_re_kyou', async () => {
    await menu.show_confirm_rekyou_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'confirm_re_kyou', props.kyou)
  })

  test('show_add_mi_re_kyou_dialog() emits with add_mi_re_kyou', async () => {
    await menu.show_add_mi_re_kyou_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'add_mi_re_kyou', props.kyou)
  })

  test('add_tag_from_history() splits on \\u3001 and calls add_tag for each', async () => {
    props.gkill_api.add_tag.mockResolvedValue({
      messages: [{ message_code: 'MSG_OK' }],
      errors: [],
      added_tag: { tag: 'タグA' },
    })
    await menu.add_tag_from_history('タグA\u3001タグB')
    expect(props.gkill_api.add_tag).toHaveBeenCalledTimes(2)
  })

  test('add_tag_from_history() emits registered_tag per tag', async () => {
    props.gkill_api.add_tag.mockResolvedValue({
      messages: [],
      errors: [],
      added_tag: { tag: 'タグ' },
    })
    await menu.add_tag_from_history('タグ')
    const calls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'registered_tag')
    expect(calls.length).toBe(1)
  })

  test('add_tag_from_history() emits received_errors on API failure', async () => {
    props.gkill_api.add_tag.mockResolvedValue({
      messages: [],
      errors: [{ error_code: 'ERR001', error_message: 'failed' }],
    })
    await menu.add_tag_from_history('テスト')
    const errorCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_errors')
    expect(errorCalls.length).toBe(1)
  })

  test('add_tag_from_history() calls push_tag_to_history', async () => {
    props.gkill_api.add_tag.mockResolvedValue({ messages: [], errors: [], added_tag: {} })
    await menu.add_tag_from_history('テスト')
    expect(props.gkill_api.push_tag_to_history).toHaveBeenCalledWith('テスト')
  })

  // メモなどはデータベースの中にあり、開いても記録そのものは見られない。開く項目はファイルの記録だけが持つ
  test('ファイルの記録だけが「フォルダを開く」「ファイルを開く」を持つ', async () => {
    expect('open_folder' in menu).toBe(false)
    expect('open_file' in menu).toBe(false)

    const idf_menu = useIDFKyouContextMenu({ props: props as never, emits: emits as never })
    await idf_menu.open_folder()
    expect(props.gkill_api.open_directory).toHaveBeenCalled()
    await idf_menu.open_file()
    expect(props.gkill_api.open_file).toHaveBeenCalled()
  })

  // 位置は自前計算をやめて Vuetify の :target に渡す座標そのものになった。
  // 以前は `typeof ... === 'string'` を見るだけで、値が正しいかは検証していなかった
  test('show() puts the click point into menu_target', async () => {
    const event = new MouseEvent('contextmenu', { clientX: 731, clientY: 402 }) as never
    await menu.show(event)
    expect(menu.menu_target.value).toEqual([731, 402])
  })

  test('menu_target follows the latest click point', async () => {
    await menu.show(new MouseEvent('contextmenu', { clientX: 10, clientY: 20 }) as never)
    await menu.show(new MouseEvent('contextmenu', { clientX: 300, clientY: 400 }) as never)
    expect(menu.menu_target.value).toEqual([300, 400])
  })

  test('tag_history ref is initialized as array', () => {
    expect(Array.isArray(menu.tag_history.value)).toBe(true)
  })

  test('returns all expected methods', () => {
    expect(typeof menu.show).toBe('function')
    expect(typeof menu.copy_id).toBe('function')
    expect(typeof menu.show_edit_kmemo_dialog).toBe('function')
    expect(typeof menu.show_add_tag_dialog).toBe('function')
    expect(typeof menu.show_add_text_dialog).toBe('function')
    expect(typeof menu.show_confirm_delete_kyou_dialog).toBe('function')
    expect(typeof menu.show_confirm_rekyou_dialog).toBe('function')
    expect(typeof menu.show_kyou_histories_dialog).toBe('function')
    expect(typeof menu.add_tag_from_history).toBe('function')
  })
})

// ========== Other entity context menus ==========
// Each follows the same pattern as useKmemoContextMenu.
// Test basic functionality: initialization, show, copy_id.

const entityMenus = [
  { name: 'useMiContextMenu', factory: useMiContextMenu },
  { name: 'useNlogContextMenu', factory: useNlogContextMenu },
  { name: 'useKCContextMenu', factory: useKCContextMenu },
  { name: 'useURLogContextMenu', factory: useURLogContextMenu },
  { name: 'useTimeIsContextMenu', factory: useTimeIsContextMenu },
  { name: 'useLantanaContextMenu', factory: useLantanaContextMenu },
  { name: 'useIDFKyouContextMenu', factory: useIDFKyouContextMenu },
  { name: 'useReKyouContextMenu', factory: useReKyouContextMenu },
  { name: 'useMiReKyouContextMenu', factory: useMiReKyouContextMenu },
  { name: 'useGitCommitLogContextMenu', factory: useGitCommitLogContextMenu },
] as const

describe.each(entityMenus)('$name', ({ factory }) => {
  test('is_show starts as false', () => {
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never)
    expect(menu.is_show.value).toBe(false)
  })

  test('show() sets is_show=true', async () => {
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never)
    await menu.show(new MouseEvent('contextmenu', { clientX: 50, clientY: 50 }) as never)
    expect(menu.is_show.value).toBe(true)
  })

  test('copy_id() emits received_messages', async () => {
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never)
    await menu.copy_id()
    const msgCalls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_messages')
    expect(msgCalls.length).toBe(1)
  })

  test('has add_tag_from_history method', () => {
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never)
    expect(typeof menu.add_tag_from_history).toBe('function')
  })
})

// ========== 履歴のタグの付け直し（記録の12種類すべて） ==========
// サーバの重複チェックはタグの ID だけを見るので、付いているタグを除かないと同じ名前が2つ付く。

const allKyouMenus = [
  { name: 'useKmemoContextMenu', factory: useKmemoContextMenu },
  { name: 'usePluginHtmlContextMenu', factory: usePluginHtmlContextMenu },
  ...entityMenus,
] as const

describe.each(allKyouMenus)('$name の履歴のタグ', ({ factory }) => {
  async function add_from_history(tag_value: string) {
    const props = createMockProps()
    const gkill_api = props.gkill_api as unknown as ReturnType<typeof createMockGkillAPI>
    gkill_api.get_tags_by_target_id.mockResolvedValue({ tags: [{ id: 'attached-tag', tag: 'Work' }], messages: [], errors: [] })
    gkill_api.add_tag.mockImplementation(async (req: { tag: unknown }) => ({ added_tag: req.tag, messages: [], errors: [] }))
    const emits = vi.fn()
    const menu = factory({ props, emits } as never) as { add_tag_from_history: (tag_value: string) => Promise<void> }
    await menu.add_tag_from_history(tag_value)
    return { added: gkill_api.add_tag.mock.calls.map(call => (call[0] as { tag: { tag: string } }).tag.tag), emits }
  }

  test('すでに付いているタグは付けず、付いていることを知らせる（大文字と小文字は区別しない）', async () => {
    const { added, emits } = await add_from_history('work')
    expect(added).toEqual([])
    const messages = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_messages').flatMap(c => c[1] as Array<{ message: string }>)
    expect(messages.map(message => message.message)).toEqual(['TAG_IS_ALREADY_ATTACHED_MESSAGE'])
  })

  test('付いていないタグだけを付ける', async () => {
    const { added } = await add_from_history('Work、読み物')
    expect(added).toEqual(['読み物'])
  })
})

// ========== ReKyou / MiReKyou ==========
// 参照先を持つ2種別。実装を揃えているので同じ項目が出ることを固定する。

const referenceMenus = [
  { name: 'useReKyouContextMenu', factory: useReKyouContextMenu },
  { name: 'useMiReKyouContextMenu', factory: useMiReKyouContextMenu },
] as const

describe.each(referenceMenus)('$name (参照先を持つ種別)', ({ factory }) => {
  test('リポストできる', async () => {
    // 他のKyou種別11個と揃える。MiReKyouだけ抜けていた
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never) as { show_confirm_rekyou_dialog: () => Promise<void> }
    await menu.show_confirm_rekyou_dialog()
    expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'confirm_re_kyou', props.kyou)
  })

  test('内容をコピーできる', async () => {
    // 参照先のattached_kyouは遅延解決されるので、本文が空でも例外にならないこと
    const props = createMockProps()
    const emits = vi.fn()
    const menu = factory({ props, emits } as never) as { copy_content: () => Promise<void> }
    await expect(menu.copy_content()).resolves.toBeUndefined()
  })
})

// ========== 付随データ（テキスト・通知） ==========
// Kyou 本体の「内容コピー」と同じ規則: 本文があればコピーしてメッセージを1つ出し、空なら何もしない。

const attachedMenus = [
  {
    name: 'useAttachedTextContextMenu',
    make: (content: string, emits: ReturnType<typeof vi.fn>) => useAttachedTextContextMenu({
      props: { ...createMockProps(), text: { id: 'text-id-1', text: content } } as never,
      emits: emits as never,
    }),
    id: 'text-id-1',
    message_code: 'MSG9000027',
  },
  {
    name: 'useAttachedNotificationContextMenu',
    make: (content: string, emits: ReturnType<typeof vi.fn>) => useAttachedNotificationContextMenu({
      props: { ...createMockProps(), notification: { id: 'notification-id-1', content: content } } as never,
      emits: emits as never,
    }),
    id: 'notification-id-1',
    message_code: 'MSG9000028',
  },
] as const

describe.each(attachedMenus)('$name (付随データ)', ({ make, id, message_code }) => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  test('copy_content() は本文をクリップボードへ書き、メッセージを1つ出す', async () => {
    const emits = vi.fn()
    const menu = make('本文の1行目\n本文の2行目', emits)
    await menu.copy_content()
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('本文の1行目\n本文の2行目')
    const calls = emits.mock.calls.filter((c: unknown[]) => c[0] === 'received_messages')
    expect(calls.length).toBe(1)
    const messages = calls[0][1] as Array<{ message_code: string, message: string }>
    expect(messages[0].message_code).toBe(message_code)
    expect(messages[0].message).toBe('COPIED_CONTENT_MESSAGE')
  })

  test('copy_content() は本文が空ならクリップボードを書き換えず、メッセージも出さない', async () => {
    const emits = vi.fn()
    const menu = make('', emits)
    await menu.copy_content()
    expect(navigator.clipboard.writeText).not.toHaveBeenCalled()
    expect(emits).not.toHaveBeenCalled()
  })

  test('copy_id() は付随データの id をコピーする', async () => {
    const emits = vi.fn()
    const menu = make('本文', emits)
    await menu.copy_id()
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(id)
  })
})
