/**
 * KyouListViewDialog のイベント処理のテスト。
 *
 * このダイアログは Dnote の項目/集計リストをダブルクリックしたときに開く。
 * 中身のKyouにタグを足しても表示が変わらない、というバグの原因が3つあった。
 *   1. `requested_reload_kyou` を自分で処理していなかった（そのまま親へ渡すだけ）
 *   2. タグ/テキスト/通知のCRUDを「このリストの内容を変えないので」と無視していた
 *   3. `requested_open_rykv_dialog` を親へ持ち上げていたので、そこから出る
 *      `requested_reload_kyou` がページのreload_kyouにしか届かなかった
 * どれも再発しやすいのでここで固定する。
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(() => 0),
    refresh_kyou: vi.fn(),
    refresh_kyou_in_list: vi.fn(),
}))

import { ref, type Ref } from 'vue'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { kyou_dialog_relay_event_names } from '@/classes/kyou-view-relay'
import { useKyouListViewDialog } from '@/classes/use-kyou-list-view-dialog'
import type { Kyou } from '@/classes/datas/kyou'
import type { KyouListViewDialogProps } from '@/pages/dialogs/kyou-list-view-dialog-props'
import type { KyouListViewEmits } from '@/pages/views/kyou-list-view-emits'

const refresh_kyou_mock = refresh_kyou as unknown as ReturnType<typeof vi.fn>
const refresh_kyou_in_list_mock = refresh_kyou_in_list as unknown as ReturnType<typeof vi.fn>

function make_kyou(id: string): Kyou {
    const kyou = {
        id: id,
        data_type: 'kmemo_create',
        clone: () => kyou,
    }
    return kyou as unknown as Kyou
}

function build_dialog(options?: { host_rykv_dialogs?: boolean, kyous?: Array<Kyou>, navigate_similar?: (kyou: Kyou) => void, dialog_ids?: Array<string> }) {
    // 開いた順に渡す。足りなければ固定の ID にする
    const dialog_ids = [...(options?.dialog_ids ?? [])]
    const emits = vi.fn() as unknown as KyouListViewEmits & ReturnType<typeof vi.fn>
    const model_value: Ref<Array<Kyou> | undefined> = ref(options?.kyous ?? [])
    const props = {
        application_config: {},
        gkill_api: { generate_uuid: vi.fn(() => dialog_ids.shift() ?? 'dialog-uuid') },
        highlight_targets: [],
        list_height: 400,
        enable_context_menu: true,
        enable_dialog: true,
        force_show_latest_kyou_info: true,
        show_rep_name: true,
        host_rykv_dialogs: options?.host_rykv_dialogs,
        navigate_similar: options?.navigate_similar,
    } as unknown as KyouListViewDialogProps

    const dialog = useKyouListViewDialog({ props, emits, model_value })
    return { dialog, emits, model_value }
}

beforeEach(() => {
    refresh_kyou_mock.mockReset()
    refresh_kyou_in_list_mock.mockReset()
    refresh_kyou_mock.mockResolvedValue(null)
    refresh_kyou_in_list_mock.mockResolvedValue(undefined)
})

describe('useKyouListViewDialog crudRelayHandlers', () => {
    it('ダイアログ層の20イベントを全部登録する', () => {
        const { dialog } = build_dialog()

        expect(Object.keys(dialog.crudRelayHandlers).sort()).toEqual([...kyou_dialog_relay_event_names].sort())
    })

    // タグ/テキスト/通知の変更は updated_kyou を出さない。唯一の信号がこれ
    it('requested_reload_kyou で自分のリストを取得し直し、親にも中継する', async () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits, model_value } = build_dialog({ kyous: [kyou] })

        dialog.crudRelayHandlers.requested_reload_kyou(kyou)
        await Promise.resolve()

        expect(refresh_kyou_in_list_mock).toHaveBeenCalledWith(model_value.value, kyou, { requested_at: 0 })
        expect(emits).toHaveBeenCalledWith('requested_reload_kyou', kyou)
    })

    it('updated_kyou でも自分のリストを取得し直し、親にも中継する', async () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits, model_value } = build_dialog({ kyous: [kyou] })

        dialog.crudRelayHandlers.updated_kyou(kyou)
        await Promise.resolve()

        expect(refresh_kyou_in_list_mock).toHaveBeenCalledWith(model_value.value, kyou, { requested_at: 0 })
        expect(emits).toHaveBeenCalledWith('updated_kyou', kyou)
    })

    // 「このリストの内容を変えないので無視する」は誤り。
    // 要素数は変えないが要素の中身は変えるし、タグ名一覧が変わったことは親が知りたい
    it('タグ/テキスト/通知のCRUDと新規Kyouを無視せずに親へ渡す', () => {
        const { dialog, emits } = build_dialog()
        const relayed_event_names = [
            'registered_kyou',
            'registered_tag', 'updated_tag', 'deleted_tag',
            'registered_text', 'updated_text', 'deleted_text',
            'registered_notification', 'updated_notification', 'deleted_notification',
        ] as const

        for (const event_name of relayed_event_names) {
            const handler = dialog.crudRelayHandlers[event_name] as (...args: Array<unknown>) => void
            handler('payload')
            expect(emits, `${event_name} が親へ中継されていない`).toHaveBeenCalledWith(event_name, 'payload')
        }
    })

    it('deleted_kyou は自分のリストから消してから親へ中継する', () => {
        const kyou = make_kyou('kyou-1')
        const other = make_kyou('kyou-2')
        const { dialog, emits, model_value } = build_dialog({ kyous: [kyou, other] })

        dialog.crudRelayHandlers.deleted_kyou(kyou)

        expect(model_value.value).toEqual([other])
        expect(emits).toHaveBeenCalledWith('deleted_kyou', kyou)
    })

    it('クリックはフォーカス移動も伴う', () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits } = build_dialog()

        dialog.crudRelayHandlers.clicked_kyou(kyou)

        expect(emits).toHaveBeenCalledWith('focused_kyou', kyou)
        expect(emits).toHaveBeenCalledWith('clicked_kyou', kyou)
    })
})

describe('useKyouListViewDialog rykvダイアログのホスト', () => {
    // 親へも emit すると同じダイアログが2つ開く
    it('requested_open_rykv_dialog は親へ渡さず自分で開く', () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits } = build_dialog()

        dialog.crudRelayHandlers.requested_open_rykv_dialog('add_tag', kyou)

        expect(dialog.opened_dialogs.value).toHaveLength(1)
        expect(dialog.opened_dialogs.value[0].kind).toBe('add_tag')
        expect(emits).not.toHaveBeenCalledWith('requested_open_rykv_dialog', 'add_tag', kyou, undefined)
    })

    // 再取得は id キーの「再取得中」表示を、同じ Kyou を出している一覧の行にも出すので、
    // 開くたびに取得していたころは親の一覧が読み込み中に見えていた。
    // アプリ内の編集は updated_kyou / requested_reload_kyou で行が既に最新化されているので、
    // 開いた時点の Kyou をそのまま出す
    it('開いた直後には取得し直さない', async () => {
        const kyou = make_kyou('kyou-1')
        const { dialog } = build_dialog()

        dialog.crudRelayHandlers.requested_open_rykv_dialog('kyou', kyou)
        await Promise.resolve()
        await Promise.resolve()

        expect(refresh_kyou_mock).not.toHaveBeenCalled()
        expect(dialog.opened_dialogs.value[0].kyou.id).toBe('kyou-1')
    })

    // サーバの get_kyou は打刻を必ず開始の行で返すので、そのまま差し替えると日時が開始の日時に変わる
    it('取得し直しても、開いているダイアログの打刻の「終了」を「開始」に変えず、ほかの記録のダイアログは触らない', async () => {
        const start_time = new Date(2024, 0, 1, 9, 0, 0)
        const old_end_time = new Date(2024, 0, 1, 10, 0, 0)
        const new_end_time = new Date(2024, 0, 1, 11, 0, 0)
        const make_timeis_row = (data_type: string, related_time: Date, end_time: Date): Kyou => {
            const row = { id: 'timeis-1', data_type, related_time, typed_timeis: { start_time, end_time } }
            return { ...row, clone: () => make_timeis_row(data_type, related_time, end_time) } as unknown as Kyou
        }
        refresh_kyou_mock.mockResolvedValue(make_timeis_row('timeis_start', start_time, new_end_time))
        const { dialog } = build_dialog({ dialog_ids: ['dialog-end', 'dialog-other'] })
        dialog.open_rykv_dialog('kyou', make_timeis_row('timeis_end', old_end_time, old_end_time))
        dialog.open_rykv_dialog('kyou', make_kyou('kyou-other'))

        await dialog.reload_kyou({ id: 'timeis-1' } as unknown as Kyou)

        const [end_dialog, other_dialog] = dialog.opened_dialogs.value
        expect(end_dialog.id).toBe('dialog-end')
        expect(end_dialog.kyou.data_type).toBe('timeis_end')
        expect(end_dialog.kyou.related_time).toEqual(new_end_time)
        expect(other_dialog.kyou.id).toBe('kyou-other')
        expect(refresh_kyou_mock).toHaveBeenCalledTimes(1)
    })

    it('取得し直している間に閉じたダイアログは戻さず、残ったダイアログの中身を取り違えない', async () => {
        const kyou = make_kyou('kyou-1')
        let finish_refresh: (refreshed: Kyou) => void = () => { }
        refresh_kyou_mock.mockReturnValue(new Promise<Kyou>((resolve) => { finish_refresh = resolve }))
        const { dialog } = build_dialog({ dialog_ids: ['dialog-1', 'dialog-2'] })
        dialog.open_rykv_dialog('kyou', kyou)
        dialog.open_rykv_dialog('kyou', make_kyou('kyou-2'))

        const reload = dialog.reload_kyou(kyou)
        await Promise.resolve()
        dialog.close_rykv_dialog('dialog-1')
        finish_refresh(make_kyou('kyou-1'))
        await reload

        expect(dialog.opened_dialogs.value.map(opened => [opened.id, opened.kyou.id])).toEqual([['dialog-2', 'kyou-2']])
    })

    it('類似検索の一覧の中で「類似検索」を選んだら、ダイアログを足さずに次の一覧へ進む', async () => {
        const kyou = make_kyou('kyou-1')
        const navigate_similar = vi.fn()
        const { dialog, emits } = build_dialog({ navigate_similar: navigate_similar })

        // 一覧の行からも、中で開いた記録のダイアログからも同じ
        dialog.crudRelayHandlers.requested_open_rykv_dialog('similar_kyous', kyou)
        dialog.dialogHostHandlers.requested_open_rykv_dialog('similar_kyous', kyou)
        await Promise.resolve()

        expect(navigate_similar).toHaveBeenCalledTimes(2)
        expect(dialog.opened_dialogs.value).toHaveLength(0)
        expect(emits).not.toHaveBeenCalledWith('requested_open_rykv_dialog', 'similar_kyous', kyou, undefined)

        // ほかの一覧（集計の一覧など）では、似た記録のダイアログを開く
        const other = build_dialog()
        other.dialog.crudRelayHandlers.requested_open_rykv_dialog('similar_kyous', kyou)
        expect(other.dialog.opened_dialogs.value.map(opened => opened.kind)).toEqual(['similar_kyous'])
    })

    it('host_rykv_dialogs=false なら従来どおり親へ中継する', () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits } = build_dialog({ host_rykv_dialogs: false })

        dialog.crudRelayHandlers.requested_open_rykv_dialog('add_tag', kyou)

        expect(dialog.opened_dialogs.value).toHaveLength(0)
        expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'add_tag', kyou, undefined)
    })

    it('closed で該当ダイアログだけ閉じる', () => {
        const kyou = make_kyou('kyou-1')
        const { dialog } = build_dialog()

        dialog.crudRelayHandlers.requested_open_rykv_dialog('add_tag', kyou)
        const dialog_id = dialog.opened_dialogs.value[0].id
        dialog.dialogHostHandlers.closed(dialog_id)

        expect(dialog.opened_dialogs.value).toHaveLength(0)
    })

    // ダイアログの中で起きたタグ追加が、このダイアログのリストに戻ってくる経路
    it('ホストしたダイアログからの requested_reload_kyou でリストを取得し直す', async () => {
        const kyou = make_kyou('kyou-1')
        const { dialog, emits, model_value } = build_dialog({ kyous: [kyou] })

        dialog.dialogHostHandlers.requested_reload_kyou(kyou)
        await Promise.resolve()

        expect(refresh_kyou_in_list_mock).toHaveBeenCalledWith(model_value.value, kyou, { requested_at: 0 })
        expect(emits).toHaveBeenCalledWith('requested_reload_kyou', kyou)
    })
})
