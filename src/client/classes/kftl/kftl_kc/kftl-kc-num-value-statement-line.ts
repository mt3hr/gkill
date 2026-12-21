'use strict'

import { i18n } from '@/i18n'
import { normalize_kftl_number_text, parse_kftl_number } from '../kftl-number-text'
import { KFTLStatementLine } from '../kftl-statement-line'
import { KFTLStatementLineConstructorFactory } from '../kftl-statement-line-constructor-factory'
import type { KFTLStatementLineContext } from '../kftl-statement-line-context'

export class KFTLKCNumValueStatementLine extends KFTLStatementLine {

    constructor(line_text: string, context: KFTLStatementLineContext) {
        super(line_text, context)
        context.set_next_statement_line_target_id(context.get_this_statement_line_target_id())
        context.set_next_statement_line_constructor(KFTLStatementLineConstructorFactory.get_instance().generate_none_constructor(context.get_next_statement_line_text()))
    }

    get_label_name(_context: KFTLStatementLineContext): string {
        const num_value = parse_kftl_number(normalize_kftl_number_text(this.get_context().get_this_statement_line_text()))
        return i18n.global.t(num_value === null ? "KFTL_KC_INVALID_NUM_VALUE_TITLE" : "KFTL_KC_NUM_VALUE_TITLE")
    }
}
