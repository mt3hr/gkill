import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'

/**
 * タスク画面（mi）の「HTML で出力」。
 *
 * どの画面でも守ること（通信をしない・外部を取りに行く形が残っていない）は
 * kyou-export-html.spec.ts が見ている。ここで見るのは **mi として出したときに
 * mi として開けるか** ―― 埋め込みデータのフラグでマウント先が選ばれ、ボードの見出しが出て、
 * 読み込み中のまま止まらないこと。
 *
 * フラグが欠けると「mi を出力したのに rykv として開く」になり、例外もエラーも出ない。
 * ボードツリーを組み忘れるとボードを1つも選べない。どちらもここでしか気づけない。
 *
 * ダイアログの操作は通らない（共有フッタの表示は利用者の設定で、E2E から変えると
 * 他の spec に影響する）。導線はユニット（export-kyou-html-view.test.ts）が見ている。
 */

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  expect(alive, 'E2E 用サーバーが起動していること').toBe(true)
})

/**
 * mi の出力の要求。
 *
 * **サイドバーが生成するのと同じ形で送ること**（`for_mi` と `include_*_mi`）。
 * 欠けた条件を埋め込むと、出力先のサイドバーが初めに生成した条件と食い違った瞬間に
 * そのボードが空になる。ボード名は null（「すべて」）にして、作った記録が必ず入るようにする。
 */
function mi_export_request(customize?: (body: Record<string, unknown>) => void): Record<string, unknown> {
  const body: Record<string, unknown> = {
    locale_name: 'ja',
    screen: 'mi',
    title: 'E2E の mi 出力',
    columns: [{
      query_id: 'e2e-mi-export-column',
      for_mi: true,
      mi_board_name: null,
      include_create_mi: true,
      include_check_mi: false,
      include_limit_mi: false,
      include_start_mi: false,
      include_end_mi: false,
    }],
    include_attached_tags: true,
    include_attached_texts: true,
    include_attached_notifications: true,
    include_attached_timeiss: false,
    include_gps_log: false,
    include_plugin_content: false,
    // mi に集計とマップは無い。ダイアログも選択肢を出さない
    include_dnote: false,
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
async function post_export(
  page: Page,
  body: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  // /api は Cookie ではなく本文の session_id で認証する（auth_middleware.go の sessionPeek）
  const [session] = (await page.context().cookies()).filter((cookie) => cookie.name === 'gkill_session_id')
  expect(session, 'gkill_session_id クッキーが無い（ログインできていない）').toBeDefined()

  const response = await page.context().request.post('/api/export_kyou_html', {
    data: { ...body, session_id: session.value },
    timeout: 120000,
  })
  const text = await response.text()
  expect(response.ok(), '出力 API が成功すること（現在のソースから E2E 用バイナリをビルドする）').toBe(true)
  expect(text.trimStart().startsWith('{'), '出力 API が JSON を返すこと').toBe(true)

  const parsed = JSON.parse(text) as Record<string, unknown>
  const errors = (parsed.errors ?? []) as Array<{ error_code?: string }>
  expect(errors, 'タスク画面に対応した出力用ビルドでエラーなく出力できること').toEqual([])
  return parsed
}

test.describe('mi HTML export', () => {
  // 出力 1 回で数十秒かかることがある
  test.setTimeout(180000)

  test('埋め込みデータに mi のフラグが入り、file:// でボードとして通信0本のまま読める', async ({ page }) => {
    await loginAsAdmin(page)

    // **ここで記録を作らない。** E2E は共有のホームを使うので、mi のタスクを1件増やすと
    // 他の spec の一覧が仮想スクロールの表示範囲からあふれる（`waitForKyouByText` は
    // 描かれている行だけを対象にするので、末尾に並んだ新しいタスクが見えなくなる）。
    // この spec が見るのは「埋め込みデータのフラグで mi として開けるか」だけで、ボードの中身には依らない
    // （ボードの見出しは列の条件から出るので、空のボードでも出る）
    const body = await post_export(page, mi_export_request())
    const errors = (body.errors ?? []) as Array<{ error_code?: string }>
    expect(errors, `出力に失敗した: ${JSON.stringify(errors)}`).toEqual([])

    const html = (body.html ?? '') as string
    expect(html.length, 'HTML が空').toBeGreaterThan(1000)
    // 埋め込みの JSON の先頭近くにフラグが入る。出力先のページはこれだけを見てマウント先を選ぶ
    expect(html, '画面のフラグが埋め込みデータに無い').toContain('"screen":"mi"')

    // **リポジトリの中へ書かないこと。** Vite の依存スキャナが *.html をエントリとして
    // 取り込み、次回以降の E2E でビルドが失敗する。OS の一時領域へ出して、終わったら消す
    const saved_dir = mkdtempSync(join(tmpdir(), 'gkill-mi-export-e2e-'))
    const saved = join(saved_dir, 'gkill_mi_export.html')
    writeFileSync(saved, html, 'utf-8')
    const saved_url = pathToFileURL(saved).href

    // 守ることは「通信をしない」。この要求は include_map: false なので出てよい先は1つも無い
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
    await page.waitForSelector('#app > *', { timeout: 30000 })

    // 読み込み中のまま止まらないこと。
    // ボードツリーを組む前に画面を描くと、サイドバーの各節が「チェック0個」を生成して
    // 列が空になる。サイドバーの入れ物を v-if で消すと列が1本も作られず、ここの読み込み表示が終わらない
    const spinner = page.locator('.v-overlay .v-progress-circular').first()
    await expect(spinner, '読み込み中のまま止まっている').toBeHidden({ timeout: 30000 })

    // mi として開けていること。ボードの見出しは mi の列にしか無いので、
    // フラグが欠けて rykv として開いたらここで失敗する
    await expect(page.locator('.mi_view_wrap'), 'mi として開いていない').toBeAttached({ timeout: 30000 })
    await expect(page.locator('.mi_board_column_title').first(), 'ボードの見出しが出ていない')
      .toBeVisible({ timeout: 30000 })

    expect(page.url(), '出力 HTML が自分以外の URL へ移っている').toBe(saved_url)
    expect(page_errors, `出力 HTML で例外が出ている: ${page_errors.join(' / ')}`).toEqual([])
    expect(network_attempts, `出力 HTML が通信している: ${network_attempts.join(' / ')}`).toEqual([])

    // 開いたままだとファイルを使用中のままになるので、先に解放してから消す
    await page.goto('about:blank')
    rmSync(saved_dir, { recursive: true, force: true })
  })
})
