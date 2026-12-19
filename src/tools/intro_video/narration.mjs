// 読み上げの準備（純粋関数）。説明文を字幕と同じ区切りに分け、読みの辞書で読み上げ用の文面に直し、
// 音声の作り直しが要るかを判定するキー（ハッシュ値）を作る。音声の長さから、撮影で場面を待つ長さと字幕の時刻を決める。
// 実際の読み上げ（VOICEVOX / Piper）は tts.mjs が行う。
import { createHash } from 'node:crypto'
import { SUBTITLE_LIMITS, splitNarration } from './subtitles.mjs'

// 声の選定（ライセンスは README の「読み上げ」の表）。合成に影響する値だけをキーに入れる（name・credit は入れない）。
// credit は利用規約・ライセンスが求める表記。動画の末尾の画面（credits.mjs）と YouTube の概要欄（youtube.mjs）に、この行のまま出す
export const VOICES = {
    ja: { engine: 'voicevox', speaker: 8, speedScale: 1.0, name: '春日部つむぎ（ノーマル）', credit: ['VOICEVOX:春日部つむぎ'] },
    en: {
        engine: 'piper', model: 'en_GB-alba-medium', lengthScale: 1.0, name: 'Piper en_GB-alba-medium',
        credit: ['Piper (en_GB-alba-medium)', 'Voice trained on the Alba speech corpus (University of Edinburgh) and Hi-Fi TTS (NVIDIA), CC BY 4.0'],
    },
}

// 場面の始まりから読み上げを始めるまでの間、読み終えてから次の場面までの間、字幕の区切りどうしの間（仕様値）
export const NARRATION_LEAD_MS = 300
export const NARRATION_TAIL_MS = 700
export const CUE_GAP_MS = 300

// 読みの辞書（narration/reading.<lang>.json）で、読み上げ用の文面に直す。字幕には使わない。
// 長い語から適用し、置き換えた後の文面にはもう適用しない。英数字だけの語は大文字小文字を区別せず、
// 英数字に挟まれていないところだけに適用する（gkill には適用し、gkillx には適用しない）
export function applyReading(text, reading) {
    const keys = Object.keys(reading ?? {}).filter((key) => key !== '').sort((a, b) => b.length - a.length)
    if (keys.length === 0) return text
    const pattern = keys.map((key) => {
        const escaped = key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
        return /^[A-Za-z0-9]+$/.test(key) ? `(?<![A-Za-z0-9])${escaped}(?![A-Za-z0-9])` : escaped
    }).join('|')
    const lookup = new Map(keys.map((key) => [key.toLowerCase(), reading[key]]))
    return text.replace(new RegExp(pattern, 'gi'), (match) => lookup.get(match.toLowerCase()) ?? match)
}

// 日本語の読み上げでは、英数字と日本語の境目の空白（「gkill を」の空白）を抜く。字幕は読みやすさのために空白を残すが、
// VOICEVOX は空白を息継ぎとして読み、語と語の間が空いて聞こえる。英数字どうしの空白（「Microsoft Edge」）は語の区切りなので残す
export function tightenSpacing(text, lang) {
    if (lang !== 'ja') return text
    return text.replace(/(?<=[^\x00-\x7F])[ \u3000]+|[ \u3000]+(?=[^\x00-\x7F])/g, '')
}

// 場面の説明文を、字幕の区切りごとに「字幕の文面」と「読み上げの文面」の対にする。説明文が空なら []（無音の場面）
export function planNarration(text, { lang, reading }) {
    if (!Object.hasOwn(SUBTITLE_LIMITS, lang)) throw new Error(`未対応の言語です: ${lang}`)
    return splitNarration(text, SUBTITLE_LIMITS[lang]).map((part) => ({ text: part, spoken: tightenSpacing(applyReading(part, reading), lang) }))
}

function synthesisKey(voice) {
    // name・credit は音声に影響しないのでキーから外す（表記を直しただけで作り直さない）
    const { name: _name, credit: _credit, ...rest } = voice
    return Object.fromEntries(Object.entries(rest).sort(([a], [b]) => a.localeCompare(b)))
}

function sha256(value) {
    return createHash('sha256').update(JSON.stringify(value)).digest('hex')
}

