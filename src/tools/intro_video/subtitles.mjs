// 字幕（純粋関数）。説明文（narration/<lang>.json）を字幕の区切りに分け、YouTube へ別に上げる SRT と、
// 埋め込み用の ASS に書き出す。区切りの時刻は、区切りごとに作った読み上げの音声で決まる（narration.mjs の placeNarration）。
// 字幕の埋め込みは ffmpeg の ass フィルター（libass）で行う。SRT をそのまま使って埋め込むと libass のデフォルトの画面（高さ 288）で
// 大きさが決まって扱いにくいので、字幕の埋め込みは VM の画面と同じ大きさを基準にした ASS で書く。

// 1つの字幕に入れる文字数の上限（言語別）。超える説明文は句点 → 読点 → 空白の順で分ける
export const SUBTITLE_LIMITS = { ja: 34, en: 84 }

// 埋め込む字幕の見た目（言語別のフォント。ホストの Windows の標準のフォント）
export const SUBTITLE_FONTS = { ja: 'Yu Gothic UI', en: 'Segoe UI' }

// 説明文を、上限の文字数以下の字幕に分ける。文の終わり（。！？.!?）で区切り、足りなければ読点（、，,;）、
// それでも長ければ空白、最後は文字数で切る。区切りの記号は前の字幕に残す
export function splitNarration(text, maxChars) {
    if (!Number.isInteger(maxChars) || maxChars <= 0) throw new Error(`字幕の文字数の上限が不正です: ${maxChars}`)
    const normalized = String(text ?? '').replace(/\s+/g, ' ').trim()
    if (normalized === '') return []
    // 1つに収まる文どうしは上限までまとめる。分けた文のかけらは、前後の文とはまとめない
    // （前の文に次の文の頭だけが付くと読みにくい）
    const out = []
    let lastWasWhole = false
    for (const sentence of splitKeeping(normalized, /[。！？!?]|\.(?=\s|$)/g)) {
        const parts = []
        pushFitting(parts, sentence, maxChars)
        const packed = packPieces(parts, maxChars)
        if (packed.length === 1 && lastWasWhole) {
            const joined = packPieces([out.at(-1), packed[0]], maxChars)
            out.splice(out.length - 1, 1, ...joined)
        } else {
            out.push(...packed)
        }
        lastWasWhole = packed.length === 1
    }
    return out
}

function pushFitting(out, text, maxChars) {
    if ([...text].length <= maxChars) {
        out.push(text)
        return
    }
    const byComma = splitKeeping(text, /[、，,;；]/g)
    if (byComma.length > 1) {
        for (const part of byComma) pushFitting(out, part, maxChars)
        return
    }
    const bySpace = text.split(' ').filter((word) => word !== '')
    if (bySpace.length > 1) {
        for (const part of packBalanced(bySpace, maxChars)) pushFitting(out, part, maxChars)
        return
    }
    const chars = [...text]
    for (let i = 0; i < chars.length; i += maxChars) {
        const chunk = chars.slice(i, i + maxChars).join('')
        // 句読点や閉じかっこだけが次の字幕に送られるときは、前の字幕に残す（上限を少し超えてよい）
        if (i > 0 && /^[。、，．,.!?！？」』）)]+$/.test(chunk)) out[out.length - 1] += chunk
        else out.push(chunk)
    }
}

// 区切りの記号を前のかけらに残して分ける（空のかけらは捨てる）
function splitKeeping(text, pattern) {
    const parts = []
    let last = 0
    for (const match of text.matchAll(pattern)) {
        const end = match.index + match[0].length
        parts.push(text.slice(last, end))
        last = end
    }
    parts.push(text.slice(last))
    return parts.map((part) => part.trim()).filter((part) => part !== '')
}

// 短いかけらを上限まで1つの字幕にまとめる（日本語は詰めて、英語は空白でつなぐ）
function packPieces(pieces, maxChars, joiner = null) {
    const out = []
    for (const piece of pieces) {
        if (out.length > 0) {
            const joined = out.at(-1) + (joiner ?? separatorBetween(out.at(-1), piece)) + piece
            if ([...joined].length <= maxChars) {
                out[out.length - 1] = joined
                continue
            }
        }
        out.push(piece)
    }
    return out
}

// 英語の字幕の終わりに置かない語（冠詞・前置詞・接続詞など。次の語と切り離すと読みにくい）
const DANGLING_WORDS = new Set(['a', 'an', 'the', 'to', 'of', 'in', 'on', 'at', 'for', 'with', 'by', 'from', 'into', 'and', 'or', 'but', 'that', 'whether', 'if', 'is', 'are'])

function endsDangling(line) {
    return DANGLING_WORDS.has(line.split(' ').at(-1).toLowerCase())
}

