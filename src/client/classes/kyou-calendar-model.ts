'use strict'

// rykv の件数カレンダーの「カレンダー表示」（Google カレンダー風の月・週・日）の描き分け。
// 画面に依存しない純関数だけを置く（テストはここを突く）。
//
// 入力は列の検索結果（focused_kyous_list）と、/api/get_kyous_mcp から取得した型別ペイロード。
// **検索結果の Kyou は型付きデータを持たない**（TimeIs の開始・終了、Mi の予定）ので、
// 期間を描くものにはペイロードが要る。どれを引くかは select_payload_targets が決める。
// 画像の idf も他の記録と同じく描く（外さない）。
//
// 検索結果の形（dev 環境で実測。rykv = for_mi:false）:
//   - TimeIs は timeis_start（開始時刻）と timeis_end（終了時刻）の2行で来る。実行中は timeis_start だけ
//   - Mi / MiReKyou は代表の1行だけ（mi_start / mi_check など。related_time は行の種類ごとに意味が違う）
//   - それ以外は1件1行
// どの形で来ても ID でまとめてから扱う（fold_kyous_by_id）。

import type { Kyou } from '@/classes/datas/kyou'
import type { KyouMCPDTO } from '@/classes/api/req_res/kyou-mcp-dto'

export type KyouCalendarDisplayMode = 'count' | 'calendar'
export type KyouCalendarViewType = 'month' | 'week' | 'day'

export type KyouCalendarKind =
    | 'timeis' | 'mi' | 'mirekyou' | 'kmemo' | 'kc' | 'urlog' | 'nlog'
    | 'lantana' | 'idf' | 'git_commit_log' | 'rekyou' | 'plugin'

// mirekyou_* は "mi" で始まるので長い順に判定する（kyou.ts の typed_data_prefixes と同じ理由）
const kind_prefixes: ReadonlyArray<[string, KyouCalendarKind]> = ([
    ['git', 'git_commit_log'],
    ['idf', 'idf'],
    ['kc', 'kc'],
    ['kmemo', 'kmemo'],
    ['lantana', 'lantana'],
    ['mi', 'mi'],
    ['mirekyou', 'mirekyou'],
    ['nlog', 'nlog'],
    ['rekyou', 'rekyou'],
    ['timeis', 'timeis'],
    ['urlog', 'urlog'],
] as Array<[string, KyouCalendarKind]>).sort((a, b) => b[0].length - a[0].length)

/** data_type から種類を決める。既知のプレフィックスに当たらなければプラグインの記録 */
export function kind_of_data_type(data_type: string): KyouCalendarKind {
    for (const [prefix, kind] of kind_prefixes) {
        if (data_type.startsWith(prefix)) {
            return kind
        }
    }
    return 'plugin'
}

/** 期間を持つ（ブロック・バーで描く）種類か */
export function is_period_kind(kind: KyouCalendarKind): boolean {
    return kind === 'timeis' || kind === 'mi' || kind === 'mirekyou'
}

/** 種類ごとのまとめ方のキー。プラグインは rep ごとに分ける（同じ「プラグイン」でも中身が違う） */
export function kind_key_of(kind: KyouCalendarKind, rep_name: string): string {
    return kind === 'plugin' ? `plugin:${rep_name}` : kind
}

// ── ペイロード ──

/** カレンダーが読む型別データ。DTO から表示に要る欄だけを Date へ直して持つ */
export interface KyouCalendarPayload {
    id: string
    kind: KyouCalendarKind
    /** 表示用の短い本文（題名・メモの1行目・ファイル名など）。無ければ空 */
    title: string
    start_time: Date | null
    end_time: Date | null
    limit_time: Date | null
    create_time: Date | null
    is_checked: boolean
}

function parse_date(value: string | null | undefined): Date | null {
    if (!value) {
        return null
    }
    const date = new Date(value)
    // Go のゼロ値（0001-01-01）は「値なし」として扱う
    if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) {
        return null
    }
    return date
}

