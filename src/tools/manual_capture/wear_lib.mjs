// 腕時計（Wear OS）の画像を撮る道具（wear_capture.mjs）の純粋な部品。テストは src/tools/__tests__/manual_capture.test.mjs。
//
// 撮るのはエミュレータだけ（実機の画面や中身をコピーしないため。シリアルが emulator- で始まる端末だけを使う）。
// 端末の画面は uiautomator の dump（XML）から部品の位置を読んで押す。画面の文字は言語ごとに変わるので、文字ではなく
// 部品の種類（EditText・Button）と並び（上から何番目・左から何番目）で探す。

// マニュアルの言語 → 端末のアプリの言語（cmd locale set-app-locales に渡す）
export const WEAR_LOCALES = { ja: 'ja-JP', en: 'en-US', zh: 'zh-CN', ko: 'ko-KR', es: 'es-ES', fr: 'fr-FR', de: 'de-DE' }

// 時計とスマートフォンのアプリ（applicationId は2つとも同じ。src/wear_os/*/build.gradle.kts）
export const WEAR_PACKAGE = 'com.mt3hr.gkill.wear'
export const WATCH_ACTIVITY = `${WEAR_PACKAGE}/com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.watch.MainActivity`
export const COMPANION_ACTIVITY = `${WEAR_PACKAGE}/com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.companion.MainActivity`

// 気分の確認画面に出す値。星3つ半（左半分で半分付くことを見せる。Web の記録ビューの画像と同じ値）
export const MOOD_VALUE = 7

// `adb devices` の出力から、つながっているエミュレータのシリアルだけを返す（実機・offline・unauthorized は除く）
export function parseAdbDevices(text) {
  return text.split(/\r?\n/)
    .map((line) => line.trim().split(/\s+/))
    .filter(([serial, state]) => serial?.startsWith('emulator-') && state === 'device')
    .map(([serial]) => serial)
}

// getprop ro.build.characteristics の値（例 "nosdcard,watch"）が時計か
export function isWatch(characteristics) {
  return characteristics.split(',').map((s) => s.trim()).includes('watch')
}

// uiautomator の dump（XML）を部品の一覧にする
export function parseUiNodes(xml) {
  const nodes = []
  for (const m of xml.matchAll(/<node\b[^>]*>/g)) {
    const attr = (name) => {
      const a = m[0].match(new RegExp(`\\b${name}="([^"]*)"`))
      return a ? a[1] : ''
    }
    const b = attr('bounds').match(/^\[(\d+),(\d+)\]\[(\d+),(\d+)\]$/)
    if (!b) continue
    const [x1, y1, x2, y2] = b.slice(1).map(Number)
    nodes.push({ cls: attr('class'), text: attr('text'), clickable: attr('clickable') === 'true', x1, y1, x2, y2 })
  }
  return nodes
}

export const center = (n) => ({ x: Math.round((n.x1 + n.x2) / 2), y: Math.round((n.y1 + n.y2) / 2) })

// 時計の最初の画面の入口（上から「記録する」「実行中」「気分記録」）。押せる部品を上から並べて返す
export function watchEntries(nodes) {
  const entries = nodes.filter((n) => n.clickable).sort((a, b) => a.y1 - b.y1)
  if (entries.length !== 3) throw new Error(`時計の最初の画面の入口が3つでない（${entries.length} 個）`)
  return entries
}

// 気分の画面で、値 value（1〜10）になる星の押し場所。
// 星の行は星1つにつき左半分・右半分の押せる部品が2つずつ、計10個並ぶ（LantanaScreen.kt の LantanaStars。左半分 = 2N-1・右半分 = 2N）。
// uiautomator が返す部品の横の位置は、行を画面の中央に寄せる前の位置になっている（実測で半分1つぶん左にずれる）ので、
// 部品からは縦の位置と半分の幅だけを取り、横の位置は「行は画面の中央」（Arrangement.Center）から出す
export function moodTapTarget(nodes, value, screenWidth) {
  if (!Number.isInteger(value) || value < 1 || value > 10) throw new Error(`気分の値は 1〜10: ${value}`)
  const halves = nodes.filter((n) => n.clickable).sort((a, b) => a.x1 - b.x1)
  if (halves.length !== 10) throw new Error(`気分の画面の押し場所が10個でない（${halves.length} 個）`)
  const half = halves[1].x1 - halves[0].x1
  const left = Math.round((screenWidth - half * 10) / 2)
  return { x: left + (value - 1) * half + Math.round(half / 2), y: center(halves[0]).y }
}

// `dumpsys window` の出力から、ロック画面が出ているかを読む。
// 値が見つからないときは「出ていない」とみなさず失敗にする（ロック画面を撮っても気づけないため）
export function isLockScreenShown(dumpsysWindow) {
  const found = dumpsysWindow.match(/\bisKeyguardShowing=(true|false)\b/)
  if (!found) throw new Error('dumpsys window に isKeyguardShowing が無い')
  return found[1] === 'true'
}

// スマートフォンの「gkill wear 設定」の画面で切り抜く範囲（見出し「gkill wear 設定」から「保存 & 接続テスト」まで）。
// 見出しは入力欄より上にある文字の部品。無ければ入力欄から切る。
// 以前は Android 15 以降で見出しがステータスバーと重なって描かれたので入れなかった（いまは MainActivity がバーを避ける）
export function companionClip(nodes, width, padding = 24) {
  const fields = nodes.filter((n) => n.cls === 'android.widget.EditText')
  const button = nodes.filter((n) => n.cls === 'android.widget.Button').sort((a, b) => b.y2 - a.y2)[0]
  if (fields.length === 0 || !button) throw new Error('スマートフォンの設定画面の入力欄かボタンが見つからない')
  const firstField = Math.min(...fields.map((n) => n.y1))
  const title = nodes.filter((n) => n.cls === 'android.widget.TextView' && n.y2 <= firstField).sort((a, b) => a.y1 - b.y1)[0]
  const top = Math.max(0, (title ? title.y1 : firstField) - padding)
  return { x: 0, y: top, width, height: button.y2 + padding - top }
}
