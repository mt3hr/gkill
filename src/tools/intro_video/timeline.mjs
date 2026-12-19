// 場面ごとの開始・終了時刻を、録画を始めた時刻からの経過（ms）で記録する。
// 場面の時刻はホストで測る（VM の中の時計は撮影の日付に合わせてずらしてあるので使わない）。録画の最初のコマとの
// ずれは、VM の中の時計で測った差で後からそろえる（alignToRecording）。
export function createTimeline(now = () => performance.now()) {
    let origin = null
    const scenes = []
    let open = null
    const fast = []
    let openFast = null
    const elapsed = () => Math.round(now() - origin)
    const savedOf = (span, endMs) => (endMs - span.startMs) * (1 - 1 / span.factor)
    return {
        start() {
            if (origin !== null) throw new Error('timeline はもう始まっています')
            origin = now()
        },
        begin(id) {
            if (origin === null) throw new Error('timeline.start() の前に場面を始められません')
            if (open !== null) throw new Error(`場面 ${open.id} が終わっていません`)
            if (scenes.some((scene) => scene.id === id)) throw new Error(`場面 ID が重複しています: ${id}`)
            open = { id, startMs: elapsed() }
        },
        end() {
            if (open === null) throw new Error('始まっている場面がありません')
            if (openFast !== null) throw new Error(`場面 ${open.id} の早送りが終わっていません`)
            scenes.push({ ...open, endMs: elapsed() })
            open = null
        },
        // 早送りの区間（合成で factor 倍の速さにする）。場面の中でだけ始められ、入れ子にはできない。
        // badge: false は「早送り」の表示を出さない区間（大きな倍率で短縮して、映さずに切る区間に使う）
        beginFast(factor, { badge = true } = {}) {
            if (open === null) throw new Error('早送りは場面の中でだけ始められます')
            if (openFast !== null) throw new Error('早送りの中で早送りは始められません')
            if (!(Number.isFinite(factor) && factor > 1)) throw new Error(`早送りの倍率は 1 より大きい数です: ${factor}`)
            openFast = { startMs: elapsed(), factor, ...(badge ? {} : { badge: false }) }
        },
        // minMs より短かった区間は残さない（一瞬だけの早送りの表示がちらつかないように）
        endFast(minMs = 0) {
            if (openFast === null) throw new Error('始まっている早送りがありません')
            const span = { ...openFast, endMs: elapsed() }
            openFast = null
            if (span.endMs - span.startMs >= minMs) fast.push(span)
        },
        // 早送りで短くなる長さの合計（ms。始まっている早送りは今までの分）。runScenes が holdMs を合成後の長さで数えるのに使う
        savedMs() {
            const done = fast.reduce((sum, span) => sum + savedOf(span, span.endMs), 0)
            return done + (openFast === null ? 0 : savedOf(openFast, elapsed()))
        },
        toJSON() {
            if (open !== null) throw new Error(`場面 ${open.id} が終わっていません`)
            return { scenes: scenes.map((scene) => ({ ...scene })), fast: fast.map((span) => ({ ...span })) }
        },
    }
}

// 台本の場面を順に実行し、timeline に記録する。場面は { id, act(ctx), settle?(ctx), holdMs? } の形。
// holdMs は場面の最短の長さ（撮影全体を進めるスクリプトが読み上げの長さから入れる。capture_vm の withNarrationHolds）。
// 操作が早く終わったらそこまで待つ。長さは合成した後の長さで数える（早送りで短くなる分は足りないものとして待つ）。
// settle は読み上げを待った後に、次の場面の画面が出るまで待つ処理（説明は場面の先頭から流れるので、次の画面を待つのを
// act に入れると、次の画面の説明が画面より先に流れる。待ちは早送りで囲む）
export async function runScenes(scenes, ctx, timeline, { now = () => performance.now(), sleep = defaultSleep } = {}) {
    for (const scene of scenes) {
        const startedAt = now()
        const savedBefore = timeline.savedMs()
        timeline.begin(scene.id)
        await scene.act(ctx)
        const remaining = (scene.holdMs ?? 0) - (now() - startedAt - (timeline.savedMs() - savedBefore))
        if (remaining > 0) await sleep(remaining)
        if (scene.settle) await scene.settle(ctx)
        timeline.end()
    }
}

