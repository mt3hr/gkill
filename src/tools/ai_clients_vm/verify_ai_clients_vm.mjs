#!/usr/bin/env node
// 編集前に読む: .claude/skills/gkill-build-test/SKILL.md「リリース前の AI 連携の検証（VM）」
//
// リリース前に、VM（導入動画の VM の ai_apps スナップショット。AI アプリが入っている）で
// インストーラーの AI 連携が実際に動くことを確かめる。`npm run test_ai_clients_vm`（run_test_suite.mjs 経由）で実行し、
// 通ればリリースゲートが要る記録（test_ai_clients_vm）が付く。
//
//   1. いまのツリーで作ったインストーラー（npm run build_windows_installer）を VM に入れる。AI アプリは全部選ぶ（無人）
//   2. 入った gkill_server の tree hash がいまのツリーと同じか（古いインストーラーで通しても意味がない）
//   3. ai_clients detect で、全アプリに gkill の項目が「gkill が書いたまま」（managed・read）で入ったか
//   4. 合言葉のメモを gkill に入れる（stdio の MCP。読み書きで起動して gkill_add_kmemo）
//   5. 各 AI アプリの画面で質問し、合言葉を答えるか（利用者が VM のウィンドウで聞き、ツールの使用を許可し、答えた合言葉を打ち込む。
//      画面はスクリーンショットで残す）
//   6. 保守モード（無人）で一部のアプリを外し、外したものだけ項目が消えるか
//   7. 残したアプリの項目を利用者が書き換えたことにし（Antigravity の項目に env を足す）、アンインストール（無人）で
//      gkill が書いたままの項目だけ消え、書き換えた項目は残るか
//   8. サンプルデータ（ツリーの resources/gkill_sample_data/ にいまの gkill_server.exe を入れたもの。sample_data_vm.mjs）の
//      LAUNCH・CONNECT・その項目での MCP・DISCONNECT が通るか
//
// VM は導入動画と同じもの（src/tools/intro_video/。VirtualBox。ホストのハイパーバイザーを止めて動かす）。
// 記録は build/ai_clients_vm/<tree の先頭7桁>/（result.json とスクリーンショット）。合言葉そのものは残さない。
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import readline from 'node:readline/promises'
import { createRequire } from 'node:module'
import { ROOT, workingTree } from '../attestation.mjs'
import { parseServerTreeHash } from '../run_test_suite.mjs'
import { createVBox, powerOffVm, runWhenUnlocked, waitFor } from '../intro_video/vbox.mjs'
import { waitForAgent } from '../intro_video/agent_client.mjs'
import { createHypervisorNotice } from '../intro_video/host_hypervisor.mjs'
import {
    AI_APPS_SNAPSHOT, AI_CLIENT_IDS, MAINTENANCE_KEEP,
    answerHasSecret, compareRegistrations, parseSkipAnswer, makeChallenge, mcpCallLines, mcpCallResult, mcpCallScript,
    psQuote, resultRecord, surfacesFor,
} from './checks.mjs'
import { GUEST_WORK, POWERSHELL, cfg, createGuest, detect as detectIn, passwordFile, runFromDesktop, sleep } from './vm_guest.mjs'
import { verifySampleDataInVm } from './sample_data_vm.mjs'

const require = createRequire(import.meta.url)
// インストーラーが入れる場所・クイックインストールのホーム
const GUEST_APP = `C:\\Users\\${cfg.guestUser}\\AppData\\Local\\Programs\\gkill`
const GUEST_HOME = `C:\\Users\\${cfg.guestUser}\\gkill`
// アンインストールの後で detect を実行するための gkill_server のコピー（アンインストールで本体が消えるため）。サンプルデータの検証もこれを使う
const GUEST_DETECT_EXE = `${GUEST_WORK}\\gkill_server_detect.exe`

function detect(guest, exe) {
    return detectIn(guest, exe, { home: GUEST_HOME })
}

