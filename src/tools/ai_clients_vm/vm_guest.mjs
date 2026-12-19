// 編集前に読む: .claude/skills/gkill-build-test/SKILL.md「リリース前の AI 連携の検証（VM）」
//
// VM の中を操作する部品（verify_ai_clients_vm.mjs と verify_sample_data_vm.mjs が共有する）。
// VBoxManage の guestcontrol で PowerShell を実行する・ファイルをコピーする、エクスプローラーから .cmd を開いて終わりを待つ、
// ai_clients detect を実行する。文字列の組み立てと判定は checks.mjs に置く（ここは VM を動かす側だけ）。
import path from 'node:path'
import { ROOT } from '../attestation.mjs'
import { VM_DEFAULTS, guestAuthArgs } from '../intro_video/vm_commands.mjs'
import { waitFor } from '../intro_video/vbox.mjs'
import { launcherCmd, parseDetect, psQuote } from './checks.mjs'

export const cfg = VM_DEFAULTS
export const passwordFile = path.join(ROOT, 'build', 'video', 'vm', 'guest_password.local.txt')
export const POWERSHELL = 'C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe'
// VM の中の保存先（導入動画と同じフォルダの下）
export const GUEST_WORK = `${cfg.guestDir}\\ai_clients_vm`

export function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

export function createGuest(vbox) {
    const auth = guestAuthArgs(cfg, passwordFile)
    // VM の中で PowerShell を実行する（guestcontrol。撮影用の利用者で、ふつうの権限）。
    // 最後に exit 0 を足す: -EncodedCommand は最後の命令の $? が false なら終了コード 1 を返すので、-ErrorAction SilentlyContinue で
    // エラー表示を抑えた失敗（消すファイルがまだ無い・止めるプロセスが無い）でも guestcontrol が失敗し、execFileSync が投げる。
    // 止めるべき失敗（$ErrorActionPreference = 'Stop' の中の例外）は exit 0 に届かずに 1 で返るので、そのまま投げる
    function ps(script, { quiet = true } = {}) {
        const encoded = Buffer.from("$ProgressPreference='SilentlyContinue'\n" + script + '\nexit 0', 'utf16le').toString('base64')
        return vbox.run(['guestcontrol', cfg.name, 'run', ...auth, '--profile',
            `--exe=${POWERSHELL}`, '--wait-stdout', '--wait-stderr', '--',
            'powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-OutputFormat', 'Text', '-EncodedCommand', encoded], { quiet })
    }
    // ファイルかフォルダー（フォルダーなら中身ごと）を guestDir の下へコピーする。コピー先に同じ名前があると上書きしないので、先に消しておく
    function copyTo(file, guestDir, { recursive = false } = {}) {
        vbox.run(['guestcontrol', cfg.name, 'copyto', ...auth, ...(recursive ? ['--recursive'] : []), `--target-directory=${guestDir}\\`, file])
    }
    // VM の中のファイルを hostDir へコピーする（インストーラーのログを持ち帰る）
    // コピー先の末尾に区切りを付ける（付けないと「コピー先がフォルダーとして既にある」で失敗する）
    function copyFrom(guestPath, hostDir) {
        vbox.run(['guestcontrol', cfg.name, 'copyfrom', ...auth, `--target-directory=${hostDir}${path.sep}`, guestPath], { quiet: true })
    }
    function writeFile(guestPath, content) {
        const b64 = Buffer.from(content, 'utf8').toString('base64')
        ps(`[System.IO.File]::WriteAllBytes(${psQuote(guestPath)}, [Convert]::FromBase64String(${psQuote(b64)}))`)
    }
    return { ps, copyTo, copyFrom, writeFile }
}

// エクスプローラーから .cmd を開いて（ふつうの権限・サインイン中のデスクトップで）実行し、終わるまで待つ。
// 中身は exe と args から作る（launcherCmd）か、終了コードを doneFile へ書く .cmd を cmdText で直接渡す
export async function runFromDesktop(agent, guest, { name, exe, args, cmdText, timeoutMs }) {
    const cmd = `${GUEST_WORK}\\${name}.cmd`
    const done = `${GUEST_WORK}\\${name}.done`
    guest.ps(`Remove-Item -Force -ErrorAction SilentlyContinue ${psQuote(done)}`)
    guest.writeFile(cmd, cmdText ? cmdText(done) : launcherCmd({ exe, args, doneFile: done }))
    await agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: [cmd], cwd: 'C:\\' })
    let code = null
    await waitFor(() => {
        const out = guest.ps(`if (Test-Path ${psQuote(done)}) { Get-Content -Raw ${psQuote(done)} }`).trim()
        if (out === '') return false
        code = Number(out)
        return true
    }, { timeoutMs, intervalMs: 5000, what: `${name} の終了` })
    return code
}

// ai_clients detect（home の configs/ai_clients.json と、AI アプリの設定にある name の項目を見る）
export function detect(guest, exe, { home, name = null }) {
    const nameArgs = name ? ` --name ${psQuote(name)}` : ''
    return parseDetect(guest.ps(`& ${psQuote(exe)} --gkill_home_dir ${psQuote(home)} --log none ai_clients detect${nameArgs}`))
}
