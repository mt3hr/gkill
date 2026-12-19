// ホストから VM の中の入力エージェント（vm/agent.ps1）との通信と、台本から使う入力の道具（input）。
// 入力エージェントとは TCP で 1行1件の JSON をやり取りする（要求1つに応答1つ、順番どおり）。
import net from 'node:net'
import { elementCenterOnScreen, mousePath, rectCenter } from './motion.mjs'
import { waitFor } from './vbox.mjs'

export async function connectAgent({ host = '127.0.0.1', port, timeoutMs = 30000 }) {
    const socket = await new Promise((resolve, reject) => {
        const s = net.connect({ host, port })
        s.setTimeout(timeoutMs)
        s.once('connect', () => resolve(s))
        s.once('error', reject)
        s.once('timeout', () => reject(new Error('入力エージェントへの接続が時間切れになりました')))
    })
    socket.setEncoding('utf8')
    let buffer = ''
    const waiting = []
    socket.on('data', (chunk) => {
        buffer += chunk
        let index
        while ((index = buffer.indexOf('\n')) >= 0) {
            const line = buffer.slice(0, index).trim()
            buffer = buffer.slice(index + 1)
            if (line === '') continue
            const next = waiting.shift()
            if (next) next.resolve(line)
        }
    })
    socket.on('error', (e) => { for (const w of waiting.splice(0)) w.reject(e) })
    socket.on('close', () => { for (const w of waiting.splice(0)) w.reject(new Error('入力エージェントとの接続が切れました')) })
    return {
        // timeoutMs を過ぎても応答が無ければ接続を切って投げる。VM の中の Windows が固まると応答は二度と来ないので、
        // 待ち続けない（Hyper-V の上の VirtualBox で、撮影の途中に固まって何十分も待ち続けたことがあった）。
        // 大きなファイルを扱う命令（fetch・record_stop）は呼ぶ側が長めに渡す
        async request(op, args = {}, { timeoutMs = 120000 } = {}) {
            const line = await new Promise((resolve, reject) => {
                const timer = setTimeout(() => {
                    reject(new Error(`入力エージェントの ${op} が ${Math.round(timeoutMs / 1000)} 秒たっても応答しません（VM の中の Windows が固まっていないか確かめてください）`))
                    socket.destroy()
                }, timeoutMs)
                waiting.push({
                    resolve: (value) => { clearTimeout(timer); resolve(value) },
                    reject: (e) => { clearTimeout(timer); reject(e) },
                })
                socket.write(JSON.stringify({ op, ...args }) + '\n')
            })
            const res = JSON.parse(line)
            if (!res.ok) throw new Error(`入力エージェントの ${op} が失敗しました: ${res.error}`)
            return res
        },
        close() {
            socket.end()
        },
    }
}

// 入力エージェントが応答するまで待つ（VM の起動とサインインを含む）
export async function waitForAgent({ port, timeoutMs = 600000 }) {
    return waitFor(async () => {
        const agent = await connectAgent({ port, timeoutMs: 5000 })
        try {
            const res = await agent.request('ping', {}, { timeoutMs: 10000 })
            return { agent, info: res }
        } catch (e) {
            agent.close()
            throw e
        }
    }, { timeoutMs, intervalMs: 3000, what: '入力エージェント（agent.ps1）の応答' })
}

// 台本から使う入力の道具。位置は Playwright の要素・UI Automation の名前・画面座標のどれでも渡せる
export function createInput(agent, { getPage }) {
    async function position() {
        const res = await agent.request('cursor')
        return { x: res.x, y: res.y }
    }
    async function moveTo(point) {
        const path = mousePath(await position(), point)
        await agent.request('path', { points: path.points, stepMs: path.stepMs })
    }
    async function pointOf(target) {
        if ('x' in target && 'y' in target && typeof target.x === 'number') return target
        if (target.uia) return rectCenter(await agent.request('uia_find', target.uia))
        // Playwright の Locator
        await target.scrollIntoViewIfNeeded()
        const box = await target.boundingBox()
        const viewport = await agent.request('edge_viewport')
        const dpr = await getPage().evaluate(() => window.devicePixelRatio)
        return elementCenterOnScreen(box, viewport, dpr)
    }
    return {
        position,
        moveTo,
        pointOf,
        async hover(target) {
            await moveTo(await pointOf(target))
        },
        async click(target, { button = 'left', count = 1 } = {}) {
            await moveTo(await pointOf(target))
            await agent.request('click', { button, count })
        },
        async type(text, { intervalMs = 60 } = {}) {
            await agent.request('type', { text, intervalMs })
        },
        async key(...keys) {
            await agent.request('key', { keys })
        },
        async wheel(delta) {
            await agent.request('wheel', { delta })
        },
    }
}
