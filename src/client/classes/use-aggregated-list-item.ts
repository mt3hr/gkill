import { computed } from 'vue'
import type AggregatedListItemProps from '@/pages/views/aggregated-list-item-props'
import type AggregatedListItemViewEmits from '@/pages/views/aggregated-list-item-view-emits'

export function useAggregatedListItem(options: {
    props: AggregatedListItemProps,
    emits: AggregatedListItemViewEmits,
}) {
    const { props, emits } = options

    // ── Computed ──
    const aggregate_target_type = computed(() => (props.dnote_list_query.aggregate_target.to_json().type as string).toString())
    const is_lantana_type = computed(() => aggregate_target_type.value.includes("Lantana"))
    const is_plus_number_value = computed(() => {
        if (aggregate_target_type.value.includes("Git") || aggregate_target_type.value.includes("Nlog")) {
            if (String(props.aggregated_item.value).startsWith("-")) {
                return false
            } else {
                return true
            }
        }
        return false
    })
    const is_minus_number_value = computed(() => {
        if (aggregate_target_type.value.includes("Git") || aggregate_target_type.value.includes("Nlog")) {
            if (String(props.aggregated_item.value).startsWith("-")) {
                return true
            }
        }
        return false
    })
    const value_class = computed(() => {
        if (is_plus_number_value.value) {
            return "plus_value"
        } else if (is_minus_number_value.value) {
            return "minus_value"
        }
        return ""
    })
    const mood_value = computed(() => Number(props.aggregated_item.value).valueOf())

    // ── Template event handlers ──
    // 閲覧画面では集計に使った記録の一覧を開く。編集画面では記録が0件なので開かない。
    // 一覧のダイアログは親（dnote-list-view.vue）が持つ。集計し直すと行は作り直されるので、ここに置くと一緒に閉じてしまう
    function onDblclick(): void {
        if (props.editable) {
            return
        }
        emits('requested_open_kyou_list', props.aggregated_item)
    }

    // ── Return ──
    return {
        // State
        is_lantana_type,
        value_class,
        mood_value,

        // Template event handlers
        onDblclick,
    }
}
