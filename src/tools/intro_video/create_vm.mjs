// 導入動画の撮影用の VM を作る・整える（`npm run intro_video_vm -- <サブコマンド>`）。
//   create --iso <path> [--image-index <n>]  VM を作り、Windows を無人インストールする（数十分かかる。窓が開く）
//   setup                                    インストールが済んだ VM に入力係と設定を入れ、再起動して入力係の応答を確かめる
//   snapshot <name>                          VM を止めてスナップショットを取る（clean・sample_ready・claude_ready）
//   screenshot                               いまの VM の画面を build/video/vm/screen.png に保存する（様子を見る用）
// 手順の全体は README.md の「VM の用意」。VM の利用者のパスワードは使い捨てで、build/video/vm/ に置く（追跡しない）。
import fs from 'node:fs'
import path from 'node:path'
import crypto from 'node:crypto'
import { fileURLToPath } from 'node:url'
import { VM_DEFAULTS, createVmCommands, customizeUnattendedTemplate, findOsTypeId, guestAuthArgs, unattendedArgs } from './vm_commands.mjs'
import { createVBox, runWhenUnlocked, shutdownVm, waitFor } from './vbox.mjs'
import { waitForAgent } from './agent_client.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(here, '..', '..', '..')
export const vmWorkDir = path.join(repoRoot, 'build', 'video', 'vm')
const passwordFile = path.join(vmWorkDir, 'guest_password.local.txt')
const guestFilesDir = path.join(vmWorkDir, 'guest_files')
const GUEST_SCRIPTS = ['agent.ps1', 'boot.ps1', 'setup_user.ps1']
const POWERSHELL = 'C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe'

function ensurePassword() {
    fs.mkdirSync(vmWorkDir, { recursive: true })
    if (!fs.existsSync(passwordFile)) {
        // 使い捨ての VM の、撮影専用の利用者のパスワード（このファイルにだけ置く）
        fs.writeFileSync(passwordFile, crypto.randomBytes(18).toString('base64url'), { mode: 0o600 })
    }
    return fs.readFileSync(passwordFile, 'utf8').trim()
}

// VM へ渡すファイル一式を build/video/vm/guest_files/ にそろえる（設定値は VM_DEFAULTS から書き出す）
function stageGuestFiles(cfg, password) {
    fs.mkdirSync(guestFilesDir, { recursive: true })
    for (const name of GUEST_SCRIPTS) fs.copyFileSync(path.join(here, 'vm', name), path.join(guestFilesDir, name))
    const guestConfig = {
        user: cfg.guestUser,
        password,
        agentGuestPort: cfg.agentGuestPort,
        cdpGuestPort: cfg.cdpGuestPort,
        edgeDebugPort: cfg.edgeDebugPort,
        natGateway: cfg.natGateway,
    }
    fs.writeFileSync(path.join(guestFilesDir, 'guest_config.json'), JSON.stringify(guestConfig, null, 2))
    return [...GUEST_SCRIPTS, 'guest_config.json'].map((name) => path.join(guestFilesDir, name))
}

async function create(vbox, cfg, { iso, imageIndex }) {
    if (!iso || !fs.existsSync(iso)) throw new Error(`ISO が見つかりません: ${iso ?? '（--iso で指定してください）'}`)
    if (vbox.exists(cfg.name)) throw new Error(`VM ${cfg.name} はもうあります。作り直すときは VirtualBox で消してから流してください`)
    const osType = findOsTypeId(vbox.run(['list', 'ostypes'], { quiet: true }), cfg.osTypeDescription)
    if (osType === null) throw new Error(`この VirtualBox は「${cfg.osTypeDescription}」の OS 種別を知りません。VirtualBox を上げてください`)
    ensurePassword()
    vbox.run(['createvm', `--name=${cfg.name}`, `--ostype=${osType}`, '--register'])
    const vmDir = path.dirname(vbox.info(cfg.name).CfgFile)
    for (const args of createVmCommands(cfg, { diskPath: path.join(vmDir, `${cfg.name}.vdi`) })) vbox.run(args)
    const scriptTemplate = writeUnattendedTemplate(vbox)
    vbox.run(unattendedArgs(cfg, { iso: path.resolve(iso), passwordFile, imageIndex, scriptTemplate }))
    await pressKeyForDvdBoot(vbox, cfg)
    console.log('\nWindows の無人インストールを始めました（数十分かかります）。')
    console.log('デスクトップが出て落ち着いたら、次を流してください:  npm run intro_video_vm -- setup')
}

