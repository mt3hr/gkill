'use strict'

import { i18n } from '@/i18n'
import { GkillAPI } from '@/classes/api/gkill-api'
import { KFTLStatementLine } from '../kftl-statement-line'
import type { KFTLStatementLineContext } from '../kftl-statement-line-context'
import { KFTLNlogAmountStatementLine } from './kftl-nlog-amount-statement-line'
import type { KFTLNlogBlock } from './kftl-nlog-block'

/**
 * 支出ブロックの品名行。ここが1件の支払いの始まりになる。
 *
 * 支払いごとに target_id を新しく発行するので、金額行のあとに書いたタグ・テキストは
 * 汎用のタグ行・テキスト行のまま「その支払い」に付く
 */
export class KFTLNlogTitleStatementLine extends KFTLStatementLine {

    private block: KFTLNlogBlock

    constructor(line_text: string, context: KFTLStatementLineContext, block: KFTLNlogBlock) {
        super(line_text, context)
        this.block = block
        const payment_id = GkillAPI.get_gkill_api().generate_uuid()
        context.set_this_statement_line_target_id(payment_id)
        context.set_next_statement_line_target_id(payment_id)
        context.set_next_statement_line_constructor((line_text: string, context: KFTLStatementLineContext) => new KFTLNlogAmountStatementLine(line_text, context, block))
    }

    get_label_name(_context: KFTLStatementLineContext): string {
        return i18n.global.t("KFTL_NLOG_TITLE_TITLE")
    }

}
