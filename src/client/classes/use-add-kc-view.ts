import { i18n } from '@/i18n'
import { computed, type Ref, ref } from 'vue'
import type { EditKCViewProps } from '@/pages/views/edit-kc-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { KC } from '@/classes/datas/kc'
import moment from 'moment'
import { GkillError } from '@/classes/api/gkill-error'
import { AddKCRequest } from '@/classes/api/req_res/add-kc-request'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { ComponentRef } from '@/classes/component-ref'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { add_tags_to_target, record_added_tag_history } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { Tag } from '@/classes/datas/tag'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { parse_kc_num_value } from '@/classes/kc-num-value'
import { useRequiredFieldMessage } from '@/classes/use-required-field-message'

export function useAddKCView(options: {
    props: EditKCViewProps,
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

    const kc: Ref<KC> = ref(((): KC => {
        const kc = new KC()
        kc.related_time = moment().toDate()
        return kc
    })())
    const title: Ref<string> = ref(kc.value.title)
    // 最初は空にする。0 を入れておくと、消さずに打ったときに `064.2` のようになる
    const num_value: Ref<number | string> = ref("")
    const related_date_typed: Ref<Date> = ref(moment(kc.value.related_time).toDate())
    const related_date_string: Ref<string> = computed(() => moment(related_date_typed.value).format("YYYY-MM-DD"))
    const related_time_string: Ref<string> = ref(moment(kc.value.related_time).format("HH:mm:ss"))

    const show_related_time_menu = ref(false)

    // ── Computed ──
    const title_errors = computed(() => required_field.required_errors(title.value))
    const num_value_errors = computed(() => required_field.field_errors(parse_kc_num_value(num_value.value) === null ? "KC_NUM_VALUE_IS_BLANK_MESSAGE" : ""))

    // ── Business logic ──
    function reset(): void {
        title.value = (kc.value.title)
        num_value.value = ""
        related_date_typed.value = (moment(kc.value.related_time).toDate())
        related_time_string.value = (moment(kc.value.related_time).format("HH:mm:ss"))
        kyou_tags_view.value?.reset()
        required_field.stop_showing()
    }

    function reset_related_date_time(): void {
        related_date_typed.value = moment(kc.value.related_time).toDate()
        related_time_string.value = moment(kc.value.related_time).format("HH:mm:ss")
    }

    function now_to_related_date_time(): void {
        related_date_typed.value = moment().toDate()
        related_time_string.value = moment().format("HH:mm:ss")
    }

    async function save(): Promise<void> {
        required_field.begin_showing()
        try {
            is_requested_submit.value = true
            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            if (!kc.value) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.client_kc_is_null
                error.error_message = i18n.global.t("CLIENT_KC_IS_NULL_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 日時必須入力チェック
            if (related_date_string.value === "" || related_time_string.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.kc_related_time_is_blank
                error.error_message = i18n.global.t("KC_RELATED_TIME_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // タイトル入力チェック
            if (title.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.kc_title_is_blank
                error.error_message = i18n.global.t("KC_TITLE_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 数値入力チェック
            if (parse_kc_num_value(num_value.value) === null) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.kc_num_value_is_blank
                error.error_message = i18n.global.t("KC_NUM_VALUE_IS_BLANK_MESSAGE")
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

            // 確認ダイアログは非モーダルなので、確認中に数値欄を書き換えられる。送る値はここで読み直す
            const parsed_num_value = parse_kc_num_value(num_value.value)
            if (parsed_num_value === null) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.kc_num_value_is_blank
                error.error_message = i18n.global.t("KC_NUM_VALUE_IS_BLANK_MESSAGE")
                emits('received_errors', [error])
                return
            }

            // 更新後KC情報を用意する
            const new_kc = new KC()
            new_kc.id = props.gkill_api.generate_uuid()
            new_kc.title = title.value
            new_kc.num_value = parsed_num_value
            new_kc.related_time = moment(related_date_string.value + " " + related_time_string.value).toDate()
            new_kc.create_app = "gkill"
            new_kc.create_device = props.application_config.device
            new_kc.create_time = new Date(Date.now())
            new_kc.create_user = props.application_config.user_id
            new_kc.update_app = "gkill"
            new_kc.update_device = props.application_config.device
            new_kc.update_time = new Date(Date.now())
            new_kc.update_user = props.application_config.user_id

            // 本体・タグ（・通知）を1つの tx に積んで commit_tx で確定する。commit は1つの SQLite
            // トランザクションなので「全部書くか、何も書かないか」になる。tx 中の add_* は応答に
            // Kyou もタグも載せられない（一時リポジトリにしか無い）ので、実体は commit 後に取り直す
            await delete_gkill_kyou_cache(new_kc.id)
            const messages = new Array<GkillMessage>()
            let added_tags = new Array<Tag>()
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                const req = new AddKCRequest()
                req.kc = new_kc
                req.tx_id = tx_id
                const res = await props.gkill_api.add_kc(req)
                if (res.errors && res.errors.length !== 0) {
                    return res.errors
                }
                if (res.messages && res.messages.length !== 0) {
                    messages.push(...res.messages)
                }
                const tag_result = await add_tags_to_target(props.gkill_api, props.application_config, new_kc.id, tag_names, tx_id)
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
            const added_kyou = await fetch_committed_kyou(props.gkill_api, new_kc.id)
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

    function onUpdateRelatedTimeMenu(value: boolean): void {
        show_related_time_menu.value = value
    }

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
        kc,
        title,
        num_value,
        related_date_typed,
        related_time_string,
        show_related_time_menu,

        // Computed
        title_errors,
        num_value_errors,

        // Business logic
        reset,
        reset_related_date_time,
        now_to_related_date_time,
        save,

        // Template event handlers
        onUpdateRelatedTimeMenu,

        // Event relay objects
        crudRelayHandlers,
    }
}
