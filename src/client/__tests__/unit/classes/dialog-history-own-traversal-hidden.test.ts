/**
 * ダイアログ履歴の「自前の巻き戻し」が発火させた popstate を、後続のリスナー
 * （vue-router・Vuetify のオーバーレイ）に見せないこと。
 *
 * 見せていた頃は、打刻メモ帳ダイアログの中で打刻を終了すると打刻メモ帳ごと閉じた。
 * 終了ダイアログは閉じる途中（go(-1) の発火前）に一覧の再取得で unmount され、
 * 発火した popstate は「自前の巻き戻し」として無視されるが後続のリスナーには届いていた。
 * vue-router は同じルートへの戻るとして遷移し、読み込み中のオーバーレイの
 * closeOnBack がそれを中止し、vue-router が取り消しの go(-1) を出して
 * 残っていた打刻メモ帳を閉じていた。
 *
 * ここでは history を毎回同じ動作をするテスト用の実装に差し替え、vue-router の代わりに
 * 後から登録した（＝キャプチャでない）popstate リスナーが呼ばれないことを見る。
 */
import { afterAll, beforeAll, describe, expect, test, vi } from 'vitest'
import { createApp, defineComponent, nextTick, ref, type App, type Ref } from 'vue'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'

// ── history のテスト用の実装（URL を変えない pushState と、非同期に popstate を出す go だけ） ──
let entries: Array<unknown> = [null]
let index = 0
const go_calls: Array<number> = []
// 差し替える前の実装。テストの中で URL を変えるのに使う
const original_replace_state = window.history.replaceState.bind(window.history)

beforeAll(() => {
  Object.defineProperty(window.history, 'state', { configurable: true, get: () => entries[index] })
  vi.spyOn(window.history, 'pushState').mockImplementation((state: unknown) => {
    entries = entries.slice(0, index + 1)
    entries.push(state)
    index = entries.length - 1
  })
  vi.spyOn(window.history, 'replaceState').mockImplementation((state: unknown) => {
    entries[index] = state
  })
  vi.spyOn(window.history, 'go').mockImplementation((delta?: number) => {
    go_calls.push(delta ?? 0)
    setTimeout(() => {
      index = Math.max(0, Math.min(entries.length - 1, index + (delta ?? 0)))
      window.dispatchEvent(new PopStateEvent('popstate', { state: entries[index] }))
    }, 0)
  })
})

afterAll(() => {
  vi.restoreAllMocks()
})

/** setTimeout(0) で積む pushState と、go の popstate と、post flush の watcher を最後まで実行する */
async function settle(): Promise<void> {
  for (let i = 0; i < 4; i++) {
    await new Promise((resolve) => setTimeout(resolve, 0))
    await nextTick()
  }
}

function mount_dialog(): { open: Ref<boolean>, app: App } {
  const open = ref(false)
  const app = createApp(defineComponent({
    setup() {
      useDialogHistoryStack(open)
      return () => null
    },
  }))
  app.mount(document.createElement('div'))
  return { open, app }
}

describe('ダイアログ履歴の自前の巻き戻しは後続のリスナーに見せない', () => {
  test('閉じる途中に unmount された子ダイアログの巻き戻しで、親ダイアログが閉じない', async () => {
    const outer = mount_dialog() // 打刻メモ帳
    outer.open.value = true
    await settle()
    const inner = mount_dialog() // 打刻の終了ダイアログ
    inner.open.value = true
    await settle()
    expect(index).toBe(2)

    // vue-router の代わり。キャプチャで登録しているダイアログ履歴より後に呼ばれる
    const router_listener = vi.fn()
    window.addEventListener('popstate', router_listener)
    try {
      go_calls.length = 0
      // 保存の成功で閉じる → 同じ tick のうちに一覧の再取得で unmount される
      void close_dialog_via_history(inner.open)
      inner.app.unmount()
      await settle()

      expect(go_calls).toEqual([-1]) // 巻き戻しは1回だけ
      expect(router_listener).not.toHaveBeenCalled()
      expect(outer.open.value).toBe(true)
      expect(index).toBe(1)
    } finally {
      window.removeEventListener('popstate', router_listener)
      outer.app.unmount()
      await settle()
    }
  })

  test('ダイアログを閉じる戻るは後続のリスナーに見せず、別の画面まで戻ったときは見せる', async () => {
    const page_href = window.location.href
    const router_listener = vi.fn()
    window.addEventListener('popstate', router_listener)
    const same_page = mount_dialog()
    const other_page = mount_dialog()
    try {
      same_page.open.value = true
      await settle()
      window.history.go(-1)
      await settle()
      expect(same_page.open.value).toBe(false)
      expect(router_listener).not.toHaveBeenCalled()

      // 履歴の長押しなどで、ダイアログの下の画面より前まで一度に戻った
      other_page.open.value = true
      await settle()
      original_replace_state(null, '', '/other-page')
      window.history.go(-1)
      await settle()
      expect(other_page.open.value).toBe(false)
      expect(router_listener).toHaveBeenCalledTimes(1)
    } finally {
      original_replace_state(null, '', page_href)
      window.removeEventListener('popstate', router_listener)
      same_page.app.unmount()
      other_page.app.unmount()
      await settle()
    }
  })

  test('ダイアログが無いときの戻るは今までどおり後続のリスナーへ届く', async () => {
    const router_listener = vi.fn()
    window.addEventListener('popstate', router_listener)
    try {
      window.dispatchEvent(new PopStateEvent('popstate', { state: null }))
      expect(router_listener).toHaveBeenCalledTimes(1)
    } finally {
      window.removeEventListener('popstate', router_listener)
    }
  })
})
