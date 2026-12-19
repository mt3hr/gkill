// 撮る場面の一覧。マニュアルのページごとのファイルを足したら、ここにも並べる。
// 各ファイルは場面の配列か、言語ごとに場面を作る関数 ({ t, lang }) => 場面の配列 を default で出す
// （t は src/locales/<lang>.json の表示文字列を取得する。画面の文字で要素を探す場面は関数にして、文字を直書きしない）。
import check from './check.mjs'
import dnote from './dnote.mjs'
import kftl from './kftl.mjs'
import mi from './mi.mjs'
import playing from './playing.mjs'
import rykv from './rykv.mjs'
import simpleRecordView from './simple-record-view.mjs'

const MODULES = [simpleRecordView, dnote, kftl, mi, playing, rykv, check]

// lang の場面の一覧
export function scenesFor({ t, lang }) {
  return MODULES.flatMap((m) => (typeof m === 'function' ? m({ t, lang }) : m))
}
