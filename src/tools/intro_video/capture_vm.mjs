// 撮影全体を進めるスクリプト（`npm run intro_video_capture -- --script <名前> --lang ja|en`）。
// 台本（scripts/<名前>.mjs）の1テイクを、VM の中で本物のマウスとキーボードで操作しながら、VM の中の ffmpeg で録画する。
//   0. 読み上げの結果（intro_video_tts が作る build/video/tts/<lang>/manifest.json）が今の説明文と合うかを確かめ、
//      場面ごとに「読み上げの長さ」と台本の holdMs の長いほうまで待つようにする
//   1. スナップショットを戻し（--snapshot none で戻さない）、起動して VM の時計を今（--date があればその日付）に合わせる
//   2. 入力エージェントの応答を待つ。入力エージェントが古ければ入れ替え、VM の中に ffmpeg を置き、テイクの前処理（映さない準備）を済ませる
//   3. 録画を始め、場面を順に実行して開始・終了の時刻を記録する（時刻はホストだけで測る）
//   4. 録画を止めて VM から受け取り、build/video/takes/<名前>/<lang>/ に take.mkv・timeline.json・cursor.json を置く
//      （録画にはカーソルを描かない。cursor.json のマウスの記録から合成のときに重ねる。理由は guestRecordArgs）
// VM とのファイルのやり取りはファイル受け渡しサーバー（file_desk.mjs）で行う（guestcontrol は Hyper-V の上で使えなかった）。
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { chromium } from '@playwright/test'
import { AGENT_VERSION, LOCAL_SAMPLE_DATA, VM_DEFAULTS, agentUpdateScript, biosTimeOffsetMs, encodePowerShell, guestAuthArgs, guestClockScript, guestRecordArgs, sampleDataReplaceScript, snapshotForLang } from './vm_commands.mjs'
import { createVBox, powerOffVm, runWhenUnlocked, waitFor } from './vbox.mjs'
import { connectAgent, createInput, waitForAgent } from './agent_client.mjs'
import { alignToRecording, createTimeline, fastForward, runScenes } from './timeline.mjs'
import { startFileDesk } from './file_desk.mjs'
import { checkManifest, sceneHoldMs } from './narration.mjs'
import { TTS_LANGS, readManifest, readNarrationFiles } from './tts.mjs'
import { createHypervisorNotice } from './host_hypervisor.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(here, '..', '..', '..')
const POWERSHELL = 'C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe'
const GUEST_SCRIPTS = ['agent.ps1', 'boot.ps1', 'setup_user.ps1']
const TAKE_FILE = 'take.mkv'
// VM から届いたままの録画（コマの時刻が VM の中の時計の値）。0 始まりに直して TAKE_FILE にしたら消す
const RAW_TAKE_FILE = 'take_raw.mkv'
const CURSOR_FILE = 'cursor.json'
// これより短く済んだ早送りの区間は残さない（仕様値。一瞬だけ「早送り」の表示が出てちらつくのを避ける）
export const FAST_MIN_MS = 1500
// 映さずに切る区間の倍率（仕様値）。早送りの仕組みで 1000 倍に短縮し、表示を出さない（1 秒の操作が 1 ms になる）
export const CUT_FACTOR = 1000

