/**
 * 記録の中のクリックで、ブラウザの動作（リンクを開く・チェックを切り替える）を残すかどうか。
 *
 * 記録の親（kyou-view.vue・kyou-list-view.vue）は、中のクリックに preventDefault() を呼ぶ。
 * ファイル名とブックマークの URL は href を持ちながら自分で window.open も呼ぶので、呼ばないと同じリンクが2つ開く。
 * 一方、チェックボックスに呼ぶと、ブラウザが input の checked だけを押す前の値へ戻し、見た目と食い違う。
 *
 * そこで、ブラウザの動作が要る子が keep_click_default() でそのクリックを覚えさせ、親は prevent_click_default() を呼ぶ。
 * stopPropagation() ではないので、行や列の選択は今までどおり動く（ADR-0431）。
 */

// イベントが終われば自動で消えるように、イベントそのものを弱い参照で持つ
const kept_click_events = new WeakSet<Event>()

/** このクリックは、ブラウザの動作を残す。親へ伝わる前に（await より前に）呼ぶこと */
export function keep_click_default(e: Event): void {
    kept_click_events.add(e)
}

/** 記録の親が使う。残すと決めたクリックでなければ、ブラウザの動作を止める */
export function prevent_click_default(e: Event): void {
    if (!kept_click_events.has(e)) {
        e.preventDefault()
    }
}
