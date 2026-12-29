/**
 * useIDFKyouView composable tests.
 * ファイル種別の判定と、Markdown/テキストのインライン表示のロードを検証する。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
// use-idf-kyou-viewはreq_res経由でGkillAPIRequestに依存する。
// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させないと class extends が undefined になる。
import '@/classes/api/gkill-api'
import { MAX_TEXT_LENGTH_WITHOUT_CONFIRM, useIDFKyouView } from '@/classes/use-idf-kyou-view'
import { prevent_click_default } from '@/classes/click-default-action'
import type { IDFKyouProps } from '@/pages/views/idf-kyou-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

// コンテキストメニューは Vuetify を引き込む（vitest は node_modules の .css を解決できない）。
// スタブは描画時にしか働かず import は実行されてしまうので、モジュールごと差し替える
vi.mock('@/pages/views/idf-kyou-context-menu.vue', () => ({
    default: { name: 'idf-kyou-context-menu', template: '<div />' },
}))

import IDFKyouView from '@/pages/views/idf-kyou-view.vue'

// 本体の GkillAPI のデフォルトと同じ関数。resolve_media_url は変換なし、埋め込みは無し。
// 「HTML で出力」したファイルだけがこの2つを差し替える
function default_api_stub(): Record<string, unknown> {
    return {
        resolve_media_url: (url: string) => url,
        get_exported_idf_text_bytes: () => null,
    }
}

function createProps(file_name: string, file_url: string, is_list = false): IDFKyouProps {
    const idf_kyou = {
        file_name,
        file_url,
        is_image: false,
        is_video: false,
        is_audio: false,
        is_zip: false,
    }
    return {
        kyou: { id: 'kyou-1', typed_idf_kyou: idf_kyou },
        idf_kyou,
        gkill_api: default_api_stub(),
        height: 180,
        width: 400,
        is_image_request_to_thumb_size: is_list,
        enable_context_menu: true,
        enable_dialog: true,
    } as unknown as IDFKyouProps
}

const noop_emits = (() => { }) as unknown as KyouViewEmits

// fetchが返すバイト列を差し替える
function mockFetchBytes(bytes: Uint8Array): void {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
        ok: true,
        arrayBuffer: async () => bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength),
    }))
}

async function flush(): Promise<void> {
    // fetch → arrayBuffer → 動的import(marked/dompurify) → parse の各awaitを消化する
    for (let i = 0; i < 20; i++) {
        await Promise.resolve()
        await new Promise((resolve) => setTimeout(resolve, 0))
    }
}

describe('useIDFKyouView', () => {
    beforeEach(() => {
        vi.unstubAllGlobals()
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    it('.md をMarkdownと判定し、HTMLに変換して保持する', async () => {
        mockFetchBytes(new TextEncoder().encode('# 見出し\n\n- item\n'))

        const props = createProps('note.md', '/files/rep1/docs/note.md')
        const { is_markdown, is_text, markdown_html, text_content, text_loading } = useIDFKyouView({ props, emits: noop_emits })

        expect(is_markdown.value).toBe(true)
        expect(is_text.value).toBe(false)

        await flush()

        expect(text_loading.value).toBe(false)
        expect(markdown_html.value).toContain('<h1>見出し</h1>')
        expect(markdown_html.value).toContain('<li>item</li>')
        // Markdown表示のときはプレーンテキスト側は空のまま
        expect(text_content.value).toBeNull()
    })

    it('Markdown内の相対パス画像をfile_url基準で解決する', async () => {
        mockFetchBytes(new TextEncoder().encode('![alt](img/a.png)\n'))

        const props = createProps('note.md', '/files/rep1/docs/note.md')
        const { markdown_html } = useIDFKyouView({ props, emits: noop_emits })

        await flush()

        expect(markdown_html.value).toContain('/files/rep1/docs/img/a.png')
    })

    it('.txt は従来どおりプレーンテキストとして保持する', async () => {
        mockFetchBytes(new TextEncoder().encode('# これは見出しではない\n'))

        const props = createProps('note.txt', '/files/rep1/docs/note.txt')
        const { is_markdown, is_text, markdown_html, text_content } = useIDFKyouView({ props, emits: noop_emits })

        expect(is_text.value).toBe(true)
        expect(is_markdown.value).toBe(false)

        await flush()

        expect(text_content.value).toBe('# これは見出しではない\n')
        expect(markdown_html.value).toBe('')
    })

    it('Shift_JISのMarkdownを文字化けさせずにデコードする', async () => {
        // "# 日本語" を Shift_JIS でエンコードしたバイト列
        const shift_jis = new Uint8Array([
            0x23, 0x20, 0x93, 0xfa, 0x96, 0x7b, 0x8c, 0xea, 0x0a,
        ])
        mockFetchBytes(shift_jis)

        const props = createProps('note.md', '/files/rep1/docs/note.md')
        const { markdown_html } = useIDFKyouView({ props, emits: noop_emits })

        await flush()

        expect(markdown_html.value).toContain('<h1>日本語</h1>')
    })

    it('画像ファイルはインライン表示の対象外', () => {
        const props = createProps('photo.md', '/files/rep1/photo.md')
        // 拡張子はmdでもis_imageが立っていればMarkdown表示しない
        const idf = props.kyou.typed_idf_kyou
        if (idf) {
            idf.is_image = true
        }

        const { is_markdown } = useIDFKyouView({ props, emits: noop_emits })
        expect(is_markdown.value).toBe(false)
    })
})

describe('useIDFKyouView 動画の preload', () => {
    function createVideoProps(is_list: boolean): IDFKyouProps {
        const props = createProps('movie.mp4', '/files/rep1/movie.mp4', is_list)
        const idf = props.kyou.typed_idf_kyou
        if (idf) {
            idf.is_video = true
        }
        return props
    }

    // none のままだと再生するまで duration が NaN で、コントロールに全体の長さが出ない
    it('詳細ペイン・ダイアログでは metadata にして再生前から長さを出す', () => {
        const { video_preload } = useIDFKyouView({ props: createVideoProps(false), emits: noop_emits })
        expect(video_preload.value).toBe('metadata')
    })

    // 一覧の行は 200px 幅で時間表示がそもそも隠れるうえ、行の数だけリクエストと互換変換が走る
    it('一覧では none のまま読みに行かない', () => {
        const { video_preload } = useIDFKyouView({ props: createVideoProps(true), emits: noop_emits })
        expect(video_preload.value).toBe('none')
    })

    // テンプレートに preload を直書きし直すと上の値は使われなくなるので、描画された属性で見る
    it.each([
        [false, 'metadata'],
        [true, 'none'],
    ])('描画した video の preload 属性に反映される（一覧=%s → %s）', (is_list, expected) => {
        const wrapper = mount(IDFKyouView, {
            props: createVideoProps(is_list),
            global: { stubs: { 'v-card': { template: '<div><slot /></div>' } } },
        })
        const video = wrapper.find('video')
        expect(video.exists(), 'video が描画されていない').toBe(true)
        expect(video.attributes('preload')).toBe(expected)
        wrapper.unmount()
    })
})

describe('useIDFKyouView Markdown相対リンク → KyouDialog', () => {
    beforeEach(() => {
        vi.unstubAllGlobals()
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    // data-gkill-md-link 付きのanchor (markdown_to_safe_htmlが付与するものと同形)
    function createMdLinkAnchor(relative_path: string, href: string): HTMLAnchorElement {
        const anchor = document.createElement('a')
        anchor.setAttribute('href', href)
        anchor.setAttribute('data-gkill-md-link', relative_path)
        document.body.appendChild(anchor)
        return anchor
    }

    function createMouseEvent(target: Element, modifiers: Partial<MouseEvent> = {}): MouseEvent {
        return {
            target,
            preventDefault: vi.fn(),
            stopPropagation: vi.fn(),
            ctrlKey: false,
            metaKey: false,
            shiftKey: false,
            ...modifiers,
        } as unknown as MouseEvent
    }

    // デフォルトは一覧の行（マウスでは開かず、Enter で開く）。詳細画面のテストは is_image_request_to_thumb_size を false にする
    function createPropsWithAPI(api: unknown, enable_dialog = true, enable_md_link_dialog?: boolean): IDFKyouProps {
        const props = createProps('note.md', '/files/rep1/note.md')
        ;(props as unknown as { is_image_request_to_thumb_size: boolean }).is_image_request_to_thumb_size = true
        // デフォルトの関数を残したまま、テストが見たい API だけを差し替える
        ;(props as unknown as { gkill_api: unknown }).gkill_api = { ...default_api_stub(), ...(api as object) }
        ;(props as unknown as { enable_dialog: boolean }).enable_dialog = enable_dialog
        ;(props as unknown as { enable_md_link_dialog?: boolean }).enable_md_link_dialog = enable_md_link_dialog
        return props
    }

    /** リンクを Enter キーで押し、開き終わるまで待つ */
    async function pressEnterOn(anchor: HTMLAnchorElement, on_click: (e: MouseEvent) => void): Promise<MouseEvent> {
        const e = createMouseEvent(anchor, { detail: 0 })
        on_click(e)
        await new Promise((resolve) => setTimeout(resolve, 0))
        return e
    }

    it('一覧の行では、1回のクリックで開かない（ブラウザの遷移も止める）', () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({}, false)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        const e = createMouseEvent(anchor, { detail: 1 })
        onMarkdownContentClick(e)
        expect(e.preventDefault).toHaveBeenCalled()
        expect(open_mock).not.toHaveBeenCalled()
    })

    it('Enter キーで押したときは、一覧の行でも開く', () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({}, false)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        onMarkdownContentClick(createMouseEvent(anchor, { detail: 0 }))
        expect(open_mock).toHaveBeenCalledTimes(1)
    })

    it('詳細画面では1回のクリックで開く。ダブルクリックしても2つ開かない', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({}, false)
        ;(props as unknown as { is_image_request_to_thumb_size: boolean }).is_image_request_to_thumb_size = false
        const { onMarkdownContentClick, onMarkdownContentDblclick } = useIDFKyouView({ props, emits: noop_emits })

        // ブラウザが1回のダブルクリックで出すイベントの並び
        onMarkdownContentClick(createMouseEvent(anchor, { detail: 1 }))
        onMarkdownContentClick(createMouseEvent(anchor, { detail: 2 }))
        const dblclick = createMouseEvent(anchor, { detail: 2 })
        onMarkdownContentDblclick(dblclick)

        expect(open_mock).toHaveBeenCalledTimes(1)
        // いま見ている記録のダイアログも開かせない
        expect(dblclick.stopPropagation).toHaveBeenCalled()
    })

    it('修飾キー付きシングルクリックはブラウザデフォルトの動作に任せる', () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const props = createPropsWithAPI({})
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        const e = createMouseEvent(anchor, { ctrlKey: true })
        onMarkdownContentClick(e)
        // 記録の親（kyou-view.vue）まで伝わっても止められない
        prevent_click_default(e)
        expect(e.preventDefault).not.toHaveBeenCalled()
    })

    // 以前は記録の親が必ず止めていて、外部リンクは押しても何も起きなかった
    it.each([
        { name: '詳細画面の1回のクリック', is_list: false, href: 'https://example.com/', modifiers: { detail: 1 }, opens: true },
        { name: '詳細画面のダブルクリックの2回目', is_list: false, href: 'https://example.com/', modifiers: { detail: 2 }, opens: false },
        { name: '一覧の行の1回のクリック', is_list: true, href: 'https://example.com/', modifiers: { detail: 1 }, opens: false },
        { name: '一覧の行の Ctrl＋クリック', is_list: true, href: 'https://example.com/', modifiers: { detail: 1, ctrlKey: true }, opens: true },
        { name: '一覧の行の Enter キー', is_list: true, href: 'https://example.com/', modifiers: { detail: 0 }, opens: true },
        { name: 'ページ内リンク', is_list: false, href: '#section', modifiers: { detail: 1 }, opens: false },
        { name: 'data: のリンク', is_list: false, href: 'data:text/plain,a', modifiers: { detail: 1 }, opens: false },
        { name: '中身が入っていない出力 HTML のリンク', is_list: false, href: 'about:blank', modifiers: { detail: 1 }, opens: false },
    ])('MDリンク以外のリンクをブラウザが開くか: $name → $opens', ({ is_list, href, modifiers, opens }) => {
        const anchor = document.createElement('a')
        anchor.setAttribute('href', href)
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({})
        ;(props as unknown as { is_image_request_to_thumb_size: boolean }).is_image_request_to_thumb_size = is_list
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        const e = createMouseEvent(anchor, modifiers)
        onMarkdownContentClick(e)
        prevent_click_default(e)
        expect(e.preventDefault).toHaveBeenCalledTimes(opens ? 0 : 1)
        // ブラウザに任せるので、自分では開かない（両方やると2つ開く）
        expect(open_mock).not.toHaveBeenCalled()
    })

    // 行ではリンク先ではなく行の記録を開くので、親のダブルクリックを止めない（ADR-0432）
    it.each([
        { name: '詳細画面の外部リンク', is_list: false, is_md_link: false, stopped: 1 },
        { name: '詳細画面の MDリンク', is_list: false, is_md_link: true, stopped: 1 },
        { name: '一覧の行の外部リンク', is_list: true, is_md_link: false, stopped: 0 },
        { name: '一覧の行の MDリンク', is_list: true, is_md_link: true, stopped: 0 },
    ])('リンクのダブルクリックで、記録のダイアログを開かせないのは詳細画面だけ: $name', ({ is_list, is_md_link, stopped }) => {
        const anchor = is_md_link ? createMdLinkAnchor('index.md', '/files/rep1/index.md') : document.createElement('a')
        if (!is_md_link) anchor.setAttribute('href', 'https://example.com/')
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({}, false)
        ;(props as unknown as { is_image_request_to_thumb_size: boolean }).is_image_request_to_thumb_size = is_list
        const { onMarkdownContentDblclick } = useIDFKyouView({ props, emits: noop_emits })
        const e = createMouseEvent(anchor, { detail: 2 })
        onMarkdownContentDblclick(e)
        expect(e.stopPropagation).toHaveBeenCalledTimes(stopped)
        expect(open_mock).not.toHaveBeenCalled()
    })

    // HTML で出力したファイルに埋め込んだもの（data:）は、ブラウザが <a download> で保存する
    it.each([
        { name: 'gkill のファイル', url: '/files/rep1/a.pdf', opened: 1, prevented: 1 },
        { name: '埋め込んだファイル', url: 'data:application/pdf;base64,AAAA', opened: 0, prevented: 0 },
    ])('ファイル名のリンク: $name', ({ url, opened, prevented }) => {
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI({ resolve_media_url: () => url })
        const { open_link } = useIDFKyouView({ props, emits: noop_emits })
        const e = createMouseEvent(document.createElement('a'))
        open_link(e)
        prevent_click_default(e)
        expect(open_mock).toHaveBeenCalledTimes(opened)
        expect(e.preventDefault).toHaveBeenCalledTimes(prevented)
    })

    it('マークされていない要素のクリックは何もしない', () => {
        const plain = document.createElement('span')
        document.body.appendChild(plain)
        const props = createPropsWithAPI({})
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        const e = createMouseEvent(plain)
        onMarkdownContentClick(e)
        expect(e.preventDefault).not.toHaveBeenCalled()
    })

    it('対象Kyouを解決し requested_open_rykv_dialog をemitする', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const target_kyou = { id: 'kyou-target' }
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockResolvedValue({ errors: [], kyou_id: 'kyou-target' }),
            get_kyou: vi.fn().mockResolvedValue({ errors: [], kyou_histories: [target_kyou] }),
        }
        const emits = vi.fn() as unknown as KyouViewEmits
        const props = createPropsWithAPI(api)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits })

        const e = await pressEnterOn(anchor, onMarkdownContentClick)

        expect(e.preventDefault).toHaveBeenCalled()
        expect(api.get_idf_kyou_by_relative_path).toHaveBeenCalledWith(
            expect.objectContaining({ target_id: 'kyou-1', relative_path: 'index.md' }),
        )
        expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'kyou', target_kyou)
    })

    it('相対パスのフラグメントを除いてサーバへ渡す', async () => {
        const anchor = createMdLinkAnchor('index.md#section', '/files/rep1/index.md#section')
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockResolvedValue({ errors: [], kyou_id: '' }),
        }
        vi.stubGlobal('open', vi.fn())
        const props = createPropsWithAPI(api)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(api.get_idf_kyou_by_relative_path).toHaveBeenCalledWith(
            expect.objectContaining({ relative_path: 'index.md' }),
        )
    })

    it('対象がKyouとして見つからない場合は従来どおり新規タブで開く', async () => {
        const anchor = createMdLinkAnchor('missing.md', '/files/rep1/missing.md')
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockResolvedValue({ errors: [], kyou_id: '' }),
        }
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const emits = vi.fn() as unknown as KyouViewEmits
        const props = createPropsWithAPI(api)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(open_mock).toHaveBeenCalledWith('/files/rep1/missing.md', '_blank')
        expect(emits).not.toHaveBeenCalled()
    })

    it('API失敗時も従来どおり新規タブで開く', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockRejectedValue(new Error('network error')),
        }
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI(api)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(open_mock).toHaveBeenCalledWith('/files/rep1/index.md', '_blank')
    })

    it('enable_dialog=false のときはAPIを呼ばず新規タブで開く', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const api = {
            get_idf_kyou_by_relative_path: vi.fn(),
        }
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const props = createPropsWithAPI(api, false)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits: noop_emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(api.get_idf_kyou_by_relative_path).not.toHaveBeenCalled()
        expect(open_mock).toHaveBeenCalledWith('/files/rep1/index.md', '_blank')
    })

    it('enable_md_link_dialog=false でも enable_dialog=true ならダイアログを開く (未指定Boolean propはVueがfalseに解決するため)', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const target_kyou = { id: 'kyou-target' }
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockResolvedValue({ errors: [], kyou_id: 'kyou-target' }),
            get_kyou: vi.fn().mockResolvedValue({ errors: [], kyou_histories: [target_kyou] }),
        }
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const emits = vi.fn() as unknown as KyouViewEmits
        const props = createPropsWithAPI(api, true, false)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'kyou', target_kyou)
        expect(open_mock).not.toHaveBeenCalled()
    })

    it('enable_dialog=false でも enable_md_link_dialog=true ならダイアログを開く (Ryuuの構成)', async () => {
        const anchor = createMdLinkAnchor('index.md', '/files/rep1/index.md')
        const target_kyou = { id: 'kyou-target' }
        const api = {
            get_idf_kyou_by_relative_path: vi.fn().mockResolvedValue({ errors: [], kyou_id: 'kyou-target' }),
            get_kyou: vi.fn().mockResolvedValue({ errors: [], kyou_histories: [target_kyou] }),
        }
        const open_mock = vi.fn()
        vi.stubGlobal('open', open_mock)
        const emits = vi.fn() as unknown as KyouViewEmits
        const props = createPropsWithAPI(api, false, true)
        const { onMarkdownContentClick } = useIDFKyouView({ props, emits })

        await pressEnterOn(anchor, onMarkdownContentClick)

        expect(emits).toHaveBeenCalledWith('requested_open_rykv_dialog', 'kyou', target_kyou)
        expect(open_mock).not.toHaveBeenCalled()
    })

    it('マークされていない要素のダブルクリックは何もしない (親のdblclickに任せる)', () => {
        const plain = document.createElement('span')
        document.body.appendChild(plain)
        const api = {
            get_idf_kyou_by_relative_path: vi.fn(),
        }
        const props = createPropsWithAPI(api)
        const { onMarkdownContentDblclick } = useIDFKyouView({ props, emits: noop_emits })

        const e = createMouseEvent(plain)
        onMarkdownContentDblclick(e)

        expect(e.preventDefault).not.toHaveBeenCalled()
        expect(e.stopPropagation).not.toHaveBeenCalled()
        expect(api.get_idf_kyou_by_relative_path).not.toHaveBeenCalled()
    })
})