export function parseCaptureArgs(argv) {
    const options = { script: null, lang: 'ja', snapshot: undefined, date: null, keepRunning: false, gui: false, sampleData: null }
    for (let i = 0; i < argv.length; i++) {
        const [key, inlineValue] = argv[i].split(/=(.*)/s, 2)
        const value = () => inlineValue ?? argv[++i]
        switch (key) {
            case '--script': options.script = value(); break
            case '--lang': options.lang = value(); break
            case '--snapshot': options.snapshot = value(); break
            case '--date': options.date = value(); break
            case '--keep-running': options.keepRunning = true; break
            // VM のウィンドウを出す（デフォルトは出さない。ウィンドウを出すとウィンドウの大きさが VM の画面の大きさとして送られ、
            // 仕様値の大きさの指示が効かなくなる。ウィンドウは様子を見たいときだけ）
            case '--gui': options.gui = true; break
            // 撮る直前に VM の中のサンプルデータをこの zip（gkill_sample_data_<バージョン>.zip）で入れ替える。
            // スナップショットのサンプルデータは作ったときのバージョンのままなので、公開したバージョンを映すときに付ける
            case '--sample_data': options.sampleData = value(); break
            default: throw new Error(`不明な引数です: ${argv[i]}`)
        }
    }
    if (!options.script || !/^[a-z0-9_]+$/.test(options.script)) throw new Error('--script <名前>（scripts/ の下のファイル名。英小文字・数字・_）を指定してください')
    if (!TTS_LANGS.includes(options.lang)) throw new Error(`--lang は ${TTS_LANGS.join(' / ')} のどれかです: ${options.lang}`)
    if (options.sampleData !== null && !LOCAL_SAMPLE_DATA.test(path.basename(options.sampleData ?? ''))) {
        throw new Error(`--sample_data は gkill_sample_data_<バージョン>.zip を指定してください: ${options.sampleData}`)
    }
    return options
}

// 台本の場面に、読み上げの長さから決めた待ち時間（holdMs）を入れる
export function withNarrationHolds(scenes, manifestScenes) {
    return scenes.map((scene) => ({ ...scene, holdMs: sceneHoldMs(manifestScenes[scene.id]?.durationMs ?? 0, scene.holdMs) }))
}

// timeline.json の場面に、撮ったときの読み上げのキーを残す（合成で、撮った後に読み上げを作り直していないかを見る）
export function stampNarrationDigests(timelineScenes, manifestScenes) {
    return timelineScenes.map((scene) => ({ ...scene, narrationDigest: manifestScenes[scene.id].digest }))
}

