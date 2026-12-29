/**
 * useMiReKyouView composable tests.
 * 一覧の行に収まる表示 (compact) への切り替えと、参照先の1行サマリを検証する。
 */
import { describe, test, expect, vi } from 'vitest'
import { nextTick, shallowReactive } from 'vue'
// use-mi-re-kyou-view は req_res 経由で GkillAPIRequest に依存する。
// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させないと class extends が undefined になる。
import '@/classes/api/gkill-api'
import { prevent_click_default } from '@/classes/click-default-action'
import { useMiReKyouView } from '@/classes/use-mi-re-kyou-view'
import type { MiReKyouViewProps } from '@/pages/views/mi-re-kyou-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { makeKyou, makeKyouWithKmemo, makeMiReKyou } from '../../helpers/factory'

vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))

const noop_emits = (() => { }) as unknown as KyouViewEmits

/** get_kyou が返す Kyou。本番は GkillAPI が Kyou のインスタンスに詰め直すのでメソッドを持っている */
function makeTargetKyou(content = '参照先のメモ') {
    return {
        ...makeKyouWithKmemo(content),
        load_typed_datas: vi.fn().mockResolvedValue([]),
    }
}

function createProps(options: {
    height?: number | string,
    target_kyou?: unknown,
    errors?: Array<unknown>,
    mirekyou?: Record<string, unknown>,
    draggable?: boolean,
} = {}): MiReKyouViewProps & { gkill_api: { get_kyou: ReturnType<typeof vi.fn> } } {
    const kyou_histories = options.target_kyou === null ? [] : [options.target_kyou ?? makeTargetKyou()]
    const gkill_api = {
        get_kyou: vi.fn().mockResolvedValue({ errors: options.errors ?? [], kyou_histories: kyou_histories }),
    }
    return {
        kyou: makeKyou({ data_type: 'mirekyou_create' }),
        mirekyou: makeMiReKyou(options.mirekyou ?? {}),
        gkill_api: gkill_api,
        application_config: { device: 'test-device', user_id: 'admin' },
        highlight_targets: [],
        height: options.height ?? 91,
        width: 400,
        draggable: options.draggable ?? true,
        is_readonly_mi_check: false,
        enable_context_menu: true,
        enable_dialog: true,
    } as unknown as MiReKyouViewProps & { gkill_api: { get_kyou: ReturnType<typeof vi.fn> } }
}

async function flush(): Promise<void> {
    // get_kyou → load_typed_datas → get_kyou_content_text の各awaitを消化する
    for (let i = 0; i < 20; i++) {
        await Promise.resolve()
        await new Promise((resolve) => setTimeout(resolve, 0))
    }
}

describe('useMiReKyouView is_compact', () => {
    // 行として渡ってくるのは 91 (タスクボードの行) / 180 (rykvの一覧)。
    // 行ではない場所は 'unset' / 'auto' を渡す。
    test.each([
        { height: 91 as number | string, expected: true, name: 'タスクボードの行高 91 はcompact' },
        { height: '91px', expected: true, name: '単位付きの文字列でもcompact' },
        { height: 180, expected: false, name: 'rykvの一覧 180 はcompactではない' },
        { height: 'unset', expected: false, name: "'unset' はcompactではない" },
        { height: 'auto', expected: false, name: "'auto' はcompactではない" },
        // パーセントは parseFloat で数値になるので行と誤判定される。
        // ダイアログや詳細ペインでパーセントを渡すと参照先が丸ごと消えるので、
        // 行ではない場所には渡さないこと (kyou-row-height.ts のコメント参照)
        { height: '80%', expected: true, name: "'80%' は行と誤判定される (パーセントを渡してはいけない)" },
        { height: '100%', expected: true, name: "'100%' も行と誤判定される" },
    ])('$name', ({ height, expected }) => {
        const { is_compact } = useMiReKyouView({ props: createProps({ height }), emits: noop_emits })
        expect(is_compact.value).toBe(expected)
    })
})

