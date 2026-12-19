// 導入動画の撮影用の VM を作る・整える（`npm run intro_video_vm -- <サブコマンド>`）。
//   create --iso <path> [--image-index <n>]  VM を作り、Windows を無人インストールする（数十分かかる。ウィンドウが開く）
//   setup                                    インストールが済んだ VM に入力エージェントと設定を入れ、再起動して入力エージェントの応答を確かめる
//   snapshot <name>                          VM を止めてスナップショットを取る（clean・sample_ready・claude_ready・claude_max）
//   sample_ready [--replace]                 clean から起動し、GitHub の最新リリースのサンプルデータを入れて sample_ready を取る
//   ai_apps [--replace]                      clean から起動し、AI アプリを入れ、利用者のサインインを待って ai_apps を取る
//                                            （リリース前の AI 連携の検証 npm run test_ai_clients_vm が使う）
//   screenshot                               いまの VM の画面を build/video/vm/screen.png に保存する（様子を見る用）
// 手順の全体は README.md の「VM の用意」。VM の利用者のパスワードは使い捨てで、build/video/vm/ に置く（追跡しない）。
import fs from 'node:fs'
import path from 'node:path'
import crypto from 'node:crypto'
import { fileURLToPath } from 'node:url'
import readline from 'node:readline/promises'
import { AI_APPS, VM_DEFAULTS, aiAppsInstallScript, createVmCommands, customizeUnattendedTemplate, encodePowerShell, findOsTypeId, guestAuthArgs, parseAiAppsResult, pickSampleDataAsset, sampleDataInstallScript, snapshotNames, unattendedArgs } from './vm_commands.mjs'
import { launcherCmd } from '../ai_clients_vm/checks.mjs'
import { createVBox, powerOffVm, runWhenUnlocked, shutdownVm, waitFor } from './vbox.mjs'
import { waitForAgent } from './agent_client.mjs'
import { createHypervisorNotice } from './host_hypervisor.mjs'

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
    if (vbox.exists(cfg.name)) throw new Error(`VM ${cfg.name} はもうあります。作り直すときは VirtualBox で消してから実行してください`)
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
    console.log('デスクトップが出て落ち着いたら、次を実行してください:  npm run intro_video_vm -- setup')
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
// 押されなければブートマネージャーの画面になる（VirtualBox 7.0 で見た。7.2 は待たない起動ファイルを使うので、送っても害は無い）。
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

    // boot.ps1（SYSTEM）は起動のたびに実行され、入力エージェントのタスクを登録する。登録より先にサインインが済むと
    // その回は入力エージェントが起動しないので、応答が無ければもう1回再起動する
    let info
    try {
        info = await rebootAndWaitAgent(vbox, cfg)
    } catch {
        console.log('入力エージェントが応答しないので、もう一度再起動します')
        info = await rebootAndWaitAgent(vbox, cfg)
    }
    console.log(`入力エージェントが応答しました: 利用者 ${info.user}、画面 ${info.screen.width}x${info.screen.height}`)
    if (info.screen.width !== cfg.width || info.screen.height !== cfg.height) {
        vbox.run(['controlvm', cfg.name, 'setvideomodehint', String(cfg.width), String(cfg.height), '32'])
        console.log(`画面を ${cfg.width}x${cfg.height} にしました。スナップショットの前に VM の画面で確かめてください`)
    }
    console.log('問題が無ければ、次を実行してスナップショットを取ってください:  npm run intro_video_vm -- snapshot clean')
}

async function snapshot(vbox, cfg, name) {
    if (!name) throw new Error('スナップショットの名前を指定してください（clean・sample_ready・claude_ready・claude_max・ai_apps）')
    await shutdownVm(vbox, cfg.name)
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'take', name])
    console.log(`スナップショット ${name} を取りました`)
}

