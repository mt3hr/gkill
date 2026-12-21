import { type Ref, ref } from 'vue'
import { i18n } from '@/i18n'
import { GkillError } from '@/classes/api/gkill-error'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { ReKyou } from '@/classes/datas/re-kyou'
import { AddReKyouRequest } from '@/classes/api/req_res/add-re-kyou-request'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { ConfirmReKyouViewProps } from '@/pages/views/confirm-re-kyou-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import type { ComponentRef } from '@/classes/component-ref'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { add_tags_to_target, record_added_tag_history } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { Tag } from '@/classes/datas/tag'
import { Text } from '@/classes/datas/text'
import { AddTextRequest } from '@/classes/api/req_res/add-text-request'

export function useConfirmReKyouView(options: {
    props: ConfirmReKyouViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── State refs ──
    const is_requested_submit = ref(false)
    const show_kyou: Ref<boolean> = ref(true)
    // リポストに添える一言（任意）。空なら何も足さない。入れたらリポストに付くテキストとして同じ tx で保存する
    const rekyou_comment: Ref<string> = ref("")

    // ── CRUD relay handlers ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Rekyou logic ──
    //
    // idは呼ぶたびに新しく振るので、ガードが無いと連打したぶんだけリポストができる。
    // 何があってもダイアログを閉じるのは use-confirm-delete-kyou-view.ts と同じ理由
    async function rekyou(): Promise<void> {
        if (is_requested_submit.value) {
            return
        }
        // タグツリーに無いタグ名なら、リポストする前に確認を取る。
        // ここでは is_requested_submit を立てない ―― 確認ダイアログを開いたまま
        // ボタンが押せなくなるのを避けるため、実行の直前で立てる
        const tag_names = kyou_tags_view.value?.get_tag_names() ?? []
        const unknown_tags = confirm_unknown_tag.collect_unknown_tags(tag_names)
        if (unknown_tags.length !== 0) {
            confirm_unknown_tag.open_confirm(unknown_tags)
            return
        }
        await execute_rekyou(tag_names)
    }

    function cancel_rekyou(): void {
        confirm_unknown_tag.close_confirm()
    }

    async function confirm_rekyou(): Promise<void> {
        confirm_unknown_tag.close_confirm()
        // 確認ダイアログは非モーダルなので、確認中にタグ欄を書き換えられる。取り直す
        await execute_rekyou(kyou_tags_view.value?.get_tag_names() ?? [])
    }

    async function execute_rekyou(tag_names: Array<string>): Promise<void> {
        if (is_requested_submit.value) {
            return
        }
        is_requested_submit.value = true
        try {
            // rekyou情報を用意する
            const new_rekyou = new ReKyou()
            new_rekyou.id = props.gkill_api.generate_uuid()
            new_rekyou.is_deleted = false
            new_rekyou.target_id = props.kyou.id
            new_rekyou.related_time = new Date(Date.now())
            new_rekyou.create_app = "gkill"
            new_rekyou.create_device = props.application_config.device
            new_rekyou.create_time = new Date(Date.now())
            new_rekyou.create_user = props.application_config.user_id
            new_rekyou.update_app = "gkill"
            new_rekyou.update_device = props.application_config.device
            new_rekyou.update_time = new Date(Date.now())
            new_rekyou.update_user = props.application_config.user_id

            // 本体・タグを1つの tx に積んで commit_tx で確定する（全部書くか、何も書かないか）。
            // tx 中の add_* は応答に Kyou もタグも載せられないので、実体は commit 後に取り直す
            await delete_gkill_kyou_cache(new_rekyou.id)
            const messages = new Array<GkillMessage>()
            let added_tags = new Array<Tag>()
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                const req = new AddReKyouRequest()
                req.rekyou = new_rekyou
                req.tx_id = tx_id
                const res = await props.gkill_api.add_rekyou(req)
                if (res.errors && res.errors.length !== 0) {
                    return res.errors
                }
                if (res.messages && res.messages.length !== 0) {
                    messages.push(...res.messages)
                }
                const tag_result = await add_tags_to_target(props.gkill_api, props.application_config, new_rekyou.id, tag_names, tx_id)
                added_tags = tag_result.added_tags
                messages.push(...tag_result.messages)
                if (tag_result.errors.length !== 0) {
                    return tag_result.errors
                }
                // 一言はタグと同じく、リポスト本体と同じ tx に積む（一覧へ出すのは commit 後。順序の約束はタグと同じ）
                if (rekyou_comment.value.trim() !== "") {
                    const new_text = new Text()
                    new_text.id = props.gkill_api.generate_uuid()
                    new_text.is_deleted = false
                    new_text.target_id = new_rekyou.id
                    new_text.text = rekyou_comment.value
                    new_text.related_time = new_rekyou.related_time
                    new_text.create_app = "gkill"
                    new_text.create_device = props.application_config.device
                    new_text.create_time = new Date(Date.now())
                    new_text.create_user = props.application_config.user_id
                    new_text.update_app = "gkill"
                    new_text.update_device = props.application_config.device
                    new_text.update_time = new Date(Date.now())
                    new_text.update_user = props.application_config.user_id
                    const text_req = new AddTextRequest()
                    text_req.text = new_text
                    text_req.tx_id = tx_id
                    const text_res = await props.gkill_api.add_text(text_req)
                    if (text_res.errors && text_res.errors.length !== 0) {
                        return text_res.errors
                    }
                    if (text_res.messages && text_res.messages.length !== 0) {
                        messages.push(...text_res.messages)
                    }
                }
                return []
            })
            if (!tx.committed) {
                emits('received_errors', tx.errors)
                return
            }
            if (messages.length !== 0) {
                emits('received_messages', messages)
            }
            record_added_tag_history(props.gkill_api, tag_names)

            // タグは registered_kyou より必ず先に emit する（commit 済みなので順序が崩れることはない）。
            // 先に registered_kyou を emit すると、タグで絞り込んだ列が空のタグ列を見て「一致しない」と判定し、
            // エラーも出ないまま行が現れない
            added_tags.forEach(added_tag => emits('registered_tag', added_tag))

            // 他のadd系と同じく、作ったものを一覧へ反映させる。
            // 列へは1件だけ挿入されるので、Kyouを取得できなかったときだけ一覧を取り直す
            const added_kyou = await fetch_committed_kyou(props.gkill_api, new_rekyou.id)
            if (added_kyou) {
                emits('registered_kyou', added_kyou)
            } else {
                emits('requested_reload_list')
            }
        } catch (err: unknown) {
            console.error(err)
            const error = new GkillError()
            error.error_code = GkillErrorCodes.failed_add_rekyou
            error.error_message = i18n.global.t("FAILED_ADD_REKYOU_MESSAGE")
            emits('received_errors', [error])
        } finally {
            is_requested_submit.value = false
            emits('requested_close_dialog')
        }
    }

    // ── Return ──
    return {
        // Template refs
        kyou_tags_view,
        confirm_unknown_tag_dialog: confirm_unknown_tag.confirm_unknown_tag_dialog,

        // Confirm unknown tag
        unknown_tags: confirm_unknown_tag.unknown_tags,
        cancel_rekyou,
        confirm_rekyou,

        // State
        is_requested_submit,
        show_kyou,
        rekyou_comment,

        // Methods
        rekyou,

        // Event relay objects
        crudRelayHandlers,
    }
}

