'use strict'

// 地図（Google Maps の JavaScript）を読み込めなかったことの判定と、そのフラグ。
//
// vue3-google-map の GoogleMap は読み込みの失敗を処理しないので、処理されなかった例外として
// global-exception-feed.ts へ渡る。オフラインで地図のある画面を開いただけで、右上に
// 「The Google Maps JavaScript API could not load.」の赤いエラー表示が残っていた。
// 地図の失敗は地図の場所に案内を出し、右上のエラー表示には出さない。
//
// フラグはモジュールに1つ（読み込みはページに1回きりで、どの地図が頼んだ読み込みかは区別できない）。
// 地図の側は「フラグが立っていて、自分の地図がまだ使えない」ときだけ案内を出すので、
// 次の読み込みが成功すれば案内は消える。

import { readonly, ref } from 'vue'

const is_failed = ref(false)

/** 地図を読み込めなかったことがあるか（画面から見る側） */
export const is_google_map_load_failed = readonly(is_failed)

/** 処理されなかった例外が、地図の読み込みの失敗か。文言はローダ（@googlemaps/js-api-loader）が投げるもの */
export function is_google_map_load_error(reason: unknown): boolean {
    return reason instanceof Error
        && reason.message.includes('Google Maps JavaScript API')
        && reason.message.includes('could not load')
}

export function mark_google_map_load_failed(): void {
    is_failed.value = true
}
