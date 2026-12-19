'use strict'

// 初回登録画面（register-first-account-view）のパスワード欄の判定。
//
// 「同じPCならパスワード不要」にチェックを入れたなら、パスワード欄は空欄で進めてよい（インストーラーのカスタムと同じ。ADR-0715）。
// 空欄のときは推測できない乱数のパスワードを設定して捨てる。パスワードを未設定のまま残すと、
// リセット待ちの利用者としてログインを拒否される（自動ログインの対象にもならない）。

// is_loopback_hostname は、画面を開いているアドレスが gkill を動かしている PC 自身を指すかを返す。
// この設定が有効なのは同じ PC のブラウザからだけなので、別の端末から開いた初回登録画面にはチェック欄を出さない。
// 最終的な判定はサーバ（same_pc_request.go）が要求ごとに行う。ここは欄を出すかどうかの目安でしかない
export function is_loopback_hostname(hostname: string): boolean {
    const host = hostname.toLowerCase()
    if (host === 'localhost' || host.endsWith('.localhost')) {
        return true
    }
    if (host === '::1' || host === '[::1]') {
        return true
    }
    return /^127\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(host)
}

export type RegisterPasswordCheck =
    | 'ok'            // 入力どおりのパスワードを使う
    | 'leave_blank'   // 両方空欄でチェックあり。乱数のパスワードを設定して捨てる
    | 'blank'         // 片方だけ空、またはチェックなしで空欄
    | 'mismatch'      // 再入力と食い違う

// check_register_password は、パスワード欄とその再入力欄の組をどう扱うかを決める
export function check_register_password(password: string, password_retype: string, passwordless: boolean): RegisterPasswordCheck {
    if (password === '' && password_retype === '') {
        return passwordless ? 'leave_blank' : 'blank'
    }
    if (password === '' || password_retype === '') {
        return 'blank'
    }
    if (password !== password_retype) {
        return 'mismatch'
    }
    return 'ok'
}

// generate_discarded_password は、空欄のときに設定して捨てるパスワードを作る（256 ビットの乱数を16進で）
export function generate_discarded_password(): string {
    const bytes = new Uint8Array(32)
    crypto.getRandomValues(bytes)
    return Array.from(bytes).map((b) => b.toString(16).padStart(2, '0')).join('')
}

// sha256_hex は、サーバへ送るパスワードのハッシュ（SHA-256 の16進）を求める
export async function sha256_hex(text: string): Promise<string> {
    const hash_buffer = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text))
    return Array.from(new Uint8Array(hash_buffer)).map((b) => b.toString(16).padStart(2, '0')).join('')
}
