import { i18n, set_locale } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, type Ref, ref, watch } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { GetMiBoardRequest } from '@/classes/api/req_res/get-mi-board-request'
import { UpdateApplicationConfigRequest } from '@/classes/api/req_res/update-application-config-request'
import { LogoutRequest } from '@/classes/api/req_res/logout-request'
import router from '@/router'
import { ReloadRepositoriesRequest } from '@/classes/api/req_res/reload-repositories-request'
import { useTheme } from 'vuetify'
import delete_gkill_kyou_cache, { delete_gkill_config_cache } from '@/classes/delete-gkill-cache'
import { GkillError } from '@/classes/api/gkill-error'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import type { ApplicationConfigViewProps } from '@/pages/views/application-config-view-props'
import type { ApplicationConfigViewEmits } from '@/pages/views/application-config-view-emits'
import type { DeviceStructElementData } from '@/classes/datas/config/device-struct-element-data'
import type { RepStructElementData } from '@/classes/datas/config/rep-struct-element-data'
import type { RepTypeStructElementData } from '@/classes/datas/config/rep-type-struct-element-data'
import type { KFTLTemplateElementData } from '@/classes/datas/kftl-template-element-data'
import type { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import type { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import type { ComponentRef } from '@/classes/component-ref'
import { DashboardConfig } from '@/classes/datas/config/dashboard-config'
import { PlayingTimeIsConfig } from '@/classes/datas/config/playing-time-is-config'
import { SavedFindQueryConfig } from '@/classes/datas/config/saved-find-query-config'
import { sort_mi_board_names_by_config_order } from '@/classes/mi-board-names'
import { build_error_message_relay } from '@/classes/kyou-view-relay'
import { mark_explicit_logout } from '@/classes/explicit-logout-mark'
import { default_page_to_save, detail_default_page_of, display_mode_of_default_page, type DisplayMode } from '@/classes/display-mode'

export function useApplicationConfigView(options: {
    props: ApplicationConfigViewProps,
    emits: ApplicationConfigViewEmits,
}) {
    const { props, emits } = options

    const theme = useTheme()

    // ── Template refs ──
    const new_board_name_dialog = ref<ComponentRef | null>(null)
    const edit_device_struct_dialog = ref<ComponentRef | null>(null)
    const edit_rep_struct_dialog = ref<ComponentRef | null>(null)
    const edit_rep_type_struct_dialog = ref<ComponentRef | null>(null)
    const edit_tag_struct_dialog = ref<ComponentRef | null>(null)
    const edit_mi_board_struct_dialog = ref<ComponentRef | null>(null)
    const edit_kftl_template_dialog = ref<ComponentRef | null>(null)
    const edit_dnote_dialog = ref<ComponentRef | null>(null)
    const edit_ryuu_dialog = ref<ComponentRef | null>(null)
    const edit_saved_find_query_dialog = ref<ComponentRef | null>(null)
    const server_config_dialog = ref<ComponentRef | null>(null)
    const manage_skill_list_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    // 言語を変えたときに名前も変わるよう computed にする
    const pages = computed(() => [
        { app_name: i18n.global.t('RYKV_APP_NAME'), page_name: 'rykv' },
        { app_name: i18n.global.t('MI_APP_NAME'), page_name: 'mi' },
        { app_name: i18n.global.t('KFTL_APP_NAME'), page_name: 'kftl' },
        { app_name: i18n.global.t('PLAYING_TIMEIS_APP_NAME'), page_name: 'playing' },
        { app_name: i18n.global.t('MKFL_APP_NAME'), page_name: 'mkfl' },
        { app_name: i18n.global.t('RUDBECKIA_APP_NAME'), page_name: 'rudbeckia' },
        // 記録ビューはここに載せない。「表示」プルダウンのシンプル表示がそれ（display-mode.ts。ADR-0423）
    ])

    // 「表示」プルダウン（シンプル表示 / 詳細表示）。保存先はデフォルトの画面で、別の設定値は持たない
    const display_modes = computed(() => [
        { title: i18n.global.t('DISPLAY_MODE_SIMPLE_TITLE'), value: 'simple' },
        { title: i18n.global.t('DISPLAY_MODE_DETAIL_TITLE'), value: 'detail' },
    ])

    const is_loading = ref(false)

    const cloned_application_config: Ref<ApplicationConfig> = ref(props.application_config.clone())

    const locale_name: Ref<'ja' | 'en' | 'zh' | 'ko' | 'es' | 'fr' | 'de'> = ref(i18n.global.locale)
    // バージョンを押すと開く紹介サイト。日本語はサイトの直下、ほかは言語ごとのフォルダにある（src/tools/pages/）
    const gkill_site_url = computed(() => `https://mt3hr.github.io/gkill/${locale_name.value === 'ja' ? '' : `${locale_name.value}/`}`)
    const google_map_api_key: Ref<string> = ref(cloned_application_config.value.google_map_api_key)
    const rykv_image_list_column_number: Ref<number> = ref(cloned_application_config.value.rykv_image_list_column_number)
    const rykv_hot_reload: Ref<boolean> = ref(cloned_application_config.value.rykv_hot_reload)
    const show_tags_in_list: Ref<boolean> = ref(cloned_application_config.value.show_tags_in_list)
    const mi_default_board: Ref<string> = ref(cloned_application_config.value.mi_default_board)
    // APIが返したままのボード名一覧。表示順は mi_board_names（設定順に並べ替えたcomputed）を使う
    const mi_board_names_source: Ref<Array<string>> = ref([])
    // ボードの並び順は ApplicationConfig（ボード構成の「上へ / 下へ」）に従う。
    // get_mi_board_list はマップ反復順で返すので、そのまま渡すと呼ぶたびに並びが変わる。
    // 基準が props ではなく clone なのは、子のボード構成ダイアログの「適用」が
    // clone にだけ並べ替え済みの struct を書くため（props を見ると並べ替え直後の
    // ここのプルダウンだけ古い順で取り残される）
    const mi_board_names = computed(() => sort_mi_board_names_by_config_order(mi_board_names_source.value, cloned_application_config.value.mi_board_struct))
    const rykv_default_period: Ref<number> = ref(cloned_application_config.value.rykv_default_period)
    // 入力欄の値。空欄は「標準の値を使う」（保存する値は null）
    const semantic_min_score_text: Ref<string | number | null> = ref(cloned_application_config.value.semantic_min_score)
    const mi_default_period: Ref<number> = ref(cloned_application_config.value.mi_default_period)
    const is_checked_use_rykv_period: Ref<boolean> = ref(cloned_application_config.value.rykv_default_period !== -1)
    const is_checked_use_mi_period: Ref<boolean> = ref(cloned_application_config.value.mi_default_period !== -1)
    const use_dark_theme: Ref<boolean> = ref(theme.global.name.value === 'gkill_dark_theme')
    const is_show_share_footer: Ref<boolean> = ref(cloned_application_config.value.is_show_share_footer)
    // 詳細表示のときのデフォルトの画面（プルダウンの値）。シンプル表示のときは使わずに保存時に記録ビューへ置き換える
    const default_page: Ref<string> = ref(detail_default_page_of(cloned_application_config.value.default_page))
    const display_mode: Ref<DisplayMode> = ref(display_mode_of_default_page(cloned_application_config.value.default_page))
    // 開いた時点の表示。「適用」で表示が変わったら、再読み込みではなく新しいデフォルトの画面へ移る
    const display_mode_on_open: Ref<DisplayMode> = ref(display_mode.value)
    // 表示が変わらなくても、適用のあとデフォルトの画面へ移る（シンプルの設定画面の「詳細表示に切り替える」）
    let navigate_after_apply = false

    // ロケールとダークテーマは入力の都度プレビューする（見せないと選べない）。
    // 「適用」を押さずに閉じたときは開いた時点の状態へ戻すので、そのために覚えておく。
    // 閉じると画面ごと外れるので、×・キャンセル・Escape・「戻る」のどれで閉じても onBeforeUnmount が戻す
    const locale_name_on_open: Ref<'ja' | 'en' | 'zh' | 'ko' | 'es' | 'fr' | 'de'> = ref(locale_name.value)
    const use_dark_theme_on_open: Ref<boolean> = ref(use_dark_theme.value)

    // 表示の作り直し中は、チェックボックスの watcher に日数を上書きさせない
    let is_restoring_view_state = false

    // 子ダイアログの「適用」はサーバへ送らず clone に溜めるだけ。
    // 溜めている間に props が差し替わっても捨てない（捨てると未適用の編集が消える）。
    // 画面は、このフラグが立っている間「まだ保存されていません」を出す（子の「適用」で保存し終えたと思われないように）
    const has_pending_child_edits: Ref<boolean> = ref(false)

    onBeforeUnmount(() => cancel_pending_changes())

    // ── Watchers ──
    watch(() => props.application_config, async () => {
        if (has_pending_child_edits.value) {
            return
        }
        await reload_cloned_application_config()
    })

    // flush: 'sync' は、画面が外れる瞬間に値を戻しても動くようにするため（デフォルトだと動く前に止まる）
    watch(() => locale_name.value, async () => {
        let locale: 'ja' | 'en' | 'zh' | 'ko' | 'es' | 'fr' | 'de'
        switch (locale_name.value) {
            case 'ja':
            case 'en':
            case 'zh':
            case 'ko':
            case 'es':
            case 'fr':
            case 'de':
                locale = locale_name.value
                break
            default:
                locale = 'ja'
        }
        await set_locale(locale)
    }, { flush: 'sync' })

    watch(() => is_checked_use_rykv_period.value, () => {
        // 保存済みの日数を復元しているだけのときはデフォルト値で上書きしない
        if (is_restoring_view_state) {
            return
        }
        if (is_checked_use_rykv_period.value) {
            rykv_default_period.value = 31
        } else {
            rykv_default_period.value = -1
        }
    })

    watch(() => is_checked_use_mi_period.value, () => {
        if (is_restoring_view_state) {
            return
        }
        if (is_checked_use_mi_period.value) {
            mi_default_period.value = 31
        } else {
            mi_default_period.value = -1
        }
    })

    watch(() => use_dark_theme.value, () => {
        if (use_dark_theme.value) {
            theme.global.name.value = 'gkill_dark_theme'
        } else {
            theme.global.name.value = 'gkill_theme'
        }
    }, { flush: 'sync' })

    // ── Computed ──
    const urlog_bookmarklet = computed(() => {
        return (`
javascript: (function () {
	function genURLog() {
		let description = '';
		let image_url = '';

		if (new URL(location.href).host == "www.youtube.com") {
			let youtubeDescriptionTag = document.querySelector('#description > yt-formatted-string');
			if (youtubeDescriptionTag !== null) {
				description = youtubeDescriptionTag.textContent;
			}
		}
		if (description == '') {
			let descriptionTag = document.querySelector("meta[name='description']");
			if (descriptionTag !== null) {
				description = descriptionTag.getAttribute('content');
			} else {
				descriptionTag = document.querySelector("meta[property='og:description']");
				if (descriptionTag !== null) {
					description = descriptionTag.getAttribute('content');
				}
			}
		}

		if (new URL(location.href).host == "www.amazon.co.jp" || new URL(location.href).host == "www.amazon.com") {
			let amazonImageTag = document.querySelector('#landingImage');
			if (amazonImageTag !== null) {
				image_url = amazonImageTag.getAttribute('src');
			}
		}
		if (image_url == '') {
			let imageOGTag = document.querySelector('meta[property="og:image"]');
			if (imageOGTag !== null) {
				image_url = imageOGTag.getAttribute('content');
			}
		}

		return {
			url: location.href,
			title: document.title,
			time: new Date().toISOString(),
			favicon_url: 'https://www.google.com/s2/favicons?domain=' + new URL(location.href).host,
			description: description,
			image_url: image_url,
			session_id: '`+ props.application_config.urlog_bookmarklet_session + `',
		};
	};
	function sendURLog() {
		var p = genURLog();
		var q = Object.keys(p).map(function(k){ return encodeURIComponent(k)+'='+encodeURIComponent(p[k]); }).join('&');
		window.open('`  + location.protocol + "//" + location.host + props.gkill_api.urlog_bookmarklet_page_address + `?'+q, '_blank', 'width=420,height=160');
	};
	sendURLog();
}());`).split("\n").join("").split("\t").join("")
    })

    // ── Unsaved edit guard ──
    // この画面の「適用」「再読込」「ログアウト」は、どれも最後にページを読み直すか移動する。
    // 中で開いた編集画面の内容は、その画面の「適用」を押すまでここに届かないので、開いたまま進むと警告なしに消える。
    const child_dialogs = [
        new_board_name_dialog,
        edit_device_struct_dialog,
        edit_rep_struct_dialog,
        edit_rep_type_struct_dialog,
        edit_tag_struct_dialog,
        edit_mi_board_struct_dialog,
        edit_kftl_template_dialog,
        edit_dnote_dialog,
        edit_ryuu_dialog,
        edit_saved_find_query_dialog,
        server_config_dialog,
        manage_skill_list_dialog,
    ]

    /** 編集が消える操作なら、止めて知らせて true を返す。is_leaving は保存せずに画面を離れる操作（再読込・ログアウト） */
    function stop_if_edits_would_be_lost(is_leaving: boolean): boolean {
        const error = new GkillError()
        if (child_dialogs.some(dialog => dialog.value?.is_show_dialog === true)) {
            error.error_code = GkillErrorCodes.application_config_child_dialog_is_open
            error.error_message = i18n.global.t("CLOSE_CONFIG_CHILD_DIALOG_MESSAGE")
        } else if (is_leaving && has_pending_child_edits.value) {
            error.error_code = GkillErrorCodes.application_config_is_unsaved
            error.error_message = i18n.global.t("SAVE_OR_CANCEL_APPLICATION_CONFIG_MESSAGE")
        } else {
            return false
        }
        emits('received_errors', [error])
        return true
    }

    // ── Business logic ──
    // 読み直す前に、何が起きるかの文が目に入るだけの間を置く。長く止めると固まったように見える
    const wait_for_notice = () => new Promise<void>((r) => setTimeout(r, 300))

    async function reload_cloned_application_config(): Promise<void> {
        is_restoring_view_state = true
        has_pending_child_edits.value = false
        cloned_application_config.value = props.application_config.clone()
        google_map_api_key.value = cloned_application_config.value.google_map_api_key
        rykv_image_list_column_number.value = cloned_application_config.value.rykv_image_list_column_number
        rykv_hot_reload.value = cloned_application_config.value.rykv_hot_reload
        show_tags_in_list.value = cloned_application_config.value.show_tags_in_list
        mi_default_board.value = cloned_application_config.value.mi_default_board
        mi_board_names_source.value = []
        rykv_default_period.value = cloned_application_config.value.rykv_default_period
        semantic_min_score_text.value = cloned_application_config.value.semantic_min_score
        mi_default_period.value = cloned_application_config.value.mi_default_period
        is_checked_use_rykv_period.value = cloned_application_config.value.rykv_default_period !== -1
        is_checked_use_mi_period.value = cloned_application_config.value.mi_default_period !== -1
        is_show_share_footer.value = cloned_application_config.value.is_show_share_footer
        default_page.value = detail_default_page_of(cloned_application_config.value.default_page)
        display_mode.value = display_mode_of_default_page(cloned_application_config.value.default_page)
        display_mode_on_open.value = display_mode.value
        navigate_after_apply = false

        // ロケールとテーマは ApplicationConfig ではなく「いま使われているもの」を基準にする。
        // 選んでいる途中のものは触らない。選んだ値を開いた時点の値として覚え直すと、キャンセルで戻せなくなる
        if (locale_name.value === locale_name_on_open.value) {
            locale_name.value = i18n.global.locale
            locale_name_on_open.value = locale_name.value
        }
        if (use_dark_theme.value === use_dark_theme_on_open.value) {
            use_dark_theme.value = theme.global.name.value === 'gkill_dark_theme'
            use_dark_theme_on_open.value = use_dark_theme.value
        }

        // watcher(pre flush)を消化してからフラグを下ろす
        await nextTick()
        is_restoring_view_state = false

        load_mi_board_names()
    }

    /**
     * 「適用」を押さずに閉じたときに、プレビューだけしていた変更を開く前の状態へ戻す。
     * ダイアログの hide() からは呼ばない。「戻る」と Escape は hide() を通らずに閉じる。
     */
    function cancel_pending_changes(): void {
        // 同じ値の代入では watcher が動かないので、戻す必要があるときだけ実際に走る
        use_dark_theme.value = use_dark_theme_on_open.value
        locale_name.value = locale_name_on_open.value
    }

    /** 空欄は null（標準の値を使う）、数でなければ NaN */
    function parse_semantic_min_score(): number | null {
        const text = (semantic_min_score_text.value ?? '').toString().trim()
        return text === '' ? null : Number(text)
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
        mi_board_names_source.value = res.boards
    }

    async function update_application_config(): Promise<void> {
        if (stop_if_edits_would_be_lost(false)) {
            return
        }
        const semantic_min_score = parse_semantic_min_score()
        if (semantic_min_score !== null && !(semantic_min_score >= -1 && semantic_min_score <= 1)) {
            const error = new GkillError()
            error.error_code = GkillErrorCodes.semantic_min_score_is_invalid
            error.error_message = i18n.global.t("INVALID_SEMANTIC_MIN_SCORE_MESSAGE")
            emits('received_errors', [error])
            return
        }
        const application_config = new ApplicationConfig()
        application_config.google_map_api_key = google_map_api_key.value
        application_config.rykv_image_list_column_number = parseInt(rykv_image_list_column_number.value.toString())
        application_config.rykv_hot_reload = rykv_hot_reload.value
        application_config.mi_default_board = mi_default_board.value
        application_config.rykv_default_period = rykv_default_period.value
        application_config.show_tags_in_list = show_tags_in_list.value
        application_config.semantic_min_score = semantic_min_score
        application_config.mi_default_period = mi_default_period.value
        application_config.use_dark_theme = use_dark_theme.value
        application_config.is_show_share_footer = is_show_share_footer.value
        application_config.default_page = default_page_to_save(display_mode.value, default_page.value)
        application_config.tag_struct = cloned_application_config.value.tag_struct
        application_config.rep_struct = cloned_application_config.value.rep_struct
        application_config.rep_type_struct = cloned_application_config.value.rep_type_struct
        application_config.device_struct = cloned_application_config.value.device_struct
        application_config.kftl_template_struct = cloned_application_config.value.kftl_template_struct
        application_config.ryuu_json_data = cloned_application_config.value.ryuu_json_data
        application_config.dnote_json_data = cloned_application_config.value.dnote_json_data
        application_config.dashboard_json_data = cloned_application_config.value.dashboard_json_data
        application_config.playing_timeis_json_data = cloned_application_config.value.playing_timeis_json_data
        application_config.saved_find_query_json_data = cloned_application_config.value.saved_find_query_json_data
        application_config.mi_board_struct = cloned_application_config.value.mi_board_struct
        // この画面で編集しない保存フィールドも入れ直す。
        // 入れ忘れるとJSONから欠落し、サーバ側でゼロ値に戻って保存される
        application_config.show_tutorial_on_startup = cloned_application_config.value.show_tutorial_on_startup

        const locale_name_to_save = locale_name.value

        const req = new UpdateApplicationConfigRequest()
        req.application_config = application_config

        const res = await props.gkill_api.update_application_config(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }
        props.gkill_api.set_default_page_to_cookie(application_config.default_page)
        // 言語はサーバの設定ではなくブラウザに覚える。変えていないのに書くと、ブラウザの言語に合わせなくなる
        if (locale_name_to_save !== locale_name_on_open.value) {
            props.gkill_api.set_locale_name_to_cookie(locale_name_to_save)
        }
        // 保存したので、読み直すまでの間に閉じても戻さない
        locale_name_on_open.value = locale_name_to_save
        use_dark_theme_on_open.value = application_config.use_dark_theme
        is_loading.value = true

        // 再読み込み
        const page_reload_message = new GkillMessage()
        page_reload_message.message = i18n.global.t("DO_RELOAD_TITLE")
        page_reload_message.message_code = GkillMessageCodes.do_reload
        emits('received_messages', [page_reload_message])
        await wait_for_notice()

        // 表示（シンプル / 詳細）を切り替えたら、その表示のデフォルトの画面へ移る。今の画面のまま読み直すと、
        // 詳細表示へ切り替えたのに記録ビューに残る（逆も同じ）
        if (navigate_after_apply || display_mode.value !== display_mode_on_open.value) {
            location.assign(router.resolve('/' + application_config.default_page).href)
            return
        }
        location.reload()
    }

    // シンプルの設定画面の「詳細表示に切り替える」。表示を変えて、ほかの変更と一緒に適用し、デフォルトの画面へ移る
    async function switch_display_mode_and_apply(next_display_mode: DisplayMode): Promise<void> {
        if (stop_if_edits_would_be_lost(false)) {
            return
        }
        display_mode.value = next_display_mode
        navigate_after_apply = true
        await update_application_config()
    }

    async function logout(close_database: boolean): Promise<void> {
        if (stop_if_edits_would_be_lost(true)) {
            return
        }
        const req = new LogoutRequest()
        req.close_database = close_database
        const res = await props.gkill_api.logout(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }
        await wait_for_notice()

        await props.gkill_api.clear_browser_datas()
        // 自動ログインのせいでログアウトできなくならないよう、ログアウトしたことを示すフラグを書く（ADR-0715）
        mark_explicit_logout()

        await reset_dialog_history()
        router.replace("/")
    }

    async function reload_repositories(clear_file_caches: boolean): Promise<void> {
        if (stop_if_edits_would_be_lost(true)) {
            return
        }
        const requested_reload_message = new GkillMessage()
        requested_reload_message.message = i18n.global.t("REQUESTED_RELOAD_TITLE")
        requested_reload_message.message_code = GkillMessageCodes.requested_reload
        requested_reload_message.show_keep = true
        emits('received_messages', [requested_reload_message])

        is_loading.value = true
        const req = new ReloadRepositoriesRequest()
        req.clear_thumb_cache = clear_file_caches
        req.clear_video_cache = clear_file_caches
        req.clear_zip_cache = clear_file_caches
        const res = await props.gkill_api.reload_repositories(req)
        await delete_gkill_config_cache()
        await delete_gkill_kyou_cache(null)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }
        is_loading.value = false

        const page_reload_message = new GkillMessage()
        page_reload_message.message = i18n.global.t("DO_RELOAD_TITLE")
        page_reload_message.message_code = GkillMessageCodes.do_reload
        emits('received_messages', [page_reload_message])
        await wait_for_notice()

        location.reload()
    }

    // ── Dialog show methods ──
    function show_edit_device_dialog() {
        edit_device_struct_dialog.value?.show()
    }
    function show_edit_rep_dialog() {
        edit_rep_struct_dialog.value?.show()
    }
    function show_edit_tag_dialog() {
        edit_tag_struct_dialog.value?.show()
    }
    function show_edit_rep_type_dialog() {
        edit_rep_type_struct_dialog.value?.show()
    }
    function show_edit_mi_board_dialog() {
        edit_mi_board_struct_dialog.value?.show()
    }
    function show_edit_kftl_template_dialog() {
        edit_kftl_template_dialog.value?.show()
    }
    function show_edit_dnote_dialog() {
        edit_dnote_dialog.value?.show()
    }
    function show_edit_ryuu_dialog() {
        edit_ryuu_dialog.value?.show()
    }
    // 「検索条件」ダイアログは検索ショートカット・実行中・ダッシュボードの3セクションを持つ
    // （以前は3つの別々のダイアログだった）。parse は null を受けて未設定（null の欄）を返す
    function show_edit_saved_find_query_dialog() {
        const config = cloned_application_config.value
        const dashboard_config = DashboardConfig.parse(config.dashboard_json_data)
        edit_saved_find_query_dialog.value?.show({
            saved_find_query_config: SavedFindQueryConfig.parse(config.saved_find_query_json_data),
            playing_timeis_find_kyou_query: PlayingTimeIsConfig.parse(config.playing_timeis_json_data).playing_timeis_find_kyou_query,
            dashboard_dnote_find_kyou_query: dashboard_config.dashboard_dnote_find_kyou_query,
            dashboard_mi_find_kyou_query: dashboard_config.dashboard_mi_find_kyou_query,
        })
    }
    function show_new_board_name_dialog(): void {
        new_board_name_dialog.value?.show()
    }
    function show_server_config_dialog(): void {
        server_config_dialog.value?.show()
    }
    // スキルは設定の「適用」とは別のエンティティ（$GKILL_HOME/skills のファイル）なので、
    // ServerConfigDialog と同じく子ダイアログが自分で API を呼ぶ（ADR-0634）
    function show_manage_skill_list_dialog(): void {
        manage_skill_list_dialog.value?.show()
    }

    // ── Event handlers ──
    function update_board_name(board_name: string): void {
        mi_board_names_source.value.push(board_name)
        mi_default_board.value = board_name
    }

    // 子ダイアログの「適用」はどれもサーバへ送らず、この画面の clone に組み立てるだけ。
    // 実際の送信は update_application_config()（この画面の「適用」）1箇所に閉じている
    function onRequestedApplyDeviceStruct(device_struct_element_data: DeviceStructElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.device_struct = device_struct_element_data
    }

    function onRequestedApplyKftlTemplateStruct(kftl_template_struct_element_data: KFTLTemplateElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.kftl_template_struct = kftl_template_struct_element_data
    }

    function onRequestedApplyRepStruct(rep_struct_element_data: RepStructElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.rep_struct = rep_struct_element_data
    }

    function onRequestedApplyRepTypeStruct(rep_type_struct_element_data: RepTypeStructElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.rep_type_struct = rep_type_struct_element_data
    }

    function onRequestedApplyTagStruct(tag_struct_element_data: TagStructElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.tag_struct = tag_struct_element_data
    }

    function onRequestedApplyMiBoardStruct(mi_board_struct_element_data: MiBoardStructElementData): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.mi_board_struct = mi_board_struct_element_data
    }

    // 以下4つは struct 系と同じく clone にだけ書く。
    // props.application_config を直接書くと、この画面の「キャンセル」を押しても
    // 子ダイアログでの編集が残ってしまう（保存はされないが表示は変わったまま）。
    // props が差し替わっても編集が消えないようにするのは has_pending_child_edits の役目で、
    // props への書き戻しでやってはいけない
    // Dnote の定義は「定義の配列」
    function onRequestedApplyDnote(dnote_data: Array<Record<string, unknown>>): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.dnote_json_data = dnote_data
    }

    // Ryuu の定義も「定義の配列」
    function onRequestedApplyRyuuStruct(ryuu_data: Array<Record<string, unknown>>): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.ryuu_json_data = ryuu_data
    }

    function onRequestedApplyDashboardStruct(dashboard_data: Record<string, unknown>): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.dashboard_json_data = dashboard_data
    }

    function onRequestedApplyPlayingTimeIs(playing_timeis_data: Record<string, unknown>): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.playing_timeis_json_data = playing_timeis_data
    }

    function onRequestedApplySavedFindQueryStruct(saved_find_query_data: Record<string, unknown>): void {
        has_pending_child_edits.value = true
        cloned_application_config.value.saved_find_query_json_data = saved_find_query_data
    }

    // ── Event relay objects ──
    const errorMessageRelayHandlers = build_error_message_relay(emits)

    // ── Init ──
    load_mi_board_names()

    // ── Return ──
    return {
        // Template refs
        new_board_name_dialog,
        edit_device_struct_dialog,
        edit_rep_struct_dialog,
        edit_rep_type_struct_dialog,
        edit_tag_struct_dialog,
        edit_mi_board_struct_dialog,
        edit_kftl_template_dialog,
        edit_dnote_dialog,
        edit_ryuu_dialog,
        edit_saved_find_query_dialog,
        server_config_dialog,
        manage_skill_list_dialog,

        // State
        is_loading,
        has_pending_child_edits,
        cloned_application_config,
        locale_name,
        google_map_api_key,
        rykv_image_list_column_number,
        rykv_hot_reload,
        show_tags_in_list,
        mi_default_board,
        mi_board_names,
        rykv_default_period,
        semantic_min_score_text,
        mi_default_period,
        is_checked_use_rykv_period,
        is_checked_use_mi_period,
        use_dark_theme,
        is_show_share_footer,
        default_page,
        pages,
        display_mode,
        display_modes,

        // Computed
        gkill_site_url,
        urlog_bookmarklet,

        // Business logic
        reload_cloned_application_config,
        cancel_pending_changes,
        update_application_config,
        switch_display_mode_and_apply,
        logout,
        reload_repositories,

        // Dialog show methods
        show_edit_device_dialog,
        show_edit_rep_dialog,
        show_edit_tag_dialog,
        show_edit_rep_type_dialog,
        show_edit_mi_board_dialog,
        show_edit_kftl_template_dialog,
        show_edit_dnote_dialog,
        show_edit_ryuu_dialog,
        show_edit_saved_find_query_dialog,
        show_new_board_name_dialog,
        show_server_config_dialog,
        show_manage_skill_list_dialog,

        // Event handlers
        update_board_name,
        onRequestedApplyDeviceStruct,
        onRequestedApplyKftlTemplateStruct,
        onRequestedApplyRepStruct,
        onRequestedApplyRepTypeStruct,
        onRequestedApplyTagStruct,
        onRequestedApplyMiBoardStruct,
        onRequestedApplyDnote,
        onRequestedApplyRyuuStruct,
        onRequestedApplyDashboardStruct,
        onRequestedApplyPlayingTimeIs,
        onRequestedApplySavedFindQueryStruct,

        // Event relay objects
        errorMessageRelayHandlers,
    }
}
