'use strict'

import { i18n } from '@/i18n'
import { KFTLStatementLine } from '../kftl-statement-line'
import type { KFTLStatementLineContext } from '../kftl-statement-line-context'
import { KFTLEndMiReKyouStatementLine } from './kftl-end-mi-re-kyou-statement-line'
import { KFTLStartRepeatStatementLine } from '../kftl_repeat/kftl-start-repeat-statement-line'
import { KFTLMiReKyouNoneStatementLine } from './kftl-mi-re-kyou-none-statement-line'
import { KFTL_ASCII_TAG_PREFIX, matches_prefix } from '../kftl-prefixes'

// ブロックの次の行を組み立てる関数。項目行(ボード名・見積開始・見積終了・期日)ごとに中身が違う
export type KFTLMiReKyouNextLineConstructor = { (line_text: string, context: KFTLStatementLineContext): KFTLStatementLine }

/**
 * リポストタスクのブロックの中のタグ行。
 *
 * ここで足したタグは対象のKyouではなくMiReKyou自身に付く。
 * target_idを切り替えるのではなく、保持しているリクエストへ直接add_tagする
 * (target_idは対象のKyouのままブロックを通り抜けるので、閉じたあとのタグは対象に付く)。
 *
 * タグ行は項目行の位置を消費しないので、ボード名の前でも後でも、項目行の合間でも書ける。
 */
export class KFTLMiReKyouTagStatementLine extends KFTLStatementLine {

    constructor(line_text: string, context: KFTLStatementLineContext, prev_line_is_meta_info: boolean, next_field_constructor: KFTLMiReKyouNextLineConstructor) {
        super(line_text, context)
        context.set_is_next_prototype(context.is_this_prototype())
        context.set_next_statement_line_target_id(context.get_this_statement_line_target_id())
        context.set_next_statement_line_constructor(KFTLMiReKyouTagStatementLine.generate_next_constructor(context.get_next_statement_line_text(), prev_line_is_meta_info, next_field_constructor))
    }

    get_label_name(_context: KFTLStatementLineContext): string {
        return i18n.global.t("KFTL_TAG_LABEL_TITLE")
    }

    /**
     * ブロックの中の「次の行」を決める先読み。
     *
     * 閉じる行 > タグ行 > 次の項目行 の順に見る。
     * タグ行は項目の位置を消費しないので、タグを挟んでも次の非タグ行が次の項目になる。
     */
    static generate_next_constructor(next_line_text: string, prev_line_is_meta_info: boolean, next_field_constructor: KFTLMiReKyouNextLineConstructor): KFTLMiReKyouNextLineConstructor {
        if (KFTLEndMiReKyouStatementLine.is_this_type(next_line_text)) {
            return (line_text: string, context: KFTLStatementLineContext) => new KFTLEndMiReKyouStatementLine(line_text, context, prev_line_is_meta_info)
        }
        if (KFTLStartRepeatStatementLine.is_this_type(next_line_text)) {
            // タグ行と同じく項目の位置を消費しない。閉じたら同じ項目位置へ戻る。
            // **付け先を明示する** ―― ブロックの中の target_id は「タスク化される元の記録」を
            // 指していて、引かせると元の記録のほうが繰り返される
            return (line_text: string, context: KFTLStatementLineContext) => new KFTLStartRepeatStatementLine(
                line_text, context, prev_line_is_meta_info,
                (next_text: string) => KFTLMiReKyouTagStatementLine.generate_next_constructor(next_text, prev_line_is_meta_info, next_field_constructor))
        }
        if (matches_prefix(next_line_text, "KFTL_TAG_PREFIX", KFTL_ASCII_TAG_PREFIX)) {
            return (line_text: string, context: KFTLStatementLineContext) => new KFTLMiReKyouTagStatementLine(line_text, context, prev_line_is_meta_info, next_field_constructor)
        }
        return next_field_constructor
    }

    /**
     * 項目行を書き終えたあとの「次の行」。タグ行か閉じる行しか来られない。
     * それ以外の行は「**********」の行として作られてapply時に誤りのある行になる。
     *
     * ここで残りの行を受けるクラスをタグ行にすると、行ラベルの先読みが「タグ」を上限(50行)ぶん並べる。
     * 書いてもいない後置タグを並べないため、残りの行を受けるクラスは KFTLMiReKyouNoneStatementLine にする
     * (実際にタグ行を書けば下の generate_next_constructor がタグ行を組み立てるので、
     * 後置タグはこれまでどおり書ける)
     */
    static generate_after_last_field_constructor(next_line_text: string, prev_line_is_meta_info: boolean): KFTLMiReKyouNextLineConstructor {
        const stay_in_block: KFTLMiReKyouNextLineConstructor = (line_text: string, context: KFTLStatementLineContext) => new KFTLMiReKyouNoneStatementLine(line_text, context, (next_line_text: string) => KFTLMiReKyouTagStatementLine.generate_after_last_field_constructor(next_line_text, prev_line_is_meta_info))
        return KFTLMiReKyouTagStatementLine.generate_next_constructor(next_line_text, prev_line_is_meta_info, stay_in_block)
    }
}
