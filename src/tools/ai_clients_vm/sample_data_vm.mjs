// 編集前に読む: .claude/skills/gkill-build-test/SKILL.md「リリース前の AI 連携の検証（VM）」
//
// サンプルデータ（resources/gkill_sample_data/）を、いまのツリーの gkill_server.exe と組にして VM で動かす。
// リリースの zip（package_release.mjs sample_data）と同じ組み合わせ（バッチ・DB はツリーのもの、exe はいまのビルド）で、
//   1. LAUNCH_GKILL_SAMPLE_DATA.bat をダブルクリックして、migrate を通ってサーバが 127.0.0.1:8888 で応えるか
//   2. CONNECT_AI_SAMPLE_DATA.bat で、入っている AI アプリ全部に gkill_sample_data の項目が「gkill が書いたまま」（read）で入るか
//   3. AI アプリの設定に書かれた項（Antigravity の設定ファイル）のとおりに MCP を起動して、サンプルデータの rep を読めるか
//   4. DISCONNECT_AI_SAMPLE_DATA.bat で、その項目が全部消えるか
// を確かめる。verify_ai_clients_vm.mjs（リリースゲートの test_ai_clients_vm）の最後と、
// verify_sample_data_vm.mjs（サンプルデータだけを先に確かめる。記録は付かない）から呼ぶ。
import fs from 'node:fs'
import path from 'node:path'
import { ROOT } from '../attestation.mjs'
import { waitFor } from '../intro_video/vbox.mjs'
import {
    AI_CLIENT_IDS, SAMPLE_DATA_BATS, SAMPLE_DATA_ENTRY_NAME, SAMPLE_DATA_URL,
    batchRunnerCmd, compareRegistrations, mcpCallLines, mcpCallResult, mcpCallScript, mcpCallText, psQuote, repNameCount,
} from './checks.mjs'
import { GUEST_WORK, cfg, detect, runFromDesktop, sleep } from './vm_guest.mjs'

const SAMPLE_SOURCE = path.join(ROOT, 'resources', 'gkill_sample_data')
export const GUEST_SAMPLE = `${GUEST_WORK}\\gkill_sample_data`

// サンプルデータのサーバと、それが開いた Edge を止める（LAUNCH のウィンドウはサーバが終わると閉じる）
function stopSampleServer(guest) {
    guest.ps([
        `Get-Process gkill_server -ErrorAction SilentlyContinue | Where-Object { $_.Path -like ${psQuote(GUEST_SAMPLE + '\\*')} } | Stop-Process -Force -ErrorAction SilentlyContinue`,
        'Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue',
        'exit 0',
    ].join('\n'))
}

