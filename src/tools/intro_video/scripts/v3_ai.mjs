// 3本目（AI 連携編）。claude_max の VM（sample_ready + Claude Desktop にサインイン済み。ウィンドウは最大化し、左の一覧は閉じてある）で、
//   1. サンプルデータを Claude Desktop につなぎ（同梱の CONNECT_AI_SAMPLE_DATA.bat）、旅行のことを聞いて、gkill の記録をもとに答えが返るまで
//   2. インストーラーで gkill を入れながら、「AI 連携」のページで Claude Desktop を選んでつなぎ、Claude Desktop のコネクタに並ぶまで
// を撮る。インストーラーは作業ツリーからビルドしたもの（build/installer/out/。npm run build_windows_installer で作る）を、
// 撮影の前に VM の利用者の「ダウンロード」へ置く。
//
// 要素の指定のしかた:
//   - エクスプローラー・スタートメニュー・インストーラーのボタンは UI Automation の名前とキー入力
//   - インストーラーのチェックの一覧（AI アプリ・「gkill を開く」）は UI Automation から見えないので、ページの見出しからの位置で押す
//   - Claude Desktop（Electron）の中身は UI Automation から見えない（見えるのはウィンドウの枠のボタンだけ）。ウィンドウの位置と大きさは
//     スナップショットのまま毎回同じなので、ウィンドウの左上からの位置で押し、許可のボタンと答えている最中かは画面の色で見分ける
//   - 左の一覧（会話の履歴）は閉じたまま撮る。開くと下の端にサインインしたアカウントの名前が出る。
//     最大化と一覧を閉じた状態は Claude Desktop が覚えていて、終了して起動し直しても戻らない
//   - 答えの中身は毎回変わるので、説明文は中身に触れない
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { VM_DEFAULTS, sampleDataGuestHome } from '../vm_commands.mjs'
import { passToolsPage } from '../setup_wizard.mjs'
import { waitFor } from '../vbox.mjs'

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..')
const INSTALLER_DIR = path.join(REPO_ROOT, 'build', 'installer', 'out')

// 待つだけの区間の早送りの倍率（仕様値）。答えを待つ間とインストールの進みは長いので大きめにする
const FAST = { wait: 4, answer: 8, install: 8 }

// 言語ごとの文言（Windows・エクスプローラー・Inno Setup の表示と、Claude に聞く文。聞く文はサンプルデータの旅行の年月に合わせる）
export const LABELS = {
    ja: {
        claudeWindow: '^Claude$',
        explorerWindow: 'gkill_sample_data - エクスプローラー$',
        downloadsWindow: '^ダウンロード - エクスプローラー$',
        connectItem: '^CONNECT_AI_SAMPLE_DATA',
        consoleWindow: 'cmd\\.exe$',
        startSearch: 'Claude',
        question: '2025年8月の旅行で、カラオケにはいつ行って、いくら使った？',
        setupItem: '^gkill_setup_[0-9.]+(-dev)?$',
        setupLanguageWindow: 'セットアップに使用する言語の選択',
        setupLanguageOk: 'OK',
        setupWindow: '^gkill [0-9.]+(-dev)? セットアップ$',
        setupNext: '次へ(N)',
        setupInstall: 'インストール(I)',
        setupAiPage: '^AI 連携（MCP）$',
        setupToolsPage: '^追加ツール$',
        setupFinishPage: '^gkill セットアップウィザードの完了',
        setupFinish: '完了(F)',
    },
    // 英語版の VM（Windows・Inno Setup の英語の表示。Claude Desktop はアカウントの表示言語を English にして撮る）
    en: {
        claudeWindow: '^Claude$',
        explorerWindow: 'gkill_sample_data - File Explorer$',
        downloadsWindow: '^Downloads - File Explorer$',
        connectItem: '^CONNECT_AI_SAMPLE_DATA',
        consoleWindow: 'cmd\\.exe$',
        startSearch: 'Claude',
        question: 'On my August 2025 trip, when did I go to karaoke and how much did I spend?',
        setupItem: '^gkill_setup_[0-9.]+(-dev)?$',
        setupLanguageWindow: 'Select Setup Language',
        setupLanguageOk: 'OK',
        setupWindow: '^Setup - gkill [0-9.]+(-dev)?$',
        setupNext: 'Next',
        setupInstall: 'Install',
        setupAiPage: '^AI connection \\(MCP\\)$',
        setupToolsPage: '^Extra tools$',
        setupFinishPage: '^Completing the gkill Setup Wizard',
        setupFinish: 'Finish',
    },
}

