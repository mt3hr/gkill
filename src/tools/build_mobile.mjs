#!/usr/bin/env node
// Android と Wear OS のビルド。次の npm スクリプトの実体（以前は package.json の node -e の1行で、APK の3本はほぼ同じコードのコピーだった）。
//
//   npm run build_android_arm        … node src/tools/build_mobile.mjs server arm
//   npm run build_android_arm64      … node src/tools/build_mobile.mjs server arm64
//   npm run copy_android_release     … node src/tools/build_mobile.mjs copy_server
//   npm run build_android_apk        … node src/tools/build_mobile.mjs apk android
//   npm run build_wear_os_companion  … node src/tools/build_mobile.mjs apk wear_companion
//   npm run build_wear_os_watch      … node src/tools/build_mobile.mjs apk wear_watch
//
// server: Android 用 gkill_server を release/android_<arch>/gkill_server へ。CGO が要る（CGO_ENABLED=0 だと起動はするのに
//         名前解決だけできない）ので、環境変数 NDK の Linux 版ツールチェーンを使う。リリースは WSL で作る
// copy_server: release/android_arm64/gkill_server を APK の jniLibs へ libgkill_server.so としてコピーする
// apk: Gradle の assembleRelease（リリース署名。鍵は ~/.gradle/gradle.properties か環境変数の GKILL_RELEASE_*）で作り、
//      配布名で release/ の下へコピーする。android は先に copy_server を行う
//
// バージョンは package.json の version、versionCode は major*10000+minor*100+patch（androidVersionCode）。
// リポジトリ外の配置スクリプトも同じ決め方をしているので、変えるときはそちらも直すこと。

import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { runGradlew } from './gradle_wrapper.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const SERVER_MAIN_DIR = path.join(ROOT, 'src', 'server', 'gkill', 'main', 'gkill_server')
const EMBED_LOCALES_DIR = path.join(ROOT, 'src', 'server', 'gkill', 'api', 'embed', 'i18n', 'locales')
const RELEASE_DIR = path.join(ROOT, 'release')

// ANDROID_SERVER_TARGETS は Android 用 gkill_server の GOARCH と NDK の clang（API 21）
export const ANDROID_SERVER_TARGETS = {
  arm: { goarch: 'arm', clang: 'armv7a-linux-androideabi21-clang' },
  arm64: { goarch: 'arm64', clang: 'aarch64-linux-android21-clang' },
}

// APK_TARGETS は Gradle のプロジェクト・タスク・出力と、release/ の下の配布名
export const APK_TARGETS = {
  android: {
    projectDir: path.join('src', 'android'),
    task: 'assembleRelease',
    output: path.join('app', 'build', 'outputs', 'apk', 'release', 'app-release.apk'),
    release: path.join('android_apk', 'gkill.apk'),
  },
  wear_companion: {
    projectDir: path.join('src', 'wear_os'),
    task: ':phone_companion:assembleRelease',
    output: path.join('phone_companion', 'build', 'outputs', 'apk', 'release', 'phone_companion-release.apk'),
    release: path.join('wear_os', 'gkill_wear_companion.apk'),
  },
  wear_watch: {
    projectDir: path.join('src', 'wear_os'),
    task: ':watch_app:assembleRelease',
    output: path.join('watch_app', 'build', 'outputs', 'apk', 'release', 'watch_app-release.apk'),
    release: path.join('wear_os', 'gkill_wear_watch.apk'),
  },
}

// androidVersionCode はバージョン（1.2.3 / 1.2.3-dev）から versionCode を作る。major*10000+minor*100+patch。サフィックスは捨てる
export function androidVersionCode(version) {
  const [major, minor, patch] = String(version).replace(/-.*$/, '').split('.').map(Number)
  if (!Number.isInteger(major)) {
    throw new Error(`バージョン ${version} から versionCode を作れない`)
  }
  return major * 10000 + (minor || 0) * 100 + (patch || 0)
}

// ndkClang は NDK の Linux 版ツールチェーンの clang のパス
export function ndkClang(ndkRoot, clang) {
  return `${ndkRoot}/toolchains/llvm/prebuilt/linux-x86_64/bin/${clang}`
}

