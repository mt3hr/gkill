import { ref } from 'vue'
import type { GitCommitLogViewProps } from '@/pages/views/git-commit-log-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { useClampTextToRow } from '@/classes/use-clamp-text-to-row'

export function useGitCommitLogView(options: {
    props: GitCommitLogViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const context_menu = ref<ComponentRef | null>(null)
    const text_content = ref<HTMLElement | null>(null)

    // ── State refs ──
    const max_lines = useClampTextToRow(text_content)

    // ── Business logic ──
    async function show_context_menu(e: PointerEvent): Promise<void> {
        if (props.enable_context_menu) {
            context_menu.value?.show(e)
        }
    }

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Return ──
    return {
        // Template refs
        context_menu,
        text_content,

        // State
        max_lines,

        // Business logic
        show_context_menu,

        // Event relay objects
        crudRelayHandlers,
    }
}

