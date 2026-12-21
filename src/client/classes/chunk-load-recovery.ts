/**
 * 遅延読み込みのチャンクが読めなかったときに、ページを1回だけ読み込み直す。
 *
 * 画面（router/index.ts のページ）は開いたときに読み込む。サーバを新しいバージョンへ入れ替えると、
 * 前のバージョンのチャンクはサーバからも Service Worker の precache からも消えるので、
 * 入れ替えの前に開いていたタブで、まだ開いていない画面へ移ると読み込みに失敗する。
 * 読み込み直せば新しいバージョンの index.html から始まり、新しいチャンクを読む。
 *
 * 新しいバージョンでも読めない（チャンクが本当に壊れている・オフラインで precache にも無い）ときに
 * 読み込み直しを繰り返さないよう、直前に読み込み直してから一定時間のあいだは何もしない。
 */

/** 読み込み直した時刻を覚えておく sessionStorage のキー。 */
export const CHUNK_RELOAD_AT_KEY = 'gkill_chunk_load_reload_at'

/** この時間（ミリ秒）のうちに2回目の失敗が来たら、読み込み直さない。 */
export const CHUNK_RELOAD_SUPPRESS_MS = 10_000

/**
 * 読み込み直すかどうかを決める。
 *
 * @param last_reload_at sessionStorage に覚えた前回の時刻（文字列のまま。無ければ null）
 * @param now 今の時刻（ミリ秒）
 */
export function should_reload_after_chunk_error(last_reload_at: string | null, now: number): boolean {
  if (last_reload_at === null) {
    return true
  }
  const last = Number(last_reload_at)
  if (!Number.isFinite(last)) {
    return true
  }
  return now - last >= CHUNK_RELOAD_SUPPRESS_MS || now < last
}

/** Vite が動的 import の失敗で出す `vite:preloadError` を受けて、必要なら読み込み直す。 */
export function handle_vite_preload_error(event: Event): void {
  const now = Date.now()
  let last: string | null = null
  try {
    last = window.sessionStorage.getItem(CHUNK_RELOAD_AT_KEY)
  } catch {
    // sessionStorage が使えない環境では、繰り返しを防げないので読み込み直さない
    return
  }
  if (!should_reload_after_chunk_error(last, now)) {
    // 読み込み直しても直らなかった。例外はそのまま投げさせて、エラーの表示に出す
    return
  }
  try {
    window.sessionStorage.setItem(CHUNK_RELOAD_AT_KEY, String(now))
  } catch {
    return
  }
  // 既定の動作（例外を投げる）を止めてから読み込み直す
  event.preventDefault()
  window.location.reload()
}
