<template>
    <v-app-bar :height="app_title_bar_height.valueOf()" class="app_bar" app color="app-bar" flat>
        <v-toolbar-title>{{ i18n.global.t("REGISTER_FIRST_ACCOUNT_TITLE") }}</v-toolbar-title>
        <v-spacer />
        <span class="gkill_version">{{ i18n.global.t("VERSION_TITLE") }}: {{ gkill_version }}</span>
        <v-tooltip :text="i18n.global.t('TOOLTIP_HELP')">
            <template v-slot:activator="{ props }">
                <v-btn v-bind="props" icon="mdi-help-circle-outline" @click="help_dialog?.show()" />
            </template>
        </v-tooltip>
    </v-app-bar>
    <v-main class="main">
        <div class="overlay_target">
            <v-overlay v-if="is_preparing" :model-value="true" class="align-center justify-center" persistent contained>
                <v-progress-circular indeterminate color="primary" />
            </v-overlay>
        </div>
        <RegisterFirstAccountView v-show="!is_preparing" :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="new ApplicationConfig()" :gkill_api="gkill_api"
            @received_errors="onReceivedErrors"
            @received_messages="onReceivedMessages"
            @updated_is_preparing="onUpdatedIsPreparing" />
        <HelpDialog screen_name="getting-started" ref="help_dialog" />
        <GkillMessageFeedView />
    </v-main>
</template>

<script lang="ts" setup>
import { ref } from 'vue'
import { i18n } from '@/i18n'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import RegisterFirstAccountView from './views/register-first-account-view.vue'
import HelpDialog from './dialogs/help-dialog.vue'
import { useRegisterFirstAccountPage } from '@/classes/use-register-first-account-page'
import GkillMessageFeedView from './views/gkill-message-feed-view.vue'

const help_dialog = ref<InstanceType<typeof HelpDialog> | null>(null)

const {
    // State
    actual_height,
    app_title_bar_height,
    app_title_bar_height_px,
    gkill_api,
    app_content_height,
    app_content_width,
    gkill_version,
    is_preparing,

    // Event handlers
    onReceivedErrors,
    onReceivedMessages,
    onUpdatedIsPreparing,
} = useRegisterFirstAccountPage()
</script>

<style lang="css" scoped>
.overlay_target {
    z-index: -10000;
    position: absolute;
    min-height: calc(v-bind('app_content_height.toString().concat("px")'));
    min-width: v-bind("is_preparing ? 'calc(100vw)' : '0px'");
}

.main {
    height: calc(100vh - v-bind(app_title_bar_height_px));
    padding-top: v-bind(app_title_bar_height_px);
    top: v-bind(app_title_bar_height_px)
}

.gkill_version {
    font-size: small;
    margin-right: 15px;
    /* 幅が足りないときは、題名より先にこちらを折り返す。min-width は、上のバーに収まる3行までに抑えるため */
    flex-shrink: 10000;
    min-width: 5.5em;
    line-height: 1.1;
    text-align: right;
}

</style>
<style scoped>
:root {
    --actual_height: v-bind(actual_height)
}
</style>