// clean にサンプルデータを足したスナップショット sample_ready を作る（1本目の冒頭部分・2本目が使う）。
// サンプルデータは撮影で見せるものと同じく GitHub の最新リリースから取る（手元の resources/ はバージョンがずれうる）。
// サーバの起動は台本の前処理で行うので、ここでは展開までにする
async function sampleReady(vbox, cfg, options) {
    ensurePassword()
    const existing = snapshotNames(vbox.run(['snapshot', cfg.name, 'list', '--machinereadable'], { quiet: true }))
    if (!existing.includes('clean')) throw new Error('スナップショット clean がありません（先に README の「VM の用意」を済ませてください）')
    if (existing.includes('sample_ready') && !options.replace) {
        throw new Error('スナップショット sample_ready はもうあります。作り直すときは --replace を付けてください（今の sample_ready は消えます）')
    }
    const res = await fetch('https://api.github.com/repos/mt3hr/gkill/releases/latest', { headers: { Accept: 'application/vnd.github+json', 'User-Agent': 'gkill-intro-video' } })
    if (!res.ok) throw new Error(`GitHub の最新リリースを読めませんでした（HTTP ${res.status}）`)
    const release = await res.json()
    const asset = pickSampleDataAsset(release)
    console.log(`サンプルデータ: ${asset.name}（${release.tag_name}）`)

    await powerOffVm(vbox, cfg.name)
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'restore', 'clean'])
    // 撮影が入れた日付のずれを外す（VM の時計が古いと、GitHub の証明書がまだ有効でないと言われることがある）
    await runWhenUnlocked(vbox, ['modifyvm', cfg.name, '--bios-system-time-offset=0'])
    await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=headless'])
    const { agent } = await waitForAgent({ port: cfg.agentHostPort, timeoutMs: 600000 })
    agent.close()
    // -Command で渡すと、VM の中で引用符が崩れて構文エラーになった（VirtualBox 7.2）。-EncodedCommand で渡す
    await waitFor(() => guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell('if (Get-Process explorer -ErrorAction SilentlyContinue) { "ready" }')], { quiet: true }).includes('ready'),
        { timeoutMs: 600000, intervalMs: 5000, what: 'デスクトップの表示' })
    const out = guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell(sampleDataInstallScript(cfg, asset))])
    if (!out.includes('sample_ready_ok')) throw new Error(`サンプルデータを入れられませんでした:\n${out}`)

    await shutdownVm(vbox, cfg.name)
    if (existing.includes('sample_ready')) await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'delete', 'sample_ready'])
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'take', 'sample_ready'])
    console.log('スナップショット sample_ready を取りました')
}

// clean に AI アプリを入れたスナップショット ai_apps を作る（リリース前の AI 連携の検証が使う。src/tools/ai_clients_vm/）。
// 入れるのは VM のデスクトップから（ふつうの権限で。入力エージェントは管理者で動いているのでエクスプローラーを挟む）。
// サインインは自動にしない: ウィンドウを出して起動し、利用者が各アプリにサインインし終えたら Enter で続ける
async function aiApps(vbox, cfg, options) {
    ensurePassword()
    const existing = snapshotNames(vbox.run(['snapshot', cfg.name, 'list', '--machinereadable'], { quiet: true }))
    if (!existing.includes('clean')) throw new Error('スナップショット clean がありません（先に README の「VM の用意」を済ませてください）')
    if (existing.includes('ai_apps') && !options.replace) {
        throw new Error('スナップショット ai_apps はもうあります。作り直すときは --replace を付けてください（今の ai_apps は消えます）')
    }
    await powerOffVm(vbox, cfg.name)
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'restore', 'clean'])
    await runWhenUnlocked(vbox, ['modifyvm', cfg.name, '--bios-system-time-offset=0'])
    await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=gui'])
    const { agent } = await waitForAgent({ port: cfg.agentHostPort, timeoutMs: 600000 })
    try {
        await waitFor(() => guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell('if (Get-Process explorer -ErrorAction SilentlyContinue) { "ready" }')], { quiet: true }).includes('ready'),
            { timeoutMs: 600000, intervalMs: 5000, what: 'デスクトップの表示' })
        const work = `${cfg.guestDir}\\ai_apps`
        const script = `${work}\\install_ai_apps.ps1`
        const log = `${work}\\install_ai_apps.log`
        const done = `${work}\\install_ai_apps.done`
        const put = (file, text) => guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell(
            `New-Item -ItemType Directory -Force -Path '${work}' | Out-Null; [System.IO.File]::WriteAllBytes('${file}', [Convert]::FromBase64String('${Buffer.from(text, 'utf8').toString('base64')}'))`)], { quiet: true })
        // UTF-8 の BOM を付ける（Windows PowerShell 5.1 は BOM の無いスクリプトを ANSI で読み、日本語の文字列が化ける）
        put(script, '\uFEFF' + aiAppsInstallScript())
        const cmd = `${work}\\install_ai_apps.cmd`
        put(cmd, launcherCmd({ exe: 'powershell.exe', args: ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', `& '${script}' *> '${log}'`], doneFile: done }))
        console.log(`AI アプリを入れています（${AI_APPS.map((a) => a.label).join('・')}）。インストーラーの画面が出たら VM のウィンドウで進めてください…`)
        await agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: [cmd], cwd: 'C:\\' })
        await waitFor(() => guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell(`if (Test-Path '${done}') { 'finished' }`)], { quiet: true }).includes('finished'),
            { timeoutMs: 3600000, intervalMs: 10000, what: 'AI アプリのインストール' })
        const out = guestRun(vbox, cfg, ['-EncodedCommand', encodePowerShell(`Get-Content -Raw -Encoding UTF8 '${log}'`)], { quiet: true })
        const { done: finished, results } = parseAiAppsResult(out)
        for (const app of AI_APPS) {
            const r = results.find((x) => x.id === app.id)
            console.log(`  ${r?.ok ? 'OK' : 'NG'}  ${app.label}${r && !r.ok ? '  ' + r.reason : ''}${r ? '' : '  （結果の行が無い）'}`)
        }
        if (!finished || results.length !== AI_APPS.length || results.some((r) => !r.ok)) {
            throw new Error(`入らなかった AI アプリがあります。VM の ${log} を見てください（スナップショットは取りません）`)
        }
        console.log('\nVM のウィンドウで、次のアプリにサインインしてください（アカウントは撮影・検証の外で用意したもの）:')
        console.log('  Claude Desktop / ChatGPT / Antigravity / Antigravity IDE / ターミナルで claude / ターミナルで codex')
        console.log('ほかのアプリの設定は変えないでください。gkill はまだ入れません（検証のたびにいまのインストーラーで入れる）。')
        const rl = readline.createInterface({ input: process.stdin, output: process.stdout })
        try {
            await rl.question('サインインし終えたら Enter（VM を止めてスナップショット ai_apps を取ります）: ')
        } finally {
            rl.close()
        }
    } finally {
        agent.close()
    }
    await shutdownVm(vbox, cfg.name)
    if (existing.includes('ai_apps')) await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'delete', 'ai_apps'])
    await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'take', 'ai_apps'])
    console.log('スナップショット ai_apps を取りました')
}

