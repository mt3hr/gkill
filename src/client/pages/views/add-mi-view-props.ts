'use strict'

import type { GkillPropsBase } from "./gkill-props-base"

export interface AddMiViewProps extends GkillPropsBase {
    /** 最初に選んでおくボード名。空ならデフォルトのボード */
    initial_board_name?: string
}
