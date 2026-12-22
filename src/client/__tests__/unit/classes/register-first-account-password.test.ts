/**
 * 初回登録画面のパスワード欄の判定（register-first-account-password.ts）。
 *
 * 「同じPCならパスワード不要」にチェックを入れたなら、パスワード欄は空欄で進めてよい（インストーラーのカスタムと同じ。ADR-0715）。
 * 空欄のときは乱数のパスワードを設定して捨てる。チェックが無いのに空欄で通すと、誰もログインできないアカウントができる。
 */
import { describe, expect, it } from 'vitest'
import fs from 'node:fs'
import path from 'node:path'
import {
    MIN_PASSWORD_LENGTH,
    check_register_password,
    generate_discarded_password,
    is_password_too_short,
    is_loopback_hostname,
    sha256_hex,
} from '@/classes/register-first-account-password'

describe('check_register_password', () => {
    it('両方空欄でも、チェックがあれば空欄のまま進める', () => {
        expect(check_register_password('', '', true)).toBe('leave_blank')
    })

    it('両方空欄でチェックが無ければ止める', () => {
        expect(check_register_password('', '', false)).toBe('blank')
    })

    it('片方だけ空欄なら、チェックがあっても止める（打ちかけの見落としを空欄扱いにしない）', () => {
        expect(check_register_password('secret-pass', '', true)).toBe('blank')
        expect(check_register_password('', 'secret-pass', true)).toBe('blank')
    })

    it('再入力と食い違えば止める', () => {
        expect(check_register_password('secret-pass', 'secret-pass2', false)).toBe('mismatch')
        expect(check_register_password('secret-pass', 'secret-pass2', true)).toBe('mismatch')
    })

    it('入力どおりなら、チェックの有無によらずそのパスワードを使う', () => {
        expect(check_register_password('secret-pass', 'secret-pass', false)).toBe('ok')
        expect(check_register_password('secret-pass', 'secret-pass', true)).toBe('ok')
    })

    it('新しく決めるパスワードは MIN_PASSWORD_LENGTH 文字以上（文字数はバイトではなく文字で数える）', () => {
        expect(MIN_PASSWORD_LENGTH).toBe(8)
        expect(check_register_password('abcdefg', 'abcdefg', false)).toBe('too_short')
        expect(check_register_password('abcdefg', 'abcdefg', true)).toBe('too_short')
        expect(check_register_password('abcdefgh', 'abcdefgh', false)).toBe('ok')
        expect(check_register_password('あいうえおかきく', 'あいうえおかきく', false)).toBe('ok')
        expect(is_password_too_short('')).toBe(false)
    })
})

describe('is_loopback_hostname', () => {
    it.each(['localhost', 'LOCALHOST', 'app.localhost', '127.0.0.1', '127.1.2.3', '[::1]', '::1'])('%s はこの PC を指す', (host) => {
        expect(is_loopback_hostname(host)).toBe(true)
    })

    it.each(['192.168.0.10', '10.0.0.1', 'example.com', 'localhost.example.com', '127.0.0.1.example.com', ''])('%s はこの PC と言い切れない', (host) => {
        expect(is_loopback_hostname(host)).toBe(false)
    })
})

describe('generate_discarded_password', () => {
    it('256 ビットの乱数を16進で返し、毎回違う', () => {
        const a = generate_discarded_password()
        const b = generate_discarded_password()
        expect(a).toMatch(/^[0-9a-f]{64}$/)
        expect(a).not.toBe(b)
    })
})

describe('sha256_hex', () => {
    it('SHA-256 の16進を返す（ログイン画面と同じ形）', async () => {
        // 既知の値: SHA-256("abc")（仕様値。FIPS 180-2 の例）
        expect(await sha256_hex('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
    })
})

describe('初回登録画面の呼び出し順と指定（ソーススキャン）', () => {
    const view = fs.readFileSync(path.resolve(__dirname, '../../../classes/use-register-first-account-view.ts'), 'utf-8')

    it('パスワード不要に設定する要求は、パスワードの設定（リセットトークンを使い切る）より前にある', () => {
        const mark = view.indexOf('update_account_passwordless_local_login(')
        const set_password = view.indexOf('set_new_password(set_new_password_req)')
        expect(mark).toBeGreaterThan(-1)
        expect(set_password).toBeGreaterThan(-1)
        expect(mark).toBeLessThan(set_password)
    })

    it('チェック欄は同じ PC から開いたときだけ有効になる', () => {
        expect(view).toContain('can_allow_passwordless_local_login && allow_passwordless_local_login.value')
    })
})
