// ステップ1の試し撮り。VM の Edge に試しのページを出し、本物のマウスでボタンを押し、文字を打つ。
// 座標の換算（Edge の描画領域 + 要素の矩形）と入力エージェントが正しく動くかを、ページの中の状態で確かめる。
const PAGE = `<!doctype html>
<html lang="ja"><meta charset="utf-8"><title>gkill intro video smoke</title>
<body style="font: 32px sans-serif; padding: 120px">
  <p>試し撮り（ステップ1）</p>
  <button id="record" style="font-size: 32px; padding: 16px 32px" onclick="window.clicked = (window.clicked ?? 0) + 1">記録する</button>
  <p><input id="memo" style="font-size: 32px; width: 640px" aria-label="メモ"></p>
</body></html>`

export const take = {
    id: 'smoke',
    snapshot: 'clean',
    async prepare(ctx) {
        await ctx.agent.request('start_edge', { url: 'about:blank' })
        const { page } = await ctx.connectBrowser()
        await page.setContent(PAGE)
    },
    scenes: [
        {
            id: 'smoke_click',
            holdMs: 2000,
            async act({ page, input }) {
                await input.click(page.getByRole('button', { name: '記録する' }))
                const clicked = await page.evaluate(() => window.clicked ?? 0)
                if (clicked !== 1) throw new Error(`ボタンが押されていません（clicked=${clicked}）`)
            },
        },
        {
            id: 'smoke_type',
            holdMs: 2000,
            async act({ page, input }) {
                const memo = page.getByRole('textbox', { name: 'メモ' })
                await input.click(memo)
                await input.type('じーきる gkill')
                const value = await memo.inputValue()
                if (value !== 'じーきる gkill') throw new Error(`入力が届いていません（value=${value}）`)
            },
        },
    ],
}
