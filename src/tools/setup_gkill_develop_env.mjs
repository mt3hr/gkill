#!/usr/bin/env node
// npm run setup_gkill_develop_env の実体。リリースを作る Ubuntu / WSL の開発ツールを入れて、検査する。
//
//   npm run setup_gkill_develop_env             … setup_gkill_develop_env.sh を実行する（最後に検査もする）
//   npm run setup_gkill_develop_env -- --check  … 何も入れずに検査だけ
//
// Node.js がまだ無い Ubuntu では、setup_gkill_develop_env.sh を直接実行する。
//
// 検査は、環境変数が設定されているかではなく、release が使う実物があるかを見る。
// 必須のものが足りなければ終了コード 1。リリースにだけ要るもの（Inno Setup・APK の署名鍵）は警告にとどめる。

import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { ANDROID_SERVER_TARGETS, ndkClang } from './build_mobile.mjs'
import { findISCC, installBasesFromEnv, isWSL, windowsEnvFromWSL } from './build_windows_installer.mjs'
import { findApksigner } from './verify_release_artifacts.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const SETUP_HINT = 'bash src/tools/setup_gkill_develop_env.sh を実行する'
const MIN_NODE_VERSION = '20.19.0'
const MIN_JDK_VERSION = '17'

/** 数字を . で区切ったバージョンの比較。a が b 以上なら true。読み取れなければ false */
export function versionAtLeast(a, b) {
  const parse = (version) => String(version ?? '').split('.').map((part) => Number.parseInt(part, 10))
  const left = parse(a)
  const right = parse(b)
  if (left.some(Number.isNaN) || right.some(Number.isNaN)) return false
  for (let i = 0; i < Math.max(left.length, right.length); i++) {
    const diff = (left[i] ?? 0) - (right[i] ?? 0)
    if (diff !== 0) return diff > 0
  }
  return true
}

