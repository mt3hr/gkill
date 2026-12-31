import { i18n } from '@/i18n'
import { computed, type Ref, ref } from 'vue'
import type { EditLantanaViewProps } from '@/pages/views/edit-lantana-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import moment from 'moment'
import { GkillError } from '@/classes/api/gkill-error'
import { UpdateLantanaRequest } from '@/classes/api/req_res/update-lantana-request'
import type { Kyou } from '@/classes/datas/kyou'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { apply_kyou_tag_changes, record_added_tag_history, type ApplyTagChangesResult } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'

export function useEditLantanaView(options: {
    props: EditLantanaViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const edit_lantana_flowers = ref<ComponentRef | null>(null)
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── State refs ──
    const is_loading = ref(true)
    const is_requested_submit = ref(false)
    const is_busy = computed(() => is_loading.value || is_requested_submit.value)

    const cloned_kyou: Ref<Kyou> = ref(props.kyou.clone())
    const mood: Ref<number> = ref(props.kyou.typed_lantana?.mood ?? 0)
    const related_date_typed: Ref<Date> = ref(moment(props.kyou.related_time).toDate())
    const related_date_string: Ref<string> = computed(() => moment(related_date_typed.value).format("YYYY-MM-DD"))
    const related_time_string: Ref<string> = ref(moment(props.kyou.related_time).format("HH:mm:ss"))
    const show_kyou: Ref<boolean> = ref(false)

    const show_related_time_menu = ref(false)

    // ── Business logic ──
    async function load(): Promise<void> {
        try {
            is_loading.value = true
            cloned_kyou.value = props.kyou.clone()
            await cloned_kyou.value.load_typed_datas()
            mood.value = cloned_kyou.value.typed_lantana ? cloned_kyou.value.typed_lantana!.mood : 0
            related_date_typed.value = moment(cloned_kyou.value.related_time).toDate()
            related_time_string.value = moment(cloned_kyou.value.related_time).format("HH:mm:ss")
        } finally {
            is_loading.value = false
        }
    }

    /**
     * 気分か関連日時が変わっているか。
     *
     * タグだけを足したときにこれが false なら update_lantana は呼ばない。
     * 呼ぶと中身の同じ新しいバージョンが1つ増えてしまう
     */
    async function is_body_changed(): Promise<boolean> {
        const lantana = cloned_kyou.value.typed_lantana
        if (!lantana) {
            return false
        }
        // 履歴の古い行から開いたときは、触っていなくても、その内容で新しいバージョンを作る（前の内容に戻す）
        if (props.kyou.is_past_version) {
            return true
        }
        return !(lantana.mood === await edit_lantana_flowers.value?.get_mood() &&
            moment(lantana.related_time).toDate().getTime() === moment(related_date_string.value + " " + related_time_string.value).toDate().getTime())
    }

    async function save(): Promise<void> {
        try {
            is_requested_submit.value = true
            cloned_kyou.value.abort_controller.abort()
            cloned_kyou.value.abort_controller = new AbortController()

            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            const lantana = cloned_kyou.value.typed_lantana
            if (!lantana) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.client_lantana_is_null
                error.error_message = i18n.global.t("CLIENT_LANTANA_IS_NULL_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 日時必須入力チェック
            if (related_date_string.value === "" || related_time_string.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.lantana_related_time_is_blank
                error.error_message = i18n.global.t("LANTANA_DATE_TIME_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 更新がなかったらエラーメッセージを出力する。
            // 関連日時もこの画面で編集できるので比較に含める（含めないと日時だけ変えても保存できない）。
            // タグだけを足した/外したときもここで止められないよう、タグの変更も更新とみなす
            const has_tag_changes = kyou_tags_view.value?.has_pending_changes() ?? false
            if (!await is_body_changed() && !has_tag_changes) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.lantana_is_no_update
                error.error_message = i18n.global.t("LANTANA_IS_NO_UPDATE_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // タグツリーに無いタグ名なら、保存する前に確認を取る
            const tag_names = kyou_tags_view.value?.get_tag_names() ?? []
            const unknown_tags = confirm_unknown_tag.collect_unknown_tags(tag_names)
            if (unknown_tags.length !== 0) {
                confirm_unknown_tag.open_confirm(unknown_tags)
                return
            }

            await execute_save()
        } finally {
            is_requested_submit.value = false
        }
    }

    function cancel_save(): void {
        confirm_unknown_tag.close_confirm()
    }

    async function confirm_save(): Promise<void> {
        confirm_unknown_tag.close_confirm()
        try {
            is_requested_submit.value = true
            await execute_save()
        } finally {
            is_requested_submit.value = false
        }
    }

    async function execute_save(): Promise<void> {
        try {
            is_requested_submit.value = true
            const lantana = cloned_kyou.value.typed_lantana
            if (!lantana) {
                return
            }

            // 本体の更新とタグの変更を1つの tx に積んで commit_tx で確定する（全部書くか、何も書かないか）。
            // tx 中の update_* は応答に Kyou もタグも載せられないので、実体は commit 後に取り直す
            const body_changed = await is_body_changed()
            const messages = new Array<GkillMessage>()
            // クロージャの中で代入するので、TS の制御フロー解析で型を狭められないよう、オブジェクトに入れて持つ
            const staged: { tag_changes: ApplyTagChangesResult | null } = { tag_changes: null }
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                // 中身が変わったときだけ更新リクエストを追加する（変わっていないのに追加すると中身の同じ新しいバージョンが1つ増える）
                if (body_changed) {
                    const updated_lantana = lantana.clone()
                    // refがnullでも例外にしない。throwするとダイアログが閉じないまま固まる
                    updated_lantana.mood = await edit_lantana_flowers.value?.get_mood() ?? lantana.mood
                    updated_lantana.related_time = moment(related_date_string.value + " " + related_time_string.value).toDate()
                    if (props.kyou.is_past_version) {
                        // 削除されたときのバージョンから戻しても、削除した状態に戻さない
                        updated_lantana.is_deleted = false
                    }
                    updated_lantana.update_app = "gkill"
                    updated_lantana.update_device = props.application_config.device
                    updated_lantana.update_time = new Date(Date.now())
                    updated_lantana.update_user = props.application_config.user_id

                    await delete_gkill_kyou_cache(updated_lantana.id)
                    const req = new UpdateLantanaRequest()
                    req.lantana = updated_lantana
                    req.tx_id = tx_id
                    const res = await props.gkill_api.update_lantana(req)
                    if (res.errors && res.errors.length !== 0) {
                        return res.errors
                    }
                    if (res.messages && res.messages.length !== 0) {
                        messages.push(...res.messages)
                    }
                }

                // 確認ダイアログは非モーダルなので、確認中にタグ欄を書き換えられる。取り直す
                staged.tag_changes = await stage_tag_changes(tx_id)
                messages.push(...staged.tag_changes.messages)
                return staged.tag_changes.errors
            })
            if (!tx.committed) {
                emits('received_errors', tx.errors)
                return
            }
            if (messages.length !== 0) {
                emits('received_messages', messages)
            }
            const committed_tag_changes = staged.tag_changes
            if (committed_tag_changes) {
                record_added_tag_history(props.gkill_api, committed_tag_changes.added_tags.map(added_tag => added_tag.tag))
            }

            if (body_changed) {
                const updated_kyou = await fetch_committed_kyou(props.gkill_api, props.kyou.id)
                if (updated_kyou) {
                    emits('updated_kyou', updated_kyou)
                }
            }
            committed_tag_changes?.added_tags.forEach(added_tag => emits('registered_tag', added_tag))
            committed_tag_changes?.removed_tags.forEach(removed_tag => emits('deleted_tag', removed_tag))

            // タグの変更は updated_kyou を出さないので、これが唯一の反映信号になる
            emits('requested_reload_kyou', props.kyou)
            emits('requested_close_dialog')
            return
        } finally {
            is_requested_submit.value = false
        }
    }

    /** タグ欄で足したもの・外したものを tx に積む。emit は呼び出し元が commit 後に行う */
    async function stage_tag_changes(tx_id: string): Promise<ApplyTagChangesResult> {
        const tags_view = kyou_tags_view.value
        if (!tags_view) {
            return { added_tags: [], removed_tags: [], errors: [], messages: [] }
        }
        return apply_kyou_tag_changes(props.gkill_api, props.application_config, cloned_kyou.value.id,
            tags_view.get_tag_names(), tags_view.get_removed_tags(), tx_id)
    }

    function now_to_related_date_time(): void {
        related_date_typed.value = moment().toDate()
        related_time_string.value = moment().format("HH:mm:ss")
    }

    function reset_related_date_time(): void {
        related_date_typed.value = moment(cloned_kyou.value.related_time).toDate()
        related_time_string.value = moment(cloned_kyou.value.related_time).format("HH:mm:ss")
    }

    function reset(): void {
        mood.value = cloned_kyou.value.typed_lantana ? cloned_kyou.value.typed_lantana.mood : 0
        // 花を押した結果は花の部品の中にだけあり、mood は変わっていない。同じ値を入れ直しても表示は戻らないので、直接戻す
        edit_lantana_flowers.value?.set_mood(mood.value)
        related_date_typed.value = moment(cloned_kyou.value.related_time).toDate()
        related_time_string.value = moment(cloned_kyou.value.related_time).format("HH:mm:ss")
        kyou_tags_view.value?.reset()
    }

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Init calls ──
    load()

    // ── Return ──
    return {
        // Template refs
        edit_lantana_flowers,
        kyou_tags_view,
        confirm_unknown_tag_dialog: confirm_unknown_tag.confirm_unknown_tag_dialog,

        // Confirm unknown tag
        unknown_tags: confirm_unknown_tag.unknown_tags,
        cancel_save,
        confirm_save,

        // State
        is_loading,
        is_requested_submit,
        is_busy,
        cloned_kyou,
        mood,
        related_date_typed,
        related_time_string,
        show_kyou,
        show_related_time_menu,

        // Business logic
        now_to_related_date_time,
        reset_related_date_time,
        reset,
        save,

        // Event relay objects
        crudRelayHandlers,
    }
}

