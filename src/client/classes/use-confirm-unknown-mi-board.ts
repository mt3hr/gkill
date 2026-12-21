'use strict'

import { ref, type Ref } from 'vue'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import { append_mi_board_to_struct, board_exists_in_mi_board_struct } from '@/classes/mi-board-struct'
import type { ComponentRef } from '@/classes/component-ref'

/**
 * デフォルトのボードの名前。設定が空なら追加画面と同じく "Inbox" を使う
 * (`use-add-mi-view.ts` のボード名の初期値と同じ規則。片方だけ変えると、追加画面が選んだボードで確認が出る)。
 */
export function resolve_default_mi_board_name(application_config: ApplicationConfig): string {
    return application_config.mi_default_board !== "" ? application_config.mi_default_board : "Inbox"
}

/**
 * 新しいボード名を検出したときの確認処理。
 *
 * ボードはサーバに独立したエンティティとして存在せず、
 * 「その名前のタスクが1件でもあること」から導出される
 * （`usecase/mi.go` の GetMiBoardList が Mi と MiReKyou の board_name を集めるだけ）。
 * つまりサーバ側では検証しようがなく、ボード名の打ち間違いは警告を出さずに新しいボードになってしまう。
 * タグの `CONFIRM_UNKNOWN_TAG_*`（use-add-tag-view.ts / use-kftl-view.ts）と同じ形で、
 * クライアント側で保存前に確認を挟む。
 *
 * 判定は ApplicationConfig のボードツリーに対して行う（タグ用の処理が tag_struct を見るのと同じ）。
 * ツリーは起動時の `append_not_found_mi_boards()` で実在するボードが追加されているので、
 * 追加のリクエストは要らない。
 * 「ツリーに出ているボード」＝ユーザが持っているボードなので、そこへ入れるときに
 * 「新しいボードです」と聞かないのが正しい（タスクが0件になったボードもツリーには残る）。
 * 仮想の「すべて」ノードもツリーに居るので既存扱いになるが、
 * これは mi ページに常時出ている列なので「新しいボードです」と聞くほうが不自然。
 */
export function useConfirmUnknownMiBoard(options: {
    application_config: () => ApplicationConfig,
}) {
    const { application_config } = options

    // ── Template refs ──
    const confirm_unknown_mi_board_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const unknown_mi_boards: Ref<Array<string>> = ref([])

    // 「＋」の画面で作った名前。新しいボードを作ると分かって入れた名前なので、保存のときにもう一度聞かない
    const created_board_names = new Set<string>()

    // ── Business logic ──
    /** 「＋」の画面で作ったボード名を覚える */
    function note_created_mi_board(board_name: string): void {
        created_board_names.add(board_name)
    }

    /** 渡されたボード名のうち、ボードツリーに無いものを重複なく返す */
    function collect_unknown_mi_boards(candidates: Array<string>): Array<string> {
        const struct = application_config().mi_board_struct
        const default_board = resolve_default_mi_board_name(application_config())
        const unknown = new Array<string>()
        for (const candidate of candidates) {
            // ボード名を書かなかったときはデフォルトのボードにフォールバックするだけなので、
            // ユーザが新しいボード名を入力したことにはならない
            if (candidate === "") {
                continue
            }
            // デフォルトのボードは追加画面が最初から候補に入れて選んであるボードで、利用者が作った名前ではない。
            // ボードツリーはタスクのあるボードからしか育たないので、タスクが0件のうち(初回)はデフォルトのボードがツリーに無く、
            // 聞かなくてよいのに「新しいボードです」と聞いていた
            if (candidate === default_board) {
                continue
            }
            if (unknown.includes(candidate)) {
                continue
            }
            if (board_exists_in_mi_board_struct(candidate, struct)) {
                continue
            }
            if (created_board_names.has(candidate)) {
                // 次にこのボードへ入れるときも聞かないように、確認を通したときと同じくツリーへ足しておく
                append_mi_board_to_struct(candidate, struct)
                continue
            }
            unknown.push(candidate)
        }
        return unknown
    }

    function open_confirm(unknown: Array<string>): void {
        unknown_mi_boards.value = unknown
        confirm_unknown_mi_board_dialog.value?.show()
    }

    /** 確認を閉じたあとの後片付け。ダイアログ自身は既に閉じている */
    function close_confirm(): void {
        unknown_mi_boards.value = []
    }

    /**
     * 確認を通したボードをその場でボードツリーへ足す。
     * ツリーを基準に判定するので、足しておかないと同じボードへ2件目を入れるときにまた確認が出る。
     * `close_confirm()` より先に呼ぶこと（`unknown_mi_boards` を読むため）
     */
    function remember_confirmed_mi_boards(): void {
        const struct = application_config().mi_board_struct
        for (const board_name of unknown_mi_boards.value) {
            append_mi_board_to_struct(board_name, struct)
        }
    }

    // ── Return ──
    return {
        // Template refs
        confirm_unknown_mi_board_dialog,

        // State
        unknown_mi_boards,

        // Business logic
        note_created_mi_board,
        collect_unknown_mi_boards,
        open_confirm,
        close_confirm,
        remember_confirmed_mi_boards,
    }
}
