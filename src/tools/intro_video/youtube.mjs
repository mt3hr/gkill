// YouTube へ上げる一式（`npm run intro_video_youtube -- --lang ja|en|all`）。
// つないだ動画（build/video/out/<動画>/<lang>/。intro_video_compose の --join か --all が作る）から、build/video/youtube/<lang>/ に次を置く:
//   <名前>.<lang>.mp4              字幕を埋め込まない動画（字幕は SRT を別に上げる。埋め込むと YouTube の字幕と二重になる）
//   <名前>.<lang>.srt              字幕
//   <名前>.<lang>.title.txt        タイトル
//   <名前>.<lang>.description.txt  概要欄（紹介・リンク・チャプター・注意書き・クレジット）
//   playlist.txt                   再生リストの名前と説明
// 文面は narration/youtube.<lang>.json。撮影のバージョンとチャプターの時刻と声の表記は、撮影と合成の結果から入れる（手動で書き写さない）。
// 上げるところまではしない（利用者がブラウザで上げる。設定の一覧は README の「YouTube へ上げる」）。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { VIDEOS } from './compose.mjs'
import { creditRows } from './credits.mjs'
import { TTS_LANGS } from './tts.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(here, '..', '..', '..')

// 動画の名前 → 公開するときのファイル名（documents/video/ と同じ）
export const VIDEO_FILES = { v1: 'gkill_intro_1_setup', v2: 'gkill_intro_2_features', v3: 'gkill_intro_3_ai' }

// YouTube の上限（仕様値）。タイトルは文字数、概要欄はバイト数で、どちらも < と > は使えない
export const YOUTUBE_LIMITS = { titleChars: 100, descriptionBytes: 5000 }

export function parseYoutubeArgs(argv) {
    let lang = 'all'
    for (let i = 0; i < argv.length; i++) {
        const [key, inlineValue] = argv[i].split(/=(.*)/s, 2)
        if (key !== '--lang') throw new Error(`不明な引数です: ${argv[i]}`)
        lang = inlineValue ?? argv[++i]
    }
    if (lang !== 'all' && !TTS_LANGS.includes(lang)) throw new Error(`--lang は ${TTS_LANGS.join(' / ')} / all のどれかです: ${lang}`)
    return { langs: lang === 'all' ? [...TTS_LANGS] : [lang] }
}

// 撮影に使った gkill のバージョン。撮影が timeline.json に残した `gkill_server: <バージョン>` から読む。
// 残っていないテイク（何も入っていない VM にリリースのインストーラーを入れるところから撮る v1_setup）は飛ばし、バージョンがばらばらなら止める
export function captureVersion(timelines) {
    const versions = new Set()
    for (const { take, sampleData } of timelines) {
        if (sampleData === undefined || sampleData === null) continue
        const match = /^gkill_server:\s*v?(\d+\.\d+\.\d+)\b/m.exec(sampleData)
        if (!match) throw new Error(`${take} の timeline.json の sampleData からバージョンを読めません: ${sampleData}`)
        // 公開の前の下見で撮ったもの。公開したバージョンと取り違えないように止める
        if (/^-dev\b/.test(sampleData.slice(match.index + match[0].length))) throw new Error(`${take} は開発版の gkill で撮ったものです。公開したバージョンで撮り直してください: ${match[0]}-dev`)
        versions.add(match[1])
    }
    if (versions.size !== 1) throw new Error(versions.size === 0 ? '撮影に使ったバージョンの記録がありません' : `撮影に使ったバージョンがそろっていません: ${[...versions].join(' / ')}`)
    return [...versions][0]
}

