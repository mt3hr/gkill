import { i18n } from "@/i18n"
import { REP_TYPE_NAME_KEYS } from "./rep-type-map"

/**
 * 設定のツリーにある、gkill が最初から用意するノードの表示名（「タグなし」・記録分類・「なし」・「すべて」）の扱い。
 *
 * 判定に使うのは tag_name などの内部の値で、言語が変わっても同じ。表示名だけを今の言語で出す。
 * 表示名はツリーと一緒に保存されるので、訳した名前のまま保存すると、言語を変えたあとも前の言語の名前が残る。
 * そのため、保存するときは内部の値へ戻し（restore_reserved_struct_names）、読み込んだときに今の言語にする
 * （localize_reserved_struct_names）。以前に訳した名前のまま保存された分も、読み込んだときに直る。
 * 利用者が付けた名前（どの訳とも違う名前）は変えない。
 */

interface StructNode {
    name: string
    is_dir?: boolean
    children?: Array<unknown> | null
}

type ReservedKeys = ReadonlyMap<string, string>

const NO_TAGS_KEYS: ReservedKeys = new Map([["no tags", "NO_TAGS_NAME"]])
const NO_DEVICE_KEYS: ReservedKeys = new Map([["なし", "NO_DEVICE_NAME"]])
const ALL_MI_BOARD_KEYS: ReservedKeys = new Map([["すべて", "ALL_MI_BOARD_NAME"]])

/** ツリーごとの、内部の値が入っているフィールドと、内部の値 → 訳語のキー */
const RESERVED_STRUCTS = {
    tag_struct: { field: "tag_name", keys: NO_TAGS_KEYS },
    device_struct: { field: "device_name", keys: NO_DEVICE_KEYS },
    rep_type_struct: { field: "rep_type_name", keys: REP_TYPE_NAME_KEYS },
    mi_board_struct: { field: "board_name", keys: ALL_MI_BOARD_KEYS },
} as const

export type ReservedStructName = keyof typeof RESERVED_STRUCTS

/**
 * 訳語を変える前の名前。訳した名前のまま保存された古い設定を、利用者が付けた名前と取り違えないために残す。
 * REP_TYPE_NAME_KEYS などの訳語を変えるときは、変える前の7言語ぶんをここへ足す。
 */
const PAST_TRANSLATIONS: ReadonlyMap<string, ReadonlyArray<string>> = new Map([
    ["REP_TYPE_KC", ["数値", "Numeric Value", "数值", "수치", "Valor numérico", "Valeur numérique", "Zahlenwert"]],
])

/** 読み込み済みのどれかの言語の訳か、以前の訳か。日本語は常に読み込まれている */
function is_known_translation(name: string, message_key: string): boolean {
    return PAST_TRANSLATIONS.get(message_key)?.includes(name) === true
        || i18n.global.availableLocales.some((locale) => i18n.global.t(message_key, 1, { locale }) === name)
}

function rename_reserved_nodes(struct_name: ReservedStructName, root: unknown, new_name: (reserved: string, message_key: string) => string): void {
    const { field, keys } = RESERVED_STRUCTS[struct_name]
    const walk = (node: StructNode): void => {
        const reserved = (node as unknown as Record<string, unknown>)[field]
        const message_key = typeof reserved === "string" && !node.is_dir ? keys.get(reserved) : undefined
        if (message_key && (node.name === reserved || is_known_translation(node.name, message_key))) {
            node.name = new_name(reserved as string, message_key)
        }
        node.children?.forEach((child) => {
            if (child) {
                walk(child as StructNode)
            }
        })
    }
    walk(root as StructNode)
}

/** 用意されたノードの表示名を、今の言語にする */
export function localize_reserved_struct_names(struct_name: ReservedStructName, root: unknown): void {
    rename_reserved_nodes(struct_name, root, (_reserved, message_key) => i18n.global.t(message_key))
}

/** 用意されたノードの表示名を、言語によらない内部の値へ戻す。保存の直前に、画面のツリーではなくコピーへ使う */
export function restore_reserved_struct_names(structs: Partial<Record<ReservedStructName, unknown>>): void {
    for (const struct_name of Object.keys(RESERVED_STRUCTS) as Array<ReservedStructName>) {
        if (structs[struct_name]) {
            rename_reserved_nodes(struct_name, structs[struct_name], (reserved) => reserved)
        }
    }
}
