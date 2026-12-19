// 読み上げ（`npm run intro_video_tts -- --lang ja|en|all`）。説明文（narration/<lang>.json）を字幕と同じ区切りに分け、
// 読みの辞書（narration/reading.<lang>.json）を通して、区切りごとに音声を作り、間を挟んで場面ごとの WAV にする。
// build/video/tts/<lang>/ に <場面>.wav と manifest.json（場面ごとの音声の長さ・字幕の区切りの時刻・作り直しを判定するキー）を置く。
// 撮影（capture_vm）は manifest の音声の長さで場面を待ち、合成（compose）は同じ manifest で音声と字幕を置く。
//   ja: VOICEVOX エンジン（HTTP）。INTRO_VIDEO_VOICEVOX_URL（デフォルト http://127.0.0.1:50021）。応答が無く、
//       INTRO_VIDEO_VOICEVOX_RUN にエンジンの run.exe があれば、ここで起動して終わったら止める
//   en: Piper（piper-tts の CLI）。INTRO_VIDEO_PIPER_PYTHON に piper-tts を入れた Python、
//       INTRO_VIDEO_PIPER_VOICES に声のモデル（<名前>.onnx と .onnx.json）を置いたフォルダ
// 区切りごとの音声は build/video/cache/tts/ にキャッシュする（キーは声と読み上げの文面）。--fresh で作り直す。
import fs from 'node:fs'
import path from 'node:path'
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { CUE_GAP_MS, VOICES, cueCacheKey, planNarration, sceneDigest } from './narration.mjs'
import { encodeWav, joinWithGaps, parseWav, wavDurationMs } from './wav.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(here, '..', '..', '..')
export const TTS_LANGS = ['ja', 'en']

export function parseTtsArgs(argv) {
    const options = { langs: TTS_LANGS, fresh: false }
    for (let i = 0; i < argv.length; i++) {
        const [key, inlineValue] = argv[i].split(/=(.*)/s, 2)
        const value = () => inlineValue ?? argv[++i]
        switch (key) {
            case '--lang': {
                const lang = value()
                if (lang !== 'all' && !TTS_LANGS.includes(lang)) throw new Error(`--lang は ${[...TTS_LANGS, 'all'].join(' / ')} のどれかです: ${lang}`)
                options.langs = lang === 'all' ? TTS_LANGS : [lang]
                break
            }
            case '--fresh': options.fresh = true; break
            default: throw new Error(`不明な引数です: ${argv[i]}`)
        }
    }
    return options
}

export function readNarrationFiles(lang) {
    const read = (name) => JSON.parse(fs.readFileSync(path.join(here, 'narration', name), 'utf8'))
    const readingFile = path.join(here, 'narration', `reading.${lang}.json`)
    return { narration: read(`${lang}.json`), reading: fs.existsSync(readingFile) ? read(`reading.${lang}.json`) : {} }
}

export function ttsDir(lang) {
    return path.join(repoRoot, 'build', 'video', 'tts', lang)
}

export function readManifest(lang) {
    const file = path.join(ttsDir(lang), 'manifest.json')
    return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, 'utf8')) : null
}

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
}

async function voicevoxAlive(url) {
    try {
        const res = await fetch(`${url}/version`, { signal: AbortSignal.timeout(2000) })
        return res.ok
    } catch {
        return false
    }
}

// VOICEVOX エンジンにつなぐ。動いていなければ INTRO_VIDEO_VOICEVOX_RUN のエンジンを起動する（止めるのは呼び出し側）
async function openVoicevox() {
    const url = (process.env.INTRO_VIDEO_VOICEVOX_URL ?? 'http://127.0.0.1:50021').replace(/\/+$/, '')
    let child = null
    if (!(await voicevoxAlive(url))) {
        const run = process.env.INTRO_VIDEO_VOICEVOX_RUN
        if (!run) throw new Error(`VOICEVOX エンジン（${url}）が応答しません。エンジンを起動するか、環境変数 INTRO_VIDEO_VOICEVOX_RUN に run.exe を指定してください`)
        const { hostname, port } = new URL(url)
        console.log(`VOICEVOX エンジンを起動します: ${run}`)
        child = spawn(run, ['--host', hostname, '--port', port || '50021'], { stdio: 'ignore', windowsHide: true })
        const deadline = Date.now() + 180000
        while (!(await voicevoxAlive(url))) {
            if (child.exitCode !== null) throw new Error(`VOICEVOX エンジンが終了しました（終了コード ${child.exitCode}）`)
            if (Date.now() > deadline) throw new Error('VOICEVOX エンジンが 3 分たっても応答しません')
            await sleep(1000)
        }
    }
    const version = await (await fetch(`${url}/version`)).json()
    console.log(`VOICEVOX エンジン ${version}（${url}）`)
    return {
        async synthesize(voice, text) {
            const q = new URLSearchParams({ text, speaker: String(voice.speaker) })
            const queryRes = await fetch(`${url}/audio_query?${q}`, { method: 'POST' })
            if (!queryRes.ok) throw new Error(`VOICEVOX の audio_query が失敗しました（${queryRes.status}）: ${text}`)
            const query = { ...(await queryRes.json()), speedScale: voice.speedScale }
            const synthRes = await fetch(`${url}/synthesis?speaker=${voice.speaker}`, {
                method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(query),
            })
            if (!synthRes.ok) throw new Error(`VOICEVOX の synthesis が失敗しました（${synthRes.status}）: ${text}`)
            return Buffer.from(await synthRes.arrayBuffer())
        },
        close() {
            child?.kill()
        },
    }
}

