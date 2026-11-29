'use strict'

import { GkillAPIResponse } from '../gkill-api-response'
import type { KyouMCPDTO } from './kyou-mcp-dto'

export class GetKyousMCPResponse extends GkillAPIResponse {

    kyous: Array<KyouMCPDTO>

    has_more: boolean

    next_cursor: string

    constructor() {
        super()
        this.kyous = new Array<KyouMCPDTO>()
        this.has_more = false
        this.next_cursor = ''
    }
}
