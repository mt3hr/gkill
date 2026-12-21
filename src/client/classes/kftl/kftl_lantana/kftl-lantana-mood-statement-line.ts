'use strict'

import { i18n } from '@/i18n'
import { normalize_kftl_number_text, parse_kftl_integer } from '../kftl-number-text'
import { KFTLStatementLine } from '../kftl-statement-line'
import { KFTLStatementLineConstructorFactory } from '../kftl-statement-line-constructor-factory'
import type { KFTLStatementLineContext } from '../kftl-statement-line-context'

export class KFTLLantanaMoodStatementLine extends KFTLStatementLine {

    constructor(line_text: string, context: KFTLStatementLineContext) {
        super(line_text, context)
        context.set_next_statement_line_target_id(context.get_this_statement_line_target_id())
        context.set_next_statement_line_constructor(KFTLStatementLineConstructorFactory.get_instance().generate_none_constructor(context.get_next_statement_line_text()))
    }

    get_label_name(_context: KFTLStatementLineContext): string {
        const mood = parse_kftl_integer(normalize_kftl_number_text(this.get_context().get_this_statement_line_text()))
        // 0 は正しい気分値（星なし）
        const is_valid = mood !== null && 0 <= mood && mood <= 10
        return i18n.global.t(is_valid ? "KFTL_LANTANA_MOOD_VALUE_TITLE" : "KFTL_LANTANA_INVALID_MOOD_VALUE_TITLE")
    }
}
