// 1本目（セットアップ編）の本編。clean の VM で、GitHub のリリースからインストーラーをダウンロードして入れ、
// 初めて開き、アプリ（PWA）として入れ、サンプルデータを開くまでを、本物のマウスとキーボードで操作する。
// 冒頭部分（sample_ready で撮る集計の画面）は別のテイクにする。
//
// 要素の指定のしかた:
//   - Web のページ（GitHub・gkill）は Playwright の要素（CDP）
//   - Edge の枠・エクスプローラー・インストーラーは UI Automation の名前（言語ごとの文言は LABELS）
//   - SmartScreen・添付ファイルの警告は UI Automation から見えない（権限の高いウィンドウ）ので、
//     画面の座標で押す（VM の画面の大きさは仕様値で固定。ウィンドウは画面の中央に出る）
import { RECORD_COUNT } from '../sample_data.mjs'
import { passToolsPage } from '../setup_wizard.mjs'
import { waitFor } from '../vbox.mjs'

// どのバージョンを入れるかは、リリースのページの最新版（latest）に任せる。名前はバージョンを含むので正規表現で指定する（リンクの文字は前後に空白を含むので ^ $ を付けない）
const RELEASE_URL = 'https://github.com/mt3hr/gkill/releases/latest'
const SETUP_ASSET = /gkill_setup_[0-9.]+\.exe/
const SAMPLE_ASSET = /gkill_sample_data_[0-9.]+\.zip/
// 待つだけの区間の早送りの倍率（仕様値）。インストールの進みは長いので大きめにする。
// 画面が出るのを待つところはすべて早送りで囲む（すぐ済んだ待ちは capture_vm が区間に残さない）
const FAST = { install: 8, wait: 4 }

// 言語ごとの UI の文言（Windows・Edge・Inno Setup の表示）。en は英語版の VM を用意してから確かめて埋める
const LABELS = {
    ja: {
        explorerTaskbar: '^エクスプローラー',
        explorerWindow: ' - エクスプローラー$',
        downloadsTile: 'ダウンロード',
        setupLanguageWindow: 'セットアップに使用する言語の選択',
        setupLanguageOk: 'OK',
        setupWindow: '^gkill [0-9.]+ セットアップ$',
        setupNext: '次へ(N)',
        setupInstall: 'インストール(I)',
        setupToolsPage: '^追加ツール$',
        setupFinishPage: 'セットアップウィザードの完了',
        setupFinish: '完了(F)',
        edgeDownloadsOpenFile: 'ファイルを開く',
        pwaInstallIcon: 'gkill のインストール$',
        pwaInstallConfirm: '^インストール$',
        pwaAllow: '^許可$',
        extractAll: 'すべて展開...',
        extractWindow: '圧縮 (ZIP 形式) フォルダーの展開',
        extractButton: '展開(E)',
        // UI Automation から見えないウィンドウは、前面のウィンドウの名前で出たのを確かめる
        attachmentWarningTitle: 'セキュリティの警告$',
        // 記録ビューの下のバー。記録を読み終えると件数が出る（読み込み中は「取得中」）
        recordCount: RECORD_COUNT.ja,
    },
    // インストーラーの文言は Inno Setup の Default.isl と gkill.iss の値（& と「 >」を除いたもの。UI Automation の名前）、gkill の文言は src/locales/en.json の値
    en: {
        explorerTaskbar: '^File Explorer',
        explorerWindow: ' - File Explorer$',
        downloadsTile: 'Downloads',
        setupLanguageWindow: 'Select Setup Language',
        setupLanguageOk: 'OK',
        setupWindow: '^Setup - gkill [0-9.]+$',
        setupNext: 'Next',
        setupInstall: 'Install',
        setupToolsPage: '^Extra tools$',
        setupFinishPage: 'Completing the gkill Setup Wizard',
        setupFinish: 'Finish',
        edgeDownloadsOpenFile: 'Open file',
        pwaInstallIcon: 'Install gkill( app)?$',
        pwaInstallConfirm: '^Install$',
        pwaAllow: '^Allow$',
        extractAll: 'Extract All...',
        extractWindow: 'Extract Compressed (Zipped) Folders',
        extractButton: 'Extract',
        attachmentWarningTitle: 'Security Warning$',
        recordCount: RECORD_COUNT.en,
    },
}

