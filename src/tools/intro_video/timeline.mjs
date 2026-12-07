// 場面ごとの開始・終了時刻を、録画を始めた時刻からの経過（ms）で記録する。
// 場面の時刻はホストで測る（VM の中の壁時計は撮影の日付に合わせてずらしてあるので使わない）。録画の最初のコマとの
// ずれは、VM の中の時計で測った差で後からそろえる（alignToRecording）。
export function createTimeline(now = () => performance.now()) {
    let origin = null
    const scenes = []
    let open = null
    return {
        start() {
            if (origin !== null) throw new Error('timeline はもう始まっています')
            origin = now()
        },
        begin(id) {
            if (origin === null) throw new Error('timeline.start() の前に場面を始められません')
            if (open !== null) throw new Error(`場面 ${open.id} が終わっていません`)
            if (scenes.some((scene) => scene.id === id)) throw new Error(`場面 ID が重複しています: ${id}`)
            open = { id, startMs: Math.round(now() - origin) }
        },
        end() {
            if (open === null) throw new Error('始まっている場面がありません')
            scenes.push({ ...open, endMs: Math.round(now() - origin) })
            open = null
        },
        toJSON() {
            if (open !== null) throw new Error(`場面 ${open.id} が終わっていません`)
            return { scenes: scenes.map((scene) => ({ ...scene })) }
        },
    }
}

// 台本の場面を順に流し、timeline に記録する。場面は { id, act(ctx), holdMs? } の形。
// holdMs は場面の最短の長さ（撮影の指揮役が読み上げの長さから入れる。capture_vm の withNarrationHolds）。
// 操作が早く終わったらそこまで待つ
export async function runScenes(scenes, ctx, timeline, { now = () => performance.now(), sleep = defaultSleep } = {}) {
    for (const scene of scenes) {
        const startedAt = now()
        timeline.begin(scene.id)
        await scene.act(ctx)
        const remaining = (scene.holdMs ?? 0) - (now() - startedAt)
        if (remaining > 0) await sleep(remaining)
        timeline.end()
    }
}

// タイムラインとマウスの記録を、録画の最初のコマを 0 とする時刻（ms）にそろえる。
//   firstFrameUs: 録画の最初のコマの時刻（VM の中の壁時計、µs）
//   startedUs:    入力係が録り始めに気づいた時刻（同じ時計）。ホストのタイムラインはここを 0 として測っている
//   track:        入力係のマウスの記録（各件の us が同じ時計の時刻）
// 気づくのはエンコーダーの遅れの分だけ最初のコマより後になる（試し撮りで 0.5 秒ほど）。差がその範囲を外れるなら、
// 時計が食い違っている（ffmpeg のコマの時刻の取り方が変わった）ので、黙ってずらさずに投げる
export function alignToRecording({ firstFrameUs, startedUs, scenes, track, maxOffsetMs = 10000 }) {
    const offsetMs = Math.round((startedUs - firstFrameUs) / 1000)
    if (!Number.isFinite(offsetMs) || offsetMs < 0 || offsetMs > maxOffsetMs) {
        throw new Error(`録画の最初のコマと録り始めの時刻の差が ${offsetMs} ms で、そろえられません（録画のコマの時刻と入力係の時計が同じ時計ではない）`)
    }
    const timed = track.map(({ us, ...rest }) => ({ t: Math.round((us - firstFrameUs) / 1000), ...rest }))
    // 録画の最初のコマより前の記録（録画を始める前のカーソルの位置）は、最後の位置だけを 0 に寄せて残す。
    // VM の中で ffmpeg を初めて起動したときは、録り始めるまで数十秒かかった（置いたばかりの DLL の検査とみられる）
    const before = timed.filter((entry) => entry.t < 0 && entry.kind === 'move').at(-1)
    return {
        offsetMs,
        scenes: scenes.map((scene) => ({ ...scene, startMs: scene.startMs + offsetMs, endMs: scene.endMs + offsetMs })),
        track: [...(before ? [{ ...before, t: 0 }] : []), ...timed.filter((entry) => entry.t >= 0)],
    }
}

function defaultSleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}
