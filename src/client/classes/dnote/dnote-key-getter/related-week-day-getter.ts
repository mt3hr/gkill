import type { Kyou } from "@/classes/datas/kyou";
import { format_day_of_week } from "@/classes/format-date-time";
import type DnoteKeyGetter from "../dnote-key-getter";

export default class RelatedWeekDayGetter implements DnoteKeyGetter {

    static from_json(_json: Record<string, unknown>): RelatedWeekDayGetter {
        return new RelatedWeekDayGetter()
    }

    get_keys(loaded_kyou: Kyou): Array<string> {
        // 0〜6の数字ではなくロケールの曜日名を返す。
        // 見出しはaggregated-list-item.vueが無加工で描くので、ここが表示文字列そのものになる
        return [format_day_of_week(loaded_kyou.related_time)]
    }

    // 曜日名はロケールの文字列なので、文字列の順では並ばない。週の区切り（RelatedWeekGetter・トレンドの週粒度）と
    // 同じく月曜始まりの序数で並べる（月=0 … 日=6）
    key_sort_value(_key: string, loaded_kyou: Kyou): number {
        return (loaded_kyou.related_time.getDay() + 6) % 7
    }

    to_json() {
        return {
            type: "RelatedWeekDayGetter",
        }
    }
}