// 画面の座標で押すウィンドウ（VM の画面の大きさ（仕様値 1920x1080、vm_commands.mjs の VM_DEFAULTS）で測った位置。
// ウィンドウは画面の中央に出るので、言語が同じなら位置は変わらない）
const FIXED_POINTS = {
    ja: {
        // SmartScreen のウィンドウの青い背景の1点と、その色（仕様値。ウィンドウが出たかを色で確かめる）
        smartScreenProbe: { x: 960, y: 600, rgb: [0, 103, 192] },
        smartScreenMoreInfo: { x: 745, y: 456 },
        smartScreenRun: { x: 1046, y: 706 },
        attachmentRun: { x: 1025, y: 546 },
    },
    en: {
        smartScreenProbe: { x: 960, y: 600, rgb: [0, 103, 192] },
        smartScreenMoreInfo: { x: 746, y: 380 },
        smartScreenRun: { x: 1029, y: 706 },
        attachmentRun: { x: 1025, y: 546 },
    },
}

function labels(ctx) {
    const found = LABELS[ctx.lang]
    if (!found) throw new Error(`1本目の台本は ${ctx.lang} の文言をまだ持っていません（英語版の VM で確かめてから LABELS に足す）`)
    return found
}

function points(ctx) {
    const found = FIXED_POINTS[ctx.lang]
    if (!found) throw new Error(`1本目の台本は ${ctx.lang} の座標をまだ持っていません`)
    return found
}

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

// UI Automation から見えないウィンドウが出るまで、ウィンドウの中の1点の色で待つ
async function waitForColor(ctx, probe, { timeoutMs = 30000, what } = {}) {
    return waitFor(async () => {
        const c = await ctx.agent.request('pixel', { x: probe.x, y: probe.y })
        return [c.r, c.g, c.b].every((v, i) => Math.abs(v - probe.rgb[i]) <= 8)
    }, { timeoutMs, intervalMs: 300, what: what ?? `(${probe.x}, ${probe.y}) の色が ${probe.rgb.join(',')} になる` })
}

// 前面のウィンドウの名前が合うまで待つ（UI Automation から見えないウィンドウでも名前は取れる）
async function waitForForeground(ctx, pattern, { timeoutMs = 120000, what } = {}) {
    const re = new RegExp(pattern)
    return waitFor(async () => re.test((await ctx.agent.request('foreground')).title ?? ''),
        { timeoutMs, intervalMs: 300, what: what ?? `前面のウィンドウ ${pattern}` })
}

// UI Automation の要素が現れるまで待つ（見つからない間は uia_find が投げる）
async function waitForUia(ctx, target, { timeoutMs = 120000, what } = {}) {
    return waitFor(async () => {
        try {
            return await ctx.agent.request('uia_find', target)
        } catch {
            return null
        }
    }, { timeoutMs, intervalMs: 500, what: what ?? JSON.stringify(target) })
}

// URL が合うタブ（PWA のウィンドウも含む）が現れるまで待ち、入力の基準になるタブにする
async function usePage(ctx, pattern, { timeoutMs = 60000 } = {}) {
    const page = await waitFor(() => ctx.browser.contexts().flatMap((c) => c.pages()).find((p) => pattern.test(p.url())),
        { timeoutMs, intervalMs: 500, what: `${pattern} を開いたタブ` })
    ctx.page = page
    return page
}

// ページの上にマウスを置き、要素が画面に入るまでホイールでスクロールする
async function wheelUntilVisible(ctx, locator, { maxTicks = 40 } = {}) {
    const viewport = await ctx.agent.request('edge_viewport')
    await ctx.input.hover({ x: Math.round((viewport.left + viewport.right) / 2), y: Math.round((viewport.top + viewport.bottom) * 0.6) })
    for (let i = 0; i < maxTicks; i++) {
        if (await locator.count() > 0) {
            const box = await locator.boundingBox()
            const height = await ctx.page.evaluate(() => window.innerHeight)
            if (box && box.y > 0 && box.y + box.height < height * 0.8) {
                // ホイールのなめらかなスクロールは惰性で動き続けるので、位置が止まるまで待ってから返す
                // （VM が重いと、止まる前に押して隣の行を押すことがある）
                if (await waitUntilStill(locator)) return
                continue
            }
        }
        await ctx.input.wheel(-120 * 3)
        await sleep(250)
    }
    throw new Error('要素が画面に入りませんでした')
}