// VirtualBox 付属の応答ファイルのひな形を書き換えて build/video/vm/ に置く（理由は customizeUnattendedTemplate）
function writeUnattendedTemplate(vbox) {
    const source = path.join(path.dirname(vbox.exe), 'UnattendedTemplates', 'win_nt6_unattended.xml')
    if (!fs.existsSync(source)) throw new Error(`VirtualBox の応答ファイルのひな形が見つかりません: ${source}`)
    const target = path.join(vmWorkDir, 'win_nt6_unattended.xml')
    fs.writeFileSync(target, customizeUnattendedTemplate(fs.readFileSync(source, 'utf8')))
    return target
}

// EFI の VM は ISO から起動するときに「Press any key to boot from CD or DVD」で数秒だけ待ち、
// 押されなければブートマネージャーへ落ちる（VirtualBox 7.0 で見た。7.2 は待たない起動ファイルを使うので、送っても害は無い）。
// 起動直後にしばらく Space を送り続ける
async function pressKeyForDvdBoot(vbox, cfg, { durationMs = 20000, intervalMs = 700 } = {}) {
    const deadline = Date.now() + durationMs
    while (Date.now() < deadline) {
        try {
            // Space の押下と離上のスキャンコード（PC/AT の set 1）
            vbox.run(['controlvm', cfg.name, 'keyboardputscancode', '39', 'b9'], { quiet: true })
        } catch {
            // 起動の直後は受け付けないことがある
        }
        await new Promise((resolve) => setTimeout(resolve, intervalMs))
    }
}

function guestRun(vbox, cfg, args, { quiet = false } = {}) {
    return vbox.run(['guestcontrol', cfg.name, 'run', ...guestAuthArgs(cfg, passwordFile),
        '--profile', `--exe=${POWERSHELL}`, '--wait-stdout', '--wait-stderr', '--',
        'powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', ...args], { quiet })
}

async function rebootAndWaitAgent(vbox, cfg) {
    await shutdownVm(vbox, cfg.name)
    await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=gui'])
    const { agent, info } = await waitForAgent({ port: cfg.agentHostPort, timeoutMs: 300000 })
    agent.close()
    return info
}

