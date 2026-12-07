// 合成（`npm run intro_video_compose -- --take <名前> --lang ja|en`）。
// 撮影の出力（build/video/takes/<名前>/<lang>/ の take.mkv・timeline.json・cursor.json）と読み上げの結果
// （build/video/tts/<lang>/。intro_video_tts が作る）から、build/video/out/<名前>/<lang>/ に次を作る:
//   <名前>.<lang>.mp4         字幕を焼き込まない版（YouTube には SRT を別に上げる）
//   <名前>.<lang>.subbed.mp4  字幕を焼き込んだ版
//   <名前>.<lang>.srt         字幕（YouTube へ別に上げる用）
//   contact_sheet.png         数秒おきのサムネイル一覧（公開の前に、映ってはいけないものが無いかを目で見る）
// 録画はコマの間隔が一定でない（gdigrab が指定のコマ数に届かない）ので、ここで一定のコマ数（OUTPUT_FPS）に直す。
// カーソルは録画に描かれていないので、マウスの記録から重ねる（cursor.mjs）。
// 読み上げは場面ごとの音声を場面の開始時刻に置いた1本の WAV にしてから入れる（narration.mjs の placeNarration）。
// 字幕の区切りの時刻も同じ読み上げの結果から決まる（区切りごとに音声を作っているので、声と字幕がずれない）。
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import { CURSOR_FILTER, RING_FILTER, cursorCommands } from './cursor.mjs'
import { SUBTITLE_FONTS, toAss, toBadgeAss, toSrt } from './subtitles.mjs'
import { applyFastForward } from './timeline.mjs'
import { checkManifest, placeNarration } from './narration.mjs'
import { TTS_LANGS, readManifest, readNarrationFiles, ttsDir } from './tts.mjs'
import { encodeWav, normalizePeak, parseWav, placeClips } from './wav.mjs'
import { VM_DEFAULTS } from './vm_commands.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(here, '..', '..', '..')
export const OUTPUT_FPS = 30
export const LANGS = TTS_LANGS
// 読み上げの音量（いちばん大きいところの dBFS。仕様値）。言語ごとのエンジンの音量の違いをここでそろえる
export const NARRATION_PEAK_DB = -1.5
// 早送りの区間に出す印の文言（「早送り ×8」）
export const FAST_LABELS = { ja: '早送り', en: 'Fast-forward' }

// カーソルとクリックの印の画像（HTML を Playwright で透過 PNG に描く）。hotspot は矢印の先の画素
const CURSOR_SCALE = 1.5
const CURSOR_SVG_SIZE = { width: 24, height: 34 }
export const CURSOR_HOTSPOT = { x: Math.round(2 * CURSOR_SCALE), y: Math.round(2 * CURSOR_SCALE) }
export const RING_SIZE = 64

export function parseComposeArgs(argv) {
    const options = { take: null, lang: 'ja' }
    for (let i = 0; i < argv.length; i++) {
        const [key, inlineValue] = argv[i].split(/=(.*)/s, 2)
        const value = () => inlineValue ?? argv[++i]
        switch (key) {
            case '--take': options.take = value(); break
            case '--lang': options.lang = value(); break
            default: throw new Error(`知らない引数です: ${argv[i]}`)
        }
    }
    if (!options.take || !/^[a-z0-9_]+$/.test(options.take)) throw new Error('--take <名前>（build/video/takes/ の下のフォルダ名。英小文字・数字・_）を指定してください')
    if (!LANGS.includes(options.lang)) throw new Error(`--lang は ${LANGS.join(' / ')} のどれかです: ${options.lang}`)
    return options
}

// 早送りの setpts の式。録画の最初のコマを 0 とした時刻 t（秒）から、区間ごとに詰まる分を引く。
// timeline.mjs の compressTime と同じ式（場面・字幕・カーソルの時刻はあちらで詰める）。
// 式の中の , はフィルターの区切りと読まれないよう、呼ぶ側で '…' に入れる
export function fastSetptsExpr(fast) {
    const t = '(PTS-STARTPTS)*TB'
    const terms = fast.map((span) => {
        const a = (span.startMs / 1000).toFixed(3)
        const len = ((span.endMs - span.startMs) / 1000).toFixed(3)
        return `-clip(${t}-${a},0,${len})*${(1 - 1 / span.factor).toFixed(6)}`
    })
    return `(${t}${terms.join('')})/TB`
}