// 要素の位置が 2 回続けて同じになるまで待つ。止まってから画面の中にあれば true
async function waitUntilStill(locator, { timeoutMs = 5000 } = {}) {
    let last = await locator.boundingBox()
    const deadline = Date.now() + timeoutMs
    while (Date.now() < deadline) {
        await sleep(300)
        const now = await locator.boundingBox()
        if (last && now && last.x === now.x && last.y === now.y) {
            const height = await locator.page().evaluate(() => window.innerHeight)
            return now.y > 0 && now.y + now.height < height * 0.8
        }
        last = now
    }
    return false
}

// マウスを要素に合わせ、ブラウザから見て本当にその要素の上にある（:hover）ことを確かめてから押す。
// 押す位置は前面の Edge のウィンドウの描画領域から求めるが、PWA のウィンドウと行き来した後はその基準がずれて、隣の行を押すことがある。
// ずれていれば、カーソルの下にある要素と狙う要素の縦の差だけ動かし直す
async function clickHovered(ctx, page, locator, { attempts = 4 } = {}) {
    await ctx.input.hover(locator)
    for (let i = 0; i < attempts; i++) {
        await sleep(300)
        if (await locator.evaluate((el) => el.matches(':hover'))) {
            await ctx.agent.request('click', { button: 'left', count: 1 })
            return
        }
        const hoveredY = await page.evaluate(() => {
            const list = document.querySelectorAll(':hover')
            const el = list[list.length - 1]
            if (!el) return null
            const r = el.getBoundingClientRect()
            return r.top + r.height / 2
        })
        const box = await locator.boundingBox()
        if (hoveredY === null || !box) break
        const dpr = await page.evaluate(() => window.devicePixelRatio)
        const pos = await ctx.input.position()
        await ctx.input.moveTo({ x: pos.x, y: Math.round(pos.y + (box.y + box.height / 2 - hoveredY) * dpr) })
    }
    throw new Error('マウスを要素に合わせられませんでした')
}

// Edge のダウンロードの吹き出しに、ファイルを開くリンクが出る（ダウンロードし終わる）まで待つ
async function waitForDownload(ctx, { timeoutMs = 180000 } = {}) {
    const l = labels(ctx)
    await waitForUia(ctx, { windowMatch: 'Edge$', name: l.edgeDownloadsOpenFile, controlType: 'Hyperlink' }, { timeoutMs, what: 'ダウンロードの完了' })
}

