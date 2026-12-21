/**
 * ポート（開発コード rudbeckia）の画面ウィンドウの一覧を持つホスト。
 *
 * 同じ種類のウィンドウが上限に達したら、新しく開かずに「その種類で最後に開いた1枚」を前へ出す。
 * 以前は v-for の ref 配列を opened_dialogs の添字で取り出し、show() を呼んでいた。
 * ref 配列は元の配列と同じ順に並ぶ保証が無く、show() は既に開いているウィンドウに何もしない
 * （前へも出ない）ので、上限に達してから＋メニューを押しても何も起きなかった。
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest'
import { nextTick } from 'vue'

let uuid_seq = 0
vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: {
        get_instance: () => ({ generate_uuid: () => `dialog-${++uuid_seq}` }),
        get_gkill_api: () => ({ generate_uuid: () => `dialog-${++uuid_seq}` }),
    },
}))

import {
    useRudbeckiaPageDialogHost,
    load_saved_rudbeckia_page_dialogs,
    RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY,
    RUDBECKIA_RESTORE_INTERVAL_MS,
} from '@/classes/use-rudbeckia-page-dialog-host'
import { RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND } from '@/pages/views/rudbeckia-page-kind'

function make_host() {
    const emits = vi.fn()
    return useRudbeckiaPageDialogHost({ emits: emits as unknown as Parameters<typeof useRudbeckiaPageDialogHost>[0]['emits'] })
}

describe('useRudbeckiaPageDialogHost', () => {
    test('上限に達したら、その種類で最後に開いた1枚を id で探して前へ出す', () => {
        const host = make_host()
        for (let i = 0; i < RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND; i++) {
            host.show('rykv')
            // 別の種類を挟んで、添字と種類ごとの並びをずらす
            host.show('mi')
        }
        const focus_by_id = new Map<string, ReturnType<typeof vi.fn>>()
        // ref の登録順を opened_dialogs と逆にする（v-for の ref 配列は順序を保証しない）
        for (const dialog of [...host.opened_dialogs.value].reverse()) {
            const focus = vi.fn()
            focus_by_id.set(dialog.id, focus)
            host.set_dialog_ref(dialog.id, { focus })
        }
        const rykv_dialogs = host.opened_dialogs.value.filter(dialog => dialog.kind === 'rykv')
        const newest_rykv = rykv_dialogs[rykv_dialogs.length - 1]

        host.show('rykv')

        expect(host.opened_dialogs.value.filter(dialog => dialog.kind === 'rykv').length).toBe(RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND)
        for (const [id, focus] of focus_by_id) {
            expect(focus, id).toHaveBeenCalledTimes(id === newest_rykv.id ? 1 : 0)
        }
    })

    test('外れた ref（null）は取り出さない', () => {
        const host = make_host()
        for (let i = 0; i < RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND; i++) {
            host.show('dashboard')
        }
        const dashboards = host.opened_dialogs.value
        const newest = dashboards[dashboards.length - 1]
        const focus = vi.fn()
        host.set_dialog_ref(newest.id, { focus })
        host.set_dialog_ref(newest.id, null)

        host.show('dashboard')

        expect(focus).not.toHaveBeenCalled()
    })
})

// 再読込しても、開いていたウィンドウを同じ番号で開き直す（一度に全部は開かない）
describe('開いていたウィンドウを開き直す', () => {
    beforeEach(() => {
        localStorage.clear()
        vi.useFakeTimers()
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    test('開いた・閉じたウィンドウの種類と番号を覚える', async () => {
        const host = make_host()
        host.show('rykv')
        host.show('mi')
        host.show('rykv')
        await nextTick()
        host.close(host.opened_dialogs.value[1].id)
        await nextTick()
        expect(load_saved_rudbeckia_page_dialogs()).toEqual([
            { kind: 'rykv', slot_index: 0, cascade_index: 0 },
            { kind: 'rykv', slot_index: 1, cascade_index: 2 },
        ])
    })

    test('同じ番号で1枚ずつ開き直し、開き直している途中は覚えている一覧を書き換えない', async () => {
        localStorage.setItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY, JSON.stringify([
            { kind: 'mi', slot_index: 1, cascade_index: 3 },
            { kind: 'dashboard', slot_index: 0, cascade_index: 0 },
        ]))
        const host = make_host()
        const restoring = host.restore_opened_dialogs()
        await nextTick()
        // 1枚目だけ開いている（2枚目は間をあけてから）
        expect(host.opened_dialogs.value.map(dialog => dialog.kind)).toEqual(['mi'])
        expect(JSON.parse(localStorage.getItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY) ?? '[]')).toHaveLength(2)
        await vi.advanceTimersByTimeAsync(RUDBECKIA_RESTORE_INTERVAL_MS)
        await restoring
        expect(host.opened_dialogs.value.map(dialog => [dialog.kind, dialog.slot_index, dialog.cascade_index])).toEqual([
            ['mi', 1, 3],
            ['dashboard', 0, 0],
        ])
    })

    test('壊れた値・知らない種類・上限を超える番号・同じ番号の重複は開かない', () => {
        localStorage.setItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY, JSON.stringify([
            { kind: 'rykv', slot_index: 0, cascade_index: 0 },
            { kind: 'rykv', slot_index: 0, cascade_index: 1 },
            { kind: 'kftl', slot_index: 0, cascade_index: 2 },
            { kind: 'mi', slot_index: RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND, cascade_index: 3 },
            { kind: 'mi', slot_index: '0', cascade_index: 4 },
            null,
        ]))
        expect(load_saved_rudbeckia_page_dialogs()).toEqual([{ kind: 'rykv', slot_index: 0, cascade_index: 0 }])
        localStorage.setItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY, '{壊れた')
        expect(load_saved_rudbeckia_page_dialogs()).toEqual([])
    })
})
