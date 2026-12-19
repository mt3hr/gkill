// 合成（`npm run intro_video_compose -- --take <名前> --lang ja|en`）。
// 撮影の出力（build/video/takes/<名前>/<lang>/ の take.mkv・timeline.json・cursor.json）と読み上げの結果
// （build/video/tts/<lang>/。intro_video_tts が作る）から、build/video/out/<名前>/<lang>/ に次を作る:
//   <名前>.<lang>.mp4         字幕を埋め込まない動画（YouTube には SRT を別に上げる）
//   <名前>.<lang>.subbed.mp4  字幕を埋め込んだ動画
//   <名前>.<lang>.srt         字幕（YouTube へ別に上げる用）
//   contact_sheet.png         数秒おきのサムネイル一覧（公開の前に、映ってはいけないものが無いかを目で見る）
// 録画はコマの間隔が一定でない（gdigrab が指定のコマ数に届かない）ので、ここで一定のコマ数（OUTPUT_FPS）に直す。
// カーソルは録画に描かれていないので、マウスの記録から重ねる（cursor.mjs）。
// 読み上げは場面ごとの音声を場面の開始時刻に置いた1本の WAV にしてから入れる（narration.mjs の placeNarration）。
// 字幕の区切りの時刻も同じ読み上げの結果から決まる（区切りごとに音声を作っているので、声と字幕がずれない）。
// `--join <動画>` は、合成済みのテイクを VIDEOS の順につないで build/video/out/<動画>/<lang>/ に同じ一式を作る。
// つないだ動画には、末尾のクレジットの画面（credits.mjs）と、YouTube の説明欄に貼るチャプターの時刻表
// <動画>.<lang>.chapters.txt も付ける（見出しは narration/chapters.<lang>.json）。
// `--all` は VIDEOS の全部のテイクの合成と全部の動画のつなぎを、両方の言語で一度に行う（撮影と読み上げは済んでいること）。
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import { checkSameStreams, creditsFfmpegArgs, creditsHtml, CREDITS_MS } from './credits.mjs'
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
// 早送りの区間に出す表示の文言（「早送り ×8」）
export const FAST_LABELS = { ja: '早送り', en: 'Fast-forward' }

// カーソルとクリックのマークの画像（HTML を Playwright で透過 PNG に描く）。hotspot は矢印の先の画素
const CURSOR_SCALE = 1.5
const CURSOR_SVG_SIZE = { width: 24, height: 34 }
export const CURSOR_HOTSPOT = { x: Math.round(2 * CURSOR_SCALE), y: Math.round(2 * CURSOR_SCALE) }
export const RING_SIZE = 64

// YouTube のチャプターの条件（仕様値）: 最初は 0:00、3つ以上、どれも 10 秒以上。守らないと YouTube は警告を出さずにチャプターを付けない
export const CHAPTER_RULES = { minCount: 3, minMs: 10000 }

// チャプターの時刻表を作る。titles（narration/chapters.<lang>.json）に見出しがある場面が、その場面の最初の字幕の時刻から始まる。
// 最初のチャプターは 0:00 から。YouTube の条件を守れない区切りは、そのまま捨てずに止める（説明文の長さで場面の長さが変わるため）
export function chaptersFromCues(cues, titles, durationMs) {
    const chapters = []
    const seen = new Set()
    for (const cue of cues) {
        if (seen.has(cue.sceneId)) continue
        seen.add(cue.sceneId)
        if (!Object.hasOwn(titles, cue.sceneId)) continue
        chapters.push({ sceneId: cue.sceneId, startMs: chapters.length === 0 ? 0 : Math.floor(cue.startMs / 1000) * 1000, title: titles[cue.sceneId] })
    }
    if (chapters.length < CHAPTER_RULES.minCount) throw new Error(`チャプターが ${chapters.length} つしかありません（YouTube は ${CHAPTER_RULES.minCount} つ以上要ります）`)
    chapters.forEach((chapter, i) => {
        const endMs = i + 1 < chapters.length ? chapters[i + 1].startMs : durationMs
        if (endMs - chapter.startMs < CHAPTER_RULES.minMs) {
            throw new Error(`チャプター「${chapter.title}」（${chapter.sceneId}）が ${((endMs - chapter.startMs) / 1000).toFixed(1)} 秒しかありません（YouTube は ${CHAPTER_RULES.minMs / 1000} 秒以上要ります）。前のチャプターへまとめてください`)
        }
    })
    return chapters
}

