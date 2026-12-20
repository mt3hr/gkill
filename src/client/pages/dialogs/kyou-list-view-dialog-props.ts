'use strict'

import type { InfoIdentifier } from "@/classes/datas/info-identifier"
import type { Kyou } from "@/classes/datas/kyou"
import type { FindKyouQuery } from "@/classes/api/find_query/find-kyou-query"
import type { SemanticLocation } from "@/classes/semantic-location"
import type { GkillPropsBase } from "../views/gkill-props-base"

export interface KyouListViewDialogProps extends GkillPropsBase {
    highlight_targets: Array<InfoIdentifier>
    list_height: number
    enable_context_menu: boolean
    enable_dialog: boolean
    force_show_latest_kyou_info: boolean
    show_rep_name: boolean
    /**
     * このダイアログが自分でrykvダイアログをホストするか（デフォルト: true）。
     *
     * 自分でホストすると、中で起きたタグ追加等の requested_reload_kyou が
     * このダイアログのサブツリー内で完結するので、保持しているリストに反映できる。
     * false にすると従来どおり requested_open_rykv_dialog を親へ中継する
     * （v-virtual-scroll の行使い回しでこのダイアログごとunmountされる場合の代わりの方法）。
     */
    host_rykv_dialogs?: boolean
    /** 一覧の元になった検索条件（省略すると条件なし）。並び順と、行に出す日時を決めるのに使う */
    query?: FindKyouQuery
    semantic_locations?: Record<string, SemanticLocation>
    /** 一覧が空のときに出す文 */
    empty_message?: string
    /**
     * 似た記録をたどる一覧（use-similar-kyous-dialog.ts）が渡す。
     * navigate_similar を渡すと、中で選んだ「類似検索」は新しいダイアログを開かずにこれを呼ぶ。
     * go_back は1つ前の一覧へ戻して true を返す。戻る先が無ければ false（ダイアログが閉じる）
     */
    navigate_similar?: (kyou: Kyou) => void
    can_go_back?: boolean
    go_back?: () => boolean
}
