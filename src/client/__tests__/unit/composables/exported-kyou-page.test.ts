/**
 * useExportedKyouPage の埋め込み読み取り。
 *
 * 「HTML で出力」したファイルは通信をしないので、データは HTML 自身へ埋め込まれた
 * <script type="application/json"> から読む。読めなければ「記録が含まれていません」を
 * 出して終わる（サーバへ取りに行くフォールバックを足してはいけない）。
 *
 * 外枠だけの template.html を直接開いた場合もここに来る（差し込み前は中身が {}）。
 */
import { describe, it, expect, afterEach, vi } from 'vitest'
import '@/classes/api/gkill-api'
import { useExportedKyouPage } from '@/classes/use-exported-kyou-page'
import { MI_ALL_BOARD_KEY } from '@/classes/mi-board-names'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Ref } from 'vue'

// テーマの切り替えはコンポーネントの外では呼べない（inject）。値だけ受け取るダミーにする
vi.mock('vuetify', () => ({
    useTheme: () => ({ global: { name: { value: 'gkill_theme' } } }),
}))

function put_json_element(element_id: string, text: string): void {
    const element = document.createElement('script')
    element.type = 'application/json'
    element.id = element_id
    element.textContent = text
    document.body.appendChild(element)
}

/**
 * `is_ready` が立つまで待つ。
 *
 * 埋め込みデータを読み込んだあとサイドバーのチェックツリーを組み終えてから立つので、
 * 読み取りだけなら同期でも、`is_ready` は数マイクロタスク後になる
 */
async function wait_ready(is_ready: Ref<boolean>): Promise<void> {
    for (let i = 0; i < 50 && !is_ready.value; i++) {
        await Promise.resolve()
    }
}

afterEach(() => {
    document.body.innerHTML = ''
})

describe('useExportedKyouPage の埋め込み読み取り', () => {
    it('差し込みが無ければ is_ready は false', () => {
        const { is_ready, share_title } = useExportedKyouPage()
        expect(is_ready.value).toBe(false)
        expect(share_title.value).toBe('')
    })

    it('外枠だけの {} でも is_ready は false（template.html を直接開いた場合）', () => {
        put_json_element('gkill-export-data', '{}')
        const { is_ready } = useExportedKyouPage()
        expect(is_ready.value, 'schema_version が無い差し込みを受け入れている').toBe(false)
    })

    it('正しくない JSON でも例外を投げず is_ready は false', () => {
        put_json_element('gkill-export-data', '{ こわれている')
        const { is_ready } = useExportedKyouPage()
        expect(is_ready.value).toBe(false)
    })

    it('schema_version のある差し込みを読み、タイトルを取り出す', async () => {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: '出力したタイトル',
            locale_name: 'ja',
        }))
        const { is_ready, share_title } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(is_ready.value).toBe(true)
        expect(share_title.value).toBe('出力したタイトル')
    })

    it('タイトルが欠けていても読める（空文字になる）', async () => {
        put_json_element('gkill-export-data', JSON.stringify({ schema_version: 1 }))
        const { is_ready, share_title } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(is_ready.value).toBe(true)
        expect(share_title.value).toBe('')
    })

    // ja 以外で出力したときは、サーバがメッセージも別の script タグへ書き込む。
    // 差し込みが無い（ja で出力した）ときに例外にならないこと
    it('ロケールの差し込みが無くても例外にならない', () => {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: 't',
            locale_name: 'en',
        }))
        expect(() => useExportedKyouPage()).not.toThrow()
    })

    it('ロケールの差し込みが正しくない JSON でも例外にならない', () => {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: 't',
            locale_name: 'en',
        }))
        put_json_element('gkill-export-i18n', '{ こわれている')
        expect(() => useExportedKyouPage()).not.toThrow()
    })
})

