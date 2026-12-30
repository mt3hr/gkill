import { spawn, type ChildProcess } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import { test as base, expect, type Browser, type Locator, type Page } from '@playwright/test'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'
import { getFreePort } from './free-port.mjs'
import { openApplicationConfigDialog } from './crud-helpers'
import { E2E_ADMIN_USER, E2E_PASSWORD, E2E_USER } from './e2e-credentials'

/**
 * 設定を実際に開いて変え、保存されたことを読み直して確かめる。
 *
 * **サーバはこのファイル専用に1台立てる。** サーバ設定の「適用」はサーバを開き直すので、ほかの spec と
 * 共有しているサーバで押すと、並んで走るテストの通信が切れる。タグ構造も利用者の設定を丸ごと書き換えるので、
 * 共有の利用者では行わない。画面は exe に入っているもの（build/test_bin）を使う。
 */

/** storage は、管理者でログインした状態（ページの storageState に渡す） */
interface OwnServer {
  url: string
  storage: Awaited<ReturnType<Awaited<ReturnType<Browser['newContext']>>['storageState']>>
}

/** 何も登録していないサーバは、最初の画面を /register_first_account?reset_token=… へ送る。その行き先を返す */
function first_redirect(url: string): Promise<string | null> {
  return new Promise((resolve) => {
    const req = http.request(url, { method: 'GET', timeout: 3000 }, (res) => {
      res.resume()
      resolve(res.headers.location ?? '')
    })
    req.on('error', () => resolve(null))
    req.on('timeout', () => { req.destroy(); resolve(null) })
    req.end()
  })
}

async function register_and_login(browser: Browser, url: string, register_path: string): Promise<OwnServer['storage']> {
  const context = await browser.newContext({ baseURL: url, locale: 'ja-JP' })
  try {
    const page = await context.newPage()
    await page.goto(register_path, { waitUntil: 'domcontentloaded' })
    const inputs = page.locator('input')
    await expect(inputs.nth(4), '初回登録の画面が出ない').toBeVisible({ timeout: 30000 })
    await inputs.nth(0).fill(E2E_USER)
    for (let i = 1; i <= 4; i++) {
      await inputs.nth(i).fill(E2E_PASSWORD)
    }
    await page.locator('button').filter({ hasText: /登録/ }).first().click()
    await page.waitForURL((current) => current.pathname !== '/register_first_account', { timeout: 60000 })

    // 登録した利用者は管理者ではない。サーバ設定は管理者にしか開けないので、入り直す
    await context.clearCookies()
    await page.goto('/', { waitUntil: 'domcontentloaded' })
    await expect(inputs.nth(1), 'ログイン画面が出ない').toBeVisible({ timeout: 30000 })
    await inputs.nth(0).fill(E2E_ADMIN_USER)
    await inputs.nth(1).fill(E2E_PASSWORD)
    await page.locator('button').filter({ hasText: /ログイン/ }).first().click()
    await page.waitForURL((current) => current.pathname !== '/', { timeout: 60000 })
    return await context.storageState()
  } finally {
    await context.close()
  }
}

async function stop(server: ChildProcess): Promise<void> {
  if (server.exitCode !== null) {
    return
  }
  const exited = new Promise((resolve) => server.once('exit', resolve))
  server.kill()
  await exited
}

const test = base.extend<object, { own_server: OwnServer }>({
  own_server: [async ({ browser }, use) => {
    // 名前に gkill_test を入れておくと、止め損ねても次の run-e2e.mjs が止める
    const home = fs.mkdtempSync(path.join(os.tmpdir(), 'gkill_test_settings_'))
    const port = await getFreePort()
    const url = `http://127.0.0.1:${port}`
    const server = spawn(requireTestServerBin(), [
      '--gkill_home_dir', home, '--address', `127.0.0.1:${port}`, '--disable_tls', '--log', 'none',
    ], { stdio: 'ignore' })
    try {
      let register_path: string | null = null
      await expect(async () => {
        register_path = await first_redirect(`${url}/`)
        expect(register_path, '専用のサーバが起動しない').toContain('reset_token=')
      }).toPass({ timeout: 60000 })
      await use({ url, storage: await register_and_login(browser, url, register_path ?? '') })
    } finally {
      await stop(server)
      fs.rmSync(home, { recursive: true, force: true, maxRetries: 10, retryDelay: 500 })
    }
  }, { scope: 'worker', timeout: 180000 }],
  baseURL: async ({ own_server }, use) => use(own_server.url),
  storageState: async ({ own_server }, use) => use(own_server.storage),
})