async function setup(vbox, cfg) {
    const password = ensurePassword()
    if (vbox.state(cfg.name) !== 'running') await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=gui'])
    console.log('Guest Additions とサインインを待っています…')
    await waitFor(() => vbox.guestProperty(cfg.name, '/VirtualBox/GuestAdd/Version') !== null
        && Number(vbox.guestProperty(cfg.name, '/VirtualBox/GuestInfo/OS/LoggedInUsers') ?? '0') > 0,
    // Hyper-V の上（WSL2 のある PC）ではインストールが遅いので、長めに待つ
    { timeoutMs: 5400000, intervalMs: 15000, what: 'Guest Additions の起動とサインイン' })
    // 初回のサインインは「サインインした」と出てからもアカウントの準備（「これには数分かかる場合があります」）が続き、
    // その間は guestcontrol のセッションが「starting」のまま始まらない。デスクトップ（explorer）が出るまで待つ
    console.log('デスクトップが出るのを待っています…')
    await waitFor(() => guestRun(vbox, cfg, ['-Command', 'if (Get-Process explorer -ErrorAction SilentlyContinue) { "ready" }'], { quiet: true }).includes('ready'),
        { timeoutMs: 1800000, intervalMs: 15000, what: 'デスクトップの表示' })

    const files = stageGuestFiles(cfg, password)
    // 書き込み先がフォルダであることを末尾の区切りで示す（VirtualBox 7.2 は、無いと既存のフォルダを
    // 「上書きできない宛先」とみなして止まる。フォルダは無人インストールの後処理が作ってある）
    vbox.run(['guestcontrol', cfg.name, 'copyto', ...guestAuthArgs(cfg, passwordFile),
        `--target-directory=${cfg.guestDir}\\`, ...files])
    console.log(guestRun(vbox, cfg, ['-File', `${cfg.guestDir}\\setup_user.ps1`]))

    // boot.ps1（SYSTEM）は起動のたびに流れ、入力係のタスクを登録する。登録より先にサインインが済むと
    // その回は入力係が立たないので、応答が無ければもう1回再起動する
    let info
    try {
        info = await rebootAndWaitAgent(vbox, cfg)
    } catch {
        console.log('入力係が応答しないので、もう一度再起動します')
        info = await rebootAndWaitAgent(vbox, cfg)
    }
    console.log(`入力係が応答しました: 利用者 ${info.user}、画面 ${info.screen.width}x${info.screen.height}`)
    if (info.screen.width !== cfg.width || info.screen.height !== cfg.height) {
        vbox.run(['controlvm', cfg.name, 'setvideomodehint', String(cfg.width), String(cfg.height), '32'])
        console.log(`画面を ${cfg.width}x${cfg.height} にしました。スナップショットの前に VM の画面で確かめてください`)
    }
    console.log('問題が無ければ、次を流してスナップショットを取ってください:  npm run intro_video_vm -- snapshot clean')
}

async function snapshot(vbox, cfg, name) {
    if (!name) throw new Error('スナップショットの名前を指定してください（clean・sample_ready・claude_ready）')
    await shutdownVm(vbox, cfg.name)
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'take', name])
    console.log(`スナップショット ${name} を取りました`)
}

export function parseArgs(argv) {
    const [command, ...rest] = argv
    const options = { command, positional: [], iso: null, imageIndex: null }
    for (let i = 0; i < rest.length; i++) {
        const arg = rest[i]
        if (arg === '--iso') options.iso = rest[++i]
        else if (arg.startsWith('--iso=')) options.iso = arg.slice('--iso='.length)
        else if (arg === '--image-index') options.imageIndex = Number(rest[++i])
        else if (arg.startsWith('--image-index=')) options.imageIndex = Number(arg.slice('--image-index='.length))
        else if (arg.startsWith('--')) throw new Error(`知らない引数です: ${arg}`)
        else options.positional.push(arg)
    }
    if (options.imageIndex !== null && !Number.isInteger(options.imageIndex)) throw new Error('--image-index は整数で指定してください')
    return options
}

async function main() {
    const options = parseArgs(process.argv.slice(2))
    const vbox = createVBox()
    const cfg = VM_DEFAULTS
    switch (options.command) {
        case 'create': await create(vbox, cfg, options); break
        case 'setup': await setup(vbox, cfg); break
        case 'snapshot': await snapshot(vbox, cfg, options.positional[0]); break
        case 'screenshot': {
            fs.mkdirSync(vmWorkDir, { recursive: true })
            const file = path.join(vmWorkDir, 'screen.png')
            vbox.run(['controlvm', cfg.name, 'screenshotpng', file])
            console.log(file)
            break
        }
        default:
            throw new Error('使い方: npm run intro_video_vm -- create --iso <path> | setup | snapshot <name> | screenshot')
    }
}

function isDirectRun() {
    if (!process.argv[1]) return false
    const a = path.resolve(process.argv[1])
    const b = fileURLToPath(import.meta.url)
    return process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b
}
if (isDirectRun()) {
    main().catch((e) => {
        console.error(e.message)
        process.exit(1)
    })
}
