import type { Kyou } from "../datas/kyou"

export default interface DnoteKeyGetter {
    get_keys(loaded_kyou: Kyou): Array<string>
    to_json(): Record<string, unknown>
    // 集計リストを「集計キー」で並べるときの順位。キーの文字列の並びが意味の並びと違う KeyGetter（曜日）だけが持つ。
    // 無ければキーの文字列を数字の大小込みで比べる（dnote-list-sort.ts）。kyou はそのキーを出した記録の1件目
    key_sort_value?(key: string, loaded_kyou: Kyou): number
}