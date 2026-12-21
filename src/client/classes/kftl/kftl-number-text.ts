'use strict'

/**
 * 数値の行の読み方。サーバの kftl_number_text.go と同じ結果にする（行ラベルだけに使う。書き込みの判定はサーバ）。
 * 日本語入力のまま打った全角の数字（１２８０）と、3桁ごとの区切り（1,000）を受け付ける。
 */
export function normalize_kftl_number_text(text: string): string {
    const normalized = text.normalize('NFKC').trim().replaceAll('−', '-')
    return /^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$/.test(normalized) ? normalized.replaceAll(',', '') : normalized
}

/** 金額の行用。数値の形に加えて「480円」「¥480」「-¥480」を受け付ける */
export function normalize_kftl_amount_text(text: string): string {
    const without_unit = text.normalize('NFKC').trim().replace(/円$/, '').trim()
    return normalize_kftl_number_text(without_unit.replace(/^([+-]?)¥/, '$1'))
}

/** 整数（金額・気分値）として読む。読めなければ null */
export function parse_kftl_integer(normalized: string): number | null {
    return /^[+-]?[0-9]+$/.test(normalized) ? Number(normalized) : null
}

/** 数値記録の値として読む。JSON の数値として書ける形だけを通す。読めなければ null */
export function parse_kftl_number(normalized: string): number | null {
    if (!/^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$/.test(normalized)) {
        return null
    }
    const value = Number(normalized)
    return Number.isFinite(value) ? value : null
}
