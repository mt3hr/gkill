// 2本目（できること編）。sample_ready の VM でサンプルデータを開き、記録ビュー → ライフログビューへの切り替え →
// 画面の切り替えメニュー → 打刻で絞り込む（カラオケにいた間）→ 場所で絞り込む（熱海のあたりにいた間）→ 期間を選ぶ →
// 集計（Dnote）→ 集計の項目を変える画面 → カレンダー → 地図までを、本物のマウスで操作する。
// サンプルデータには Google マップのキーが無く、地図を出すと読み込みのエラーのウィンドウが出るので、ウィンドウを閉じるまでは合成で切る（ctx.cut）。
// 地図の開発用の表示はそのまま映し、説明文で断る
import { RECORD_COUNT, openSampleData } from '../sample_data.mjs'
import { waitFor } from '../vbox.mjs'

// 集計する期間と、カレンダーで見せる日（サンプルデータの旅行の日付。サンプルデータの値）
const PERIOD = { year: 2025, month: 8, startDay: 9, endDay: 14, calendarDay: 12 }
// 場所で絞り込むときに押す地点（サンプルデータの旅行で行った熱海のカラオケのあたり。サンプルデータの値）と、
// そこを探すときに引いておく地図の縮尺（Google マップのズーム。7 で東京から熱海までが地図の枠に収まる）
const PLACE = { lat: 35.103, lng: 139.078, overviewZoom: 7, zoomInSteps: 4, radiusRatio: 0.2 }
// 待つだけの区間の早送りの倍率（仕様値）。heavy は集計（Dnote）の読み込みのような1〜2分の待ち
const FAST = { wait: 4, heavy: 16 }

