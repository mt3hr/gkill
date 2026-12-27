<template>
    <v-card class="pa-0 ma-0 aggregated_list_item" @dblclick="onDblclick">
        <div>
            {{ aggregated_item.title }}
        </div>
        <v-row class="pa-0 ma-0">
            <v-col class="pa-0 ma-0" cols="auto">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <span>{{ dnote_list_query.prefix }}</span>
                            </td>
                            <td>
                                <span v-if="!is_lantana_type" class="aggregated_list_item_value"
                                    :class="value_class">{{ aggregated_item.value }}</span>
                                <span v-if="is_lantana_type">
                                    <LantanaFlowersView :gkill_api="gkill_api" :application_config="application_config"
                                        :mood="mood_value" :editable="false" />
                                </span>
                            </td>
                            <td>
                                <span>{{ dnote_list_query.suffix }}</span>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>
    </v-card>
</template>
<script lang="ts" setup>
import type AggregatedListItemProps from './aggregated-list-item-props'
import type AggregatedListItemViewEmits from './aggregated-list-item-view-emits'
import LantanaFlowersView from './lantana-flowers-view.vue'
import { useAggregatedListItem } from '@/classes/use-aggregated-list-item'

const props = defineProps<AggregatedListItemProps>()
const emits = defineEmits<AggregatedListItemViewEmits>()

const {
    is_lantana_type,
    value_class,
    mood_value,
    onDblclick,
} = useAggregatedListItem({ props, emits })
</script>
<style lang="css" scoped>
.aggregated_list_item {
    border-top: 1px solid silver;
}

/* format_duration が入れる DURATION_LINE_SEPARATOR をここでは本物の改行として見せる。
   「23時間 6分」と「（23.1時間）」を2行に割るのが目的で、
   1行で見せる他の画面（TimeIsカード・集計項目・グラフのツールチップ）は
   to_single_line() で1行にまとめている */
.aggregated_list_item_value {
    white-space: pre-line;
}

/* 値が2行になると、デフォルトの vertical-align: middle では
   前後に置く prefix / suffix が2行の中間の高さにずれる。1行目に揃える */
.aggregated_list_item td {
    vertical-align: top;
}
</style>
