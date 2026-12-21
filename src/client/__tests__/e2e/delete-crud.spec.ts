import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv, navigateToMi,
  makeUniqueLabel, confirmDelete, clickDialogButton,
  clickContextMenuItem, clickContextMenuItemOn, waitForKyouByText, waitForAttachedTag, waitForAttachedText, openKyouDetailPane, waitForKyouRowByRepName, searchByKeyword,
  expectPageToContainText, expectPageNotToContainText,
  MENU, SAVE_BUTTON,
} from './crud-helpers'

/**
 * コンテキストメニューからの削除フロー。
 *
 * 以前は削除ヘルパが「レコードが見つからなければ false を返す」設計で、
 * 呼び出し側も `if (deleted) { ... }` としていたため、削除が動かなくても
 * テストは成功していた。ここでは削除できることを前提にし、
 * 削除後に一覧から消えるところまで確認する。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

/** 指定テキストの要素を右クリックして削除する。見つからなければ失敗する。 */
async function deleteViaContextMenu(page: Page, textToFind: string): Promise<void> {
  const record = await waitForKyouByText(page, textToFind)
  await record.click({ button: 'right', force: true })
  await clickContextMenuItem(page, MENU.delete)
  await confirmDelete(page)
}

test.describe('GUI Delete Flows', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  // rykv 上で本文/タイトルから特定できるデータ型は、
  // 作成 → 一覧に出る → 削除 → 一覧から消える、を通しで確認する。
  const rykvCases = [
    { name: 'kmemo', prefix: 'kmemo_delete', kftl: (l: string) => l },
    { name: 'nlog', prefix: 'nlog_del_shop', kftl: (l: string) => `ーん\n${l}\nテスト品目\n100` },
    { name: 'urlog', prefix: 'urlog_del', kftl: (l: string) => `ーう\nhttps://example.com/${l}\n${l}` },
    { name: 'timeis', prefix: 'timeis_del', kftl: (l: string) => `ーた\n${l}` },
  ]

  for (const testCase of rykvCases) {
    test(`${testCase.name} をコンテキストメニューから削除すると一覧から消える`, async ({ page }) => {
      const label = makeUniqueLabel(testCase.prefix)
      await submitKftlText(page, testCase.kftl(label))
      await navigateToRykv(page)

      await expectPageToContainText(page, label)
      await deleteViaContextMenu(page, label)

      await navigateToRykv(page)
      await expectPageNotToContainText(page, label)
    })
  }

  // 元のメモを消すと、付けたタグとテキストも消える。消す前に、確認画面で分かること
  test('削除の確認画面に、いっしょに消えるものと、元に戻せないことが出る', async ({ page }) => {
    const label = makeUniqueLabel('delete_targets')
    // 確認画面は長い名前を途中で切るので、切られない長さにする
    const tag = makeUniqueLabel('g')
    const text = makeUniqueLabel('t')
    await submitKftlText(page, `。${tag}\nーー\n${text}\nーー\n${label}`)
    await navigateToRykv(page)

    const record = await waitForKyouByText(page, label)
    await record.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.delete)

    const targets = page.locator('.confirm_delete_kyou_targets')
    await expect(targets).toContainText('いっしょに消えるもの')
    await expect(targets).toContainText(tag)
    await expect(targets).toContainText(text)
    await expect(targets).toContainText('画面からは元に戻せません')

    // 完了の通知は数秒で消えるので、押す前から待つ
    const deleted_message = page.getByText('削除しました').first().waitFor({ timeout: 30000 })
    await confirmDelete(page)
    await deleted_message
  })

  test('Mi をコンテキストメニューから削除するとMi画面から消える', async ({ page }) => {
    const label = makeUniqueLabel('mi_delete')
    await submitKftlText(page, `ーみ\n${label}`)
    await navigateToMi(page)

    await expectPageToContainText(page, label)
    await deleteViaContextMenu(page, label)

    await navigateToMi(page)
    await expectPageNotToContainText(page, label)
  })

  test('記録に付けたタグを削除すると表示から消える', async ({ page }) => {
    const label = makeUniqueLabel('tag_del_record')
    const tagName = makeUniqueLabel('deltag')
    await submitKftlText(page, `。${tagName}\n${label}`)
    await navigateToRykv(page)

    // タグ名は rykv サイドバーの絞り込みツリーにも出るので、
    // 一覧に描画されたタグ（.tag_wrap）を取得する
    const tag = await waitForAttachedTag(page, tagName)
    await tag.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.deleteTag)
    await confirmDelete(page)

    await navigateToRykv(page)
    await expect(page.locator('.tag_wrap').filter({ hasText: tagName }), 'タグが消えていない')
      .toHaveCount(0, { timeout: 30000 })
    // タグを消しても記録自体は残る
    await expectPageToContainText(page, label)
  })

  // 項番54: Text削除 (元NG→修正済み回帰テスト)
  //
  // 記録に付いたテキストは一覧には描画されない
  // （kyou-list-view.vue が :show_attached_texts="false" を渡している）。
  // 出るのは rykv の Kyou詳細ペインだけなので、そこを経由して操作する。
  test('記録に付けたテキストを削除すると詳細ペインから消える', async ({ page }) => {
    const label = makeUniqueLabel('text_del_record')
    const textBody = makeUniqueLabel('deltext')

    // KFTL の「、、」は以降の行をすべてテキスト本文として取り込むため
    // (kftl-text-statement-line.ts)、記録＋テキストを別々に作れない。
    // 記録を作ってから、コンテキストメニューでテキストを付ける。
    await submitKftlText(page, label)
    await navigateToRykv(page)

    const record = await waitForKyouByText(page, label)
    await record.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.addText)

    const addDialog = page.locator('.gkill-floating-dialog, .v-dialog').first()
    await expect(addDialog, 'テキスト追加ダイアログが開かない').toBeVisible({ timeout: 15000 })
    const textField = addDialog.locator('textarea, input[type="text"]').first()
    await expect(textField).toBeVisible({ timeout: 15000 })
    await textField.fill(textBody)
    await clickDialogButton(page, SAVE_BUTTON)

    await navigateToRykv(page)
    let pane = await openKyouDetailPane(page, await waitForKyouByText(page, label))

    const text = await waitForAttachedText(pane, textBody)
    await text.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.deleteText)
    await confirmDelete(page)

    await navigateToRykv(page)
    pane = await openKyouDetailPane(page, await waitForKyouByText(page, label))
    await expect(pane.locator('.text_content').filter({ hasText: textBody }), 'テキストが消えていない')
      .toHaveCount(0, { timeout: 30000 })
    // テキストを消しても記録自体は残る
    await expectPageToContainText(page, label)
  })

  // リポストは元の記録と同じ本文で表示されるため、本文だけでは元記録と区別できない。
  // 本文で行を選んで削除すると元記録のほうを消してしまい、ターゲットを失った
  // リポストも一覧から消えて件数が 0 になる。
  // リポジトリ名（ReKyou）と本文の両方で行を特定する。
  test('リポストを作って削除しても元の記録は残る', async ({ page }) => {
    const label = makeUniqueLabel('rekyou_test')
    await submitKftlText(page, label)
    await navigateToRykv(page)

    // リポストはコンテキストメニュー → 確認ダイアログの「リポスト」で確定する
    // (confirm-re-kyou-view.vue)
    const record = await waitForKyouByText(page, label)
    await record.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.rekyou)
    await clickDialogButton(page, MENU.rekyou)

    // 一覧は仮想スクロールで数件しか描画せず、並列に走る他テストの記録に
    // 押し出されるので、この本文で絞ってから件数を見る。
    //
    // リポストは元の記録を入れ子で描画する（re-kyou-view.vue が
    // <KyouView :show_rep_name="true"> で元Kyouを中に出す）ため、
    // `.kyou_rep_name` の総数は「元の記録 / リポスト / リポスト内の元の記録」で3になる。
    // 総数で数えると読み違えるので、リポジトリ名で絞って数える。
    await navigateToRykv(page)
    await searchByKeyword(page, label)
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*ReKyou\s*$/ }), 'リポストが作られていない')
      .toHaveCount(1, { timeout: 30000 })

    // リポストだけを削除する
    // 検索でこの本文だけに絞ってあるので、ReKyou の行はこの1件だけ
    // 行はリポストの中身を読み終える前から見えるので、メニューが出るまで右クリックをやり直す
    const rekyouRow = await waitForKyouRowByRepName(page, 'ReKyou')
    await clickContextMenuItemOn(page, rekyouRow, MENU.delete)
    await confirmDelete(page)

    // 元の記録（Kmemo）だけが残る
    await navigateToRykv(page)
    await searchByKeyword(page, label)
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*ReKyou\s*$/ }), 'リポストが消えていない')
      .toHaveCount(0, { timeout: 30000 })
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*Kmemo\s*$/ }), '元の記録まで消えている')
      .toHaveCount(1, { timeout: 30000 })
  })

  // 記録を消すと、それを参照しているリポストも一緒に消える（連鎖削除。サーバの /api/delete_kyou_cascade が
  // 1つのトランザクションで消す。MCP の gkill_delete_kyou も同じ実装。ADR-0636）。
  // 元の記録が消えたのにリポストだけが残ると、参照先の無いリポストになる。
  test('リポストされた記録を削除するとリポストも一緒に消える', async ({ page }) => {
    const label = makeUniqueLabel('rekyou_cascade')
    await submitKftlText(page, label)
    await navigateToRykv(page)

    const record = await waitForKyouByText(page, label)
    await record.click({ button: 'right', force: true })
    await clickContextMenuItem(page, MENU.rekyou)
    await clickDialogButton(page, MENU.rekyou)

    await navigateToRykv(page)
    await searchByKeyword(page, label)
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*ReKyou\s*$/ }), 'リポストが作られていない')
      .toHaveCount(1, { timeout: 30000 })

    // 元の記録（Kmemo）を削除する。リポストは新しいので一覧の上に出て、中に元の記録を入れ子で描画する。
    // 入れ子の側のメニューはリポストのものなので、そこを右クリックするとリポストだけが消える。
    // 本文でもリポジトリ名でも、先頭一致は入れ子を読み終えたかどうかで入れ子の側に当たったり当たらなかったりする。
    // そこで一覧の行（kyou-list-view.vue の .kyou_in_list）のうち、Kmemo を持ち ReKyou を持たない行を選ぶ。
    // リポストの行は入れ子を読む前は ReKyou だけ、読んだ後は両方を持つので、どちらの時点でも外れる
    const originalRow = page.locator('.kyou_in_list')
      .filter({ has: page.locator('.kyou_rep_name', { hasText: /^\s*Kmemo\s*$/ }) })
      .filter({ hasNot: page.locator('.kyou_rep_name', { hasText: /^\s*ReKyou\s*$/ }) })
      .first()
    const originalRepName = originalRow.locator('.kyou_rep_name')
    await expect(originalRepName, '元の記録の行が見つからない').toBeVisible({ timeout: 30000 })
    await clickContextMenuItemOn(page, originalRepName, MENU.delete)
    await confirmDelete(page)

    // 元の記録もリポストも残らない
    await navigateToRykv(page)
    await searchByKeyword(page, label)
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*ReKyou\s*$/ }), 'リポストが残っている（連鎖していない）')
      .toHaveCount(0, { timeout: 30000 })
    await expect(page.locator('.kyou_rep_name').filter({ hasText: /^\s*Kmemo\s*$/ }), '元の記録が消えていない')
      .toHaveCount(0, { timeout: 30000 })
  })
})