// サイドバーのチェックツリーは application_config のツリーから描かれる。
// 利用者の設定したツリーをそのまま埋め込むと、**出力に含めなかったタグ名・rep 名まで共有先に見える**。
// ここでは埋め込んだデータから組み直すので、ツリーに出るのは埋め込んだものだけになる。
describe('サイドバーのチェックツリーは埋め込んだデータから組む', () => {
    function put_payload(): void {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: 'サンプル',
            locale_name: 'ja',
            with_sidebar: true,
            kyous: [
                { id: 'a', rep_name: 'RepA', data_type: 'kmemo', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            attached_tags: [
                { id: 't1', target_id: 'a', tag: 'タグA', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            columns: [{
                query: { query_id: 'q1', tags: ['タグA', 'no tags'], reps: ['RepA'] },
                kyou_refs: [{ id: 'a', data_type: 'kmemo' }],
            }],
        }))
    }

    function tag_names(config: { tag_struct: { children: Array<{ tag_name: string }> | null } }): Array<string> {
        return (config.tag_struct.children ?? []).map(child => child.tag_name)
    }

    it('ツリーを組み終わるまで is_ready は true にならない', async () => {
        put_payload()
        const { is_ready, application_config } = useExportedKyouPage()
        // true になった瞬間にはツリーがもう組まれていること。
        // 先に画面を描くと、サイドバーの各節が「チェック0個」を生成して emit し、
        // tags = [] / reps = []（非 null の空配列 = 0件指定）で**列が全部空になる**
        expect(is_ready.value, 'ツリーを組む前に画面を描こうとしている').toBe(false)
        await wait_ready(is_ready)
        expect(tag_names(application_config.value).length, 'true になったのにツリーが空').not.toBe(0)
    })

    it('埋め込んだタグと「タグ無し」がツリーに出る', async () => {
        put_payload()
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        const names = tag_names(application_config.value)
        expect(names).toContain('タグA')
        expect(names, '「タグ無し」が無いと、タグの付いていない記録が一覧から消える').toContain('no tags')
        expect(names, '埋め込んでいないタグがツリーに出ている').not.toContain('タグB')
    })

    it('ツリーのルートはフォルダにする（末端の項目のままだと子が描かれない）', async () => {
        put_payload()
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        for (const root of [
            application_config.value.tag_struct,
            application_config.value.rep_struct,
            application_config.value.device_struct,
            application_config.value.rep_type_struct,
        ]) {
            expect(root.is_dir, 'ルートが末端の項目のまま').toBe(true)
        }
    })

    // ツリーは利用者が設定画面で並べて初めて作られる。一度も触っていない利用者の設定には
    // 入っておらず、サーバは null を返す。埋め込みの JSON にも null で入り、
    // `hydrate` は source の全キーをコピーするので `new ApplicationConfig()` のデフォルト値も上書きされる。
    // 直前まで実機では再現しなかった（設定を触っている利用者ではツリーがあるため）
    it('ツリーが null で埋め込まれていても組み直す（設定を一度も触っていない利用者）', async () => {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: 'サンプル',
            locale_name: 'ja',
            with_sidebar: true,
            application_config: {
                tag_struct: null,
                rep_struct: null,
                device_struct: null,
                rep_type_struct: null,
            },
            kyous: [
                { id: 'a', rep_name: 'RepA', data_type: 'kmemo', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            attached_tags: [
                { id: 't1', target_id: 'a', tag: 'タグA', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            columns: [{
                query: { query_id: 'q1', tags: ['タグA', 'no tags'], reps: ['RepA'] },
                kyou_refs: [{ id: 'a', data_type: 'kmemo' }],
            }],
        }))
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(is_ready.value, 'ツリーを組む途中で例外になっている').toBe(true)
        expect(tag_names(application_config.value)).toContain('タグA')
        expect((application_config.value.rep_struct.children ?? []).map(child => child.rep_name)).toEqual(['RepA'])
    })

    // 埋め込んだ記録には、チェックしていないタグも付いている（タグAで引っかかった記録が
    // タグBも持っている、など）。そのまま選択肢に出すと、**出力に含めていないタグ名が
    // 渡した相手に見える**
    it('チェックされていなかったタグ・記録保管場所は選択肢に出さない', async () => {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            title: 'サンプル',
            locale_name: 'ja',
            with_sidebar: true,
            kyous: [
                { id: 'a', rep_name: 'RepA', data_type: 'kmemo', related_time: '2026-07-01T09:00:00.000+09:00' },
                { id: 'b', rep_name: 'RepB', data_type: 'kmemo', related_time: '2026-07-01T10:00:00.000+09:00' },
            ],
            attached_tags: [
                { id: 't1', target_id: 'a', tag: 'タグA', related_time: '2026-07-01T09:00:00.000+09:00' },
                { id: 't2', target_id: 'a', tag: 'タグB', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            // チェックされていたのは タグA と RepA だけ
            columns: [{ query: { query_id: 'q1', tags: ['タグA'], reps: ['RepA'] }, kyou_refs: [{ id: 'a', data_type: 'kmemo' }, { id: 'b', data_type: 'kmemo' }] }],
        }))
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)

        const names = tag_names(application_config.value)
        expect(names).toContain('タグA')
        expect(names, 'チェックされていないタグが選択肢に出ている').not.toContain('タグB')
        expect(names, '「タグ無し」も外されていたのに出ている').not.toContain('no tags')

        const rep_names = (application_config.value.rep_struct.children ?? []).map(child => child.rep_name)
        expect(rep_names, 'チェックされていない記録保管場所が選択肢に出ている').toEqual(['RepA'])
    })

    it('ルートの id はツリーごとに別（空のままだと4本が同じ id になる）', async () => {
        put_payload()
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        const ids = [
            application_config.value.tag_struct,
            application_config.value.rep_struct,
            application_config.value.device_struct,
            application_config.value.rep_type_struct,
        ].map(root => root.id)
        expect(new Set(ids).size, 'ルートの id が重なっている').toBe(ids.length)
    })

    it('記録保管場所のツリーは、埋め込んだ記録に現れる rep だけになる', async () => {
        put_payload()
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        const rep_names = (application_config.value.rep_struct.children ?? []).map(child => child.rep_name)
        expect(rep_names).toEqual(['RepA'])
    })
})