// guestExe は VM の中にある、いまのツリーの gkill_server.exe（呼ぶ側が tree を確かめておく）。
// step(name, ok, detail) は各ステップの記録（verify_ai_clients_vm.mjs と同じ形）。戻り値は全ステップが通ったか
export async function verifySampleDataInVm({ vbox, agent, guest, guestExe, outDir, step: record }) {
    let failed = false
    const step = (name, ok, detail) => {
        if (!ok) failed = true
        return record(name, ok, detail)
    }
    if (!fs.existsSync(path.join(SAMPLE_SOURCE, SAMPLE_DATA_BATS.launch))) {
        return step('サンプルデータを置く', false, `${SAMPLE_SOURCE} にバッチが無い`)
    }
    // 1. 置く（リリースの zip と同じく、ツリーのサンプルデータにいまの exe を入れる）
    guest.ps(`Remove-Item -Recurse -Force -ErrorAction SilentlyContinue ${psQuote(GUEST_SAMPLE)}\nNew-Item -ItemType Directory -Force -Path ${psQuote(GUEST_WORK)} | Out-Null`)
    guest.copyTo(SAMPLE_SOURCE, GUEST_WORK, { recursive: true })
    guest.ps(`Copy-Item -Force ${psQuote(guestExe)} ${psQuote(GUEST_SAMPLE + '\\gkill_server.exe')}`)
    const placed = guest.ps(`Test-Path ${psQuote(GUEST_SAMPLE + '\\' + SAMPLE_DATA_BATS.launch)}; Test-Path ${psQuote(GUEST_SAMPLE + '\\configs\\account.db')}`)
    if (!step('サンプルデータを置く（ツリーのサンプルデータ + いまの gkill_server.exe）', !/False/.test(placed), placed.trim().replace(/\r?\n/g, ' '))) return false
    const exe = `${GUEST_SAMPLE}\\gkill_server.exe`

    try {
        // 2. LAUNCH（ダブルクリックと同じ。migrate → ブラウザ → サーバ）
        await agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: [`${GUEST_SAMPLE}\\${SAMPLE_DATA_BATS.launch}`], cwd: 'C:\\' })
        let up = true
        try {
            await waitFor(() => guest.ps(`try { (Invoke-WebRequest -UseBasicParsing -TimeoutSec 5 ${psQuote(SAMPLE_DATA_URL)}).StatusCode } catch { 'down' }`).trim() === '200',
                { timeoutMs: 180000, intervalMs: 5000, what: 'サンプルデータのサーバの応答' })
        } catch {
            up = false
        }
        await sleep(5000)
        const launchShot = path.join(outDir, 'sample_data_launch.png')
        vbox.run(['controlvm', cfg.name, 'screenshotpng', launchShot], { quiet: true })
        if (!step(`LAUNCH で migrate を通ってサーバが ${SAMPLE_DATA_URL} で応えた`, up,
            up ? '' : `応えない（migrate が止めたか、起動できない。画面: ${path.relative(ROOT, launchShot)}）`)) return false

        // 3. CONNECT（起動中の Claude Desktop には書かないので、先に終わらせる）
        // 止められないもの（権限の違うプロセス）があっても検証は続け、残ったものを記録に出す。CONNECT が止まれば次のステップが NG になる
        const leftClaude = guest.ps([
            'foreach ($p in @(Get-Process claude -ErrorAction SilentlyContinue)) { try { Stop-Process -Id $p.Id -Force -ErrorAction Stop } catch { } }',
            'Start-Sleep -Seconds 3',
            '(@(Get-Process claude -ErrorAction SilentlyContinue) | ForEach-Object { "$($_.Id) $($_.Path)" }) -join "; "',
            'exit 0',
        ].join('\n')).trim()
        step('起動中の Claude を終わらせた（起動中の Claude Desktop には書かないため）', true, leftClaude ? `残ったもの: ${leftClaude}` : '')
        const connectCode = await runFromDesktop(agent, guest, {
            name: 'sample_connect', timeoutMs: 300000,
            cmdText: (doneFile) => batchRunnerCmd({ bat: `${GUEST_SAMPLE}\\${SAMPLE_DATA_BATS.connect}`, doneFile }),
        })
        step('CONNECT_AI_SAMPLE_DATA.bat', connectCode === 0, `終了コード ${connectCode}`)
        const afterConnect = compareRegistrations(detect(guest, exe, { home: GUEST_SAMPLE, name: SAMPLE_DATA_ENTRY_NAME }),
            Object.fromEntries(AI_CLIENT_IDS.map((id) => [id, 'managed'])), { kind: 'read' })
        step(`CONNECT で全アプリに ${SAMPLE_DATA_ENTRY_NAME} の項目が入った（gkill が書いたまま・読み取り）`, afterConnect.length === 0, afterConnect.join(' / '))

        // 4. AI アプリに書かれた項目のとおりに MCP を起動して、サンプルデータを読む
        const entryJson = guest.ps([
            `$file = Join-Path $env:USERPROFILE '.gemini\\config\\mcp_config.json'`,
            `if (Test-Path $file) { (Get-Content -Raw -Encoding UTF8 $file | ConvertFrom-Json).mcpServers.${SAMPLE_DATA_ENTRY_NAME} | ConvertTo-Json -Depth 10 -Compress }`,
        ].join('\n')).trim()
        let entry = null
        try {
            entry = JSON.parse(entryJson)
        } catch {
            entry = null
        }
        if (step('AI アプリの設定に書かれた項目を読めた（Antigravity の mcp_config.json）', Boolean(entry?.command), entry ? '' : entryJson.slice(0, 200))) {
            const stdout = guest.ps(mcpCallScript({
                exe: entry.command,
                args: entry.args ?? [],
                env: entry.env ?? {},
                lines: mcpCallLines('gkill_get_all_rep_names', {}),
            }))
            const called = mcpCallResult(stdout)
            const count = repNameCount(mcpCallText(stdout))
            step('その項目のとおりに MCP を起動して、サンプルデータの rep を読めた（gkill_get_all_rep_names）',
                called.ok && count !== null && count > 0, called.ok ? `rep ${count ?? '読めない'} 件` : called.reason)
        }

        // 5. DISCONNECT
        const disconnectCode = await runFromDesktop(agent, guest, {
            name: 'sample_disconnect', timeoutMs: 300000,
            cmdText: (doneFile) => batchRunnerCmd({ bat: `${GUEST_SAMPLE}\\${SAMPLE_DATA_BATS.disconnect}`, doneFile }),
        })
        step('DISCONNECT_AI_SAMPLE_DATA.bat', disconnectCode === 0, `終了コード ${disconnectCode}`)
        const afterDisconnect = compareRegistrations(detect(guest, exe, { home: GUEST_SAMPLE, name: SAMPLE_DATA_ENTRY_NAME }),
            Object.fromEntries(AI_CLIENT_IDS.map((id) => [id, 'none'])))
        step(`DISCONNECT で ${SAMPLE_DATA_ENTRY_NAME} の項目が全部消えた`, afterDisconnect.length === 0, afterDisconnect.join(' / '))
        return !failed
    } catch (e) {
        // VM の操作そのものが失敗したときも、どこで止まったかを記録に残す（呼ぶ側の記録を NG にする）
        // VBoxManage の失敗はメッセージの先頭がコマンド行なので、標準エラーと標準出力の方を出す
        const detail = [e?.stderr, e?.stdout, e?.message].map((v) => String(v ?? '').trim()).find((v) => v !== '') ?? String(e)
        step('サンプルデータの検証が途中で止まった', false, detail.replace(/\s+/g, ' ').slice(0, 500))
        return false
    } finally {
        try {
            stopSampleServer(guest)
        } catch {
            // 片付けの失敗は記録を変えない（VM はこの後で電源を切る）
        }
    }
}
