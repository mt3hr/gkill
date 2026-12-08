// 2本目（できること編）。sample_ready の VM でサンプルデータを開き、記録ビュー → ライフログビューへの切り替え →
// 画面の切り替えメニュー → 打刻で絞り込む（カラオケにいた間）→ 期間を選ぶ → 集計（Dnote）→ カレンダー → 地図までを、
// 本物のマウスで操作する。サンプルデータには Google マップのキーが無く、地図を開くと読み込みのエラーの窓が出るので、
// 窓を閉じるまでは合成で切る（ctx.cut）。地図の開発用の表示はそのまま映し、説明文で断る。
// 場所で絞り込む操作は撮らない（同じ理由で、範囲を選ぶ地図にエラーの窓が出る）
import { openSampleData } from '../sample_data.mjs'
import { waitFor } from '../vbox.mjs'

// 集計する期間と、カレンダーで見せる日（サンプルデータの旅行の日付。サンプルデータの値）
const PERIOD = { year: 2025, month: 8, startDay: 9, endDay: 14, calendarDay: 12 }
// 待つだけの区間の早送りの倍率（仕様値）。heavy は集計（Dnote）の読み込みのような1〜2分の待ち
const FAST = { wait: 4, heavy: 16 }

// 言語ごとの UI の文言（gkill と Vuetify の日付選びの表示）。en は英語版の VM を用意してから確かめて埋める
const LABELS = {
    ja: {
        switchToDetail: '詳細表示に切り替える',
        lifelogTitle: 'ライフログビュー',
        dashboard: 'ダッシュボード',
        situation: '状況',
        situationKeyword: '状況キーワード',
        // 絞り込みに使う打刻の語と、絞り込んだ一覧に出る打刻の名前（サンプルデータの値。サンプルデータは日本語だけ）
        situationWord: 'カラオケ',
        search: '検索',
        period: '期間',
        // Vuetify の日付選びの読み上げ名（gkill は Vuetify の文言を訳していないので英語が混ざる）
        monthPicker: /月, Select month$/,
        month: (m) => `${m}月`,
        yearPicker: /^([0-9]+)年, Select year$/,
        previousYear: 'Previous year',
        day: (y, m, d) => new RegExp(`^${y}年${m}月${d}日`),
        loading: /データ取得中/,
        calendarTab: 'カレンダー',
        dayView: '日',
        expense: '支出',
        recordCount: /^[0-9]+件のアイテム$/,
    },
}

function labels(ctx) {
    const l = LABELS[ctx.lang]
    if (!l) throw new Error(`台本 v2_tour に ${ctx.lang} の文言がまだありません`)
    return l
}

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

// 一覧の下の件数（「N件のアイテム」）。集計を開く前は一覧の1つだけ
async function recordCount(ctx) {
    return (await ctx.page.getByText(labels(ctx).recordCount).first().innerText()).trim()
}

// 検索をやり直して、件数が変わるまで待つ（待ちは早送り）
async function searchAndWait(ctx, before) {
    const l = labels(ctx)
    await ctx.input.click(ctx.page.getByRole('button', { name: l.search, exact: true }))
    await ctx.fastForward(FAST.wait, () => waitFor(async () => (await recordCount(ctx)) !== before, { timeoutMs: 120000, intervalMs: 300, what: '検索の結果' }))
}

// Vuetify の日付選び（scope の中）で、今月の表示から月 → 年の順に戻して、日を押す
async function pickDate(ctx, scope, { year, month, day }) {
    const l = labels(ctx)
    await ctx.input.click(scope.getByRole('button', { name: l.monthPicker }))
    await sleep(500)
    await ctx.input.click(scope.getByRole('button', { name: l.month(month), exact: true }))
    await sleep(500)
    for (let i = 0; i < 20; i++) {
        const shown = Number(l.yearPicker.exec(await scope.getByRole('button', { name: l.yearPicker }).getAttribute('aria-label'))?.[1])
        if (shown === year) break
        if (!(shown > year)) throw new Error(`カレンダーの年が ${shown} で、${year} へ戻せません`)
        await ctx.input.click(scope.getByRole('button', { name: l.previousYear, exact: true }))
        await sleep(400)
    }
    await ctx.input.click(scope.getByRole('button', { name: l.day(year, month, day) }))
}

// 一覧の上にマウスを置き、ゆっくり送って見せる
async function scrollList(ctx, ticks) {
    const count = await ctx.input.pointOf(ctx.page.getByText(labels(ctx).recordCount).first())
    await ctx.input.hover({ x: count.x, y: count.y - 420 })
    await sleep(500)
    for (let i = 0; i < ticks; i++) {
        await ctx.input.wheel(-120)
        await sleep(700)
    }
}

