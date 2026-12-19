import { beforeEach, describe, expect, test, vi } from 'vitest'

/**
 * Kyou.reload() が最新版からコピーするメタ情報の回帰テスト。
 *
 * 関連日時（related_time）と記録保管場所（rep_name）は、一時期 reload() でコピーしていなかった。
 * メモ等の関連日時を編集して保存しても、取得し直した行の日時は編集前のまま残る（エラーも警告も出ない）。
 *
 * ただし打刻と Mi は1件の記録が種類（開始・終了など）ごとに別の行になり、行ごとに関連日時が違う。
 * /api/get_kyou の履歴は打刻なら timeis_start の行しか返さないので、無条件にコピーすると
 * 終了の行（timeis_end）が開始時刻に変わってしまう。コピーするのは「最新版がこの行と同じ種類」のときだけ。
 */

// GkillAPI はシングルトンで import しただけで副作用が走るためモジュールごと差し替える
const mockApi: Record<string, ReturnType<typeof vi.fn>> = {}

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_gkill_api: () => mockApi,
    get_instance: () => mockApi,
  },
}))

const old_time = new Date('2026-01-01T09:00:00.000+09:00')
const new_time = new Date('2026-01-02T10:00:00.000+09:00')

async function make_kyou(data_type: string) {
  const { Kyou } = await import('@/classes/datas/kyou')
  const kyou = new Kyou()
  kyou.id = 'kyou-1'
  kyou.data_type = data_type
  kyou.related_time = old_time
  kyou.rep_name = 'RepA'
  return kyou
}

async function make_latest(data_type: string) {
  const { Kyou } = await import('@/classes/datas/kyou')
  const latest = new Kyou()
  latest.id = 'kyou-1'
  latest.data_type = data_type
  latest.related_time = new_time
  latest.rep_name = 'RepB'
  latest.update_time = new_time
  return latest
}

describe('Kyou.reload が最新版からコピーするメタ情報', () => {
  beforeEach(() => {
    for (const key of Object.keys(mockApi)) {
      delete mockApi[key]
    }
  })

  test('同じ種類の行なら関連日時と記録保管場所を最新版へ更新する', async () => {
    const kyou = await make_kyou('kmemo')
    mockApi.get_kyou = vi.fn().mockResolvedValue({ errors: [], kyou_histories: [await make_latest('kmemo')] })

    const errors = await kyou.reload(true)

    expect(errors).toEqual([])
    expect(kyou.related_time.getTime()).toBe(new_time.getTime())
    expect(kyou.rep_name).toBe('RepB')
  })

  test('打刻の終了の行は、履歴が開始の行なら関連日時（終了時刻）を書き換えない', async () => {
    const kyou = await make_kyou('timeis_end')
    mockApi.get_kyou = vi.fn().mockResolvedValue({ errors: [], kyou_histories: [await make_latest('timeis_start')] })

    await kyou.reload(true)

    expect(kyou.related_time.getTime()).toBe(old_time.getTime())
    expect(kyou.rep_name).toBe('RepB')
  })

  test('取得に失敗したら何も書き換えない', async () => {
    const kyou = await make_kyou('kmemo')
    mockApi.get_kyou = vi.fn().mockResolvedValue({ errors: [{ error_code: 'ERR000001', error_message: 'x' }], kyou_histories: [] })

    const errors = await kyou.reload(true)

    expect(errors.length).toBe(1)
    expect(kyou.related_time.getTime()).toBe(old_time.getTime())
    expect(kyou.rep_name).toBe('RepA')
  })
})
