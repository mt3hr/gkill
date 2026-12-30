import { getCurrentInstance, onBeforeUnmount, onMounted, type Ref, watch } from "vue"

/**
 * Dialog history stack manager (lightweight, router-friendly)
 * + reset_dialog_history()
 * + Back closes topmost dialog first when dialogs are open.
 *
 * 案C: ×ボタン/Escape も close_dialog_via_history() で「ブラウザバック相当」に一本化。
 * - close_dialog_via_history(ref) は history.go(-1) を発行し、popstate ハンドラが
 *   ref を false にする。ブラウザバックと完全に同じ経路になるため、
 *   バックスタックに使用済みエントリが残らない。
 * - onClosed オプション: 閉じた原因を問わず(バック/×/Escape/リセット)ちょうど1回
 *   呼ばれる。'closed' emit はここに一本化する(hide() 内での emit は削除)。
 *   これにより「emit → 親が unmount → post-flush watcher が破棄され巻き戻し漏れ」
 *   の競合も構造的に消える。
 * - 注意: iframe 内ナビゲーションで joint history entry を作るダイアログ
 *   (help/tutorial/plugin-config)は close_dialog_via_history を使ってはならない。
 *   go(-1) が iframe 側の履歴を巻いてしまい top-level popstate が発火しないため。
 *   それらは従来通り ref を直接 false にする(プログラム的クローズ分岐が
 *   unmount で iframe が消えた後に巻き戻すので、joint entry ごと消えて安全)。
 *   開いたままの iframe の URL も差し替えない(手前のダイアログが閉じなくなる)。
 *   :key に URL を渡して作り直す。
 *
 * Extra:
 * - Escape closes ONLY the topmost dialog (no global "全部閉じる" 問題を回避)
 *
 * Notes:
 * - Forward into dialog states while stack is empty is also blocked.
 */

const MARK = "__gkillDlg"
const DEPTH = "__gkillDlgDepth"

type AnyObj = Record<string, unknown>
function is_obj(v: unknown): v is AnyObj {
  return v !== null && typeof v === "object"
}
function is_dialog_state(state: unknown): boolean {
  return is_obj(state) && state[MARK] === true && typeof state[DEPTH] === "number"
}
function strip_dialog_keys(state: unknown): unknown {
  if (!is_obj(state)) return state
  if (!(MARK in state) && !(DEPTH in state)) return state
  const { [MARK]: _m, [DEPTH]: _d, ...rest } = state
  return rest
}
function with_dialog_markers(base: unknown, depth: number): AnyObj {
  const b: AnyObj = is_obj(base) ? (base as AnyObj) : {}
  return { ...b, [MARK]: true, [DEPTH]: depth }
}

// --- Global stack (module singleton) ---
type Entry = { id: string; dialog: Ref<boolean> }
const stack: Entry[] = []

export type UseDialogHistoryStackOptions = {
  // 閉じたとき(バック/×/Escape/リセットを問わず)にちょうど1回呼ばれる。
  // 'closed' emit の一本化用。unmount による強制クローズでは呼ばれない。
  onClosed?: () => void
  /**
   * いま閉じてよいか。false を返す間は**ブラウザバックでも Escape でも閉じない**。
   *
   * 「HTML で出力」のように、閉じられると返ってきた応答の行き先が無くなるものに使う。
   * × ボタンは各ダイアログの hide() が自分で見るが、バックと Escape は
   * この仕組みが閉じるので、ここで止めないと閉じてしまう。
   */
  canClose?: () => boolean
  /**
   * ブラウザバックを、閉じる代わりにダイアログの中で使うか。true を返したらダイアログは閉じない。
   *
   * 中で画面を進めていくダイアログ（似た記録をたどる一覧）が、1つ前の画面へ戻すのに使う。
   * 進むたびに履歴を足す方式にすると、× で閉じるときに足した数だけ巻き戻すことになる。
   * × と Escape は閉じる操作なので、ここは通らない。
   */
  onBack?: () => boolean
  /**
   * ブラウザバック・Escape で閉じる前に呼ぶ。true を返したら閉じない（呼ばれた側が確認を出す）。
   *
   * 追加・編集のダイアログが、入力した内容があるのに閉じられそうになったとき確認するのに使う
   * （use-discard-changes-guard.ts）。canClose と違い、このダイアログが最前面のときだけ見る。
   * 奥に積まれていても、手前のダイアログのバックや Escape は止めない。
   * × はダイアログ自身が確認するので、ここは通らない。長押しで一度に何段も戻ったときも見ない。
   */
  interceptClose?: () => boolean
}
const back_handler_map = new WeakMap<object, () => boolean>()
const onClosedMap = new WeakMap<object, () => void>()
const can_close_map = new WeakMap<object, () => boolean>()
const intercept_close_map = new WeakMap<object, () => boolean>()