// Claude Desktop のウィンドウの左上からの位置（仕様値。VM の画面の大きさ 1920x1080 で、claude_max の最大化したウィンドウ・左の一覧を閉じた状態で測った位置）
const CLAUDE_POINTS = {
    ja: {
        menu: { x: 26, y: 21 },
        menuFile: { x: 70, y: 47 },
        // 「終了」は、会話を開いている間は「チャットを閉じる」の行が増える分だけ下にある
        menuQuit: { x: 164, y: 283 },
        menuQuitInChat: { x: 164, y: 311 },
        // 許可のウィンドウを探す縦の線と、ボタンの中ほど・左右の端（黒い横長のボタンを、文字と見分けるため3点で見る）
        allowScanX: 700,
        allowScanFrom: 150,
        allowScanTo: 1000,
        allowCenterX: 830,
        allowLeftX: 684,
        allowRightX: 976,
        // 下の入力欄の右端のボタン。答えている間は黒い四角（止める）になる（許可のウィンドウが出ている間も黒い）
        stopButton: { x: 1322, y: 970 },
        // 答えを見せるときにマウスを置く場所（答えの右の余白）
        rest: { x: 1600, y: 500 },
        // 起動した直後の画面の入力欄の「+」→「プラグイン」→「コネクタ」→ 一覧の1行目。
        // 「プラグイン」から右のサブメニューへは横にまっすぐ動かす（斜めに動かすと、ほかの行に触れてサブメニューが閉じる）
        plus: { x: 654, y: 570 },
        plugins: { x: 720, y: 701 },
        pluginsToSub: [{ x: 860, y: 701 }, { x: 1000, y: 701 }],
        connectors: { x: 1000, y: 538 },
        firstConnector: { x: 1175, y: 544 },
    },
    // 英語版（claude_max_en で測った位置）。最初の画面のあいさつが1行で、入力欄から下が日本語版より 47 上にある。
    // メニュー・会話の中の位置は日本語版と同じ
    en: {
        menu: { x: 26, y: 21 },
        menuFile: { x: 70, y: 47 },
        menuQuit: { x: 164, y: 283 },
        menuQuitInChat: { x: 164, y: 311 },
        allowScanX: 700,
        allowScanFrom: 150,
        allowScanTo: 1000,
        allowCenterX: 830,
        allowLeftX: 684,
        allowRightX: 976,
        stopButton: { x: 1322, y: 970 },
        rest: { x: 1600, y: 500 },
        plus: { x: 654, y: 523 },
        plugins: { x: 720, y: 655 },
        pluginsToSub: [{ x: 860, y: 655 }, { x: 1000, y: 655 }],
        connectors: { x: 1000, y: 491 },
        firstConnector: { x: 1175, y: 497 },
    },
}

// インストーラーのページの見出し（UI Automation の要素）の左上からの位置（仕様値。同じ画面の大きさで測った位置）
const SETUP_POINTS = {
    ja: {
        // 「AI 連携」のページ: 一覧の1行目のチェック（入っている AI アプリが Claude Desktop だけなので1行目）と「読み取りだけ」
        aiFirstClient: { x: 26, y: 130 },
        aiReadOnly: { x: 47, y: 174 },
        // 完了のページ: 「gkill を開く」のチェック（3本目では開かない）
        finishOpenGkill: { x: 10, y: 137 },
    },
    // 英語版（英語の Windows で測った位置。日本語版と同じ）
    en: {
        aiFirstClient: { x: 26, y: 130 },
        aiReadOnly: { x: 47, y: 174 },
        finishOpenGkill: { x: 10, y: 137 },
    },
}

