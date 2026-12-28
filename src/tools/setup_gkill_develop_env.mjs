#!/usr/bin/env node
// npm run setup_gkill_develop_env の実体。gkill を開発する PC に開発ツールを入れて、検査する。
//
//   npm run setup_gkill_develop_env               … Android とリリースに使うものまで全部入れる（最後に検査もする）
//   npm run setup_gkill_develop_env -- --minimal  … 普段の開発（ビルド・起動・テスト）に使うものだけ
//   npm run setup_gkill_develop_env -- --check    … 何も入れずに検査だけ（--minimal と一緒に使える）
//
// 入れる処理は、Ubuntu / WSL が setup_gkill_develop_env.sh、Windows が setup_gkill_develop_env_windows.mjs。
// Node.js がまだ無い Ubuntu では、.sh を直接実行する。npm の依存パッケージを入れる前に動くので、Node.js の標準の機能だけで書く。
//
// 検査は、環境変数が設定されているかではなく、使う実物があって動くかを見る。
// 必須のものが足りなければ終了コード 1。リリースにだけ要るもの（Inno Setup・APK の署名鍵）は警告にとどめる。

import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { ANDROID_SERVER_TARGETS, ndkClang } from './build_mobile.mjs'
import { findISCC, installBasesFromEnv, isWSL, windowsEnvFromWSL } from './build_windows_installer.mjs'
import { setupWindows } from './setup_gkill_develop_env_windows.mjs'
import { findApksigner } from './verify_release_artifacts.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const SETUP_HINTS = {
  linux: 'bash src/tools/setup_gkill_develop_env.sh を実行する',
  win32: 'npm run setup_gkill_develop_env を実行する（入れた直後なら、新しい端末を開いてからもう一度検査する）',
}
const MANUAL_HINT = 'documents/reverse/dev-setup.md の 9 章を見て、手動で入れる'
const OPTIONS = ['minimal', 'check']
const PACKAGE_CHECK = 'src/tools/check_develop_packages.mjs'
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
 * 引数を読む。**PowerShell では `npm run 〈名前〉 -- --check` の `--` が npm へ渡る前に消え、--check は npm の設定として扱われる**
 * （スクリプトの引数は空になり、環境変数 npm_config_check=true だけが残る）。見落とすと、検査だけのつもりで全部入れてしまう
 */
export function parseOptions(argv, env) {
  const options = Object.fromEntries(OPTIONS.map((name) => [name, argv.includes(`--${name}`) || env[`npm_config_${name}`] === 'true']))
  return { ...options, unknown: argv.filter((arg) => !OPTIONS.some((name) => arg === `--${name}`)) }
}

/**
 * 検査の結果を作る。外を見る処理は全部 probe から受け取る（テストで差し替えるため）。
 *   probe.platform … process.platform の値
 *   probe.run(command, args, cwd) … 標準出力と標準エラーをつなげた文字列。起動できない・失敗したら null
 *   probe.exists(path) / probe.listDir(path) / probe.readFile(path)（無ければ空）
 * minimal なら、普段の開発（ビルド・起動・テスト）に使うものだけを見る。
 */