describe('useMiReKyouView target_summary', () => {
    test('参照先の本文を1行サマリにする', async () => {
        const props = createProps({ target_kyou: makeTargetKyou('明日の会議資料を用意する') })
        const { target_summary } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(props.gkill_api.get_kyou).toHaveBeenCalledWith(
            expect.objectContaining({ id: 'test-target-id' }),
        )
        expect(target_summary.value).toBe('明日の会議資料を用意する')
    })

    test('取得できるまでは「取得中」を入れて高さを確定させる', () => {
        const { target_summary } = useMiReKyouView({ props: createProps(), emits: noop_emits })
        // 空文字にするとレイアウトが後から動くので、必ず何か入っている
        expect(target_summary.value.length).toBeGreaterThan(0)
    })

    test('参照先が見つからないときはフォールバックのラベルにする', async () => {
        const props = createProps({ target_kyou: null })
        const { target_summary } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(target_summary.value.length).toBeGreaterThan(0)
        expect(target_summary.value).not.toBe('参照先のメモ')
    })

    test('参照先がReKyouならもう1階層たどって本文を出す', async () => {
        // リポストをタスク化した場合。attached_kyou は load_typed_datas では埋まらないので
        // get_kyou_content_text が target_id を取得し直して解決する
        const nested = makeTargetKyou('リポストの中身')
        const rekyou_target = {
            ...makeKyou({ data_type: 'rekyou' }),
            typed_rekyou: { attached_kyou: null, target_id: 'nested-target' },
            load_typed_datas: vi.fn().mockResolvedValue([]),
        }
        const props = createProps({ target_kyou: rekyou_target })
        // 1回目はMiReKyouの参照先(ReKyou)、2回目はそのまた参照先(kmemo)
        props.gkill_api.get_kyou.mockImplementation((req: { id: string }) => Promise.resolve({
            errors: [],
            kyou_histories: [req.id === 'nested-target' ? nested : rekyou_target],
        }))

        const { target_summary } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(props.gkill_api.get_kyou).toHaveBeenCalledWith(
            expect.objectContaining({ id: 'nested-target' }),
        )
        expect(target_summary.value).toBe('リポストの中身')
    })

    test('一覧の行では参照先の解決を1階層までにする', async () => {
        // 行ごとに直列リクエストが伸びないようにする（max_lazy_depth: 1）
        const rekyou_target = {
            ...makeKyou({ data_type: 'rekyou' }),
            typed_rekyou: { attached_kyou: null, target_id: 'nested-target' },
            load_typed_datas: vi.fn().mockResolvedValue([]),
        }
        const deeper = {
            ...makeKyou({ data_type: 'rekyou' }),
            typed_rekyou: { attached_kyou: null, target_id: 'deeper-target' },
            load_typed_datas: vi.fn().mockResolvedValue([]),
        }
        const props = createProps({ height: 91, target_kyou: rekyou_target })
        props.gkill_api.get_kyou.mockImplementation((req: { id: string }) => Promise.resolve({
            errors: [],
            kyou_histories: [req.id === 'nested-target' ? deeper : rekyou_target],
        }))

        useMiReKyouView({ props, emits: noop_emits })

        await flush()

        // MiReKyouの参照先 + 1階層だけ。deeper-target までは取得しない
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(2)
        expect(props.gkill_api.get_kyou).not.toHaveBeenCalledWith(
            expect.objectContaining({ id: 'deeper-target' }),
        )
    })

    test('参照先が空の本文しか持たないときもフォールバックする', async () => {
        const props = createProps({ target_kyou: makeTargetKyou('') })
        const { target_summary } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(target_summary.value.length).toBeGreaterThan(0)
    })
})

