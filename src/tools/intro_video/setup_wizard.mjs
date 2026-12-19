// インストーラーの「追加ツール」のページ（ADR-1006）から「インストール準備完了」までを進める。1本目と3本目の台本が使う。
//
// このページは、種類（または AI 連携）の次に出る（意味検索のモデルはいつも並ぶので、ffmpeg が入っている PC でも出る）。
// 出ないバージョン（v1.1.14 までのリリース）でも止まらないように、ページの見出しと「インストール」のボタンの先に出たほうを見て決める。
// 動画では何も選ばない（選ぶと百 MB 級のダウンロードを撮ることになり、撮る日の回線で長さが変わる）。
import { waitFor } from './vbox.mjs'

// ページを見せておく時間（仕様値）。何が選べるかを読める長さ
export const TOOLS_PAGE_MS = 2500

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

// targets（名前 → UI Automation の要素の指定）のうち、先に見つかったものの名前を返す
async function waitForFirst(ctx, targets, { timeoutMs, intervalMs = 500, what }) {
    return waitFor(async () => {
        for (const [name, target] of Object.entries(targets)) {
            try {
                await ctx.agent.request('uia_find', target)
                return name
            } catch {
                // まだ出ていない（uia_find は見つからないと投げる）
            }
        }
        return null
    }, { timeoutMs, intervalMs, what })
}

// 前のページの「次へ」を押した後に呼ぶ。「インストール」のボタンが出たところで、その要素の指定を返す。
// labels は台本の言語ごとの文言（setupWindow・setupToolsPage・setupNext・setupInstall）
export async function passToolsPage(ctx, labels, { factor, timeoutMs = 120000, showMs = TOOLS_PAGE_MS } = {}) {
    const install = { windowMatch: labels.setupWindow, name: labels.setupInstall }
    const tools = { windowMatch: labels.setupWindow, nameMatch: labels.setupToolsPage }
    // 入っているものを調べるので、出るまで数秒かかることがある
    const first = await ctx.fastForward(factor, () => waitForFirst(ctx, { tools, install }, { timeoutMs, what: '「追加ツール」のページか「インストール」のボタン' }))
    if (first === 'tools') {
        await sleep(showMs)
        await ctx.input.click({ uia: { windowMatch: labels.setupWindow, name: labels.setupNext } })
        await ctx.fastForward(factor, () => waitForFirst(ctx, { install }, { timeoutMs: 30000, what: '「インストール」のボタン' }))
    }
    return install
}