// YouTube の説明欄に貼る形（「0:00 見出し」を1行ずつ。1時間を越えたら h:mm:ss）
export function formatChapters(chapters) {
    return chapters.map(({ startMs, title }) => {
        const total = Math.floor(startMs / 1000)
        const h = Math.floor(total / 3600)
        const m = Math.floor((total % 3600) / 60)
        const s = String(total % 60).padStart(2, '0')
        return `${h > 0 ? `${h}:${String(m).padStart(2, '0')}` : m}:${s} ${title}`
    }).join('\n') + '\n'
}

// 動画ごとのテイクの並び。VM の状態が違う場面は別のテイクに撮り、--join <動画> で合成済みのテイクを順につなぐ
export const VIDEOS = {
    // 冒頭部分（sample_ready）→ 本編（clean）
    v1: ['v1_hook', 'v1_setup'],
    // 1テイク（sample_ready）
    v2: ['v2_tour'],
    // 1テイク（claude_max）
    v3: ['v3_ai'],
}

// langs は作る言語の並び。--lang を付けなければ、--take / --join は ja、--all は両方
export function parseComposeArgs(argv) {
    const options = { take: null, join: null, all: false }
    let lang = null
    for (let i = 0; i < argv.length; i++) {
        const [key, inlineValue] = argv[i].split(/=(.*)/s, 2)
        const value = () => inlineValue ?? argv[++i]
        switch (key) {
            case '--take': options.take = value(); break
            case '--join': options.join = value(); break
            case '--all': options.all = true; break
            case '--lang': lang = value(); break
            default: throw new Error(`不明な引数です: ${argv[i]}`)
        }
    }
    if ([options.take !== null, options.join !== null, options.all].filter(Boolean).length > 1) throw new Error('--take と --join と --all は一緒に指定できません')
    if (options.join !== null) {
        if (!Object.hasOwn(VIDEOS, options.join)) throw new Error(`--join は ${Object.keys(VIDEOS).join(' / ')} のどれかです: ${options.join}`)
    } else if (!options.all && (!options.take || !/^[a-z0-9_]+$/.test(options.take))) {
        throw new Error('--take <名前>（build/video/takes/ の下のフォルダ名。英小文字・数字・_）か --join <動画> か --all を指定してください')
    }
    lang ??= options.all ? 'all' : 'ja'
    if (lang !== 'all' && !LANGS.includes(lang)) throw new Error(`--lang は ${LANGS.join(' / ')} / all のどれかです: ${lang}`)
    return { ...options, langs: lang === 'all' ? [...LANGS] : [lang] }
}

// つないだ動画の字幕。テイクごとの字幕を、前のテイクの長さの分だけ後ろへずらして並べる
export function joinCues(parts) {
    const cues = []
    let offsetMs = 0
    for (const part of parts) {
        for (const cue of part.cues) cues.push({ ...cue, startMs: cue.startMs + offsetMs, endMs: cue.endMs + offsetMs })
        offsetMs += part.durationMs
    }
    return { cues, durationMs: offsetMs }
}

// ffmpeg の concat（-f concat）に渡すファイルの並び。' は '\'' に直す（concat の書式の決まり）
export function concatList(files) {
    return files.map((file) => `file '${String(file).replace(/\\/g, '/').replace(/'/g, "'\\''")}'`).join('\n') + '\n'
}

// 早送りの setpts の式。録画の最初のコマを 0 とした時刻 t（秒）から、区間ごとに短くなる分を引く。
// timeline.mjs の compressTime と同じ式（場面・字幕・カーソルの時刻はあちらで短縮する）。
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

// エンコードの設定（仕様値）。テイクの合成とクレジットの画面は、作り直さずにつなぐ（-c copy）ために同じ設定でなければならない
export function encodeArgs({ fps, durationMs }) {
    return ['-c:v', 'libx264', '-preset', 'medium', '-crf', '18', '-r', String(fps),
        '-c:a', 'aac', '-b:a', '192k', '-t', (durationMs / 1000).toFixed(3), '-movflags', '+faststart']
}