// ffmpeg の引数。ファイルは作業フォルダ（cwd）からの相対で渡す（フィルターの引数の中では、Windows のパスの
// ドライブの「:」や「\」をエスケープしなければならず、間違えると黙って別のファイル名になる）
// 早送り（fast）があれば、コマ数を直す前に setpts で詰め、印の ASS（badgeAssFile）を両方の版に重ねる
export function composeFfmpegArgs({ takeFile, cursorPng, ringPng, commandsFile, assFile, audioFile, initial, fps, durationMs, plainOut, subbedOut, fast = [], badgeAssFile = null }) {
    const seconds = (durationMs / 1000).toFixed(3)
    const filter = [
        // 読み上げ（モノラル）を 48 kHz のステレオにそろえ、2本の出力へ分ける
        '[3:a]aresample=48000,aformat=channel_layouts=stereo,asplit[aplain][asubbed]',
        // 一定のコマ数に直してから重ねる（カーソルが毎コマ動けるように）
        `[0:v]${fast.length > 0 ? `setpts='${fastSetptsExpr(fast)}',` : ''}fps=${fps},sendcmd=f=${commandsFile}[base]`,
        `[base][2:v]${RING_FILTER}=x=-10000:y=-10000:format=yuv444:eval=frame[ringed]`,
        `[ringed][1:v]${CURSOR_FILTER}=x=${initial.x}:y=${initial.y}:format=yuv444:eval=frame[cursored]`,
        `[cursored]${badgeAssFile ? `ass=${badgeAssFile},` : ''}split[forplain][forsubbed]`,
        '[forplain]format=yuv420p[plain]',
        `[forsubbed]ass=${assFile},format=yuv420p[subbed]`,
    ].join(';')
    const encode = ['-c:v', 'libx264', '-preset', 'medium', '-crf', '18', '-r', String(fps),
        '-c:a', 'aac', '-b:a', '192k', '-t', seconds, '-movflags', '+faststart']
    return [
        '-hide_banner', '-loglevel', 'error', '-y',
        '-i', takeFile,
        '-framerate', String(fps), '-loop', '1', '-i', cursorPng,
        '-framerate', String(fps), '-loop', '1', '-i', ringPng,
        '-i', audioFile,
        '-filter_complex', filter,
        '-map', '[plain]', '-map', '[aplain]', ...encode, plainOut,
        '-map', '[subbed]', '-map', '[asubbed]', ...encode, subbedOut,
    ]
}

// コンタクトシートに並べる時刻（ms）。everyMs おきに取り、短い動画でも minCount 枚は並ぶよう間隔を詰める。
// 最後のコマちょうどは取り出せないことがあるので、終わりの少し手前までにする
export function contactSheetTimes(durationMs, { everyMs = 5000, minCount = 8 } = {}) {
    if (!(durationMs > 0)) throw new Error(`動画の長さが不正です: ${durationMs}`)
    const step = Math.min(everyMs, durationMs / minCount)
    const times = []
    for (let t = step / 2; t < durationMs - 50; t += step) times.push(Math.round(t))
    return times
}

function formatClock(ms) {
    const s = Math.floor(ms / 1000)
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}.${String(Math.floor((ms % 1000) / 100))}`
}

const CURSOR_HTML = `<!doctype html><html><body style="margin:0;background:transparent">
<svg id="shot" xmlns="http://www.w3.org/2000/svg" width="${CURSOR_SVG_SIZE.width * CURSOR_SCALE}" height="${CURSOR_SVG_SIZE.height * CURSOR_SCALE}" viewBox="0 0 ${CURSOR_SVG_SIZE.width} ${CURSOR_SVG_SIZE.height}" style="display:block">
  <path d="M2 2 L2 27 L8 21.5 L12.5 31.5 L17 29.5 L12.6 19.8 L20.5 19.8 Z" fill="#fff" stroke="#000" stroke-width="1.6" stroke-linejoin="round"/>
</svg></body></html>`

const RING_HTML = `<!doctype html><html><body style="margin:0;background:transparent">
<svg id="shot" xmlns="http://www.w3.org/2000/svg" width="${RING_SIZE}" height="${RING_SIZE}" viewBox="0 0 64 64" style="display:block">
  <circle cx="32" cy="32" r="26" fill="rgba(255,193,7,0.28)" stroke="rgba(255,160,0,0.9)" stroke-width="4"/>
</svg></body></html>`

async function renderPng(browser, html, file) {
    const page = await browser.newPage()
    try {
        await page.setContent(html)
        await page.locator('#shot').screenshot({ path: file, omitBackground: true })
    } finally {
        await page.close()
    }
}

async function renderContactSheet(browser, frames, file, title) {
    const cells = frames.map((frame) => `<figure><img src="data:image/jpeg;base64,${fs.readFileSync(frame.file).toString('base64')}"><figcaption>${formatClock(frame.tMs)}</figcaption></figure>`).join('')
    const html = `<!doctype html><html><head><meta charset="utf-8"><style>