export const take = {
    id: 'v1_setup',
    snapshot: 'clean',
    async prepare(ctx) {
        labels(ctx)
        points(ctx)
        await ctx.agent.request('start_edge', { url: RELEASE_URL })
        await ctx.connectBrowser()
        const page = await usePage(ctx, /github\.com\/mt3hr\/gkill\/releases\/tag\//)
        await page.waitForLoadState('load')
    },
    scenes: [
        {
            // GitHub のリリースのページで、数多く並ぶ Assets からインストーラーを選んでダウンロードする
            id: 'v1_download',
            async act(ctx) {
                const link = ctx.page.locator('a', { hasText: SETUP_ASSET })
                await wheelUntilVisible(ctx, link.first())
                await ctx.input.click(link.first())
                await ctx.fastForward(FAST.wait, () => waitForDownload(ctx))
            },
        },
        {
            // エクスプローラーのダウンロードから開く（Edge のダウンロードの「ファイルを開く」は、この VM では何も起きなかったので使わない）。
            // 署名が無いので SmartScreen が出る。出るまでの待ちは、開く説明を読み終えてから（settle）
            id: 'v1_open_installer',
            async act(ctx) {
                const l = labels(ctx)
                await ctx.input.click({ uia: { nameMatch: l.explorerTaskbar, controlType: 'Button' } })
                const downloads = { windowMatch: l.explorerWindow, name: l.downloadsTile, controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, downloads))
                await ctx.input.click({ uia: downloads }, { count: 2 })
                const setupItem = { windowMatch: l.explorerWindow, nameMatch: '^gkill_setup_[0-9.]+$', controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, setupItem))
                await ctx.input.click({ uia: setupItem }, { count: 2 })
            },
            async settle(ctx) {
                // SmartScreen のウィンドウは UI Automation から見えないので、ウィンドウの色で出たのを確かめる（出るまでの時間は毎回違う）
                await ctx.fastForward(FAST.wait, () => waitForColor(ctx, points(ctx).smartScreenProbe, { timeoutMs: 60000, what: 'SmartScreen のウィンドウ' }))
            },
        },
        {
            // SmartScreen →「詳細情報」→「実行」。説明の1文目（確認が出る）の間はウィンドウを見せてから押す。
            // インストーラーが出るまでの待ちは、説明を読み終えてから（settle）
            id: 'v1_smartscreen',
            async act(ctx) {
                const p = points(ctx)
                await sleep(3500)
                await ctx.input.click(p.smartScreenMoreInfo)
                await sleep(1500)
                await ctx.input.click(p.smartScreenRun)
            },
            async settle(ctx) {
                const l = labels(ctx)
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { window: l.setupLanguageWindow, name: l.setupLanguageOk }, { timeoutMs: 60000, what: 'インストーラーの言語の選択' }))
            },
        },
        {
            // クイックインストール（デフォルト）で入れる。終わると「gkill を開く」にチェックが付いたまま「完了」を押す。
            // ブラウザで gkill が開くまでの待ちは、説明を読み終えてから（settle）
            id: 'v1_install',
            async act(ctx) {
                const l = labels(ctx)
                await ctx.input.click({ uia: { window: l.setupLanguageWindow, name: l.setupLanguageOk } })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { windowMatch: l.setupWindow, name: l.setupNext }))
                await ctx.input.click({ uia: { windowMatch: l.setupWindow, name: l.setupNext } }) // インストール先
                await sleep(800)
                await ctx.input.click({ uia: { windowMatch: l.setupWindow, name: l.setupNext } }) // 種類（クイックインストール）
                // 「追加ツール」のページ（ffmpeg）は見せるだけで、選ばずに進む
                const install = await passToolsPage(ctx, l, { factor: FAST.wait })
                await ctx.input.click({ uia: install })
                // インストールの進みを待つ間は早送りにする
                await ctx.fastForward(FAST.install, () => waitForUia(ctx, { windowMatch: l.setupWindow, nameMatch: l.setupFinishPage }, { timeoutMs: 180000, what: 'インストールの完了' }))
                // 「完了」でデフォルトのブラウザが gkill を開く。撮影中の Edge で開かせる関連付けは消されることがあるので書き直す
                await ctx.agent.request('edge_url_handler')
                await ctx.input.click({ uia: { windowMatch: l.setupWindow, name: l.setupFinish } })
            },
            async settle(ctx) {
                await ctx.fastForward(FAST.wait, () => usePage(ctx, /^http:\/\/localhost:9999\//))
            },
        },
        {
            // ブラウザで開き、パスワードを聞かれずに記録ビューへ入る（自動でログインするまでの待ちは早送り）
            id: 'v1_first_open',
            async act(ctx) {
                await ctx.fastForward(FAST.wait, () => ctx.page.waitForURL(/simple_record_view/, { timeout: 60000 }))
                await sleep(2000)
            },
        },
        {
            // アドレスバーの「アプリをインストール」→「インストール」→ PWA のウィンドウが開く →「許可」
            id: 'v1_pwa',
            async act(ctx) {
                const l = labels(ctx)
                // アイコンは表示の直後に「gkill アプリをインストール」のラベルへ広がることがあり、広がる途中に押すと確認が開かない。
                // 確認が出なければ、広がり終えたアイコンをもう一度押す
                const icon = { uia: { windowMatch: 'Edge$', nameMatch: l.pwaInstallIcon, controlType: 'Button' } }
                const confirm = { nameMatch: l.pwaInstallConfirm, controlType: 'Button' }
                await ctx.fastForward(FAST.wait, async () => {
                    for (let attempt = 1; ; attempt++) {
                        await ctx.input.click(icon)
                        try {
                            await waitForUia(ctx, confirm, { timeoutMs: 10000 })
                            return
                        } catch (e) {
                            if (attempt >= 3) throw e
                            await sleep(1500)
                        }
                    }
                })
                await ctx.input.click({ uia: { nameMatch: l.pwaInstallConfirm, controlType: 'Button' } })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { nameMatch: l.pwaAllow, controlType: 'Button' }, { timeoutMs: 30000 }))
                await ctx.input.click({ uia: { nameMatch: l.pwaAllow, controlType: 'Button' } })
                await sleep(1500)
            },
        },
        {
            // リリースのページへ戻ってサンプルデータの zip をダウンロードし、展開して LAUNCH のバッチを開く
            id: 'v1_sample_data',
            async act(ctx) {
                const l = labels(ctx)
                const p = points(ctx)
                const release = await usePage(ctx, /github\.com\/mt3hr\/gkill\/releases\/tag\//)
                await release.bringToFront()
                await sleep(1000)
                // bringToFront はタブを選ぶだけで、PWA のウィンドウが前面のまま残ることがある。要素を押す位置は前面の Edge のウィンドウから
                // 求めるので、そのままだと PWA のウィンドウの上端を基準に押して、上の行を押してしまう。リリースのウィンドウのタブを押して前に出す
                const releaseTitle = '^Release v[0-9.]+'
                if (!new RegExp(releaseTitle).test((await ctx.agent.request('foreground')).title ?? '')) {
                    await ctx.input.click({ uia: { windowMatch: `${releaseTitle}.*Edge$`, nameMatch: releaseTitle, controlType: 'TabItem' } })
                    await waitForForeground(ctx, releaseTitle, { what: 'リリースのページのウィンドウが前面に来る' })
                    await sleep(500)
                }
                const link = release.locator('a', { hasText: SAMPLE_ASSET })
                await wheelUntilVisible(ctx, link.first())
                await clickHovered(ctx, release, link.first())
                await ctx.fastForward(FAST.wait, () => waitForDownload(ctx))
                await ctx.input.click({ uia: { nameMatch: l.explorerTaskbar, controlType: 'Button' } })
                const zipItem = { windowMatch: l.explorerWindow, nameMatch: '^gkill_sample_data_[0-9.]+$', controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, zipItem))
                await ctx.input.click({ uia: zipItem }, { button: 'right' })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { windowMatch: l.explorerWindow, name: l.extractAll, controlType: 'MenuItem' }))
                await ctx.input.click({ uia: { windowMatch: l.explorerWindow, name: l.extractAll, controlType: 'MenuItem' } })
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, { window: l.extractWindow, name: l.extractButton }))
                await ctx.input.click({ uia: { window: l.extractWindow, name: l.extractButton } })
                // 展開が終わると、展開先のフォルダーが開く（zip の中に gkill_sample_data フォルダーがある）
                const extracted = { windowMatch: `^gkill_sample_data_[0-9.]+${l.explorerWindow}`, name: 'gkill_sample_data', controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, extracted, { timeoutMs: 120000, what: 'サンプルデータの展開' }))
                await ctx.input.click({ uia: extracted }, { count: 2 })
                const launch = { windowMatch: `^gkill_sample_data${l.explorerWindow}`, name: 'LAUNCH_GKILL_SAMPLE_DATA', controlType: 'ListItem' }
                await ctx.fastForward(FAST.wait, () => waitForUia(ctx, launch))
                await ctx.agent.request('edge_url_handler') // バッチもデフォルトのブラウザで開く
                await ctx.input.click({ uia: launch }, { count: 2 })
                // zip から出したバッチなので「開いているファイル - セキュリティの警告」が出る
                await ctx.fastForward(FAST.wait, () => waitForForeground(ctx, l.attachmentWarningTitle, { what: 'セキュリティの警告' }))
                await sleep(800)
                await ctx.input.click(p.attachmentRun)
                // サンプルデータの待受は 127.0.0.1 だけなので、ファイアウォールの確認は出ない
                // バッチのウィンドウを少し見せたら、サーバが応答するまでは映さずに切る。バッチはサーバの起動より先にブラウザを開くので、
                // 遅い VM では Edge の「このページに到達できません」が映ることがある（サーバが応答すると自動で開き直す）
                await sleep(3000)
                await ctx.cut(async () => {
                    await usePage(ctx, /:8888\//, { timeoutMs: 180000 })
                    await ctx.page.waitForURL(/simple_record_view/, { timeout: 60000 })
                })
                // 記録の読み込みを待つ間は早送り。読み終わった一覧は普通の速さで見せる
                await ctx.fastForward(FAST.wait, () => ctx.page.getByText(l.recordCount).first().waitFor({ timeout: 120000 }))
                await sleep(2000)
            },
        },
        {
            id: 'v1_outro',
            async act() {},
        },
    ],
}