describe('useMiReKyouView 参照先が見つからないときのエラー', () => {
    test('compact では received_errors をemitしない (行数ぶんスナックバーが出るため)', async () => {
        const emits = vi.fn() as unknown as KyouViewEmits
        useMiReKyouView({ props: createProps({ height: 91, target_kyou: null }), emits })

        await flush()

        expect(emits).not.toHaveBeenCalledWith('received_errors', expect.anything())
    })

    test('compact でなければ従来どおり received_errors をemitする', async () => {
        const emits = vi.fn() as unknown as KyouViewEmits
        useMiReKyouView({ props: createProps({ height: 'unset', target_kyou: null }), emits })

        await flush()

        expect(emits).toHaveBeenCalledWith('received_errors', expect.anything())
    })
})

describe('useMiReKyouView 参照先の再取得', () => {
    test('参照先が同じなら取得し直さない (仮想スクロールの行使い回し)', async () => {
        const props = createProps()
        const { get_target_kyou } = useMiReKyouView({ props, emits: noop_emits })

        await flush()
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)

        await get_target_kyou()
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)
    })

    // 参照先にタグが付いても、MiReKyou側のupdate_timeも参照先のupdate_timeも動かない。
    // ローカルには「古くなった」を判定する材料が無いので、通知を受けて明示的に取得し直すしかない
    test('参照先の requested_reload_kyou を受けたら使い回しガードを越えて取得し直す', async () => {
        const props = createProps()
        const { crudRelayHandlers } = useMiReKyouView({ props, emits: noop_emits })

        await flush()
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)

        crudRelayHandlers.requested_reload_kyou(makeKyou({ id: 'test-target-id' }))
        await flush()

        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(2)
    })

    test('別のKyouの requested_reload_kyou では取得し直さない', async () => {
        const props = createProps()
        const { crudRelayHandlers } = useMiReKyouView({ props, emits: noop_emits })

        await flush()
        crudRelayHandlers.requested_reload_kyou(makeKyou({ id: 'other-kyou-id' }))
        await flush()

        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)
    })

    test('参照先の updated_kyou でも取得し直す', async () => {
        const props = createProps()
        const { crudRelayHandlers } = useMiReKyouView({ props, emits: noop_emits })

        await flush()
        crudRelayHandlers.updated_kyou(makeKyou({ id: 'test-target-id' }))
        await flush()

        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(2)
    })
})

describe('useMiReKyouView 参照先なしの終端状態', () => {
    // 終端状態が無いと、参照先が消えているMiReKyouでKyouViewが読み込み中表示のまま止まる
    test('参照先が空なら is_target_not_found が立つ', async () => {
        const props = createProps({ target_kyou: null })
        const { is_target_not_found } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(is_target_not_found.value).toBe(true)
    })

    test('APIがエラーを返したときも is_target_not_found が立つ', async () => {
        const props = createProps({ errors: [{ error_message: 'ng' }] })
        const { is_target_not_found } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(is_target_not_found.value).toBe(true)
    })

    test('取得できたら is_target_not_found は立たない', async () => {
        const props = createProps()
        const { is_target_not_found } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(is_target_not_found.value).toBe(false)
    })

    test('target_idが空ならリクエストせず即 is_target_not_found が立つ', async () => {
        // loaded_target_idの初期値が'' なので、使い回しガードに引っかかって
        // リクエストが飛ばず、以前はプレースホルダのまま止まっていた
        const props = createProps({ mirekyou: { target_id: '' } })
        const { is_target_not_found, target_summary } = useMiReKyouView({ props, emits: noop_emits })

        await flush()

        expect(props.gkill_api.get_kyou).not.toHaveBeenCalled()
        expect(is_target_not_found.value).toBe(true)
        // compactの行は入れ子のKyouViewを持たないので、サマリも「取得中」のままにしない
        expect(target_summary.value).not.toBe('取得中')
    })
})

