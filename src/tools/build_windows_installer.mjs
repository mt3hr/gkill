#!/usr/bin/env node
// Windows インストーラー gkill_setup_<バージョン>.exe を作る（ADR-1004）。
//
// 作るもの（build/installer/ の下。追跡しない）:
//   gkill_server.exe   … build_windows_amd64 と同じフラグとアイコン（embed 込み）
//   gkill_launcher.exe … ログオン時タスクが起動する、ウィンドウを持たない起動用 exe（-H windowsgui）
//   plugins/<名前>/    … src/plugins/gkill_plugin_* を1本ずつビルドしたもの（exe と manifest.json）
//   plugins.generated.iss … インストーラーの「コンポーネントの選択」に並べるプラグインの一覧
//   out/gkill_setup_<バージョン>.exe
//
// 使い方:
//   npm run build_windows_installer                 … prepare_install（embed の作り直し）から全部
//   npm run build_windows_installer -- --skip-prepare … embed が作業ツリーのバージョンで揃っているときの作り直し
//   node src/tools/build_windows_installer.mjs --skip-prepare --release
//                                                   … npm run release だけが使う（ADR-0904）。テスト済みゲートと prepare_install の後に呼ばれ、
//                                                     release/ に gkill_setup_<バージョン>.exe と windows_amd64_gkill_plugins_<バージョン>.zip を置く
//
// --release を付けない実行は、テスト済みゲートを通らないので、作ったものを配らない。
//
// Windows（または WSL から Windows の連携）で動かす。ISCC.exe（Inno Setup 6）が見つからなければ止める（そのまま飛ばさない）。
// WSL では Windows 側の環境変数（ProgramFiles・LOCALAPPDATA）が見えないので、cmd.exe に聞いて /mnt/c の形へ直してから探す。

import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const SERVER_DIR = path.join(ROOT, 'src', 'server')
const PLUGINS_SRC_DIR = path.join(ROOT, 'src', 'plugins')
const BUILD_DIR = path.join(ROOT, 'build', 'installer')
const ISS_PATH = path.join(ROOT, 'src', 'installer', 'windows', 'gkill.iss')
const EMBED_LOCALES_DIR = path.join(SERVER_DIR, 'gkill', 'api', 'embed', 'i18n', 'locales')

// Inno はコンポーネント名を小文字で返すので、同梱プラグインの名前は小文字・数字・_ に限る（setup の --components が受け取る形）
export const PLUGIN_NAME_PATTERN = /^[a-z0-9_]+$/

