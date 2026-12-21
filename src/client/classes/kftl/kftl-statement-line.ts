'use strict'

import { GkillAPI } from '../api/gkill-api'
import { KFTLStatementLineContext } from './kftl-statement-line-context'
import type { TextAreaInfo } from './text-area-info'

export type KFTLStatementLineConstructor = { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine }

/**
 * ブロックの中に書いたメタ情報行（タグ・テキスト）から、ブロックへ復帰するための「次の行」の決め方。
 *
 * ブロック用でないメタ情報行は次の行を kmemo か none にするので、ブロックの途中に書くとそこでブロックが切れる。
 * ブロック側がこれを渡すと、メタ情報行のあともブロックの中に留まれる。
 * 渡さなければ（null）今までどおり kmemo / none へ抜ける。
 */
export type KFTLBlockReentryProvider = { (next_line_text: string): KFTLStatementLineConstructor }

export abstract class KFTLStatementLine {

    private statement_line_text: string

    private api: GkillAPI

    private context: KFTLStatementLineContext

    constructor(line_text: string, context: KFTLStatementLineContext) {
        this.api = GkillAPI.get_gkill_api()
        this.statement_line_text = line_text
        this.context = context
    }

    get_statement_line_text(): string {
        return this.statement_line_text
    }

    get_context(): KFTLStatementLineContext {
        return this.context
    }

    get_count_line_in_textarea(textarea_info: TextAreaInfo): number {
        const textarea_element = textarea_info.text_area_element ?? document.getElementById(textarea_info.text_area_element_id)
        if (textarea_element === null) {
            return 1
        }
        const kftl_text_area_width = textarea_element.clientWidth
        // 幅が測れない（非表示・未マウント）と text_width / 0 が Infinity になり、
        // parseInt("Infinity") は NaN を返す。NaN は行ラベルの v-for に流れて
        // ラベルが丸ごと消えるので、測れないときは1行として扱う
        if (kftl_text_area_width <= 0) {
            return 1
        }
        // 折り返した行数は、textarea と同じ幅・同じ文字の設定の見えない要素に入れて、実際の高さから数える。
        // 以前は「文字列の幅 ÷ 欄の幅」で見積もっていて、単語の途中で折り返さない分や左右の余白の分だけ
        // 実際より少なく数え、長い行のあとで左の行ラベルが本文とずれていた
        const measured = count_wrapped_lines(textarea_element, this.get_statement_line_text())
        if (measured !== null) {
            return measured
        }
        const text_width = KFTLStatementLine.get_text_width(this.get_statement_line_text(), KFTLStatementLine.get_canvas_font(textarea_element)).valueOf()
        const lines = 1 + parseInt(`${text_width / kftl_text_area_width}`)
        return lines
    }

    protected get_prev_line(): KFTLStatementLine | null {
        const statement_lines = this.get_context().get_kftl_statement_lines()
        if (1 <= statement_lines.length) {
            return statement_lines[statement_lines.length - 1]
        }
        return null
    }

    abstract get_label_name(context: KFTLStatementLineContext): string

    private static get_text_width(text: string, font: string): number {
        const fn = KFTLStatementLine.get_text_width as unknown as Record<string, HTMLCanvasElement>
        const canvas: HTMLCanvasElement = fn.canvas || (fn.canvas = document.createElement("canvas"))
        const context = canvas.getContext("2d")!
        context.font = font
        const metrics = context.measureText(text)
        return metrics.width
    }

    private static get_css_style(element: Element, prop: string): string {
        return window.getComputedStyle(element, null).getPropertyValue(prop)
    }

    private static get_canvas_font(element = document.body): string {
        const font_weight = KFTLStatementLine.get_css_style(element, 'font-weight') || 'normal'
        const font_size = KFTLStatementLine.get_css_style(element, 'font-size') || '16px'
        const font_family = KFTLStatementLine.get_css_style(element, 'font-family') || 'Times New Roman'
        return `${font_weight} ${font_size} ${font_family}`
    }
}

const WRAPPED_LINE_MIRROR_ID = 'kftl-wrapped-line-mirror'

/**
 * text を textarea に1行として入れたとき、折り返して何行になるか。測れなければ null（呼び出し元が見積もる）。
 *
 * textarea と同じ幅（左右の余白を除く）・フォント・行の高さ・折り返しの設定にした見えない要素へ入れて、
 * 高さを1行の高さで割る。要素は body に1つだけ置いて使い回す。
 */
export function count_wrapped_lines(textarea: HTMLElement, text: string): number | null {
    const style = window.getComputedStyle(textarea)
    const content_width = textarea.clientWidth - (parseFloat(style.paddingLeft) || 0) - (parseFloat(style.paddingRight) || 0)
    if (!(content_width > 0)) {
        return null
    }
    let mirror = document.getElementById(WRAPPED_LINE_MIRROR_ID)
    if (mirror === null) {
        mirror = document.createElement('div')
        mirror.id = WRAPPED_LINE_MIRROR_ID
        mirror.setAttribute('aria-hidden', 'true')
        mirror.style.position = 'absolute'
        mirror.style.visibility = 'hidden'
        mirror.style.pointerEvents = 'none'
        mirror.style.left = '-100000px'
        mirror.style.top = '0'
        mirror.style.padding = '0'
        mirror.style.border = '0'
        mirror.style.boxSizing = 'content-box'
        document.body.appendChild(mirror)
    }
    mirror.style.width = `${content_width}px`
    mirror.style.font = style.font
    mirror.style.letterSpacing = style.letterSpacing
    mirror.style.lineHeight = style.lineHeight
    mirror.style.tabSize = style.tabSize
    mirror.style.whiteSpace = style.whiteSpace || 'pre-wrap'
    mirror.style.overflowWrap = style.overflowWrap || 'break-word'
    mirror.style.wordBreak = style.wordBreak

    // 1行の高さ（line-height が normal のときもあるので、1文字を入れて測る）
    mirror.textContent = 'X'
    const single_line_height = mirror.getBoundingClientRect().height
    if (!(single_line_height > 0)) {
        return null
    }
    // 空の行も1行ぶんの高さを持つ（空のままだと高さが0になる）
    mirror.textContent = text === '' ? 'X' : text
    const height = mirror.getBoundingClientRect().height
    return Math.max(1, Math.round(height / single_line_height))
}