// ffmpeg の引数。ファイルは作業フォルダ（cwd）からの相対で渡す（フィルターの引数の中では、Windows のパスの
// ドライブの「:」や「\」をエスケープしなければならず、間違えるとエラーを出さずに別のファイル名になる）
// 早送り（fast）があれば、コマ数を直す前に setpts で短縮し、表示の ASS（badgeAssFile）を両方の動画に重ねる
export function composeFfmpegArgs({ takeFile, cursorPng, ringPng, commandsFile, assFile, audioFile, initial, fps, durationMs, plainOut, subbedOut, fast = [], badgeAssFile = null }) {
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
    const encode = encodeArgs({ fps, durationMs })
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
    const page = await browser.newPage({ viewport: { width: VM_DEFAULTS.width, height: VM_DEFAULTS.height } })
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

// つなぐ部品のエンコードの設定（checkSameStreams で比べる）
function probeStreams(file) {
    const entries = 'stream=codec_name,profile,level,width,height,pix_fmt,r_frame_rate,sample_rate,channels,time_base,extradata_hash'
    return JSON.parse(execFileSync('ffprobe', ['-v', 'error', '-show_data_hash', 'sha256', '-show_entries', entries, '-of', 'json', file], { encoding: 'utf8' })).streams
}

async function main() {
    const options = parseComposeArgs(process.argv.slice(2))
    for (const lang of options.langs) {
        if (options.take !== null) await composeTake({ take: options.take, lang })
        else if (options.join !== null) await joinTakes({ join: options.join, lang })
        else {
            for (const join of Object.keys(VIDEOS)) {
                for (const take of VIDEOS[join]) await composeTake({ take, lang })
                await joinTakes({ join, lang })
            }
        }
    }
}

async function composeTake(options) {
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
    // 早送りの区間を短縮した後の時刻で、読み上げ・字幕・カーソルを置く
    const { scenes, track, durationMs, spans } = applyFastForward({ scenes: takenScenes, track: takenTrack, durationMs: probeDurationMs(takeFile), fast })

    const { clips, cues } = placeNarration(scenes, manifest.scenes)
    const audio = clips.length > 0
        ? normalizePeak(placeClips(clips.map((clip) => ({ atMs: clip.atMs, wav: parseWav(fs.readFileSync(path.join(ttsDir(options.lang), clip.file))) })), durationMs), NARRATION_PEAK_DB)
        // 読み上げの無いテイクは無音にする（形式は VOICEVOX のデフォルトにそろえておく）
        : { sampleRate: 24000, channels: 1, data: Buffer.alloc(Math.round(durationMs * 24) * 2) }
    fs.writeFileSync(path.join(workDir, 'narration.wav'), encodeWav(audio))
    fs.writeFileSync(path.join(outDir, `${base}.srt`), toSrt(cues))
    fs.writeFileSync(path.join(workDir, 'subtitles.ass'), toAss(cues, { width: VM_DEFAULTS.width, height: VM_DEFAULTS.height, font: SUBTITLE_FONTS[options.lang] }))
    const badgeAssFile = spans.some((span) => span.badge !== false) ? 'badges.ass' : null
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

        await writeContactSheet(browser, { subbedOut, durationMs, workDir, file: path.join(outDir, 'contact_sheet.png'), title: base })
    } finally {
        await browser.close()
    }
    // --join で字幕をつなぐために、時刻の入った字幕を残す
    fs.writeFileSync(path.join(workDir, 'cues.json'), JSON.stringify({ durationMs, cues }, null, 2))
    console.log(`合成しました: ${outDir}（字幕 ${cues.length} 件、${formatClock(durationMs)}）`)
}

// 公開の前の目視用に、字幕を埋め込んだ動画から数秒おきにコマを取り出して並べる
async function writeContactSheet(browser, { subbedOut, durationMs, workDir, file, title }) {
    const frames = contactSheetTimes(durationMs).map((tMs, i) => {
        const frame = path.join(workDir, `sheet_${String(i).padStart(4, '0')}.jpg`)
        execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-ss', (tMs / 1000).toFixed(3), '-i', subbedOut,
            '-frames:v', '1', '-vf', 'scale=480:-2', '-q:v', '3', frame])
        return { tMs, file: frame }
    })
    await renderContactSheet(browser, frames, file, `${title}（${formatClock(durationMs)}）`)
}