// 1台のサーバを順に使う（並べると、サーバ設定の「適用」がほかの2件の通信を切る）
test.describe.configure({ mode: 'serial' })

function top_dialog(page: Page): Locator {
  return page.locator('.gkill-floating-dialog').last()
}

function button(scope: Locator, name: string): Locator {
  return scope.getByRole('button', { name, exact: true })
}

/** 「○○」の行にある入力欄（表の左の列が名前） */
function field_of_row(dialog: Locator, name: string): Locator {
  return dialog.locator('tr').filter({ has: dialog.page().getByRole('cell', { name, exact: true }) }).locator('input').last()
}

async function open_server_config(page: Page): Promise<Locator> {
  const settings = await openApplicationConfigDialog(page)
  await button(settings, 'サーバ設定').click()
  const dialog = top_dialog(page)
  await expect(button(dialog, 'アカウント管理'), 'サーバ設定が開かない').toBeVisible({ timeout: 30000 })
  // 開いた直後は空で、サーバの応答が届いてから値が入る
  await expect(dialog.locator('.v-select input').first(), 'サーバ設定の値が届かない').not.toHaveValue('', { timeout: 30000 })
  return dialog
}

async function open_manage_account(page: Page): Promise<Locator> {
  await button(await open_server_config(page), 'アカウント管理').click()
  // 追加すると、上にパスワード設定のリンクのダイアログが開くので、一覧の表で見分ける
  const dialog = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.manage_account_list_view') })
  await expect(button(dialog, 'アカウント追加'), 'アカウント管理が開かない').toBeVisible({ timeout: 30000 })
  return dialog
}

function account_row(dialog: Locator, user_id: string): Locator {
  return dialog.locator('.manage_account_list_view tr').filter({ has: dialog.page().getByRole('cell', { name: user_id, exact: true }) })
}

async function open_tag_struct(page: Page): Promise<{ settings: Locator, tag_struct: Locator }> {
  // 子のダイアログを開いても指す物が変わらないように、設定画面はバージョンの表示で見分ける
  await openApplicationConfigDialog(page)
  const settings = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.gkill_version_info') })
  await button(settings, 'タグ構造').click()
  const tag_struct = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.tag_struct_root') })
  await expect(tag_struct, 'タグ構造が開かない').toBeVisible({ timeout: 30000 })
  return { settings, tag_struct }
}

test('アカウントを追加すると一覧に出て、読み直しても残る。同じ ID は断る', async ({ page }) => {
  test.setTimeout(180000)
  const accounts = await open_manage_account(page)
  await expect(account_row(accounts, E2E_USER)).toBeVisible({ timeout: 30000 })
  await expect(account_row(accounts, 'testuser')).toHaveCount(0)

  const add_account = async (): Promise<void> => {
    await button(accounts, 'アカウント追加').click()
    const create = page.locator('.gkill-floating-dialog').filter({ has: page.getByRole('textbox', { name: 'ユーザID' }) })
    await create.getByRole('textbox', { name: 'ユーザID' }).fill('testuser')
    await button(create, 'アカウント追加').click()
  }

  await add_account()
  await expect(account_row(accounts, 'testuser'), '追加した利用者が一覧に出ない').toBeVisible({ timeout: 60000 })

  const reopened = await open_manage_account(page)
  await expect(account_row(reopened, 'testuser'), '読み直すと消えた').toBeVisible({ timeout: 30000 })
  await expect(account_row(reopened, 'testuser').getByRole('checkbox').first(), '追加した利用者が無効になっている').toBeChecked()
  // 自分を無効にすると、だれもサーバ設定を開けなくなる
  await expect(account_row(reopened, E2E_ADMIN_USER).getByRole('checkbox').first(), '自分を無効にできてしまう').toBeDisabled()

  await add_account()
  await expect(page.locator('.v-alert[role="alert"]').first(), '同じ ID なのに断らない').toBeVisible({ timeout: 30000 })
  await expect(account_row(reopened, 'testuser')).toHaveCount(1)
})

