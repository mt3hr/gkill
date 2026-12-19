// ホストの Windows のハイパーバイザーの状態を、VM を動かすコマンドの前後で実行者に知らせる。
// VirtualBox は Windows のハイパーバイザーの上だと VM が固まる（README の「Hyper-V の上では撮れない」）。止めるのも戻すのも
// セキュリティと WSL2 に関わる設定なので、コマンドは切り替えず、実行者が自分で切り替えられるように手順を出すだけにする:
//   前: 動いていれば止め方を出して VM を起動せずに止める。止まっていればそのことと、最後に戻し方を出すことを知らせる
//   後: 成功でも失敗でも、撮影をすべて終えたら戻す手順を出す（止まっていたときだけ）
import { execFileSync } from 'node:child_process'
import { encodePowerShell } from './vm_commands.mjs'

// 切り替える3つ（止める手順と戻す手順。キーは状態の読み取りの結果と対）
export const HYPERVISOR_SWITCHES = [
    {
        key: 'launch',
        name: 'ハイパーバイザーの起動',
        off: '管理者の PowerShell で bcdedit /set hypervisorlaunchtype off',
        on: '管理者の PowerShell で bcdedit /set hypervisorlaunchtype auto（WSL2 もこれで戻る）',
    },
    {
        key: 'hvci',
        name: 'メモリ整合性',
        off: 'Windows セキュリティ > デバイス セキュリティ > コア分離 > メモリ整合性 をオフ',
        on: 'Windows セキュリティ > デバイス セキュリティ > コア分離 > メモリ整合性 をオン',
    },
    {
        key: 'vbs',
        name: 'VBS（仮想化ベースのセキュリティ）',
        off: 'HKLM\\SYSTEM\\CurrentControlSet\\Control\\DeviceGuard の EnableVirtualizationBasedSecurity を 0',
        on: 'HKLM\\SYSTEM\\CurrentControlSet\\Control\\DeviceGuard の EnableVirtualizationBasedSecurity を 1',
    },
]

const CHECK_HINT = '止まったかは PowerShell の (Get-CimInstance Win32_ComputerSystem).HypervisorPresent が False かで確かめる'

// 管理者の権限なしで読めるものだけを読む（bcdedit の設定は管理者でないと読めないので読まない）
export const HOST_STATE_SCRIPT = [
    "$ErrorActionPreference = 'Stop'",
    '$present = [bool](Get-CimInstance Win32_ComputerSystem).HypervisorPresent',
    "$dg = 'HKLM:\\SYSTEM\\CurrentControlSet\\Control\\DeviceGuard'",
    '$vbs = (Get-ItemProperty -Path $dg -Name EnableVirtualizationBasedSecurity -ErrorAction SilentlyContinue).EnableVirtualizationBasedSecurity',
    "$hvci = (Get-ItemProperty -Path (Join-Path $dg 'Scenarios\\HypervisorEnforcedCodeIntegrity') -Name Enabled -ErrorAction SilentlyContinue).Enabled",
    '[pscustomobject]@{ hypervisorPresent = $present; vbs = $vbs; hvci = $hvci } | ConvertTo-Json -Compress',
].join('\n')

// HOST_STATE_SCRIPT の出力を読む。レジストリの値が無いときは null（デフォルトの動きで、値からは分からない）
export function parseHostState(text) {
    const raw = JSON.parse(String(text).trim())
    const flag = (value) => (value === null || value === undefined ? null : Number(value))
    return { hypervisorPresent: raw.hypervisorPresent === true, vbs: flag(raw.vbs), hvci: flag(raw.hvci) }
}

function settingNote(state, key) {
    if (key === 'launch') return ''
    const value = state[key]
    if (value === null || value === undefined) return '（いまの値は読めない）'
    return value === 0 ? '（いまは止まっている）' : '（いまは有効）'
}

// VM を起動する前の案内。ok が false なら VM を起動せずに止める
export function beforeMessage(state) {
    if (state.error) {
        return {
            ok: true,
            lines: [
                `ホストのハイパーバイザーの状態を読めませんでした（${state.error}）。動いていると VM が固まるので、固まったら README の「Hyper-V の上では撮れない」を見てください`,
            ],
        }
    }
    if (state.hypervisorPresent) {
        return {
            ok: false,
            lines: [
                'ホストの Windows のハイパーバイザーが動いています。この上では VM が途中で固まるので、VM を起動せずに止めました。',
                '次の3つを止めて再起動してから、もう一度実行してください（セキュリティと WSL2 に関わる設定なので、実行者が自分で切り替える）:',
                ...HYPERVISOR_SWITCHES.map((s, i) => `  ${i + 1}. ${s.off}${settingNote(state, s.key)}`),
                CHECK_HINT,
                '撮影をすべて終えたら、同じ3つを戻してください（戻し方は VM を動かすコマンドの最後に出ます）',
            ],
        }
    }
    return {
        ok: true,
        lines: ['ホストのハイパーバイザーは止まっています（VM を動かせます）。撮影をすべて終えたら戻してください（戻し方はこのコマンドの最後に出します）'],
    }
}

// VM を動かすコマンドの最後の案内（成功でも失敗でも出す）
export function afterMessage() {
    return [
        '── 撮影をすべて終えたら ──',
        'ホストのハイパーバイザーを止めたままです。続けて撮るならこのままでかまいません。終えたら次の3つを戻して再起動してください:',
        ...HYPERVISOR_SWITCHES.map((s, i) => `  ${i + 1}. ${s.on}`),
        '戻ったかは PowerShell の (Get-CimInstance Win32_ComputerSystem).HypervisorPresent が True かで確かめる',
    ]
}

export function readHostHypervisorState() {
    try {
        const out = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-EncodedCommand', encodePowerShell(HOST_STATE_SCRIPT)],
            { encoding: 'utf8', timeout: 60000, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] })
        return parseHostState(out)
    } catch (e) {
        return { error: String(e.message).split(/\r?\n/)[0] }
    }
}

// 前と後の案内を1組にする。前で止めたとき（ハイパーバイザーが動いていた）は、後の案内を出さない（止めていないので戻すものが無い）
export function createHypervisorNotice({ platform = process.platform, readState = readHostHypervisorState, log = console.log } = {}) {
    let checked = false
    return {
        before() {
            if (platform !== 'win32') return
            const { ok, lines } = beforeMessage(readState())
            if (!ok) throw new Error(lines.join('\n'))
            log(lines.join('\n'))
            checked = true
        },
        after() {
            if (checked) log(afterMessage().join('\n'))
        },
    }
}
