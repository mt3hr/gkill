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
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <div class="welcome_message">{{ i18n.global.t("WELCOME_MESSAGE") }}</div>
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field id="username" :label="i18n.global.t('USER_ID_TITLE')" v-model="user_id" :error-messages="field_errors.user_id"
                        name="new-username" autocomplete="new-username"
                        :readonly="REGISTER_STATUS.added_account <= register_state" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field id="password" :label="i18n.global.t('PASSWORD_TITLE')" :type="'password'"
                        v-model="password" :error-messages="field_errors.password" name="new-password" autocomplete="new-password"
                        :readonly="REGISTER_STATUS.reseted_account_password <= register_state" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field :label="i18n.global.t('PASSWORD_RETYPE_TITLE')" :type="'password'"
                        name="retype-password" autocomplete="retype-password" v-model="password_retype" :error-messages="field_errors.password_retype"
                        :readonly="REGISTER_STATUS.reseted_account_password <= register_state" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field :label="i18n.global.t('ADMIN_PASSWORD_TITLE')" :type="'password'"
                        :hint="i18n.global.t('ADMIN_PASSWORD_HINT')" persistent-hint
                        v-model="admin_password" :error-messages="field_errors.admin_password" :readonly="REGISTER_STATUS.reseted_admin_password <= register_state" />
                </v-col>
            </v-row>
            <v-row class="pa-0 ma-0">
                <v-col cols="12">
                    <v-text-field :label="i18n.global.t('ADMIN_PASSWORD_RETYPE_TITLE')" :type="'password'"
                        v-model="admin_password_retype" :error-messages="field_errors.admin_password_retype"
                        :readonly="REGISTER_STATUS.reseted_admin_password <= register_state" />
                </v-col>
            </v-row>
            <!-- 入力欄の並び（input の 0〜4 番目）を E2E が使うので、チェック欄はパスワード欄の後ろに置く -->
            <v-row v-if="can_allow_passwordless_local_login" class="pa-0 ma-0">
                <v-col cols="12" class="py-0">
                    <v-checkbox id="allow_passwordless_local_login" v-model="allow_passwordless_local_login"
                        :label="i18n.global.t('ALLOW_PASSWORDLESS_LOCAL_LOGIN_TITLE')"
                        :hint="i18n.global.t('REGISTER_PASSWORDLESS_LOCAL_LOGIN_HINT')" persistent-hint
                        :disabled="REGISTER_STATUS.none !== register_state" />
                </v-col>
            </v-row>

            <v-row class="pa-0 ma-0">
                <v-spacer />
                <v-col cols="auto">
                    <v-btn dark class="login_button" color="primary" @click="try_register_account()"
                        :disabled="is_submiting">
                        {{ i18n.global.t("REGISTER_ACCOUNT_TITLE") }}
                    </v-btn>
                </v-col>
            </v-row>
        </v-container>
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'

import type { RegisterFirstAccountViewProps } from './register-first-account-view-props'
import type { RegisterFirstAccountViewEmits } from './register-first-account-view-emits'
import { useRegisterFirstAccountView } from '@/classes/use-register-first-account-view'

const props = defineProps<RegisterFirstAccountViewProps>()
const emits = defineEmits<RegisterFirstAccountViewEmits>()

const {
    // State
    welcome_emoji,
    user_id,
    password,
    password_retype,
    admin_password,
    admin_password_retype,
    register_state,
    is_submiting,
    field_errors,
    can_allow_passwordless_local_login,
    allow_passwordless_local_login,

    // Computed
    app_content_height_px,
    app_content_width_px,

    // Constants
    RegisterStatus: REGISTER_STATUS,

    // Business logic
    try_register_account,
} = useRegisterFirstAccountView({ props, emits })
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
</style>
