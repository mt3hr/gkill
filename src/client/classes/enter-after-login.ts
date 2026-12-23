'use strict'

import { i18n } from '@/i18n'
import router from '@/router'
import { GkillAPI } from '@/classes/api/gkill-api'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { GetApplicationConfigRequest } from '@/classes/api/req_res/get-application-config-request'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'

/**
 * ログイン・登録ができてから画面が移るまでに出す「準備中」の通知（ログイン画面と初回登録画面が使う）。
 * 移るまで数秒かかることがあり、何も言わないと、できたのに画面が変わらないように見える
 */
export function build_now_preparing_messages(): Array<GkillMessage> {
    const message = new GkillMessage()
    message.message_code = GkillMessageCodes.now_preparing
    message.message = i18n.global.t('NOW_PREPARING_MESSAGE')
    message.level = 'info'
    return [message]
}

/**
 * ログインで受け取ったセッションを保存し、その利用者の「起動時の画面」へ移る（ログイン画面と初回登録画面が使う）。
 *
 * デフォルト画面の Cookie は設定（ApplicationConfig）を取得したときにしか書かれないので、
 * そのブラウザで初めてログインしたときは設定に関係なく rykv へ移動していた。
 * 新しいアカウントとサンプルは記録ビューから始める（ADR-0423）ので、ここで1回取得して Cookie を書く。
 * 失敗しても止めない（これまでどおり Cookie の値、無ければ rykv へ進む）
 */
export async function enter_after_login(session_id: string): Promise<void> {
    const gkill_api = GkillAPI.get_instance()
    gkill_api.set_session_id(session_id)
    try {
        const req = new GetApplicationConfigRequest()
        req.force_reget = true
        await gkill_api.get_application_config(req)
    } catch (err: unknown) {
        console.warn('[login] failed to get application config before navigating to the default page:', err)
    }
    await reset_dialog_history()
    await router.replace('/' + gkill_api.get_default_page_from_cookie())
}
