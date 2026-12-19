'use strict'

import type { KyouChangeChannel } from "@/classes/kyou-change-bus"
import type { GkillPropsBase } from "./gkill-props-base"

/**
 * 普段使う rykv 画面。
 *
 * **モードのフラグを持たない。** このビューは「編集できる rykv」専用で、
 * 列の中身は `rykv-columns-view.vue` に、HTML 出力は `exported-rykv-view.vue` に、
 * 共有ページは `shared-rykv-view.vue` に分かれている。
 * 読み取り専用かどうかは、子へ渡す値をリテラルで書くことで表す。
 */
export interface RykvViewProps extends GkillPropsBase {
    app_title_bar_height: number
    app_content_height: number
    app_content_width: number
    // ポート(rudbeckia)のフローティングダイアログの中で描かれている。
    // このビューは単独ページとしても使われるので、デフォルトは false。
    // true のとき: 自前のFABを出さない(ポートのFABが唯一)、Enter/Ctrl+Vの
    // ショートカットを登録しない(windowレベルなので枚数ぶん多重登録される)、
    // 画面切替メニューはページ遷移せず requested_navigate_page を emit する
    is_hosted_in_dialog: boolean
    // 列の検索条件とスクロール位置の保存キーの枝番。単独ページと1枚目は空文字
    // （＝従来キーそのまま）。ポートで2枚目以降を開くときだけ '2' / '3' … が入る。
    // 分けないと2枚目が1枚目の列条件を上書きする
    column_state_instance_key: string
    // 画面をまたいだ変更通知の送受信に使うもの。null は「単独ページとして動く」＝通知の送信も受信もしない。
    // ポート(rudbeckia)で開いたときだけ非 null が入る
    kyou_change_channel: KyouChangeChannel | null
    // ApplicationConfigの取得に失敗した。読み込み中オーバーレイを
    // スピナーからエラー表示＋再試行へ差し替えるために使う
    application_config_load_failed: boolean
}
