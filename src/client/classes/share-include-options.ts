'use strict'

import { ref, watch, type Ref } from 'vue'
import type { ShareKyousInfo } from '@/classes/datas/share-kyous-info'

/** 共有リンクに何を含めるかのチェック欄。作る画面と直す画面の両方で使う */
export interface ShareIncludeOptions {
    is_share_time_only: Ref<boolean>
    is_share_with_tags: Ref<boolean>
    is_share_with_texts: Ref<boolean>
    is_share_with_timeiss: Ref<boolean>
    is_share_with_locations: Ref<boolean>
    apply_include_options_to: (info: ShareKyousInfo) => void
}

/**
 * 「タスク時間のみ共有に含める」がオンの間は、ほかの「含める」を外して押せなくする
 * （押せなくするのは画面側の :disabled）。サーバはオンの間ほかの指定を無視するので、
 * チェックが入ったまま見えていると、送られないものを送ると思わせてしまう。
 */
export function useShareIncludeOptions(initial: ShareKyousInfo): ShareIncludeOptions {
    const is_share_time_only: Ref<boolean> = ref(initial.is_share_time_only)
    const is_share_with_tags: Ref<boolean> = ref(initial.is_share_with_tags)
    const is_share_with_texts: Ref<boolean> = ref(initial.is_share_with_texts)
    const is_share_with_timeiss: Ref<boolean> = ref(initial.is_share_with_timeiss)
    const is_share_with_locations: Ref<boolean> = ref(initial.is_share_with_locations)

    watch(is_share_time_only, (time_only) => {
        if (!time_only) {
            return
        }
        is_share_with_tags.value = false
        is_share_with_texts.value = false
        is_share_with_timeiss.value = false
        is_share_with_locations.value = false
    }, { immediate: true, flush: 'sync' })

    function apply_include_options_to(info: ShareKyousInfo): void {
        info.is_share_time_only = is_share_time_only.value
        info.is_share_with_tags = is_share_with_tags.value
        info.is_share_with_texts = is_share_with_texts.value
        info.is_share_with_timeiss = is_share_with_timeiss.value
        info.is_share_with_locations = is_share_with_locations.value
    }

    return {
        is_share_time_only,
        is_share_with_tags,
        is_share_with_texts,
        is_share_with_timeiss,
        is_share_with_locations,
        apply_include_options_to,
    }
}