body { margin: 0; padding: 16px; background: #222; color: #eee; font: 16px 'Segoe UI', 'Yu Gothic UI', sans-serif; width: ${4 * 480 + 3 * 12}px }
h1 { font-size: 20px; margin: 0 0 12px }
main { display: grid; grid-template-columns: repeat(4, 480px); gap: 12px }
figure { margin: 0 } img { display: block; width: 480px } figcaption { padding: 4px 0 }
</style></head><body><h1></h1><main>${cells}</main></body></html>`
    const page = await browser.newPage({ viewport: { width: 4 * 480 + 3 * 12 + 32, height: 400 } })
    try {
        await page.setContent(html)
        await page.locator('h1').evaluate((el, text) => { el.textContent = text }, title)
        await page.screenshot({ path: file, fullPage: true })
    } finally {
        await page.close()
    }
}

function probeDurationMs(file) {
    const out = execFileSync('ffprobe', ['-v', 'error', '-show_entries', 'format=duration', '-of', 'default=nw=1:nk=1', file], { encoding: 'utf8' }).trim()
    const ms = Math.round(Number(out) * 1000)
    if (!(ms > 0)) throw new Error(`動画の長さを読めませんでした: ${file}（${out}）`)
    return ms
}

async function main() {
    const options = parseComposeArgs(process.argv.slice(2))
    const takeDir = path.join(repoRoot, 'build', 'video', 'takes', options.take, options.lang)
    const takeFile = path.join(takeDir, 'take.mkv')
    if (!fs.existsSync(takeFile)) throw new Error(`撮影の出力がありません: ${takeDir}（先に intro_video_capture -- --lang ${options.lang} で撮ってください）`)
    const { scenes: takenScenes, fast = [] } = JSON.parse(fs.readFileSync(path.join(takeDir, 'timeline.json'), 'utf8'))
    const { track: takenTrack } = JSON.parse(fs.readFileSync(path.join(takeDir, 'cursor.json'), 'utf8'))
    const manifest = readManifest(options.lang)
    checkManifest(manifest, { sceneIds: takenScenes.map((scene) => scene.id), ...readNarrationFiles(options.lang), lang: options.lang })

    const outDir = path.join(repoRoot, 'build', 'video', 'out', options.take, options.lang)
    const workDir = path.join(outDir, 'work')
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(workDir, { recursive: true })
    const base = `${options.take}.${options.lang}`
    // 早送りの区間を詰めた後の時刻で、読み上げ・字幕・カーソルを置く
    const { scenes, track, durationMs, spans } = applyFastForward({ scenes: takenScenes, track: takenTrack, durationMs: probeDurationMs(takeFile), fast })

    const { clips, cues } = placeNarration(scenes, manifest.scenes)
    const audio = clips.length > 0
        ? normalizePeak(placeClips(clips.map((clip) => ({ atMs: clip.atMs, wav: parseWav(fs.readFileSync(path.join(ttsDir(options.lang), clip.file))) })), durationMs), NARRATION_PEAK_DB)
        // 読み上げの無いテイクは無音にする（形式は VOICEVOX の既定にそろえておく）
        : { sampleRate: 24000, channels: 1, data: Buffer.alloc(Math.round(durationMs * 24) * 2) }
    fs.writeFileSync(path.join(workDir, 'narration.wav'), encodeWav(audio))
    fs.writeFileSync(path.join(outDir, `${base}.srt`), toSrt(cues))
    fs.writeFileSync(path.join(workDir, 'subtitles.ass'), toAss(cues, { width: VM_DEFAULTS.width, height: VM_DEFAULTS.height, font: SUBTITLE_FONTS[options.lang] }))
    const badgeAssFile = spans.length > 0 ? 'badges.ass' : null
    if (badgeAssFile) fs.writeFileSync(path.join(workDir, badgeAssFile), toBadgeAss(spans, { width: VM_DEFAULTS.width, height: VM_DEFAULTS.height, font: SUBTITLE_FONTS[options.lang], label: FAST_LABELS[options.lang] }))
    const { initial, commands } = cursorCommands(track, { fps: OUTPUT_FPS, durationMs, hotspot: CURSOR_HOTSPOT, ringSize: RING_SIZE })
    fs.writeFileSync(path.join(workDir, 'cursor.cmd'), commands)

    const browser = await chromium.launch()
    try {
        await renderPng(browser, CURSOR_HTML, path.join(workDir, 'cursor.png'))
        await renderPng(browser, RING_HTML, path.join(workDir, 'ring.png'))

        const plainOut = path.join(outDir, `${base}.mp4`)
        const subbedOut = path.join(outDir, `${base}.subbed.mp4`)
        execFileSync('ffmpeg', composeFfmpegArgs({
            takeFile, cursorPng: 'cursor.png', ringPng: 'ring.png', commandsFile: 'cursor.cmd', assFile: 'subtitles.ass', audioFile: 'narration.wav',
            initial, fps: OUTPUT_FPS, durationMs, plainOut, subbedOut, fast, badgeAssFile,
        }), { cwd: workDir, stdio: ['ignore', 'inherit', 'inherit'] })

        // 公開の前の目視用に、字幕を焼き込んだ版から数秒おきにコマを取り出して並べる
        const frames = contactSheetTimes(durationMs).map((tMs, i) => {
            const file = path.join(workDir, `sheet_${String(i).padStart(4, '0')}.jpg`)
            execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-ss', (tMs / 1000).toFixed(3), '-i', subbedOut,
                '-frames:v', '1', '-vf', 'scale=480:-2', '-q:v', '3', file])
            return { tMs, file }
        })
        await renderContactSheet(browser, frames, path.join(outDir, 'contact_sheet.png'), `${base}（${formatClock(durationMs)}）`)
    } finally {
        await browser.close()
    }
    console.log(`合成しました: ${outDir}（字幕 ${cues.length} 件、${formatClock(durationMs)}）`)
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
