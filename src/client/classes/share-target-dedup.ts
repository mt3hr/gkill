/**
 * Web Share Target の二重保存を防ぐための受信履歴。
 *
 * Android のタスク（アプリ履歴）から PWA を開き直すと、WebAPK に同じ共有インテントが
 * 再配送され、まったく同じ multipart POST /share-target が ServiceWorker にもう一度届く。
 * 届く内容は初回とビット単位で同じなので、「もう保存した共有」を内容から覚えておく以外に
 * 再配送と「利用者が意図的にもう一度共有した」を見分ける手が無い。
 *
 * 判定は全部この純関数側に置く。serviceWorker.ts は import しただけで
 * self.skipWaiting() などの副作用が走るのでテストから読めない。
 */

import { is_url } from './looks-like-url'

/**
 * 受信履歴を保存する Cache Storage の名前。
 * Kyou 系キャッシュとは必ず分けること。serviceWorker.ts の activate は
 * KYOU_CACHE_NAME を丸ごと消すので、同じ所に入れるとバージョンが上がるたびに受信履歴が消える。
 */
export const SHARE_DEDUP_CACHE_NAME = 'gkill-share-dedup-cache'

/** 受信履歴の本体（JSON 配列）を入れている Cache のキー。 */
export const SHARE_DEDUP_LEDGER_CACHE_KEY = '/__gkill_share_dedup/ledger'

/**
 * 保存の確認を待っている共有（JSON 配列）を入れている Cache のキー。
 * ページ遷移で届いた共有はここへ置くだけで保存しない。ほかのサイトのフォームも /share-target へ
 * ページ遷移で送れるので、確認せずに保存すると、ほかのサイトが利用者のセッションで記録を足せてしまう（ADR-0724）。
 * 受信履歴（保存済み）とは分ける。混ぜると、まだ保存していない共有が重複として扱われる。
 */
export const SHARE_PENDING_CACHE_KEY = '/__gkill_share_dedup/pending'

/** 同じ内容とみなす期間（24時間）。これを過ぎた共有は普通に保存する。 */
export const SHARE_DEDUP_WINDOW_MILLI_SECONDS = 24 * 60 * 60 * 1000

/** 受信履歴に残す最大件数。古いものから捨てる。 */
export const SHARE_DEDUP_MAX_ENTRIES = 100

/** 重複確認のうえで保存し直すときにフォームに付けるフラグ。 */
export const SHARE_FORCE_SAVE_FORM_KEY = 'gkill_force'

/** 共有ハンドラのパス。強制保存も同じハンドラを通す（保存の実装を2つに割らないため）。 */
export const SHARE_TARGET_PATH = '/share-target'

/** Web Share Target から届く内容。manifest の params と同じ3つ。 */
export type SharedPayload = {
    title: string
    text: string
    url: string
}

/** 受信履歴の1件。 */
export type ShareLedgerEntry = {
    id: string
    saved_at: number
    payload: SharedPayload
}

/** 共有内容をどの記録として保存するか。null は保存対象なし。 */
export type ShareSaveTarget =
    | { kind: 'urlog', url: string, title: string }
    | { kind: 'kmemo', content: string }
    | null

/**
 * 共有内容から保存先を決める。
 * url / title / text の順に URL らしさを見て、どれも URL でなければ本文としてメモにする。
 */
export function decide_share_save_target(payload: SharedPayload): ShareSaveTarget {
    const shared_url = payload.url
    const shared_title = payload.title
    const shared_text = payload.text

    // is_url は型述語なので、そのまま使うと否定側で string が never になって
    // このあと shared_text.split() が書けなくなる。真偽だけ受け取る
    const looks_like_url = (value: string): boolean => is_url(value)

    if (looks_like_url(shared_url)) {
        return { kind: 'urlog', url: shared_url, title: shared_title }
    }
    if (looks_like_url(shared_title)) {
        return { kind: 'urlog', url: shared_title, title: '' }
    }
    if (!shared_text) {
        return null
    }
    if (looks_like_url(shared_text)) {
        return { kind: 'urlog', url: shared_text, title: shared_title }
    }
    // AndroidのGoogleアプリだと末尾にURLが入っていることがある
    const shared_text_lines = shared_text.split('http')
    const shared_text_last_line = 'http' + shared_text_lines[shared_text_lines.length >= 2 ? shared_text_lines.length - 1 : 0]
    if (looks_like_url(shared_text_last_line)) {
        return { kind: 'urlog', url: shared_text_last_line, title: '' }
    }
    return { kind: 'kmemo', content: shared_text }
}

/** 共有内容が同じか。3フィールドが全部一致したときだけ同じ。 */
export function is_same_shared_payload(a: SharedPayload, b: SharedPayload): boolean {
    return a.title === b.title && a.text === b.text && a.url === b.url
}

/**
 * 受信履歴から「同じ内容をこの期間内に保存済み」の1件を探す。
 * 見つかったらそれが再配送（＝二重保存になる共有）の疑い。
 */
export function find_duplicated_share_entry(entries: Array<ShareLedgerEntry>, payload: SharedPayload, now: number): ShareLedgerEntry | null {
    for (const entry of entries) {
        if (now - entry.saved_at >= SHARE_DEDUP_WINDOW_MILLI_SECONDS) {
            continue
        }
        if (is_same_shared_payload(entry.payload, payload)) {
            return entry
        }
    }
    return null
}

