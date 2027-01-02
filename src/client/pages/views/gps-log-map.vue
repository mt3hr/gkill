<template>
    <div class="gps_log_map_wrap">
        <v-sheet tile height="35" class="d-flex">
            <v-menu v-model="is_show_date_picker" :close-on-content-click="false" location="bottom start"
                :z-index="3000">
                <template v-slot:activator="{ props: dateMenuProps }">
                    <v-btn variant="text" class="map_date map_date_button text-none" v-bind="dateMenuProps">
                        <!-- 全期間を取得している間と、位置情報が1件も無いとき。日付を選べるようにボタンは残す -->
                        <v-icon v-if="period_heading === ''">mdi-calendar</v-icon>
                        {{ period_heading }}
                    </v-btn>
                </template>
                <v-date-picker v-model="date_picker_model" />
            </v-menu>
            <v-btn v-if="is_day_picked" variant="text" size="small" density="comfortable" icon
                class="align-self-center clear_map_date_button"
                :aria-label="i18n.global.t('GPS_LOG_MAP_CLEAR_DATE_TITLE')" @click="emits('requested_clear_map_date')">
                <v-icon>mdi-calendar-remove</v-icon>
                <v-tooltip activator="parent" :text="i18n.global.t('GPS_LOG_MAP_CLEAR_DATE_TITLE')" />
            </v-btn>
            <v-spacer />
            <GoogleMapApiKeyBlankIcon v-if="is_show_api_key_blank_icon" class="align-self-center mr-1" />
        </v-sheet>
        <v-sheet tile class="d-flex justify-center py-1">
            <v-btn-toggle v-model="map_mode_model" mandatory density="compact" variant="outlined" divided
                color="primary" class="gps_log_map_mode" :aria-label="i18n.global.t('GPS_LOG_MAP_MODE_TITLE')">
                <v-btn v-for="item in map_mode_items" :key="item.value" :value="item.value" size="small"
                    class="text-none">
                    {{ item.title }}
                </v-btn>
            </v-btn-toggle>
        </v-sheet>
        <div v-if="is_google_map_load_failed && !gmap?.ready" class="google_map_load_failed pa-3" role="status">
            {{ i18n.global.t('GOOGLE_MAP_LOAD_FAILED_MESSAGE') }}
        </div>
        <div class="map_container">
            <GoogleMap ref="gmap" :center="center" :zoom="zoom" :apiKey="google_map_api_key"
                class="googlemap"
                :key="google_map_api_key + (application_config.use_dark_theme ? '_dark' : '_light')"
                :colorScheme="application_config.use_dark_theme ? 'DARK' : 'LIGHT'"
                :language="google_map_language" :region="google_map_region"
                gestureHandling="cooperative">
                <Polyline v-if="is_route_mode && polyline_options.path.length !== 0" :options="polyline_options" :key="polyline_options.timestamp" />
                <Marker v-if="is_route_mode && marker_options" :options="marker_options" :key="marker_options.timestamp" />
            </GoogleMap>
        </div>
        <v-sheet v-if="!is_route_mode" tile class="heatmap_legend_area">
            <v-progress-linear :active="is_calculating_heatmap" indeterminate color="primary" height="2" />
            <div v-if="heatmap_result && heatmap_result.max_count !== 0" class="heatmap_legend">
                <span>{{ i18n.global.t('GPS_HEATMAP_LEGEND_LESS_TITLE') }}</span>
                <span class="heatmap_legend_bar" :style="heatmap_legend_style"></span>
                <span>{{ i18n.global.t('GPS_HEATMAP_LEGEND_MORE_TITLE') }}</span>
                <span class="heatmap_legend_max">{{ i18n.global.t(heatmap_result.mode === 'visit' ?
                    'GPS_HEATMAP_MAX_VISIT_MESSAGE' : 'GPS_HEATMAP_MAX_RECORD_MESSAGE',
                    { count: heatmap_result.max_count }) }}</span>
            </div>
            <div class="heatmap_status" role="status">{{ heatmap_status_message }}</div>
        </v-sheet>
        <v-sheet v-else>
            <v-progress-linear :active="is_loading_route" indeterminate color="primary" height="2" />
            <v-slider min="0" hide-details :max="time_slider_max" v-model="slider_model" :label="date_time_str" />
        </v-sheet>
        <!--
            出力 HTML で、閲覧者がまだ Google Maps の API キーを入れていないとき。
            キーが無くても地図は開発モード（ウォーターマーク付き）で見えるので、
            主張せず ⚠ ひとつだけ置く
        -->
        <v-sheet v-if="application_config.for_export_kyou && !google_map_api_key" tile
            class="gps_log_map_api_key_row d-flex justify-end">
            <v-menu v-model="is_show_api_key_menu" :close-on-content-click="false" location="top end" :z-index="3000">
                <template v-slot:activator="{ props: apiKeyMenuProps }">
                    <v-btn variant="text" size="small" density="compact" icon="mdi-alert-outline"
                        class="gps_log_map_api_key_button" v-bind="apiKeyMenuProps"
                        :aria-label="i18n.global.t('GOOGLE_MAP_API_KEY_TITLE')" />
                </template>
                <v-card min-width="320">
                    <v-card-text>
                        <v-text-field v-model="api_key_input" hide-details autocomplete="off"
                            :label="i18n.global.t('GOOGLE_MAP_API_KEY_TITLE')" />
                        <div class="gps_log_map_api_key_hint">
                            {{ i18n.global.t('EXPORTED_GOOGLE_MAP_API_KEY_HINT_MESSAGE') }}
                        </div>
                    </v-card-text>
                    <v-card-actions>
                        <v-spacer />
                        <v-btn variant="text" @click="is_show_api_key_menu = false">
                            {{ i18n.global.t('CANCEL_TITLE') }}
                        </v-btn>
                        <v-btn color="primary" variant="flat" @click="apply_google_map_api_key">
                            {{ i18n.global.t('APPLY_TITLE') }}
                        </v-btn>
                    </v-card-actions>
                </v-card>
            </v-menu>
        </v-sheet>
    </div>