test('タグ構造にフォルダとタグを足して「適用」すると保存され、読み直しても残る', async ({ page }) => {
  test.setTimeout(180000)
  const { settings, tag_struct } = await open_tag_struct(page)

  await button(tag_struct, 'フォルダ追加').click()
  const add_folder = page.locator('.gkill-floating-dialog').filter({ has: page.getByRole('textbox', { name: 'フォルダ名' }) })
  await add_folder.getByRole('textbox', { name: 'フォルダ名' }).fill('FolderA')
  await button(add_folder, '追加').click()

  await button(tag_struct, 'タグ追加').click()
  const add_tag = page.locator('.gkill-floating-dialog').filter({ has: page.getByRole('textbox', { name: 'タグ', exact: true }) })
  await add_tag.getByRole('textbox', { name: 'タグ', exact: true }).fill('TagA')
  await button(add_tag, '追加').click()

  const item = (scope: Locator, name: string) => scope.locator('.tag_struct_root .tree_item').getByText(name, { exact: true })
  await expect(item(tag_struct, 'FolderA'), '足したフォルダが出ない').toBeVisible({ timeout: 15000 })
  await expect(item(tag_struct, 'TagA'), '足したタグが出ない').toBeVisible({ timeout: 15000 })

  // 子の画面の「適用」では、まだ保存されない。設定画面が、そのことを知らせる
  await button(tag_struct, '適用').click()
  await expect(tag_struct, 'タグ構造が閉じない').toHaveCount(0, { timeout: 15000 })
  await expect(settings.locator('.application_config_unsaved'), 'まだ保存していないことを知らせていない').toBeVisible({ timeout: 15000 })

  const saved = page.waitForResponse((res) => res.url().includes('/api/update_application_config'), { timeout: 30000 })
  const reloaded = page.waitForEvent('load', { timeout: 60000 })
  await button(settings, '適用').click()
  expect((await (await saved).json() as { errors: unknown[] }).errors).toEqual([])
  await reloaded

  const reopened = await open_tag_struct(page)
  await expect(item(reopened.tag_struct, 'FolderA'), '読み直すとフォルダが消えた').toBeVisible({ timeout: 15000 })
  await expect(item(reopened.tag_struct, 'TagA'), '読み直すとタグが消えた').toBeVisible({ timeout: 15000 })
})

const LIGHT = '.v-application.v-theme--gkill_theme'
const DARK = '.v-application.v-theme--gkill_dark_theme'

// 「戻る」は × と違う順序で画面を外すので、× で戻ることを見ただけでは足りない。本物の「戻る」で見る
const ways_to_close: Record<string, (page: Page, settings: Locator) => Promise<unknown>> = {
  '×': (_page, settings) => settings.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click(),
  'キャンセル': (_page, settings) => settings.locator('.gkill-dialog-actions button').last().click(),
  'Escape': (page) => page.keyboard.press('Escape'),
  '戻る': (page) => page.goBack(),
}

async function choose_dark_and_english(page: Page, settings: Locator): Promise<void> {
  await settings.getByRole('checkbox', { name: 'ダークテーマ' }).check()
  await expect(page.locator(DARK), '選んでもダークテーマにならない').toBeVisible({ timeout: 15000 })
  await settings.locator('.v-select.select').first().click()
  await page.locator('.v-overlay--active .v-list-item').filter({ hasText: 'English' }).first().click()
  await expect(button(settings, 'Apply'), '選んでも英語にならない').toBeVisible({ timeout: 15000 })
}

for (const [name, close] of Object.entries(ways_to_close)) {
  test(`設定で選んだテーマと言語は、「適用」せずに閉じると元に戻る（${name}）`, async ({ page }) => {
    await openApplicationConfigDialog(page)
    const settings = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.gkill_version_info') })
    await choose_dark_and_english(page, settings)

    await close(page, settings)
    await expect(settings, '設定が閉じない').toHaveCount(0, { timeout: 15000 })
    await expect(page.locator(LIGHT), 'テーマが戻らない').toBeVisible({ timeout: 15000 })

    // 開き直した設定が日本語で出る。読み直しても同じ
    await page.locator('button:has(.mdi-cog)').first().click()
    await expect(button(settings, '適用'), '言語が戻らない').toBeVisible({ timeout: 15000 })
    await openApplicationConfigDialog(page)
    await expect(button(settings, '適用'), '読み直すと、選んだだけの言語になる').toBeVisible({ timeout: 15000 })
    await expect(page.locator(LIGHT)).toBeVisible()
  })
}

