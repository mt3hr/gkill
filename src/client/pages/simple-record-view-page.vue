<template>
    <div>
        <SimpleRecordView :app_content_height="app_content_height" :app_content_width="app_content_width"
            :app_title_bar_height="app_title_bar_height" :application_config="application_config"
            :gkill_api="gkill_api" :application_config_load_failed="application_config_load_failed"
            v-on="simpleRecordViewPageHandlers" />
        <!-- シンプル表示の設定画面（ADR-0423）。詳細表示への切り替えはここから -->
        <SimpleApplicationConfigDialog :application_config="application_config" :gkill_api="gkill_api"
            :app_content_height="app_content_height" :app_content_width="app_content_width"
            @received_errors="(...errors: unknown[]) => write_errors(errors[0] as Array<GkillError>)"
            @received_messages="(...msgs: unknown[]) => write_messages(msgs[0] as Array<GkillMessage>)"
            @requested_reload_application_config="load_application_config" ref="application_config_dialog" />
        <TutorialDialog :application_config="application_config" :gkill_api="gkill_api"
            ref="tutorial_dialog" />
        <GkillMessageFeedView />
    </div>
</template>

<script lang="ts" setup>
import { ref } from 'vue'
import { useTutorialOnStartup } from '@/classes/use-tutorial-on-startup'
import SimpleRecordView from './views/simple-record-view.vue'
import SimpleApplicationConfigDialog from './dialogs/simple-application-config-dialog.vue'
import TutorialDialog from './dialogs/tutorial-dialog.vue'
import GkillMessageFeedView from './views/gkill-message-feed-view.vue'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { useSimpleRecordViewPage } from '@/classes/use-simple-record-view-page'

const tutorial_dialog = ref<InstanceType<typeof TutorialDialog> | null>(null)

const {
    // Template refs
    application_config_dialog,

    // State
    actual_height,
    app_title_bar_height,
    gkill_api,
    application_config,
    application_config_load_failed,
    app_content_height,
    app_content_width,

    // Methods
    write_errors,
    write_messages,
    load_application_config,

    // CRUD relay
    simpleRecordViewPageHandlers,
} = useSimpleRecordViewPage()

useTutorialOnStartup(application_config, tutorial_dialog)
</script>
<style scoped>
:root {
    --actual_height: v-bind(actual_height)
}
</style>