export function collectChecks(probe, { minimal = false } = {}) {
  const { env, platform } = probe
  const setupHint = SETUP_HINTS[platform] ?? MANUAL_HINT
  const paths = platform === 'win32' ? path.win32 : path.posix
  const checks = []
  let daily = true // 普段の開発に使うものか。Android とリリースのものを調べ始めるところで false にする
  const add = (name, ok, detail, fix = setupHint, required = true) => checks.push({ name, ok: Boolean(ok), detail, fix, required, daily })
  const addCommands = (name, commands) => {
    const missing = commands.filter(([command, ...args]) => probe.run(command, args) === null).map(([command]) => command)
    add(name, missing.length === 0, missing.length === 0 ? 'あり' : `実行できない: ${missing.join(', ')}`)
  }

  const goRequired = goModVersion(probe.readFile('src/server/go.mod'))
  // go.mod のある場所で聞く。Go が自分で必要なバージョンを取ってくる設定なら、ビルドのときと同じバージョンになる
  const goVersion = probe.run('go', ['env', 'GOVERSION'], 'src/server')?.match(/go([0-9.]+)/)?.[1] ?? null
  add(`Go ${goRequired} 以上`, goVersion && versionAtLeast(goVersion, goRequired), goVersion ?? 'go が見つからない')

  add(`Node.js ${MIN_NODE_VERSION} 以上（24 を推奨）`, versionAtLeast(probe.nodeVersion, MIN_NODE_VERSION), probe.nodeVersion,
    platform === 'win32' ? 'winget install OpenJS.NodeJS.24 --source winget を実行する' : setupHint)

  const git = probe.run('git', ['--version'])
  add('Git', git, git?.trim() ?? 'git が見つからない', platform === 'win32' ? 'winget install Git.Git --source winget を実行する' : setupHint)

  // node_modules があっても、別の OS で入れたものだと動かない。導入コマンドは今ある node_modules を変えないので、直し方を分ける
  const hasPackages = probe.exists(path.join(ROOT, 'node_modules'))
  const packagesWork = probe.run('node', [PACKAGE_CHECK, 'packages']) !== null
  add('npm の依存パッケージ', packagesWork, packagesWork ? 'あり' : hasPackages ? 'node_modules はあるが、この OS では動かない' : '入っていない',
    hasPackages ? 'npm ci を実行する（node_modules を作り直す。Windows と WSL で同じフォルダを使っていると、もう一方で動かなくなる）' : setupHint)
  const chromiumWorks = packagesWork && probe.run('node', [PACKAGE_CHECK, 'chromium']) !== null
  add('Playwright の Chromium（E2E テスト）', chromiumWorks, chromiumWorks ? '起動できる' : packagesWork ? '起動できない' : 'npm の依存パッケージが無いので確かめられない')

  // 無くてもテストは失敗せず、サムネイルなどのテストがスキップされて成功扱いになる
  addCommands('ffmpeg（ffmpeg・ffprobe）', [['ffmpeg', '-version'], ['ffprobe', '-version']])
  addCommands('vips', [['vips', '--version']])
  if (platform === 'linux') addCommands('gcc（go test -race）', [['gcc', '--version']])
  if (minimal) return checks
  daily = false

  // Gradle は JAVA_HOME があれば、PATH の java より先に使う
  const java = env.JAVA_HOME ? paths.join(env.JAVA_HOME, 'bin', 'java') : 'java'
  const javaVersion = parseJavaVersion(probe.run(java, ['-version']) ?? '')
  add(`JDK ${MIN_JDK_VERSION} 以上`, javaVersion && versionAtLeast(javaVersion, MIN_JDK_VERSION),
    javaVersion ? `${javaVersion}${env.JAVA_HOME ? '（JAVA_HOME）' : ''}` : `${java} を実行できない`,
    env.JAVA_HOME ? '環境変数 JAVA_HOME を JDK 17 以上の場所へ直す' : setupHint)

  const rsrc = probe.run(platform === 'win32' ? 'where' : 'which', ['rsrc'])
  add('rsrc', rsrc, rsrc?.trim().split(/\r?\n/)[0] || 'rsrc が PATH に無い')

  const sdk = env.ANDROID_HOME || env.ANDROID_SDK_ROOT
  add('Android SDK（ANDROID_HOME か ANDROID_SDK_ROOT）', sdk && probe.exists(sdk), sdk ? (probe.exists(sdk) ? 'あり' : '設定された場所に無い') : '設定されていない')
  const compileSdk = compileSdkVersion(probe.readFile('src/android/app/build.gradle.kts'))
  const platforms = sdk ? probe.listDir(paths.join(sdk, 'platforms')) : []
  const androidPlatform = platforms.find((name) => name === `android-${compileSdk}` || name === `android-${compileSdk}.0`)
  add(`Android SDK Platform ${compileSdk}`, androidPlatform, androidPlatform ?? '無い')
  add('Android SDK Build-Tools（apksigner）', probe.apksigner, probe.apksigner ? 'あり' : '無い')
  const adb = sdk && probe.exists(paths.join(sdk, 'platform-tools', platform === 'win32' ? 'adb.exe' : 'adb'))
  add('Android SDK Platform-Tools（adb）', adb, adb ? 'あり' : '無い')

  if (platform === 'win32') {
    add('Inno Setup 6', probe.iscc, probe.iscc ? 'あり' : '見つからない')
  }
  // 配布物は Linux（WSL）で作るので、残りは Linux でだけ見る
  if (platform !== 'linux') return checks

  addCommands('7za', [['7za', 'i']])
  const missingClangs = Object.values(ANDROID_SERVER_TARGETS)
    .map((target) => target.clang)
    .filter((clang) => !env.NDK || !probe.exists(ndkClang(env.NDK, clang)))
  add('Android NDK（NDK）', missingClangs.length === 0,
    !env.NDK ? '設定されていない' : missingClangs.length === 0 ? 'あり' : `clang が無い: ${missingClangs.join(', ')}`,
    // 導入コマンドは、NDK を入れなかったときも、入れる予定の場所（SDK の下）を NDK に設定する
    env.NDK && !env.NDK.startsWith(`${sdk}/`) ? '環境変数 NDK を Linux 版の NDK の場所へ直す（無ければ、設定を消してから入れ直す）' : setupHint)

  add('Inno Setup 6（Windows 側）', probe.iscc, probe.iscc ? 'あり' : '見つからない',
    'Windows 側で winget install JRSoftware.InnoSetup --source winget を実行する', false)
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
  if (missing !== 0 && checks.every((check) => check.ok || !check.required || !check.daily)) {
    lines.push('普段の開発（ビルド・起動・テスト）に使うものはそろっています。足りないのは、Android とリリースに使うものだけです。')
  }
  if (warnings !== 0) lines.push(`配布物を作る人にだけ必要なものが ${warnings} 件足りません（ビルドとテストはできます）。`)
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
  if (process.platform === 'win32') return findISCC()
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
    platform: process.platform,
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

async function main(argv) {
  const { minimal, check, unknown } = parseOptions(argv, process.env)
  if (unknown.length !== 0) {
    console.error(`未対応の引数: ${unknown.join(' ')}（使えるのは --minimal と --check）`)
    return 1
  }
  const runChecks = () => {
    const checks = collectChecks(realProbe(), { minimal })
    console.log(formatChecks(checks))
    return exitCodeFor(checks)
  }
  if (check) return runChecks()
  if (process.platform === 'win32') {
    await setupWindows({ minimal })
    console.log('\n== 検査')
    const status = runChecks()
    console.log('\n新しく開いた端末から使えます。次は npm run build_test_server を実行してください（続きは documents/reverse/dev-setup.md の 2 章）。')
    return status
  }
  if (process.platform !== 'linux') {
    console.error(`この OS に自動で入れることはできません。${MANUAL_HINT}`)
    return 1
  }
  const script = path.join(__dirname, 'setup_gkill_develop_env.sh')
  const res = spawnSync('bash', [script, ...(minimal ? ['--minimal'] : [])], { stdio: 'inherit' })
  if (res.error) throw res.error
  return res.status ?? 1
}

if (process.argv[1] && path.resolve(process.argv[1]).toLowerCase() === fileURLToPath(import.meta.url).toLowerCase()) {
  process.exitCode = await main(process.argv.slice(2))
}
