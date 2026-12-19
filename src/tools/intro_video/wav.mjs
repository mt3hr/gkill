// WAV（16 ビット PCM）を読み書きする純粋関数。読み上げの音声を、字幕の区切りごとに作ってから間を挟んでつなぎ、
// 場面の開始時刻に置いて1本の音声にする。ffmpeg のフィルターでつなぐより、ここで組んだほうが時刻を確かめやすい。
// 扱うのは同じ形式（サンプリング周波数・チャンネル数）どうしだけ。違う形式が混ざったらそのまま変換せずに例外を投げる。

// WAV を読む。fmt と data 以外のチャンク（LIST など）は読み飛ばす
export function parseWav(buffer) {
    const buf = Buffer.from(buffer)
    if (buf.length < 12 || buf.toString('ascii', 0, 4) !== 'RIFF' || buf.toString('ascii', 8, 12) !== 'WAVE') throw new Error('WAV ではありません（RIFF/WAVE の見出しがない）')
    let format = null
    let data = null
    for (let offset = 12; offset + 8 <= buf.length;) {
        const id = buf.toString('ascii', offset, offset + 4)
        const size = buf.readUInt32LE(offset + 4)
        const body = offset + 8
        if (id === 'fmt ') {
            format = { audioFormat: buf.readUInt16LE(body), channels: buf.readUInt16LE(body + 2), sampleRate: buf.readUInt32LE(body + 4), bitsPerSample: buf.readUInt16LE(body + 14) }
        } else if (id === 'data') {
            // 書き出し中に止めた WAV などで、大きさの欄が実際より大きいことがある。ある分だけ読む
            data = buf.subarray(body, Math.min(body + size, buf.length))
        }
        // チャンクは偶数の境界にそろえて並ぶ
        offset = body + size + (size % 2)
    }
    if (!format || !data) throw new Error('WAV に fmt か data のチャンクがありません')
    if (format.audioFormat !== 1 || format.bitsPerSample !== 16) throw new Error(`16 ビット PCM の WAV だけを扱えます（形式 ${format.audioFormat}、${format.bitsPerSample} ビット）`)
    const blockAlign = format.channels * 2
    return { sampleRate: format.sampleRate, channels: format.channels, data: data.subarray(0, data.length - (data.length % blockAlign)) }
}

export function encodeWav({ sampleRate, channels, data }) {
    const header = Buffer.alloc(44)
    header.write('RIFF', 0, 'ascii')
    header.writeUInt32LE(36 + data.length, 4)
    header.write('WAVE', 8, 'ascii')
    header.write('fmt ', 12, 'ascii')
    header.writeUInt32LE(16, 16)
    header.writeUInt16LE(1, 20)
    header.writeUInt16LE(channels, 22)
    header.writeUInt32LE(sampleRate, 24)
    header.writeUInt32LE(sampleRate * channels * 2, 28)
    header.writeUInt16LE(channels * 2, 32)
    header.writeUInt16LE(16, 34)
    header.write('data', 36, 'ascii')
    header.writeUInt32LE(data.length, 40)
    return Buffer.concat([header, data])
}

export function wavDurationMs(wav) {
    return Math.round(frameCount(wav) * 1000 / wav.sampleRate)
}

function frameCount(wav) {
    return wav.data.length / (wav.channels * 2)
}

function framesFor(wav, ms) {
    return Math.round(ms * wav.sampleRate / 1000)
}

function assertSameFormat(wavs) {
    const [first] = wavs
    for (const wav of wavs) {
        if (wav.sampleRate !== first.sampleRate || wav.channels !== first.channels) {
            throw new Error(`形式の違う WAV はつなげません（${first.sampleRate} Hz・${first.channels} ch と ${wav.sampleRate} Hz・${wav.channels} ch）`)
        }
    }
}

// 音声を順に、間に gapMs の無音を挟んでつなぐ。各音声の開始位置（ms）も返す（字幕の区切りの時刻に使う）
export function joinWithGaps(wavs, gapMs) {
    if (wavs.length === 0) throw new Error('つなぐ音声がありません')
    assertSameFormat(wavs)
    const [first] = wavs
    const blockAlign = first.channels * 2
    const gap = Buffer.alloc(framesFor(first, gapMs) * blockAlign)
    const parts = []
    const offsetsMs = []
    let frames = 0
    for (const [i, wav] of wavs.entries()) {
        if (i > 0) {
            parts.push(gap)
            frames += gap.length / blockAlign
        }
        offsetsMs.push(Math.round(frames * 1000 / first.sampleRate))
        parts.push(wav.data)
        frames += frameCount(wav)
    }
    return { wav: { sampleRate: first.sampleRate, channels: first.channels, data: Buffer.concat(parts) }, offsetsMs }
}

// いちばん大きいサンプルが peakDb（dBFS）になるよう、全体の音量を上げ下げする。読み上げのエンジンごとに
// 音量がかなり違う（VOICEVOX は Piper より小さい）ので、合成で言語の間の音量をそろえる。無音ならそのまま返す
export function normalizePeak(wav, peakDb) {
    let peak = 0
    for (let i = 0; i < wav.data.length; i += 2) peak = Math.max(peak, Math.abs(wav.data.readInt16LE(i)))
    if (peak === 0) return wav
    const gain = (32767 * 10 ** (peakDb / 20)) / peak
    const data = Buffer.alloc(wav.data.length)
    for (let i = 0; i < wav.data.length; i += 2) {
        data.writeInt16LE(Math.max(-32768, Math.min(32767, Math.round(wav.data.readInt16LE(i) * gain))), i)
    }
    return { ...wav, data }
}

// 長さ totalMs の無音の上に、各音声を atMs の位置に置く。重なったり、はみ出したりしたら投げる
// （場面の長さが読み上げより短い = 撮り直しが要る状態を、警告なしで切り詰めない）
export function placeClips(clips, totalMs) {
    if (clips.length === 0) throw new Error('置く音声がありません')
    assertSameFormat(clips.map((clip) => clip.wav))
    const { sampleRate, channels } = clips[0].wav
    const blockAlign = channels * 2
    const totalFrames = Math.round(totalMs * sampleRate / 1000)
    const out = Buffer.alloc(totalFrames * blockAlign)
    const sorted = [...clips].sort((a, b) => a.atMs - b.atMs)
    let usedUntil = 0
    for (const clip of sorted) {
        const start = Math.round(clip.atMs * sampleRate / 1000)
        const end = start + frameCount(clip.wav)
        if (start < usedUntil) throw new Error(`音声が重なります（${clip.atMs} ms の音声が、前の音声の終わりより前に始まる）`)
        if (start < 0 || end > totalFrames) throw new Error(`音声が動画の長さ（${totalMs} ms）からはみ出します（${clip.atMs} ms から ${wavDurationMs(clip.wav)} ms）`)
        clip.wav.data.copy(out, start * blockAlign)
        usedUntil = end
    }
    return { sampleRate, channels, data: out }
}
