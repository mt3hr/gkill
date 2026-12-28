// Windows に gkill の開発ツールを入れる（setup_gkill_develop_env.mjs が呼ぶ。Ubuntu / WSL は setup_gkill_develop_env.sh）。
//
// winget で入れ、npm の依存パッケージ・Playwright の Chromium・Android SDK は公式のコマンドで入れる。約束は .sh と同じ:
//   - すでに使えるものは入れ直さない。設定済みの ANDROID_HOME と、今ある node_modules は変えない
//   - 利用規約に自動で同意しない（winget の同意の引数を付けない。Android SDK は入れる前に聞く）
//   - 1つ入れられなくても残りを続ける。足りないものは、最後の検査が全部出す
// 配布物は WSL で作るので、7za と Android NDK は入れない（ADR-0907）。
// npm の依存パッケージを入れる前に動くので、Node.js の標準の機能だけで書く。

import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import readline from 'node:readline/promises'
import { createHash } from 'node:crypto'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { findISCC } from './build_windows_installer.mjs'
import { npmInvocation } from './npm_audit_gate.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')

// Ubuntu 用（setup_gkill_develop_env.sh）と同じものを入れる。テストが比べて検査する
export const RSRC_VERSION = 'v0.10.2'
export const ANDROID_PLATFORM = 'platforms;android-37.0'
export const ANDROID_BUILD_TOOLS = 'build-tools;36.0.0'
export const ANDROID_CMDLINE_TOOLS = 'commandlinetools-win-17093898_latest.zip'
// 公式の一覧（https://dl.google.com/android/repository/repository2-3.xml）に載っているチェックサム
const ANDROID_CMDLINE_TOOLS_SHA1 = '967ec3b35648fec8bb5720e2745b04073767a1ce'

/** winget の引数。規約への同意（--accept-…）を付けないので、同意が要るものは winget が利用者に聞く */
export function wingetArgs(id) {
  return ['install', '--id', id, '--exact', '--source', 'winget']
}

/** レジストリの PATH のうち、今の PATH に無いものを後ろに足す。今の PATH の順番は変えない */
export function mergePath(current, registry) {
  const key = (dir) => dir.replace(/[\\/]+$/, '').toLowerCase()
  const dirs = current.split(';').filter(Boolean)
  const seen = new Set(dirs.map(key))
  for (const dir of registry.split(';').filter(Boolean)) {
    if (seen.has(key(dir))) continue
    seen.add(key(dir))
    dirs.push(dir)
  }
  return dirs.join(';')
}

/** 足りない Android SDK の部品 */
export function missingAndroidPackages(sdk, { exists = fs.existsSync, listDir = listDirectory } = {}) {
  const packages = []
  if (!exists(path.win32.join(sdk, 'platforms', ANDROID_PLATFORM.split(';')[1]))) packages.push(ANDROID_PLATFORM)
  // apksigner は build-tools のどのバージョンのものでもよい
  const buildTools = path.win32.join(sdk, 'build-tools')
  if (!listDir(buildTools).some((version) => exists(path.win32.join(buildTools, version, 'apksigner.bat')))) packages.push(ANDROID_BUILD_TOOLS)
  if (!exists(path.win32.join(sdk, 'platform-tools', 'adb.exe'))) packages.push('platform-tools')
  return packages
}

/**
 * .bat を呼ぶ cmd の引数。Android の部品の名前には「;」が入り、引用符で囲まないと cmd が区切りとして扱うので、
 * 1つずつ囲み、全体も囲む（/s は一番外側の引用符だけを取り除く）。spawnSync には windowsVerbatimArguments を付けて渡す
 */
export function batchFileArgs(file, args) {
  return ['/d', '/s', '/c', `"${[file, ...args].map((arg) => `"${arg}"`).join(' ')}"`]
}

function listDirectory(dir) {
  try {
    return fs.readdirSync(dir)
  } catch {
    return []
  }
}

const step = (title) => console.log(`\n== ${title}`)
const info = (message) => console.log(`   ${message}`)

function output(command, args, cwd = ROOT) {
  const res = spawnSync(command, args, { cwd, encoding: 'utf8', timeout: 120_000 })
  return res.error || res.status !== 0 ? null : res.stdout.trim()
}

