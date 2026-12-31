import { type Ref, ref, watch } from 'vue'
import { Tag } from '@/classes/datas/tag'
import { mark_past_versions } from '@/classes/past-version'
import type { TagHistoriesViewProps } from '@/pages/views/tag-histories-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

export function useTagHistoriesView(options: {
    props: TagHistoriesViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits: _emits } = options

    const cloned_tag: Ref<Tag> = ref(props.tag.clone())
    watch(() => props.tag, () => {
        cloned_tag.value = props.tag.clone()
        load_histories()
    })
    load_histories()

    async function load_histories(): Promise<void> {
        const loading_tag = cloned_tag.value
        await loading_tag.load_attached_histories()
        mark_past_versions(loading_tag.attached_histories)
    }

    return {
        cloned_tag,
    }
}