function readVersion() {
  return JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')).version
}

function buildServer(arch) {
  const target = ANDROID_SERVER_TARGETS[arch]
  if (!target) {
    throw new Error(`server の対象は ${Object.keys(ANDROID_SERVER_TARGETS).join(' / ')} のどれか（指定: ${arch}）`)
  }
  if (!process.env.NDK) {
    throw new Error('環境変数 NDK（Android NDK の場所）が無い。Android 用 gkill_server は CGO が要るので NDK の clang で作る')
  }
  // embed が空のまま go build すると、コンパイルは通るのに起動直後に終了する exe ができる（gkill-build-test スキル）
  if (!fs.existsSync(EMBED_LOCALES_DIR) || fs.readdirSync(EMBED_LOCALES_DIR).length === 0) {
    throw new Error('embed が空。先に npm run prepare_install を実行すること')
  }
  const outDir = path.join(RELEASE_DIR, `android_${arch}`)
  fs.mkdirSync(outDir, { recursive: true })
  const res = spawnSync('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', path.join(outDir, 'gkill_server'), '.'], {
    cwd: SERVER_MAIN_DIR,
    stdio: 'inherit',
    env: { ...process.env, CGO_ENABLED: '1', GOOS: 'android', GOARCH: target.goarch, CC: ndkClang(process.env.NDK, target.clang) },
  })
  if (res.error) throw new Error(`go を起動できない: ${res.error.message}`)
  if (res.status !== 0) throw new Error(`Android ${arch} の gkill_server のビルドが失敗した（終了コード ${res.status}）`)
}

function copyServerToApk() {
  const from = path.join(RELEASE_DIR, 'android_arm64', 'gkill_server')
  if (!fs.existsSync(from)) {
    throw new Error(`${path.relative(ROOT, from)} が無い。先に npm run build_android_arm64 を実行すること`)
  }
  const jniDir = path.join(ROOT, 'src', 'android', 'app', 'src', 'main', 'jniLibs', 'arm64-v8a')
  fs.mkdirSync(jniDir, { recursive: true })
  fs.copyFileSync(from, path.join(jniDir, 'libgkill_server.so'))
}

function buildApk(name) {
  const target = APK_TARGETS[name]
  if (!target) {
    throw new Error(`apk の対象は ${Object.keys(APK_TARGETS).join(' / ')} のどれか（指定: ${name}）`)
  }
  if (name === 'android') copyServerToApk()
  const version = readVersion()
  const projectDir = path.join(ROOT, target.projectDir)
  const status = runGradlew(projectDir, [target.task, `-PversionName=${version}`, `-PversionCode=${androidVersionCode(version)}`])
  if (status !== 0) throw new Error(`Gradle の ${target.task} が失敗した（終了コード ${status}）`)
  // 署名鍵が無いと app-release-unsigned.apk になり、ここで見つからずに止まる（気づかないうちに debug 署名へ戻ることはない）
  const output = path.join(projectDir, target.output)
  if (!fs.existsSync(output)) {
    throw new Error(`${path.relative(ROOT, output)} が無い。リリース署名の鍵（GKILL_RELEASE_*）が渡っていないと未署名の APK になる`)
  }
  const dest = path.join(RELEASE_DIR, target.release)
  fs.mkdirSync(path.dirname(dest), { recursive: true })
  fs.copyFileSync(output, dest)
  console.log(`release/${target.release.replaceAll('\\', '/')}`)
}

function main(argv) {
  const [command, arg] = argv
  switch (command) {
    case 'server': return buildServer(arg)
    case 'copy_server': return copyServerToApk()
    case 'apk': return buildApk(arg)
    default:
      throw new Error('使い方: build_mobile.mjs server <arm|arm64> / copy_server / apk <android|wear_companion|wear_watch>')
  }
}

if (process.argv[1] && path.resolve(process.argv[1]).toLowerCase() === fileURLToPath(import.meta.url).toLowerCase()) {
  try {
    main(process.argv.slice(2))
  } catch (e) {
    console.error(`[build_mobile] ${e.message}`)
    process.exit(1)
  }
}