// 「HTML で出力」したファイルは通信をしない。本文は HTML へ埋め込まれたものを使う。
//
// ここが動かないと**テキスト記録だけが空で出る**。load_text_content は
// watch(..., { immediate: true }) で自動的に走り、res.ok を見ているので
// 例外も警告も出ない（「画像は出るのにテキストの中身だけ空」という形になる）。
describe('useIDFKyouView の本文の埋め込み', () => {
    beforeEach(() => {
        vi.unstubAllGlobals()
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    it('埋め込みがあれば fetch を呼ばずにそれを使う', async () => {
        const fetch_spy = vi.fn()
        vi.stubGlobal('fetch', fetch_spy)

        const props = createProps('note.txt', '/files/rep1/note.txt')
        ;(props as unknown as { gkill_api: Record<string, unknown> }).gkill_api = {
            ...default_api_stub(),
            get_exported_idf_text_bytes: () => new TextEncoder().encode('埋め込んだ本文'),
        }
        const { text_content } = useIDFKyouView({ props, emits: noop_emits })
        await flush()

        expect(fetch_spy, '埋め込みがあるのに通信している').not.toHaveBeenCalled()
        expect(text_content.value).toBe('埋め込んだ本文')
    })

    it('埋め込みが無ければ従来どおり fetch する（本体の挙動は変わらない）', async () => {
        mockFetchBytes(new TextEncoder().encode('サーバから取った本文'))

        const props = createProps('note.txt', '/files/rep1/note.txt')
        const { text_content } = useIDFKyouView({ props, emits: noop_emits })
        await flush()

        expect(globalThis.fetch).toHaveBeenCalled()
        expect(text_content.value).toBe('サーバから取った本文')
    })

    it('メディアの URL は resolve_media_url を通る', () => {
        const seen: Array<string> = []
        const props = createProps('photo.jpg', '/files/rep1/photo.jpg', true)
        ;(props as unknown as { gkill_api: Record<string, unknown> }).gkill_api = {
            ...default_api_stub(),
            resolve_media_url: (url: string) => { seen.push(url); return 'data:image/png;base64,AAAA' },
        }
        const { build_media_url } = useIDFKyouView({ props, emits: noop_emits })

        expect(build_media_url('/files/rep1/photo.jpg', false)).toBe('data:image/png;base64,AAAA')
        expect(seen, 'サムネの問い合わせ形のまま渡っていない').toEqual(['/files/rep1/photo.jpg?thumb=400x400'])
    })
})

// 「途中で切れて全文が読めない」が再発しないように、本文の末尾が出ているかで見る
describe('useIDFKyouView の全文表示', () => {
    beforeEach(() => {
        vi.unstubAllGlobals()
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    const long_text = 'あいうえお\n'.repeat(5000) + '最後の行'

    it('詳細では長いテキストを末尾まで出す', async () => {
        mockFetchBytes(new TextEncoder().encode(long_text))
        const { text_content, is_text_truncated } = useIDFKyouView({ props: createProps('note.txt', '/files/rep1/note.txt'), emits: noop_emits })
        await flush()
        expect(text_content.value).toBe(long_text)
        expect(is_text_truncated.value).toBe(false)
    })

    it('詳細では長い Markdown を末尾まで出す', async () => {
        mockFetchBytes(new TextEncoder().encode(long_text))
        const { markdown_html, is_text_truncated } = useIDFKyouView({ props: createProps('note.md', '/files/rep1/note.md'), emits: noop_emits })
        await flush()
        expect(markdown_html.value).toContain('最後の行')
        expect(is_text_truncated.value).toBe(false)
    })

    it.each(['note.txt', 'note.md'])('一覧の行では先頭だけにし、「全文を表示」は出さない（%s）', async (file_name) => {
        mockFetchBytes(new TextEncoder().encode(long_text))
        const { text_content, markdown_html, is_text_truncated } = useIDFKyouView({ props: createProps(file_name, `/files/rep1/${file_name}`, true), emits: noop_emits })
        await flush()
        const shown = text_content.value ?? markdown_html.value
        expect(shown).toContain('あいうえお')
        expect(shown).not.toContain('最後の行')
        expect(is_text_truncated.value).toBe(false)
    })

    it('巨大なファイルは先頭だけを出し、「全文を表示」を押すと全部出す', async () => {
        const huge_text = 'a'.repeat(MAX_TEXT_LENGTH_WITHOUT_CONFIRM) + '最後の行'
        mockFetchBytes(new TextEncoder().encode(huge_text))
        const wrapper = mount(IDFKyouView, {
            props: createProps('huge.txt', '/files/rep1/huge.txt'),
            global: { stubs: {
                'v-card': { template: '<div><slot /></div>' },
                'v-btn': { template: '<button><slot /></button>' },
                'v-progress-linear': true,
            } },
        })
        await flush()
        expect(wrapper.find('pre').text()).not.toContain('最後の行')

        await wrapper.find('.idf_show_full_text button').trigger('click')
        await flush()
        expect(wrapper.find('pre').text()).toContain('最後の行')
        expect(wrapper.find('.idf_show_full_text').exists(), '全文を出した後もボタンが残っている').toBe(false)
        wrapper.unmount()
    })
})