function forLang(table, ctx, what) {
    const found = table[ctx.lang]
    if (!found) throw new Error(`3本目の台本は ${ctx.lang} の${what}をまだ持っていません（英語版の VM で確かめてから足す）`)
    return found
}
const labels = (ctx) => forLang(LABELS, ctx, '文言')
const points = (ctx) => forLang(CLAUDE_POINTS, ctx, 'Claude Desktop の座標')
const setupPoints = (ctx) => forLang(SETUP_POINTS, ctx, 'インストーラーの座標')

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

function isDark(c) {
    return c.r < 70 && c.g < 70 && c.b < 70
}

function at(origin, point) {
    return { x: origin.x + point.x, y: origin.y + point.y }
}

// 撮るバージョンのインストーラー（いちばん新しいもの）。公開の前の下見では、開発版（-dev）のものも使う
function installerFile() {
    const found = fs.existsSync(INSTALLER_DIR)
        ? fs.readdirSync(INSTALLER_DIR).filter((name) => /^gkill_setup_[0-9.]+(-dev)?\.exe$/.test(name))
            .map((name) => path.join(INSTALLER_DIR, name))
            .sort((a, b) => fs.statSync(b).mtimeMs - fs.statSync(a).mtimeMs)
        : []
    if (found.length === 0) throw new Error(`インストーラーがありません: ${INSTALLER_DIR}（npm run build_windows_installer で作る）`)
    return found[0]
}

// UI Automation の要素が現れるまで待つ（見つからない間は uia_find が投げる）
async function waitForUia(ctx, target, { timeoutMs = 30000, what } = {}) {
    return waitFor(async () => {
        try {
            return await ctx.agent.request('uia_find', target)
        } catch {
            return null
        }
    }, { timeoutMs, intervalMs: 500, what: what ?? JSON.stringify(target) })
}

async function waitForGone(ctx, target, { timeoutMs = 30000, what } = {}) {
    return waitFor(async () => {
        try {
            await ctx.agent.request('uia_find', target)
            return false
        } catch {
            return true
        }
    }, { timeoutMs, intervalMs: 500, what })
}

const claudePane = (ctx) => ({ windowMatch: labels(ctx).claudeWindow, name: 'Claude', controlType: 'Pane' })

// Claude Desktop のウィンドウの左上（画面の座標）
async function claudeOrigin(ctx) {
    const box = await waitForUia(ctx, claudePane(ctx), { timeoutMs: 120000, what: 'Claude Desktop のウィンドウ' })
    return { x: box.left, y: box.top }
}

// 許可のウィンドウの「今回のみ許可」（黒い横長のボタン）を探す。無ければ null。縦の線の色は1回の問い合わせでまとめて読む
async function findAllowButton(ctx, origin) {
    const p = points(ctx)
    const ys = []
    for (let y = origin.y + p.allowScanFrom; y < origin.y + p.allowScanTo; y += 2) ys.push(y)
    const { colors } = await ctx.agent.request('pixels', { points: ys.map((y) => [origin.x + p.allowScanX, y]) })
    let run = 0
    for (const [i, y] of ys.entries()) {
        if (!isDark(colors[i])) {
            run = 0
            continue
        }
        run++
        if (run < 10) continue
        const top = y - 8
        const sides = await ctx.agent.request('pixels', { points: [[origin.x + p.allowLeftX, top], [origin.x + p.allowRightX, top]] })
        if (sides.colors.every(isDark)) return { x: origin.x + p.allowCenterX, y: top }
    }
    return null
}

async function answering(ctx, origin) {
    return isDark(await ctx.agent.request('pixel', at(origin, points(ctx).stopButton)))
}