async function main() {
    const version = require(path.join(ROOT, 'package.json')).version
    const installer = path.join(ROOT, 'build', 'installer', 'out', `gkill_setup_${version}.exe`)
    if (!fs.existsSync(installer)) {
        throw new Error(`インストーラーがありません: ${installer}\n  → いまのツリーで npm run build_windows_installer を実行してから、もう一度実行する`)
    }
    if (!fs.existsSync(passwordFile)) {
        throw new Error(`VM の利用者のパスワードのファイルがありません: ${passwordFile}（導入動画の VM を npm run intro_video_vm -- create で作る）`)
    }
    const tree = workingTree()
    const outDir = path.join(ROOT, 'build', 'ai_clients_vm', tree.slice(0, 7))
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(outDir, { recursive: true })
    const steps = []
    const surfaceResults = []
    const step = (name, ok, detail = '') => {
        steps.push({ name, ok, detail })
        console.log(`  ${ok ? 'OK' : 'NG'}  ${name}${detail ? '  ' + detail : ''}`)
        return ok
    }
    const rl = readline.createInterface({ input: process.stdin, output: process.stdout })
    const hypervisor = createHypervisorNotice()
    hypervisor.before()
    const vbox = createVBox()
    let finished = false
    try {
        console.log(`AI 連携の検証: tree ${tree.slice(0, 7)} version ${version}。VM のウィンドウを開いて起動します（スナップショット ${AI_APPS_SNAPSHOT}）`)
        await powerOffVm(vbox, cfg.name)
        await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'restore', AI_APPS_SNAPSHOT])
        await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=gui'])
        const { agent } = await waitForAgent({ port: cfg.agentHostPort, timeoutMs: 600000 })
        try {
            const guest = createGuest(vbox)
            await waitFor(() => guest.ps('if (Get-Process explorer -ErrorAction SilentlyContinue) { "ready" }').includes('ready'),
                { timeoutMs: 600000, intervalMs: 10000, what: 'デスクトップの表示' })
            guest.ps(`New-Item -ItemType Directory -Force -Path ${psQuote(GUEST_WORK)} | Out-Null`)
            guest.copyTo(installer, GUEST_WORK)
            const guestInstaller = `${GUEST_WORK}\\${path.basename(installer)}`
            // インストーラーのログを記録のフォルダへ持ち帰る（VM は終わりに電源を切るので、中に残しても見られない）
            const pullLog = (name) => {
                try {
                    guest.copyFrom(`${GUEST_WORK}\\${name}`, outDir)
                } catch (err) {
                    console.log(`  （${name} を持ち帰れませんでした: ${err.message.split('\n')[0]}）`)
                }
            }

            // 1. インストール（クイック・AI アプリを全部選ぶ）
            const installCode = await runFromDesktop(agent, guest, {
                name: 'install', exe: guestInstaller, timeoutMs: 900000,
                args: ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/TYPE=quick', `/GKILLAI=${AI_CLIENT_IDS.join(',')}`, `/LOG=${GUEST_WORK}\\install.log`],
            })
            pullLog('install.log')
            if (!step('インストール（クイック・AI アプリを全部選ぶ）', installCode === 0, `終了コード ${installCode}`)) return
            const exe = `${GUEST_APP}\\gkill_server.exe`

            // 2. いまのツリーのインストーラーか
            const installedTree = parseServerTreeHash(guest.ps(`& ${psQuote(exe)} --gkill_home_dir ${psQuote(`${GUEST_WORK}\\version_home`)} --log none version`))
            if (!step('入った gkill_server がいまのツリーのもの', installedTree === tree,
                installedTree === tree ? '' : `入ったのは ${installedTree ? installedTree.slice(0, 7) : '不明'}（npm run build_windows_installer を実行し直す）`)) return

            // 3. 全アプリに managed・read で入ったか
            const statuses = detect(guest, exe)
            const { surfaces, missing } = surfacesFor(statuses)
            if (!step('スナップショットに AI アプリが全部入っている', missing.length === 0, missing.join(', '))) return
            const afterInstall = compareRegistrations(statuses, Object.fromEntries(AI_CLIENT_IDS.map((id) => [id, 'managed'])), { kind: 'read' })
            step('インストールで全アプリに gkill の項目が入った（gkill が書いたまま・読み取り）', afterInstall.length === 0, afterInstall.join(' / '))

            // 4. 合言葉のメモを入れる
            const challenge = makeChallenge(crypto.randomBytes(8).toString('hex'))
            const added = mcpCallResult(guest.ps(mcpCallScript({
                exe,
                args: ['--gkill_home_dir', GUEST_HOME, '--log', 'none', 'mcp', '--kind', 'readwrite'],
                lines: mcpCallLines('gkill_add_kmemo', { content: challenge.memo }),
            })))
            if (!step('合言葉のメモを入れた（stdio の MCP・gkill_add_kmemo）', added.ok, added.reason)) return

            // 5. 各アプリの画面で質問する
            fs.writeFileSync(path.join(outDir, 'question.txt'), challenge.question + '\n')
            guest.writeFile(`${GUEST_WORK}\\question.txt`, challenge.question)
            console.log('\n各 AI アプリの画面で、次の質問をしてください（VM のデスクトップの ai_clients_vm\\question.txt と同じ文。クリップボードにも入れます）:')
            console.log(`  ${challenge.question}`)
            console.log('ツールの使用の許可を求められたら許可してください。サインインが要るアプリは、このときサインインしてください。\n')
            for (const surface of surfaces) {
                await runFromDesktop(agent, guest, {
                    name: 'clipboard', exe: POWERSHELL, timeoutMs: 60000,
                    args: ['-NoProfile', '-Command', `Get-Content -Raw -Encoding UTF8 '${GUEST_WORK}\\question.txt' | Set-Clipboard`],
                })
                console.log(`── ${surface.label}: ${surface.how}質問を貼り付けて送ってください`)
                const typed = await rl.question('   答えが出たら、AI が答えた合言葉を打ち込んで Enter（答えられなかったら空のまま Enter。プランの都合などで試せないアプリは「skip 理由」）: ')
                const screenshot = path.join(outDir, `${surface.id}.png`)
                vbox.run(['controlvm', cfg.name, 'screenshotpng', screenshot], { quiet: true })
                const skipReason = parseSkipAnswer(typed)
                const skipped = skipReason !== null
                const ok = skipped || answerHasSecret(typed, challenge.secret)
                const note = skipped ? `試せないので OK 扱い（${skipReason}）` : ok ? '' : '合言葉が一致しない'
                surfaceResults.push({ ...surface, ok, skipped, screenshot: path.relative(ROOT, screenshot), note })
                console.log(`   ${ok ? 'OK' : 'NG'}  ${surface.label}${skipped ? '（' + note + '）' : ok ? '' : '（合言葉が一致しません。画面のスクリーンショットを見てください: ' + screenshot + '）'}`)
            }

            // 6. 保守モードで一部を外す。
            // Claude Desktop だけ先に閉じる（起動中の Claude Desktop には書かない決まり。利用者も閉じてから行う）。
            // ほかの AI アプリは開いたままにし、それらが起動した gkill（MCP サーバ）が exe を使用中にしていても、
            // インストーラーが止めて上書きできることを確かめる（止めないと「使用中」で中止になる）
            guest.ps("Get-Process claude -ErrorAction SilentlyContinue | Where-Object { $_.Path -like '*\\WindowsApps\\Claude_*' -or $_.Path -like '*\\AnthropicClaude\\*' } | Stop-Process -Force")
            await sleep(5000)
            // 保守モードの前の AI アプリの設定を持ち帰る（アプリを使った後に gkill の項目が「書き換えられた」と見えたとき、何が足されたかを見るため）。
            // 中身を読んで手元に書く（Copy-Item は、アプリが開いたままのファイルをコピーできないのにエラーも出ないことがある）
            for (const [relative, saveAs] of [['.codex\\config.toml', 'codex_config_before_maintenance.toml'], ['.gemini\\config\\mcp_config.json', 'antigravity_mcp_config_before_maintenance.json']]) {
                try {
                    const content = guest.ps(`$file = Join-Path $env:USERPROFILE ${psQuote(relative)}\nif (Test-Path $file) { Get-Content -Raw -Encoding UTF8 $file }`)
                    fs.writeFileSync(path.join(outDir, saveAs), content)
                } catch (err) {
                    console.log(`  （${saveAs} を持ち帰れませんでした: ${err.message.split('\n')[0]}）`)
                }
            }
            const mcpBefore = guest.ps(`@(Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -eq ${psQuote(exe)} -and $_.CommandLine -match ' mcp ' }).Count`).trim()
            const maintCode = await runFromDesktop(agent, guest, {
                name: 'maintenance', exe: guestInstaller, timeoutMs: 900000,
                args: ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/GKILLMAINT=ai', `/GKILLAI=${MAINTENANCE_KEEP.join(',')}`, `/LOG=${GUEST_WORK}\\maintenance.log`],
            })
            pullLog('maintenance.log')
            step('保守モード（AI 連携の設定を変える）', maintCode === 0, `終了コード ${maintCode}（始める前に AI アプリの gkill が ${mcpBefore} 個動いていた）`)
            const afterMaint = compareRegistrations(detect(guest, exe),
                Object.fromEntries(AI_CLIENT_IDS.map((id) => [id, MAINTENANCE_KEEP.includes(id) ? 'managed' : 'none'])))
            step(`保守モードで外したアプリだけ項目が消えた（残す: ${MAINTENANCE_KEEP.join(', ')}）`, afterMaint.length === 0, afterMaint.join(' / '))

            // 7. 利用者が書き換えた項目はアンインストールで残る
            guest.ps(`Copy-Item -Force ${psQuote(exe)} ${psQuote(GUEST_DETECT_EXE)}`)
            guest.ps([
                `$file = Join-Path $env:USERPROFILE '.gemini\\config\\mcp_config.json'`,
                '$json = Get-Content -Raw -Encoding UTF8 $file | ConvertFrom-Json',
                "$json.mcpServers.gkill | Add-Member -NotePropertyName env -NotePropertyValue ([pscustomobject]@{ GKILL_NOTE = 'edited-by-user' }) -Force",
                '[System.IO.File]::WriteAllText($file, ($json | ConvertTo-Json -Depth 20), (New-Object System.Text.UTF8Encoding($false)))',
            ].join('\n'))
            const edited = compareRegistrations(detect(guest, GUEST_DETECT_EXE), { antigravity: 'modified' })
            step('利用者が書き換えた項目を detect が modified と見る', edited.length === 0, edited.join(' / '))
            const uninstallCode = await runFromDesktop(agent, guest, {
                name: 'uninstall', exe: `${GUEST_APP}\\unins000.exe`, timeoutMs: 600000,
                args: ['/VERYSILENT', '/SUPPRESSMSGBOXES', `/LOG=${GUEST_WORK}\\uninstall.log`],
            })
            pullLog('uninstall.log')
            step('アンインストール', uninstallCode === 0, `終了コード ${uninstallCode}`)
            // アンインストーラーは自分を消すために子プロセスを起動して先に戻るので、本体が消えるまで待つ
            await waitFor(() => guest.ps(`Test-Path ${psQuote(exe)}`).trim() === 'False', { timeoutMs: 300000, intervalMs: 5000, what: 'gkill_server.exe が消えること' })
            await sleep(3000)
            // 書き換えた項目は残し、gkill の記録からは外す（もう gkill の項目ではないので、detect は other と見る）
            const afterUninstall = compareRegistrations(detect(guest, GUEST_DETECT_EXE), { claude_code: 'none', antigravity: 'other' })
            step('アンインストールで gkill が書いたままの項目だけ消え、書き換えた項目は残った', afterUninstall.length === 0, afterUninstall.join(' / '))

            // 8. サンプルデータ（いまのツリーのサンプルデータといまの exe。リリースの zip と同じ組み合わせ）
            await verifySampleDataInVm({ vbox, agent, guest, guestExe: GUEST_DETECT_EXE, outDir, step })
            finished = true
        } finally {
            agent.close()
        }
    } finally {
        rl.close()
        const record = resultRecord({ tree, version, steps, surfaces: surfaceResults, finishedAt: new Date().toISOString() })
        if (!finished) record.ok = false
        fs.writeFileSync(path.join(outDir, 'result.json'), JSON.stringify(record, null, 2) + '\n')
        await powerOffVm(vbox, cfg.name).catch(() => {})
        hypervisor.after()
        console.log(`\n記録: ${path.relative(ROOT, outDir)}`)
        process.exitCode = record.ok ? 0 : 1
        if (!record.ok) console.error('AI 連携の検証 NG。リリースゲートの記録は付きません。')
    }
}

main().catch((e) => {
    console.error(e.message)
    process.exit(1)
})
