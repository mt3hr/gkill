// 入力エージェント（VM の中の agent.ps1）へ送るマウスの動きと、画面座標の計算（純粋関数）。
// マウスの軌跡はホストで計算して点の列で送る（VM の中の PowerShell には点を順に置くことだけをさせる）。

// 速度を始めと終わりで遅くする（人の手の動きに近づける）
export function easeInOut(t) {
    return t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2
}

// from から to へ動く点の列。動く時間は距離に比例させ、短すぎ・長すぎを切る（値は見た目で決めたデフォルト値）
export function mousePath(from, to, { pixelsPerSecond = 900, minMs = 250, maxMs = 1200, stepMs = 10 } = {}) {
    const distance = Math.hypot(to.x - from.x, to.y - from.y)
    if (distance === 0) return { points: [[Math.round(to.x), Math.round(to.y)]], stepMs, durationMs: 0 }
    const durationMs = Math.min(maxMs, Math.max(minMs, (distance / pixelsPerSecond) * 1000))
    const steps = Math.max(1, Math.round(durationMs / stepMs))
    const points = []
    for (let i = 1; i <= steps; i++) {
        const e = easeInOut(i / steps)
        points.push([Math.round(from.x + (to.x - from.x) * e), Math.round(from.y + (to.y - from.y) * e)])
    }
    return { points, stepMs, durationMs }
}

// ページの中の要素の矩形（CSS px。Playwright の boundingBox）を画面座標の中心点にする。
// viewport は Edge の描画領域の画面上の矩形（物理 px。agent.ps1 の edge_viewport）、dpr は devicePixelRatio
export function elementCenterOnScreen(box, viewport, dpr = 1) {
    if (!box || box.width <= 0 || box.height <= 0) throw new Error('要素が画面に出ていません（大きさが 0）')
    const x = viewport.left + (box.x + box.width / 2) * dpr
    const y = viewport.top + (box.y + box.height / 2) * dpr
    if (x < viewport.left || x >= viewport.right || y < viewport.top || y >= viewport.bottom) {
        throw new Error(`要素の中心が描画領域の外にあります: (${Math.round(x)}, ${Math.round(y)})`)
    }
    return { x: Math.round(x), y: Math.round(y) }
}

// 画面上の矩形（UI Automation の BoundingRectangle など）の中心点
export function rectCenter(rect) {
    return { x: Math.round((rect.left + rect.right) / 2), y: Math.round((rect.top + rect.bottom) / 2) }
}
