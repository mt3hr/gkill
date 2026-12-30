import { onMounted, onUnmounted, ref, shallowRef, type Ref, type ShallowRef } from 'vue'
import { useTheme } from 'vuetify'
import { i18n } from '@/i18n'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { GkillAPI } from '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import { RepStructElementData } from '@/classes/datas/config/rep-struct-element-data'
import { RepTypeStructElementData } from '@/classes/datas/config/rep-type-struct-element-data'
import { DeviceStructElementData } from '@/classes/datas/config/device-struct-element-data'
import { FOLDABLE_STRUCT_ROOT_KEY } from '@/pages/views/foldable-struct-model'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { apply_baked_locale } from '@/export-i18n'
import {
    build_exported_api, exported_screen_default, parse_exported_payload,
    type ExportedKyouPayload, type ExportedScreen,
} from '@/classes/exported-kyou-payload'
import { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'

/** HTML へ埋め込まれたデータの挿入先の id（export.html と export_html_render.go で対） */
const export_data_element_id = 'gkill-export-data'
/** 埋め込まれたロケールのメッセージの挿入先の id（ja で出力したときは置かれない） */
const export_i18n_element_id = 'gkill-export-i18n'

/**
 * 埋め込まれた JSON を読む。
 *
 * `<script type="application/json">` の textContent を JSON.parse する。
 * `<script>` の中に JS リテラルとして書く形にはしないこと —— 記録の本文に `</script>` が
 * 1つあるだけで、ブラウザがそこから先を HTML として解釈して、エラーも出ずに正しく読めなくなる。
 */
function read_json_element(element_id: string): unknown {
    const element = document.getElementById(element_id)
    if (!element || !element.textContent) {
        return null
    }
    try {
        return JSON.parse(element.textContent)
    } catch {
        // データが不正な出力でも画面は出す（is_ready が false になり、その旨を表示する）
        return null
    }
}

/**
 * 「HTML で出力」した画面の入口。
 *
 * 画面の寸法の取り方は use-shared-rykv-page.ts と同じ（共有ページと同じく単独ページ）。
 * 違うのは、データをサーバへ取りに行かず HTML 自身へ埋め込まれた JSON から読むこと。
 *
 * **出力 HTML は通信をしない。** 埋め込みが読めなければ、その旨を出して終わる
 * （サーバへ取りに行くフォールバックを足してはいけない）。
 */
export function useExportedKyouPage() {
    // ── State refs ──
    const actual_height: Ref<number> = ref(0)
    const element_height: Ref<number> = ref(0)
    const browser_url_bar_height: Ref<number> = ref(0)
    const app_title_bar_height: Ref<number> = ref(50)
    const app_content_height: Ref<number> = ref(0)
    const app_content_width: Ref<number> = ref(0)

    const raw_payload = read_json_element(export_data_element_id)
    const payload: Ref<ExportedKyouPayload | null> = ref(parse_exported_payload(raw_payload))
    // 埋め込みを読み込ませ、サイドバーのチェックツリーを組み終えてから true にする。
    // 木が空のまま画面を描くと、サイドバーの各節が「チェック0個」を生成して emit し、
    // tags = [] / reps = []（非 null の空配列 = 0件指定）の条件で**列が全部空になる**
    const is_ready: Ref<boolean> = ref(false)
    // どの画面として出力したか。**マウント先を選ぶのはページのここ1回だけ** ――
    // ビューの中へモードのフラグを戻さない（ADR-0418 / ADR-0420）
    const exported_screen: Ref<ExportedScreen> = ref(payload.value ? payload.value.screen : exported_screen_default)
    const share_title: Ref<string> = ref(payload.value ? payload.value.title : '')
    const is_exported_with_dnote: Ref<boolean> = ref(payload.value ? payload.value.with_dnote : false)
    const is_exported_with_map: Ref<boolean> = ref(payload.value ? payload.value.with_map : false)
    const is_exported_with_sidebar: Ref<boolean> = ref(payload.value ? payload.value.with_sidebar : false)
    const application_config: Ref<ApplicationConfig> = ref(new ApplicationConfig())
    // GkillAPI は private / protected メンバを持つので ref() には入れられない
    // （Vue の UnwrapRef が非 public メンバを取り除き、unwrap 後の型をクラスへ戻せなくなる）。
    // 差し替えを検知できれば十分で、深い reactive は要らない
    const gkill_api: ShallowRef<GkillAPI> = shallowRef(GkillAPI.get_gkill_api())

    const { push_errors, push_messages } = useGkillMessageFeed()

    function write_errors(errors_: Array<GkillError>): void {
        push_errors(errors_)
    }

    function write_messages(messages_: Array<GkillMessage>): void {
        push_messages(messages_)
    }

    // ── Helpers ──

    function resize_content(): void {
        const inner_element = document.querySelector('#control-height')
        actual_height.value = window.innerHeight
        element_height.value = inner_element ? inner_element.clientHeight : actual_height.value
        browser_url_bar_height.value = Number(element_height.value) - Number(actual_height.value)
        app_content_height.value = Number(element_height.value) - (Number(browser_url_bar_height.value) + Number(app_title_bar_height.value))
        app_content_width.value = window.innerWidth
    }

    /** 埋め込まれたロケールを適用する。ja で出力したときは埋め込みが無いので何もしない */
    function apply_locale(): void {
        if (!payload.value) {
            return
        }
        apply_baked_locale(payload.value.locale_name, read_json_element(export_i18n_element_id))
    }

    /**
     * 埋め込みを通信をしない API に読み込ませ、画面が使う API を差し替える。
     *
     * `GkillAPI.set_gkill_api()` までやるのは共有ページと同じ（データクラスの
     * `load_*` は `GkillAPI.get_gkill_api()` を自分で引くので、差し替えないと
     * 本体の fetch が呼ばれる＝通信する）。
     */
    async function apply_payload(): Promise<void> {
        if (!payload.value) {
            return
        }
        const exported_api = build_exported_api(raw_payload)
        GkillAPI.set_gkill_api(exported_api)
        gkill_api.value = exported_api
        // for_export_kyou は build_exported_api が設定済み（出力用のフラグを設定するのはそこ1か所）
        application_config.value = exported_api.exported_application_config
        await build_sidebar_structs(application_config.value)
        is_ready.value = true
    }

    /** チェックツリーのルート1本を「まとめ用の項目」に整える（4本に同じことをする） */
    function prepare_struct_root(
        root: { id: string | null, name: string, key: string, is_dir: boolean, children: Array<unknown> | null },
        root_name: string,
    ): void {
        // ルートは「まとめ用の項目」にしておく。`new ApplicationConfig()` のデフォルトは
        // is_dir = false で、そのままだと append_* が子を足しても
        // 木が**末端の項目として描かれて子が出ない**（名前の無いチェックボックスが1つ出るだけ）
        root.is_dir = true
        if (!root.children) {
            root.children = []
        }
        // 名前と key が空のままだと foldable-struct がルートと見なせない
        // （`is_dir || key === FOLDABLE_STRUCT_ROOT_KEY` で判定している）
        if (!root.name) root.name = FOLDABLE_STRUCT_ROOT_KEY
        if (!root.key) root.key = FOLDABLE_STRUCT_ROOT_KEY
        // id は木ごとに別にしておく。空のままだと4本のルートが同じ id になり、
        // id で比べる経路（本体では編集系だけ）がどれを指すか決まらない
        if (!root.id) root.id = FOLDABLE_STRUCT_ROOT_KEY + '-' + root_name
    }

    /**
     * サイドバーのチェックツリー（タグ・記録先・端末・記録種別）を組む。
     *
     * 木は本来、利用者が設定画面で並べたもので `application_config` に入っている。
     * **それをそのまま埋め込んではいけない。** 出力に含めなかった記録のタグ名・rep 名まで
     * 木に残り、共有先に「ほかにこういうタグがある」と伝わってしまう。
     *
     * ここでは `append_not_found_*` に組ませる。これらが引く `get_all_tag_names` /
     * `get_all_rep_names` は出力用 API が**埋め込んだデータから**返すので、
     * ツリーに出るのは埋め込んだものだけになる（階層の無い一覧になる）。
     *
     * **組む木は画面によって違う。** タグと記録先はどちらの画面でも組み、rykv はほかに
     * 端末・記録種別を、mi はボードを組む。mi でボードツリー（`mi_board_struct`）を
     * 組み忘れると、ボードツリーが空のまま描かれてボードを1つも選べなくなる。
     *
     * **mi のサイドバーに記録先の節は無いが、記録先の木は要る。** 条件を変えたときの `reps` は
     * この木から作られるので、タスクの記録先が木に無いと、どの条件を変えても0件になる。
     */
    async function build_sidebar_structs(config: ApplicationConfig): Promise<void> {
        // ルートが無いことがある。木は利用者が設定画面で並べて初めて作られるもので、
        // 一度も触っていない利用者の設定には**入っていない**（サーバは null を返す）。
        // 埋め込みの JSON にも null で入り、`hydrate` は source の全キーをコピーするので
        // `new ApplicationConfig()` のデフォルトまで null で上書きされる。本体の
        // `get_application_config` が同じ修復をしているのと同じ理由で、ここでも組み直す。
        if (!config.tag_struct) config.tag_struct = new TagStructElementData()
        prepare_struct_root(config.tag_struct, 'tag')
        // タグを含めずに出力したときはタグの節を出さないので、木に何も足さない
        if (!config.is_export_without_tags) {
            await config.append_not_found_tags()
            // 「タグ無し」の仮想タグ。これが木に無いと、タグの付いていない記録が
            // 「チェックされていないタグ」扱いで**一覧から消える**。
            // ただし出力した本人が外していたなら出さない（埋め込んでいないものは選べない）
            if (gkill_api.value.is_exported_no_tags_allowed()) {
                await config.append_no_tags()
            }
        }

        if (!config.rep_struct) config.rep_struct = new RepStructElementData()
        prepare_struct_root(config.rep_struct, 'rep')
        await config.append_not_found_reps()

        if (exported_screen.value === 'mi') {
            if (!config.mi_board_struct) config.mi_board_struct = new MiBoardStructElementData()
            prepare_struct_root(config.mi_board_struct, 'mi_board')
            await config.append_not_found_mi_boards()
            // 「すべて」の仮想ノード。無いと mi_board_name が null の列
            // （ボードをまたいで全部を出す列）をツリーから選べない。
            // key/board_name はロケール非依存の判定用の特別な値で、表示名だけが訳語
            await config.append_all_mi_board()
            return
        }

        if (!config.rep_type_struct) config.rep_type_struct = new RepTypeStructElementData()
        if (!config.device_struct) config.device_struct = new DeviceStructElementData()

        prepare_struct_root(config.device_struct, 'device')
        prepare_struct_root(config.rep_type_struct, 'rep_type')
        await config.append_not_found_devices()
        await config.append_not_found_rep_types()
        await config.append_no_devices()
    }

    // ── Lifecycle ──
    const onResize = () => {
        resize_content()
    }
    window.addEventListener('resize', onResize)
    onMounted(async () => {
        await reset_dialog_history()
    })
    onUnmounted(() => {
        window.removeEventListener('resize', onResize)
    })

    // ── Init ──
    apply_locale()
    void apply_payload()
    resize_content()

    // テーマは埋め込んだ設定から決める（App.vue は Cookie から取るが、出力 HTML に Cookie は無い）。
    // apply_payload は最初の await より前に application_config を差し替えるので、ここで読める
    const theme = useTheme()
    theme.global.name.value = application_config.value.use_dark_theme ? 'gkill_dark_theme' : 'gkill_theme'
    // VLocaleProvider へ渡すロケール。apply_locale が埋め込んだロケールへ切り替えたあとの値
    const locale: Ref<string> = ref(i18n.global.locale)

    return {
        // State
        actual_height,
        app_title_bar_height,
        app_content_height,
        app_content_width,
        is_ready,
        share_title,
        is_exported_with_dnote,
        is_exported_with_map,
        is_exported_with_sidebar,
        exported_screen,
        application_config,
        gkill_api,
        locale,

        // Event handlers
        write_errors,
        write_messages,
    }
}
