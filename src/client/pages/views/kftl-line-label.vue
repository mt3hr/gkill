<template>
    <div class="line_label" v-for="row, index in line_label_data.lines" :key="index" :style="style">
        <p v-if="index === 0" :title="line_label_data.label">
            {{ line_label_data.label }}
        </p>
    </div>
</template>
<script setup lang="ts">
import type { KFTLLineLabelProps } from './kftl-line-label-props'

defineProps<KFTLLineLabelProps>()
</script>
<style scoped>
.line_label {
    height: 24px;
    font-size: 1em;
    line-height: 24px;
}

/* 列の幅は決まっている（use-kftl-view.ts の line_label_width）。長いラベル（ドイツ語の「Geschäftsname」など）を折り返すと
   次の行のラベルに重なって読めなくなるので、1行に収めて末尾を「…」にする（全体は title で出す） */
.line_label p {
    margin: 0;
    padding: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>