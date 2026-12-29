import { ref, computed, watch, nextTick } from 'vue'
import type { IDFKyouProps } from '@/pages/views/idf-kyou-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type { ComponentRef } from '@/classes/component-ref'
import { detect_and_decode_text } from '@/classes/decode-text'
import { is_markdown_file_name, markdown_to_safe_html, truncate_markdown, MD_LINK_DATA_ATTRIBUTE } from '@/classes/markdown-to-html'
import { render_mermaid_diagrams } from '@/classes/mermaid-render'
import { GetIDFKyouByRelativePathRequest } from '@/classes/api/req_res/get-idf-kyou-by-relative-path-request'
import { GetKyouRequest } from '@/classes/api/req_res/get-kyou-request'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { keep_click_default } from '@/classes/click-default-action'

const TEXT_EXTENSIONS = new Set(['txt'])

// Markdown の本文のリンクのうち、押しても開かないもの。ページ内リンクは target="_blank" なので、開くと別のタブになる。
// data: はブラウザが開くのを拒み、about:blank は「HTML で出力」したファイルで中身が入っていないもの
const UNOPENABLE_HREF_PATTERN = /^(#|$|data:|about:)/i

// リスト表示では高さが固定でごく一部しか見えないため、
// 全文をパース・サニタイズせず短く切り詰める。
const MAX_TEXT_LENGTH_IN_LIST = 2000

// 詳細・ダイアログ・共有ページでは全文を出す。ただし、これを超えるファイル（巨大なログなど）を
// 開いただけでそのまま描くとタブが固まるので、先頭だけを出し「全文を表示」を押したら全部出す。
export const MAX_TEXT_LENGTH_WITHOUT_CONFIRM = 1000000

function get_extension(filename: string): string {
    const dot = filename.lastIndexOf('.')
    return dot >= 0 ? filename.slice(dot + 1).toLowerCase() : ''
}

export function useIDFKyouView(options: {
    props: IDFKyouProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const context_menu = ref<ComponentRef | null>(null)
    const markdown_content = ref<HTMLElement | null>(null)

    // ── Text file preview ──
    const text_content = ref<string | null>(null)
    const markdown_html = ref<string>('')
    const text_loading = ref(false)
    // 大きすぎて先頭だけを出している（「全文を表示」ボタンを出す）
    const is_text_truncated = ref(false)
    // 「全文を表示」が押された。別のファイルに替わったら戻す
    let is_full_text_requested = false

    // v-virtual-scrollがコンポーネントを使い回すため、
    // await中に対象Kyouが差し替わったら古いレスポンスを捨てる。
    let load_seq = 0

    // インライン表示対象外のファイル種別
    function is_previewable_file(): boolean {
        const idf = props.kyou.typed_idf_kyou
        return !!idf && !idf.is_image && !idf.is_video && !idf.is_audio && !idf.is_zip
    }

    const is_text = computed((): boolean => {
        if (!is_previewable_file()) return false
        const fname = props.kyou.typed_idf_kyou?.file_name ?? ''
        return TEXT_EXTENSIONS.has(get_extension(fname))
    })

    const is_markdown = computed((): boolean => {
        if (!is_previewable_file()) return false
        const fname = props.kyou.typed_idf_kyou?.file_name ?? ''
        return is_markdown_file_name(fname)
    })

    async function load_text_content(): Promise<void> {
        const url = props.kyou.typed_idf_kyou?.file_url
        if (!url || (!is_text.value && !is_markdown.value)) return

        const seq = ++load_seq
        const render_as_markdown = is_markdown.value
        text_loading.value = true
        text_content.value = null
        markdown_html.value = ''
        is_text_truncated.value = false
        const max_length = props.is_image_request_to_thumb_size ? MAX_TEXT_LENGTH_IN_LIST
            : is_full_text_requested ? Infinity : MAX_TEXT_LENGTH_WITHOUT_CONFIRM
        try {
            // 埋め込みがあればそれを使う（「HTML で出力」したファイルは通信をしない）。
            // 基底は null を返すので、本体では従来どおり fetch する
            const baked = props.gkill_api.get_exported_idf_text_bytes(props.kyou.id)
            let bytes: Uint8Array
            if (baked) {
                bytes = baked
            } else {
                const res = await fetch(url)
                if (!res.ok) return
                bytes = new Uint8Array(await res.arrayBuffer())
            }
            // 文字コードを判定してデコードする (Shift_JIS等の文字化け対策)
            const raw = detect_and_decode_text(bytes)

            if (render_as_markdown) {
                const html = await markdown_to_safe_html(
                    truncate_markdown(raw, max_length), url,
                    (resolved) => props.gkill_api.resolve_media_url(resolved))
                if (seq !== load_seq) return
                markdown_html.value = html
                is_text_truncated.value = !props.is_image_request_to_thumb_size && raw.length > max_length

                // Mermaidの描画はDOMを要求するため、v-htmlが反映されてから行う
                await nextTick()
                if (seq !== load_seq || !markdown_content.value) return
                await render_mermaid_diagrams(markdown_content.value)
                return
            }

            if (seq !== load_seq) return
            text_content.value = raw.length > max_length
                ? raw.slice(0, max_length) + '\n…'
                : raw
            is_text_truncated.value = !props.is_image_request_to_thumb_size && raw.length > max_length
        } catch {
            // 取得失敗時はリンク表示にフォールバックするため無視
        } finally {
            if (seq === load_seq) {
                text_loading.value = false
            }
        }
    }

    watch(
        () => props.kyou.typed_idf_kyou?.file_url,
        () => {
            is_full_text_requested = false
            is_text_truncated.value = false
            if (is_text.value || is_markdown.value) load_text_content()
        },
        { immediate: true },
    )

    // ── Business logic ──
    async function show_full_text(): Promise<void> {
        is_full_text_requested = true
        await load_text_content()
    }

    function show_context_menu(e: PointerEvent): void {
        if (props.enable_context_menu) {
            context_menu.value?.show(e)
        }
    }

    function open_link(e: MouseEvent): void {
        const url = props.kyou.typed_idf_kyou?.file_url
        if (!url) {
            return
        }
        // 埋め込みを通す。出力 HTML では /files/ が存在しないローカルパスになる
        const resolved = props.gkill_api.resolve_media_url(url)
        // **data: URI は window.open してはいけない。**
        // ブラウザはトップレベルの data: への遷移を禁じているので、エラーも出ずに拒否される
        // （利用者からは「押しても開かない」「重い」としか見えない）。
        // 単一 HTML へ埋め込んだファイルは、<a download> で保存させる。
        // 同名フォルダ方式では相対パスなので、ここは通って普通に開く
        if (resolved.startsWith('data:')) {
            // 保存するのはブラウザなので、記録の親に止めさせない
            keep_click_default(e)
            return
        }
        window.open(resolved, "_blank")
    }

    // ── Markdown内のリンク ──
    // 相対のMDリンクは KyouDialog で、それ以外のリンクはブラウザで開く

    function find_link_anchor(e: MouseEvent): HTMLAnchorElement | null {
        const target = e.target
        if (!(target instanceof Element)) return null
        const anchor = target.closest('a')
        if (!anchor) return null
        // MDリンクは記録を探して開くので、href がブラウザで開けない形でもよい
        const is_openable = anchor.hasAttribute(MD_LINK_DATA_ATTRIBUTE)
            || !UNOPENABLE_HREF_PATTERN.test(anchor.getAttribute('href') ?? '')
        return is_openable ? anchor : null
    }

    function onMarkdownContentClick(e: MouseEvent): void {
        const anchor = find_link_anchor(e)
        if (!anchor) return
        // 修飾キー付きクリックはブラウザデフォルトの動作 (新規タブで開く等) に任せる
        if (e.ctrlKey || e.metaKey || e.shiftKey) {
            keep_click_default(e)
            return
        }
        // 止めたままなら、ブラウザは遷移しない（記録の親が preventDefault() を呼ぶ）。
        // 一覧の行の本文はマウスの操作を受けず（idf-kyou-view.vue の pointer-events: none）、
        // クリックは行を選び、ダブルクリックは行の記録を開く（ADR-0432）。
        // Enter キーで押したとき（detail が 0）は、行でも開く
        const is_open_click = e.detail === 0
            // ダブルクリックの2回目は開かない。1回目で開いている
            || (!props.is_image_request_to_thumb_size && e.detail === 1)
        if (!anchor.hasAttribute(MD_LINK_DATA_ATTRIBUTE)) {
            if (is_open_click) {
                keep_click_default(e)
            }
            return
        }
        // ブラウザの遷移は止め、開くときは open_md_link で開く
        e.preventDefault()
        if (is_open_click) {
            void open_md_link(anchor)
        }
    }

    function onMarkdownContentDblclick(e: MouseEvent): void {
        // 一覧の行では、行のほかの場所と同じく記録のダイアログを開かせる
        if (props.is_image_request_to_thumb_size || !find_link_anchor(e)) return
        // 詳細画面では1回目のクリックでリンク先を開いているので、いま見ている記録のダイアログまで開かせない
        e.stopPropagation()
    }

    async function open_md_link(anchor: HTMLAnchorElement): Promise<void> {
        const fallback_url = anchor.getAttribute('href')
        const open_fallback = () => {
            if (fallback_url) {
                window.open(fallback_url, '_blank')
            }
        }

        // enable_dialog は内側KyouViewのdblclick抑止にも使われている (ryuu-item-view.vue) ため、
        // enable_dialog=false でも enable_md_link_dialog=true ならMarkDownリンクのダイアログを開く。
        // 未指定のBoolean propはVueが undefined ではなく false に解決するため ?? では上書きできない。
        if (!props.enable_md_link_dialog && !props.enable_dialog) {
            open_fallback()
            return
        }

        try {
            const req = new GetIDFKyouByRelativePathRequest()
            req.target_id = props.kyou.id
            // フラグメント・クエリを除いた相対パスをサーバへ渡す
            req.relative_path = (anchor.getAttribute(MD_LINK_DATA_ATTRIBUTE) ?? '').split(/[#?]/)[0]
            const res = await props.gkill_api.get_idf_kyou_by_relative_path(req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            if (res.kyou_id) {
                const kyou_req = new GetKyouRequest()
                kyou_req.id = res.kyou_id
                const kyou_res = await props.gkill_api.get_kyou(kyou_req)
                if (kyou_res.errors && kyou_res.errors.length !== 0) {
                    emits('received_errors', kyou_res.errors)
                    return
                }
                if (kyou_res.kyou_histories.length !== 0) {
                    emits('requested_open_rykv_dialog', 'kyou', kyou_res.kyou_histories[0])
                    return
                }
            }
            // 対象がKyouとして見つからない場合は従来どおり生ファイルを新規タブで開く
            open_fallback()
        } catch {
            open_fallback()
        }
    }

    // 組み立てた URL は resolve_media_url を通す。本体では受け取った URL をそのまま返すので本体の動作は変わらず、
    // 「HTML で出力」したファイルだけが埋め込んだ data: URI / サイドカーの相対パスへ差し替える
    function build_media_url(file_url: string, is_video_thumb: boolean): string {
        if (is_video_thumb) {
            return props.gkill_api.resolve_media_url(file_url + "?is_video=true&thumb=400x400")
        }
        if (props.is_image_request_to_thumb_size) {
            return props.gkill_api.resolve_media_url(file_url + "?thumb=400x400")
        }
        return props.gkill_api.resolve_media_url(file_url)
    }

    /**
     * ファイル本体の URL。リンク・動画・音声が使う。
     *
     * **file_url をそのまま使ってはいけない。** 本体では受け取った URL をそのまま返すので本体の動作は変わらないが、
     * 「HTML で出力」したファイルでは `/files/...` は存在しないローカルパスを指すので、
     * リンクをクリックするとブラウザの「ファイルが見つかりません」になり、
     * 動画と音声はエラーも出ずに再生できなくなる。
     */
    function build_file_url(file_url: string): string {
        return props.gkill_api.resolve_media_url(file_url)
    }

    /**
     * ダウンロードさせるときのファイル名。埋め込み（data: URI）のときだけ付ける。
     *
     * data: URI は download 属性が無いとブラウザが中身をそのまま開こうとするので、
     * 添付ファイルを持ち帰れない。本体（/files/ のまま）では付けない —— 付けると
     * 「新しいタブで開く」が「ダウンロード」に変わって従来の操作と変わってしまう。
     * モードのフラグではなく**解決後の URL の形**で決めているので、分岐が増えない。
     */
    /** サイズの上限に収まらず中身が入らなかったか。本体では常に false なので動作は変わらない */
    function is_media_dropped(file_url: string): boolean {
        return props.gkill_api.is_exported_media_dropped(file_url)
    }

    /**
     * ファイルを開く・保存する先があるか。
     *
     * 出力 HTML で埋め込みに本体が入っていないと `about:blank` になり、
     * リンクのまま出すと**押しても何も起きない**（理由も出ない）。
     * 本体では resolve_media_url が受け取った URL をそのまま返すので常に true になる。
     */
    function is_file_available(file_url: string): boolean {
        return props.gkill_api.resolve_media_url(file_url) !== 'about:blank'
    }

    function download_file_name(file_url: string, file_name: string): string | undefined {
        return build_file_url(file_url).startsWith('data:') ? file_name : undefined
    }

    // 動画の preload。詳細ペイン・ダイアログでは metadata にして、再生前から全体の長さを出す。
    // none のままだと再生するまで duration が NaN で、コントロールに「0:00」しか出ない。
    // 一覧では none のまま: 行は 200px 幅で Chromium のコントロールが時間表示ごと隠すので
    // 読んでも見えないうえ、行の数だけリクエストが飛び、互換変換が要る動画では
    // 最初のリクエストで ffmpeg の変換が走る（スクロールで行が外れると切られてやり直しになる）。
    const video_preload = computed((): 'none' | 'metadata' => props.is_image_request_to_thumb_size ? 'none' : 'metadata')

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Return ──
    return {
        // Template refs
        context_menu,
        markdown_content,

        // Text preview
        is_text,
        is_markdown,
        text_content,
        markdown_html,
        text_loading,
        is_text_truncated,
        show_full_text,

        // Business logic
        show_context_menu,
        open_link,
        onMarkdownContentClick,
        onMarkdownContentDblclick,
        build_media_url,
        build_file_url,
        download_file_name,
        is_media_dropped,
        is_file_available,
        video_preload,

        // Event relay objects
        crudRelayHandlers,
    }
}