</template>
<script lang="ts" setup>
import { GoogleMap, Polyline, Marker } from 'vue3-google-map';
import { i18n } from '@/i18n'
import type { GPSLogMapEmits } from './gps-log-map-emits'
import type { GPSLogMapProps } from './gps-log-map-props'
import { useGpsLogMap } from '@/classes/use-gps-log-map'
import { is_google_map_load_failed } from '@/classes/google-map-load-failure'
import GoogleMapApiKeyBlankIcon from './google-map-api-key-blank-icon.vue'

const props = defineProps<GPSLogMapProps>()
const emits = defineEmits<GPSLogMapEmits>()

const {
    // Template refs
    gmap,

    // State
    google_map_language,
    google_map_region,
    center,
    zoom,
    time_slider_max,
    polyline_options,
    slider_model,
    marker_options,
    is_loading_route,
    is_calculating_heatmap,
    heatmap_result,
    google_map_api_key,
    is_show_date_picker,
    is_show_api_key_menu,
    api_key_input,

    // Computed
    period_heading,
    date_time_str,
    date_picker_model,
    is_show_api_key_blank_icon,
    is_route_mode,
    map_mode_model,
    map_mode_items,
    heatmap_legend_style,
    heatmap_status_message,

    apply_google_map_api_key,
    centering,
} = useGpsLogMap({ props, emits })

defineExpose({ centering })
</script>
<style lang="css" scoped>
.gps_log_map_wrap {
    display: flex;
    flex-direction: column;
    height: v-bind('app_content_height.toString().concat("px")');
    width: 400px;
}

.map_container {
    flex: 1;
    overflow: hidden;
    min-height: 0;
}

.googlemap {
    width: 100%;
    height: 100%;
}

.heatmap_legend_area {
    min-height: 48px;
    padding: 0 8px 4px;
    font-size: 13px;
}

.heatmap_legend {
    display: flex;
    align-items: center;
    gap: 6px;
    padding-top: 4px;
}

.heatmap_legend_bar {
    flex: 1 1 auto;
    height: 10px;
    border-radius: 5px;
}

.heatmap_legend_max {
    padding-left: 6px;
}

/* 出力 HTML の API キー入力の案内。地図の下に控えめに置くので高さを詰める */
.gps_log_map_api_key_row {
    min-height: 20px;
}

.gps_log_map_api_key_hint {
    font-size: 12px;
    opacity: 0.7;
    padding-top: 4px;
}

/* 日付表示は日付ピッカーを開くボタン。v-btn のデフォルトの文字サイズ・高さに負けないよう2クラスで指定する */
.v-btn.map_date_button {
    font-size: 26px;
    height: 35px;
    letter-spacing: normal;
    padding: 0 8px;
}
</style>
