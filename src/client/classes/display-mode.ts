'use strict'

/**
 * 「シンプル表示 / 詳細表示」（ADR-0423）。保存先はデフォルトの画面（`DEFAULT_PAGE`）で、別の設定値は持たない。
 *
 * - シンプル表示 = デフォルトの画面が記録ビュー（`simple_record_view`）。設定画面はシンプルな画面（SimpleApplicationConfigView）
 * - 詳細表示 = デフォルトの画面がそれ以外（rykv・mi・kftl など）。設定画面は今までのもの（ApplicationConfigView）
 *
 * 切り替えは設定画面の2か所だけ（詳細の設定画面の「表示」プルダウンと、シンプルの設定画面の「詳細表示に切り替える」）。
 * どちらもデフォルトの画面を書き換えて保存し、その画面へ移る（次に開いたときもその表示で始まる）。
 */
export type DisplayMode = 'simple' | 'detail'

/** シンプル表示のデフォルトの画面 */
export const SIMPLE_DISPLAY_DEFAULT_PAGE = 'simple_record_view'
/** シンプル表示から詳細表示へ切り替えたときのデフォルトの画面 */
export const DETAIL_DISPLAY_FALLBACK_PAGE = 'rykv'

export function display_mode_of_default_page(default_page: string): DisplayMode {
    return default_page === SIMPLE_DISPLAY_DEFAULT_PAGE ? 'simple' : 'detail'
}

/**
 * 詳細表示の「デフォルトの画面」プルダウンに出す値。記録ビューはプルダウンに無いので、
 * デフォルトの画面が記録ビューのときは rykv を出しておく（詳細表示へ切り替えたときにそのまま使う）
 */
export function detail_default_page_of(default_page: string): string {
    return display_mode_of_default_page(default_page) === 'simple' ? DETAIL_DISPLAY_FALLBACK_PAGE : default_page
}

/** 保存するデフォルトの画面。シンプル表示なら記録ビュー、詳細表示ならプルダウンで選んだ画面 */
export function default_page_to_save(display_mode: DisplayMode, detail_default_page: string): string {
    return display_mode === 'simple' ? SIMPLE_DISPLAY_DEFAULT_PAGE : detail_default_page
}
