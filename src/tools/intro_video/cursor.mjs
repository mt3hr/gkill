// 録画に重ねるカーソル（純粋関数）。録画にはカーソルを描かない（理由は vm_commands.mjs の guestRecordArgs）ので、
// 入力エージェントが残したマウスの記録（cursor.json の track。t は録画の最初のコマからの ms）から、合成の各コマでの
// カーソルの位置を求め、ffmpeg の sendcmd に渡す命令の列にする。
// 位置は overlay フィルター（名前 overlay@cursor）の x / y を書き換えて動かす。クリックのマーク（overlay@ring）は
// 押した位置に一定の時間だけ出し、それ以外は画面の外に置いておく。

export const CURSOR_FILTER = 'overlay@cursor'
export const RING_FILTER = 'overlay@ring'
// 画面の外（overlay は画面からはみ出た部分を描かない）
export const OFFSCREEN = -10000

// 記録の時刻 t（ms）でのマウスの位置。記録の間は直線で補う。最初の記録より前は最初の位置、最後より後は最後の位置。
// 移動の記録が1つも無ければ null（カーソルを出さない）
export function cursorPositionAt(moves, t) {
    if (moves.length === 0) return null
    if (t <= moves[0].t) return { x: moves[0].x, y: moves[0].y }
    const last = moves.at(-1)
    if (t >= last.t) return { x: last.x, y: last.y }
    let lo = 0
    let hi = moves.length - 1
    while (hi - lo > 1) {
        const mid = (lo + hi) >> 1
        if (moves[mid].t <= t) lo = mid
        else hi = mid
    }
    const a = moves[lo]
    const b = moves[hi]
    const r = b.t === a.t ? 1 : (t - a.t) / (b.t - a.t)
    return { x: Math.round(a.x + (b.x - a.x) * r), y: Math.round(a.y + (b.y - a.y) * r) }
}

// 移動の記録を時刻の順に取り出す（同じ時刻は後の記録を残す）
export function movesOf(track) {
    const moves = track.filter((entry) => entry.kind === 'move' && Number.isFinite(entry.x) && Number.isFinite(entry.y))
        .map(({ t, x, y }) => ({ t, x, y }))
        .sort((a, b) => a.t - b.t)
    return moves.filter((move, i) => i === moves.length - 1 || moves[i + 1].t !== move.t)
}

// sendcmd の命令の列と、overlay の最初の位置を作る。
//   hotspot:  カーソルの画像の中で、指す先（矢印の先）の画素の位置
//   ringSize: クリックのマークの画像の一辺（マークの中心を押した位置に置く）
//   ringMs:   クリックのマークを出しておく時間
// 命令はコマの時刻（fps で区切った時刻）ごとに、位置が変わったときだけ出す
export function cursorCommands(track, { fps, durationMs, hotspot, ringSize, ringMs = 350 }) {
    if (!(fps > 0) || !(durationMs > 0)) throw new Error(`fps と長さが不正です（fps=${fps}, durationMs=${durationMs}）`)
    const moves = movesOf(track)
    const place = (pos) => (pos === null ? { x: OFFSCREEN, y: OFFSCREEN } : { x: pos.x - hotspot.x, y: pos.y - hotspot.y })
    const initial = place(cursorPositionAt(moves, 0))
    const events = []
    let prev = initial
    const frames = Math.ceil(durationMs * fps / 1000)
    for (let i = 1; i < frames; i++) {
        const tMs = i * 1000 / fps
        const next = place(cursorPositionAt(moves, tMs))
        if (next.x !== prev.x || next.y !== prev.y) {
            events.push({ tMs, line: `${CURSOR_FILTER} x ${next.x}, ${CURSOR_FILTER} y ${next.y}` })
            prev = next
        }
    }
    const clicks = track.filter((entry) => (entry.kind === 'click' || entry.kind === 'down') && entry.t >= 0 && entry.t < durationMs)
        .sort((a, b) => a.t - b.t)
    const half = Math.round(ringSize / 2)
    for (const [i, click] of clicks.entries()) {
        const pos = cursorPositionAt(moves, click.t)
        if (pos === null) continue
        events.push({ tMs: click.t, line: `${RING_FILTER} x ${pos.x - half}, ${RING_FILTER} y ${pos.y - half}` })
        // マークを出している間に次のクリックがあれば、消さずに次の位置へ移す（ダブルクリックでマークがちらつかない）
        const hideAt = click.t + ringMs
        if (!(clicks[i + 1]?.t <= hideAt)) events.push({ tMs: hideAt, line: `${RING_FILTER} x ${OFFSCREEN}` })
    }
    events.sort((a, b) => a.tMs - b.tMs)
    return {
        initial,
        // 1行1件。時刻は秒（小数3桁）。sendcmd は区間の始まりに入ったコマで1回だけ命令を送る
        commands: events.map((event) => `${(event.tMs / 1000).toFixed(3)} ${event.line};`).join('\n') + (events.length > 0 ? '\n' : ''),
    }
}
