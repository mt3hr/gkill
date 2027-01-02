import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { checkGkillServer } from './check-server'
import { exported_tasks_payload, exported_tasks_payload_without_tags, open_exported_html, section_checkbox, set_period_to_next_month, tree_checkbox } from './exported-html-fixture'
import { loginAsAdmin } from './helpers'
import { makeUniqueLabel, submitKftlText, uploadFileRecord } from './crud-helpers'

/**
 * 「HTML で出力」したファイル。埋め込む側の画面に依らない。
 *
 * 出力した HTML が守ることは1つだけ: **通信をしない**（地図だけ例外）。
 * これが守られなくても画面は普通に出るので、気づけるのはここだけになる。
 *
 * 組み立ての中身（API キーを埋め込まないこと・`</script>` で割れないこと等）は
 * Go 側の handle_export_kyou_html_test.go / export_html_render_test.go が見ている。
 * ここでは**出来上がった HTML そのもの**を検査する。
 *
 * ダイアログの操作は通らない。共有フッタの表示は利用者の設定で、E2E から
 * 設定を変えると他の spec に影響する。導線はユニット（export-kyou-html-view.test.ts）が見ている。
 */

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  expect(alive, 'E2E 用サーバーが起動していること').toBe(true)
})

/** 出力の要求。サイドバーが生成するのと同じ形（タグと記録保管場所を絞らない）で送る */
function export_request(customize?: (body: Record<string, unknown>) => void): Record<string, unknown> {
  const body: Record<string, unknown> = {
    locale_name: 'ja',
    title: 'E2E の出力',
    columns: [{ query_id: 'e2e-export-column' }],
    include_attached_tags: true,
    include_attached_texts: true,
    include_attached_notifications: true,
    include_attached_timeiss: false,
    include_gps_log: false,
    include_plugin_content: false,
    include_dnote: true,
    include_map: false,
    include_sidebar: true,
    media_mode: 'thumbnail',
    output_format: 'single',
  }
  if (customize) {
    customize(body)
  }
  return body
}

/**
 * 出力を1回リクエストする。古いバイナリや出力用テンプレートの欠落も失敗として検出する。
 */
async function post_export(page: Page, body: Record<string, unknown>): Promise<Record<string, unknown>> {
  // /api は Cookie ではなく本文の session_id で認証する（auth_middleware.go の sessionPeek）
  const [session] = (await page.context().cookies()).filter((cookie) => cookie.name === 'gkill_session_id')
  expect(session, 'gkill_session_id クッキーが無い（ログインできていない）').toBeDefined()

  // 出力はもともと重い（記録を集め、メディアと添付ファイルの本体を読んで base64 にする）。
  // Playwright のデフォルトは 10 秒で、添付ファイルを埋め込むようになってから超えるようになった
  const response = await page.context().request.post('/api/export_kyou_html', {
    data: { ...body, session_id: session.value },
    timeout: 120000,
  })
  const text = await response.text()
  expect(response.ok(), '出力 API が成功すること（現在のソースから E2E 用バイナリをビルドする）').toBe(true)
  expect(text.trimStart().startsWith('{'), '出力 API が JSON を返すこと').toBe(true)

  const parsed = JSON.parse(text) as Record<string, unknown>
  const errors = (parsed.errors ?? []) as Array<{ error_code?: string }>
  expect(errors, '出力用テンプレートを含むビルドでエラーなく出力できること').toEqual([])
  return parsed
}

