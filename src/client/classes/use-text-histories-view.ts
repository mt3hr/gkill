import { type Ref, nextTick, ref, watch } from 'vue'
import { Text } from '@/classes/datas/text'
import { mark_past_versions } from '@/classes/past-version'
import type { TextHistoriesViewProps } from '@/pages/views/text-histories-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

export function useTextHistoriesView(options: {
    props: TextHistoriesViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits: _emits } = options

    const cloned_text: Ref<Text> = ref(props.text.clone())
    watch(() => props.text, () => {
        cloned_text.value = props.text.clone()
        nextTick(() => load_histories())
    })
    nextTick(() => load_histories())

    async function load_histories(): Promise<void> {
        const loading_text = cloned_text.value
        await loading_text.load_attached_histories()
        mark_past_versions(loading_text.attached_histories)
    }

    return {
        cloned_text,
    }
}
