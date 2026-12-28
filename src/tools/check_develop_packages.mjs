#!/usr/bin/env node
// npm の依存パッケージが、この OS で本当に使えるかを確かめる。setup_gkill_develop_env の導入と検査が呼ぶ。
//
//   node src/tools/check_develop_packages.mjs packages  … Vite を読み込む（OS ごとに違う部品が合わないと失敗する）
//   node src/tools/check_develop_packages.mjs chromium  … Playwright の Chromium を起動する（足りないライブラリがあると失敗する）
//
// フォルダやファイルがあるかだけでは分からない。node_modules を Windows と WSL で共有していると、あるのに動かない。
// 読み込みに失敗すると後の検査も止まるので、setup_gkill_develop_env.mjs の中ではなく別のプロセスで実行する。

const checks = {
  packages: async () => {
    await import('vite')
  },
  chromium: async () => {
    const { chromium } = await import('@playwright/test')
    const browser = await chromium.launch({ timeout: 60_000 })
    await browser.close()
  },
}

const check = checks[process.argv[2]]
if (!check) {
  console.error('使い方: node src/tools/check_develop_packages.mjs packages|chromium')
  process.exit(1)
}
try {
  await check()
} catch (e) {
  console.error(e.message)
  process.exit(1)
}
