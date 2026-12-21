'use strict'

import { i18n } from '@/i18n'
import { kind_of_data_type, type KyouCalendarKind } from '@/classes/kyou-calendar-model'

/** 記録の種類の表示名（「メモ」「支出」など）。プラグインは種類の名前が無いので保管場所の名前を使う */
export function kyou_kind_name(kind: KyouCalendarKind, rep_name: string): string {
    switch (kind) {
        case 'timeis': return i18n.global.t('REP_TYPE_TIMEIS')
        case 'mi': return i18n.global.t('REP_TYPE_MI')
        case 'mirekyou': return i18n.global.t('REP_TYPE_MIREKYOU')
        case 'kmemo': return i18n.global.t('REP_TYPE_KMEMO')
        case 'kc': return i18n.global.t('REP_TYPE_KC')
        case 'urlog': return i18n.global.t('REP_TYPE_URLOG')
        case 'nlog': return i18n.global.t('REP_TYPE_NLOG')
        case 'lantana': return i18n.global.t('REP_TYPE_LANTANA')
        case 'idf': return i18n.global.t('REP_TYPE_FILES')
        case 'git_commit_log': return i18n.global.t('KYOU_CALENDAR_KIND_GIT_COMMIT_LOG_TITLE')
        case 'rekyou': return i18n.global.t('REP_TYPE_REKYOU')
        case 'plugin': return rep_name
    }
}

/** 新しいアカウントに最初から用意される、ファイルの保管場所の名前（サーバの initializeNewUserReps と同じ） */
const DEFAULT_FILES_REP_NAME = 'Files'

/**
 * 記録のカードの右上に出す名前。
 *
 * 保管場所の名前（`Kmemo` などのファイル名）は利用者には意味が伝わらないので、種類の名前を出す。
 * ただし git のリポジトリ・ファイルのフォルダ・プラグインは、保管場所の名前そのものが
 * 「どのリポジトリか」「どのフォルダか」を表すので、そのまま出す。
 */
export function kyou_card_label(data_type: string, rep_name: string): string {
    const kind = kind_of_data_type(data_type)
    if (kind === 'git_commit_log' || kind === 'plugin' || (kind === 'idf' && rep_name !== DEFAULT_FILES_REP_NAME)) {
        return rep_name
    }
    return kyou_kind_name(kind, rep_name)
}
