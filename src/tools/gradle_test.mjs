#!/usr/bin/env node
// Android / Wear OS の Gradle テストを実行する。
//
// `bash gradlew test` を直接書いていたが、Windows では `bash` が WSL の bash に解決され、
// WSL 側から Windows の JDK / Android SDK が見えずに失敗する。
// ラッパーの呼び方は APK のビルド（build_mobile.mjs）と共有する（gradle_wrapper.mjs）。
//
// 使い方:
//   node src/tools/gradle_test.mjs src/android
//   node src/tools/gradle_test.mjs src/wear_os
//
// 依存なし（Node 標準のみ）。

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { runGradlew } from './gradle_wrapper.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')

const target = process.argv[2]
if (!target) {
  console.error('プロジェクトのパスを指定すること (例: src/android)')
  process.exit(1)
}
const projectDir = path.resolve(ROOT, target)
if (!fs.existsSync(projectDir)) {
  console.error(`プロジェクトが見つからない: ${target}`)
  process.exit(1)
}

const args = process.argv.slice(3)
const taskArgs = args.length > 0 ? args : ['test']

try {
  process.exit(runGradlew(projectDir, taskArgs))
} catch (e) {
  console.error(e.message)
  process.exit(1)
}
