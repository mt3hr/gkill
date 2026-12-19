// 動画の末尾に付けるクレジットの画面（純粋関数）。作者・リポジトリの URL・読み上げの声の表記を、数秒の静止画（無音）で出す。
// 声の表記は利用規約が求めるもの（README の「読み上げ」の表）なので、文面はここに書かず narration.mjs の VOICES から引く
// （声を替えたときに、動画の中の表記だけが古いまま残らないように）。
// compose.mjs の --join が、つないだ動画の最後（字幕の埋め込みあり・なしの両方）に付ける。
import { SUBTITLE_FONTS } from './subtitles.mjs'
import { VOICES } from './narration.mjs'

// 出しておく長さ（仕様値）。YouTube のチャプターの下限（10 秒）より短いので、クレジットだけのチャプターは作らない
export const CREDITS_MS = 4000
// gkill の作者（GitHub のアカウント名）とリポジトリの URL
export const PROJECT = { name: 'gkill', author: 'mt3hr', url: 'github.com/mt3hr/gkill' }

const LABELS = {
    ja: { author: '制作', voice: '読み上げ' },
    en: { author: 'Created by', voice: 'Narration' },
}

// 画面に出す行（見出しと中身）。声の表記が無い言語は、そのまま表記なしの動画を作ったりせず止める
export function creditRows(lang) {
    if (!Object.hasOwn(LABELS, lang)) throw new Error(`未対応の言語です: ${lang}`)
    const credit = VOICES[lang].credit
    if (!Array.isArray(credit) || credit.length === 0) throw new Error(`読み上げの声の表記がありません（narration.mjs の VOICES.${lang}.credit）`)
    return [
        { label: LABELS[lang].author, lines: [PROJECT.author] },
        { label: LABELS[lang].voice, lines: credit },
    ]
}

export function escapeHtml(text) {
    return String(text).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)
}

// クレジットの画面の HTML。compose.mjs が #shot を画面と同じ大きさの PNG に描く
export function creditsHtml({ lang, iconDataUrl, width, height }) {
    const rows = creditRows(lang).map(({ label, lines }) => {
        const [first, ...rest] = lines.map(escapeHtml)
        return `<dt>${escapeHtml(label)}</dt><dd>${first}${rest.map((line) => `<small>${line}</small>`).join('')}</dd>`
    }).join('')
    return `<!doctype html><html lang="${lang}"><head><meta charset="utf-8"><style>
body { margin: 0 }
#shot { box-sizing: border-box; width: ${width}px; height: ${height}px; display: flex; flex-direction: column; align-items: center; justify-content: center;
  background: #16202c; color: #fff; font-family: '${SUBTITLE_FONTS[lang]}', sans-serif }
img { width: 144px; height: 144px; border-radius: 28px }
h1 { margin: 28px 0 0; font-size: 84px; font-weight: 600; line-height: 1.1 }
p { margin: 12px 0 72px; font-size: 40px; color: #9fc3ff }
dl { margin: 0; display: grid; grid-template-columns: max-content max-content; gap: 24px 40px; font-size: 38px; line-height: 1.3 }
dt { color: #a9b4c0; text-align: right } dd { margin: 0 }
small { display: block; margin-top: 8px; font-size: 26px; color: #c9d1d9 }
</style></head><body><div id="shot"><img src="${iconDataUrl}" alt=""><h1>${escapeHtml(PROJECT.name)}</h1><p>${escapeHtml(PROJECT.url)}</p><dl>${rows}</dl></div></body></html>`
}

// 静止画を、テイクの合成と同じ設定（encode）の動画にする ffmpeg の引数。音は無音を入れる
// （音声の無い部品を混ぜると、つないだ動画の音声の流れがそこで途切れる）
export function creditsFfmpegArgs({ pngFile, fps, encode, out }) {
    return [
        '-hide_banner', '-loglevel', 'error', '-y',
        '-framerate', String(fps), '-loop', '1', '-i', pngFile,
        '-f', 'lavfi', '-i', 'anullsrc=r=48000:cl=stereo',
        '-filter_complex', '[0:v]format=yuv420p[v]',
        '-map', '[v]', '-map', '1:a', ...encode, out,
    ]
}

// つなぐ部品が同じ設定でエンコードされているかを確かめる。-c copy のつなぎは、デコーダーの設定（extradata）を最初の部品の分しか
// 残さないので、違うものを混ぜると ffmpeg は成功したのに途中から映像が崩れる
export function checkSameStreams(parts) {
    const [first, ...rest] = parts
    for (const part of rest) {
        const a = JSON.stringify(first.streams)
        const b = JSON.stringify(part.streams)
        if (a !== b) throw new Error(`エンコードの設定が違う部品はつなげません（--all で全部作り直してください）\n  ${first.file}: ${a}\n  ${part.file}: ${b}`)
    }
}
