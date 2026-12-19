/**
 * E2E test runner: starts gkill_server and Vite dev server on free ports,
 * runs Playwright, then cleans up.
 *
 * ポートは毎回空きポートを割り当てる。開発機では本番のgkill_serverが常駐して
 * :9999 を使用していることがあり、固定ポートだと起動できない・本番に向けて
 * テストが走ってしまうため。
 *
 * 起動する gkill_server は build/test_bin/ の exe だけ（npm run build_test_server が作る）。
 * PATH の gkill_server は探さない。開発機では PATH の gkill_server が本番サービスの実体
 * （go install の出力先）であることがあり、それを E2E が起動していた。
 */
import { execFileSync, execSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import http from 'node:http'
import { getFreePorts } from './free-port.mjs'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'

// 無ければここで止める（作り方つき）。spawn の ENOENT を待つより原因が分かる
let gkillServerBin
try {
  gkillServerBin = requireTestServerBin()
} catch (e) {
  console.error(`[E2E] ${e.message}`)
  process.exit(1)
}

const home = process.env.HOME || process.env.USERPROFILE || ''
const testHome = path.join(home, 'gkill_test')
// サンプルデータ検証用の別home。名前に gkill_test を含めることで、
// 下の leftover kill の対象 (`*gkill_test*`) に自動で入る
const sampleTestHome = path.join(home, 'gkill_test_sample')
const sampleDataDir = path.join(process.cwd(), 'resources', 'gkill_sample_data')

// 0. Kill leftover gkill_server from previous E2E runs.
//    テストhome配下を指しているプロセスだけを対象にする (常駐している本番サーバは終了させない)
if (process.platform === 'win32') {
  // PowerShell側はシングルクォートだけで書く (cmd.exe経由の二重引用符エスケープを避けるため)
  const psCommand =
    "Get-CimInstance Win32_Process | " +
    "Where-Object { $_.Name -eq 'gkill_server.exe' -and $_.CommandLine -like '*gkill_test*' } | " +
    'ForEach-Object { Stop-Process -Id $_.ProcessId -Force }'
  try {
    execSync(`powershell -NoProfile -Command "${psCommand}"`, { stdio: 'ignore' })
  } catch { /* no process */ }
} else {
  try { execSync('pkill -f "gkill_server.*gkill_test"', { stdio: 'ignore' }) } catch { /* no process */ }
}
// Wait for file locks to release after killing
await new Promise(r => setTimeout(r, 2000))

// 1. Clean test home directory
try {
  if (fs.existsSync(testHome)) {
    fs.rmSync(testHome, { recursive: true, force: true })
  }
} catch {
  // ignore — may have locked files from previous run
}
fs.mkdirSync(testHome, { recursive: true })

// 1.5. Prepare sample-data home (サンプルデータ起動スモーク用)。
//      コミット済みの resources/ を gkill_server に直接触らせてはいけない
//      (DAOは開くだけでスキーマ移行やIDFスキャンでDBを書き換え、リポジトリが汚れる)
//      ので、必ずコピーへ差し替える。
try {
  if (fs.existsSync(sampleTestHome)) {
    fs.rmSync(sampleTestHome, { recursive: true, force: true })
  }
} catch {
  // ignore — may have locked files from previous run
}
fs.cpSync(sampleDataDir, sampleTestHome, { recursive: true })
// 意味検索のモデル（試験用の小さなもの）は、サンプル用のホームにだけ置く。
// 本体のホームには置かない —— モデルが無い環境の画面（「意味」を出さない）で他の spec を実行するため。
const semanticModelVersion = 'e2e-tiny'
const semanticDir = path.join(sampleTestHome, 'tools', 'semantic')
fs.cpSync(
  path.join(process.cwd(), 'src', 'server', 'gkill', 'semantic', 'testdata', 'tiny'),
  path.join(semanticDir, semanticModelVersion),
  { recursive: true },
)
fs.writeFileSync(
  path.join(semanticDir, 'installed.json'),
  JSON.stringify({ version: semanticModelVersion, source: 'gkill', dir: semanticModelVersion }),
)

// 2. Allocate free ports and start gkill_server with test home
const [gkillPort, vitePort, samplePort] = await getFreePorts(3)
const gkillBaseUrl = `http://127.0.0.1:${gkillPort}`
const viteBaseUrl = `http://127.0.0.1:${vitePort}`
const sampleBaseUrl = `http://127.0.0.1:${samplePort}`

console.log(`[E2E] Starting ${gkillServerBin} on ${gkillBaseUrl} with --gkill_home_dir ${testHome}`)
const server = spawn(gkillServerBin, [
  '--gkill_home_dir', testHome,
  '--address', `127.0.0.1:${gkillPort}`,
  '--disable_tls',
  '--log', 'none',
], {
  stdio: ['ignore', 'pipe', 'pipe'],
  detached: false,
})

server.stdout.on('data', (d) => process.stdout.write(`[gkill_server] ${d}`))
server.stderr.on('data', (d) => process.stderr.write(`[gkill_server] ${d}`))

// gkill_server の起動失敗を即座に捕まえる監視。
// waitForServer は接続できないあいだ待ち続けるだけなので、次の2つを別に監視する:
//   - spawn 自体の失敗 ('error'。exe を起動できない)
//   - waitForServer 成功前のプロセス終了 ('exit'。起動直後のクラッシュ)
// どちらも「30秒待って失敗」より早く、原因の分かるメッセージで失敗させられる。
// waitForServer が成功したらこの監視は外す (テスト後の stopServers の kill を
// 起動失敗と誤検知しないため)。
let onServerError = null
let onServerEarlyExit = null
const serverStartupFailed = new Promise((_resolve, reject) => {
  onServerError = (err) => {
    reject(new Error(
      `gkill_server を起動できませんでした: ${err.message}\n` +
      '作り直すなら npm run build_test_server',
    ))
  }
  onServerEarlyExit = (code, signal) => {
    reject(new Error(
      `gkill_server が起動途中で終了しました (code=${code}, signal=${signal})\n` +
      'embed が空のまま作った exe は起動直後に終了する。npm run build_test_server で作り直すこと',
    ))
  }
  server.on('error', onServerError)
  server.on('exit', onServerEarlyExit)
})
// race で受け取るが、リスナー登録から race までのわずかな間に reject しても
// unhandledRejection にならないよう、ここでも処理しておく (実処理は race 側)。
serverStartupFailed.catch(() => { /* handled by Promise.race below */ })

function detachServerStartupWatchers() {
  if (onServerError) { server.off('error', onServerError); onServerError = null }
  if (onServerEarlyExit) { server.off('exit', onServerEarlyExit); onServerEarlyExit = null }
}

// サンプルデータ入りの2台目。--address がDB内の ADDRESS(127.0.0.1:8888) より優先されるので
// ポート衝突しない (gkill_options.ResolveServerAddress)
//
// 起動の前に migrate を同期で実行する（ADR-0224）。コミット済みのサンプルが古いバージョンのまま残っていると
// サーバは起動を拒否し、下の待ち合わせは「30秒で起動せず」としか言えない。ここなら理由が出る。
// やることが無ければ何もせずに成功する。--address を付けるのは、稼働確認が DB 内の 127.0.0.1:8888 を見ないようにするため。
console.log(`[E2E] Migrating sample-data home ${sampleTestHome}`)
try {
  execFileSync(gkillServerBin, [
    '--gkill_home_dir', sampleTestHome,
    '--address', `127.0.0.1:${samplePort}`,
    '--log', 'none',
    'migrate',
  ], { stdio: 'inherit' })
} catch (e) {
  console.error(`[E2E] migrate of the sample-data home failed: ${e.message}`)
  // stopServers は下で定義する（sampleServer をまだ作っていない）ので、ここでは本体のサーバだけ止める
  detachServerStartupWatchers()
  server.kill()
  process.exit(1)
}

console.log(`[E2E] Starting sample-data gkill_server on ${sampleBaseUrl} with --gkill_home_dir ${sampleTestHome}`)
const sampleServer = spawn(gkillServerBin, [
  '--gkill_home_dir', sampleTestHome,
  '--address', `127.0.0.1:${samplePort}`,
  '--disable_tls',
  '--log', 'none',
], {
  stdio: ['ignore', 'pipe', 'pipe'],
  detached: false,
})
sampleServer.stdout.on('data', (d) => process.stdout.write(`[gkill_server sample] ${d}`))
sampleServer.stderr.on('data', (d) => process.stderr.write(`[gkill_server sample] ${d}`))

let vite = null

function stopServers() {
  if (vite) {
    console.log('[E2E] Stopping Vite dev server')
    vite.kill()
    vite = null
  }
  if (server.exitCode === null) {
    console.log('[E2E] Stopping gkill_server')
    server.kill()
  }
  if (sampleServer.exitCode === null) {
    console.log('[E2E] Stopping sample-data gkill_server')
    sampleServer.kill()
  }
}

// 3. Wait for a server to be ready
async function waitForServer(url, timeoutMs = 30000) {
  const start = Date.now()
  while (Date.now() - start < timeoutMs) {
    try {
      await new Promise((resolve, reject) => {
        const req = http.request(url, { method: 'GET', timeout: 3000 }, () => resolve())
        req.on('error', reject)
        req.on('timeout', () => { req.destroy(); reject(new Error('timeout')) })
        req.end()
      })
      return true
    } catch {
      await new Promise(r => setTimeout(r, 500))
    }
  }
  return false
}

let exitCode = 0
try {
  // 起動確認とプロセスの起動失敗を競わせる。失敗すれば serverStartupFailed が
  // 原因つきで reject し、この try の catch で処理される。
  const started = await Promise.race([
    waitForServer(`${gkillBaseUrl}/`),
    serverStartupFailed,
  ])
  if (!started) {
    throw new Error('gkill_server failed to start within 30 seconds')
  }
  // 起動確認できたので監視を外す (以降の server.kill() を誤検知しないため)
  detachServerStartupWatchers()
  console.log('[E2E] gkill_server is ready')

  if (!await waitForServer(`${sampleBaseUrl}/`)) {
    throw new Error('sample-data gkill_server failed to start within 30 seconds')
  }
  console.log('[E2E] sample-data gkill_server is ready')

  // 4. Start Vite dev server proxying /api to the test gkill_server.
  //    これを立てないとCRUD系のspecがskipされる。proxy先を明示することで
  //    本番の:9999に書き込んでしまう事故も防ぐ。
  //    シェル経由 (npx) だとWindowsでkillが子プロセスに届かないのでnodeで直接起動する
  console.log(`[E2E] Starting Vite dev server on ${viteBaseUrl}`)
  const viteBin = path.join(process.cwd(), 'node_modules', 'vite', 'bin', 'vite.js')
  vite = spawn(process.execPath, [viteBin, '--host', '127.0.0.1', '--port', String(vitePort), '--strictPort'], {
    stdio: ['ignore', 'pipe', 'pipe'],
    detached: false,
    env: { ...process.env, GKILL_API_PROXY_TARGET: gkillBaseUrl },
  })
  vite.stdout.on('data', (d) => process.stdout.write(`[vite] ${d}`))
  vite.stderr.on('data', (d) => process.stderr.write(`[vite] ${d}`))

  if (!await waitForServer(`${viteBaseUrl}/`, 60000)) {
    throw new Error('Vite dev server failed to start within 60 seconds')
  }
  console.log('[E2E] Vite dev server is ready')

  // 5. Run Playwright tests (追加引数はそのままplaywrightに渡す: npm run test_client_e2e -- foo.spec.ts --workers=1)
  const playwrightArgs = process.argv.slice(2)
  try {
    // シェルを経由させないため、Vite起動と同じくnodeでCLIを直接呼び出す。
    // npx経由だと追加引数がそのままシェルに解釈される
    const playwrightBin = path.join(process.cwd(), 'node_modules', '@playwright', 'test', 'cli.js')
    execFileSync(process.execPath, [playwrightBin, 'test', ...playwrightArgs], {
      stdio: 'inherit',
      cwd: process.cwd(),
      env: {
        ...process.env,
        GKILL_E2E_BASE_URL: gkillBaseUrl,
        GKILL_E2E_VITE_URL: viteBaseUrl,
        GKILL_E2E_SAMPLE_URL: sampleBaseUrl,
        GKILL_E2E_SAMPLE_HOME: sampleTestHome,
      },
    })
  } catch (e) {
    exitCode = e.status || 1
  }
} catch (e) {
  console.error(`[E2E] ${e.message}`)
  exitCode = 1
} finally {
  // 6. Stop servers
  stopServers()
}

// Give it a moment to release files
await new Promise(r => setTimeout(r, 1000))

process.exit(exitCode)
