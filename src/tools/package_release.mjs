#!/usr/bin/env node
// npm run release の後半で、ビルド済みの実行ファイルと APK を配布名にまとめる（以前は package.json の node -e の1行）。
//
//   node src/tools/package_release.mjs binaries     … release/<OS_アーキ>/ の実行ファイルをバージョン名つきの zip に、APK 3本をバージョン名つきで複製
//   node src/tools/package_release.mjs sample_data  … npm run prepare_gkill_sample_data の実体。サンプルデータに Windows の
//                                                     gkill_server.exe を同梱して zip にする
//
// ここで作る名前は verify_release_artifacts.mjs の expectedArtifacts と同じでなければならない
// （release_scripts.test.mjs が一致を確かめる）。zip は 7za で作る（中身の検査も 7za で一覧を取る）。

import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const RELEASE_DIR = path.join(ROOT, 'release')

// binaryZipPlan は release/<dir>/<file> を release/<zip> へまとめる一覧
export function binaryZipPlan(version) {
  return [
    { dir: 'windows_amd64', file: 'gkill.exe', zip: `windows_amd64_gkill_${version}.zip` },
    { dir: 'windows_amd64', file: 'gkill_server.exe', zip: `windows_amd64_gkill_server_${version}.zip` },
    { dir: 'linux_amd64', file: 'gkill_server', zip: `linux_amd64_gkill_server_${version}.zip` },
    { dir: 'linux_arm64', file: 'gkill_server', zip: `linux_arm64_gkill_server_${version}.zip` },
    { dir: 'linux_arm', file: 'gkill_server', zip: `linux_arm_gkill_server_${version}.zip` },
    { dir: 'android_arm', file: 'gkill_server', zip: `android_arm_gkill_server_${version}.zip` },
    { dir: 'android_arm64', file: 'gkill_server', zip: `android_arm64_gkill_server_${version}.zip` },
  ]
}

// apkCopyPlan は build_mobile.mjs が release/ の下に置いた APK を、バージョン名つきの配布名へコピーする一覧
export function apkCopyPlan(version) {
  return [
    { from: 'android_apk/gkill.apk', to: `gkill_${version}.apk` },
    { from: 'wear_os/gkill_wear_companion.apk', to: `gkill_wear_companion_${version}.apk` },
    { from: 'wear_os/gkill_wear_watch.apk', to: `gkill_wear_watch_${version}.apk` },
  ]
}

export function sampleDataZipName(version) {
  return `gkill_sample_data_${version}.zip`
}

function readVersion() {
  return JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')).version
}

function zip(cwd, zipPath, entry) {
  fs.rmSync(zipPath, { force: true })
  const res = spawnSync('7za', ['a', '-tzip', '-mx9', zipPath, entry], { cwd, stdio: 'inherit' })
  if (res.error) throw new Error(`7za を起動できない: ${res.error.message}`)
  if (res.status !== 0) throw new Error(`7za が失敗した（${entry}、終了コード ${res.status}）`)
}

function packageBinaries(version) {
  for (const { dir, file, zip: zipName } of binaryZipPlan(version)) {
    const cwd = path.join(RELEASE_DIR, dir)
    if (!fs.existsSync(path.join(cwd, file))) {
      throw new Error(`release/${dir}/${file} が無い（ビルドが済んでいない）`)
    }
    zip(cwd, path.join(RELEASE_DIR, zipName), file)
  }
  for (const { from, to } of apkCopyPlan(version)) {
    fs.copyFileSync(path.join(RELEASE_DIR, from), path.join(RELEASE_DIR, to))
  }
}

function packageSampleData(version) {
  const work = path.join(RELEASE_DIR, 'gkill_sample_data')
  const server = path.join(RELEASE_DIR, 'windows_amd64', 'gkill_server.exe')
  if (!fs.existsSync(server)) {
    throw new Error('release/windows_amd64/gkill_server.exe が無い。先に npm run build_windows_amd64 を実行すること')
  }
  fs.rmSync(work, { recursive: true, force: true })
  fs.cpSync(path.join(ROOT, 'resources', 'gkill_sample_data'), work, { recursive: true })
  fs.copyFileSync(server, path.join(work, 'gkill_server.exe'))
  zip(RELEASE_DIR, path.join(RELEASE_DIR, sampleDataZipName(version)), 'gkill_sample_data')
}

function main(argv) {
  const version = readVersion()
  switch (argv[0]) {
    case 'binaries': return packageBinaries(version)
    case 'sample_data': return packageSampleData(version)
    default:
      throw new Error('使い方: package_release.mjs binaries / sample_data')
  }
}

if (process.argv[1] && path.resolve(process.argv[1]).toLowerCase() === fileURLToPath(import.meta.url).toLowerCase()) {
  try {
    main(process.argv.slice(2))
  } catch (e) {
    console.error(`[package_release] ${e.message}`)
    process.exit(1)
  }
}