/** `java -version` の出力からバージョンを読む。1.8.0 のような古い書き方は 8 とみなす */
export function parseJavaVersion(output) {
  const version = String(output).match(/version "([0-9][0-9.]*)/)?.[1]
  return version?.replace(/^1\./, '') ?? null
}

/** go.mod の go の行のバージョン */
export function goModVersion(goMod) {
  return String(goMod).match(/^go ([0-9.]+)\r?$/m)?.[1] ?? null
}

/** build.gradle.kts の compileSdk */
export function compileSdkVersion(gradle) {
  return String(gradle).match(/^\s*compileSdk\s*=\s*(\d+)/m)?.[1] ?? null
}

const SIGNING_KEYS = ['GKILL_RELEASE_KEYSTORE', 'GKILL_RELEASE_KEYSTORE_PASSWORD', 'GKILL_RELEASE_KEY_ALIAS', 'GKILL_RELEASE_KEY_PASSWORD']

/** 設定されていない署名鍵の項目の名前。**値は返さない・出さない**（パスワードが入っている） */
export function missingSigningKeys(env, gradleProperties) {
  return SIGNING_KEYS.filter((key) => {
    if (env[key]) return false
    return !new RegExp(`^[ \\t]*${key}[ \\t]*[=:][ \\t]*[^ \\t\\r\\n]`, 'm').test(gradleProperties)
  })
}

/**
 * 検査の結果を作る。外を見る処理は全部 probe から受け取る（テストで差し替えるため）。
 *   probe.run(command, args) … 標準出力と標準エラーをつなげた文字列。起動できない・失敗したら null
 *   probe.exists(path) / probe.listDir(path) / probe.readFile(path)（無ければ空）
 */
export function collectChecks(probe) {
  const { env } = probe
  const checks = []
  const add = (name, ok, detail, fix, required = true) => checks.push({ name, ok: Boolean(ok), detail, fix, required })

  const goRequired = goModVersion(probe.readFile('src/server/go.mod'))
  // go.mod のある場所で聞く。Go が自分で必要なバージョンを取ってくる設定なら、ビルドのときと同じバージョンになる
  const goVersion = probe.run('go', ['env', 'GOVERSION'], 'src/server')?.match(/go([0-9.]+)/)?.[1] ?? null
  add(`Go ${goRequired} 以上`, goVersion && versionAtLeast(goVersion, goRequired), goVersion ?? 'go が見つからない', SETUP_HINT)

  add(`Node.js ${MIN_NODE_VERSION} 以上（24 を推奨）`, versionAtLeast(probe.nodeVersion, MIN_NODE_VERSION), probe.nodeVersion, SETUP_HINT)

  const git = probe.run('git', ['--version'])
  add('Git', git, git?.trim() ?? 'git が見つからない', SETUP_HINT)

  // Gradle は JAVA_HOME があれば、PATH の java より先に使う
  const java = env.JAVA_HOME ? path.posix.join(env.JAVA_HOME, 'bin', 'java') : 'java'
  const javaVersion = parseJavaVersion(probe.run(java, ['-version']) ?? '')
  add(`JDK ${MIN_JDK_VERSION} 以上`, javaVersion && versionAtLeast(javaVersion, MIN_JDK_VERSION),
    javaVersion ? `${javaVersion}${env.JAVA_HOME ? '（JAVA_HOME）' : ''}` : `${java} を実行できない`,
    env.JAVA_HOME ? '環境変数 JAVA_HOME を JDK 17 以上の場所へ直す' : SETUP_HINT)

  add('7za', probe.run('7za', ['i']), probe.run('7za', ['i']) ? 'あり' : '7za を実行できない', SETUP_HINT)
  const rsrc = probe.run('which', ['rsrc'])
  add('rsrc', rsrc, rsrc?.trim() || 'rsrc が PATH に無い', SETUP_HINT)

  const sdk = env.ANDROID_HOME || env.ANDROID_SDK_ROOT
  add('Android SDK（ANDROID_HOME か ANDROID_SDK_ROOT）', sdk && probe.exists(sdk), sdk ? (probe.exists(sdk) ? 'あり' : '設定された場所に無い') : '設定されていない', SETUP_HINT)
  const compileSdk = compileSdkVersion(probe.readFile('src/android/app/build.gradle.kts'))
  const platforms = sdk ? probe.listDir(path.posix.join(sdk, 'platforms')) : []
  const platform = platforms.find((name) => name === `android-${compileSdk}` || name === `android-${compileSdk}.0`)
  add(`Android SDK Platform ${compileSdk}`, platform, platform ?? '無い', SETUP_HINT)
  add('Android SDK Build-Tools（apksigner）', probe.apksigner, probe.apksigner ? 'あり' : '無い', SETUP_HINT)

  const missingClangs = Object.values(ANDROID_SERVER_TARGETS)
    .map((target) => target.clang)
    .filter((clang) => !env.NDK || !probe.exists(ndkClang(env.NDK, clang)))
  add('Android NDK（NDK）', missingClangs.length === 0,
    !env.NDK ? '設定されていない' : missingClangs.length === 0 ? 'あり' : `clang が無い: ${missingClangs.join(', ')}`,
    env.NDK ? '環境変数 NDK を Linux 版の NDK の場所へ直す（無ければ、設定を消してから入れ直す）' : SETUP_HINT)

  add('Inno Setup 6（Windows 側）', probe.iscc, probe.iscc ? 'あり' : '見つからない',
    'Windows 側で winget install JRSoftware.InnoSetup を実行する', false)
  const missingKeys = missingSigningKeys(env, probe.gradleProperties)
  add('APK のリリース署名の鍵', missingKeys.length === 0, missingKeys.length === 0 ? '設定済み' : `設定されていない: ${missingKeys.join(', ')}`,
    '~/.gradle/gradle.properties か環境変数に設定する（.claude/skills/gkill-build-test/SKILL.md）', false)
  return checks
}

export function formatChecks(checks) {
  const lines = []
  for (const check of checks) {
    const label = check.ok ? 'OK  ' : check.required ? '不足' : '注意'
    lines.push(`[${label}] ${check.name}: ${check.detail}`)
    if (!check.ok) lines.push(`         直し方: ${check.fix}`)
  }
  const missing = checks.filter((check) => !check.ok && check.required).length
  const warnings = checks.filter((check) => !check.ok && !check.required).length
  lines.push('')
  lines.push(missing === 0 ? '必要な開発ツールはそろっています。' : `足りない開発ツールが ${missing} 件あります。`)
  if (warnings !== 0) lines.push(`リリースを作るときにだけ必要なものが ${warnings} 件足りません（ビルドとテストはできます）。`)
  return lines.join('\n')
}

export function exitCodeFor(checks) {
  return checks.some((check) => !check.ok && check.required) ? 1 : 0
}

function run(command, args, cwd = '') {
  const res = spawnSync(command, args, { cwd: path.join(ROOT, cwd), encoding: 'utf8', timeout: 120_000 })
  return res.error || res.status !== 0 ? null : `${res.stdout}${res.stderr}`
}

function readIfExists(file) {
  try {
    return fs.readFileSync(file, 'utf8')
  } catch {
    return ''
  }
}

function findWindowsISCC() {
  if (!isWSL()) return null
  try {
    return findISCC(process.env, fs.existsSync, installBasesFromEnv(windowsEnvFromWSL()))
  } catch {
    return null // WSL から Windows のコマンドを呼べない。インストーラーも作れないので、無いのと同じ
  }
}

function realProbe() {
  return {
    env: process.env,
    nodeVersion: process.versions.node,
    run,
    exists: fs.existsSync,
    listDir: (dir) => { try { return fs.readdirSync(dir) } catch { return [] } },
    readFile: (file) => readIfExists(path.join(ROOT, file)),
    apksigner: findApksigner(),
    iscc: findWindowsISCC(),
    gradleProperties: readIfExists(path.join(process.env.GRADLE_USER_HOME || path.join(os.homedir(), '.gradle'), 'gradle.properties')),
  }
}

function main(argv) {
  const unknown = argv.filter((arg) => arg !== '--check')
  if (unknown.length !== 0) {
    console.error(`未対応の引数: ${unknown.join(' ')}（使えるのは --check だけ）`)
    return 1
  }
  if (process.platform !== 'linux') {
    console.error('Ubuntu / WSL で実行してください')
    return 1
  }
  if (!argv.includes('--check')) {
    const res = spawnSync('bash', [path.join(__dirname, 'setup_gkill_develop_env.sh')], { stdio: 'inherit' })
    if (res.error) throw res.error
    return res.status ?? 1
  }
  const checks = collectChecks(realProbe())
  console.log(formatChecks(checks))
  return exitCodeFor(checks)
}

if (process.argv[1] && path.resolve(process.argv[1]).toLowerCase() === fileURLToPath(import.meta.url).toLowerCase()) {
  process.exit(main(process.argv.slice(2)))
}