/** 期限切れを除き、新しい順に並べて上限件数で切る。 */
export function prune_share_ledger(entries: Array<ShareLedgerEntry>, now: number): Array<ShareLedgerEntry> {
    return entries
        .filter((entry) => now - entry.saved_at < SHARE_DEDUP_WINDOW_MILLI_SECONDS)
        .slice()
        .sort((a, b) => b.saved_at - a.saved_at)
        .slice(0, SHARE_DEDUP_MAX_ENTRIES)
}

/** 受信履歴へ1件追加する。同じ id の古い行は差し替える（強制保存で saved_at を進める経路で使う）。 */
export function append_share_ledger(entries: Array<ShareLedgerEntry>, entry: ShareLedgerEntry, now: number): Array<ShareLedgerEntry> {
    const others = entries.filter((e) => e.id !== entry.id)
    return prune_share_ledger([entry, ...others], now)
}

/** 受信履歴を読む。Cache が無い環境でも、不正な JSON でも例外を投げず空で返す。 */
export async function read_share_ledger(): Promise<Array<ShareLedgerEntry>> {
    return read_share_entries(SHARE_DEDUP_LEDGER_CACHE_KEY)
}

/** 確認を待っている共有を読む。 */
export async function read_share_pending(): Promise<Array<ShareLedgerEntry>> {
    return read_share_entries(SHARE_PENDING_CACHE_KEY)
}

/** 確認を待っている共有を書く。応答を返す前に必ず await すること。 */
export async function write_share_pending(entries: Array<ShareLedgerEntry>): Promise<void> {
    return write_share_entries(SHARE_PENDING_CACHE_KEY, entries)
}

/** 確認を待っている共有の1件を id で探す。 */
export async function find_share_pending_entry_by_id(id: string): Promise<ShareLedgerEntry | null> {
    const entries = await read_share_pending()
    return entries.find((entry) => entry.id === id) ?? null
}

/** 確認を待っている共有から1件を消す（保存した・保存しないと決めたとき）。 */
export async function remove_share_pending_entry(id: string): Promise<void> {
    const entries = await read_share_pending()
    await write_share_pending(entries.filter((entry) => entry.id !== id))
}

async function read_share_entries(key: string): Promise<Array<ShareLedgerEntry>> {
    if (typeof caches === 'undefined') {
        return []
    }
    try {
        const cache = await caches.open(SHARE_DEDUP_CACHE_NAME)
        const cached = await cache.match(key)
        if (!cached) {
            return []
        }
        const parsed: unknown = await cached.json()
        if (!Array.isArray(parsed)) {
            return []
        }
        return parsed.filter((entry): entry is ShareLedgerEntry =>
            !!entry
            && typeof entry.id === 'string'
            && typeof entry.saved_at === 'number'
            && !!entry.payload)
    } catch {
        return []
    }
}

/** 受信履歴を書く。応答を返す前に必ず await すること（SWはその後すぐ止まりうる）。 */
export async function write_share_ledger(entries: Array<ShareLedgerEntry>): Promise<void> {
    return write_share_entries(SHARE_DEDUP_LEDGER_CACHE_KEY, entries)
}

async function write_share_entries(key: string, entries: Array<ShareLedgerEntry>): Promise<void> {
    if (typeof caches === 'undefined') {
        return
    }
    try {
        const cache = await caches.open(SHARE_DEDUP_CACHE_NAME)
        await cache.put(key, new Response(JSON.stringify(entries), {
            headers: { 'Content-Type': 'application/json' },
        }))
    } catch (err: unknown) {
        console.error('[gkill] failed to write share dedup ledger', err)
    }
}

/** 受信履歴の1件を id で探す。重複確認ダイアログに中身を出すためにページ側から使う。 */
export async function find_share_ledger_entry_by_id(id: string): Promise<ShareLedgerEntry | null> {
    const entries = await read_share_ledger()
    return entries.find((entry) => entry.id === id) ?? null
}

/**
 * 共有の入口へのページ遷移を保存してよいか。
 *
 * OS の共有シートからも、ほかのサイトのフォームからも、/share-target へはページ遷移（mode: navigate）で届き、
 * Service Worker からは見分けられない。だからページ遷移では保存せず、画面で確認させる。
 * 確認のあと画面が fetch で送り直したもの（navigate でない）だけを保存する。ほかのサイトのページの fetch は
 * そのサイトの Service Worker へ行き、こちらへは届かない。
 */
export function may_save_shared_request(request_mode: string): boolean {
    return request_mode !== 'navigate'
}

/**
 * 重複と判定された共有を、確認のうえで保存し直す。
 * ページ側で add_urlog / add_kmemo を組み立て直すと保存が2実装に割れるので、
 * フラグを1つ付けて ServiceWorker の同じハンドラを通す。
 */
export async function force_save_shared_payload(payload: SharedPayload): Promise<boolean> {
    try {
        const form = new FormData()
        form.set('title', payload.title)
        form.set('text', payload.text)
        form.set('url', payload.url)
        form.set(SHARE_FORCE_SAVE_FORM_KEY, '1')
        const res = await fetch(SHARE_TARGET_PATH, { method: 'POST', body: form })
        if (!res.ok) {
            return false
        }
        const json = await res.json()
        return json.is_saved === true
    } catch (err: unknown) {
        console.error('[gkill] failed to force save shared data', err)
        return false
    }
}