describe('useMiReKyouView time_line', () => {
    const start = new Date(2026, 7, 5, 9, 0, 0)
    const end = new Date(2026, 7, 5, 12, 0, 0)
    const limit = new Date(2026, 7, 10, 23, 0, 0)

    // 以前は開始があると期限が行に出なかった。タスクの行と同じく、ある日時を期限から順に全部並べる
    test.each([
        { name: '開始だけ', mirekyou: { estimate_start_time: start }, labels: ['開始'] },
        { name: '終了だけ', mirekyou: { estimate_end_time: end }, labels: ['終了'] },
        { name: '期限だけ', mirekyou: { limit_time: limit }, labels: ['期限'] },
        {
            name: '全部あれば期限・開始・終了の順',
            mirekyou: { estimate_start_time: start, estimate_end_time: end, limit_time: limit },
            labels: ['期限', '開始', '終了'],
        },
    ])('$name', ({ mirekyou, labels }) => {
        const { time_line } = useMiReKyouView({ props: createProps({ mirekyou }), emits: noop_emits })
        expect(time_line.value.split('\u3000').map(part => part.split(' ')[0])).toEqual(labels)
    })

    test('日時が1つも無ければ空', () => {
        const { time_line } = useMiReKyouView({ props: createProps(), emits: noop_emits })
        expect(time_line.value).toBe('')
    })
})