// 字幕の区切り1つ分の音声のキャッシュのキー（声と読み上げの文面で決まる）
export function cueCacheKey(voice, spoken) {
    return sha256({ voice: synthesisKey(voice), spoken })
}

// 場面の音声と字幕が今の説明文・読みの辞書・声から作られたものかを見分けるキー
export function sceneDigest(voice, plan) {
    return sha256({ voice: synthesisKey(voice), cues: plan, gapMs: CUE_GAP_MS })
}

// 読み上げの結果（build/video/tts/<lang>/manifest.json）が、台本の場面と今の説明文に合っているかを確かめる。
// 合っていなければ、どの場面かを挙げて投げる（古い音声の長さで撮ったり、別の説明文の字幕を埋め込んだりしない）
export function checkManifest(manifest, { sceneIds, narration, reading, lang }) {
    if (!manifest || manifest.lang !== lang) throw new Error(`読み上げの結果（${lang}）がありません。先に intro_video_tts -- --lang ${lang} を実行してください`)
    const voice = VOICES[lang]
    const stale = []
    for (const id of sceneIds) {
        if (!Object.hasOwn(narration, id)) throw new Error(`場面 ${id} の説明文がありません（無音の場面は "" と書いてください）`)
        const entry = manifest.scenes?.[id]
        if (!entry || entry.digest !== sceneDigest(voice, planNarration(narration[id], { lang, reading }))) stale.push(id)
    }
    if (stale.length > 0) throw new Error(`読み上げの結果が今の説明文・読みの辞書・声と合いません（${stale.join(', ')}）。intro_video_tts -- --lang ${lang} を実行し直してください`)
}

// 撮影で場面を待つ長さ。読み上げがあれば「前の間 + 音声 + 後の間」、台本の holdMs のほうが長ければそちら
export function sceneHoldMs(audioMs, holdMs = 0) {
    const narrated = audioMs > 0 ? NARRATION_LEAD_MS + audioMs + NARRATION_TAIL_MS : 0
    return Math.max(narrated, holdMs ?? 0)
}

// 撮った場面（timeline.json）に読み上げを置く。音声は場面の始まりから NARRATION_LEAD_MS 後に置き、字幕は
// 区切りごとの音声の始まりから次の区切りの始まりまで（最後は音声の終わりから後の間の半分まで）出す。
// 撮ったときの読み上げ（timeline.json の narrationDigest）と今の読み上げが違う、または場面が読み上げより短いなら投げる
// （読み上げを作り直した後に撮り直していない。長さが足りていても、待った長さと声の間が食い違う）
export function placeNarration(scenes, manifestScenes) {
    const clips = []
    const cues = []
    const missing = scenes.filter((scene) => !manifestScenes[scene.id]).map((scene) => scene.id)
    if (missing.length > 0) throw new Error(`場面 ${missing.join(', ')} の読み上げの結果がありません`)
    const stale = scenes.filter((scene) => scene.narrationDigest !== manifestScenes[scene.id]?.digest).map((scene) => scene.id)
    if (stale.length > 0) throw new Error(`撮ったときと読み上げが違います（${stale.join(', ')}）。読み上げを作り直した後は撮り直してください`)
    for (const scene of scenes) {
        const entry = manifestScenes[scene.id]
        if (!(entry.durationMs > 0)) continue
        const atMs = scene.startMs + NARRATION_LEAD_MS
        const needMs = NARRATION_LEAD_MS + entry.durationMs
        if (scene.endMs - scene.startMs < needMs) {
            throw new Error(`場面 ${scene.id} が読み上げより短いです（場面 ${scene.endMs - scene.startMs} ms、読み上げ ${needMs} ms）。撮り直してください`)
        }
        clips.push({ sceneId: scene.id, atMs, file: entry.file })
        const lastEnd = Math.min(atMs + entry.durationMs + Math.round(NARRATION_TAIL_MS / 2), scene.endMs)
        for (const [i, cue] of entry.cues.entries()) {
            const next = entry.cues[i + 1]
            cues.push({ sceneId: scene.id, startMs: atMs + cue.startMs, endMs: next ? atMs + next.startMs : lastEnd, text: cue.text })
        }
    }
    return { clips, cues }
}
