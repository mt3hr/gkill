'use strict'

import { ref, watch, type Ref } from 'vue'
import { GkillAPI } from '@/classes/api/gkill-api'
import {
    RUDBECKIA_PAGE_DIALOG_CASCADE_SLOT_COUNT,
    RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND,
    type OpenedRudbeckiaPageDialog,
    type RudbeckiaPageKind,
} from '@/pages/views/rudbeckia-page-kind'
import { build_rudbeckia_page_dialog_host_relay } from '@/classes/rudbeckia-hosted-view-relay'
import type { RudbeckiaPageDialogHostEmits } from '@/pages/views/rudbeckia-page-dialog-host-emits'

/**
 * ポート（開発コード rudbeckia）が開いている画面ウィンドウの一覧を持つ。
 *
 * `kftl-dialog-host` と同じ形（配列へ push して開き、`closed` で splice）。
 * ホストコンポーネントが `show(kind)` を expose するので、
 * ポート側は `page_dialog_host.value?.show('rykv')` と呼ぶだけでよい。
 */
/** 開いているウィンドウ（種類と番号）を覚えておく localStorage のキー。再読込のあとに開き直すのに使う */
export const RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY = 'gkill_rudbeckia_opened_page_dialogs'
/**
 * 開き直すときの、1枚ごとの間隔（ミリ秒）。
 * 一度に全部開くと、各ウィンドウの最初の検索が同時に走ってサーバとブラウザの両方が重くなるので、少しずつ開く
 */
export const RUDBECKIA_RESTORE_INTERVAL_MS = 400

const RUDBECKIA_PAGE_KINDS: ReadonlyArray<RudbeckiaPageKind> = ['rykv', 'mi', 'playing', 'dashboard']

type SavedRudbeckiaPageDialog = Pick<OpenedRudbeckiaPageDialog, 'kind' | 'slot_index' | 'cascade_index'>

/** 保存した一覧を読む。形の合わないもの・上限を超える番号は捨てる */
export function load_saved_rudbeckia_page_dialogs(): Array<SavedRudbeckiaPageDialog> {
    let parsed: unknown
    try {
        parsed = JSON.parse(localStorage.getItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY) ?? '[]')
    } catch {
        return []
    }
    if (!Array.isArray(parsed)) {
        return []
    }
    const result = new Array<SavedRudbeckiaPageDialog>()
    for (const item of parsed) {
        if (item === null || typeof item !== 'object') continue
        const { kind, slot_index, cascade_index } = item as Record<string, unknown>
        if (!RUDBECKIA_PAGE_KINDS.includes(kind as RudbeckiaPageKind)) continue
        if (!Number.isInteger(slot_index) || (slot_index as number) < 0 || (slot_index as number) >= RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND) continue
        if (!Number.isInteger(cascade_index) || (cascade_index as number) < 0) continue
        // 同じ種類・同じ番号が2つあると位置とサイズの保存キーを奪い合うので、後のほうを捨てる
        if (result.some(saved => saved.kind === kind && saved.slot_index === slot_index)) continue
        result.push({ kind: kind as RudbeckiaPageKind, slot_index: slot_index as number, cascade_index: cascade_index as number })
    }
    return result
}