/** 積まれているダイアログに「閉じてはいけない」ものがあるか */
function has_blocked_dialog(): boolean {
  for (let i = 0; i < stack.length; i++) {
    const can_close = can_close_map.get(stack[i].dialog as unknown as object)
    if (can_close && !can_close()) {
      return true
    }
  }
  return false
}

// --- Pending open tracking (setTimeout-based push delay) ---
// By deferring history.pushState to a macro-task (setTimeout 0), any iframe
// navigations triggered during the same render cycle (also macro-tasks, but
// queued earlier) complete first at the pre-dialog top-level state.
// This prevents their joint session history entries from landing after the
// dialog's push entry, which would cause popstate to not fire on back and
// require 2 back presses to close the dialog.
let open_seq_counter = 0
const pending_open_seq_map = new WeakMap<object, number>()

function schedule_open(id: string, dialog: Ref<boolean>, ref_obj: object): void {
  const seq = ++open_seq_counter
  pending_open_seq_map.set(ref_obj, seq)
  setTimeout(() => {
    if (pending_open_seq_map.get(ref_obj) !== seq) return
    pending_open_seq_map.delete(ref_obj)
    if (!dialog.value) return
    if (nav_in_flight()) {
      queue_open(id, dialog)
      return
    }
    const existing_idx = stack.findIndex((e) => e.id === id)
    if (existing_idx >= 0) {
      const [e] = stack.splice(existing_idx, 1)
      stack.push(e)
    } else {
      stack.push({ id, dialog })
    }
    push_dialog_history(stack.length)
  }, 0)
}

// Identity helpers
const ref_id_map = new WeakMap<object, string>()
let ref_id_seq = 0
function get_ref_id(r: object): string {
  const existing = ref_id_map.get(r)
  if (existing) return existing
  const id = `dlg_${(++ref_id_seq).toString(16)}`
  ref_id_map.set(r, id)
  return id
}

// Prevent multi-registration for same Ref<boolean>
const watched_refs = new WeakSet<object>()

// --- 最前面のダイアログを閉じるための対応付け ---
//
// バックと Escape は `stack` の末尾を閉じる。ダイアログはクリックで前面へ出せる
// （use-floating-dialog.ts の z_order）ので、「積んだ順の末尾」と
// 「見た目の最前面」がずれる。ずれたままだと、奥のダイアログをバックで閉じてしまう。
//
// `useDialogHistoryStack` と `useFloatingDialog` は同じコンポーネントの setup で
// 呼ばれるので、コンポーネントインスタンスをキーにして両者を結ぶ。
const ref_owner_map = new WeakMap<object, object>()

/**
 * 前面へ出たダイアログ（とその子孫）の履歴エントリを末尾へ移す。
 *
 * 引数は奥から手前の順。相対順を保ったまま末尾へ積み直すので、
 * 親を前面へ出しても、その親から開いた確認ダイアログは親より手前に残る。
 */
