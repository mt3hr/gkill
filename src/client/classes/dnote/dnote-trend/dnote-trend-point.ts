import type { Kyou } from "../../datas/kyou"

export default interface DnoteTrendPoint {
    bucket_key: string
    label: string
    value: number
    /** 値があるか。false のとき value は 0 だが、「0 だった」のではなく記録が無い（件数・合計以外の集計で区別が要る） */
    has_value: boolean
    value_string: string
    match_kyous: Array<Kyou>
}
