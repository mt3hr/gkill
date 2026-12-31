import { i18n } from '@/i18n'
import { fill_mi_schedule_time } from './mi-schedule-date-time'
import { computed, type Ref, ref } from 'vue'
import type { EditMiViewProps } from '@/pages/views/edit-mi-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import moment from 'moment'
import { GetMiBoardRequest } from '@/classes/api/req_res/get-mi-board-request'
import { GkillError } from '@/classes/api/gkill-error'
import { UpdateMiRequest } from '@/classes/api/req_res/update-mi-request'
import type { Kyou } from '@/classes/datas/kyou'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { useConfirmUnknownMiBoard } from '@/classes/use-confirm-unknown-mi-board'
import { useConfirmUnknownTag } from '@/classes/use-confirm-unknown-tag'
import { apply_kyou_tag_changes, record_added_tag_history, type ApplyTagChangesResult } from '@/classes/kyou-tags'
import { fetch_committed_kyou, run_in_tx } from '@/classes/gkill-tx'
import { sort_mi_board_names_by_config_order } from '@/classes/mi-board-names'

export function useEditMiView(options: {
    props: EditMiViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const new_board_name_dialog = ref<ComponentRef | null>(null)
    const kyou_tags_view = ref<ComponentRef | null>(null)

    // ── Confirm unknown mi board ──
    const confirm_unknown_mi_board = useConfirmUnknownMiBoard({ application_config: () => props.application_config })

    // ── Confirm unknown tag ──
    const confirm_unknown_tag = useConfirmUnknownTag({ application_config: () => props.application_config })

    // ── State refs ──
    const is_loading = ref(true)
    const is_requested_submit = ref(false)
    const is_busy = computed(() => is_loading.value || is_requested_submit.value)

    const cloned_kyou: Ref<Kyou> = ref(props.kyou.clone())
    const show_kyou: Ref<boolean> = ref(false)
    // APIが返したままのボード名一覧。表示順は mi_board_names（設定順に並べ替えたcomputed）を使う
    const mi_board_names_source: Ref<Array<string>> = ref(props.application_config.mi_default_board !== "" ? [props.application_config.mi_default_board] : [])
    // ボードの並び順は ApplicationConfig（設定のボード構成の「上へ / 下へ」）に従う。
    // get_mi_board_list はマップ反復順で返すので、そのまま渡すと呼ぶたびに並びが変わる。
    // このコンポーザブルには application_config の watch が無いが、computed なので
    // ボードツリーが差し替われば並びもそのまま変わる
    const mi_board_names = computed(() => sort_mi_board_names_by_config_order(mi_board_names_source.value, props.application_config.mi_board_struct))

    const mi_title: Ref<string> = ref(cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.title : "")
    const mi_board_name: Ref<string> = ref(cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.board_name : "")
    const mi_estimate_start_date_typed: Ref<Date | null> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).toDate() : null)
    const mi_estimate_start_date_string: Ref<string> = computed(() => mi_estimate_start_date_typed.value ? moment(mi_estimate_start_date_typed.value).format("YYYY-MM-DD") : "")
    const mi_estimate_start_time_string: Ref<string> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).format("HH:mm:ss") : "")
    const mi_estimate_end_date_typed: Ref<Date | null> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).toDate() : null)
    const mi_estimate_end_date_string: Ref<string> = computed(() => mi_estimate_end_date_typed.value ? moment(mi_estimate_end_date_typed.value).format("YYYY-MM-DD") : "")
    const mi_estimate_end_time_string: Ref<string> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).format("HH:mm:ss") : "")
    const mi_limit_date_typed: Ref<Date | null> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).toDate() : null)
    const mi_limit_date_string: Ref<string> = computed(() => mi_limit_date_typed.value ? moment(mi_limit_date_typed.value).format("YYYY-MM-DD") : "")
    const mi_limit_time_string: Ref<string> = ref(cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).format("HH:mm:ss") : "")

    const show_start_time_menu = ref(false)
    const show_end_time_menu = ref(false)
    const show_limit_time_menu = ref(false)

    // ── Business logic ──
    async function load(): Promise<void> {
        try {
            is_loading.value = true
            cloned_kyou.value = props.kyou.clone()
            await cloned_kyou.value.load_typed_datas()
            mi_title.value = cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.title : ""
            mi_board_name.value = cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.board_name : ""
            mi_estimate_start_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).toDate() : null
            mi_estimate_start_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).format("HH:mm:ss") : ""
            mi_estimate_end_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).toDate() : null
            mi_estimate_end_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).format("HH:mm:ss") : ""
            mi_limit_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).toDate() : null
            mi_limit_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).format("HH:mm:ss") : ""
        } finally {
            is_loading.value = false
        }
    }

    async function load_mi_board_names(): Promise<void> {
        const req = new GetMiBoardRequest()

        const res = await props.gkill_api.get_mi_board_list(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            // emits('received_messages', res.messages)
        }

        let is_contain_default_board = false
        res.boards.forEach((board_name) => {
            if (board_name === props.application_config.mi_default_board) {
                is_contain_default_board = true
            }
        })
        if (!is_contain_default_board) {
            res.boards.push(props.application_config.mi_default_board)
        }

        mi_board_names_source.value = res.boards
    }

    function update_board_name(board_name: string): void {
        mi_board_names_source.value.push(board_name)
        mi_board_name.value = board_name
        confirm_unknown_mi_board.note_created_mi_board(board_name)
    }

    function show_new_board_name_dialog(): void {
        new_board_name_dialog.value?.show()
    }

    function reset_estimate_start_date_time(): void {
        mi_estimate_start_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).toDate() : null
        mi_estimate_start_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).format("HH:mm:ss") : ""
    }

    function reset_estimate_end_date_time(): void {
        mi_estimate_end_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).toDate() : null
        mi_estimate_end_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).format("HH:mm:ss") : ""
    }

    function reset_limit_date_time(): void {
        mi_limit_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).toDate() : null
        mi_limit_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).format("HH:mm:ss") : ""
    }

    function now_to_estimate_start_date_time(): void {
        mi_estimate_start_date_typed.value = moment().toDate()
        mi_estimate_start_time_string.value = moment().format("HH:mm:ss")
    }

    function now_to_estimate_end_date_time(): void {
        mi_estimate_end_date_typed.value = moment().toDate()
        mi_estimate_end_time_string.value = moment().format("HH:mm:ss")
    }

    function now_to_limit_date_time(): void {
        mi_limit_date_typed.value = moment().toDate()
        mi_limit_time_string.value = moment().format("HH:mm:ss")
    }

    function reset(): void {
        mi_title.value = cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.title : ""
        mi_board_name.value = cloned_kyou.value.typed_mi ? cloned_kyou.value.typed_mi.board_name : ""
        mi_estimate_start_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).toDate() : null
        mi_estimate_start_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_start_time ? moment(cloned_kyou.value.typed_mi.estimate_start_time).format("HH:mm:ss") : ""
        mi_estimate_end_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).toDate() : null
        mi_estimate_end_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.estimate_end_time ? moment(cloned_kyou.value.typed_mi.estimate_end_time).format("HH:mm:ss") : ""
        mi_limit_date_typed.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).toDate() : null
        mi_limit_time_string.value = cloned_kyou.value.typed_mi && cloned_kyou.value.typed_mi.limit_time ? moment(cloned_kyou.value.typed_mi.limit_time).format("HH:mm:ss") : ""
        kyou_tags_view.value?.reset()
    }

    /**
     * Miの中身が変わっているか。
     *
     * タグだけを足したときにこれが false なら update_mi は呼ばない。
     * 呼ぶと中身の同じ新しいバージョンが1つ増えてしまう
     */
    function is_body_changed(): boolean {
        const mi = cloned_kyou.value.typed_mi
        if (!mi) {
            return false
        }
        // 履歴の古い行から開いたときは、触っていなくても、その内容で新しいバージョンを作る（前の内容に戻す）
        if (props.kyou.is_past_version) {
            return true
        }
        return !(mi.title === mi_title.value &&
            mi.board_name === mi_board_name.value &&
            (moment(mi.estimate_start_time).toDate().getTime() === moment(mi_estimate_start_date_string.value + " " + mi_estimate_start_time_string.value).toDate().getTime() || (mi.estimate_start_time == null && mi_estimate_start_date_string.value === "" && mi_estimate_start_time_string.value === "")) &&
            (moment(mi.estimate_end_time).toDate().getTime() === moment(mi_estimate_end_date_string.value + " " + mi_estimate_end_time_string.value).toDate().getTime() || (mi.estimate_end_time == null && mi_estimate_end_date_string.value === "" && mi_estimate_end_time_string.value === "")) &&
            (moment(mi.limit_time).toDate().getTime() === moment(mi_limit_date_string.value + " " + mi_limit_time_string.value).toDate().getTime() || (mi.limit_time == null && mi_limit_date_string.value === "" && mi_limit_time_string.value === "")))
    }

    async function save(): Promise<void> {
        await do_save(false, false)
    }

    /**
     * 保存の本体。確認を挟むたびにここへ戻ってくる。
     *
     * 確認は「タグ → ボード名」の順に1つずつ出す（KFTLの do_submit と同じ）
     */
    async function do_save(skip_unknown_tag_check: boolean, skip_unknown_mi_board_check: boolean): Promise<void> {
        try {
            is_requested_submit.value = true
            cloned_kyou.value.abort_controller.abort()
            cloned_kyou.value.abort_controller = new AbortController()

            // データがちゃんとあるか確認。なければエラーメッセージを出力する
            const mi = cloned_kyou.value.typed_mi
            if (!mi) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.client_mi_is_null
                error.error_message = i18n.global.t("CLIENT_MI_IS_NULL_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // タイトルの入力チェック
            if (mi_title.value === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.mi_title_is_blank
                error.error_message = i18n.global.t("MI_TITLE_IS_BLANK_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // 日付だけなら時刻を補う（開始は 0:00、終了と期限は 23:59。mi-schedule-date-time.ts）。
            // 欄にも入るので、保存した時刻が画面で分かる
            mi_estimate_start_time_string.value = fill_mi_schedule_time(mi_estimate_start_date_string.value, mi_estimate_start_time_string.value, 'start')
            mi_estimate_end_time_string.value = fill_mi_schedule_time(mi_estimate_end_date_string.value, mi_estimate_end_time_string.value, 'end')
            mi_limit_time_string.value = fill_mi_schedule_time(mi_limit_date_string.value, mi_limit_time_string.value, 'limit')

            // 開始日時 片方だけ入力されていたらエラーチェック
            if (mi_estimate_start_date_string.value === "" || mi_estimate_start_time_string.value === "") {//どっちも入力されていなければOK。nullとして扱う
                if ((mi_estimate_start_date_string.value === "" && mi_estimate_start_time_string.value !== "") ||
                    (mi_estimate_start_date_string.value !== "" && mi_estimate_start_time_string.value === "")) { // 片方入力されていなかったらエラーメッセージ出力
                    const error = new GkillError()
                    error.error_code = GkillErrorCodes.mi_estimate_start_time_is_blank
                    error.error_message = i18n.global.t("MI_START_DATE_TIME_IS_BLANK_MESSAGE")
                    const errors = new Array<GkillError>()
                    errors.push(error)
                    emits('received_errors', errors)
                    return
                }
            }

            // 終了日時 片方だけ入力されていたらエラーチェック
            if (mi_estimate_end_date_string.value === "" || mi_estimate_end_time_string.value === "") {//どっちも入力されていなければOK。nullとして扱う
                if ((mi_estimate_end_date_string.value === "" && mi_estimate_end_time_string.value !== "") ||
                    (mi_estimate_end_date_string.value !== "" && mi_estimate_end_time_string.value === "")) { // 片方入力されていなかったらエラーメッセージ出力
                    const error = new GkillError()
                    error.error_code = GkillErrorCodes.mi_estimate_end_time_is_blank
                    error.error_message = i18n.global.t("MI_END_DATE_TIME_IS_BLANK_MESSAGE")
                    const errors = new Array<GkillError>()
                    errors.push(error)
                    emits('received_errors', errors)
                    return
                }
            }

            // 期限日時 片方だけ入力されていたらエラーチェック
            if (mi_limit_date_string.value === "" || mi_limit_time_string.value === "") {//どっちも入力されていなければOK。nullとして扱う
                if ((mi_limit_date_string.value === "" && mi_limit_time_string.value !== "") ||
                    (mi_limit_date_string.value !== "" && mi_limit_time_string.value === "")) { // 片方入力されていなかったらエラーメッセージ出力
                    const error = new GkillError()
                    error.error_code = GkillErrorCodes.mi_limit_time_is_blank
                    error.error_message = i18n.global.t("MI_LIMIT_DATE_TIME_IS_BLANK_MESSAGE")
                    const errors = new Array<GkillError>()
                    errors.push(error)
                    emits('received_errors', errors)
                    return
                }
            }

            // 更新がなかったらエラーメッセージを出力する。
            // タグだけを足した/外したときもここで止められないよう、タグの変更も更新とみなす
            const has_tag_changes = kyou_tags_view.value?.has_pending_changes() ?? false
            if (!is_body_changed() && !has_tag_changes) {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.mi_is_no_update
                error.error_message = i18n.global.t("MI_IS_NO_UPDATE_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return
            }

            // タグツリーに無いタグ名なら、保存する前に確認を取る
            if (!skip_unknown_tag_check) {
                const unknown_tags = confirm_unknown_tag.collect_unknown_tags(kyou_tags_view.value?.get_tag_names() ?? [])
                if (unknown_tags.length !== 0) {
                    confirm_unknown_tag.open_confirm(unknown_tags)
                    return
                }
            }

            // 実在しないボード名なら、保存する前に確認を取る。
            // ボードはサーバ側で検証されず「その名前のタスクが1件でもあること」で存在することになるので、
            // 打ち間違いがそのまま新しいボードになってしまう。
            // タグの確認を通した後に改めてここへ来る（確認は1つずつ順に出す）
            if (!skip_unknown_mi_board_check) {
                const unknown_boards = confirm_unknown_mi_board.collect_unknown_mi_boards([mi_board_name.value])
                if (unknown_boards.length !== 0) {
                    confirm_unknown_mi_board.open_confirm(unknown_boards)
                    return
                }
            }

            await execute_save()
        } finally {
            is_requested_submit.value = false
        }
    }

    function cancel_tag_save(): void {
        confirm_unknown_tag.close_confirm()
    }

    /** タグの確認を通した。次はボード名の確認へ進む */
    async function confirm_tag_save(): Promise<void> {
        confirm_unknown_tag.close_confirm()
        await do_save(true, false)
    }

    function cancel_save(): void {
        confirm_unknown_mi_board.close_confirm()
    }

    async function confirm_save(): Promise<void> {
        confirm_unknown_mi_board.remember_confirmed_mi_boards()
        confirm_unknown_mi_board.close_confirm()
        await do_save(true, true)
    }

    async function execute_save(): Promise<void> {
        try {
            is_requested_submit.value = true
            const mi = cloned_kyou.value.typed_mi
            if (!mi) {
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
                    let estimate_start_time: Date | null = null
                    let estimate_end_time: Date | null = null
                    let limit_time: Date | null = null
                    if (mi_estimate_start_date_string.value !== "" && mi_estimate_start_time_string.value !== "") {
                        estimate_start_time = moment(mi_estimate_start_date_string.value + " " + mi_estimate_start_time_string.value).toDate()
                    }
                    if (mi_estimate_end_date_string.value !== "" && mi_estimate_end_time_string.value !== "") {
                        estimate_end_time = moment(mi_estimate_end_date_string.value + " " + mi_estimate_end_time_string.value).toDate()
                    }
                    if (mi_limit_date_string.value !== "" && mi_limit_time_string.value !== "") {
                        limit_time = moment(mi_limit_date_string.value + " " + mi_limit_time_string.value).toDate()
                    }
                    const updated_mi = mi.clone()
                    updated_mi.title = mi_title.value
                    updated_mi.board_name = mi_board_name.value
                    updated_mi.estimate_start_time = estimate_start_time
                    updated_mi.estimate_end_time = estimate_end_time
                    updated_mi.limit_time = limit_time
                    if (props.kyou.is_past_version) {
                        // 削除されたときのバージョンから戻しても、削除した状態に戻さない
                        updated_mi.is_deleted = false
                    }
                    updated_mi.update_app = "gkill"
                    updated_mi.update_device = props.application_config.device
                    updated_mi.update_time = new Date(Date.now())
                    updated_mi.update_user = props.application_config.user_id

                    await delete_gkill_kyou_cache(updated_mi.id)
                    const req = new UpdateMiRequest()
                    req.mi = updated_mi
                    req.tx_id = tx_id
                    const res = await props.gkill_api.update_mi(req)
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

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    const newBoardNameDialogHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'setted_new_board_name': (value: string) => update_board_name(value),
    }

    // ── Init calls ──
    load()
    load_mi_board_names()

    // ── Return ──
    return {
        // Template refs
        new_board_name_dialog,
        kyou_tags_view,
        confirm_unknown_mi_board_dialog: confirm_unknown_mi_board.confirm_unknown_mi_board_dialog,
        confirm_unknown_tag_dialog: confirm_unknown_tag.confirm_unknown_tag_dialog,

        // Confirm unknown mi board
        unknown_mi_boards: confirm_unknown_mi_board.unknown_mi_boards,
        cancel_save,
        confirm_save,

        // Confirm unknown tag
        unknown_tags: confirm_unknown_tag.unknown_tags,
        cancel_tag_save,
        confirm_tag_save,

        // State
        is_loading,
        is_requested_submit,
        is_busy,
        cloned_kyou,
        show_kyou,
        mi_board_names,
        mi_title,
        mi_board_name,
        mi_estimate_start_date_typed,
        mi_estimate_start_time_string,
        mi_estimate_end_date_typed,
        mi_estimate_end_time_string,
        mi_limit_date_typed,
        mi_limit_time_string,
        show_start_time_menu,
        show_end_time_menu,
        show_limit_time_menu,

        // Business logic
        show_new_board_name_dialog,
        reset_estimate_start_date_time,
        reset_estimate_end_date_time,
        reset_limit_date_time,
        now_to_estimate_start_date_time,
        now_to_estimate_end_date_time,
        now_to_limit_date_time,
        reset,
        save,

        // Event relay objects
        crudRelayHandlers,
        newBoardNameDialogHandlers,
    }
}