// 言語ごとの UI の文言（gkill と Vuetify の日付選びの表示）
export const LABELS = {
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
        // Vuetify の日付選びの読み上げ名（文言は Vuetify の訳。gkill の表示言語に従う）
        monthPicker: /月, 月を選択$/,
        month: (m) => `${m}月`,
        yearPicker: /^([0-9]+)年, 年を選択$/,
        previousYear: '前の年',
        day: (y, m, d) => new RegExp(`^${y}年${m}月${d}日`),
        loading: /データ取得中/,
        calendarTab: 'カレンダー',
        dayView: '日',
        expense: '支出',
        recordCount: RECORD_COUNT.ja,
        noResults: '対象なし',
        // 場所で絞り込む欄と、Google マップの操作の読み上げ名（Google マップの文言。地図の表示言語に従う）
        place: '場所',
        range: '範囲',
        cameraControl: '地図のカメラ コントロール',
        zoomOut: 'ズームアウト',
        // 設定の「集計ビュー」と、その編集画面の「＋」のメニュー
        dnoteSettings: '集計ビュー',
        dnoteAddMenu: ['集計項目追加', '集計リスト追加', 'トレンドグラフ追加', '相関グラフ追加'],
    },
    // gkill の文言は src/locales/en.json の値。サンプルデータの値（打刻の語・集計の項目名）は日本語のまま
    en: {
        switchToDetail: 'Switch to the detailed view',
        lifelogTitle: 'Life Log View',
        dashboard: 'Dashboard',
        situation: 'Status',
        situationKeyword: 'Status Keyword',
        situationWord: 'カラオケ',
        search: 'Search',
        period: 'Period',
        monthPicker: /, Select month$/,
        month: (m) => new Date(2000, m - 1, 1).toLocaleString('en-US', { month: 'long' }),
        yearPicker: /^([0-9]+), Select year$/,
        previousYear: 'Previous year',
        day: (y, m, d) => new RegExp(`${new Date(2000, m - 1, 1).toLocaleString('en-US', { month: 'long' })} ${d}, ${y}`),
        loading: /Fetching data/,
        calendarTab: 'Calendar',
        dayView: 'Day',
        expense: '支出',
        recordCount: RECORD_COUNT.en,
        noResults: 'No items',
        place: 'Location',
        range: 'Range',
        cameraControl: 'Map camera controls',
        zoomOut: 'Zoom out',
        dnoteSettings: 'Aggregation View',
        dnoteAddMenu: ['Add Aggregation Item', 'Add Aggregation List', 'Add Trend Graph', 'Add Correlation Graph'],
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

// 一覧の下の件数（RECORD_COUNT）。集計を開く前は一覧の1つだけ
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

// 一覧の上にマウスを置き、ゆっくりスクロールして見せる
async function scrollList(ctx, ticks) {
    const count = await ctx.input.pointOf(ctx.page.getByText(labels(ctx).recordCount).first())
    await ctx.input.hover({ x: count.x, y: count.y - 420 })
    await sleep(500)
    for (let i = 0; i < ticks; i++) {
        await ctx.input.wheel(-120)
        await sleep(700)
    }
}

// 一覧の画面に見えている写真が全部出るまで待つ（待ちは早送り）。待たないと、写真の枠が空のまま「写真が出てくる」と説明してしまう
async function waitForListPhotos(ctx) {
    await ctx.fastForward(FAST.wait, () => waitFor(() => ctx.page.locator('.kyou_list_view img.kyou_image').evaluateAll((images) => {
        const shown = images.filter((el) => {
            const box = el.getBoundingClientRect()
            return box.width > 0 && box.bottom > 0 && box.top < window.innerHeight
        })
        return shown.length !== 0 && shown.every((el) => el.complete && el.naturalWidth > 0)
    }), { timeoutMs: 120000, intervalMs: 200, what: '一覧の写真が出ること' }))
}

// カレンダーの打刻は、記録の中身を読み終えるまで出ない。上端の読み込み中のバーが消えて、しばらく出なくなるまで待つ。
// 早送りの区間の中からも呼ぶので、ここでは早送りにしない
async function waitForCalendarEvents(ctx) {
    const loading = ctx.page.locator('.kyou_calendar_view .v-progress-linear--active')
    let since = Date.now()
    await waitFor(async () => {
        if ((await loading.count()) !== 0) since = Date.now()
        return Date.now() - since >= 1500
    }, { timeoutMs: 180000, intervalMs: 200, what: 'カレンダーの打刻が出ること' })
}

// 一覧の下の表示（件数か「対象なし」）。読み込み中は空
async function listState(ctx) {
    const l = labels(ctx)
    const shown = ctx.page.getByText(l.recordCount).or(ctx.page.getByText(l.noResults, { exact: true }))
    if ((await shown.count()) === 0) return ''
    return (await shown.first().innerText()).trim()
}

// 検索が何度か続けて走る操作の後で、件数が出て、しばらく変わらなくなるまで待つ
async function waitForSettledResults(ctx, what) {
    const l = labels(ctx)
    let last = ''
    let since = Date.now()
    await waitFor(async () => {
        const now = await listState(ctx)
        if (now !== last) {
            last = now
            since = Date.now()
            return false
        }
        return l.recordCount.test(now) && Date.now() - since >= 2500
    }, { timeoutMs: 180000, intervalMs: 300, what })
}

// 地図の読み込みのエラーのウィンドウを閉じる。ウィンドウは地図ごとに出て、2枚目が遅れて出ることもあるので、見えているウィンドウが無くなるまで閉じる
async function dismissMapErrors(ctx) {
    const ok = ctx.page.locator('button.dismissButton:visible')
    await ok.first().waitFor({ timeout: 60000 })
    for (let i = 0; i < 10; i++) {
        await sleep(800)
        if ((await ok.count()) === 0) break
        await ctx.input.click(ok.first())
    }
    if ((await ok.count()) !== 0) throw new Error('地図のエラーのウィンドウを閉じきれませんでした')
    await sleep(500)
}

// 地図の今の中心と縮尺。地図の左下の Google のロゴのリンク（maps.google.com/maps?ll=緯度,経度&z=縮尺）から読む
async function mapView(map) {
    const href = await map.locator('a[href*="maps.google.com/maps?ll="]').first().getAttribute('href')
    const url = new URL(href)
    const [lat, lng] = url.searchParams.get('ll').split(',').map(Number)
    const zoom = Number(url.searchParams.get('z'))
    if (![lat, lng, zoom].every(Number.isFinite)) throw new Error(`地図の中心と縮尺を読めません: ${href}`)
    return { lat, lng, zoom }
}

// 緯度経度を、縮尺 zoom の世界座標（Web メルカトル。CSS ピクセル）へ変換する
function worldPixel(lat, lng, zoom) {
    const size = 256 * 2 ** zoom
    const s = Math.sin((lat * Math.PI) / 180)
    return { x: ((lng + 180) / 360) * size, y: (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * size }
}

// 地図の上で、緯度経度 target が映っている画面の位置（入力エージェントの座標）
async function pointOnMap(ctx, map, target) {
    const view = await mapView(map)
    const center = worldPixel(view.lat, view.lng, view.zoom)
    const at = worldPixel(target.lat, target.lng, view.zoom)
    const box = await map.boundingBox()
    const dx = at.x - center.x
    const dy = at.y - center.y
    if (Math.abs(dx) > box.width / 2 - 20 || Math.abs(dy) > box.height / 2 - 20) {
        throw new Error(`押す地点が地図の枠の外です（中心から ${Math.round(dx)}, ${Math.round(dy)} CSS px、縮尺 ${view.zoom}）`)
    }
    const middle = await ctx.input.pointOf(map)
    const dpr = await ctx.page.evaluate(() => window.devicePixelRatio)
    return { x: Math.round(middle.x + dx * dpr), y: Math.round(middle.y + dy * dpr) }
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
            // 最初に開く記録ビュー。一覧を少しスクロールして見せる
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
            // ライフログビュー。画面名を押すと画面の切り替えメニューが出る（ダッシュボードを指して見せ、Esc で閉じる）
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
                // 語の欄は左の絞り込みの下端にあり、下に固定された検索ボタンのバーに隠れる（Playwright は隠れていても見えていると扱う）。
                // バーの上までスクロールしてから押す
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
                await waitForListPhotos(ctx)
                await sleep(2000)
            },
        },
        {
            // 「状況」を外して「場所」を入れ、地図で熱海のあたりを押して範囲を広げる。そこにいた間の記録が出る
            id: 'v2_place',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const sidebar = page.locator('.rykv_sidebar')
                const before = await recordCount(ctx)
                await ctx.input.click(page.getByRole('checkbox', { name: l.situation, exact: true }))
                await ctx.fastForward(FAST.wait, () => waitFor(async () => !['', before].includes(await listState(ctx)), { timeoutMs: 120000, intervalMs: 300, what: '「状況」を外した検索の結果' }))
                await sleep(600)
                // 「場所」を入れると地図が出て、デフォルトの地点（東京タワー）で検索が走る。地図のエラーのウィンドウは切る
                await ctx.input.click(page.getByRole('checkbox', { name: l.place, exact: true }))
                await ctx.cut(() => dismissMapErrors(ctx))
                const map = sidebar.locator('.search_google_map')
                await map.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'smooth' }))
                await sleep(1500)
                // 東京から熱海まで見えるように引く（地図のカメラの操作の「ズームアウト」）
                await ctx.input.click(map.getByRole('button', { name: l.cameraControl, exact: true }))
                await sleep(800)
                for (let i = 0; i < 10 && (await mapView(map)).zoom > PLACE.overviewZoom; i++) {
                    await ctx.input.click(map.getByRole('button', { name: l.zoomOut, exact: true }))
                    await sleep(900)
                }
                await ctx.input.click(map.getByRole('button', { name: l.cameraControl, exact: true }))
                await sleep(1200)
                // 熱海をダブルクリックして寄る（押した点を中心に寄るので、熱海は同じ位置に留まる）
                const overview = await pointOnMap(ctx, map, PLACE)
                for (let i = 0; i < PLACE.zoomInSteps; i++) {
                    await ctx.input.click(overview, { count: 2 })
                    await sleep(1300)
                }
                // 寄った縮尺で、熱海を押し直して円を正確に置く
                await ctx.input.click(await pointOnMap(ctx, map, PLACE))
                await sleep(1200)
                // 範囲のつまみの線の 2 割あたりを押して、円を広げる
                const track = sidebar.locator('.v-input').filter({ hasText: l.range }).locator('.v-slider-track')
                const trackCenter = await ctx.input.pointOf(track)
                const trackBox = await track.boundingBox()
                const dpr = await page.evaluate(() => window.devicePixelRatio)
                await ctx.input.click({ x: Math.round(trackCenter.x + (PLACE.radiusRatio - 0.5) * trackBox.width * dpr), y: trackCenter.y })
                await sleep(1500)
                await ctx.input.click(page.getByRole('button', { name: l.search, exact: true }))
                await ctx.fastForward(FAST.wait, () => waitForSettledResults(ctx, '場所で絞り込んだ検索の結果'))
                await sleep(1200)
                await scrollList(ctx, 4)
            },
        },
        {
            // 「場所」を外し、「期間」のカレンダーで旅行の日を選んで、集計（Dnote）を開く。集計は読み終えるまで1〜2分かかるので、
            // 説明を読み終えてから大きく早送りで待ち（settle）、中身の説明は次の場面（v2_dnote）で集計が出てから流す
            id: 'v2_period',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                const sidebar = page.locator('.rykv_sidebar')
                await ctx.input.click(page.getByRole('checkbox', { name: l.place, exact: true }))
                await sleep(500)
                await ctx.input.click(page.getByRole('checkbox', { name: l.period, exact: true }))
                await sleep(800)
                // カレンダーは今月を出すので、旅行の月まで戻して開始日を押し、続けて終了日を押す
                await pickDate(ctx, sidebar, { year: PERIOD.year, month: PERIOD.month, day: PERIOD.startDay })
                await sleep(600)
                await ctx.input.click(sidebar.getByRole('button', { name: l.day(PERIOD.year, PERIOD.month, PERIOD.endDay) }))
                await sleep(800)
                // 日付を選ぶと検索は走るが、終わるのを確かめるために検索し直す
                // 検索ボタンは左の絞り込みの外（下に固定されたバー）にある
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
                    await waitFor(async () => (await page.getByText(l.loading).count()) === 0, { timeoutMs: 900000, intervalMs: 500, what: 'Dnote の集計' })
                })
            },
        },
        {
            // 読み終えた集計の支出の一覧を少しスクロールして見せる
            id: 'v2_dnote',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                await sleep(1500)
                // 「支出」は左の絞り込み（記録の種類）にもあるので、Dnote の中で探す。見出しの少し下（一覧の上）に置いてスクロールする
                const heading = await ctx.input.pointOf(page.locator('.dnote_view').getByText(l.expense, { exact: true }).first())
                await ctx.input.hover({ x: heading.x, y: heading.y + 160 })
                await sleep(600)
                for (let i = 0; i < 3; i++) {
                    await ctx.input.wheel(-120)
                    await sleep(700)
                }
            },
        },
        {
            // 集計の中身は自分で決められることを見せる。設定の「集計ビュー」を開き、「＋」のメニュー（集計項目・リスト・グラフの追加）を
            // 指して見せる。メニューは説明を読み終えるまで開いたままにする（Esc で閉じると編集画面ごと閉じる）
            id: 'v2_dnote_custom',
            async act(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                await sleep(800)
                await ctx.input.click(page.locator('header button:has(i.mdi-cog)'))
                const open = page.getByRole('button', { name: l.dnoteSettings, exact: true })
                await ctx.fastForward(FAST.wait, () => open.waitFor({ timeout: 30000 }))
                await open.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'smooth' }))
                await sleep(1000)
                await ctx.input.click(open)
                const editor = page.locator('.edit_dnote_dialog_view')
                await ctx.fastForward(FAST.wait, () => editor.waitFor({ timeout: 30000 }))
                await sleep(2000)
                await ctx.input.click(editor.locator('.position-fixed-dnote button'))
                const items = l.dnoteAddMenu.map((name) => page.locator('.v-overlay-container .v-list-item').filter({ hasText: name }).last())
                await items[0].waitFor({ timeout: 10000 })
                await sleep(800)
                for (const item of items) {
                    await ctx.input.hover(item)
                    await sleep(1100)
                }
            },
            // 説明を読み終えたら、Esc で「＋」のメニューと集計ビューの編集をまとめて閉じ、設定を見出しの × で閉じて
            // （下端のキャンセルは画面の外で押せない）、集計を閉じてカレンダーを開き、
            // 「カレンダー」のタブで旅行の週まで移動しておく（次の説明が旅行の週から始まるように）。説明なしで操作するだけの区間なので早送りする
            async settle(ctx) {
                const l = labels(ctx)
                const page = ctx.page
                await ctx.fastForward(FAST.wait, async () => {
                    const closeOf = (dialog) => dialog.locator('.gkill-floating-dialog__header button:has(i.mdi-close)')
                    const editor = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.edit_dnote_dialog_view') })
                    await ctx.input.key('esc')
                    await sleep(1000)
                    // Esc で編集が閉じなかったとき（メニューだけ閉じた）は、編集の見出しの × で閉じる
                    if ((await editor.count()) !== 0) await ctx.input.click(closeOf(editor))
                    await editor.waitFor({ state: 'detached', timeout: 10000 })
                    await sleep(500)
                    const config = page.locator('.gkill-floating-dialog').filter({ has: page.getByRole('button', { name: l.dnoteSettings, exact: true }) })
                    await ctx.input.click(closeOf(config))
                    await config.waitFor({ state: 'detached', timeout: 10000 })
                    await sleep(500)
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
                    await waitForCalendarEvents(ctx)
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
                await ctx.fastForward(FAST.wait, () => waitForCalendarEvents(ctx))
                await sleep(3000)
            },
            // 説明を読み終えたらカレンダーを閉じて地図を開く。開いてからエラーのウィンドウを閉じるまでは切る
            async settle(ctx) {
                const page = ctx.page
                await ctx.input.click(page.locator('header button:has(i.mdi-calendar)'))
                await sleep(500)
                await ctx.input.click(page.locator('header button:has(i.mdi-map)'))
                await ctx.cut(() => dismissMapErrors(ctx))
            },
        },
        {
            // 地図の下のつまみで時刻を動かす
            id: 'v2_map',
            async act(ctx) {
                const page = ctx.page
                await sleep(1500)
                // つまみの線の上を左 → 中ほど → 右寄りの順に押し、その時刻にいた場所へマーカーを動かす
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