// 次に起きること（許可を求められる・答え終わる）を待つ。答え終わりは、止めるボタンが3回続けて消えていたら
async function waitForNextStep(ctx, origin) {
    let idle = 0
    return waitFor(async () => {
        const button = await findAllowButton(ctx, origin)
        if (button) return { allow: button }
        if (await answering(ctx, origin)) {
            idle = 0
            return null
        }
        idle++
        return idle >= 3 ? { done: true } : null
    }, { timeoutMs: 300000, intervalMs: 500, what: 'Claude の答え' })
}

// ≡ →「ファイル」→「終了」。ウィンドウが消えるまでの待ちは早送り
async function quitClaude(ctx, { inChat = false } = {}) {
    const p = points(ctx)
    const origin = await claudeOrigin(ctx)
    await ctx.input.click(at(origin, p.menu))
    await sleep(800)
    await ctx.input.hover(at(origin, p.menuFile))
    await sleep(1000)
    await ctx.input.click(at(origin, inChat ? p.menuQuitInChat : p.menuQuit))
    await ctx.fastForward(FAST.wait, () => waitForGone(ctx, claudePane(ctx), { what: 'Claude Desktop の終了' }))
}

// スタートメニューから Claude Desktop を起動する（起動を待つのは呼び出し側）
async function launchClaude(ctx) {
    await ctx.agent.request('key', { keys: ['win'] })
    await sleep(1500)
    await ctx.input.type(labels(ctx).startSearch, { intervalMs: 120 })
    await sleep(2000)
    await ctx.agent.request('key', { keys: ['enter'] })
}

// ウィンドウが出てから中身（入力欄）を描き終えるまで少しかかる
async function waitClaudeReady(ctx) {
    await claudeOrigin(ctx)
    await sleep(15000)
}

// 前面のウィンドウが合うときだけ Alt+F4 で閉じる（前面がデスクトップだと、Windows の終了のウィンドウが出てしまう）。
// 前面に来ていなければ、ウィンドウの中の要素（focus。ファイルの行なら選ぶだけで開かない）を押して前面にする
async function closeForeground(ctx, pattern, focus) {
    const re = new RegExp(pattern)
    const isFront = async () => re.test((await ctx.agent.request('foreground')).title ?? '')
    try {
        await waitFor(isFront, { timeoutMs: 3000, intervalMs: 300, what: `前面のウィンドウ ${pattern}` })
    } catch {
        await ctx.input.click({ uia: focus })
        await waitFor(isFront, { timeoutMs: 5000, intervalMs: 300, what: `前面のウィンドウ ${pattern}` })
    }
    await ctx.agent.request('key', { keys: ['alt', 'f4'] })
}