// 語を空白でつなぎ、できるだけ同じ長さの字幕に分ける（上限まで詰めると、最後の字幕に2〜3語だけ残る）。
// 同じ数に分けられる中で、冠詞や前置詞で終わる字幕ができない分け方を選ぶ（無ければいちばん長さのそろう分け方）
function packBalanced(words, maxChars) {
    const fewest = packPieces(words, maxChars, ' ')
    const length = [...words.join(' ')].length
    let balanced = null
    for (let limit = Math.ceil(length / fewest.length); limit <= maxChars; limit++) {
        const packed = packPieces(words, limit, ' ')
        if (packed.length !== fewest.length) continue
        balanced ??= packed
        if (!packed.slice(0, -1).some(endsDangling)) return packed
    }
    return balanced ?? fewest
}

// 英語（前が英数字か . , ; ! ? で終わり、後ろが英数字で始まる）は空白でつなぎ、日本語は詰める
function separatorBetween(prev, next) {
    return /[A-Za-z0-9.,;!?]$/.test(prev) && /^[A-Za-z0-9"'(]/.test(next) ? ' ' : ''
}

export function formatSrtTime(ms) {
    const { h, m, s, rest } = splitTime(ms)
    return `${pad(h, 2)}:${pad(m, 2)}:${pad(s, 2)},${pad(rest, 3)}`
}

// ASS の時刻は 1/100 秒まで（H:MM:SS.cc）
export function formatAssTime(ms) {
    const { h, m, s, rest } = splitTime(Math.round(ms / 10) * 10)
    return `${h}:${pad(m, 2)}:${pad(s, 2)}.${pad(Math.floor(rest / 10), 2)}`
}

function splitTime(ms) {
    if (!Number.isFinite(ms) || ms < 0) throw new Error(`字幕の時刻が不正です: ${ms}`)
    const total = Math.round(ms)
    return { h: Math.floor(total / 3600000), m: Math.floor(total / 60000) % 60, s: Math.floor(total / 1000) % 60, rest: total % 1000 }
}

function pad(n, width) {
    return String(n).padStart(width, '0')
}

export function toSrt(cues) {
    return cues.map((cue, i) => `${i + 1}\r\n${formatSrtTime(cue.startMs)} --> ${formatSrtTime(cue.endMs)}\r\n${cue.text}\r\n`).join('\r\n')
}

// 埋め込み用の ASS。画面の大きさ（PlayRes）を動画と同じにして、文字の大きさと余白を画素で決める。
// 字幕は半透明の黒い背景（BorderStyle 3）の上に白で、画面の下（タスクバーの少し上）に置く
export function toAss(cues, { width, height, font, fontSize = 52, marginV = 96 }) {
    const header = [
        '[Script Info]',
        'ScriptType: v4.00+',
        `PlayResX: ${width}`,
        `PlayResY: ${height}`,
        'WrapStyle: 0',
        'ScaledBorderAndShadow: yes',
        '',
        '[V4+ Styles]',
        'Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding',
        // 色は &HAABBGGRR（AA は透明度。00 が不透明）。BorderStyle 3 では OutlineColour が背景の色、Outline が背景の余白
        `Style: Default,${font},${fontSize},&H00FFFFFF,&H00FFFFFF,&H50000000,&H00000000,-1,0,0,0,100,100,0,0,3,14,0,2,160,160,${marginV},1`,
        '',
        '[Events]',
        'Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text',
    ]
    const events = cues.map((cue) => `Dialogue: 0,${formatAssTime(cue.startMs)},${formatAssTime(cue.endMs)},Default,,0,0,0,,${escapeAss(cue.text)}`)
    return [...header, ...events, ''].join('\r\n')
}

// 早送りの表示（「早送り ×8」）の ASS。字幕とは別のファイルにし、字幕を埋め込まない動画にも重ねる（この表示は映像の一部）。
// 右上に小さく出す。spans は早送りを反映した後の時刻（timeline.mjs の applyFastForward）
export function toBadgeAss(spans, { width, height, font, label, fontSize = 40, margin = 40 }) {
    const header = [
        '[Script Info]',
        'ScriptType: v4.00+',
        `PlayResX: ${width}`,
        `PlayResY: ${height}`,
        'WrapStyle: 0',
        'ScaledBorderAndShadow: yes',
        '',
        '[V4+ Styles]',
        'Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding',
        // Alignment 9 が右上。背景の色は字幕と同じ半透明の黒
        `Style: Badge,${font},${fontSize},&H00FFFFFF,&H00FFFFFF,&H50000000,&H00000000,-1,0,0,0,100,100,0,0,3,10,0,9,${margin},${margin},${margin},1`,
        '',
        '[Events]',
        'Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text',
    ]
    // 表示を出さない区間（切る区間。timeline の badge: false）は除く
    const events = spans.filter((span) => span.endMs > span.startMs && span.badge !== false)
        .map((span) => `Dialogue: 0,${formatAssTime(span.startMs)},${formatAssTime(span.endMs)},Badge,,0,0,0,,${escapeAss(`${label} ×${span.factor}`)}`)
    return [...header, ...events, ''].join('\r\n')
}

// ASS の本文で特別な意味を持つ字（{ } は上書きの指定、\ は改行などの指定）を、見た目の近い全角に置き換える
export function escapeAss(text) {
    return String(text).replace(/\\/g, '＼').replace(/\{/g, '｛').replace(/\}/g, '｝').replace(/\r?\n/g, ' ')
}
