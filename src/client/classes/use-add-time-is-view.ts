import { i18n } from '@/i18n'
import { computed, type Ref, ref } from 'vue'
import { TimeIs } from '@/classes/datas/time-is'
import moment from 'moment'
import { GkillError } from '@/classes/api/gkill-error'
import { AddTimeisRequest } from '@/classes/api/req_res/add-timeis-request'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { EditTimeIsViewProps } from '@/pages/views/edit-time-is-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type { ComponentRef } from '@/classes/component-ref'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { add_tags_to_target, record_added_tag_history } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { Tag } from '@/classes/datas/tag'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { useRequiredFieldMessage } from '@/classes/use-required-field-message'

export function useAddTimeIsView(options: {
    props: EditTimeIsViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── State refs ──
    const is_requested_submit = ref(false)
    const required_field = useRequiredFieldMessage()

    const timeis: Ref<TimeIs> = ref(((): TimeIs => {
        const timeis = new TimeIs()
        timeis.start_time = moment().toDate()
        timeis.end_time = null
        return timeis
    })())
    const timeis_title: Ref<string> = ref(timeis.value.title)
    const timeis_start_date_typed: Ref<Date> = ref(moment(timeis.value.start_time).toDate())
    const timeis_start_date_string: Ref<string> = computed(() => moment(timeis_start_date_typed.value).format("YYYY-MM-DD"))
    const timeis_start_time_string: Ref<string> = ref(moment(timeis.value.start_time).format("HH:mm:ss"))
    const timeis_end_date_typed: Ref<Date | null> = ref(null)
    const timeis_end_date_string: Ref<string> = computed(() => timeis_end_date_typed.value ? moment(timeis_end_date_typed.value).format("YYYY-MM-DD") : "")
    const timeis_end_time_string: Ref<string> = ref("")

    const show_start_time_menu = ref(false)
    const show_end_time_menu = ref(false)

    // ── Computed ──
    const timeis_title_errors = computed(() => required_field.required_errors(timeis_title.value))

    // ── Business logic ──
    function reset(): void {
        timeis_title.value = (timeis.value.title)
        timeis_start_date_string.value = (moment(timeis.value.start_time).format("YYYY-MM-DD"))
        timeis_start_time_string.value = (moment(timeis.value.start_time).format("HH:mm:ss"))
        timeis_end_date_typed.value = null
        timeis_end_time_string.value = ""
        kyou_tags_view.value?.reset()
        required_field.stop_showing()
    }

    function reset_start_date_time(): void {
        timeis_start_date_typed.value = moment(timeis.value.start_time).toDate()
        timeis_start_time_string.value = moment(timeis.value.start_time).format("HH:mm:ss")
    }

    function reset_end_date_time(): void {
        timeis_end_date_typed.value = null
        timeis_end_time_string.value = ""
    }

    function now_to_start_date_time(): void {
        timeis_start_date_typed.value = moment().toDate()
        timeis_start_time_string.value = moment().format("HH:mm:ss")
    }

    function now_to_end_date_time(): void {
        timeis_end_date_typed.value = moment().toDate()
        timeis_end_time_string.value = moment().format("HH:mm:ss")
    }

    async function save(): Promise<void> {
        required_field.begin_showing()
        try {
            is_requested_submit.value = true
            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            if (!timeis.value) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.client_timeis_is_null
                error.error_message = i18n.global.t("CLIENT_TIMEIS_IS_NULL_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 開始日時必須入力チェック
            if (timeis_start_date_string.value === "" || timeis_start_time_string.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.timeis_start_time_is_blank
                error.error_message = i18n.global.t("TIMEIS_START_TIME_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 終了日時 片方だけ入力されていたらエラーチェック
            if (timeis_end_date_string.value === "" || timeis_end_time_string.value === "") {//どっちも入力されていなければOK。nullとして扱う
                if ((timeis_end_date_string.value === "" && timeis_end_time_string.value !== "") ||
                    (timeis_end_date_string.value !== "" && timeis_end_time_string.value === "")) { // 片方入力されていなかったらエラーメッセージ出力
                    const error = new GkillError()
                    error.error_code = GkillErrorCodes.timeis_end_time_is_blank
                    error.error_message = i18n.global.t("TIMEIS_END_TIME_IS_BLANK_MESSAGE")
                    const errors = new Array<GkillError>()
                    errors.push(error)
                    emits('received_errors', errors)
                    return
                }
            }

            // タイトル入力チェック
            if (timeis_title.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.timeis_title_is_blank
                error.error_message = i18n.global.t("TIMEIS_TITLE_IS_BLANK_MESSAGE")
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

            await execute_save(tag_names)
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
            // 確認ダイアログは非モーダルなので、確認中にタグ欄を書き換えられる。取り直す
            await execute_save(kyou_tags_view.value?.get_tag_names() ?? [])
        } finally {
            is_requested_submit.value = false
        }
    }

    async function execute_save(tag_names: Array<string>): Promise<void> {
        try {
            is_requested_submit.value = true

            // 更新後TimeIs情報を用意する
            let end_time: Date | null = null
            if (timeis_end_date_string.value !== "" && timeis_end_time_string.value !== "") {
                end_time = moment(timeis_end_date_string.value + " " + timeis_end_time_string.value).toDate()
            }
            const new_timeis = timeis.value.clone()
            new_timeis.id = props.gkill_api.generate_uuid()
            new_timeis.title = timeis_title.value
            new_timeis.start_time = moment(timeis_start_date_string.value + " " + timeis_start_time_string.value).toDate()
            new_timeis.end_time = end_time
            new_timeis.create_app = "gkill"
            new_timeis.create_device = props.application_config.device
            new_timeis.create_time = new Date(Date.now())
            new_timeis.create_user = props.application_config.user_id
            new_timeis.update_app = "gkill"
            new_timeis.update_device = props.application_config.device
            new_timeis.update_time = new Date(Date.now())
            new_timeis.update_user = props.application_config.user_id

            // 本体・タグ（・通知）を1つの tx に積んで commit_tx で確定する。commit は1つの SQLite
            // トランザクションなので「全部書くか、何も書かないか」になる。tx 中の add_* は応答に
            // Kyou もタグも載せられない（一時リポジトリにしか無い）ので、実体は commit 後に取り直す
            await delete_gkill_kyou_cache(new_timeis.id)
            const messages = new Array<GkillMessage>()
            let added_tags = new Array<Tag>()
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                const req = new AddTimeisRequest()
                req.timeis = new_timeis
                req.tx_id = tx_id
                const res = await props.gkill_api.add_timeis(req)
                if (res.errors && res.errors.length !== 0) {
                    return res.errors
                }
                if (res.messages && res.messages.length !== 0) {
                    messages.push(...res.messages)
                }
                const tag_result = await add_tags_to_target(props.gkill_api, props.application_config, new_timeis.id, tag_names, tx_id)
                added_tags = tag_result.added_tags
                messages.push(...tag_result.messages)
                return tag_result.errors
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

            // 追加した記録は列へ1件だけ挿入されるので、リスト全体の再取得は要求しない。
            // Kyouを取得できなかったときだけ、従来どおり一覧を取り直す
            const added_kyou = await fetch_committed_kyou(props.gkill_api, new_timeis.id)
            if (added_kyou) {
                emits('registered_kyou', added_kyou)
            } else {
                emits('requested_reload_list')
            }
            emits('requested_close_dialog')
            return
        } finally {
            is_requested_submit.value = false
        }
    }

    // ── CRUD relay handlers ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Return ──
    return {
        // Template refs
        kyou_tags_view,
        confirm_unknown_tag_dialog: confirm_unknown_tag.confirm_unknown_tag_dialog,

        // Confirm unknown tag
        unknown_tags: confirm_unknown_tag.unknown_tags,
        cancel_save,
        confirm_save,

        // State
        is_requested_submit,
        timeis_title,
        timeis_start_date_typed,
        timeis_start_time_string,
        timeis_end_date_typed,
        timeis_end_time_string,
        show_start_time_menu,
        show_end_time_menu,

        // Computed
        timeis_title_errors,

        // Methods
        save,
        reset,
        reset_start_date_time,
        reset_end_date_time,
        now_to_start_date_time,
        now_to_end_date_time,

        // Event relay objects
        crudRelayHandlers,
    }
}
