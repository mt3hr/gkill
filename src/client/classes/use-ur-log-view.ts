import { computed, ref } from 'vue'
import noimage from '@/assets/noimage.webp'
import type { URLogViewProps } from '@/pages/views/ur-log-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { display_urlog_url, openable_urlog_url } from '@/classes/urlog-openable-url'

export function useURLogView(options: {
    props: URLogViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const context_menu = ref<ComponentRef | null>(null)

    // ── Computed ──
    // 画像はbase64で入っているので、データURIへの変換は computed にする。
    // テンプレートで直接呼ぶと再レンダーのたびに文字列全体を連結し直すことになり、
    // サムネイルは1件あたり平均数百KB・最大10MBあるため無視できない。
    const favicon_src = computed(() => {
        const image = props.kyou.typed_urlog?.favicon_image
        return image ? base64_to_data_uri(image) : noimage
    })

    const thumbnail_src = computed(() => {
        const image = props.kyou.typed_urlog?.thumbnail_image
        return image ? base64_to_data_uri(image) : noimage
    })

    // サムネイルが無いページ(og:image を持たないページ)では枠ごと出さず、その幅を説明に回す。
    // 75px 四方の NO IMAGE は一覧の中で本文より目立っていた
    const has_thumbnail = computed(() => !!props.kyou.typed_urlog?.thumbnail_image)

    // リンクにしてよい URL（http / https の絶対 URL）。javascript: などは null で、テンプレートは文字だけを出す（ADR-0716）
    const openable_url = computed(() => openable_urlog_url(props.kyou.typed_urlog?.url))

    const display_url = computed(() => display_urlog_url(props.kyou.typed_urlog?.url ?? ""))

    // ── Business logic ──
    function base64_to_data_uri(base64: string): string {
        if (base64.startsWith('/9j/')) return 'data:image/jpeg;base64,' + base64
        if (base64.startsWith('iVBOR')) return 'data:image/png;base64,' + base64
        if (base64.startsWith('R0lG')) return 'data:image/gif;base64,' + base64
        if (base64.startsWith('UklG')) return 'data:image/webp;base64,' + base64
        return 'data:image/png;base64,' + base64
    }

    function show_context_menu(e: PointerEvent): void {
        if (props.enable_context_menu) {
            context_menu.value?.show(e)
        }
    }

    function open_urlog_link(): void {
        const url = openable_url.value
        if (url) {
            // 開いた先のページから window.opener で gkill のタブを操作されないようにする
            window.open(url, "_blank", "noopener,noreferrer")
        }
    }

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Return ──
    return {
        // Template refs
        context_menu,

        // Computed
        favicon_src,
        thumbnail_src,
        has_thumbnail,
        openable_url,
        display_url,

        // Business logic
        show_context_menu,
        open_urlog_link,

        // Event relay objects
        crudRelayHandlers,
    }
}

