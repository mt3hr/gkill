import { i18n } from '@/i18n'
import { computed, ref, type Ref } from 'vue'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { GkillError } from '@/classes/api/gkill-error'
import moment from 'moment'
import { Lantana } from '@/classes/datas/lantana'
import type { AddLantanaViewProps } from '@/pages/views/add-lantana-view-props'
import { AddLantanaRequest } from '@/classes/api/req_res/add-lantana-request'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { ComponentRef } from '@/classes/component-ref'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { add_tags_to_target, record_added_tag_history } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { Tag } from '@/classes/datas/tag'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'

export function useAddLantanaView(options: {
    props: AddLantanaViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const edit_lantana_flowers = ref<ComponentRef | null>(null)
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── State refs ──
    const is_requested_submit = ref(false)

    const lantana: Ref<Lantana> = ref((() => {
        const lantana = new Lantana()
        lantana.related_time = new Date(Date.now())
        return lantana
    })())
    const mood: Ref<number> = ref(lantana.value.mood)
    const related_date_typed: Ref<Date> = ref(moment().toDate())
    const related_date_string: Ref<string> = computed(() => moment(related_date_typed.value).format("YYYY-MM-DD"))
    const related_time_string: Ref<string> = ref(moment().format("HH:mm:ss"))
    const show_related_date_menu = ref(false)
    const show_related_time_menu = ref(false)

    // ── Business logic ──
    async function save(): Promise<void> {
        try {
            is_requested_submit.value = true
            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            if (!lantana.value) {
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
            // ここはタグの有無で緩めない —— 気分を動かしていないLantanaは記録として意味を持たないので、
            // タグだけ書いても「気分が更新されていません」で止めるのが正しい
            if (lantana.value.mood === await edit_lantana_flowers.value?.get_mood()) {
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

            // 追加するLantana情報を用意する
            const new_lantana = lantana.value.clone()
            new_lantana.id = props.gkill_api.generate_uuid()
            // refがnullでも例外にしない。throwするとダイアログが閉じないまま固まる
            new_lantana.mood = await edit_lantana_flowers.value?.get_mood() ?? lantana.value.mood
            new_lantana.related_time = moment(related_date_string.value + " " + related_time_string.value).toDate()
            new_lantana.create_app = "gkill"
            new_lantana.create_device = props.application_config.device
            new_lantana.create_time = new Date(Date.now())
            new_lantana.create_user = props.application_config.user_id
            new_lantana.update_app = "gkill"
            new_lantana.update_device = props.application_config.device
            new_lantana.update_time = new Date(Date.now())
            new_lantana.update_user = props.application_config.user_id

            // 本体・タグ（・通知）を1つの tx に積んで commit_tx で確定する。commit は1つの SQLite
            // トランザクションなので「全部書くか、何も書かないか」になる。tx 中の add_* は応答に
            // Kyou もタグも載せられない（一時リポジトリにしか無い）ので、実体は commit 後に取り直す
            await delete_gkill_kyou_cache(new_lantana.id)
            const messages = new Array<GkillMessage>()
            let added_tags = new Array<Tag>()
            const tx = await run_in_tx(props.gkill_api, async (tx_id) => {
                const req = new AddLantanaRequest()
                req.lantana = new_lantana
                req.tx_id = tx_id
                const res = await props.gkill_api.add_lantana(req)
                if (res.errors && res.errors.length !== 0) {
                    return res.errors
                }
                if (res.messages && res.messages.length !== 0) {
                    messages.push(...res.messages)
                }
                const tag_result = await add_tags_to_target(props.gkill_api, props.application_config, new_lantana.id, tag_names, tx_id)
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
            const added_kyou = await fetch_committed_kyou(props.gkill_api, new_lantana.id)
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

    function reset_related_date_time(): void {
        related_date_typed.value = moment(lantana.value.related_time).toDate()
        related_time_string.value = moment(lantana.value.related_time).format("HH:mm:ss")
    }

    function now_to_related_date_time(): void {
        related_date_typed.value = moment().toDate()
        related_time_string.value = moment().format("HH:mm:ss")
    }

    function reset(): void {
        mood.value = lantana.value.mood
        // 花を押した結果は花の部品の中にだけあり、mood は変わっていない。同じ値を入れ直しても表示は戻らないので、直接戻す
        edit_lantana_flowers.value?.set_mood(mood.value)
        related_date_typed.value = moment().toDate()
        related_time_string.value = moment().format("HH:mm:ss")
        kyou_tags_view.value?.reset()
    }

    // ── CRUD relay handlers ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Template event handlers ──
    function onCloseDateMenu(): void {
        show_related_date_menu.value = false
    }

    function onCloseTimeMenu(): void {
        show_related_time_menu.value = false
    }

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
        is_requested_submit,
        mood,
        related_date_typed,
        related_date_string,
        related_time_string,
        show_related_date_menu,
        show_related_time_menu,

        // Business logic
        save,
        reset_related_date_time,
        now_to_related_date_time,
        reset,

        // Template event handlers
        onCloseDateMenu,
        onCloseTimeMenu,

        // Event relay objects
        crudRelayHandlers,
    }
}