export function raise_dialog_history_entries(owners: ReadonlyArray<object>): void {
  if (owners.length === 0) return

  const moved: Entry[] = []
  for (const owner of owners) {
    const entry = stack.find((e) => ref_owner_map.get(e.dialog as unknown as object) === owner)
    if (entry && !moved.includes(entry)) moved.push(entry)
  }
  if (moved.length === 0) return

  // すでに同じ並びで末尾に居るなら触らない
  const tail_start = stack.length - moved.length
  let already_top = true
  for (let i = 0; i < moved.length; i++) {
    if (stack[tail_start + i] !== moved[i]) {
      already_top = false
      break
    }
  }
  if (already_top) return

  for (const entry of moved) {
    stack.splice(stack.indexOf(entry), 1)
  }
  stack.push(...moved)
}

// When we close a dialog because of popstate, watcher should NOT call history.go again.
const closing_from_pop = new WeakSet<object>()
// When we close because of reset_dialog_history, watcher should NOT call history.go again.
const closing_from_reset = new WeakSet<object>()

// --- Race protection: queue opens while a history navigation is pending ---
let pending_nav = 0 // 自分で履歴を戻した分。受信した popstate イベントを無視する回数
const queued_opens: Array<{ id: string; dialog: Ref<boolean> }> = []

// --- 案C: history 駆動クローズの管理 ---
// close_dialog_via_history() が発行した go(-1) のうち完了待ちの数。届いた popstate は
// (pending_nav と違い)通常の back と同じように処理される。
let pending_close_nav = 0
// 閉じる対象として指定されたダイアログ (FIFO)。popstate 側で最優先で閉じる。
// これにより「最上位以外の×」も正しいダイアログが閉じる。
const pending_close_targets: object[] = []
// 閉じるための go(-1) を最後に呼んだ時刻。届かなかったときにやり直してよいかを決める
const close_requested_at = new WeakMap<object, number>()
const CLOSE_RETRY_AFTER_MS = 1000

/** 閉じるための go(-1) を呼ぶ */
function request_close_nav(ref_obj: object): void {
  close_requested_at.set(ref_obj, performance.now())
  history.go(-1)
}

/**
 * 閉じる途中のまま、go(-1) の popstate が届いていないか。
 *
 * 開いているヘルプ（iframe）の中でリンクを押すと、履歴がこのダイアログより後ろに増える。
 * go(-1) は iframe の中を戻すのに使われ、popstate は届かない。
 * 時間が過ぎただけで自動でやり直すと、画面が重くて遅れているだけのときに2つ戻るので、
 * 利用者がもう一度閉じようとしたときにだけ見る。連打は CLOSE_RETRY_AFTER_MS で除く。
 */
function is_close_stalled(ref_obj: object): boolean {
  if (pending_close_targets.indexOf(ref_obj) < 0) return false
  return performance.now() - (close_requested_at.get(ref_obj) ?? 0) >= CLOSE_RETRY_AFTER_MS
}

/** Escape で次に閉じるダイアログ。閉じる途中のものは飛ばすので、連打で順に閉じられる */
function find_top_closable_dialog(): Ref<boolean> | null {
  for (let i = stack.length - 1; i >= 0; i--) {
    const ref_obj = stack[i].dialog as unknown as object
    if (pending_close_targets.indexOf(ref_obj) >= 0 && !is_close_stalled(ref_obj)) continue
    return stack[i].dialog
  }
  return null
}
// close_dialog_via_history の完了待ち Promise
const close_waiters = new Map<object, { promise: Promise<void>; resolve: () => void }>()

function waiter_for(ref_obj: object): Promise<void> {
  const existing = close_waiters.get(ref_obj)
  if (existing) return existing.promise
  let resolve!: () => void
  const promise = new Promise<void>((r) => {
    resolve = r
  })
  close_waiters.set(ref_obj, { promise, resolve })
  return promise
}
function resolve_close_waiter(ref_obj: object): void {
  const w = close_waiters.get(ref_obj)
  if (!w) return
  close_waiters.delete(ref_obj)
  w.resolve()
}

