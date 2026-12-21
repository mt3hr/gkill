'use strict'

import { i18n } from '@/i18n'
import { normalize_kftl_amount_text, parse_kftl_integer } from '../kftl-number-text'
import { KFTLStatementLine } from '../kftl-statement-line'
import type { KFTLStatementLineContext } from '../kftl-statement-line-context'
import { generate_nlog_block_next_constructor, type KFTLNlogBlock } from './kftl-nlog-block'

export class KFTLNlogAmountStatementLine extends KFTLStatementLine {

    constructor(line_text: string, context: KFTLStatementLineContext, block: KFTLNlogBlock) {
        super(line_text, context)
        // target_id は支払いのまま。次の行がタグ行やテキストブロックなら、
        // その支払いに付いたうえでブロックの中に留まる
        context.set_next_statement_line_target_id(context.get_this_statement_line_target_id())
        context.set_next_statement_line_constructor(generate_nlog_block_next_constructor(this.get_context().get_next_statement_line_text(), block))
    }

    get_label_name(_context: KFTLStatementLineContext): string {
        const line_text = this.get_context().get_this_statement_line_text()
        if (line_text == "" || line_text == "\n") {
            return i18n.global.t("KFTL_NLOG_AMOUNT_LABEL_TITLE")
        }
        // 小数は切り捨てずに「金額が不正」にする（サーバも整数だけを通す）
        const amount = parse_kftl_integer(normalize_kftl_amount_text(line_text))
        if (amount === null) {
            return i18n.global.t("KFTL_NLOG_INVALID_AMOUNT_LABEL_TITLE")
        }
        return i18n.global.t(0 < amount ? "KFTL_NLOG_IN_LABEL_TITLE" : "KFTL_NLOG_OUT_LABEL_TITLE")
    }

}