// 概要欄。texts は narration/youtube.<lang>.json、chapters は合成が作った時刻表の中身
export function buildDescription({ lang, video, texts, version, chapters }) {
    const { labels, common, creditNotes } = texts
    const { summary, notes } = texts.videos[video]
    const sections = [
        [...summary, '', ...common],
        [labels.download, 'https://github.com/mt3hr/gkill/releases/latest', labels.source, 'https://github.com/mt3hr/gkill'],
        [labels.chapters, chapters.trim()],
        [labels.notes, ...[...notes, ...texts.notes].map((note) => `${labels.bullet}${note.replaceAll('{version}', `v${version}`)}`)],
        [labels.credits, ...creditRows(lang).flatMap(({ label, lines }) => [`${label}: ${lines[0]}`, ...lines.slice(1)]), ...creditNotes],
    ]
    return sections.map((lines) => lines.join('\n')).join('\n\n') + '\n'
}

// YouTube が受け取らない文面を、上げる前に止める
export function checkYoutubeText({ title, description }) {
    if (title.trim() === '') throw new Error('タイトルが空です')
    if ([...title].length > YOUTUBE_LIMITS.titleChars) throw new Error(`タイトルが長すぎます（${[...title].length} 文字。上限 ${YOUTUBE_LIMITS.titleChars}）: ${title}`)
    const bytes = Buffer.byteLength(description, 'utf8')
    if (bytes > YOUTUBE_LIMITS.descriptionBytes) throw new Error(`概要欄が長すぎます（${bytes} バイト。上限 ${YOUTUBE_LIMITS.descriptionBytes}）: ${title}`)
    if (/[<>]/.test(title + description)) throw new Error(`タイトルと概要欄に < と > は使えません: ${title}`)
    const left = /\{[a-z]+\}/i.exec(title + description)
    if (left) throw new Error(`置き換えられていないプレースホルダーが残っています: ${left[0]}（${title}）`)
}

function writeLang(lang) {
    const texts = JSON.parse(fs.readFileSync(path.join(here, 'narration', `youtube.${lang}.json`), 'utf8'))
    const version = captureVersion(Object.values(VIDEOS).flat().map((take) => {
        const file = path.join(repoRoot, 'build', 'video', 'takes', take, lang, 'timeline.json')
        return { take, sampleData: JSON.parse(fs.readFileSync(file, 'utf8')).sampleData }
    }))
    const outDir = path.join(repoRoot, 'build', 'video', 'youtube', lang)
    fs.rmSync(outDir, { recursive: true, force: true })
    fs.mkdirSync(outDir, { recursive: true })
    for (const video of Object.keys(VIDEOS)) {
        const from = path.join(repoRoot, 'build', 'video', 'out', video, lang, `${video}.${lang}`)
        const to = path.join(outDir, `${VIDEO_FILES[video]}.${lang}`)
        // 時刻表は合成がいちばん後に書くもの。無ければ途中で止まった合成なので、mp4 があっても使わない
        if (!fs.existsSync(`${from}.chapters.txt`)) throw new Error(`つないだ動画がそろっていません: ${from}（先に intro_video_compose -- --all --lang ${lang} で作ってください）`)
        const title = texts.videos[video].title
        const description = buildDescription({ lang, video, texts, version, chapters: fs.readFileSync(`${from}.chapters.txt`, 'utf8') })
        checkYoutubeText({ title, description })
        for (const ext of ['mp4', 'srt']) fs.copyFileSync(`${from}.${ext}`, `${to}.${ext}`)
        fs.writeFileSync(`${to}.title.txt`, `${title}\n`)
        fs.writeFileSync(`${to}.description.txt`, description)
    }
    fs.writeFileSync(path.join(outDir, 'playlist.txt'), `${texts.playlist.title}\n\n${texts.playlist.description}\n`)
    console.log(`YouTube 用の一式を書き出しました: ${outDir}（gkill v${version} の画面）`)
}

function isDirectRun() {
    if (!process.argv[1]) return false
    const a = path.resolve(process.argv[1])
    const b = fileURLToPath(import.meta.url)
    return process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b
}
if (isDirectRun()) {
    try {
        for (const lang of parseYoutubeArgs(process.argv.slice(2)).langs) writeLang(lang)
    } catch (e) {
        console.error(e.message)
        process.exit(1)
    }
}
