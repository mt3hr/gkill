/**
 * render_mermaid_diagrams のテスト。
 * 実物のmermaidはjsdomで動かすには重いのでモックする。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
// mermaid-render → gkill-api の import 連鎖で class extends が undefined にならないよう先に評価する
import { GkillAPI } from '@/classes/api/gkill-api'
import { render_mermaid_diagrams } from '@/classes/mermaid-render'
import { MERMAID_DATA_ATTRIBUTE } from '@/classes/markdown-to-html'

const mermaid_mock = {
    initialize: vi.fn(),
    parse: vi.fn(),
    render: vi.fn(),
}

vi.mock('mermaid', () => ({ default: mermaid_mock }))

const MERMAID_SOURCE = 'graph TD\n  A --> B\n'

// 実物のmermaidの戻り値に合わせたSVG。
// - ルート要素には render() に渡した id が付く
// - 矢印などの部品は、この id から始まる名前で参照されるので、idは保持されている必要がある
function fake_rendered_svg(id: string, inner: string = '<g></g>'): string {
    return `<svg id="${id}" width="100%"><style>#${id} .node rect{fill:#eee}</style>${inner}</svg>`
}

function createContainer(...children: Array<string>): HTMLElement {
    const container = document.createElement('div')
    for (const child of children) {
        const pre = document.createElement('pre')
        pre.setAttribute(MERMAID_DATA_ATTRIBUTE, '')
        pre.textContent = child
        container.appendChild(pre)
    }
    document.body.appendChild(container)
    return container
}

describe('render_mermaid_diagrams', () => {
    beforeEach(() => {
        document.body.innerHTML = ''
        mermaid_mock.initialize.mockReset()
        mermaid_mock.parse.mockReset().mockResolvedValue({ diagramType: 'flowchart' })
        mermaid_mock.render.mockReset().mockImplementation((id: string) => Promise.resolve({ svg: fake_rendered_svg(id) }))
    })

    it('プレースホルダが無いときはmermaidをロードしない', async () => {
        const container = document.createElement('div')
        container.innerHTML = '<p>ただのMarkdown</p>'

        await render_mermaid_diagrams(container)

        expect(mermaid_mock.initialize).not.toHaveBeenCalled()
        expect(mermaid_mock.render).not.toHaveBeenCalled()
    })

    it('プレースホルダをSVGに置き換える', async () => {
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)

        expect(mermaid_mock.render).toHaveBeenCalledTimes(1)
        expect(mermaid_mock.render.mock.calls[0][1]).toBe(MERMAID_SOURCE)
        expect(container.querySelector('.gkill_mermaid svg')).not.toBeNull()
        expect(container.querySelector(`pre[${MERMAID_DATA_ATTRIBUTE}]`)).toBeNull()
    })

    it('描画済みのものは再描画しない', async () => {
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)
        await render_mermaid_diagrams(container)

        expect(mermaid_mock.render).toHaveBeenCalledTimes(1)
    })

    it('構文エラーのときはソースのコードブロックのまま残す', async () => {
        mermaid_mock.parse.mockResolvedValue(false)
        const container = createContainer('graph TD\n  A --> \n')

        await render_mermaid_diagrams(container)

        expect(mermaid_mock.render).not.toHaveBeenCalled()
        const placeholder = container.querySelector(`pre[${MERMAID_DATA_ATTRIBUTE}]`)
        expect(placeholder).not.toBeNull()
        expect(placeholder?.textContent).toContain('graph TD')
    })

    it('描画が例外を投げたときもソースのコードブロックのまま残す', async () => {
        mermaid_mock.render.mockRejectedValue(new Error('render failed'))
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)

        const placeholder = container.querySelector(`pre[${MERMAID_DATA_ATTRIBUTE}]`)
        expect(placeholder).not.toBeNull()
        expect(placeholder?.textContent).toContain('graph TD')
    })

    it('SVGはサニタイズされる', async () => {
        mermaid_mock.render.mockImplementation((id: string) =>
            Promise.resolve({ svg: fake_rendered_svg(id, '<script>alert(1)</script>') }))
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)

        const wrapper = container.querySelector('.gkill_mermaid')
        expect(wrapper).not.toBeNull()
        expect(wrapper?.innerHTML).not.toContain('<script')
    })

    // mermaidはrender()に渡したidを戻り値のSVGルートに付ける。
    it('描画したSVGがidを保ったまま残る', async () => {
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)

        const wrapper = container.querySelector('.gkill_mermaid')
        expect(wrapper?.innerHTML).not.toBe('')
        const svg = container.querySelector('.gkill_mermaid svg')
        expect(svg).not.toBeNull()
        expect(svg?.getAttribute('id')).toBe(mermaid_mock.render.mock.calls[0][0])
    })

    it('SVGの中のHTMLは取り除き、SVGの文字は残す', async () => {
        mermaid_mock.render.mockImplementation((id: string) =>
            Promise.resolve({
                svg: fake_rendered_svg(id, '<text>ラベル</text><foreignObject><div class="html_label">HTML</div></foreignObject>'),
            }))
        const container = createContainer(MERMAID_SOURCE)

        await render_mermaid_diagrams(container)

        const wrapper = container.querySelector('.gkill_mermaid')
        expect(wrapper?.querySelector('svg text')?.textContent).toBe('ラベル')
        expect(wrapper?.querySelector('.html_label')).toBeNull()
    })

    // 指定が抜けてもエラーは出ず、配色・線の形・並び方だけが変わる
    it('テーマごとに、mermaid 12 までと同じ配色と曲線を指定する', async () => {
        const dark = vi.spyOn(GkillAPI.get_gkill_api(), 'get_use_dark_theme')
        for (const [use_dark_theme, theme] of [[true, 'classic-dark'], [false, 'classic']] as const) {
            dark.mockReturnValue(use_dark_theme)
            await render_mermaid_diagrams(createContainer(MERMAID_SOURCE))
            expect(mermaid_mock.initialize).toHaveBeenLastCalledWith({
                startOnLoad: false, securityLevel: 'strict', theme, flowchart: { curve: 'basis' },
            })
        }
        dark.mockRestore()
    })
})
