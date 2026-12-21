<template>
    <div class="login_wrap">
        <v-container class="pa-0 ma-0">
            <v-row class="pa-0 ma-0">
                <v-spacer />
                <v-col cols="auto">
                    <div class="welcome">{{ welcome_emoji + i18n.global.t("WELCOME_TITLE") + welcome_emoji }}</div>
                </v-col>
                <v-spacer />
            </v-row>
            <v-row class="pa-0 ma-0 logging_in_row">
                <v-col cols="12">
                    <div v-if="is_logging_in" class="logging_in" role="status">
                        <v-progress-linear indeterminate color="primary" />
                        <div class="logging_in_message">{{ i18n.global.t("LOGGING_IN_MESSAGE") }}</div>
                    </div>
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field id="username" @keydown.enter="try_login(user_id)" name="username"
                        autocomplete="username" :label="i18n.global.t('USER_ID_TITLE')" v-model="user_id"
                        :disabled="is_logging_in" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field id="password" @keydown.enter="try_login(user_id)"
                        name="current-password" autocomplete="current-password" :label="i18n.global.t('PASSWORD_TITLE')"
                        :type="'password'" v-model="password" :disabled="is_logging_in" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-spacer />
                <v-col cols="auto">
                    <v-btn dark class="login_button" color="primary" @click="try_login(user_id)"
                        :loading="is_logging_in" :disabled="is_logging_in">
                        {{ i18n.global.t("LOGIN_TITLE") }}</v-btn>
                </v-col>
            </v-row>
        </v-container>
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import { type LoginViewProps } from './login-view-props'
import type LoginViewEmits from './login-view-emits'
import { useLoginView } from '@/classes/use-login-view'

const props = defineProps<LoginViewProps>()
const emits = defineEmits<LoginViewEmits>()

const {
    // State
    welcome_emoji,
    user_id,
    password,
    is_logging_in,
    app_content_height_px,
    app_content_width_px,

    // Business logic
    try_login,
} = useLoginView({ props, emits })
</script>

<style lang="css" scoped>
.login_wrap {
    height: v-bind(app_content_height_px);
    max-height: v-bind(app_content_height_px);
    min-height: v-bind(app_content_height_px);
    width: v-bind(app_content_width_px);
    max-width: v-bind(app_content_width_px);
    min-width: v-bind(app_content_width_px);
    display: flex;
    justify-content: center;
    /* 高さが足りないときはスクロールさせる。safe が無いと、中央に寄せたぶん上がはみ出して見えなくなる */
    align-items: safe center;
    overflow-x: hidden;
    overflow-y: auto;
}

.welcome {
    font-size: x-large;
}

/* 問い合わせ中の表示の高さを先に取っておく（出たり消えたりで入力欄が上下に動かないように） */
.logging_in_row {
    min-height: 64px;
}

.logging_in_message {
    margin-top: 8px;
    text-align: center;
}
</style>
