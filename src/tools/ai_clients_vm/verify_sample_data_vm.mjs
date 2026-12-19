#!/usr/bin/env node
// 編集前に読む: .claude/skills/gkill-build-test/SKILL.md「リリース前の AI 連携の検証（VM）」
//
// サンプルデータだけを VM で先に確かめる（node src/tools/ai_clients_vm/verify_sample_data_vm.mjs）。
// リリースゲートの記録は付かない —— リリースの前には npm run test_ai_clients_vm が同じ確認（sample_data_vm.mjs）を最後に実行する。
// 利用者の操作は要らない（AI アプリの画面で質問しない）ので、サンプルデータやバッチを直した直後に回す。
//
//   gkill_server.exe は npm run build_test_server が作る build/test_bin/gkill_server.exe を使う（先に作っておく）。
//   その exe の tree がいまのツリーと違えば警告を出す（止めない。資料やツールだけを直したときも回せるように）。
//   スナップショットは ai_apps（AI アプリが入っている）。記録は build/ai_clients_vm/<tree の先頭7桁>/sample_data/。
import fs from 'node:fs'
import path from 'node:path'
import { ROOT, workingTree } from '../attestation.mjs'
import { serverTreeHash } from '../run_test_suite.mjs'
import { createVBox, powerOffVm, runWhenUnlocked, waitFor } from '../intro_video/vbox.mjs'
import { waitForAgent } from '../intro_video/agent_client.mjs'
import { createHypervisorNotice } from '../intro_video/host_hypervisor.mjs'
import { AI_APPS_SNAPSHOT, psQuote, resultRecord } from './checks.mjs'
import { GUEST_WORK, cfg, createGuest, passwordFile } from './vm_guest.mjs'
import { verifySampleDataInVm } from './sample_data_vm.mjs'

const hostExe = path.join(ROOT, 'build', 'test_bin', 'gkill_server.exe')

async function main() {
    if (!fs.existsSync(hostExe)) throw new Error(`${hostExe} がありません。先に npm run build_test_server を実行する`)
    if (!fs.existsSync(passwordFile)) throw new Error(`VM の利用者のパスワードのファイルがありません: ${passwordFile}`)
    const tree = workingTree()
    const built = serverTreeHash(hostExe)
    if (built !== tree) {
        console.warn(`警告: build/test_bin の gkill_server は tree ${built ? built.slice(0, 7) : '不明'} のもので、いまのツリー（${tree.slice(0, 7)}）と違う。` +
            'Go やサンプルデータを直したなら npm run build_test_server で作り直してから回す')
    }
    const outDir = path.join(ROOT, 'build', 'ai_clients_vm', tree.slice(0, 7), 'sample_data')
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(outDir, { recursive: true })
    const steps = []
    const step = (name, ok, detail = '') => {
        steps.push({ name, ok, detail })
        console.log(`  ${ok ? 'OK' : 'NG'}  ${name}${detail ? '  ' + detail : ''}`)
        return ok
    }
    const hypervisor = createHypervisorNotice()
    hypervisor.before()
    const vbox = createVBox()
    try {
        console.log(`サンプルデータの検証: tree ${tree.slice(0, 7)}（exe ${built ? built.slice(0, 7) : '不明'}）。スナップショット ${AI_APPS_SNAPSHOT} から起動します`)
        await powerOffVm(vbox, cfg.name)
        await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'restore', AI_APPS_SNAPSHOT])
        await runWhenUnlocked(vbox, ['startvm', cfg.name, '--type=gui'])
        const { agent } = await waitForAgent({ port: cfg.agentHostPort, timeoutMs: 600000 })
        try {
            const guest = createGuest(vbox)
            await waitFor(() => guest.ps('if (Get-Process explorer -ErrorAction SilentlyContinue) { "ready" }').includes('ready'),
                { timeoutMs: 600000, intervalMs: 10000, what: 'デスクトップの表示' })
            guest.ps(`New-Item -ItemType Directory -Force -Path ${psQuote(GUEST_WORK)} | Out-Null`)
            guest.copyTo(hostExe, GUEST_WORK)
            await verifySampleDataInVm({ vbox, agent, guest, guestExe: `${GUEST_WORK}\\gkill_server.exe`, outDir, step })
        } finally {
            agent.close()
        }
    } finally {
        const record = resultRecord({ tree, version: JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')).version, steps, surfaces: [], finishedAt: new Date().toISOString() })
        fs.writeFileSync(path.join(outDir, 'result.json'), JSON.stringify(record, null, 2) + '\n')
        await powerOffVm(vbox, cfg.name).catch(() => {})
        hypervisor.after()
        console.log(`\n記録: ${path.relative(ROOT, outDir)}`)
        process.exitCode = record.ok && steps.length > 0 ? 0 : 1
        if (process.exitCode !== 0) console.error('サンプルデータの検証 NG')
    }
}

main().catch((e) => {
    console.error(e.message)
    process.exit(1)
})
