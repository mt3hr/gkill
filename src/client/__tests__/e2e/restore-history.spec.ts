import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  navigateToRykv, makeUniqueLabel, clickContextMenuItem, clickContextMenuItemOn, clickDialogButton,
  waitForKyouByText, openKyouDetailPane, searchByKeyword, searchFromSidebar,
  MENU, SAVE_BUTTON,
} from './crud-helpers'

/**
 * 履歴の古い行を「編集」で開いて、何も変えずに保存すると、その内容に戻る。
 *
 * 内容も日時もそのバージョンのものになり、更新日時だけが保存した時刻になる
 * （documents/adr/0435-restore-past-version-as-is.md）。
 * 以前は、日時に更新日時が入って記録の日時が変わるか、「更新がない」と出て保存できなかった。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

type Version = { update_time: string, is_deleted: boolean } & Record<string, unknown>

async function callApi(page: Page, path: string, body: Record<string, unknown>): Promise<Record<string, unknown>> {
  // /api は Cookie ではなく本文の session_id で認証する（auth_middleware.go の sessionPeek）
  const [session] = (await page.context().cookies()).filter((cookie) => cookie.name === 'gkill_session_id')
  expect(session, 'gkill_session_id クッキーが無い（ログインできていない）').toBeDefined()
  const response = await page.request.post(path, { data: { session_id: session.value, locale_name: 'ja', ...body } })
  const result = await response.json() as Record<string, unknown>
  expect(result.errors ?? [], `${path} がエラーを返した`).toEqual([])
  return result
}

/** versions の数だけバージョンを持つ記録を作る。更新日時は1日ずつ後にする */
async function addVersions(
  page: Page, name: string, id: string, versions: Array<Record<string, unknown>>,
  { addPath, updatePath } = { addPath: `/api/add_${name}`, updatePath: `/api/update_${name}` },
): Promise<void> {
  for (const [index, version] of versions.entries()) {
    await callApi(page, index === 0 ? addPath : updatePath, {
      [name]: {
        id, is_deleted: false,
        create_time: '2024-03-01T10:00:00+09:00', create_app: 'gkill', create_device: 'gkill', create_user: 'admin',
        update_time: `2024-03-0${index + 1}T10:00:00+09:00`, update_app: 'gkill', update_device: 'gkill', update_user: 'admin',
        ...version,
      },
    })
  }
}

/** 履歴のダイアログの中の行から編集画面を開き、何も変えずに保存する */
async function restoreFromHistoryRow(page: Page, histories: Locator, oldText: string, editLabel: RegExp): Promise<void> {
  const oldRow = histories.getByText(oldText, { exact: true }).first()
  await expect(oldRow, '履歴に最初のバージョンが出ない').toBeVisible({ timeout: 30000 })
  const dialogs = page.locator('.gkill-floating-dialog')
  const dialogCount = await dialogs.count()
  await clickContextMenuItemOn(page, oldRow, editLabel)
  await expect(dialogs, '編集ダイアログが開かない').toHaveCount(dialogCount + 1, { timeout: 15000 })
  await clickDialogButton(page, SAVE_BUTTON)
  await expect(dialogs, '保存できず、編集ダイアログが閉じない').toHaveCount(dialogCount, { timeout: 30000 })
}

/** 戻したあとの最新版が、内容も日時も最初のバージョンと同じで、更新日時だけ保存した時刻であること */
function expectRestored(histories: Array<Version>, first: Record<string, unknown>, timeKey: string, savedAfter: number): void {
  expect(histories, '新しいバージョンが1つ増える').toHaveLength(4)
  const [latest] = histories
  const { [timeKey]: firstTime, ...firstContent } = first
  expect(latest).toMatchObject(firstContent)
  expect(new Date(latest[timeKey] as string).getTime(), '記録の日時が変わっている').toBe(new Date(firstTime as string).getTime())
  // 更新日時は秒単位で保存される
  expect(new Date(latest.update_time).getTime()).toBeGreaterThanOrEqual(Math.floor(savedAfter / 1000) * 1000)
}

const firstTime = '2024-02-01T09:00:00+09:00'
const lastTime = '2024-02-02T18:00:00+09:00'