// タイムラインとマウスの記録を、録画の最初のコマを 0 とする時刻（ms）にそろえる。
//   firstFrameUs: 録画の最初のコマの時刻（VM の中の時計、µs）
//   startedUs:    入力エージェントが録り始めに気づいた時刻（同じ時計）。ホストのタイムラインはここを 0 として測っている
//   track:        入力エージェントのマウスの記録（各件の us が同じ時計の時刻）
// 気づくのはエンコーダーの遅れの分だけ最初のコマより後になる（試し撮りで 0.5 秒ほど）。差がその範囲を外れるなら、
// 時計が食い違っている（ffmpeg のコマの時刻の取り方が変わった）ので、そのままずらさずに例外を投げる
export function alignToRecording({ firstFrameUs, startedUs, scenes, track, fast = [], maxOffsetMs = 10000 }) {
    const offsetMs = Math.round((startedUs - firstFrameUs) / 1000)
    if (!Number.isFinite(offsetMs) || offsetMs < 0 || offsetMs > maxOffsetMs) {
        throw new Error(`録画の最初のコマと録り始めの時刻の差が ${offsetMs} ms で、そろえられません（録画のコマの時刻と入力エージェントの時計が同じ時計ではない）`)
    }
    const timed = track.map(({ us, ...rest }) => ({ t: Math.round((us - firstFrameUs) / 1000), ...rest }))
    // 録画の最初のコマより前の記録（録画を始める前のカーソルの位置）は、最後の位置だけを 0 に寄せて残す。
    // VM の中で ffmpeg を初めて起動したときは、録り始めるまで数十秒かかった（置いたばかりの DLL の検査とみられる）
    const before = timed.filter((entry) => entry.t < 0 && entry.kind === 'move').at(-1)
    return {
        offsetMs,
        scenes: scenes.map((scene) => ({ ...scene, startMs: scene.startMs + offsetMs, endMs: scene.endMs + offsetMs })),
        fast: fast.map((span) => ({ ...span, startMs: span.startMs + offsetMs, endMs: span.endMs + offsetMs })),
        track: [...(before ? [{ ...before, t: 0 }] : []), ...timed.filter((entry) => entry.t >= 0)],
    }
}

// 台本の待つだけの処理（インストールの進み・ダウンロード・読み込み）を早送りの区間で囲む。台本からは ctx.fastForward で呼ぶ
// minMs より早く終わった待ちは早送りの区間に残さない。badge: false は表示を出さない（切る区間）
export async function fastForward(timeline, factor, fn, { minMs = 0, badge = true } = {}) {
    timeline.beginFast(factor, { badge })
    try {
        return await fn()
    } finally {
        timeline.endFast(minMs)
    }
}

// 早送りの区間を短縮した後の時刻（ms）。区間 [startMs, endMs] の中は factor 分の 1 の速さで進む。
// 合成の ffmpeg の setpts（compose.mjs の fastSetptsExpr）と同じ式で、場面・字幕・カーソルの時刻を映像に合わせる
export function compressTime(fast, ms) {
    let saved = 0
    for (const span of fast) saved += Math.min(Math.max(ms - span.startMs, 0), span.endMs - span.startMs) * (1 - 1 / span.factor)
    return Math.round(ms - saved)
}

// 早送りの区間が並び順で重ならず、倍率が 1 より大きいことを確かめる（timeline.json を手動で直したときの取り違えを止める）
export function checkFast(fast) {
    for (const [i, span] of fast.entries()) {
        if (!(Number.isFinite(span.factor) && span.factor > 1)) throw new Error(`早送りの倍率が不正です: ${JSON.stringify(span)}`)
        if (!(span.endMs >= span.startMs)) throw new Error(`早送りの区間が逆です: ${JSON.stringify(span)}`)
        if (i > 0 && span.startMs < fast[i - 1].endMs) throw new Error(`早送りの区間が重なっています: ${JSON.stringify(fast[i - 1])} と ${JSON.stringify(span)}`)
    }
}

// 撮った場面・マウスの記録・長さを、早送りを反映した後の時刻にする。区間も短縮した後の時刻で返す（早送りの表示を出す区間）
export function applyFastForward({ scenes, track, durationMs, fast = [] }) {
    checkFast(fast)
    const map = (ms) => compressTime(fast, ms)
    return {
        scenes: scenes.map((scene) => ({ ...scene, startMs: map(scene.startMs), endMs: map(scene.endMs) })),
        track: track.map((entry) => ({ ...entry, t: map(entry.t) })),
        durationMs: map(durationMs),
        spans: fast.map((span) => ({ startMs: map(span.startMs), endMs: map(span.endMs), factor: span.factor, ...(span.badge === false ? { badge: false } : {}) })),
    }
}

function defaultSleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}