// 合成済みのテイク（build/video/out/<テイク>/<lang>/）を VIDEOS の順につなぎ、build/video/out/<動画>/<lang>/ に置く。
// 最後にクレジットの画面（credits.mjs）を付ける。どの部品も同じ設定でエンコードしているので、作り直さずにつなぐ（-c copy）
async function joinTakes(options) {
    const parts = VIDEOS[options.join].map((take) => {
        const dir = path.join(repoRoot, 'build', 'video', 'out', take, options.lang)
        const cuesFile = path.join(dir, 'work', 'cues.json')
        if (!fs.existsSync(cuesFile)) throw new Error(`合成済みのテイクがありません: ${dir}（先に --take ${take} --lang ${options.lang} で合成してください）`)
        const plain = path.join(dir, `${take}.${options.lang}.mp4`)
        return {
            plain,
            subbed: path.join(dir, `${take}.${options.lang}.subbed.mp4`),
            cues: JSON.parse(fs.readFileSync(cuesFile, 'utf8')).cues,
            // 字幕は実際の動画の長さでずらす（cues.json の長さとエンコード後の長さは数十 ms ずれうる）
            durationMs: probeDurationMs(plain),
        }
    })
    const outDir = path.join(repoRoot, 'build', 'video', 'out', options.join, options.lang)
    const workDir = path.join(outDir, 'work')
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(workDir, { recursive: true })
    const base = `${options.join}.${options.lang}`
    const plainOut = path.join(outDir, `${base}.mp4`)
    const subbedOut = path.join(outDir, `${base}.subbed.mp4`)
    const browser = await chromium.launch()
    try {
        const credits = path.join(workDir, 'credits.mp4')
        await renderCredits(browser, { lang: options.lang, workDir, out: credits })
        for (const [kind, out] of [['plain', plainOut], ['subbed', subbedOut]]) {
            const files = [...parts.map((part) => part[kind]), credits]
            checkSameStreams(files.map((file) => ({ file, streams: probeStreams(file) })))
            const list = path.join(workDir, `${kind}.txt`)
            fs.writeFileSync(list, concatList(files))
            execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', list, '-c', 'copy', '-movflags', '+faststart', out],
                { stdio: ['ignore', 'inherit', 'inherit'] })
        }
        const { cues } = joinCues(parts)
        fs.writeFileSync(path.join(outDir, `${base}.srt`), toSrt(cues))
        const durationMs = probeDurationMs(plainOut)
        const titles = JSON.parse(fs.readFileSync(path.join(here, 'narration', `chapters.${options.lang}.json`), 'utf8'))
        fs.writeFileSync(path.join(outDir, `${base}.chapters.txt`), formatChapters(chaptersFromCues(cues, titles, durationMs)))
        await writeContactSheet(browser, { subbedOut, durationMs, workDir, file: path.join(outDir, 'contact_sheet.png'), title: base })
        console.log(`つなぎました: ${outDir}（${VIDEOS[options.join].join(' → ')} → クレジット、字幕 ${cues.length} 件、${formatClock(durationMs)}）`)
    } finally {
        await browser.close()
    }
}

// クレジットの画面を、テイクと同じ設定の動画にする
async function renderCredits(browser, { lang, workDir, out }) {
    const icon = fs.readFileSync(path.join(repoRoot, 'public', 'favicon.png')).toString('base64')
    const pngFile = path.join(workDir, 'credits.png')
    await renderPng(browser, creditsHtml({ lang, iconDataUrl: `data:image/png;base64,${icon}`, width: VM_DEFAULTS.width, height: VM_DEFAULTS.height }), pngFile)
    execFileSync('ffmpeg', creditsFfmpegArgs({ pngFile, fps: OUTPUT_FPS, encode: encodeArgs({ fps: OUTPUT_FPS, durationMs: CREDITS_MS }), out }), { stdio: ['ignore', 'inherit', 'inherit'] })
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