function first_line(text: string | undefined): string {
    if (!text) {
        return ''
    }
    const line = text.split(/\r?\n/).find(l => l.trim() !== '') ?? ''
    return line.trim()
}

function join_nonblank(parts: Array<string | number | undefined | null>): string {
    return parts
        .filter(p => p !== undefined && p !== null && String(p).trim() !== '')
        .map(p => String(p).trim())
        .join(' ')
}

/** /api/get_kyous_mcp の DTO からペイロードを作る。payload が無い DTO は null */
export function payload_from_mcp_dto(dto: KyouMCPDTO): KyouCalendarPayload | null {
    const p = dto.payload
    if (!p) {
        return null
    }
    const kind = kind_of_payload(p.kind, dto.data_type)
    let title = ''
    switch (kind) {
        case 'timeis':
        case 'mi':
            title = p.title ?? ''
            break
        case 'kmemo':
            title = first_line(p.content)
            break
        case 'kc':
            title = join_nonblank([p.title, p.num_value])
            break
        case 'urlog':
            title = p.title || p.url || ''
            break
        case 'nlog':
            title = join_nonblank([p.shop, p.title, p.amount])
            break
        case 'lantana':
            title = p.mood === undefined ? '' : String(p.mood)
            break
        case 'idf':
            title = p.file_name ?? ''
            break
        case 'git_commit_log':
            title = first_line(p.commit_message)
            break
        default:
            title = ''
    }
    const is_timeis = kind === 'timeis'
    return {
        id: dto.id,
        kind,
        title,
        start_time: parse_date(is_timeis ? p.start_time : p.estimate_start_time),
        end_time: parse_date(is_timeis ? p.end_time : p.estimate_end_time),
        limit_time: parse_date(p.limit_time),
        create_time: parse_date(p.create_time),
        is_checked: p.is_checked === true,
    }
}

function kind_of_payload(payload_kind: string, data_type: string): KyouCalendarKind {
    switch (payload_kind) {
        case 'timeis': case 'mi': case 'mirekyou': case 'kmemo': case 'kc': case 'urlog':
        case 'nlog': case 'lantana': case 'idf': case 'git_commit_log': case 'rekyou': case 'plugin':
            return payload_kind
        default:
            return kind_of_data_type(data_type)
    }
}

/** DTO 群を ID でまとめてペイロードの表にする（行の種類ごとに同じ中身が複数来る） */
export function payloads_from_mcp_dtos(dtos: Array<KyouMCPDTO>): Map<string, KyouCalendarPayload> {
    const payloads = new Map<string, KyouCalendarPayload>()
    for (const dto of dtos) {
        if (payloads.has(dto.id)) {
            continue
        }
        const payload = payload_from_mcp_dto(dto)
        if (payload) {
            payloads.set(dto.id, payload)
        }
    }
    return payloads
}

/** ペイロードのキャッシュのキー。更新されたら取り直すので更新時刻まで含める */
export function payload_cache_key(kyou: Kyou): string {
    const update_time = kyou.update_time ? new Date(kyou.update_time).getTime() : 0
    return `${kyou.id}\u0000${update_time}`
}

// ── 列の検索結果を ID でまとめる ──

export interface KyouCalendarSource {
    /** ダイアログで開く Kyou（記録の行のどれか1つ。TimeIs は開始の行を選ぶ） */
    kyou: Kyou
    kind: KyouCalendarKind
    kind_key: string
    /** すべての行の related_time（ミリ秒） */
    times: Array<number>
}

export function fold_kyous_by_id(kyous: ReadonlyArray<Kyou>): Array<KyouCalendarSource> {
    const by_id = new Map<string, KyouCalendarSource>()
    for (const kyou of kyous) {
        if (!kyou || kyou.id === '') {
            continue
        }
        const time = new Date(kyou.related_time).getTime()
        const existing = by_id.get(kyou.id)
        if (existing) {
            existing.times.push(time)
            if (kyou.data_type === 'timeis_start') {
                existing.kyou = kyou
            }
            continue
        }
        const kind = kind_of_data_type(kyou.data_type)
        by_id.set(kyou.id, { kyou, kind, kind_key: kind_key_of(kind, kyou.rep_name), times: [time] })
    }
    return Array.from(by_id.values())
}

