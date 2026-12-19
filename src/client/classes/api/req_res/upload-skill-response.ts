'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

// SkillReplacePlan はアップロードで置き換えたときに何が起きるか。
// スキル名は SKILL.md の frontmatter の name で決まる。
export class SkillReplacePlan {
    name: string
    is_new: boolean
    added: Array<string>
    removed: Array<string>
    changed: Array<string>
    ignored: Array<string>
    // manifest_only は SKILL.md 単体のアップロードだったことを示すフラグ。既存の付属ファイルは残る（removed は常に空）
    manifest_only: boolean

    constructor() {
        this.name = ""
        this.is_new = false
        this.added = new Array<string>()
        this.removed = new Array<string>()
        this.changed = new Array<string>()
        this.ignored = new Array<string>()
        this.manifest_only = false
    }
}

export class UploadSkillResponse extends GkillAPIResponse {
    plan: SkillReplacePlan | null
    // applied は実際に置き換えたか（dry_run なら false）
    applied: boolean

    constructor() {
        super()
        this.plan = null
        this.applied = false
    }
}
