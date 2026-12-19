/**
 * 集計ビューの編集画面の選択肢（classes/dnote/pulldown-menu/*.ts）が、言語を切り替えたあとにその言語で出ること。
 *
 * アプリは日本語で起動してから利用者の言語へ切り替える（i18n.ts の set_locale）。選択肢を読み込んだ時点で訳した配列にしていたころは、
 * どの言語でも「集計対象」「条件」「集計キー」などの選択肢が日本語のまま出ていた（マニュアルを英語で撮って見つかった）。
 * 画面切替メニュー（gkill-page-list.ts）と同じく computed にして、いまの言語で取得し直す。
 */
import { afterEach, describe, expect, test } from 'vitest'
import type { ComputedRef } from 'vue'
import { set_locale } from '@/i18n'
import type DnoteSelectItem from '@/classes/dnote/dnote-select-item'
import en from '../../../../locales/en.json'
import aggregate_target_menu_items from '@/classes/dnote/pulldown-menu/aggregate-target-menu-items'
import correlation_method_menu_items from '@/classes/dnote/pulldown-menu/correlation-method-menu-items'
import kyou_getter_menu_items from '@/classes/dnote/pulldown-menu/kyou-getter-menu-items'
import list_sort_order_menu_items from '@/classes/dnote/pulldown-menu/list-sort-order-menu-items'
import list_sort_target_menu_items from '@/classes/dnote/pulldown-menu/list-sort-target-menu-items'
import predicate_menu_items from '@/classes/dnote/pulldown-menu/predicate-menu-items'
import rep_type_menu_items from '@/classes/dnote/pulldown-menu/rep-type-menu-items'
import timeis_span_policy_menu_items from '@/classes/dnote/pulldown-menu/timeis-span-policy-menu-items'
import trend_chart_type_menu_items from '@/classes/dnote/pulldown-menu/trend-chart-type-menu-items'
import trend_granularity_menu_items from '@/classes/dnote/pulldown-menu/trend-granularity-menu-items'

const MENUS: Array<[string, ComputedRef<Array<DnoteSelectItem>>]> = [
  ['aggregate-target', aggregate_target_menu_items],
  ['correlation-method', correlation_method_menu_items],
  ['kyou-getter', kyou_getter_menu_items],
  ['list-sort-order', list_sort_order_menu_items],
  ['list-sort-target', list_sort_target_menu_items],
  ['predicate', predicate_menu_items],
  ['rep-type', rep_type_menu_items],
  ['timeis-span-policy', timeis_span_policy_menu_items],
  ['trend-chart-type', trend_chart_type_menu_items],
  ['trend-granularity', trend_granularity_menu_items],
]
const EN_LABELS = new Set(Object.values(en))
// 相関の方法は人名（Pearson / Spearman）で、どの言語でも同じ文字
const SAME_IN_ALL_LANGUAGES = new Set(['correlation-method'])

describe('集計ビューの選択肢は、いまの言語で出る', () => {
  afterEach(async () => {
    await set_locale('ja')
  })

  test.each(MENUS)('%s: 英語へ切り替えると英語の文字になり、保存する値は変わらない', async (name, menu) => {
    await set_locale('ja')
    const ja_items = menu.value.map((item) => ({ ...item }))
    await set_locale('en')
    const en_items = menu.value
    expect(en_items.map((item) => item.value)).toEqual(ja_items.map((item) => item.value))
    for (const item of en_items) expect(EN_LABELS.has(item.label)).toBe(true)
    if (!SAME_IN_ALL_LANGUAGES.has(name)) {
      expect(en_items.map((item) => item.label)).not.toEqual(ja_items.map((item) => item.label))
    }
  })
})