export const take = {
    id: 'v2_tour',
    snapshot: 'sample_ready',
    async prepare(ctx) {
        const l = labels(ctx)
        const page = await openSampleData(ctx)
        await page.getByText(l.recordCount).first().waitFor({ timeout: 120000 })
        // 開いた位置に CDP のマウスが残ると吹き出しが出るので、何も無い右の余白へ外す
        await page.mouse.move(1700, 700)
        await sleep(1000)
    },
    scenes: [
        {
            // 最初に開く記録ビュー。一覧を少し送って見せる
            id: 'v2_hook',
            async act(ctx) {
                await sleep(1500)
                await scrollList(ctx, 4)
            },
        },
        {
            // ⚙（設定）→「詳細表示に切り替える」。ライフログビューが開くまでの待ちは、説明を読み終えてから（settle）
            id: 'v2_switch',
            async act(ctx) {
                const l = labels(ctx)
                await ctx.input.click(ctx.page.locator('header button:has(i.mdi-cog)'))
                const button = ctx.page.getByRole('button', { name: l.switchToDetail })
                await ctx.fastForward(FAST.wait, () => button.waitFor({ timeout: 30000 }))
                await sleep(1500)
                await ctx.input.click(button)
            },
            async settle(ctx) {
                await ctx.fastForward(FAST.wait, async () => {
                    await ctx.page.waitForURL(/\/rykv/, { timeout: 60000 })
                    await ctx.page.getByText(labels(ctx).recordCount).first().waitFor({ timeout: 120000 })
                })
            },
        },
        {
            // ライフログビュー。題を押すと画面の切り替えメニューが出る（ダッシュボードを指して見せ、Esc で閉じる）
            id: 'v2_lifelog',
            async act(ctx) {
                const l = labels(ctx)
                await sleep(2500)
                await ctx.input.click(ctx.page.locator('header').getByText(l.lifelogTitle, { exact: true }))
                const dashboard = ctx.page.getByRole('option').filter({ hasText: l.dashboard })
                await ctx.fastForward(FAST.wait, () => dashboard.waitFor({ timeout: 30000 }))
                await sleep(1200)
                await ctx.input.hover(dashboard)
                await sleep(2500)
                await ctx.input.key('esc')
                await sleep(800)
            },
        },
        {
            // 左の「状況」で打刻の語（カラオケ）を指定して検索する。カラオケにいた間の支出・気分・写真が出る
            id: 'v2_search',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const before = await recordCount(ctx)
                await ctx.input.click(page.getByRole('checkbox', { name: l.situation, exact: true }))
                // 「状況」を入れただけで検索が走る。その結果が出る前に語を打つと、後から来た結果で検索ボタンの待ちが早く抜ける
                await ctx.fastForward(FAST.wait, () => waitFor(async () => (await recordCount(ctx)) !== before, { timeoutMs: 120000, intervalMs: 300, what: '「状況」を入れた検索の結果' }))
                const checked = await recordCount(ctx)
                await sleep(600)
                // 語の欄は左の絞り込みの下端にあり、下に固定された検索ボタンの帯に隠れる（Playwright は隠れていても見えていると扱う）。
                // 帯の上まで送ってから押す
                const field = page.getByLabel(l.situationKeyword, { exact: true })
                await field.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'smooth' }))
                await sleep(800)
                await ctx.input.click(field)
                await sleep(300)
                await ctx.input.type(l.situationWord, { intervalMs: 120 })
                await waitFor(async () => (await field.inputValue()) === l.situationWord, { timeoutMs: 5000, intervalMs: 200, what: `語の欄に「${l.situationWord}」が入ること` })
                await sleep(600)
                await searchAndWait(ctx, checked)
                await sleep(1200)
                await scrollList(ctx, 5)
            },
        },
        {
            // 「状況」を外し、「期間」のカレンダーで旅行の日を選んで、集計（Dnote）を開く。集計は読み終えるまで1〜2分かかるので、
            // 説明を読み終えてから大きく早送りで待ち（settle）、中身の説明は次の場面（v2_dnote）で集計が出てから流す
            id: 'v2_period',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const sidebar = page.locator('.rykv_sidebar')
                await ctx.input.click(page.getByRole('checkbox', { name: l.situation, exact: true }))
                await sleep(500)
                await ctx.input.click(page.getByRole('checkbox', { name: l.period, exact: true }))
                await sleep(800)
                // カレンダーは今月を出すので、旅行の月まで戻して開始日を押し、続けて終了日を押す
                await pickDate(ctx, sidebar, { year: PERIOD.year, month: PERIOD.month, day: PERIOD.startDay })
                await sleep(600)
                await ctx.input.click(sidebar.getByRole('button', { name: l.day(PERIOD.year, PERIOD.month, PERIOD.endDay) }))
                await sleep(800)
                // 日付を選ぶと検索は走るが、終わるのを確かめるために検索し直す
                // 検索ボタンは左の絞り込みの外（下に固定された帯）にある
                await ctx.input.click(page.getByRole('button', { name: l.search, exact: true }))
                await ctx.input.click(page.locator('header button:has(i.mdi-file-chart-outline)'))
            },
            async settle(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const pad = (n) => String(n).padStart(2, '0')
                const range = new RegExp(`${PERIOD.year}-${pad(PERIOD.month)}-${pad(PERIOD.startDay)}.${PERIOD.year}-${pad(PERIOD.month)}-${pad(PERIOD.endDay)}`)
                await ctx.fastForward(FAST.heavy, async () => {
                    await page.getByText(range).first().waitFor({ timeout: 60000 })
                    await waitFor(async () => (await page.getByText(l.loading).count()) === 0, { timeoutMs: 180000, intervalMs: 500, what: 'Dnote の集計' })
                })
            },
        },
        {
            // 読み終えた集計の支出の一覧を少し送って見せる
            id: 'v2_dnote',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                await sleep(1500)
                // 「支出」は左の絞り込み（記録の種類）にもあるので、Dnote の中で探す。見出しの少し下（一覧の上）に置いて送る
                const heading = await ctx.input.pointOf(page.locator('.dnote_view').getByText(l.expense, { exact: true }).first())
                await ctx.input.hover({ x: heading.x, y: heading.y + 160 })
                await sleep(600)
                for (let i = 0; i < 3; i++) {
                    await ctx.input.wheel(-120)
                    await sleep(700)
                }
            },
            // 説明を読み終えたら集計を閉じてカレンダーを開き、「カレンダー」のタブで旅行の週まで送っておく（次の説明が旅行の週から始まるように）。
            // 黙って操作するだけの区間なので早送りする
            async settle(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                await ctx.fastForward(FAST.wait, async () => {
                    await ctx.input.click(page.locator('header button:has(i.mdi-file-chart-outline)'))
                    await sleep(500)
                    await ctx.input.click(page.locator('header button:has(i.mdi-calendar)'))
                    const panel = page.locator('.kyou_count_calendar')
                    await panel.getByRole('button', { name: l.calendarTab, exact: true }).waitFor({ timeout: 30000 })
                    await sleep(500)
                    await ctx.input.click(panel.getByRole('button', { name: l.calendarTab, exact: true }))
                    await sleep(800)
                    // 上の期間の表示を押すと日付選びが出る
                    await ctx.input.click(panel.getByRole('button', { name: /^[0-9]{4}\/[0-9]{2}\/[0-9]{2}/ }))
                    const picker = page.locator('.v-overlay-container .v-overlay__content').last()
                    await pickDate(ctx, picker, { year: PERIOD.year, month: PERIOD.month, day: PERIOD.calendarDay })
                    const pad = (n) => String(n).padStart(2, '0')
                    await panel.getByRole('button', { name: new RegExp(`^${PERIOD.year}/${pad(PERIOD.month)}/`) }).waitFor({ timeout: 30000 })
                    await sleep(1000)
                })
            },
        },
        {
            // カレンダーの「カレンダー」のタブ（旅行の週）を見せてから、日の表示に切り替える
            id: 'v2_calendar',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const panel = page.locator('.kyou_count_calendar')
                await sleep(3500)
                await ctx.input.click(panel.locator('.v-select'))
                await sleep(600)
                await ctx.input.click(page.getByRole('option', { name: l.dayView, exact: true }))
                await sleep(3000)
            },
            // 説明を読み終えたらカレンダーを閉じて地図を開く。開いてからエラーの窓を閉じるまでは切る
            async settle(ctx) {
                const page = ctx.page
                await ctx.input.click(page.locator('header button:has(i.mdi-calendar)'))
                await sleep(500)
                await ctx.input.click(page.locator('header button:has(i.mdi-map)'))
                // エラーの窓は地図ごとに出て、2枚目が遅れて出ることもあるので、見えている窓が無くなるまで閉じる
                await ctx.cut(async () => {
                    const ok = page.locator('button.dismissButton:visible')
                    await ok.first().waitFor({ timeout: 60000 })
                    for (let i = 0; i < 10; i++) {
                        await sleep(800)
                        if ((await ok.count()) === 0) break
                        await ctx.input.click(ok.first())
                    }
                    if ((await ok.count()) !== 0) throw new Error('地図のエラーの窓を閉じきれませんでした')
                    await sleep(500)
                })
            },
        },
        {
            // 地図の下のつまみで時刻を動かす
            id: 'v2_map',
            async act(ctx) {
                const page = ctx.page
                await sleep(1500)
                // つまみの線の上を左 → 中ほど → 右寄りの順に押し、その時刻にいた場所へ印を動かす
                const track = page.locator('.gps_log_map_wrap .v-slider-track')
                const center = await ctx.input.pointOf(track)
                const box = await track.boundingBox()
                const dpr = await page.evaluate(() => window.devicePixelRatio)
                for (const at of [0.1, 0.45, 0.8]) {
                    await ctx.input.click({ x: Math.round(center.x + (at - 0.5) * box.width * dpr), y: center.y })
                    await sleep(1800)
                }
            },
        },
        {
            id: 'v2_outro',
            async act() {
                await sleep(500)
            },
        },
    ],
}
