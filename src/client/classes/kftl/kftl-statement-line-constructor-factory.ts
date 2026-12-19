'use strict'

import type { KFTLStatementLine } from "./kftl-statement-line"
import type { KFTLStatementLineContext } from "./kftl-statement-line-context"
import { KFTLKmemoStatementLine } from "./kftl_kmemo/kftl-kmemo-statement-line"
import { KFTLStartKCStatementLine } from "./kftl_kc/kftl-start-kc-statement-line"
import { KFTLStartLantanaStatementLine } from "./kftl_lantana/kftl-start-lantana-statement-line"
import { KFTLStartMiStatementLine } from "./kftl_mi/kftl-start-mi-statement-line"
import { KFTLNlogTitleStatementLine } from "./kftl_nlog/kftl-nlog-title-statement-line"
import type { KFTLNlogBlock } from "./kftl_nlog/kftl-nlog-block"
import { KFTLStartNlogStatementLine } from "./kftl_nlog/kftl-start-nlog-statement-line"
import { KFTLNoneStatementLine } from "./kftl_none/kftl-none-statement-line"
import { KFTLRelatedTimeStatementLine } from "./kftl_related_time/kftl-related-time-statement-line"
import { KFTLSplitAndNextSecondStatementLine } from "./kftl_split/kftl-split-and-next-second-statement-line"
import { KFTLSplitStatementLine } from "./kftl_split/kftl-split-statement-line"
import { KFTLTagStatementLine } from "./kftl_tag/kftl-tag-statement-line"
import { KFTLStartTextStatementLine } from "./kftl_text/kftl-start-text-statement-line"
import { KFTLStartMiReKyouStatementLine } from "./kftl_mirekyou/kftl-start-mi-re-kyou-statement-line"
import { KFTLStartTimeIsStatementLine } from "./kftl_timeis/kftl-start-time-is-statement-line"
import { KFTLStartTimeIsEndStatementLine } from "./kftl_timeis/kftl_timeis_end/kftl-start-time-is-end-statement-line"
import { KFTLStartTimeIsEndIfExistStatementLine } from "./kftl_timeis/kftl_timeis_end/kftl_timeis_end_exist/kftl-start-time-is-end-if-exist-statement-line"
import { KFTLStartTimeIsEndByTagStatementLine } from "./kftl_timeis/kftl_timeis_end/kftl_timeis_end_tag/kftl-start-time-is-end-by-tag-statement-line"
import { KFTLStartTimeIsEndByTagIfExistStatementLine } from "./kftl_timeis/kftl_timeis_end/kftl_timeis_end_tag_exist/kftl-start-time-is-end-by-tag-if-exist-statement-line"
import { KFTLStartTimeIsStartStatementLine } from "./kftl_timeis/kftl_timeis_start/kftl-start-time-is-start-statement-line"
import { KFTLStartURLogStatementLine } from "./kftl_urlog/kftl-start-ur-log-statement-line"
import { KFTLURLogTitleStatementLine } from "./kftl_urlog/kftlur-log-title-statement-line"
import { KFTLStartRepeatStatementLine } from './kftl_repeat/kftl-start-repeat-statement-line'
import { is_repeat_prefix_with_argument } from './kftl-prefixes'

export class KFTLStatementLineConstructorFactory {

    private static instance: KFTLStatementLineConstructorFactory = new KFTLStatementLineConstructorFactory()

    private prev_line_is_meta_info: boolean

    private constructor() {
        this.prev_line_is_meta_info = false
    }

    static get_instance(): KFTLStatementLineConstructorFactory {
        return this.instance
    }

    reset(): void {
        this.prev_line_is_meta_info = true
    }

    generate_none_constructor(line_text: string): { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine } {
        return this.generate_default_constructor(line_text, (line_text: string, context: KFTLStatementLineContext) => {
            this.prev_line_is_meta_info = true
            return new KFTLNoneStatementLine(line_text, context)
        })
    }

    generate_kmemo_constructor(line_text: string): { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine } {
        return this.generate_default_constructor(line_text, (line_text: string, context: KFTLStatementLineContext) => {
            this.prev_line_is_meta_info = false
            return new KFTLKmemoStatementLine(line_text, context)
        })
    }

    generate_nlog_constructor(line_text: string, block: KFTLNlogBlock): { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine } {
        return this.generate_default_constructor(line_text, (line_text: string, context: KFTLStatementLineContext) => {
            this.prev_line_is_meta_info = false
            return new KFTLNlogTitleStatementLine(line_text, context, block)
        })
    }

    generate_urlog_title_constructor(line_text: string): { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine } {
        return this.generate_default_constructor(line_text, (line_text: string, context: KFTLStatementLineContext) => {
            this.prev_line_is_meta_info = false
            return new KFTLURLogTitleStatementLine(line_text, context)
        })
    }

    private generate_default_constructor(line_text: string, last_func: { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine }): { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine } {
        if (KFTLTagStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => { return new KFTLTagStatementLine(line_text, context, this.prev_line_is_meta_info) }
        }
        if (KFTLStartTextStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => { return new KFTLStartTextStatementLine(line_text, context, this.prev_line_is_meta_info) }
        }
        if (KFTLStartMiReKyouStatementLine.is_this_type(line_text)) {
            // リポストタスクはKyou本体ではなく付随情報なので、Tag/StartTextと同じく
            // prev_line_is_meta_info は書き換えずに渡すだけにする
            return (line_text: string, context: KFTLStatementLineContext) => { return new KFTLStartMiReKyouStatementLine(line_text, context, this.prev_line_is_meta_info) }
        }
        if (KFTLStartRepeatStatementLine.is_this_type(line_text) || is_repeat_prefix_with_argument(line_text)) {
            // **「？」の判定より前に置くこと。** 後ろだと「？？」が関連時刻行として読まれてしまう。
            // 完全一致だけをブロックの開始にし、「？？ 金 3」のように引数を同じ行に書いたものは
            // 開始行自身が行エラーにする（以降の行の読み方は変えない）
            return (line_text: string, context: KFTLStatementLineContext) => new KFTLStartRepeatStatementLine(line_text, context, this.prev_line_is_meta_info)
        }
        if (KFTLRelatedTimeStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => { return new KFTLRelatedTimeStatementLine(line_text, context, this.prev_line_is_meta_info) }
        }
        if (KFTLSplitStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = true
                return new KFTLSplitStatementLine(line_text, context)
            }
        }
        if (KFTLSplitAndNextSecondStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = true
                return new KFTLSplitAndNextSecondStatementLine(line_text, context)
            }
        }
        if (KFTLStartKCStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartKCStatementLine(line_text, context)
            }
        }
        if (KFTLStartMiStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartMiStatementLine(line_text, context)
            }
        }
        if (KFTLStartLantanaStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartLantanaStatementLine(line_text, context)
            }
        }
        if (KFTLStartNlogStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartNlogStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsStartStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsStartStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsEndStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsEndStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsEndIfExistStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsEndIfExistStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsEndByTagStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsEndByTagStatementLine(line_text, context)
            }
        }
        if (KFTLStartTimeIsEndByTagIfExistStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartTimeIsEndByTagIfExistStatementLine(line_text, context)
            }
        }
        if (KFTLStartURLogStatementLine.is_this_type(line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => {
                this.prev_line_is_meta_info = false
                return new KFTLStartURLogStatementLine(line_text, context)
            }
        }
        return last_func
    }
}