function run(command, args, options = {}) {
  const res = spawnSync(command, args, { cwd: ROOT, stdio: 'inherit', ...options })
  if (res.error) throw new Error(`${command} を起動できません: ${res.error.message}`)
  if (res.status !== 0) throw new Error(`${command} が失敗しました（終了コード ${res.status}）`)
}

function powershell(command) {
  return output('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', `[Console]::OutputEncoding = [Text.Encoding]::UTF8; ${command}`])
}

// 入れたものの場所はレジストリにだけ書かれ、動いているプロセスの PATH は変わらない。読み直して、続きの作業と検査で使えるようにする
function reloadPath() {
  const registry = powershell("[Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')")
  if (registry !== null) process.env.PATH = mergePath(process.env.PATH ?? '', registry)
}

function wingetInstall(title, id, isInstalled) {
  step(title)
  if (isInstalled()) {
    info('入っています')
    return
  }
  run('winget', wingetArgs(id))
  reloadPath()
}

function setupNpmPackages() {
  step('npm の依存パッケージ')
  // Windows と WSL で同じフォルダを使っていると、OS ごとに違う部品を入れ替えてしまい、もう一方で動かなくなる
  if (fs.existsSync(path.join(ROOT, 'node_modules'))) {
    info('node_modules があるので、変えません')
    return
  }
  const { command, prefix } = npmInvocation()
  run(command, [...prefix, 'ci'])
}

function setupPlaywright() {
  step('Playwright の Chromium（E2E テスト）')
  if (output(process.execPath, ['src/tools/check_develop_packages.mjs', 'chromium']) !== null) {
    info('入っています')
    return
  }
  const cli = path.join(ROOT, 'node_modules', '@playwright', 'test', 'cli.js')
  if (!fs.existsSync(cli)) throw new Error('npm の依存パッケージが入っていないので、入れられません')
  run(process.execPath, [cli, 'install', 'chromium'])
}

function setupRsrc() {
  step(`rsrc（${RSRC_VERSION}。Windows の exe にアイコンを埋め込む）`)
  if (output('where', ['rsrc']) !== null) {
    info('入っています')
    return
  }
  // go.mod の無い場所で実行する（リポジトリの go.mod を書き換えない）
  run('go', ['install', `github.com/akavel/rsrc@${RSRC_VERSION}`], { cwd: os.homedir() })
}

// 今の sdkmanager は、規約の URL を出すと答えを待たずに同意済みとして入れるので、先にここで聞く
async function confirmAndroidTerms() {
  info('Android SDK を入れるには、利用規約への同意が必要です。内容を確かめてください:')
  info('  https://developer.android.com/studio/terms')
  info('Google のコマンドは、使ったコマンドの種類などの利用状況を Google へ送ります:')
  info('  https://policies.google.com/privacy')
  // 端末が無い所（CI・パイプ）では聞けないので、同意していないものとして扱う
  if (!process.stdin.isTTY) return false
  const terminal = readline.createInterface({ input: process.stdin, output: process.stdout })
  try {
    return /^y$/i.test((await terminal.question('   同意して入れますか？ [y/N] ')).trim())
  } finally {
    terminal.close()
  }
}

