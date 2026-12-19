// E2E の接続先。run-e2e.mjs（npm run test_client_e2e）は空きポートで立てたサーバの URL を
// GKILL_E2E_BASE_URL / GKILL_E2E_VITE_URL で必ず渡すので、下のデフォルト値は使われない。
//
// デフォルト値が使われるのは playwright を直接呼び出したときだけ。そのときに gkill のデフォルトポート（:9999）や
// Vite のデフォルト（:5173）で動いているサーバへ向かわないよう、gkill が使っていないポートをデフォルトにしてある。
// 何も待ち受けていなければ setup のログインが失敗するので、書き込みが他の環境へ届くことはない。
// playwright.config.ts・auth.setup.ts・check-server.ts がここを読む（3か所にデフォルト値を書くとずれる）。
export const E2E_DEFAULT_GKILL_URL = 'http://localhost:9997'
export const E2E_DEFAULT_VITE_URL = 'http://localhost:9996'

export const e2e_gkill_url = new URL(process.env.GKILL_E2E_BASE_URL ?? E2E_DEFAULT_GKILL_URL)
export const e2e_vite_url = new URL(process.env.GKILL_E2E_VITE_URL ?? E2E_DEFAULT_VITE_URL)
