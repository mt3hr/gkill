import { type Ref, ref, watch, nextTick } from 'vue'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { PeriodOfTimeQueryEmits } from '@/pages/views/period-of-time-query-emits'
import type { PeriodOfTimeQueryProps } from '@/pages/views/period-of-time-query-props'
import moment from 'moment'
import { ALL_WEEK_OF_DAYS, is_all_week_of_days, WeekOfDays } from '@/classes/api/find_query/week-of-days'

export function usePeriodOfTimeQuery(options: {
    props: PeriodOfTimeQueryProps,
    emits: PeriodOfTimeQueryEmits,
}) {
    const { props, emits } = options

    // ── State refs ──
    const use_period_of_time: Ref<boolean> = ref(false)
    const show_period_of_time_start_time_menu: Ref<boolean> = ref(false)
    const show_period_of_time_end_time_menu: Ref<boolean> = ref(false)
    const period_of_time_start_time_string: Ref<string> = ref("")
    const period_of_time_end_time_string: Ref<string> = ref("")
    const week_of_days = ref<number[]>([])

    const cloned_application_config: Ref<ApplicationConfig> = ref(props.application_config.clone())
    const skip_emits_this_tick = ref(false)

    // ── Watchers: props -> local state ──
    watch(() => props.application_config, () => {
        skip_emits_this_tick.value = true
        nextTick(() => skip_emits_this_tick.value = false)
        cloned_application_config.value = props.application_config.clone()
    })

    // 活性はクエリ上 period_of_time_week_of_days の null 判定が担う
    watch(() => props.find_kyou_query.period_of_time_week_of_days !== null, (new_value: boolean, old_value: boolean) => {
        if (new_value === old_value) {
            return
        }
        skip_emits_this_tick.value = true
        nextTick(() => skip_emits_this_tick.value = false)
        use_period_of_time.value = new_value
    })

    watch(
        () => props.find_kyou_query.period_of_time_start_time_second,
        (new_sec, old_sec) => {
            if (new_sec === old_sec) return

            skip_emits_this_tick.value = true
            nextTick(() => (skip_emits_this_tick.value = false))

            period_of_time_start_time_string.value =
                new_sec == null ? "" : moment.unix(new_sec).format("HH:mm")
        }
    )

    watch(
        () => props.find_kyou_query.period_of_time_end_time_second,
        (new_sec, old_sec) => {
            if (new_sec === old_sec) return

            skip_emits_this_tick.value = true
            nextTick(() => (skip_emits_this_tick.value = false))

            period_of_time_end_time_string.value =
                new_sec == null ? "" : moment.unix(new_sec).format("HH:mm")
        }
    )

    watch(() => props.find_kyou_query.period_of_time_week_of_days, () => {
        // 古い世代のビルドが保存したクエリではフィールドが欠落しうる
        // (spread of undefined は TypeError になり同期が止まる)
        const incoming = props.find_kyou_query.period_of_time_week_of_days ?? []
        // 画面の「未選択」は全曜日として送る(get_period_of_time_week_of_days)ので、
        // 全7曜日が戻ってきたときにローカルを全点灯へ書き換えると、次に1つ押した瞬間に
        // 「その曜日だけ」ではなく「その曜日を外した6つ」になる。意味が同じ間は選択を保つ
        if (is_all_week_of_days(incoming) && (week_of_days.value.length === 0 || is_all_week_of_days(week_of_days.value))) {
            return
        }
        week_of_days.value.splice(0)
        week_of_days.value.push(...incoming)
    })

    // ── Watchers: local state -> emits ──
    watch(() => use_period_of_time.value, () => {
        if (skip_emits_this_tick.value) {
            return
        }
        emits('request_update_use_period_of_time', use_period_of_time.value)
    })

    watch(() => period_of_time_start_time_string.value, () => {
        if (skip_emits_this_tick.value) {
            return
        }
        emits('request_update_period_of_time', get_period_of_time_start_time_second(), get_period_of_time_end_time_second(), get_period_of_time_week_of_days())
    })

    watch(() => period_of_time_end_time_string.value, () => {
        if (skip_emits_this_tick.value) {
            return
        }
        emits('request_update_period_of_time', get_period_of_time_start_time_second(), get_period_of_time_end_time_second(), get_period_of_time_week_of_days())
    })

    watch(() => week_of_days.value, () => {
        if (skip_emits_this_tick.value) {
            return
        }
        emits('request_update_period_of_time', get_period_of_time_start_time_second(), get_period_of_time_end_time_second(), get_period_of_time_week_of_days())
    })

    // ── Business logic ──
    function get_use_period_of_time(): boolean {
        return use_period_of_time.value
    }

    function get_period_of_time_start_time_second(): number | null {
        if (period_of_time_start_time_string.value === "") return null
        const [h, m] = period_of_time_start_time_string.value.split(":").map(Number)
        return moment().startOf("day").hour(h).minute(m).second(0).unix()
    }

    function get_period_of_time_end_time_second(): number | null {
        if (period_of_time_end_time_string.value === "") return null
        const [h, m] = period_of_time_end_time_string.value.split(":").map(Number)
        return moment().startOf("day").hour(h).minute(m).second(0).unix()
    }

    // 曜日の指定。画面で1つも押していなければ全曜日(=曜日制限なし)を返す。
    // [] をそのまま送ると「0件指定」で、時間帯にチェックを入れた瞬間から曜日を押すまで
    // 対象なしになる。1つ押せばその曜日だけになるのが、利用者が期待する形
    function get_period_of_time_week_of_days(): Array<number> {
        if (week_of_days.value.length === 0) {
            return ALL_WEEK_OF_DAYS.concat()
        }
        return week_of_days.value.concat()
    }

    function to_week_of_days_label(num: WeekOfDays): string {
        switch (num) {
            case WeekOfDays.sunday:
                return "SUNDAY_TITLE"
            case WeekOfDays.monday:
                return "MONDAY_TITLE"
            case WeekOfDays.tuesday:
                return "TUESDAY_TITLE"
            case WeekOfDays.wednesday:
                return "WEDNESDAY_TITLE"
            case WeekOfDays.thursday:
                return "THURSDAY_TITLE"
            case WeekOfDays.friday:
                return "FRIDAY_TITLE"
            case WeekOfDays.saturday:
                return "SATURDAY_TITLE"
        }
        return ""
    }

    // ── Return ──
    return {
        // State
        use_period_of_time,
        show_period_of_time_start_time_menu,
        show_period_of_time_end_time_menu,
        period_of_time_start_time_string,
        period_of_time_end_time_string,
        week_of_days,

        // Exposed methods
        get_use_period_of_time,
        get_period_of_time_start_time_second,
        get_period_of_time_end_time_second,
        get_period_of_time_week_of_days,

        // Template helpers
        to_week_of_days_label,
    }
}