async function installAndroidCommandLineTools(sdk) {
  const url = `https://dl.google.com/android/repository/${ANDROID_CMDLINE_TOOLS}`
  info(`ダウンロードしています: ${url}`)
  const response = await fetch(url)
  if (!response.ok) throw new Error(`ダウンロードできません（HTTP ${response.status}）: ${url}`)
  const archive = Buffer.from(await response.arrayBuffer())
  if (createHash('sha1').update(archive).digest('hex') !== ANDROID_CMDLINE_TOOLS_SHA1) {
    throw new Error('ダウンロードしたファイルが、公式の一覧のチェックサムと合いません')
  }
  const parent = path.join(sdk, 'cmdline-tools')
  const latest = path.join(parent, 'latest')
  fs.mkdirSync(parent, { recursive: true })
  // 同じドライブに展開してから名前を変える（別のドライブへは、名前の変更で移せない）
  const work = fs.mkdtempSync(path.join(parent, 'download-'))
  try {
    const zip = path.join(work, ANDROID_CMDLINE_TOOLS)
    fs.writeFileSync(zip, archive)
    // Git Bash から実行すると PATH の tar は zip を読めない GNU tar なので、Windows のものを絶対パスで呼ぶ
    run(path.join(process.env.SystemRoot ?? 'C:\\Windows', 'System32', 'tar.exe'), ['-xf', zip, '-C', work])
    // latest があるのに sdkmanager が無いのは、途中まで入った状態。消さずに名前を変えて残す
    if (fs.existsSync(latest)) fs.renameSync(latest, `${latest}.${Date.now()}`)
    fs.renameSync(path.join(work, 'cmdline-tools'), latest)
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
}

async function setupAndroid() {
  const configured = process.env.ANDROID_HOME || process.env.ANDROID_SDK_ROOT
  // Android Studio のデフォルトの場所。Studio で入れたものがあれば、そのまま使える
  const sdk = configured || path.join(process.env.LOCALAPPDATA ?? path.join(os.homedir(), 'AppData', 'Local'), 'Android', 'Sdk')
  step(`Android SDK（${sdk}）`)
  const packages = missingAndroidPackages(sdk)
  if (packages.length === 0) {
    info('入っています')
  } else {
    if (!(await confirmAndroidTerms())) throw new Error('同意していないので、Android SDK は入れません')
    const sdkmanager = path.join(sdk, 'cmdline-tools', 'latest', 'bin', 'sdkmanager.bat')
    if (!fs.existsSync(sdkmanager)) await installAndroidCommandLineTools(sdk)
    run(process.env.ComSpec ?? 'cmd.exe', batchFileArgs(sdkmanager, [`--sdk_root=${sdk}`, '--install', ...packages]), { windowsVerbatimArguments: true })
  }
  if (configured) return
  run('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', "[Environment]::SetEnvironmentVariable('ANDROID_HOME', $env:GKILL_ANDROID_SDK, 'User')"],
    { env: { ...process.env, GKILL_ANDROID_SDK: sdk } })
  process.env.ANDROID_HOME = sdk
  info(`環境変数 ANDROID_HOME に設定しました: ${sdk}`)
}

export async function setupWindows({ minimal }) {
  // 入れたばかりで、開いたままの端末から実行されたときのため
  reloadPath()
  // 確認画面は2分で時間切れになり、手前に出ないことがある。気づかないと、入れられないまま次へ進む
  info('途中で Windows の「変更を許可しますか」が何度か出ます。2分以内に答えてください。')
  info('画面が止まって見えるときは、タスクバーで点滅している盾のアイコンを開いてください。')
  const canRun = (...commands) => commands.every(([command, ...args]) => output(command, args) !== null)
  const javaVersion = () => {
    const java = process.env.JAVA_HOME ? path.join(process.env.JAVA_HOME, 'bin', 'java.exe') : 'java'
    const res = spawnSync(java, ['-version'], { encoding: 'utf8' })
    return Number.parseInt(String(res.stderr ?? '').match(/version "(?:1\.)?(\d+)/)?.[1] ?? '0', 10)
  }
  const steps = [
    // go.mod のある場所で聞く。古い Go でも、必要なバージョンを自分で取ってくる設定なら使える
    () => wingetInstall('Go', 'GoLang.Go', () => output('go', ['env', 'GOVERSION'], path.join(ROOT, 'src', 'server')) !== null),
    () => wingetInstall('ffmpeg', 'Gyan.FFmpeg', () => canRun(['ffmpeg', '-version'], ['ffprobe', '-version'])),
    () => wingetInstall('vips', 'libvips.libvips', () => canRun(['vips', '--version'])),
    setupNpmPackages,
    setupPlaywright,
  ]
  if (!minimal) {
    steps.push(
      () => wingetInstall('JDK 17', 'EclipseAdoptium.Temurin.17.JDK', () => javaVersion() >= 17),
      setupRsrc,
      () => wingetInstall('Inno Setup 6', 'JRSoftware.InnoSetup', () => findISCC() !== null),
      setupAndroid,
    )
  }
  for (const install of steps) {
    try {
      await install()
    } catch (e) {
      info(`入れ終えていません: ${e.message}`)
    }
  }
}
