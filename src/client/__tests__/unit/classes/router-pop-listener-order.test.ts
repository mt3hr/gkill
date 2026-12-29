/**
 * ダイアログの履歴の popstate リスナーが、vue-router より先に登録されること。
 *
 * ブラウザは window に直接届くイベントのリスナーを、capture の指定に関係なく登録した順に呼ぶ。
 * vue-router が先だと、列の読み込み中に1枚閉じただけで残りのダイアログまで閉じる。
 * jsdom は capture のリスナーを先に呼ぶので、呼ばれる順番ではなく登録の順番を見る
 * （実際のブラウザでの動きは e2e/rudbeckia.spec.ts の「読み込み中に…で閉じると、1枚だけ閉じる」）。
 */
import { describe, expect, test, vi } from 'vitest'

describe('popstate リスナーの登録の順番', () => {
  test('ダイアログの履歴の処理が vue-router より先に登録される', async () => {
    const registered: Array<string> = []
    const add_event_listener = vi.spyOn(window, 'addEventListener').mockImplementation((type, _listener, options) => {
      if (type !== 'popstate') return
      // capture を指定するのはダイアログの履歴の処理だけ。vue-router は指定しない
      registered.push(typeof options === 'object' && options.capture === true ? 'dialog-history' : 'vue-router')
    })
    try {
      await import('@/router')
      expect(registered).toEqual(['dialog-history', 'vue-router'])
    } finally {
      add_event_listener.mockRestore()
    }
  })
})
