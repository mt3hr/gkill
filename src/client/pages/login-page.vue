<template>
    <v-app-bar :height="app_title_bar_height.valueOf()" class="app_bar" app color="app-bar" flat>
        <!-- ログイン済みか確かめる間と、ログインしてから画面が移るまでは、アプリの名前だけを出す -->
        <v-toolbar-title v-if="is_loading">gkill</v-toolbar-title>
        <template v-else>
            <v-toolbar-title>{{ i18n.global.t("LOGIN_TITLE") }}</v-toolbar-title>
            <v-spacer />
            <span class="gkill_version">{{ i18n.global.t("VERSION_TITLE") }}: {{ gkill_version }}</span>
            <v-tooltip :text="i18n.global.t('TOOLTIP_HELP')">
                <template v-slot:activator="{ props }">
                    <v-btn v-bind="props" icon="mdi-help-circle-outline" @click="help_dialog?.show()" />
                </template>
            </v-tooltip>
        </template>
    </v-app-bar>
    <v-main class="main">
        <div class="overlay_target">
            <v-overlay v-if="is_loading" :model-value="true" class="align-center justify-center" persistent contained>
                <v-progress-circular indeterminate color="primary" />
            </v-overlay>
        </div>
        <!-- ログイン済みかどうかは LoginView が確かめる。v-if にすると確かめる処理ごと動かなくなるので v-show で隠す -->
        <LoginView v-show="!is_loading" :key="login_view_key" :gkill_api="gkill_api" :app_content_height="app_content_height"
            :app_content_width="app_content_width"
            @received_errors="onReceivedErrors"
            @received_messages="onReceivedMessages"
            @successed_login="onSuccessedLogin"
            @requested_show_login_view="onRequestedShowLoginView" />
        <HelpDialog screen_name="login" ref="help_dialog" />
        <GkillMessageFeedView />
    </v-main>
</template>

<script lang="ts" setup>
import { ref } from 'vue'
import { i18n } from '@/i18n'
import LoginView from './views/login-view.vue'
import HelpDialog from './dialogs/help-dialog.vue'
import { useLoginPage } from '@/classes/use-login-page'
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
    is_loading,
    login_view_key,

    // Event handlers
    onReceivedErrors,
    onReceivedMessages,
    onSuccessedLogin,
    onRequestedShowLoginView,
} = useLoginPage()
</script>

<style lang="css" scoped>
.overlay_target {
    z-index: -10000;
    position: absolute;
    min-height: calc(v-bind('app_content_height.toString().concat("px")'));
    min-width: v-bind("is_loading == true ? 'calc(100vw)' : '0px'");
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

.gkill_context_menu_list {
    max-height: 70vh;
    overflow-y: scroll;
}
</style>
<style scoped>
:root {
    --actual_height: v-bind(actual_height)
}
</style>