test.describe('履歴から前の内容に戻す', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  const cases = [
    { name: 'kmemo', textKey: 'content', timeKey: 'related_time', fixed: {} },
    { name: 'urlog', textKey: 'title', timeKey: 'related_time', fixed: { url: 'https://example.com/' } },
    { name: 'timeis', textKey: 'title', timeKey: 'start_time', fixed: { end_time: null } },
    { name: 'mi', textKey: 'title', timeKey: 'limit_time', fixed: { board_name: 'Inbox', is_checked: false, estimate_start_time: null, estimate_end_time: null } },
  ]
  for (const { name, textKey, timeKey, fixed } of cases) {
    test(`${name} の古いバージョンを開いて保存すると、内容も日時も元に戻る`, async ({ page }) => {
      const id = randomUUID()
      const label = makeUniqueLabel(`restore_${name}`)
      const versions = [firstTime, firstTime, lastTime].map((time, index) => ({ ...fixed, [textKey]: `${label}_v${index + 1}`, [timeKey]: time }))
      await addVersions(page, name, id, versions)

      await navigateToRykv(page)
      await searchByKeyword(page, `${label}_v3`)
      await searchFromSidebar(page)
      const record = await waitForKyouByText(page, `${label}_v3`)
      await record.click({ button: 'right', force: true })
      await clickContextMenuItem(page, MENU.histories)

      const savedAfter = Date.now()
      await restoreFromHistoryRow(page, page.locator('.gkill-floating-dialog').last(), `${label}_v1`, MENU.edit)

      const result = await callApi(page, `/api/get_${name}`, { id })
      expectRestored(result[`${name}_histories`] as Array<Version>, versions[0], timeKey, savedAfter)
    })
  }

  const attachedCases = [
    {
      name: 'タグ', key: 'tag', textKey: 'tag', timeKey: 'related_time', fixed: {},
      element: '.tag_wrap', historiesLabel: /^\s*タグ履歴\s*$/, editLabel: MENU.editTag,
      addPath: '/api/add_tag', updatePath: '/api/update_tag', historiesPath: '/api/get_tag_histories_by_tag_id',
    },
    {
      name: 'テキスト', key: 'text', textKey: 'text', timeKey: 'related_time', fixed: {},
      element: '.text_content', historiesLabel: /^\s*テキスト履歴\s*$/, editLabel: MENU.editText,
      addPath: '/api/add_text', updatePath: '/api/update_text', historiesPath: '/api/get_text_histories_by_text_id',
    },
    {
      name: '通知', key: 'notification', textKey: 'content', timeKey: 'notification_time', fixed: { is_notificated: true },
      element: '.notification_content', historiesLabel: /^\s*通知履歴\s*$/, editLabel: MENU.editNotification,
      addPath: '/api/add_gkill_notification', updatePath: '/api/update_gkill_notification',
      historiesPath: '/api/get_gkill_notification_histories_by_notification_id',
    },
  ]
  for (const { name, key, textKey, timeKey, fixed, element, historiesLabel, editLabel, addPath, updatePath, historiesPath } of attachedCases) {
    test(`記録に付けた${name}の古いバージョンを開いて保存すると、元に戻る`, async ({ page }) => {
      const kmemoID = randomUUID()
      const id = randomUUID()
      // 本文と付けたものの名前は分ける。同じ文字列を含むと、本文の代わりにサイドバーのタグを押してしまう
      const body = makeUniqueLabel(`target_of_${key}`)
      const label = makeUniqueLabel(`restore_${key}`)
      await addVersions(page, 'kmemo', kmemoID, [{ content: body, related_time: firstTime }])
      const versions = [firstTime, firstTime, lastTime].map((time, index) => (
        { ...fixed, target_id: kmemoID, [textKey]: `${label}_v${index + 1}`, [timeKey]: time }))
      await addVersions(page, key, id, versions, { addPath, updatePath })

      await navigateToRykv(page)
      await searchByKeyword(page, body)
      await searchFromSidebar(page)
      const pane = await openKyouDetailPane(page, await waitForKyouByText(page, body))
      const attached = pane.locator(element).filter({ hasText: `${label}_v3` }).first()
      await expect(attached, `記録に付けた${name}が出ない`).toBeVisible({ timeout: 30000 })
      await clickContextMenuItemOn(page, attached, historiesLabel)

      const savedAfter = Date.now()
      await restoreFromHistoryRow(page, page.locator('.gkill-floating-dialog').last(), `${label}_v1`, editLabel)

      const result = await callApi(page, historiesPath, { id })
      expectRestored(result[`${key}_histories`] as Array<Version>, versions[0], timeKey, savedAfter)
    })
  }
})