function nav_in_flight(): boolean {
  return pending_nav > 0 || pending_close_nav > 0
}

function queue_open(id: string, dialog: Ref<boolean>) {
  const idx = queued_opens.findIndex((x) => x.id === id)
  if (idx >= 0) queued_opens.splice(idx, 1)
  queued_opens.push({ id, dialog })
}

// ダイアログの履歴エントリを積んだときの URL。エントリは URL を変えない
let dialog_page_href = ""
// 別の画面まで戻る popstate を後続のリスナーに渡したか
let passed_other_page = false

/**
 * 後続の popstate リスナー（vue-router と、その先の Vuetify のオーバーレイ）に見せない。
 *
 * URL が変わらない戻る・進むは、ダイアログの開閉だけなので vue-router が知る必要は無い。
 * 履歴の長押しなどで別の画面まで戻ったときは、vue-router が画面を切り替えるので渡す。
 * 渡した戻るを取り消して元の URL へ帰ってきたときも、vue-router の画面を戻すために渡す。
 */
function hide_from_later_listeners(e: Event): void {
  if (location.href !== dialog_page_href) {
    passed_other_page = true
    return
  }
  if (passed_other_page) {
    passed_other_page = false
    return
  }
  e.stopImmediatePropagation()
}

function push_dialog_history(depth: number) {
  dialog_page_href = location.href
  passed_other_page = false
  const base = history.state
  history.pushState(with_dialog_markers(base, depth), "")
}

function flush_queued_opens() {
  if (nav_in_flight() || queued_opens.length === 0) return
  const items = queued_opens.splice(0, queued_opens.length)

  for (const it of items) {
    if (it.dialog.value !== true) continue

    const existing_idx = stack.findIndex((e) => e.id === it.id)
    if (existing_idx >= 0) {
      const [e] = stack.splice(existing_idx, 1)
      stack.push(e)
    } else {
      stack.push({ id: it.id, dialog: it.dialog })
    }

    push_dialog_history(stack.length)
  }
}

function clear_dialog_keys_from_current_state() {
  if (stack.length !== 0) return
  const cleaned = strip_dialog_keys(history.state)
  if (cleaned === history.state) return
  history.replaceState(cleaned, "")
}

// --- reset waiters ---
let reset_waiters: Array<() => void> = []
function resolve_reset_waiters() {
  if (reset_waiters.length === 0) return
  const ws = reset_waiters
  reset_waiters = []
  for (const w of ws) w()
}

// ナビゲーション完了後の共通後始末
function after_nav_settled(): void {
  if (nav_in_flight()) return
  if (stack.length === 0) clear_dialog_keys_from_current_state()
  flush_queued_opens()
  resolve_reset_waiters()
}

/**
 * Close all dialogs and rewind browser history by the dialog depth.
 */
export function reset_dialog_history(): Promise<void> {
  if (!nav_in_flight() && stack.length === 0) return Promise.resolve()

  const depth = stack.length
  return new Promise<void>((resolve) => {
    reset_waiters.push(resolve)

    if (depth <= 0) {
      if (!nav_in_flight()) resolve_reset_waiters()
      return
    }

    const entries = stack.slice()
    // Clear stack immediately to avoid double-close by popstate order.
    stack.length = 0

    for (let i = entries.length - 1; i >= 0; i--) {
      const ref_obj = entries[i].dialog as unknown as object
      closing_from_reset.add(ref_obj)
      entries[i].dialog.value = false
    }

    // 実行中の「履歴を戻して閉じる処理」は既に1エントリずつ消費する。
    // その分を差し引いて履歴を戻し、届く popstate はすべて無視する。
    // 注意: popstate は「エントリ数」ではなく「トラバーサル数」だけ発火する。
    // go(-N) は N エントリ戻っても popstate 1回なので、無視する回数も
    // トラバーサル単位で数える (エントリ数で数えると N>=2 で pending_nav が余って
    // 0 に戻らず、reset_dialog_history の Promise が永遠に resolve しなくなる)。
    const in_flight = pending_close_nav
    pending_close_nav = 0
    pending_close_targets.length = 0
    const go_delta = Math.max(0, depth - in_flight)
    pending_nav += in_flight + (go_delta > 0 ? 1 : 0)
    if (go_delta > 0) history.go(-go_delta)
  })
}