export function useRudbeckiaPageDialogHost(options: {
    emits: RudbeckiaPageDialogHostEmits,
}) {
    const { emits } = options

    // ── State refs ──
    const opened_dialogs: Ref<Array<OpenedRudbeckiaPageDialog>> = ref([])

    // 上限に達したときに前へ出す先。**ダイアログの id で引く。**
    // v-for に文字列の ref を付けた配列は、元の配列と同じ順に並ぶ保証が無い（Vue の仕様）ので、
    // opened_dialogs の添字で引くと別のウィンドウを取ることがある
    const dialog_refs_by_id = new Map<string, { focus?: () => unknown }>()

    /** テンプレートの関数 ref から呼ぶ。外れたとき（null）は消す */
    function set_dialog_ref(dialog_id: string, instance: unknown): void {
        if (instance) {
            dialog_refs_by_id.set(dialog_id, instance as { focus?: () => unknown })
        } else {
            dialog_refs_by_id.delete(dialog_id)
        }
    }

    // ── Business logic ──
    /** その種類で空いている最小の番号。閉じたら空くので使い回す */
    function next_slot_index(kind: RudbeckiaPageKind): number {
        const used = new Set(opened_dialogs.value
            .filter(dialog => dialog.kind === kind)
            .map(dialog => dialog.slot_index))
        for (let index = 0; index < RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND; index++) {
            if (!used.has(index)) {
                return index
            }
        }
        return RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND - 1
    }

    /**
     * ずらす量を決める番号。**種類をまたいで**空いている最小の番号を取る。
     * slot_index は種類ごとの番号なので、そのまま使うと4種類とも 0 になって
     * ウィンドウが完全に重なる
     */
    function next_cascade_index(): number {
        const used = new Set(opened_dialogs.value.map(dialog => dialog.cascade_index))
        for (let index = 0; index < RUDBECKIA_PAGE_DIALOG_CASCADE_SLOT_COUNT; index++) {
            if (!used.has(index)) {
                return index
            }
        }
        return opened_dialogs.value.length % RUDBECKIA_PAGE_DIALOG_CASCADE_SLOT_COUNT
    }

    function count_of(kind: RudbeckiaPageKind): number {
        return opened_dialogs.value.filter(dialog => dialog.kind === kind).length
    }

    /** ＋メニュー / 中の画面切替メニューから呼ばれる。呼ぶたびに1枚増える */
    function show(kind: RudbeckiaPageKind): void {
        if (count_of(kind) >= RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND) {
            focus_newest_dialog_of(kind)
            return
        }
        opened_dialogs.value.push({
            id: GkillAPI.get_instance().generate_uuid(),
            kind: kind,
            slot_index: next_slot_index(kind),
            cascade_index: next_cascade_index(),
        })
    }

    function close(dialog_id: string): void {
        for (let i = 0; i < opened_dialogs.value.length; i++) {
            if (opened_dialogs.value[i].id === dialog_id) {
                opened_dialogs.value.splice(i, 1)
                return
            }
        }
    }

    function focus_newest_dialog_of(kind: RudbeckiaPageKind): void {
        for (let i = opened_dialogs.value.length - 1; i >= 0; i--) {
            const dialog = opened_dialogs.value[i]
            if (dialog.kind !== kind) {
                continue
            }
            // show() は既に開いているウィンドウには何もしない（前へも出ない）。focus() で前面に出す
            dialog_refs_by_id.get(dialog.id)?.focus?.()
            return
        }
    }

    // ── 再読込のあとに開き直す ──
    //
    // 開いているウィンドウの種類と番号を覚えておき、ポートを開き直したら同じ番号で開く
    // （番号が同じなので、位置・サイズ・列の検索条件もそれぞれのウィンドウのものが戻る）。
    // 開き直している途中は保存しない（途中の一覧で上書きすると、もう一度再読込したときに足りなくなる）
    let is_restoring = false
    watch(opened_dialogs, (dialogs) => {
        if (is_restoring) return
        try {
            const saved: Array<SavedRudbeckiaPageDialog> = dialogs.map(dialog => ({
                kind: dialog.kind, slot_index: dialog.slot_index, cascade_index: dialog.cascade_index,
            }))
            localStorage.setItem(RUDBECKIA_OPENED_PAGE_DIALOGS_STORAGE_KEY, JSON.stringify(saved))
        } catch {
            // 保存できなくても開き直せないだけ
        }
    }, { deep: true })

    /** ポートが開いたあとに1回呼ぶ（ダイアログの履歴を空にした後。先に開くと、空にするときに閉じられる） */
    async function restore_opened_dialogs(): Promise<void> {
        const saved_dialogs = load_saved_rudbeckia_page_dialogs()
        if (saved_dialogs.length === 0) return
        is_restoring = true
        try {
            for (let i = 0; i < saved_dialogs.length; i++) {
                const saved = saved_dialogs[i]
                const is_slot_used = opened_dialogs.value.some(dialog => dialog.kind === saved.kind && dialog.slot_index === saved.slot_index)
                if (is_slot_used || count_of(saved.kind) >= RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND) continue
                const is_cascade_used = opened_dialogs.value.some(dialog => dialog.cascade_index === saved.cascade_index)
                opened_dialogs.value.push({
                    id: GkillAPI.get_instance().generate_uuid(),
                    kind: saved.kind,
                    slot_index: saved.slot_index,
                    cascade_index: is_cascade_used ? next_cascade_index() : saved.cascade_index,
                })
                if (i !== saved_dialogs.length - 1) {
                    await new Promise(resolve => setTimeout(resolve, RUDBECKIA_RESTORE_INTERVAL_MS))
                }
            }
        } finally {
            is_restoring = false
        }
    }

    // ── Event relay objects ──
    // どのウィンドウから来たかに依らないので、同じオブジェクトを全枚数へ配ってよい
    const dialogRelayHandlers = build_rudbeckia_page_dialog_host_relay(emits)

    // ── Return ──
    return {
        // State
        opened_dialogs,

        // Template ref
        set_dialog_ref,

        // Business logic
        show,
        close,
        restore_opened_dialogs,

        // Event relay objects
        dialogRelayHandlers,
    }
}
