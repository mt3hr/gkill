import { expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

/**
 * 出力用のテンプレートに架空の記録を差し込んで開く。サーバの出力 API は使わない。
 *
 * 出力先のサイドバーで条件を変えたときの動きを見るのに使う。E2E は共有のホームを使うので、
 * タスクやタグを本当に作ると、ほかの spec の一覧と件数が変わる。
 */

/** `npm run build_test_server` が作る。起動しているテスト用の exe に入っているものと同じ */
const template_path = join('build', 'export', 'template.html')
const placeholder = '<script type="application/json" id="gkill-export-data">{}</script>'

export const task_rep_name = 'Mi_TestPC_20240101'
const first_day = '2024-01-01T12:00:00+09:00'
const next_month = '2024-02-01T12:00:00+09:00'

/**
 * タスク4件。task-a は TagA、task-b は TagB、ほかはタグなし。
 * task-c だけチェック済み、task-d だけ翌月に作ったもの
 */
export function exported_tasks_payload(screen: 'mi' | 'rykv', overrides: Record<string, unknown> = {}): Record<string, unknown> {
  const tasks = [
    { id: 'a', title: 'task-a', is_checked: false, time: first_day },
    { id: 'b', title: 'task-b', is_checked: false, time: first_day },
    { id: 'c', title: 'task-c', is_checked: true, time: first_day },
    { id: 'd', title: 'task-d', is_checked: false, time: next_month },
  ]
  const times = (time: string) => ({ related_time: time, create_time: time, update_time: time, is_deleted: false })
  const is_mi = screen === 'mi'
  return {
    schema_version: 1,
    screen,
    title: 'E2E の架空の出力',
    locale_name: 'ja',
    with_dnote: false,
    with_map: false,
    with_sidebar: true,
    with_tags: true,
    // 設定画面でツリーを一度も並べていない利用者の設定（サーバは null を返す）
    application_config: {
      tag_struct: null, rep_struct: null, device_struct: null, rep_type_struct: null, mi_board_struct: null,
      mi_default_period: -1, rykv_default_period: -1, dnote_json_data: [], saved_find_query_json_data: null,
    },
    kyous: tasks.map((task) => ({ id: task.id, rep_name: task_rep_name, data_type: 'mi_create', ...times(task.time) })),
    mis: tasks.map((task) => ({
      id: task.id, rep_name: task_rep_name, data_type: 'mi', title: task.title, board_name: 'BoardA', is_checked: task.is_checked,
      limit_time: null, estimate_start_time: null, estimate_end_time: null, ...times(task.time),
    })),
    attached_tags: [
      { id: 't1', target_id: 'a', tag: 'TagA', ...times(first_day) },
      { id: 't2', target_id: 'b', tag: 'TagB', ...times(first_day) },
    ],
    columns: [{
      query: {
        query_id: 'e2e-exported-tasks', for_mi: is_mi, mi_board_name: null, mi_check_state: 'all', mi_sort_type: 'create_time',
        include_create_mi: true, reps: [task_rep_name], rep_types: is_mi ? ['mi'] : null,
        tags: ['TagA', 'TagB', 'no tags'], words: null, not_words: null,
      },
      kyou_refs: tasks.map((task) => ({ id: task.id, data_type: 'mi_create' })),
    }],
    ...overrides,
  }
}

/** 「タグ」を含めずに出力したファイルの中身。記録にも条件にもタグが無い */
export function exported_tasks_payload_without_tags(screen: 'mi' | 'rykv'): Record<string, unknown> {
  const payload = exported_tasks_payload(screen, { with_tags: false, attached_tags: [] })
  const [column] = payload.columns as Array<{ query: Record<string, unknown> }>
  column.query.tags = null
  return payload
}

export interface OpenedExport {
  /** 画面に出ているタスクの題名 */
  titles: () => Promise<Array<string>>
  /** 開いてからここまでに出た例外とコンソールのエラー */
  errors: Array<string>
  close: () => Promise<void>
}

export async function open_exported_html(page: Page, payload: Record<string, unknown>): Promise<OpenedExport> {
  const template = readFileSync(template_path, 'utf-8')
  expect(template, '出力用のテンプレートに差し込み先が無い（npm run build_test_server で作り直す）').toContain(placeholder)
  const embedded = placeholder.replace('{}', () => JSON.stringify(payload).replace(/</g, '\\u003c'))

  // リポジトリの中へ書かない（Vite の依存スキャナが *.html をエントリとして取り込む）
  const saved_dir = mkdtempSync(join(tmpdir(), 'gkill-exported-fixture-'))
  const saved = join(saved_dir, 'gkill_export.html')
  writeFileSync(saved, template.replace(placeholder, () => embedded), 'utf-8')

  const errors: Array<string> = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => errors.push(...[message].filter((m) => m.type() === 'error').map((m) => m.text())))
  await page.goto(pathToFileURL(saved).href, { waitUntil: 'domcontentloaded' })

  return {
    titles: async () => {
      const rows = await page.locator('.kyou_in_list').allInnerTexts()
      return rows.flatMap((text) => text.match(/task-[a-d]/) ?? []).sort()
    },
    errors,
    close: async () => {
      // 開いたままだとファイルを使用中のままになるので、先に解放してから消す
      await page.goto('about:blank')
      rmSync(saved_dir, { recursive: true, force: true })
    },
  }
}

/** サイドバーのツリーの、その名前の項目のチェックボックス */
export function tree_checkbox(page: Page, name: string): Locator {
  return page.locator('tr.foldable_struct_item').filter({ hasText: new RegExp(`^\\s*${name}\\s*$`) })
    .locator('input.checkbox_in_foldable_struct').first()
}

/** サイドバーの節の見出しのチェックボックス */
export function section_checkbox(page: Page, label: string): Locator {
  return page.getByRole('checkbox', { name: label, exact: true })
}

/** 期間を task-d だけが入る範囲にする。片方の日付だけだと、その1日だけの期間になる */
export async function set_period_to_next_month(page: Page): Promise<void> {
  await section_checkbox(page, '期間').click()
  await page.locator('.calendar_query_start_date_field input').fill('2024-01-15')
  await page.locator('.calendar_query_end_date_field input').fill('2024-02-15')
}