/**
 * ダイアログを「ブラウザバック相当」で閉じる (案C)。
 * 履歴エントリを1つ消費する go(-1) を発行し、popstate ハンドラが ref を
 * false にする。ブラウザバック(①)と×ボタン(②)が完全に同一経路になる。
 * - 履歴に積まれる前(pending/queued open)なら直接 false にする。
 * - useDialogHistoryStack 未登録の ref も直接 false にする。
 * - 戻り値は実際に閉じ終わったとき(watcher 処理後)に resolve する。
 * - iframe 内ナビゲーションで joint history entry を作るダイアログには使用禁止
 *   (ファイル先頭コメント参照)。
 */
export function close_dialog_via_history(dialog: Ref<boolean>): Promise<void> {
  const ref_obj = dialog as unknown as object
  if (!dialog.value) return Promise.resolve()

  if (!watched_refs.has(ref_obj)) {
    dialog.value = false
    return Promise.resolve()
  }

  const id = get_ref_id(ref_obj)
  const in_stack = stack.findIndex((e) => e.id === id) >= 0
  if (!in_stack) {
    // まだ pushState されていない: 直接閉じる (watcher 側でキャンセル処理される)
    const p = waiter_for(ref_obj)
    dialog.value = false
    return p
  }

  if (pending_close_targets.indexOf(ref_obj) >= 0) {
    // 前の go(-1) の分をまだ待っているので、pending_close_nav は増やさない
    if (is_close_stalled(ref_obj)) request_close_nav(ref_obj)
    return waiter_for(ref_obj)
  }

  const p = waiter_for(ref_obj)
  pending_close_targets.push(ref_obj)
  pending_close_nav++
  request_close_nav(ref_obj)
  return p
}

// Public helper: close only the topmost dialog (history 駆動)。
export function close_top_dialog(): boolean {
  const dialog = find_top_closable_dialog()
  if (dialog === null) return false
  close_dialog_via_history(dialog)
  return true
}

/** このダイアログより手前にあるダイアログを、手前から順に全部閉じる（閉じられないものが残っていれば何もしない） */
export async function close_dialogs_above(dialog: Ref<boolean>): Promise<void> {
  while (!has_blocked_dialog()) {
    const top = stack[stack.length - 1]
    if (!top || top.dialog === dialog || !stack.some((e) => e.dialog === dialog)) return
    await close_dialog_via_history(top.dialog)
  }
}

// --- Back handling ---
// When no dialogs are open, do not consume back navigation.
// This allows normal browser/PWA behavior (including app close in standalone mode).
const back_only_enabled = false
let back_only_bounce_pending = 0 // prevents infinite loops when we call history.go(1)

// --- popstate handling ---
/**
 * popstate のリスナーを登録する。**router/index.ts が createWebHistory() より前に呼ぶこと。**
 *
 * ブラウザは window に直接届くイベントのリスナーを、capture の指定に関係なく登録した順に呼ぶ。
 * vue-router が先に登録すると、下の hide_from_later_listeners は何も止められない。
 * すると、列の読み込み中表示（Vuetify のオーバーレイ）が出ている間に1枚閉じたとき、
 * オーバーレイが vue-router の「戻る」を取り消させ、vue-router がもう1回 go(-1) を呼んで
 * 残りのダイアログまで閉じる。
 */
export function install_dialog_history_pop_listener(): void {
  ensure_pop_listener_installed()
}

