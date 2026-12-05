#!/usr/bin/env node
// npm run setup_gkill_develop_env の実体（以前は package.json の node -e の1行）。
// リリースを作る Ubuntu / WSL に、release が使う外部コマンドを入れる。
//   - p7zip-full（7za。成果物の zip と中身の検査）
//   - default-jdk（Gradle で APK を作る）
//   - rsrc（Windows の exe にアイコンを埋め込む）
// Android SDK と NDK は入れない（場所を ANDROID_HOME / ANDROID_SDK_ROOT・NDK で渡す）。無ければ警告だけ出す。

import os from 'node:os'
import { execSync } from 'node:child_process'

if (os.platform() !== 'linux') {
  console.error('This script is for Ubuntu/WSL only')
  process.exit(1)
}

console.log('[1/2] Installing apt packages...')
execSync('sudo apt-get update && sudo apt-get install -y p7zip-full default-jdk', { stdio: 'inherit' })

console.log('[2/2] Installing Go tools...')
execSync('go install github.com/akavel/rsrc@latest', { stdio: 'inherit' })

let ok = true
if (!process.env.ANDROID_HOME && !process.env.ANDROID_SDK_ROOT) {
  console.warn('WARNING: ANDROID_HOME/ANDROID_SDK_ROOT not set. Install Android SDK for APK builds.')
  ok = false
}
if (!process.env.NDK) {
  console.warn('WARNING: NDK not set. Install Android NDK for the Android gkill_server builds (build_android_arm / build_android_arm64).')
  ok = false
}
console.log(ok ? 'Setup complete! All dependencies are ready.' : 'Setup complete! See warnings above for optional dependencies.')