function openPiper() {
    const python = process.env.INTRO_VIDEO_PIPER_PYTHON
    const voices = process.env.INTRO_VIDEO_PIPER_VOICES
    if (!python || !voices) throw new Error('Piper の場所がわかりません。環境変数 INTRO_VIDEO_PIPER_PYTHON（piper-tts を入れた Python）と INTRO_VIDEO_PIPER_VOICES（声のモデルのフォルダ）を指定してください')
    return {
        synthesize(voice, text, workFile) {
            const model = path.join(voices, `${voice.model}.onnx`)
            if (!fs.existsSync(model)) throw new Error(`声のモデルがありません: ${model}`)
            return new Promise((resolve, reject) => {
                const child = spawn(python, ['-m', 'piper', '-m', model, '-f', workFile, '--length-scale', String(voice.lengthScale)], { windowsHide: true })
                let stderr = ''
                child.stderr.on('data', (chunk) => { stderr += chunk })
                child.on('error', reject)
                child.on('close', (code) => {
                    if (code !== 0) reject(new Error(`Piper が失敗しました（終了コード ${code}）: ${stderr.trim()}`))
                    else resolve(fs.readFileSync(workFile))
                })
                child.stdin.end(text, 'utf8')
            })
        },
        close() {},
    }
}

async function makeLang(lang, { fresh }) {
    const voice = VOICES[lang]
    const { narration, reading } = readNarrationFiles(lang)
    const outDir = ttsDir(lang)
    const cacheDir = path.join(repoRoot, 'build', 'video', 'cache', 'tts')
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(outDir, { recursive: true })
    fs.mkdirSync(cacheDir, { recursive: true })

    let engine = null
    let made = 0
    let cached = 0
    const scenes = {}
    try {
        for (const [id, text] of Object.entries(narration)) {
            const plan = planNarration(text, { lang, reading })
            const digest = sceneDigest(voice, plan)
            if (plan.length === 0) {
                scenes[id] = { digest, file: null, durationMs: 0, cues: [] }
                continue
            }
            const wavs = []
            for (const cue of plan) {
                const cacheFile = path.join(cacheDir, `${cueCacheKey(voice, cue.spoken)}.wav`)
                if (fresh || !fs.existsSync(cacheFile)) {
                    engine ??= voice.engine === 'voicevox' ? await openVoicevox() : openPiper()
                    const bytes = await engine.synthesize(voice, cue.spoken, path.join(outDir, '_piper.wav'))
                    parseWav(bytes) // 正しく読めない音声をキャッシュに残さない
                    fs.writeFileSync(cacheFile, bytes)
                    made++
                } else {
                    cached++
                }
                wavs.push(parseWav(fs.readFileSync(cacheFile)))
            }
            const { wav, offsetsMs } = joinWithGaps(wavs, CUE_GAP_MS)
            const file = `${id}.wav`
            fs.writeFileSync(path.join(outDir, file), encodeWav(wav))
            scenes[id] = {
                digest,
                file,
                durationMs: wavDurationMs(wav),
                cues: plan.map((cue, i) => ({ text: cue.text, spoken: cue.spoken, startMs: offsetsMs[i], endMs: offsetsMs[i] + wavDurationMs(wavs[i]) })),
            }
        }
    } finally {
        engine?.close()
        fs.rmSync(path.join(outDir, '_piper.wav'), { force: true })
    }
    fs.writeFileSync(path.join(outDir, 'manifest.json'), JSON.stringify({ lang, voice, scenes }, null, 2))
    const total = Object.values(scenes).reduce((sum, scene) => sum + scene.durationMs, 0)
    console.log(`${lang}: ${Object.keys(scenes).length} 場面、音声 ${(total / 1000).toFixed(1)} 秒（作った区切り ${made}、キャッシュ ${cached}）→ ${outDir}`)
}

async function main() {
    const options = parseTtsArgs(process.argv.slice(2))
    for (const lang of options.langs) await makeLang(lang, options)
}

function isDirectRun() {
    if (!process.argv[1]) return false
    const a = path.resolve(process.argv[1])
    const b = fileURLToPath(import.meta.url)
    return process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b
}
if (isDirectRun()) {
    main().catch((e) => {
        console.error(e.message)
        process.exit(1)
    })
}
