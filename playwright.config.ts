import { defineConfig } from '@playwright/test'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { E2E_DEFAULT_GKILL_URL } from './src/client/__tests__/e2e/e2e-urls'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const STORAGE_STATE = path.join(__dirname, 'src/client/__tests__/e2e/.auth/user.json')

export default defineConfig({
  testDir: 'src/client/__tests__/e2e',
  // 生成物は build/ の下へ集める（トレース・スクリーンショットと HTML レポート。どちらも追跡しない）
  outputDir: 'build/playwright/results',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // リトライで通ったテストはpassedではなくflakyとして別集計されるので、
  // フレークを隠さずに件数を可視化したまま実行できる
  retries: process.env.CI ? 2 : 1,
  // 全ワーカーが1台のSQLiteバックエンドに集中するため、デフォルト (CPU数の半分) だと
  // 負荷でタイムアウトする。4に絞る
  workers: process.env.CI ? 1 : 4,
  // open: 'never' にしないと失敗時にレポートサーバ(:9323)が立ち上がってrun-e2e.mjsがブロックされる
  reporter: [['html', { open: 'never', outputFolder: 'build/playwright/report' }]],
  timeout: 60000,
  globalSetup: './src/client/__tests__/e2e/global-setup.ts',
  globalTeardown: './src/client/__tests__/e2e/global-teardown.ts',
  use: {
    // run-e2e.mjs が空きポートで立てたサーバを GKILL_E2E_BASE_URL で渡す。
    // デフォルト値（e2e-urls.ts）は本番・dev 検証環境と重ならないポート
    baseURL: process.env.GKILL_E2E_BASE_URL ?? E2E_DEFAULT_GKILL_URL,
    // 画面の表示言語はブラウザの言語に従う（choose-ui-locale.ts）。spec は日本語の文言で要素を探すので、
    // ブラウザの言語を日本語に固定する（CI の Linux では指定しないと en-US になり、画面が英語で出る）
    locale: 'ja-JP',
    trace: 'on-first-retry',
    navigationTimeout: 60000,
    actionTimeout: 10000,
  },
  projects: [
    { name: 'setup', testMatch: /auth\.setup\.ts/ },
    {
      name: 'default',
      dependencies: ['setup'],
      use: { storageState: STORAGE_STATE },
      testIgnore: /auth\.setup\.ts/,
    },
  ],
})