// VM へ渡す ffmpeg（ホストにあるもの）。環境変数 INTRO_VIDEO_FFMPEG_DIR → PATH の ffmpeg の順に探す。
// DLL を分けたバージョンでも動くように、同じフォルダの DLL も一緒に渡す
function findFfmpegFiles() {
    let dir = process.env.INTRO_VIDEO_FFMPEG_DIR
    if (!dir) {
        let found = ''
        try {
            found = execFileSync('where.exe', ['ffmpeg'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).split(/\r?\n/)[0].trim()
        } catch {
            // 見つからなければ下で止める
        }
        if (!found) throw new Error('ffmpeg が見つかりません。PATH に通すか、環境変数 INTRO_VIDEO_FFMPEG_DIR にフォルダを指定してください')
        dir = path.dirname(found)
    }
    const names = fs.readdirSync(dir).filter((name) => /^ffmpeg\.exe$|\.dll$/i.test(name))
    if (!names.some((name) => /^ffmpeg\.exe$/i.test(name))) throw new Error(`ffmpeg.exe がありません: ${dir}`)
    return {
        files: names.map((name) => ({ name, file: path.join(dir, name), size: fs.statSync(path.join(dir, name)).size })),
        // ホストでも同じバージョンで録画を読み直す（コマの時刻を読む・0 始まりに直す）
        ffmpeg: path.join(dir, 'ffmpeg.exe'),
        ffprobe: fs.existsSync(path.join(dir, 'ffprobe.exe')) ? path.join(dir, 'ffprobe.exe') : 'ffprobe',
    }
}

// 入力エージェントが古ければ、ファイル受け渡しサーバーから入れ替えて応答を待ち直す（スナップショットの入力エージェントは作ったときのバージョンのまま）
async function ensureCurrentAgent(cfg, desk, agent, info) {
    if ((info.version ?? 1) >= AGENT_VERSION) return { agent, info }
    console.log(`入力エージェントが古い（バージョン ${info.version ?? 1}）ので、バージョン ${AGENT_VERSION} に入れ替えます`)
    const files = GUEST_SCRIPTS.map((name) => {
        desk.offer(name, path.join(here, 'vm', name))
        return { name, url: desk.guestUrl(cfg.natGateway, 'get', name) }
    })
    await agent.request('start_process', {
        file: 'powershell.exe',
        args: ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-EncodedCommand', encodePowerShell(agentUpdateScript(cfg, files))],
    })
    agent.close()
    return waitFor(async () => {
        const next = await connectAgent({ port: cfg.agentHostPort, timeoutMs: 5000 })
        try {
            const res = await next.request('ping', {}, { timeoutMs: 10000 })
            if ((res.version ?? 1) >= AGENT_VERSION) return { agent: next, info: res }
        } catch {
            // 入れ替えの途中（古い入力エージェントが止まる前後）は応答しないことがある
        }
        next.close()
        return null
    }, { timeoutMs: 120000, intervalMs: 2000, what: `入力エージェント（バージョン ${AGENT_VERSION}）の応答` })
}

// VM の時計を今の時刻（--date があればその日付）に合わせ、合ったかを読んで確かめる。
// 動いたまま取ったスナップショット（claude_max など）は、戻すと時計が取った日のままになる。何日もずれると、
// Claude Desktop が「端末の日付と時刻を確認してください」と出して画面を読み込まない
async function setGuestClock(vbox, cfg, agent, offsetMs) {
    const target = () => Date.now() + offsetMs
    const passwordFile = path.join(repoRoot, 'build', 'video', 'vm', 'guest_password.local.txt')
    const readMs = () => Number(vbox.run(['guestcontrol', cfg.name, 'run', ...guestAuthArgs(cfg, passwordFile),
        '--profile', `--exe=${POWERSHELL}`, '--wait-stdout', '--',
        'powershell.exe', '-NoProfile', '-EncodedCommand', encodePowerShell('[DateTimeOffset]::Now.ToUnixTimeMilliseconds()')], { quiet: true }).trim())
    await agent.request('start_process', {
        file: 'powershell.exe',
        args: ['-NoProfile', '-WindowStyle', 'Hidden', '-EncodedCommand', encodePowerShell(guestClockScript(target()))],
        windowStyle: 'Hidden',
    })
    await waitFor(() => {
        try {
            return Math.abs(readMs() - target()) < 60000
        } catch {
            return false // 起動した直後は guestcontrol がまだ応答しないことがある
        }
    }, { timeoutMs: 120000, intervalMs: 2000, what: 'VM の時計が合うこと' })
    console.log('VM の時計を合わせました')
}

// VM の中のサンプルデータを zip で入れ替える（--sample_data）。zip はファイル受け渡しサーバーから入力エージェントがダウンロードし、
// 展開は guestcontrol の PowerShell で行う（入力エージェントの start_process は終わりを待たない）
async function replaceSampleData(vbox, cfg, desk, agent, zipFile) {
    const name = path.basename(zipFile)
    desk.offer(name, zipFile)
    const res = await agent.request('fetch', {
        subdir: 'sample_zip',
        files: [{ name, size: fs.statSync(zipFile).size, url: desk.guestUrl(cfg.natGateway, 'get', name) }],
    }, { timeoutMs: 600000 })
    const passwordFile = path.join(repoRoot, 'build', 'video', 'vm', 'guest_password.local.txt')
    const out = vbox.run(['guestcontrol', cfg.name, 'run', ...guestAuthArgs(cfg, passwordFile),
        '--profile', `--exe=${POWERSHELL}`, '--wait-stdout', '--wait-stderr', '--',
        'powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', encodePowerShell(sampleDataReplaceScript(cfg, `${res.dir}\\${name}`))], { quiet: true })
    if (!out.includes('sample_data_ok')) throw new Error(`サンプルデータを入れ替えられませんでした:\n${out}`)
    const version = out.split(/\r?\n/).find((line) => /version|\d+\.\d+\.\d+/.test(line))?.trim() ?? '（バージョンの行なし）'
    console.log(`サンプルデータを ${name} で入れ替えました（${version}）`)
    return version
}

async function connectBrowser(cfg) {
    const browser = await waitFor(() => chromium.connectOverCDP(`http://127.0.0.1:${cfg.cdpHostPort}`),
        { timeoutMs: 60000, intervalMs: 1000, what: 'VM の Edge（リモートデバッグ）への接続' })
    const page = await waitFor(() => browser.contexts()[0]?.pages()[0], { timeoutMs: 30000, intervalMs: 500, what: 'Edge のタブ' })
    // Playwright はつないだときにダウンロードを横取りする（名前を GUID にして自分の一時フォルダーへ保存し、
    // Edge の画面には「ダウンロード エラー」と出る）。台本はふつうのダウンロードを映すので、Edge のデフォルトの動きへ戻す
    const session = await browser.newBrowserCDPSession()
    await session.send('Browser.setDownloadBehavior', { behavior: 'default' })
    await session.detach()
    return { browser, page }
}

// Edge の「日本語から翻訳しますか」の吹き出しを出さないポリシーを入れる（英語版の撮影で映り込む）。
// VM を作るときの boot.ps1 にもあるが、それより前に取ったスナップショット（*_en）には入っていないので、撮るたびに入れる。
// 入力エージェントは管理者で動くので HKLM に書ける。Edge は台本が後で起動するので、起動する前に入れれば有効になる
async function disableEdgeTranslate(agent) {
    await agent.request('start_process', {
        file: 'C:\\Windows\\System32\\reg.exe',
        args: ['add', 'HKLM\\SOFTWARE\\Policies\\Microsoft\\Edge', '/v', 'TranslateEnabled', '/t', 'REG_DWORD', '/d', '0', '/f'],
        windowStyle: 'Hidden',
    })
    await new Promise((resolve) => setTimeout(resolve, 1500))
}

// 撮る前に録画の ffmpeg を一度だけ空で起動する。コールドブートで起動したスナップショット（sample_ready）では、
// ダウンロードしたばかりの ffmpeg の DLL を Windows Defender が初めて調べる間、最初のコマが出るまで record_start の待ち（60 秒）を
// 超えることがあり、台本の前処理を済ませた後で毎回止まった。ここで長めに待って調べ終えさせておく（撮影には使わない）
async function warmUpRecorder(agent, cfg) {
    const output = `${cfg.guestDir}\\warmup.mkv`
    const progress = `${cfg.guestDir}\\warmup_progress.txt`
    const startedAt = Date.now()
    await agent.request('record_start', {
        exe: `${cfg.guestDir}\\ffmpeg\\ffmpeg.exe`,
        args: guestRecordArgs(cfg, { output, progress }),
        output,
        progress,
        timeoutSec: 300,
    }, { timeoutMs: 330000 })
    await agent.request('record_stop', { output, progress }, { timeoutMs: 120000 })
    const ms = Date.now() - startedAt
    if (ms > 10000) console.log(`録画の ffmpeg の初回起動を済ませました（最初のコマまで ${Math.round(ms / 1000)} 秒）`)
}

async function main() {
    const options = parseCaptureArgs(process.argv.slice(2))
    const cfg = VM_DEFAULTS
    const { take } = await import(pathToFileURL(path.join(here, 'scripts', `${options.script}.mjs`)).href)
    const snapshotName = options.snapshot === undefined ? snapshotForLang(take.snapshot, options.lang) : options.snapshot
    // 読み上げが古いまま撮ると、場面の長さが音声と合わず撮り直しになるので、VM を起動する前に止める
    const manifest = readManifest(options.lang)
    checkManifest(manifest, { sceneIds: take.scenes.map((scene) => scene.id), ...readNarrationFiles(options.lang), lang: options.lang })
    const scenes = withNarrationHolds(take.scenes, manifest.scenes)
    const outDir = path.join(repoRoot, 'build', 'video', 'takes', take.id, options.lang)
    const { files: ffmpegFiles, ffmpeg, ffprobe } = findFfmpegFiles()

    // VM を起動する前に、ホストのハイパーバイザーが止まっているかを確かめる（動いていれば止め方を出して止める）
    hypervisor.before()
    // 前に撮ったものを消すのは、ここまでの確認を通ってから（先に消すと、撮れないのに前の撮影だけが無くなる）
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(outDir, { recursive: true })
    const vbox = createVBox()
    const offset = biosTimeOffsetMs(options.date ?? take.date ?? null, Date.now())
    if (snapshotName !== 'none') {
        await powerOffVm(vbox, cfg.name)
        await runWhenUnlocked(vbox, ['snapshot', cfg.name, 'restore', snapshotName])
    }
    if (vbox.state(cfg.name) !== 'running') {
        if (offset !== null) await runWhenUnlocked(vbox, ['modifyvm', cfg.name, `--bios-system-time-offset=${offset}`])
        await runWhenUnlocked(vbox, ['startvm', cfg.name, `--type=${options.gui ? 'gui' : 'headless'}`])
    }

    const desk = await startFileDesk({ port: cfg.fileDeskPort })
    let agent = null
    let browser = null
    try {
        const first = await waitForAgent({ port: cfg.agentHostPort })
        const current = await ensureCurrentAgent(cfg, desk, first.agent, first.info)
        agent = current.agent
        if (current.info.screen.width !== cfg.width || current.info.screen.height !== cfg.height) {
            // 画面の大きさの指示を受けるのは VM の中の VBoxTray で、サインインから数分遅れて起動する。
            // それまでの指示は効かないので、大きさが変わるまで指示を送り直しながら待つ
            let lastHintAt = 0
            await waitFor(async () => {
                if (Date.now() - lastHintAt >= 15000) {
                    vbox.run(['controlvm', cfg.name, 'setvideomodehint', String(cfg.width), String(cfg.height), '32'], { quiet: lastHintAt !== 0 })
                    lastHintAt = Date.now()
                }
                const res = await agent.request('ping')
                return res.screen.width === cfg.width && res.screen.height === cfg.height
            }, { timeoutMs: 480000, intervalMs: 2000, what: `画面が ${cfg.width}x${cfg.height} になること` })
        }

        await setGuestClock(vbox, cfg, agent, offset ?? 0)

        // VM の中に ffmpeg を置く（同じ大きさのファイルがあれば入力エージェントがダウンロードしない）
        for (const f of ffmpegFiles) desk.offer(f.name, f.file)
        const fetched = await agent.request('fetch', {
            subdir: 'ffmpeg',
            files: ffmpegFiles.map((f) => ({ name: f.name, size: f.size, url: desk.guestUrl(cfg.natGateway, 'get', f.name) })),
        }, { timeoutMs: 600000 })
        if (fetched.fetched > 0) console.log(`VM に ffmpeg を置きました（${fetched.fetched} ファイル）`)
        await warmUpRecorder(agent, cfg)
        await disableEdgeTranslate(agent)
        const sampleDataVersion = options.sampleData === null ? null : await replaceSampleData(vbox, cfg, desk, agent, path.resolve(options.sampleData))

        // 台本へ渡す道具。page は入力（input）が要素の位置を画面の座標へ直すときに使うタブで、台本が開いているタブ・ウィンドウに合わせて差し替える
        const ctx = {
            agent,
            lang: options.lang,
            browser: null,
            page: null,
            input: createInput(agent, { getPage: () => ctx.page }),
            async connectBrowser() {
                ({ browser, page: ctx.page } = await connectBrowser(cfg))
                ctx.browser = browser
                return { browser, page: ctx.page }
            },
            // ホストのファイルを VM の利用者の「ダウンロード」へ置く（台本がエクスプローラーから開くファイル。撮影の前に置く）
            async provideDownload(hostFile) {
                const name = path.basename(hostFile)
                desk.offer(name, hostFile)
                const res = await agent.request('fetch', {
                    known: 'downloads',
                    files: [{ name, size: fs.statSync(hostFile).size, url: desk.guestUrl(cfg.natGateway, 'get', name) }],
                }, { timeoutMs: 600000 })
                return `${res.dir}\\${name}`
            },
        }
        if (take.prepare) await take.prepare(ctx)

        const guestTake = `${cfg.guestDir}\\${TAKE_FILE}`
        const guestProgress = `${cfg.guestDir}\\take_progress.txt`
        const rawFile = path.join(outDir, RAW_TAKE_FILE)
        desk.accept(RAW_TAKE_FILE, rawFile)
        const timeline = createTimeline()
        // 台本の待つだけの処理を早送りの区間で囲む（ctx.fastForward(倍率, () => 待つ処理)）。合成でその区間を倍率の速さにする。
        // すぐ済んだ待ちは区間に残さない（FAST_MIN_MS）
        ctx.fastForward = (factor, fn) => fastForward(timeline, factor, fn, { minMs: FAST_MIN_MS })
        // 見せたくない操作（地図の読み込みのエラーのウィンドウを閉じるなど）を ctx.cut(() => 操作) で囲むと、合成で切る
        ctx.cut = (fn) => fastForward(timeline, CUT_FACTOR, fn, { badge: false })
        const started = await agent.request('record_start', {
            exe: `${cfg.guestDir}\\ffmpeg\\ffmpeg.exe`,
            args: guestRecordArgs(cfg, { output: guestTake, progress: guestProgress }),
            output: guestTake,
            progress: guestProgress,
        })
        // 入力エージェントが録り始めに気づいてから時計を動かす（最初のコマとの差は後で alignToRecording がそろえる）
        timeline.start()
        let stopped
        try {
            await runScenes(scenes, ctx, timeline)
        } finally {
            stopped = await agent.request('record_stop', {
                output: guestTake,
                progress: guestProgress,
                upload: desk.guestUrl(cfg.natGateway, 'put', RAW_TAKE_FILE),
            }, { timeoutMs: 600000 })
            console.log(`録画: ${stopped.frames} コマ（取りこぼし ${stopped.dropped}）、${stopped.bytes} バイト、ffmpeg の終了コード ${stopped.exitCode}`)
        }
        // 届いた録画のコマの時刻は VM の中の時計の値（-copyts）。最初のコマの時刻を読み、0 始まりに直す。
        // start_time は秒の小数（6 桁）で、1970 年からの秒だと Number の桁に収まる
        const firstFrameUs = Math.round(Number(execFileSync(ffprobe, ['-v', 'error', '-show_entries', 'format=start_time',
            '-of', 'default=nw=1:nk=1', rawFile], { encoding: 'utf8' }).trim()) * 1e6)
        execFileSync(ffmpeg, ['-v', 'error', '-y', '-i', rawFile, '-c', 'copy', path.join(outDir, TAKE_FILE)])
        const aligned = alignToRecording({
            firstFrameUs,
            startedUs: started.startedUs,
            scenes: timeline.toJSON().scenes,
            fast: timeline.toJSON().fast,
            track: stopped.track ?? [],
        })
        console.log(`録り始めに気づくまでの遅れ: ${aligned.offsetMs} ms（タイムラインとマウスの記録をこの分そろえました）`)
        fs.writeFileSync(path.join(outDir, 'timeline.json'), JSON.stringify({ take: take.id, lang: options.lang, ...(sampleDataVersion === null ? {} : { sampleData: sampleDataVersion }), scenes: stampNarrationDigests(aligned.scenes, manifest.scenes), fast: aligned.fast }, null, 2))
        // 録画にはカーソルを描かないので、合成のときに重ねるためのマウスの記録を残す（t は録画の最初のコマからの ms）
        fs.writeFileSync(path.join(outDir, CURSOR_FILE), JSON.stringify({ take: take.id, track: aligned.track }, null, 2))
        // そろえられなかったときに調べられるよう、届いたままの録画はそろえ終わってから消す
        fs.rmSync(rawFile)
    } finally {
        agent?.close()
        if (browser) await browser.close().catch(() => {})
        await desk.close()
    }
    if (!fs.existsSync(path.join(outDir, TAKE_FILE))) throw new Error(`録画のファイルが届きませんでした: ${outDir}`)
    console.log(`撮影しました: ${outDir}（${TAKE_FILE}・timeline.json・${CURSOR_FILE}）`)
    if (!options.keepRunning) await powerOffVm(vbox, cfg.name)
}

// 撮影の最後に、撮影をすべて終えたらハイパーバイザーを戻す手順を出す（成功でも失敗でも）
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
