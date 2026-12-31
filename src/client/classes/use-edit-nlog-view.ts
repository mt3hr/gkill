import { i18n } from '@/i18n'
import { computed, type Ref, ref } from 'vue'
import { GkillError } from '@/classes/api/gkill-error'
import moment from 'moment'
import { UpdateNlogRequest } from '@/classes/api/req_res/update-nlog-request'
import type { EditNlogViewProps } from '@/pages/views/edit-nlog-view-props'
import type { Kyou } from '@/classes/datas/kyou'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { useRequiredFieldMessage } from '@/classes/use-required-field-message'
import type { ComponentRef } from '@/classes/component-ref'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { apply_kyou_tag_changes, record_added_tag_history, type ApplyTagChangesResult } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { parse_nlog_amount, split_nlog_amount, type NlogAmountParseResult, type NlogKind } from '@/classes/nlog-amount'

export function useEditNlogView(options: {
    props: EditNlogViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── Required field messages ──
    const required_field = useRequiredFieldMessage()

    // ── State refs ──
    const is_loading = ref(true)
    const is_requested_submit = ref(false)
    const is_busy = computed(() => is_loading.value || is_requested_submit.value)
    const cloned_kyou: Ref<Kyou> = ref(props.kyou.clone())
    const nlog_title_value: Ref<string> = ref(cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.title : "")
    // v-text-field（type="number"）は書き換えると文字列を返す。送る値は parse_nlog_amount で数値に直す
    // 欄には符号の無い金額を出し、使ったお金か入ったお金かは nlog_kind で選ぶ
    const saved_amount = split_nlog_amount(cloned_kyou.value.typed_nlog?.amount ?? 0)
    const nlog_amount_value: Ref<number | string> = ref(saved_amount.absolute_amount)
    const nlog_kind: Ref<NlogKind> = ref(saved_amount.kind)
    const nlog_shop_value: Ref<string> = ref(cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.shop : "")
    const related_date_typed: Ref<Date> = ref(moment(cloned_kyou.value.related_time).toDate())
    const related_date_string: Ref<string> = computed(() => moment(related_date_typed.value).format("YYYY-MM-DD"))
    const related_time_string: Ref<string> = ref(moment(cloned_kyou.value.related_time).format("HH:mm:ss"))
    const show_kyou: Ref<boolean> = ref(false)
    const show_related_time_menu = ref(false)

    // ── Computed ──
    // 欄の下に出すエラー。判定は save() の入力チェックと同じ
    const shop_errors = computed(() => required_field.required_errors(nlog_shop_value.value))
    const title_errors = computed(() => required_field.required_errors(nlog_title_value.value))
    const amount_errors = computed(() => {
        const amount = parse_nlog_amount(nlog_amount_value.value, nlog_kind.value)
        return required_field.field_errors(amount.ok ? "" : amount.message_key)
    })

    // ── CRUD relay handlers ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Business logic ──
    function reset_amount(): void {
        const saved_amount = split_nlog_amount(cloned_kyou.value.typed_nlog?.amount ?? 0)
        nlog_amount_value.value = saved_amount.absolute_amount
        nlog_kind.value = saved_amount.kind
    }

    async function load(): Promise<void> {
        try {
            is_loading.value = true
            cloned_kyou.value = props.kyou.clone()
            await cloned_kyou.value.load_typed_datas()
            nlog_title_value.value = cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.title : ""
            reset_amount()
            nlog_shop_value.value = cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.shop : ""
            related_date_typed.value = moment(cloned_kyou.value.related_time).toDate()
            related_time_string.value = moment(cloned_kyou.value.related_time).format("HH:mm:ss")
        } finally {
            is_loading.value = false
        }
    }

    /**
     * Nlogの中身か関連日時が変わっているか。
     *
     * タグだけを足したときにこれが false なら update_nlog は呼ばない。
     * 呼ぶと中身の同じ新しいバージョンが1つ増えてしまう
     */
    function is_body_changed(): boolean {
        const nlog = cloned_kyou.value.typed_nlog
        if (!nlog) {
            return false
        }
        // 履歴の古い行から開いたときは、触っていなくても、その内容で新しいバージョンを作る（前の内容に戻す）
        if (props.kyou.is_past_version) {
            return true
        }
        const amount = parse_nlog_amount(nlog_amount_value.value, nlog_kind.value)
        return !(amount.ok && amount.amount === nlog.amount &&
            nlog_shop_value.value === nlog.shop &&
            nlog_title_value.value === nlog.title &&
            moment(related_date_string.value + " " + related_time_string.value).toDate().getTime() === moment(nlog.related_time).toDate().getTime())
    }

    /**
     * 金額欄の入力チェック。不正ならエラーを返す。
     *
     * 以前は `Number.isNaN` だけを見ていたが、欄の値は文字列なので空欄も小数も見逃され、
     * 文字列のままサーバへ送られて書き込みで失敗していた
     */
    function validate_amount(): GkillError | null {
        const amount = parse_nlog_amount(nlog_amount_value.value, nlog_kind.value)
        return amount.ok ? null : make_amount_error(amount)
    }

    function make_amount_error(amount: Extract<NlogAmountParseResult, { ok: false }>): GkillError {
        const error = new GkillError()
        error.error_code = amount.error_code
        error.error_message = i18n.global.t(amount.message_key)
        return error
    }

    async function save(): Promise<void> {
        required_field.begin_showing()
        try {
            is_requested_submit.value = true
            cloned_kyou.value.abort_controller.abort()
            cloned_kyou.value.abort_controller = new AbortController()

            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            const nlog = cloned_kyou.value.typed_nlog
            if (!nlog) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.client_nlog_is_null
                error.error_message = i18n.global.t("CLIENT_NLOG_IS_NULL_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 日時必須入力チェック
            if (related_date_string.value === "" || related_time_string.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.nlog_related_time_is_blank
                error.error_message = i18n.global.t("NLOG_DATE_TIME_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 金額入力チェック。空・小数はここで止める（サーバの書き込みは金額を整数でしか受け付けない）
            const amount_error = validate_amount()
            if (amount_error !== null) {
                emits('received_errors', [amount_error])
                return
            }

            // 店名入力チェック
            if (nlog_shop_value.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.nlog_shop_name_is_blank
                error.error_message = i18n.global.t("NLOG_SHOP_NAME_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // タイトル入力チェック
            if (nlog_title_value.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.nlog_title_is_blank
                error.error_message = i18n.global.t("NLOG_TITLE_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 更新がなかったらエラーメッセージを出力する。
            // タグだけを足した/外したときもここで止められないよう、タグの変更も更新とみなす
            const has_tag_changes = kyou_tags_view.value?.has_pending_changes() ?? false
            if (!is_body_changed() && !has_tag_changes) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.nlog_is_no_update
                error.error_message = i18n.global.t("NLOG_IS_NO_UPDATE_MESSAGE")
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
            const nlog = cloned_kyou.value.typed_nlog
            if (!nlog) {
                return
            }
            // 未知タグの確認ダイアログは非モーダルなので、確認している間に金額を書き換えられる。
            // 確認から来た保存でも小数を送らないよう、ここでも確かめ直し、送るのは整数に直した値にする
            const amount = parse_nlog_amount(nlog_amount_value.value, nlog_kind.value)
            if (!amount.ok) {
                emits('received_errors', [make_amount_error(amount)])
                return
            }

            // 本体の更新とタグの変更を1つの tx に積んで commit_tx で確定する（全部書くか、何も書かないか）。
            // tx 中の update_* は応答に Kyou もタグも載せられないので、実体は commit 後に取り直す
            const body_changed = is_body_changed()
            const messages = new Array<GkillMessage>()
            // クロージャの中で代入するので、TS の制御フロー解析で型を狭められないよう、オブジェクトに入れて持つ
            const staged: { tag_changes: ApplyTagChangesResult | null } = { tag_changes: null }
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                // 中身が変わったときだけ更新リクエストを追加する（変わっていないのに追加すると中身の同じ新しいバージョンが1つ増える）
                if (body_changed) {
                    const updated_nlog = nlog.clone()
                    updated_nlog.amount = amount.amount
                    updated_nlog.shop = nlog_shop_value.value
                    updated_nlog.title = nlog_title_value.value
                    updated_nlog.related_time = moment(related_date_string.value + " " + related_time_string.value).toDate()
                    if (props.kyou.is_past_version) {
                        // 削除されたときのバージョンから戻しても、削除した状態に戻さない
                        updated_nlog.is_deleted = false
                    }
                    updated_nlog.update_app = "gkill"
                    updated_nlog.update_device = props.application_config.device
                    updated_nlog.update_time = new Date(Date.now())
                    updated_nlog.update_user = props.application_config.user_id

                    await delete_gkill_kyou_cache(updated_nlog.id)
                    const req = new UpdateNlogRequest()
                    req.nlog = updated_nlog
                    req.tx_id = tx_id
                    const res = await props.gkill_api.update_nlog(req)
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
        required_field.stop_showing()
        nlog_title_value.value = cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.title : ""
        reset_amount()
        nlog_shop_value.value = cloned_kyou.value.typed_nlog ? cloned_kyou.value.typed_nlog.shop : ""
        related_date_typed.value = moment(cloned_kyou.value.related_time).toDate()
        related_time_string.value = moment(cloned_kyou.value.related_time).format("HH:mm:ss")
        kyou_tags_view.value?.reset()
    }

    // ── Initialize ──
    load()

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
        is_loading,
        is_requested_submit,
        is_busy,
        cloned_kyou,
        nlog_title_value,
        nlog_amount_value,
        nlog_kind,
        nlog_shop_value,
        related_date_typed,
        related_time_string,
        show_kyou,
        show_related_time_menu,
        shop_errors,
        title_errors,
        amount_errors,

        // Methods
        save,
        reset,
        now_to_related_date_time,
        reset_related_date_time,

        // Event relay objects
        crudRelayHandlers,
    }
}