// ── 表示範囲 ──

export interface KyouCalendarRange {
    /** 含む */
    start: Date
    /** 含まない */
    end: Date
}

const DAY_MS = 24 * 60 * 60 * 1000

function start_of_day(date: Date): Date {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate())
}

function add_days(date: Date, days: number): Date {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days)
}

function start_of_week(date: Date, first_day_of_week: number): Date {
    const day = start_of_day(date)
    const diff = (day.getDay() - first_day_of_week + 7) % 7
    return add_days(day, -diff)
}

/**
 * 表示範囲。月表示は VCalendar と同じく前後の月の日で週を埋めた6週ぶんまでを含む
 * （月初の週の初めから、月末の週の終わりまで）
 */
export function calendar_range_of(view_type: KyouCalendarViewType, focus: Date, first_day_of_week = 0): KyouCalendarRange {
    switch (view_type) {
        case 'day': {
            const start = start_of_day(focus)
            return { start, end: add_days(start, 1) }
        }
        case 'week': {
            const start = start_of_week(focus, first_day_of_week)
            return { start, end: add_days(start, 7) }
        }
        case 'month': {
            const first = new Date(focus.getFullYear(), focus.getMonth(), 1)
            const last = new Date(focus.getFullYear(), focus.getMonth() + 1, 0)
            return { start: start_of_week(first, first_day_of_week), end: add_days(start_of_week(last, first_day_of_week), 7) }
        }
    }
}

/** 前後へ1画面ぶん動かす */
export function move_focus(view_type: KyouCalendarViewType, focus: Date, amount: number): Date {
    switch (view_type) {
        case 'day':
            return add_days(focus, amount)
        case 'week':
            return add_days(focus, 7 * amount)
        case 'month':
            return new Date(focus.getFullYear(), focus.getMonth() + amount, 1)
    }
}