let pop_listener_installed = false
function ensure_pop_listener_installed() {
  if (pop_listener_installed) return
  pop_listener_installed = true

  // リロード直後など、ダイアログが無いのに現在エントリにマーカーが残っている
  // 場合を無害化しておく (残っていると×クローズの深さ判定が狂う)
  if (stack.length === 0) clear_dialog_keys_from_current_state()

  window.addEventListener(
    "popstate",
    (e) => {
      // A) If this popstate was caused by our own history.go(+/-), swallow it.
      //    D と同じく後続のリスナー（vue-router・Vuetify のオーバーレイ）にも見せない。
      //    見せると vue-router が同じルートへの「戻る」として遷移を始め、そのとき
      //    開いているオーバーレイ（一覧の読み込み中表示など）の closeOnBack が遷移を
      //    中止し、中止された戻るを取り消すために vue-router が go(-1) を発行して
      //    残っているダイアログを1枚閉じてしまう（打刻メモ帳で打刻を終了すると、
      //    一覧の再取得で終了ダイアログが閉じる途中に unmount され、ここを通って
      //    打刻メモ帳ごと閉じていた）。ダイアログの履歴エントリは URL を持たない
      //    pushState なので、ルーターが知るべきことは何も無い
      if (pending_nav > 0) {
        hide_from_later_listeners(e)
        pending_nav--
        if (pending_nav === 0) after_nav_settled()
        return
      }

      // 案C: close_dialog_via_history による履歴の移動が完了。
      // 以降は通常のブラウザバックと同じ扱いで処理する。
      if (pending_close_nav > 0) pending_close_nav--

      // B) Back-only bounce (we called history.go(1) to cancel a back)
      if (back_only_bounce_pending > 0) {
        // A と同じく自前の go(1) なので後続に見せない（取り消した戻るは D で止めてある）
        hide_from_later_listeners(e)
        back_only_bounce_pending = 0
        return
      }

      // C) Forward into dialog state while stack is empty: strip markers
      if (stack.length === 0 && is_dialog_state((e as PopStateEvent).state)) {
        history.replaceState(strip_dialog_keys((e as PopStateEvent).state), "")
        after_nav_settled()
        return
      }

      // D) If any dialog is open
      if (stack.length > 0) {
        const new_depth = is_dialog_state((e as PopStateEvent).state)
          ? ((e as PopStateEvent).state as AnyObj)[DEPTH] as number
          : 0

        // 開閉は下でこの仕組みが行う。vue-router に見せると、A のコメントのとおり余分に閉じる
        hide_from_later_listeners(e)

        // Forward: depth in new state >= current stack → don't close
        if (new_depth >= stack.length) {
          history.replaceState(
            with_dialog_markers(strip_dialog_keys((e as PopStateEvent).state), stack.length),
            ""
          )
          after_nav_settled()
          return
        }

        // Back: 深さの差分だけ閉じる (長押しジャンプで複数エントリ戻った場合も
        // 追従する)。close_dialog_via_history のターゲットがあれば最優先で閉じる。

        // 閉じてはいけないダイアログが積まれているなら、1つも閉じずに戻るを取り消す。
        // 途中まで閉じてから止めると、履歴の深さと stack がずれる
        if (has_blocked_dialog()) {
          back_only_bounce_pending = 1
          history.go(1)
          return
        }

        // 1つだけ戻ったとき（× や Escape ではない）は、最前面のダイアログの中で戻れるかを先に見る。
        // 中で戻ったら、消費した履歴を go(1) で元に戻す
        if (stack.length - new_depth === 1 && pending_close_targets.length === 0) {
          // 閉じる前の確認を出したら、閉じずに戻るを取り消す
          const intercept_close = intercept_close_map.get(stack[stack.length - 1].dialog as unknown as object)
          if (intercept_close?.()) {
            back_only_bounce_pending = 1
            history.go(1)
            return
          }
          const back_handler = back_handler_map.get(stack[stack.length - 1].dialog as unknown as object)
          if (back_handler?.()) {
            back_only_bounce_pending = 1
            history.go(1)
            return
          }
        }

        let count = stack.length - new_depth
        while (count > 0 && stack.length > 0) {
          let idx = -1
          while (pending_close_targets.length > 0 && idx < 0) {
            const t = pending_close_targets.shift() as object
            idx = stack.findIndex((en) => (en.dialog as unknown as object) === t)
          }
          if (idx < 0) idx = stack.length - 1

          const [entry] = stack.splice(idx, 1)
          const ref_obj = entry.dialog as unknown as object
          if (entry.dialog.value === true) {
            closing_from_pop.add(ref_obj)
            entry.dialog.value = false
          } else {
            // 既に閉じている残骸だった場合は待ちだけ解決する
            resolve_close_waiter(ref_obj)
          }
          count--
        }
        if (stack.length === 0) clear_dialog_keys_from_current_state()
        after_nav_settled()
        return
      }

      // E) Dialog-only mode: when stack is empty, block back navigation.
      //    This keeps the user on the current route; back is reserved for dialogs.
      if (back_only_enabled && stack.length === 0) {
        try {
          (e as PopStateEvent).stopImmediatePropagation?.()
        } catch {
          // ignore
        }

        // Cancel this back by going forward one step.
        // Mark so we don't loop.
        back_only_bounce_pending = 1
        history.go(1)
        return
      }

      after_nav_settled()
    },
    { capture: true } as AddEventListenerOptions,
  )
}

