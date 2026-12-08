// 1本目のつかみ。sample_ready の VM でサンプルデータを起動し、旅行の数日間に絞ったライフログビューと Dnote（集計）を
// 数秒見せる。本編（v1_setup）とは VM の状態が違うので別のテイクにし、合成でつなぐ。
// 集計の画面にダッシュボードを使わないのは、サンプルデータに Google マップの鍵が無く、地図に「For development purposes only」と
// 読み込みのエラーの窓が出るため
import { VM_DEFAULTS, sampleDataGuestHome } from '../vm_commands.mjs'
import { waitFor } from '../vbox.mjs'

const SAMPLE_URL = 'http://127.0.0.1:8888/'
// 見せる期間（サンプルデータの旅行の日付。サンプルデータの値）
const PERIOD = { start: '2025-08-09', end: '2025-08-14' }

// 言語ごとの UI の文言（gkill のライフログビューの表示）。en は英語版の VM を用意してから確かめて埋める
const LABELS = {
    ja: {
        period: '期間',
        startDate: '開始日付',
        endDate: '終了日付',
        search: '検索',
        loading: /データ取得中/,
        expense: '支出',
    },
}

function labels(ctx) {
    const l = LABELS[ctx.lang]
    if (!l) throw new Error(`台本 v1_hook に ${ctx.lang} の文言がまだありません`)
    return l
}

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

export const take = {
    id: 'v1_hook',
    snapshot: 'sample_ready',
    async prepare(ctx) {
        const l = labels(ctx)
        const home = sampleDataGuestHome(VM_DEFAULTS)
        // 待受は --address で 127.0.0.1 に寄せる（v1.1.12 までのサンプルデータは全インターフェースで待ち、ファイアウォールの確認が出る）
        await ctx.agent.request('start_process', {
            file: `${home}\\gkill_server.exe`,
            args: ['--gkill_home_dir', '.', '--address', '127.0.0.1:8888'],
            cwd: home,
        })
        await ctx.agent.request('start_edge', { url: 'about:blank' })
        const { page } = await ctx.connectBrowser()
        // サーバが待ち受けるまでは開けないので、開けるまで読み直す
        await waitFor(async () => {
            try {
                await page.goto(SAMPLE_URL)
                return true
            } catch {
                return false
            }
        }, { timeoutMs: 120000, intervalMs: 2000, what: 'サンプルデータのサーバの起動' })
        // 同じ PC からなので、パスワードを聞かれずに記録ビューへ入る
        await page.waitForURL(/simple_record_view/, { timeout: 60000 })
        await page.goto(new URL('rykv', SAMPLE_URL).href)
        await page.getByRole('checkbox', { name: l.period, exact: true }).check()
        await page.getByLabel(l.startDate, { exact: true }).fill(PERIOD.start)
        await page.getByLabel(l.endDate, { exact: true }).fill(PERIOD.end)
        await page.getByRole('button', { name: l.search, exact: true }).click()
        // ヘッダーの「Dnote」（集計）を開き、期間の集計を読み終えるまで待つ
        await page.locator('header button:has(i.mdi-file-chart-outline)').click()
        await page.getByText(new RegExp(`${PERIOD.start}.${PERIOD.end}`)).first().waitFor({ timeout: 60000 })
        await waitFor(async () => (await page.getByText(l.loading).count()) === 0, { timeoutMs: 180000, intervalMs: 500, what: 'Dnote の集計' })
        // ボタンを押した位置に CDP のマウスが残り、ボタンの吹き出しが出たままになるので、何も無い右の余白へ外す
        await page.mouse.move(1700, 700)
        await sleep(1000)
    },
    scenes: [
        {
            // 集計の支出の一覧へマウスを持っていき、少し送って見せる
            id: 'v1_hook',
            async act(ctx) {
                const l = labels(ctx)
                await sleep(800)
                // 「支出」は左の絞り込み（記録の種類）にもあるので、Dnote の中で探す。見出しの少し下（一覧の上）に置いて送る
                const heading = await ctx.input.pointOf(ctx.page.locator('.dnote_view').getByText(l.expense, { exact: true }).first())
                await ctx.input.hover({ x: heading.x, y: heading.y + 160 })
                await sleep(600)
                for (let i = 0; i < 3; i++) {
                    await ctx.input.wheel(-120)
                    await sleep(500)
                }
            },
        },
    ],
}