function run(command, args, options = {}) {
  const res = spawnSync(command, args, { stdio: 'inherit', ...options })
  if (res.error) {
    throw new Error(`${command} を起動できません: ${res.error.message}`)
  }
  if (res.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} が失敗しました（終了コード ${res.status}）`)
  }
}

const isWindows = process.platform === 'win32'
const exe = (name) => (isWindows ? `${name}.exe` : name)

// installBasesFromEnv は Inno Setup 6 のデフォルトのインストール先の親（全利用者 / 利用者単位。winget --scope user は後者）を返す
export function installBasesFromEnv(windowsEnv) {
  return [windowsEnv['ProgramFiles(x86)'], windowsEnv.ProgramFiles, windowsEnv.LOCALAPPDATA && path.join(windowsEnv.LOCALAPPDATA, 'Programs')].filter(Boolean)
}

// findISCC は ISCC.exe を探す。PATH → デフォルトのインストール先の順。
// installBases はデフォルトで env から作る。WSL では Windows 側の環境変数を /mnt/c の形へ直したもの（windowsEnvFromWSL）を渡す
export function findISCC(env = process.env, exists = fs.existsSync, installBases = installBasesFromEnv(env)) {
  const candidates = []
  for (const dir of (env.PATH || env.Path || '').split(path.delimiter)) {
    if (dir) candidates.push(path.join(dir, 'ISCC.exe'))
  }
  for (const base of installBases) {
    candidates.push(path.join(base, 'Inno Setup 6', 'ISCC.exe'))
  }
  return candidates.find((candidate) => exists(candidate)) ?? null
}

// WSL_ENV_NAMES は WSL から cmd.exe に聞く Windows 側の環境変数（この順で1行ずつ echo する）
export const WSL_ENV_NAMES = ['ProgramFiles(x86)', 'ProgramFiles', 'LOCALAPPDATA']

// parseWindowsEnvEcho は `cmd.exe /c "echo %A%& echo %B%..."` の出力を、名前 → Windows のパスにする。
// 未定義の変数は cmd が `%名前%` のまま返すので捨てる
export function parseWindowsEnvEcho(stdout, names = WSL_ENV_NAMES) {
  const lines = String(stdout).split('\n').map((line) => line.replace(/\r$/, '').trim())
  const result = {}
  names.forEach((name, index) => {
    const value = lines[index] ?? ''
    if (value !== '' && value !== `%${name}%`) result[name] = value
  })
  return result
}

export function isWSL(env = process.env, platform = process.platform) {
  return platform === 'linux' && Boolean(env.WSL_DISTRO_NAME || env.WSL_INTEROP)
}

// windowsEnvFromWSL は WSL から Windows 側の環境変数を読み、wslpath で /mnt/c の形へ直す
export function windowsEnvFromWSL() {
  const command = WSL_ENV_NAMES.map((name) => `echo %${name}%`).join('& ')
  // cwd が Linux 側（\\wsl.localhost\...）だと cmd.exe が警告を混ぜるので、Windows のドライブから呼ぶ
  const res = spawnSync('cmd.exe', ['/c', command], { cwd: '/mnt/c', encoding: 'utf8' })
  if (res.status !== 0) {
    throw new Error('WSL から cmd.exe を呼べません（WSL の Windows 連携が無効）。インストーラーを作れないのでリリースを止めます')
  }
  const windowsEnv = {}
  for (const [name, value] of Object.entries(parseWindowsEnvEcho(res.stdout))) {
    const converted = spawnSync('wslpath', ['-u', value], { encoding: 'utf8' })
    if (converted.status === 0) windowsEnv[name] = converted.stdout.trim()
  }
  return windowsEnv
}

// releaseArtifactNames は --release が release/ に置くもの（verify_release_artifacts の一覧と同じ名前）
export function releaseArtifactNames(version) {
  return { installer: `gkill_setup_${version}.exe`, pluginsZip: `windows_amd64_gkill_plugins_${version}.zip` }
}

// pluginZipEntries はプラグインの zip に必ず入っているべきパス（plugins/<名前>/<実行ファイル>.exe と manifest.json）
export function pluginZipEntries(plugins) {
  return plugins.flatMap((plugin) => [`plugins/${plugin.name}/${plugin.executable}.exe`, `plugins/${plugin.name}/manifest.json`])
}

// generatePluginsIss は同梱プラグインを「コンポーネントの選択」と「コピーするファイル」に並べる。
// どれもデフォルトでは選ばない（クイックはプラグインなし。カスタムで選ぶ）。コピーするのは全部（保守で後から足せるように）。
// 取り込み元のログの保管（ADR-0324）に対応するプラグインがあれば、そのどれかを選んだときだけ出す
// チェック（[Tasks] の archivesources。デフォルトでオン）も並べる。gkill.iss の ArchiveSourcesParams が setup へ渡す
export function generatePluginsIss(plugins) {
  const lines = ['; build_windows_installer.mjs が生成する。手動で直さない', '']
  lines.push('[Components]')
  lines.push('Name: "plugins"; Description: "{cm:ComponentPlugins}"')
  for (const plugin of plugins) {
    // 7言語で同じ一覧を出すので、括弧は半角にする
    const label = plugin.repName ? `${plugin.repName} (${plugin.name})` : plugin.name
    lines.push(`Name: "plugins\\${plugin.name}"; Description: "${label.replaceAll('"', "'")}"`)
  }
  lines.push('')
  const archiving = plugins.filter((plugin) => plugin.archivesSources)
  if (archiving.length !== 0) {
    lines.push('[Tasks]')
    const components = archiving.map((plugin) => `plugins\\${plugin.name}`).join(' ')
    lines.push(`Name: "archivesources"; Description: "{cm:TaskArchiveSources}"; Components: ${components}`)
    lines.push('')
  }
  lines.push('[Files]')
  for (const plugin of plugins) {
    lines.push(`Source: "{#BuildDir}\\plugins\\${plugin.name}\\*"; DestDir: "{app}\\plugins\\${plugin.name}"; Flags: ignoreversion; Components: main`)
  }
  return lines.join('\r\n') + '\r\n'
}

// listPluginSources は src/plugins/gkill_plugin_* のうち manifest.json を持つモジュールを名前順に返す（examples/ は対象外）
export function listPluginSources(pluginsDir = PLUGINS_SRC_DIR) {
  const plugins = []
  for (const entry of fs.readdirSync(pluginsDir, { withFileTypes: true })) {
    if (!entry.isDirectory() || !entry.name.startsWith('gkill_plugin_')) continue
    const dir = path.join(pluginsDir, entry.name)
    const manifestPath = path.join(dir, 'manifest.json')
    if (!fs.existsSync(manifestPath)) continue
    const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'))
    if (manifest.name !== entry.name) {
      throw new Error(`${entry.name} の manifest の name（${manifest.name}）がフォルダ名と違います`)
    }
    if (!PLUGIN_NAME_PATTERN.test(manifest.name)) {
      throw new Error(`プラグインの名前 ${manifest.name} は小文字・数字・_ だけにしてください（インストーラーの選択が小文字で返るため）`)
    }
    plugins.push({
      name: manifest.name,
      repName: manifest.rep_name ?? '',
      executable: manifest.executable,
      dir,
      manifestPath,
      archivesSources: referencesArchiveSources(dir),
    })
  }
  return plugins.sort((a, b) => a.name.localeCompare(b.name))
}

// referencesArchiveSources はプラグインが取り込み元のログの保管（sdk.ConfigKeyArchiveSources。ADR-0324）に
// 対応しているかを、ソース（_test.go を除く直下の .go）で見る。名前の表を持たない（対応が増えても直さなくてよい）
export function referencesArchiveSources(pluginDir) {
  return fs
    .readdirSync(pluginDir)
    .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
    .some((name) => fs.readFileSync(path.join(pluginDir, name), 'utf8').includes('sdk.ConfigKeyArchiveSources'))
}

// GOAMD64=v3 は AVX2 などを前提にした命令でビルドする。package.json の amd64 ビルドと同じにする
// （AVX2 の無い CPU では起動直後に Go のランタイムが終了する。ADR-0906）
export function windowsGoBuildEnv(env) {
  return { ...env, CGO_ENABLED: '0', GOOS: 'windows', GOARCH: 'amd64', GOAMD64: 'v3' }
}

function goBuildWindows(cwd, output, ldflags) {
  run(exe('go'), ['build', '-trimpath', '-ldflags', ldflags, '-o', output, '.'], {
    cwd,
    env: windowsGoBuildEnv(process.env),
  })
}

function main() {
  const skipPrepare = process.argv.includes('--skip-prepare')
  const release = process.argv.includes('--release')
  const version = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')).version

  const iscc = isWSL() ? findISCC(process.env, fs.existsSync, installBasesFromEnv(windowsEnvFromWSL())) : findISCC()
  if (!iscc) {
    throw new Error('ISCC.exe（Inno Setup 6）が見つかりません。Windows 側で `winget install JRSoftware.InnoSetup --source winget` で入れてください')
  }
  console.log(`ISCC: ${iscc}`)

  if (!skipPrepare) {
    // Windows の npm は .cmd なのでシェル経由で起動する。引数を配列で渡すとシェルが連結するだけで警告になるので、1本の文字列にする
    const res = spawnSync('npm run prepare_install', { cwd: ROOT, stdio: 'inherit', shell: true })
    if (res.status !== 0) {
      throw new Error(`npm run prepare_install が失敗しました（終了コード ${res.status}）`)
    }
  }
  // embed が空のまま go build すると、コンパイルは通るのに起動直後に終了する exe ができる（gkill-build-test スキル）
  if (!fs.existsSync(EMBED_LOCALES_DIR) || fs.readdirSync(EMBED_LOCALES_DIR).length === 0) {
    throw new Error('embed が空です。--skip-prepare を外すか、先に npm run prepare_install を実行してください')
  }

  fs.rmSync(BUILD_DIR, { recursive: true, force: true })
  fs.mkdirSync(path.join(BUILD_DIR, 'plugins'), { recursive: true })

  // gkill_server.exe（アイコン付き。build_windows_amd64 と同じ）
  const serverMainDir = path.join(SERVER_DIR, 'gkill', 'main', 'gkill_server')
  const syso = path.join(serverMainDir, 'resource_windows_amd64.syso')
  run(exe('rsrc'), ['-ico', path.join(ROOT, 'public', 'favicon.ico'), '-o', syso, '-arch', 'amd64'])
  try {
    goBuildWindows(serverMainDir, path.join(BUILD_DIR, 'gkill_server.exe'), '-s -w')
  } finally {
    fs.rmSync(syso, { force: true })
  }

  // gkill_launcher.exe（ウィンドウなし）
  goBuildWindows(path.join(SERVER_DIR, 'gkill', 'main', 'gkill_launcher'), path.join(BUILD_DIR, 'gkill_launcher.exe'), '-s -w -H windowsgui')

  // 同梱プラグイン
  const plugins = listPluginSources()
  for (const plugin of plugins) {
    const outDir = path.join(BUILD_DIR, 'plugins', plugin.name)
    fs.mkdirSync(outDir, { recursive: true })
    console.log(`\n=== plugin ${plugin.name}`)
    goBuildWindows(plugin.dir, path.join(outDir, `${plugin.executable}.exe`), '-s -w')
    fs.copyFileSync(plugin.manifestPath, path.join(outDir, 'manifest.json'))
  }
  fs.writeFileSync(path.join(BUILD_DIR, 'plugins.generated.iss'), '\ufeff' + generatePluginsIss(plugins), 'utf8')

  // ISCC は Windows のパスで受ける（WSL からでも Windows 側の exe を呼ぶ）
  const toWindowsPath = (p) => (isWindows ? p : spawnSync('wslpath', ['-w', p], { encoding: 'utf8' }).stdout.trim())
  run(iscc, [`/DAppVersion=${version}`, `/DBuildDir=${toWindowsPath(BUILD_DIR)}`, toWindowsPath(ISS_PATH)])

  const outFile = path.join(BUILD_DIR, 'out', `gkill_setup_${version}.exe`)
  if (!fs.existsSync(outFile)) {
    throw new Error(`インストーラーができていません: ${outFile}`)
  }
  console.log(`\nインストーラー: ${outFile}`)

  if (release) {
    // インストーラーに入れたのと同じビルド物を、プラグインだけの zip にもする（SHA256SUMS に載せて中身を検査するため。ADR-0904）
    const names = releaseArtifactNames(version)
    const releaseDir = path.join(ROOT, 'release')
    fs.mkdirSync(releaseDir, { recursive: true })
    fs.copyFileSync(outFile, path.join(releaseDir, names.installer))
    const zipPath = path.join(releaseDir, names.pluginsZip)
    fs.rmSync(zipPath, { force: true })
    run('7za', ['a', '-tzip', '-mx9', zipPath, 'plugins'], { cwd: BUILD_DIR })
    console.log(`release/${names.installer}\nrelease/${names.pluginsZip}`)
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main()
  } catch (e) {
    console.error(`[build_windows_installer] ${e.message}`)
    process.exit(1)
  }
}
