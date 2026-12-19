// 「このブラウザで明示的にログアウトした」ことを示すフラグ（ADR-0715）。
//
// 同じ PC から開いたログイン画面は、その設定が有効な一般の利用者がちょうど1人なら自動でログインする。
// ログアウトした直後もそのまま自動ログインすると、ログアウトできず、管理者など別の利用者へ切り替えられない。
// そこでログアウトの3経路（設定画面・ダッシュボード・さいはて）が後片付けのあとにこのフラグを書き、
// ログイン画面はフラグがあれば自動ログインしない。フラグを消すのは、手動のログインに成功したときだけ。
//
// localStorage に置く（Cookie はポートを区別せず、同じホストの別の gkill や開発用サーバへ漏れる）。
// clear_browser_datas は localStorage を丸ごと消すので、このフラグだけは別に取っておいて戻す
// （消すと、ログアウト後にブックマークから開いたとき check_auth 経由でフラグが消え、自動ログインしてしまう）。
export const EXPLICIT_LOGOUT_MARK_KEY = 'gkill_explicitly_logged_out'

export function mark_explicit_logout(): void {
    try {
        localStorage.setItem(EXPLICIT_LOGOUT_MARK_KEY, '1')
    } catch (e) {
        console.warn('[logout] failed to write explicit logout mark:', e)
    }
}

export function clear_explicit_logout_mark(): void {
    try {
        localStorage.removeItem(EXPLICIT_LOGOUT_MARK_KEY)
    } catch (e) {
        console.warn('[login] failed to clear explicit logout mark:', e)
    }
}

export function has_explicit_logout_mark(): boolean {
    try {
        return localStorage.getItem(EXPLICIT_LOGOUT_MARK_KEY) === '1'
    } catch (_e) {
        return false
    }
}
