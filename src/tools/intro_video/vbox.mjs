// VBoxManage を呼ぶ処理（副作用はここだけ）。引数の組み立ては vm_commands.mjs の純粋関数に任せる。
import fs from 'node:fs'
import { execFileSync } from 'node:child_process'
import { findVBoxManage, parseMachineReadable } from './vm_commands.mjs'

export function createVBox({ exe = findVBoxManage(process.env, fs.existsSync), log = console.log } = {}) {
    if (exe === null) {
        throw new Error('VBoxManage が見つかりません。VirtualBox を入れてください（環境変数 VBOX_MSI_INSTALL_PATH かデフォルトの場所を探します）')
    }
    function run(args, { quiet = false } = {}) {
        if (!quiet) log(`  VBoxManage ${args.map(maskSecret).join(' ')}`)
        return execFileSync(exe, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })
    }
    function info(vm) {
        return parseMachineReadable(run(['showvminfo', vm, '--machinereadable'], { quiet: true }))
    }
    return {
        exe,
        run,
        info,
        exists(vm) {
            return run(['list', 'vms'], { quiet: true }).split(/\r?\n/).some((line) => line.startsWith(`"${vm}" `))
        },
        state(vm) {
            return info(vm).VMState
        },
        guestProperty(vm, key) {
            const out = run(['guestproperty', 'get', vm, key], { quiet: true }).trim()
            return out.startsWith('Value: ') ? out.slice('Value: '.length) : null
        },
    }
}

// ログにパスワードを出さない（--password=... の形だけ伏せる。--passwordfile はパスなので出してよい）
function maskSecret(arg) {
    return /^--password=/.test(arg) ? '--password=***' : arg
}

// 条件を満たすまで待つ（固定の秒数では待たない。間隔は条件を見に行く頻度）
export async function waitFor(check, { timeoutMs, intervalMs = 2000, what }) {
    const deadline = Date.now() + timeoutMs
    let lastError = null
    while (Date.now() < deadline) {
        try {
            const value = await check()
            if (value) return value
        } catch (e) {
            lastError = e
        }
        await new Promise((resolve) => setTimeout(resolve, intervalMs))
    }
    throw new Error(`${what} を ${Math.round(timeoutMs / 1000)} 秒待ちましたが、そうなりませんでした${lastError ? `（最後のエラー: ${lastError.message}）` : ''}`)
}

// 電源ボタンで止め、止まるまで待つ（止まらなければ電源断）
export async function shutdownVm(vbox, vm, { timeoutMs = 180000 } = {}) {
    if (vbox.state(vm) === 'running') {
        vbox.run(['controlvm', vm, 'acpipowerbutton'])
        try {
            await waitFor(() => vbox.state(vm) === 'poweroff', { timeoutMs, what: 'VM の停止' })
        } catch {
            vbox.run(['controlvm', vm, 'poweroff'])
            await waitFor(() => vbox.state(vm) === 'poweroff', { timeoutMs: 60000, what: 'VM の電源断' })
        }
    }
}

// 電源を切る（中の Windows を終わらせない）。撮影はいつもスナップショットへ戻すので、中の状態は残さなくてよい。
// 電源ボタン（ACPI）は撮影用の VM で効かないことがあり、shutdownVm だと毎回待ち切ってから切ることになった
export async function powerOffVm(vbox, vm) {
    if (vbox.state(vm) === 'running') {
        vbox.run(['controlvm', vm, 'poweroff'])
        await waitFor(() => vbox.state(vm) === 'poweroff', { timeoutMs: 60000, what: 'VM の電源断' })
    }
}

// 止まった直後は VM のウィンドウのプロセスがまだセッションを使用中で、続けて restore や startvm を実行すると
// 「already locked by a session」で失敗する（showvminfo には出ない）。その失敗のときだけ間を置いてやり直す
export async function runWhenUnlocked(vbox, args, { timeoutMs = 60000, intervalMs = 2000 } = {}) {
    const deadline = Date.now() + timeoutMs
    for (;;) {
        try {
            return vbox.run(args)
        } catch (e) {
            const locked = /already locked by a session/.test(String(e.stderr ?? '') + e.message)
            if (!locked || Date.now() >= deadline) throw e
            await new Promise((resolve) => setTimeout(resolve, intervalMs))
        }
    }
}