// --- Escape handling (close only topmost) ---

/**
 * ダイアログより手前に Vuetify のメニュー(日付・時刻ピッカー、v-select の候補、コンテキストメニュー)が
 * 開いているか。
 *
 * gkill のダイアログは Teleport の div で、Vuetify の overlay ではないので、Vuetify は
 * メニューのほうが手前にあると知らない。メニューは window の bubble で Escape を受けて自分を閉じるが、
 * このファイルの capture のリスナが先に stopPropagation するとメニューへ届かず、
 * 奥のダイアログのほうが閉じて入力が消えていた(時刻ピッカーで Escape を押すと追加ダイアログごと閉じる)。
 * 開いているメニューがあるときは、Escape をメニューに譲る。
 * tooltip は手前にあっても閉じる対象ではないので数えない(v-menu の class で見る)。
 */
export function has_open_vuetify_menu(root: ParentNode = document): boolean {
  return root.querySelector(".v-menu.v-overlay--active") !== null
}

let esc_listener_installed = false
function ensure_esc_listener_installed() {
  if (esc_listener_installed) return
  esc_listener_installed = true

  window.addEventListener(
    "keydown",
    (e: KeyboardEvent) => {
      if (e.key !== "Escape") return
      if (e.repeat) return
      if (stack.length === 0) return

      // popstate の処理中にさらに閉じるとややこしいので避ける
      if (pending_nav > 0) return

      // 閉じてはいけないダイアログが積まれている間は Escape も働かせない
      if (has_blocked_dialog()) return

      // 手前のメニューを先に閉じさせる(Vuetify 側が受けて閉じる)
      if (has_open_vuetify_menu()) return

      e.preventDefault()
      e.stopPropagation()

      // 閉じる前の確認を出したら閉じない（これから閉じるダイアログのぶんだけ見る）
      const closing_dialog = find_top_closable_dialog()
      if (closing_dialog !== null && intercept_close_map.get(closing_dialog as unknown as object)?.()) return

      // 1回の ESC で 1つだけ閉じる (×ボタンと同じく history 駆動)
      close_top_dialog()
    },
    { capture: true },
  )
}