// 埋め込みデータのフラグで、組むツリーが変わる。mi のサイドバーはタグとボードだけを持ち、
// ボードツリーを組み忘れると空のまま描かれてボードを1つも選べなくなる。
// マウント先を選ぶのはページのこのフラグだけ（ADR-0420）
describe('画面のフラグで組むツリーを選ぶ', () => {
    function put_mi_payload(screen?: string, values: object = {}): void {
        put_json_element('gkill-export-data', JSON.stringify({
            schema_version: 1,
            screen: screen,
            ...values,
            title: 'タスク',
            locale_name: 'ja',
            with_sidebar: true,
            kyous: [
                { id: 'a', rep_name: 'RepA', data_type: 'mi', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            mis: [
                {
                    id: 'a', rep_name: 'RepA', data_type: 'mi', title: 'やること',
                    board_name: 'BoardA', is_checked: false,
                    related_time: '2026-07-01T09:00:00.000+09:00',
                },
            ],
            attached_tags: [
                { id: 't1', target_id: 'a', tag: 'タグA', related_time: '2026-07-01T09:00:00.000+09:00' },
            ],
            columns: [{
                query: { query_id: 'q1', tags: ['タグA', 'no tags'], reps: ['RepA'], mi_board_name: 'BoardA' },
                kyou_refs: [{ id: 'a', data_type: 'mi' }],
            }],
        }))
    }

    function board_names(config: { mi_board_struct: { children: Array<{ board_name: string }> | null } }): Array<string> {
        return (config.mi_board_struct.children ?? []).map(child => child.board_name)
    }

    it('フラグが mi ならボードツリーを組む（「すべて」を表す特別な値も含めて）', async () => {
        put_mi_payload('mi')
        const { is_ready, exported_screen, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(exported_screen.value).toBe('mi')
        const names = board_names(application_config.value)
        expect(names, '埋め込んだボードがツリーに出ていない').toContain('BoardA')
        // 「すべて」はロケールに依存しない特別な値。無いと mi_board_name が null の列を選べない
        expect(names, '「すべて」を表す特別な値がツリーに無い').toContain(MI_ALL_BOARD_KEY)
    })

    it('フラグが mi でもタグのツリーは組む（mi のサイドバーはタグを持つ）', async () => {
        put_mi_payload('mi')
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        const names = (application_config.value.tag_struct.children ?? []).map(child => child.tag_name)
        expect(names, '埋め込んだタグがツリーに出ていない').toContain('タグA')
    })

    // mi のサイドバーに記録保管場所の節は無いが、条件を変えたときの reps はこのツリーから作られる。
    // タスクの保管場所がツリーに無いと、どの条件を変えても0件になる
    it.each([
        ['ツリーが無い（設定を一度も触っていない利用者）', null],
        ['ツリーにタスクの保管場所が無い', {
            id: 'r', key: '__root__', name: '__root__', is_dir: true, children: [
                { id: 'x', key: 'RepX', name: 'RepX', rep_name: 'RepX', is_dir: false, check_when_inited: true, children: null },
            ],
        }],
    ])('フラグが mi でも、条件の記録保管場所にタスクの保管場所が入る: %s', async (_name, rep_struct) => {
        put_mi_payload('mi', { application_config: { rep_struct } })
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(is_ready.value, 'ツリーを組む途中で例外になっている').toBe(true)
        expect(FindKyouQuery.generate_default_query_for_mi(application_config.value).reps).toContain('RepA')
    })

    it.each(['mi', 'rykv'])('タグを含めずに出力したときは、タグのツリーに何も足さない: %s', async (screen) => {
        put_mi_payload(screen, { with_tags: false })
        const { is_ready, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(is_ready.value).toBe(true)
        expect(application_config.value.is_export_without_tags).toBe(true)
        expect(application_config.value.tag_struct.children).toEqual([])
    })

    // フラグを足す前の出力を開いたときの経路。rykv として読み、
    // mi の分岐（ボードツリー）を通らないことを見る
    it('フラグが無ければ rykv として読み、ボードツリーを組まない', async () => {
        put_mi_payload(undefined)
        const { is_ready, exported_screen, application_config } = useExportedKyouPage()
        await wait_ready(is_ready)
        expect(exported_screen.value, 'フラグが無い出力が rykv にならない').toBe('rykv')
        expect(board_names(application_config.value),
            'rykv として読んだのにボードツリーを組んでいる').toEqual([])
    })
})