/** ローカル時刻の YYYY-MM-DD（VCalendar の day.date と同じ形） */
export function day_key_of(date: Date): string {
    const pad2 = (n: number): string => ('0' + n.toString()).slice(-2)
    return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`
}

// ── ペイロードを引く対象 ──

/**
 * 実行中や日をまたぐ TimeIs は、開始の行が表示範囲より前にある。
 * 範囲の初めからこれだけさかのぼって開始した TimeIs も引く（これより前に始まって今も続いている打刻は出ない）
 */
export const TIMEIS_LOOKBACK_MS = 31 * DAY_MS

function has_time_in(source: KyouCalendarSource, start: number, end: number): boolean {
    for (const time of source.times) {
        if (start <= time && time < end) {
            return true
        }
    }
    return false
}

/**
 * 表示範囲を描くのにペイロードが要る Kyou を選ぶ。
 * - Mi / MiReKyou: 全部。代表の1行の related_time からは予定の期間が分からない（作成日時の行が代表のこともある）
 * - TimeIs: 範囲の初めから TIMEIS_LOOKBACK_MS さかのぼった時刻から範囲の終わりまでに行があるもの
 * - それ以外: 週・日表示で範囲内のもの（チップの本文に使う）。月表示は件数だけなので引かない
 */
export function select_payload_targets(sources: ReadonlyArray<KyouCalendarSource>, range: KyouCalendarRange, view_type: KyouCalendarViewType): Array<KyouCalendarSource> {
    const start = range.start.getTime()
    const end = range.end.getTime()
    const targets = new Array<KyouCalendarSource>()
    for (const source of sources) {
        switch (source.kind) {
            case 'mi':
            case 'mirekyou':
                targets.push(source)
                break
            case 'timeis':
                if (has_time_in(source, start - TIMEIS_LOOKBACK_MS, end)) {
                    targets.push(source)
                }
                break
            default:
                if (view_type !== 'month' && has_time_in(source, start, end)) {
                    targets.push(source)
                }
        }
    }
    return targets
}

// ── 描き分け ──

/** VCalendar の events に渡す1件（start / end / timed / name / color は VCalendar が読む欄） */
export interface KyouCalendarEvent {
    key: string
    name: string
    start: Date
    end: Date
    timed: boolean
    color: string
    kyou: Kyou
    kind: KyouCalendarKind
    /** Mi の期限のマーク（長さ0の点） */
    is_limit: boolean
    /** 実行中の TimeIs（終わりを今の時刻まで伸ばしている） */
    is_running: boolean
    /** 予定の開始か終了の片方だけが決まっているタスク。もう片方は描くために補った時刻なので、時刻として見せない */
    single_edge: 'start' | 'end' | null
}

export interface KyouCalendarPointItem {
    kyou: Kyou
    label: string
    time: Date
}

/** 週・日表示で、同じ日・同じ時間帯・同じ種類の点の記録をまとめたもの */
export interface KyouCalendarPointGroup {
    key: string
    day_key: string
    hour: number
    kind_key: string
    kind_label: string
    color: string
    items: Array<KyouCalendarPointItem>
}

/** 月表示の日ごと・種類ごとの件数 */
export interface KyouCalendarBadge {
    key: string
    kind_key: string
    kind_label: string
    color: string
    count: number
}

export interface KyouCalendarItems {
    events: Array<KyouCalendarEvent>
    point_groups: Map<string, Array<KyouCalendarPointGroup>>
    badges: Map<string, Array<KyouCalendarBadge>>
}

/** 予定開始・予定終了の片方しか無い Mi に付ける長さ */
export const MI_SINGLE_EDGE_DURATION_MS = 30 * 60 * 1000

export const kyou_calendar_kind_colors: Readonly<Record<KyouCalendarKind, string>> = {
    timeis: 'teal',
    mi: 'deep-orange',
    mirekyou: 'orange-darken-2',
    kmemo: 'blue-grey',
    kc: 'indigo',
    urlog: 'light-blue-darken-2',
    nlog: 'pink',
    lantana: 'amber-darken-2',
    idf: 'brown',
    git_commit_log: 'deep-purple',
    rekyou: 'cyan-darken-2',
    plugin: 'green-darken-2',
}
const checked_mi_color = 'grey'
const limit_color = 'red'

export interface BuildKyouCalendarItemsOptions {
    range: KyouCalendarRange
    view_type: KyouCalendarViewType
    now: Date
    /** 種類の表示名（i18n 済み）。プラグインは kind_key から rep 名を出す */
    kind_label: (kind: KyouCalendarKind, kind_key: string, source: KyouCalendarSource) => string
}

function overlaps(start: number, end: number, range_start: number, range_end: number): boolean {
    // 長さ0の点は [range_start, range_end) に入っていれば重なっている
    if (start === end) {
        return range_start <= start && start < range_end
    }
    return start < range_end && end > range_start
}

/**
 * 列の検索結果とペイロードから、カレンダーに描くものを作る。
 * ペイロードがまだ無い期間もの（TimeIs / Mi）は描かない（読み込みが終われば描き直す）。
 */
export function build_calendar_items(sources: ReadonlyArray<KyouCalendarSource>, payloads: ReadonlyMap<string, KyouCalendarPayload | null>, options: BuildKyouCalendarItemsOptions): KyouCalendarItems {
    const { range, view_type, now } = options
    const range_start = range.start.getTime()
    const range_end = range.end.getTime()
    const events = new Array<KyouCalendarEvent>()
    const group_map = new Map<string, KyouCalendarPointGroup>()
    const badge_map = new Map<string, Map<string, KyouCalendarBadge>>()

    for (const source of sources) {
        const kyou = source.kyou
        const payload = payloads.get(kyou.id) ?? null
        if (is_period_kind(source.kind)) {
            if (!payload) {
                continue
            }
            const label = source.kind === 'mirekyou'
                ? options.kind_label(source.kind, source.kind_key, source)
                : payload.title
            if (source.kind === 'timeis') {
                push_timeis_event(events, source, payload, label, now, range_start, range_end)
            } else {
                push_mi_events(events, source, payload, label, range_start, range_end)
            }
            continue
        }

        // 期間を持たない記録
        const time = new Date(kyou.related_time)
        const t = time.getTime()
        if (!(range_start <= t && t < range_end)) {
            continue
        }
        const day_key = day_key_of(time)
        const kind_label = options.kind_label(source.kind, source.kind_key, source)
        const color = kyou_calendar_kind_colors[source.kind]
        if (view_type === 'month') {
            let day_badges = badge_map.get(day_key)
            if (!day_badges) {
                day_badges = new Map<string, KyouCalendarBadge>()
                badge_map.set(day_key, day_badges)
            }
            const badge = day_badges.get(source.kind_key)
            if (badge) {
                badge.count++
            } else {
                day_badges.set(source.kind_key, { key: `${day_key}/${source.kind_key}`, kind_key: source.kind_key, kind_label, color, count: 1 })
            }
            continue
        }
        const hour = time.getHours()
        const group_key = `${day_key}/${hour}/${source.kind_key}`
        let group = group_map.get(group_key)
        if (!group) {
            group = { key: group_key, day_key, hour, kind_key: source.kind_key, kind_label, color, items: [] }
            group_map.set(group_key, group)
        }
        const title = payload?.title ?? ''
        // 気分は値（数字）だけだと何の数字か分からないので種類名を前に付ける
        const label = title === '' ? kind_label : (source.kind === 'lantana' ? `${kind_label} ${title}` : title)
        group.items.push({ kyou, label, time })
    }

    const point_groups = new Map<string, Array<KyouCalendarPointGroup>>()
    for (const group of group_map.values()) {
        group.items.sort((a, b) => a.time.getTime() - b.time.getTime())
        let day_groups = point_groups.get(group.day_key)
        if (!day_groups) {
            day_groups = []
            point_groups.set(group.day_key, day_groups)
        }
        day_groups.push(group)
    }
    for (const day_groups of point_groups.values()) {
        day_groups.sort((a, b) => a.hour - b.hour || b.items.length - a.items.length || a.kind_key.localeCompare(b.kind_key))
    }

    const badges = new Map<string, Array<KyouCalendarBadge>>()
    for (const [day_key, day_badges] of badge_map) {
        badges.set(day_key, Array.from(day_badges.values()).sort((a, b) => b.count - a.count || a.kind_key.localeCompare(b.kind_key)))
    }

    events.sort((a, b) => a.start.getTime() - b.start.getTime() || a.key.localeCompare(b.key))
    return { events, point_groups, badges }
}

function push_timeis_event(events: Array<KyouCalendarEvent>, source: KyouCalendarSource, payload: KyouCalendarPayload, label: string, now: Date, range_start: number, range_end: number): void {
    if (!payload.start_time) {
        return
    }
    const start = payload.start_time.getTime()
    const is_running = payload.end_time === null
    // 実行中は今の時刻まで伸ばす。終了が開始より前に入っている不正なデータは開始の点にする
    const end = Math.max(start, is_running ? now.getTime() : payload.end_time!.getTime())
    if (!overlaps(start, end, range_start, range_end)) {
        return
    }
    events.push({
        key: `${source.kyou.id}/timeis`,
        name: label,
        start: new Date(start),
        end: new Date(end),
        timed: true,
        color: kyou_calendar_kind_colors.timeis,
        kyou: source.kyou,
        kind: source.kind,
        is_limit: false,
        is_running,
        single_edge: null,
    })
}

function push_mi_events(events: Array<KyouCalendarEvent>, source: KyouCalendarSource, payload: KyouCalendarPayload, label: string, range_start: number, range_end: number): void {
    const color = payload.is_checked ? checked_mi_color : kyou_calendar_kind_colors[source.kind]
    const s = payload.start_time?.getTime() ?? null
    const e = payload.end_time?.getTime() ?? null
    let block: [number, number] | null = null
    if (s !== null && e !== null) {
        block = [s, Math.max(s, e)]
    } else if (s !== null) {
        block = [s, s + MI_SINGLE_EDGE_DURATION_MS]
    } else if (e !== null) {
        block = [e - MI_SINGLE_EDGE_DURATION_MS, e]
    }
    if (block && overlaps(block[0], block[1], range_start, range_end)) {
        events.push({
            key: `${source.kyou.id}/plan`,
            name: label,
            start: new Date(block[0]),
            end: new Date(block[1]),
            timed: true,
            color,
            kyou: source.kyou,
            kind: source.kind,
            is_limit: false,
            is_running: false,
            single_edge: s === null ? 'end' : (e === null ? 'start' : null),
        })
    }
    if (payload.limit_time) {
        const limit = payload.limit_time.getTime()
        if (overlaps(limit, limit, range_start, range_end)) {
            events.push({
                key: `${source.kyou.id}/limit`,
                name: label,
                start: new Date(limit),
                end: new Date(limit),
                timed: true,
                color: payload.is_checked ? checked_mi_color : limit_color,
                kyou: source.kyou,
                kind: source.kind,
                is_limit: true,
                is_running: false,
                single_edge: null,
            })
        }
    }
    if (block === null && payload.limit_time === null) {
        // 予定も期限も無いタスクは作成日の終日欄に置く
        const created = payload.create_time ?? new Date(source.kyou.related_time)
        const day = start_of_day(created)
        if (overlaps(day.getTime(), day.getTime(), range_start, range_end)) {
            events.push({
                key: `${source.kyou.id}/created`,
                name: label,
                start: day,
                end: day,
                timed: false,
                color,
                kyou: source.kyou,
                kind: source.kind,
                is_limit: false,
                is_running: false,
                single_edge: null,
            })
        }
    }
}

// ── 週・日表示の点の記録の置き方 ──

/** 時間帯1つ（1時間）に縦に積むチップの数。超えた分は最後の1枠に「+N」でまとめる */
export const KYOU_CALENDAR_POINT_SLOTS_PER_HOUR = 3

/** 週・日表示の時間軸に置くチップ1つ */
export interface KyouCalendarPointSlot {
    key: string
    hour: number
    /** その時間帯の中で上から何番目か（0 始まり） */
    slot_index: number
    /** 1件ならその記録の本文、同じ種類が複数なら「メモ×5」、まとめ枠なら「+N」 */
    label: string
    color: string
    items: Array<KyouCalendarPointItem>
}

/**
 * 1日ぶんのグループ（build_calendar_items の point_groups の1日）を、時間帯ごとに上から積む。
 * 同じ時間帯に per_hour を超えるグループがあれば、最後の枠に残り全部を「+件数」でまとめる
 */
export function layout_point_slots(groups: ReadonlyArray<KyouCalendarPointGroup>, per_hour = KYOU_CALENDAR_POINT_SLOTS_PER_HOUR): Array<KyouCalendarPointSlot> {
    const by_hour = new Map<number, Array<KyouCalendarPointGroup>>()
    for (const group of groups) {
        const list = by_hour.get(group.hour)
        if (list) {
            list.push(group)
        } else {
            by_hour.set(group.hour, [group])
        }
    }
    const slots = new Array<KyouCalendarPointSlot>()
    for (const [hour, hour_groups] of Array.from(by_hour.entries()).sort((a, b) => a[0] - b[0])) {
        const overflow = hour_groups.length > per_hour
        const shown = overflow ? hour_groups.slice(0, per_hour - 1) : hour_groups
        shown.forEach((group, index) => {
            slots.push({
                key: group.key,
                hour,
                slot_index: index,
                label: group.items.length === 1 ? group.items[0].label : `${group.kind_label}×${group.items.length}`,
                color: group.color,
                items: group.items,
            })
        })
        if (overflow) {
            const rest = hour_groups.slice(per_hour - 1)
            const items = rest.flatMap(group => group.items).sort((a, b) => a.time.getTime() - b.time.getTime())
            slots.push({
                key: `${rest[0].day_key}/${hour}/more`,
                hour,
                slot_index: per_hour - 1,
                label: `+${items.length}`,
                color: 'grey',
                items,
            })
        }
    }
    return slots
}
