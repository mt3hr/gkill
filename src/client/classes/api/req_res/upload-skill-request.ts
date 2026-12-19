'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

export class UploadSkillRequest extends GkillAPIRequest {
    // zip_base64 は zip か SKILL.md 単体の中身（どちらかはサーバが中身で見分ける）。FileReader.readAsDataURL の結果（data URI）をそのまま入れてよい
    zip_base64: string
    // dry_run が true なら置き換えずに、何が起きるかだけが返る（確認のための1回目の要求）
    dry_run: boolean

    constructor() {
        super()
        this.zip_base64 = ""
        this.dry_run = false
    }
}