test.describe('HTML export', () => {
  // 出力 1 回で数十秒かかることがある（上記 post_export のコメント）
  test.setTimeout(180000)

  test('チェックを外した検索語は、出力した HTML のどこにも残らない', async ({ page }) => {
    await loginAsAdmin(page)
    const unused_word = makeUniqueLabel('unusedword')
    const unused_timeis_word = makeUniqueLabel('unusedtimeis')

    const body = await post_export(page, export_request((request) => {
      request.columns = [{
        query_id: 'e2e-export-column',
        keywords: unused_word, words: null, not_words: null, semantic_text: null,
        timeis_keywords: unused_timeis_word, timeis_words: null, timeis_not_words: null,
      }]
    }))
    const html = (body.html ?? '') as string
    expect(html, '列の条件が埋め込まれていること').toContain('e2e-export-column')
    expect(html.includes(unused_word), '「ワード」の語が残っている').toBe(false)
    expect(html.includes(unused_timeis_word), '「状況」の語が残っている').toBe(false)
  })

  test('出力した HTML は gkill を参照せず、file:// で通信0本のまま画面が出る', async ({ page }) => {
    await loginAsAdmin(page)

    const body = await post_export(page, export_request())
    const errors = (body.errors ?? []) as Array<{ error_code?: string }>
    expect(errors, `出力に失敗した: ${JSON.stringify(errors)}`).toEqual([])
    const html = (body.html ?? '') as string
    expect(html.length, 'HTML が空').toBeGreaterThan(1000)

    // 埋め込みの JSON の中には /api/ も /files/ も現れうる（記録の file_url など）。
    // 見るのは「読み込み時に取りに行く形」だけ
    const fetching = [
      /<script[^>]+src=["'](?!data:)/i,
      /<link[^>]+rel=["']stylesheet["'][^>]+href=["'](?!data:)/i,
      /<img[^>]+src=["']\/(?:files|api)\//i,
      /serviceWorker\s*\.\s*register/,
    ]
    for (const pattern of fetching) {
      expect(html, `外部を取りに行く形が残っている: ${pattern}`).not.toMatch(pattern)
    }

    // **setContent では駄目。** about:blank へ書き込むと file:// の URL 解決を通らないので、
    // 「読み込み直後に history を触って file:///C:/C:/… に変わり、画面が出る前に
    // ブラウザの『ファイルにアクセスできませんでした』になる」不具合を検出できない
    // （vue-router を持ち込むとこれが起きる。vite.export.config.ts の alias が唯一の対策）。
    // 利用者の手元にダウンロードされるのと同じファイルを、同じ開き方で開く
    // **リポジトリの中へ書かないこと。** Playwright の出力先（build/playwright/results/）へ置くと、
    // Vite の依存スキャナが *.html をエントリとして取り込み、次回以降の E2E で
    // 「Cannot resolve entry module build/playwright/results/…」とビルドが失敗する。
    // OS の一時領域へ出して、終わったら消す
    const saved_dir = mkdtempSync(join(tmpdir(), 'gkill-export-e2e-'))
    const saved = join(saved_dir, 'gkill_export.html')
    writeFileSync(saved, html, 'utf-8')
    const saved_url = pathToFileURL(saved).href

    // ネットワークへ出たら記録して失敗させる。守ることは「通信をしない」で、
    // 例外は地図だけ。この要求は include_map: false なので出てよい先は**1つも無い**
    // 先にアプリの画面を離れる。残したまま数え始めると、アプリが遅れて送る通信
    // （Service Worker の準備を待ってから送る通知の公開鍵の取得）を、出力した HTML の通信として数えてしまう
    await page.goto('about:blank')
    const network_attempts: Array<string> = []
    await page.route(/^https?:\/\//, (route) => {
      network_attempts.push(route.request().url())
      route.abort()
    })

    const page_errors: Array<string> = []
    page.on('pageerror', (error) => page_errors.push(error.message))

    await page.goto(saved_url, { waitUntil: 'domcontentloaded' })
    // #app は静的な HTML にも在るので、中身が描かれたことを待つ
    await page.waitForSelector('#app > *', { timeout: 30000 })

    // 読み込み中のまま止まらないこと（埋め込みの is_loaded / rykv_hot_reload の取り違えで止まったままになる）
    const spinner = page.locator('.v-overlay .v-progress-circular').first()
    await expect(spinner, '読み込み中のまま止まっている').toBeHidden({ timeout: 30000 })

    expect(page.url(), '出力 HTML が自分以外の URL へ移っている').toBe(saved_url)
    expect(page_errors, `出力 HTML で例外が出ている: ${page_errors.join(' / ')}`).toEqual([])
    expect(network_attempts, `出力 HTML が通信している: ${network_attempts.join(' / ')}`).toEqual([])

    // **読み込めなかった <img> が1つも無いこと。**
    // ビルド時アセット（lantana_icon.webp など）が /assets/… の文字列のまま残ると、
    // file:// ではドライブ直下を指して読めない。埋め込みのキーが食い違ったときも同じ形になる。
    // どちらも**例外も警告も出さず、画像が出ないだけ**なので、ここでしか気づけない
    const broken_images = await page.evaluate(() => Array.from(document.images)
      .filter((image) => image.currentSrc !== '' && image.naturalWidth === 0)
      .map((image) => image.currentSrc.slice(0, 120)))

    // 開いたままだとファイルを使用中のままになるので、先に解放してから消す
    await page.goto('about:blank')
    rmSync(saved_dir, { recursive: true, force: true })

    expect(broken_images, `読み込めなかった画像がある: ${broken_images.join(' / ')}`).toEqual([])
  })

  // 終了した打刻は、一覧で開始と終了の2行に出る（同じ ID）。以前は出力のときに片方が捨てられ、2行とも「終了」になっていた
  test('終了した打刻は「開始」と「終了」が1行ずつ、実行中の打刻は1行だけ出る', async ({ page }) => {
    await loginAsAdmin(page)
    const label = makeUniqueLabel('export_timeis')
    await submitKftlText(page, `ーち\n${label}_finished\n2025-03-15 10:00\n2025-03-15 11:30`)
    await submitKftlText(page, `？2025-03-15 12:00\nーた\n${label}_running`)

    const body = await post_export(page, export_request((request) => {
      // 画面の条件では、入力した文字は keywords に入り、words は「この条件を使う」ことを示す [] になる
      request.columns = [{ query_id: 'e2e-export-timeis', keywords: label, words: [], tags: null, reps: null, include_end_timeis: true }]
      request.include_dnote = false
    }))
    const html = (body.html ?? '') as string
    expect(html, '出力に打刻が入っていない').toContain(`${label}_finished`)

    const saved_dir = mkdtempSync(join(tmpdir(), 'gkill-export-e2e-'))
    const saved = join(saved_dir, 'gkill_export.html')
    writeFileSync(saved, html, 'utf-8')
    await page.goto(pathToFileURL(saved).href, { waitUntil: 'domcontentloaded' })

    const finished_rows = page.locator('.kyou_in_list').filter({ hasText: `${label}_finished` })
    const running_rows = page.locator('.kyou_in_list').filter({ hasText: `${label}_running` })
    await expect(finished_rows, '終了した打刻が2行で出ない').toHaveCount(2, { timeout: 30000 })
    // 新しい順なので、終了の行が上
    await expect(finished_rows.locator('.timeis_row_edge')).toHaveText([/終了/, /開始/])
    await expect(running_rows, '実行中の打刻が1行で出ない').toHaveCount(1)

    // 開いたままだとファイルを使用中のままになるので、先に解放してから消す
    await page.goto('about:blank')
    rmSync(saved_dir, { recursive: true, force: true })
  })

  // 保存するのはブラウザなので、記録の親がクリックを止めると、押しても何も起きない（ADR-0431）
  test('埋め込んだファイルの名前を押すと、元の中身のまま保存される', async ({ page }) => {
    await loginAsAdmin(page)
    const label = makeUniqueLabel('export_file')
    const content = `id,name\n1,${label}\n`
    await uploadFileRecord(page, `${label}.csv`, content)

    const body = await post_export(page, export_request((request) => {
      request.columns = [{ query_id: 'e2e-export-file', keywords: label, words: [], tags: null, reps: null }]
      request.include_dnote = false
    }))
    const saved_dir = mkdtempSync(join(tmpdir(), 'gkill-export-e2e-'))
    const saved = join(saved_dir, 'gkill_export.html')
    writeFileSync(saved, (body.html ?? '') as string, 'utf-8')
    await page.goto(pathToFileURL(saved).href, { waitUntil: 'domcontentloaded' })

    const link = page.locator('.kyou_in_list a', { hasText: `${label}.csv` }).first()
    await expect(link, 'ファイルが埋め込まれていない').toHaveAttribute('href', /^data:/, { timeout: 30000 })
    const downloading = page.waitForEvent('download', { timeout: 15000 })
    await link.click()
    const download = await downloading
    expect(download.suggestedFilename()).toBe(`${label}.csv`)
    expect(readFileSync(await download.path(), 'utf-8')).toBe(content)

    // 開いたままだとファイルを使用中のままになるので、先に解放してから消す
    await page.goto('about:blank')
    rmSync(saved_dir, { recursive: true, force: true })
  })
})

// 絞り込みの中身は rykv と mi で別の判定を通る。mi のほうは mi-export-html.spec.ts
test.describe('HTML export: サイドバーで条件を変える', () => {
  const all = ['task-a', 'task-b', 'task-c', 'task-d']

  test('タグを外すと合う記録だけが残り、戻すと全部に戻る', async ({ page }) => {
    const opened = await open_exported_html(page, exported_tasks_payload('rykv'))
    await expect.poll(opened.titles, { message: '開いた直後', timeout: 30000 }).toEqual(all)
    await tree_checkbox(page, 'TagB').click()
    await expect.poll(opened.titles, 'タグを外した').toEqual(['task-a', 'task-c', 'task-d'])
    await tree_checkbox(page, 'TagB').click()
    await expect.poll(opened.titles, 'タグを付け直した').toEqual(all)
    expect(opened.errors).toEqual([])
    await opened.close()
  })

  test('タグを含めずに出力したファイルはタグの節が無く、ほかの条件で絞れる', async ({ page }) => {
    const opened = await open_exported_html(page, exported_tasks_payload_without_tags('rykv'))
    await expect.poll(opened.titles, { message: '開いた直後', timeout: 30000 }).toEqual(all)
    await expect(section_checkbox(page, 'タグ'), 'タグの節が出ている').toBeHidden()
    await set_period_to_next_month(page)
    await expect.poll(opened.titles, '期間を変えた').toEqual(['task-d'])
    expect(opened.errors).toEqual([])
    await opened.close()
  })
})
