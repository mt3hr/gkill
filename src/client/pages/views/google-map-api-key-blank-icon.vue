<template>
    <!-- キーが無くても地図は出るが、Google が地図に重ねて出す警告だけでは何を直せばよいか分からない。
         文章をそのまま出すと地図が狭くなるので、アイコンにして、触れるか押すと読めるようにする。
         出すかどうかは置く側が決める（共有ページと出力 HTML の閲覧者は設定を開けないので出さない） -->
    <v-btn variant="text" size="small" density="comfortable" icon color="warning"
        class="google_map_api_key_is_blank" :aria-label="i18n.global.t('GOOGLE_MAP_API_KEY_IS_BLANK_MESSAGE')"
        @click="is_open = true">
        <v-icon>mdi-alert-outline</v-icon>
        <!-- open-on-click は使わない。マウスでは乗せた時点で開くので、押すと閉じてしまう -->
        <v-tooltip v-model="is_open" activator="parent" location="bottom" max-width="320" :z-index="3000"
            :text="i18n.global.t('GOOGLE_MAP_API_KEY_IS_BLANK_MESSAGE')" />
    </v-btn>
</template>
<script lang="ts" setup>
import { ref } from 'vue'
import { i18n } from '@/i18n'

const is_open = ref(false)
</script>
