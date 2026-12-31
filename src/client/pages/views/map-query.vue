<template>
    <v-row class="pa-0 ma-0">
        <v-col cols="auto" class="pa-0 ma-0">
            <v-checkbox v-model="use_map" @change=" emits('request_update_use_map_query', use_map)"
                :label="i18n.global.t('MAP_QUERY_TITLE')" hide-details class="pb-0 mb-0" />
        </v-col>
        <!-- 地図を読み込めなかったときは、下の案内だけにする -->
        <v-col v-if="use_map && google_map_api_key === '' && !application_config.for_share_kyou && !application_config.for_export_kyou && (!is_google_map_load_failed || gmap?.ready)"
            cols="auto" class="pa-0 ma-0 align-self-center">
            <GoogleMapApiKeyBlankIcon />
        </v-col>
        <v-spacer class="pa-0 ma-0" />
        <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
            <v-btn dark color="secondary" @click="onClickedClear()">{{ i18n.global.t("CLEAR_TITLE")
            }}</v-btn>
        </v-col>
    </v-row>
    <!-- 出力 HTML では地図そのものを出さない。`v-show` はマウントしたままなので、
         隠れていても GoogleMap が Maps の JS を取りに行き、「通信をしない」が守れなくなる。
         この節は検索条件の生成のために v-show で残してある（ref が必要）ので、
         描画しないのは地図だけ。公開している getter は useMapQuery が持っていて gmap を見ない。
         地図検索を使っていないときも同じ理由で描画しない（v-show で隠すだけだと、地図を開いていないのに
         Maps の JS を取りに行き、読み込めないと赤いエラー表示（ERR900101）が出る） -->
    <v-sheet v-if="!application_config.for_export_kyou && use_map">
        <div v-if="is_google_map_load_failed && !gmap?.ready" class="google_map_load_failed pa-3" role="status">
            {{ i18n.global.t('GOOGLE_MAP_LOAD_FAILED_MESSAGE') }}
        </div>
        <GoogleMap ref="gmap" :center="center" :zoom="zoom" :apiKey="google_map_api_key" @click="handle_map_click"
            style="width: 100%; height: 400px" class="googlemap search_google_map"
            :key="application_config.google_map_api_key + (application_config.use_dark_theme ? '_dark' : '_light')"
            :colorScheme="application_config.use_dark_theme ? 'DARK' : 'LIGHT'"
            :language="google_map_language" :region="google_map_region">
            <Circle :options="circle"
                :key="(circle.center?.lat.toString().concat(circle.center?.lng.toString()).concat(radius.toString()))" />
        </GoogleMap>
    </v-sheet>
    <v-sheet v-show="use_map">
        <v-slider min="0" max="10000" v-model="radius" :disabled="!is_area_selected"
            :label="i18n.global.t('RANGE_TITLE')" />
    </v-sheet>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import { ref } from 'vue'
import { Circle, GoogleMap } from 'vue3-google-map'
import type { MapQueryEmits } from './map-query-emits'
import type { MapQueryProps } from './map-query-props'
import { useMapQuery } from '@/classes/use-map-query'
import { is_google_map_load_failed } from '@/classes/google-map-load-failure'
import GoogleMapApiKeyBlankIcon from './google-map-api-key-blank-icon.vue'

const props = defineProps<MapQueryProps>()
const emits = defineEmits<MapQueryEmits>()

const gmap = ref<InstanceType<typeof GoogleMap> | null>(null)

const {
    google_map_api_key,
    google_map_language,
    google_map_region,
    use_map,
    is_area_selected,
    radius,
    zoom,
    center,
    circle,
    handle_map_click,
    onClickedClear,
    uncheck_if_area_not_selected,
    get_use_map,
    get_latitude,
    get_longitude,
    get_radius,
    get_is_enable_circle,
} = useMapQuery({ props, emits })

defineExpose({ uncheck_if_area_not_selected, get_use_map, get_latitude, get_longitude, get_radius, get_is_enable_circle })
</script>
