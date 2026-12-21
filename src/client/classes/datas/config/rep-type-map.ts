import { i18n } from "@/i18n"

/** 記録分類の内部の値 → 訳語のキー */
export const REP_TYPE_NAME_KEYS: ReadonlyMap<string, string> = new Map([
    ["Files", "REP_TYPE_FILES"],
    ["Kmemo", "REP_TYPE_KMEMO"],
    ["KC", "REP_TYPE_KC"],
    ["URLog", "REP_TYPE_URLOG"],
    ["Nlog", "REP_TYPE_NLOG"],
    ["TimeIs", "REP_TYPE_TIMEIS"],
    ["Mi", "REP_TYPE_MI"],
    ["Lantana", "REP_TYPE_LANTANA"],
    ["ReKyou", "REP_TYPE_REKYOU"],
    ["MiReKyou", "REP_TYPE_MIREKYOU"],
])

/** 記録分類の内部の値 → 今の言語の名前 */
export function generate_rep_type_map(): Map<string, string> {
    const map = new Map<string, string>()
    REP_TYPE_NAME_KEYS.forEach((message_key, rep_type) => map.set(rep_type, i18n.global.t(message_key)))
    return map
}