test('シンプルの設定画面も、「適用」せずに「戻る」で閉じるとテーマが元に戻る', async ({ page }) => {
  await page.goto('/simple_record_view', { waitUntil: 'domcontentloaded' })
  // 新しい利用者にはチュートリアルが開く。閉じずに、開いたままテーマを変えても閉じることを見る
  // （中のページの URL がテーマで変わる。履歴を増やすと、最初の「戻る」がそちらに使われる）
  const tutorial = page.locator('.gkill-floating-dialog').filter({ has: page.locator('iframe') })
  await expect(tutorial.frameLocator('iframe').locator('h1, h2').first(), 'チュートリアルが開かない').toBeVisible({ timeout: 30000 })
  const gear = page.locator('button:has(.mdi-cog)').first()
  await expect(gear).toBeEnabled({ timeout: 30000 })
  await gear.click()
  const settings = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.simple_application_config_view') })
  await settings.getByRole('checkbox', { name: 'ダークテーマ' }).check()
  await expect(page.locator(DARK)).toBeVisible({ timeout: 15000 })

  await page.goBack()
  await expect(settings, '設定が閉じない').toHaveCount(0, { timeout: 15000 })
  await expect(page.locator(LIGHT), 'テーマが戻らない').toBeVisible({ timeout: 15000 })
  await expect(tutorial, 'チュートリアルまで閉じた').toBeVisible()

  await gear.click()
  await settings.getByRole('checkbox', { name: 'ダークテーマ' }).check()
  await expect(tutorial.locator('iframe'), 'チュートリアルがダークテーマにならない').toHaveAttribute('src', /theme=dark/)
  await settings.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()
  await expect(settings, '× で設定が閉じない').toHaveCount(0, { timeout: 5000 })
  await expect(tutorial, 'チュートリアルまで閉じた').toBeVisible()
})

test('設定で選んだテーマと言語は、「適用」すると読み直しても残る', async ({ page }) => {
  await openApplicationConfigDialog(page)
  const settings = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.gkill_version_info') })
  await choose_dark_and_english(page, settings)

  const saved = page.waitForResponse((res) => res.url().includes('/api/update_application_config'), { timeout: 30000 })
  const reloaded = page.waitForEvent('load', { timeout: 60000 })
  await button(settings, 'Apply').click()
  expect((await (await saved).json() as { errors: unknown[] }).errors).toEqual([])
  await reloaded

  await openApplicationConfigDialog(page)
  await expect(button(settings, 'Apply'), '読み直すと言語が戻った').toBeVisible({ timeout: 15000 })
  await expect(page.locator(DARK), '読み直すとテーマが戻った').toBeVisible({ timeout: 15000 })
})

test('サーバ設定は、証明書が無いまま TLS を有効にすると断り、直して「適用」すると保存される', async ({ page }) => {
  test.setTimeout(240000)
  const user_agent = 'gkill-e2e-agent/1.0'
  const dialog = await open_server_config(page)
  const original = await field_of_row(dialog, 'ブックマークユーザエージェント').inputValue()
  expect(original, '最初から変更後の値になっている').not.toBe(user_agent)

  await field_of_row(dialog, 'ブックマークユーザエージェント').fill(user_agent)
  await dialog.getByRole('checkbox', { name: 'TLS有効' }).check()
  await button(dialog, '適用').click()
  await expect(page.locator('.v-alert[role="alert"]').first(), '証明書が無いことを知らせていない')
    .toContainText('証明書', { timeout: 30000 })
  await expect(button(dialog, '適用'), '断られたのに閉じて、直せない').toBeVisible()

  await dialog.getByRole('checkbox', { name: 'TLS有効' }).uncheck()
  const saved = page.waitForResponse((res) => res.url().includes('/api/update_server_config'), { timeout: 60000 })
  await button(dialog, '適用').click()
  expect((await (await saved).json() as { errors: unknown[] }).errors).toEqual([])

  // 適用するとサーバが開き直す。その間は開けないので、開けるまでやり直す
  await expect(async () => {
    const reopened = await open_server_config(page)
    await expect(field_of_row(reopened, 'ブックマークユーザエージェント')).toHaveValue(user_agent, { timeout: 5000 })
    await expect(reopened.getByRole('checkbox', { name: 'TLS有効' })).not.toBeChecked()
  }, '開き直したサーバに、変えた設定が残っていない').toPass({ timeout: 120000 })
})