// --- Core hook ---
export function useDialogHistoryStack(
  dialog: Ref<boolean>,
  options?: UseDialogHistoryStackOptions,
): void {
  const ref_obj = dialog as unknown as object
  const id = get_ref_id(ref_obj)

  // 同じコンポーネントの useFloatingDialog と結び付けるためのキー。
  // これで「クリックで前面へ出したダイアログ」をバック/Escape の対象にできる
  const owner = getCurrentInstance() as unknown as object | null
  if (owner !== null) ref_owner_map.set(ref_obj, owner)

  if (options?.onClosed) onClosedMap.set(ref_obj, options.onClosed)
  if (options?.canClose) can_close_map.set(ref_obj, options.canClose)
  if (options?.onBack) back_handler_map.set(ref_obj, options.onBack)
  if (options?.interceptClose) intercept_close_map.set(ref_obj, options.interceptClose)

  if (watched_refs.has(ref_obj)) {
    ensure_pop_listener_installed()
    ensure_esc_listener_installed()
    return
  }
  watched_refs.add(ref_obj)
  ensure_pop_listener_installed()
  ensure_esc_listener_installed()

  const stop = watch(
    dialog,
    (open) => {
      if (open) {
        if (nav_in_flight()) {
          queue_open(id, dialog)
          return
        }
        schedule_open(id, dialog, ref_obj)
        return
      }

      // ---- close ----
      if (closing_from_pop.has(ref_obj)) {
        // close (pop): popstate ハンドラ側で stack から除去済みのことが多い
        closing_from_pop.delete(ref_obj)
        const idx = stack.findIndex((en) => en.id === id)
        if (idx >= 0) stack.splice(idx, 1)
        if (stack.length === 0) clear_dialog_keys_from_current_state()
      } else if (closing_from_reset.has(ref_obj)) {
        // close (reset)
        closing_from_reset.delete(ref_obj)
        if (stack.length === 0) clear_dialog_keys_from_current_state()
      } else if (pending_open_seq_map.has(ref_obj)) {
        // Cancel pending open if dialog closed before setTimeout fired
        pending_open_seq_map.delete(ref_obj)
        if (stack.length === 0) clear_dialog_keys_from_current_state()
      } else {
        const idx = stack.findIndex((en) => en.id === id)
        if (idx >= 0) {
          // Programmatic close (ref 直接書き換え)。該当エントリのみ除去して
          // 1エントリ巻き戻す (上に乗っているダイアログはそのまま維持される)。
          stack.splice(idx, 1)

          const target_idx = pending_close_targets.indexOf(ref_obj)
          if (target_idx >= 0) {
            // close_dialog_via_history による履歴の移動中に直接 false にされた:
            // 二重に戻らず、届く popstate を無視する扱いに変える
            pending_close_targets.splice(target_idx, 1)
            pending_close_nav = Math.max(0, pending_close_nav - 1)
            pending_nav += 1
          } else {
            pending_nav += 1
            history.go(-1)
          }
        } else if (stack.length === 0) {
          clear_dialog_keys_from_current_state()
        }
      }

      resolve_close_waiter(ref_obj)
      onClosedMap.get(ref_obj)?.()
    },
    { flush: "post" },
  )

  onBeforeUnmount(() => {
    stop()
    watched_refs.delete(ref_obj)
    closing_from_pop.delete(ref_obj)
    closing_from_reset.delete(ref_obj)
    pending_open_seq_map.delete(ref_obj)
    onClosedMap.delete(ref_obj)

    if (dialog.value === true) dialog.value = false

    const idx = stack.findIndex((en) => en.id === id)
    if (idx >= 0) stack.splice(idx, 1)

    // 実行中の「閉じるための履歴の移動」は unmount 後に完了するため、無視する扱いに変える
    const target_idx = pending_close_targets.indexOf(ref_obj)
    if (target_idx >= 0) {
      pending_close_targets.splice(target_idx, 1)
      pending_close_nav = Math.max(0, pending_close_nav - 1)
      pending_nav += 1
    }

    if (stack.length === 0) clear_dialog_keys_from_current_state()
    resolve_close_waiter(ref_obj)
  })

  onMounted(() => {
    if (dialog.value === true) {
      if (nav_in_flight()) {
        queue_open(id, dialog)
        return
      }
      schedule_open(id, dialog, ref_obj)
    }
  })
}