export function parseArgs(argv) {
    const [command, ...rest] = argv
    const options = { command, positional: [], iso: null, imageIndex: null, replace: false }
    for (let i = 0; i < rest.length; i++) {
        const arg = rest[i]
        if (arg === '--iso') options.iso = rest[++i]
        else if (arg.startsWith('--iso=')) options.iso = arg.slice('--iso='.length)
        else if (arg === '--image-index') options.imageIndex = Number(rest[++i])
        else if (arg.startsWith('--image-index=')) options.imageIndex = Number(arg.slice('--image-index='.length))
        else if (arg === '--replace') options.replace = true
        else if (arg.startsWith('--')) throw new Error(`不明な引数です: ${arg}`)
        else options.positional.push(arg)
    }
    if (options.imageIndex !== null && !Number.isInteger(options.imageIndex)) throw new Error('--image-index は整数で指定してください')
    return options
}

async function main() {
    const options = parseArgs(process.argv.slice(2))
    // VM を動かすサブコマンドは、前にホストのハイパーバイザーを確かめ、最後に戻し方を出す（screenshot は動いている VM を見るだけ）
    if (VM_SUBCOMMANDS.has(options.command)) hypervisor.before()
    const vbox = createVBox()
    const cfg = VM_DEFAULTS
    switch (options.command) {
        case 'create': await create(vbox, cfg, options); break
        case 'setup': await setup(vbox, cfg); break
        case 'snapshot': await snapshot(vbox, cfg, options.positional[0]); break
        case 'sample_ready': await sampleReady(vbox, cfg, options); break
        case 'ai_apps': await aiApps(vbox, cfg, options); break
        case 'screenshot': {
            fs.mkdirSync(vmWorkDir, { recursive: true })
            const file = path.join(vmWorkDir, 'screen.png')
            vbox.run(['controlvm', cfg.name, 'screenshotpng', file])
            console.log(file)
            break
        }
        default:
            throw new Error('使い方: npm run intro_video_vm -- create --iso <path> | setup | snapshot <name> | sample_ready [--replace] | ai_apps [--replace] | screenshot')
    }
}

const VM_SUBCOMMANDS = new Set(['create', 'setup', 'snapshot', 'sample_ready', 'ai_apps'])
const hypervisor = createHypervisorNotice()

function isDirectRun() {
    if (!process.argv[1]) return false
    const a = path.resolve(process.argv[1])
    const b = fileURLToPath(import.meta.url)
    return process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b
}
if (isDirectRun()) {
    main().then(() => hypervisor.after(), (e) => {
        console.error(e.message)
        hypervisor.after()
        process.exit(1)
    })
}