export const take = {
    id: 'v3_ai',
    snapshot: 'claude_max',
    async prepare(ctx) {
        labels(ctx)
        setupPoints(ctx)
        // インストーラーを「ダウンロード」へ置く（後半で開く）
        await ctx.provideDownload(installerFile())
        // サンプルデータの gkill を起動しておく（AI はこれに問い合わせる）。コンソールウィンドウは映さないので最小化で起動する
        const home = sampleDataGuestHome(VM_DEFAULTS)
        await ctx.agent.request('start_process', {
            file: `${home}\\gkill_server.exe`,
            args: ['--gkill_home_dir', '.', '--address', '127.0.0.1:8888'],
            cwd: home,
            windowStyle: 'Minimized',
        })
        await ctx.agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: ['shell:AppsFolder\\Claude_pzs8sxrjxfjjc!Claude'], cwd: 'C:\\' })
        await waitClaudeReady(ctx)
        await ctx.agent.request('path', { points: [[1500, 600]], stepMs: 10 })
    },
    scenes: [
        {
            // Claude Desktop を出したまま、何をするかを言う
            id: 'v3_hook',
            async act() {
                await sleep(1500)
            },
        },
        {
            // つなぎ方は2通り（サンプルデータのバッチと、インストーラーの「AI 連携」）。先にサンプルデータから
            id: 'v3_kinds',
            async act() {
                await sleep(1000)
            },
        },
        {
            // Claude Desktop を終了する（≡ → ファイル → 終了）
            id: 'v3_quit',
            async act(ctx) {
                await sleep(1500)
                await quitClaude(ctx)
                await sleep(800)
            },
        },
        {
            // サンプルデータのフォルダーで CONNECT_AI_SAMPLE_DATA.bat を開く。コンソールウィンドウに登録の結果が出る
            id: 'v3_connect',
            async act(ctx) {
                const l = labels(ctx)
                await ctx.agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: [sampleDataGuestHome(VM_DEFAULTS)], cwd: 'C:\\' })
                const connect = { windowMatch: l.explorerWindow, nameMatch: l.connectItem }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, connect, { what: 'CONNECT_AI_SAMPLE_DATA.bat' }))
                await sleep(1200)
                await ctx.input.click({ uia: connect }, { count: 2 })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { windowMatch: l.consoleWindow }, { what: 'バッチのコンソールウィンドウ' }))
                await sleep(3000)
            },
            // 説明を読み終えたらコンソールウィンドウを閉じ（何かキーを押す）、エクスプローラーも閉じる
            async settle(ctx) {
                await ctx.agent.request('key', { keys: ['space'] })
                await sleep(1200)
                const l = labels(ctx)
                await closeForeground(ctx, l.explorerWindow, { windowMatch: l.explorerWindow, nameMatch: l.connectItem })
                await sleep(1000)
            },
        },
        {
            // スタートメニューから Claude Desktop を起動し直す
            id: 'v3_launch',
            async act(ctx) {
                await sleep(800)
                await launchClaude(ctx)
            },
            async settle(ctx) {
                await ctx.fastForward(FAST.wait, () => waitClaudeReady(ctx))
            },
        },
        {
            // 旅行のことを聞く。gkill のツールを使う前に許可を求められるので、そのつど「今回のみ許可」を押す。答え終わるまで待つ
            id: 'v3_ask',
            async act(ctx) {
                const l = labels(ctx)
                const origin = await claudeOrigin(ctx)
                // 起動した直後は入力欄にカーソルがあるので、そのまま打つ
                await sleep(1000)
                await ctx.input.type(l.question, { intervalMs: 90 })
                await sleep(1200)
                await ctx.agent.request('key', { keys: ['enter'] })
                for (let i = 0; i < 10; i++) {
                    const next = await ctx.fastForward(FAST.answer, () => waitForNextStep(ctx, origin))
                    if (next.done) break
                    // 1回目は許可のウィンドウを見せてから押す
                    await ctx.input.hover(next.allow)
                    await sleep(i === 0 ? 2500 : 800)
                    await ctx.input.click(next.allow)
                    await sleep(800)
                }
                await ctx.input.hover(at(origin, points(ctx).rest))
            },
        },
        {
            // 返ってきた答えを見せる（中身は毎回変わるので、説明文は中身に触れない）
            id: 'v3_answer',
            async act() {
                await sleep(4000)
            },
        },
        {
            // ここからインストールした gkill のつなぎ方。Claude Desktop を終了し、「ダウンロード」のインストーラーを開く。
            // 言語の選択が出るまでの待ちは、説明を読み終えてから（settle）
            id: 'v3_setup_open',
            async act(ctx) {
                const l = labels(ctx)
                await sleep(800)
                await quitClaude(ctx, { inChat: true })
                await ctx.agent.request('start_process', { file: 'C:\\Windows\\explorer.exe', args: ['shell:Downloads'], cwd: 'C:\\' })
                const setupItem = { windowMatch: l.downloadsWindow, nameMatch: l.setupItem, controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, setupItem, { what: 'インストーラーのファイル' }))
                await sleep(1000)
                await ctx.input.click({ uia: setupItem }, { count: 2 })
            },
            async settle(ctx) {
                const l = labels(ctx)
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { window: l.setupLanguageWindow, name: l.setupLanguageOk }, { timeoutMs: 60000, what: 'インストーラーの言語の選択' }))
            },
        },
        {
            // インストール先・種類（クイックインストール）はそのまま進み、「AI 連携」のページで Claude Desktop を選ぶ
            id: 'v3_setup_ai',
            async act(ctx) {
                const l = labels(ctx)
                const sp = setupPoints(ctx)
                const next = { windowMatch: l.setupWindow, name: l.setupNext }
                await ctx.input.click({ uia: { window: l.setupLanguageWindow, name: l.setupLanguageOk } })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, next))
                await sleep(800)
                await ctx.input.click({ uia: next }) // インストール先
                await sleep(1200)
                await ctx.input.click({ uia: next }) // 種類（クイックインストール）
                // 入っている AI アプリを調べるのに数秒かかる
                const title = await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { windowMatch: l.setupWindow, nameMatch: l.setupAiPage }, { timeoutMs: 120000, what: '「AI 連携」のページ' }))
                const origin = { x: title.left, y: title.top }
                await sleep(2000)
                await ctx.input.click(at(origin, sp.aiFirstClient))
                await sleep(1500)
                await ctx.input.hover(at(origin, sp.aiReadOnly))
                await sleep(1500)
            },
        },
        {
            // 「追加ツール」のページは選ばずに通り、インストールする。終わったら「gkill を開く」のチェックを外して「完了」を押し、エクスプローラーも閉じる
            id: 'v3_setup_install',
            async act(ctx) {
                const l = labels(ctx)
                const sp = setupPoints(ctx)
                await ctx.input.click({ uia: { windowMatch: l.setupWindow, name: l.setupNext } })
                const install = await passToolsPage(ctx, l, { factor: FAST.wait })
                await sleep(800)
                await ctx.input.click({ uia: install })
                const finish = await ctx.fastForward(FAST.install, () => waitForUia(ctx, { windowMatch: l.setupWindow, nameMatch: l.setupFinishPage }, { timeoutMs: 180000, what: 'インストールの完了' }))
                await sleep(1500)
                await ctx.input.click(at({ x: finish.left, y: finish.top }, sp.finishOpenGkill))
                await sleep(800)
                await ctx.input.click({ uia: { windowMatch: l.setupWindow, name: l.setupFinish } })
                await ctx.fastForward(FAST.wait, () => waitForGone(ctx, { windowMatch: l.setupWindow }, { what: 'インストーラーの終了' }))
            },
            // 説明を読み終えたらエクスプローラーを閉じ、Claude Desktop を起動し直す（次の説明は起動し終えてから）
            async settle(ctx) {
                const l = labels(ctx)
                await sleep(800)
                await closeForeground(ctx, l.downloadsWindow, { windowMatch: l.downloadsWindow, nameMatch: l.setupItem, controlType: 'ListItem' })
                await sleep(800)
                await launchClaude(ctx)
                await ctx.fastForward(FAST.wait, () => waitClaudeReady(ctx))
            },
        },
        {
            // 起動し直した Claude Desktop の入力欄の「+」→「プラグイン」→「コネクタ」に gkill が並ぶのを見せる
            id: 'v3_setup_check',
            async act(ctx) {
                const p = points(ctx)
                const origin = await claudeOrigin(ctx)
                await ctx.input.click(at(origin, p.plus))
                await sleep(1000)
                await ctx.input.hover(at(origin, p.plugins))
                await sleep(1200)
                for (const point of p.pluginsToSub) await ctx.input.hover(at(origin, point))
                await ctx.input.hover(at(origin, p.connectors))
                await sleep(1200)
                await ctx.input.hover(at(origin, p.firstConnector))
                await sleep(2000)
            },
        },
        {
            // 外し方と、ほかの AI アプリの設定の案内
            id: 'v3_outro',
            async act() {
                await sleep(1000)
            },
        },
    ],
}