// タスクの同じ動きは mi-kyou-view.test.ts が見る。片方だけ直すと食い違うので、両方で確かめる
describe('useMiReKyouView チェックの切り替え', () => {
    /** 本番の MiReKyou と同じく、コピーしたものもまたコピーできる */
    function make_cloneable_mirekyou(): Record<string, unknown> {
        const mirekyou: Record<string, unknown> = makeMiReKyou({ update_time: new Date('2024-01-01T00:00:00Z') })
        mirekyou.clone = function (this: Record<string, unknown>) { return { ...this } }
        return mirekyou
    }

    function setup(update_mirekyou: ReturnType<typeof vi.fn>, is_readonly_mi_check = false) {
        const props = shallowReactive(createProps())
        const mirekyou = make_cloneable_mirekyou()
        Object.assign(props, { mirekyou, is_readonly_mi_check })
        Object.assign(props.gkill_api, { update_mirekyou })
        const emits = vi.fn()
        return { props, emits, mirekyou, ...useMiReKyouView({ props, emits: emits as unknown as KyouViewEmits }) }
    }

    function new_click(): MouseEvent {
        return new MouseEvent('click', { bubbles: true, cancelable: true })
    }

    test('保存できたら新しい状態のまま', async () => {
        const update_mirekyou = vi.fn().mockResolvedValue({ errors: [], messages: [] })
        const { clicked_mi_check, is_checked_mi, emits } = setup(update_mirekyou)
        await clicked_mi_check(new_click())
        expect(update_mirekyou.mock.calls[0][0].mirekyou.is_checked).toBe(true)
        expect(is_checked_mi.value).toBe(true)
        expect(emits).toHaveBeenCalledWith('requested_reload_kyou', expect.anything())
    })

    test('保存がエラーを返したら元の状態へ戻す', async () => {
        const errors = [{ error_message: 'ng' }]
        const { clicked_mi_check, is_checked_mi, is_requested_submit, emits } = setup(vi.fn().mockResolvedValue({ errors, messages: [] }))
        const clicked = clicked_mi_check(new_click())
        expect(is_checked_mi.value, '押した直後は応答を待たずに切り替わる').toBe(true)
        await clicked
        expect(is_checked_mi.value).toBe(false)
        expect(is_requested_submit.value).toBe(false)
        expect(emits).toHaveBeenCalledWith('received_errors', errors)
    })

    test('保存が例外になったときも元の状態へ戻す', async () => {
        const { clicked_mi_check, is_checked_mi, is_requested_submit } = setup(vi.fn().mockRejectedValue(new Error('network error')))
        await expect(clicked_mi_check(new_click())).rejects.toThrow('network error')
        expect(is_checked_mi.value).toBe(false)
        expect(is_requested_submit.value).toBe(false)
    })

    test('保存済みの値と同じになった（更新がない）ときは戻さない', async () => {
        const update_mirekyou = vi.fn()
        const { clicked_mi_check, is_checked_mi, mirekyou } = setup(update_mirekyou)
        mirekyou.is_checked = true
        await clicked_mi_check(new_click())
        expect(update_mirekyou).not.toHaveBeenCalled()
        expect(is_checked_mi.value).toBe(true)
    })

    test('一覧の取り直しが届く前に続けて押しても、押したとおりに保存し、更新日時は1秒以上ずつ後になる', async () => {
        const update_mirekyou = vi.fn().mockResolvedValue({ errors: [], messages: [] })
        const { clicked_mi_check, is_checked_mi } = setup(update_mirekyou)
        for (const checked of [true, false, true]) {
            await clicked_mi_check(new_click())
            expect(is_checked_mi.value).toBe(checked)
        }
        const saved = update_mirekyou.mock.calls.map(([req]) => req.mirekyou)
        expect(saved.map((mirekyou) => mirekyou.is_checked)).toEqual([true, false, true])
        const seconds = saved.map((mirekyou) => Math.floor(mirekyou.update_time.getTime() / 1000))
        expect(seconds[1]).toBeGreaterThan(seconds[0])
        expect(seconds[2]).toBeGreaterThan(seconds[1])
    })

    test('保存中に前の保存の取り直しが届いても、切り替えた表示を戻さない', async () => {
        let respond: (value: unknown) => void = () => { }
        const { clicked_mi_check, is_checked_mi, props } = setup(vi.fn().mockReturnValue(new Promise((resolve) => { respond = resolve })))
        const clicked = clicked_mi_check(new_click())
        Object.assign(props, { mirekyou: make_cloneable_mirekyou() })
        await nextTick()
        expect(is_checked_mi.value).toBe(true)
        respond({ errors: [], messages: [] })
        await clicked
        expect(is_checked_mi.value).toBe(true)
    })

    test.each([
        { name: '切り替えるとき', is_readonly: false },
        { name: '読み取り専用のとき', is_readonly: true },
    ])('$nameも、記録の親にブラウザの動作を止めさせない', async ({ is_readonly }) => {
        const update_mirekyou = vi.fn().mockResolvedValue({ errors: [], messages: [] })
        const { clicked_mi_check } = setup(update_mirekyou, is_readonly)
        const e = new_click()
        const clicked = clicked_mi_check(e)
        prevent_click_default(e)
        expect(e.defaultPrevented).toBe(false)
        await clicked
        expect(update_mirekyou).toHaveBeenCalledTimes(is_readonly ? 0 : 1)
    })
})

describe('useMiReKyouView その他', () => {
    test('参照先が同じなら取得し直さない (仮想スクロールの行使い回し)', async () => {
        const props = createProps()
        const { get_target_kyou } = useMiReKyouView({ props, emits: noop_emits })

        await flush()
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)

        await get_target_kyou()
        expect(props.gkill_api.get_kyou).toHaveBeenCalledTimes(1)
    })

    test('ドラッグのペイロードは gkill_mi_re_kyou キーで渡す (ボード間ドロップが依存)', () => {
        const props = createProps()
        const { onDragStart } = useMiReKyouView({ props, emits: noop_emits })

        const setData = vi.fn()
        onDragStart({ dataTransfer: { setData } } as unknown as DragEvent)

        expect(setData).toHaveBeenCalledWith('gkill_mi_re_kyou', expect.any(String))
        expect(JSON.parse(setData.mock.calls[0][1]).target_id).toBe('test-target-id')
    })

    test('タッチデバイスでなければ draggable はpropsに従う', () => {
        const { effective_draggable } = useMiReKyouView({ props: createProps({ draggable: false }), emits: noop_emits })
        expect(effective_draggable.value).toBe(false)
    })
})
