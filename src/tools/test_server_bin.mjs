#!/usr/bin/env node
// テスト用の gkill_server の場所（build/test_bin/）。npm run build_test_server の実体。
//
//   node src/tools/test_server_bin.mjs build   … 作業ツリーから build/test_bin/gkill_server(.exe) を go build -o で作る
//
// E2E（run-e2e.mjs）とテスト済みの記録（run_test_suite.mjs の server_tree）は、ここにある exe だけを使う。
// **PATH の gkill_server を使わないこと。** 開発機では PATH の gkill_server が本番サービスの実体
// （go install の出力先）であることがあり、E2E がそれを起動したり、npm test が go install で上書きしたりしていた。
// go install も使わない（同じ理由で本番の exe を上書きする）。
//
// 場所を固定しておくと、Windows のファイアウォールに一度許可（または拒否）した結果が次回以降も使われる
// （許可は exe の場所ごとに覚えられる）。テストのサーバは 127.0.0.1 でしか待ち受けないので、普段は確認自体が出ない。
//
// embed が空のまま go build すると、コンパイルは通るのに起動直後に終了する exe ができる（gkill-build-test スキル）。
// npm run build_test_server は prepare_install を先に実行するので、ここでは空でないことだけを確かめる。

import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..')
const EMBED_LOCALES_DIR = path.join(ROOT, 'src', 'server', 'gkill', 'api', 'embed', 'i18n', 'locales')

// TEST_BIN_DIR はリポジトリ直下からの相対パス（資料とメッセージに出す文字列）
export const TEST_BIN_DIR = 'build/test_bin'

// testServerBinPath はテスト用の gkill_server の絶対パス。Windows では拡張子まで付ける
// （拡張子の無いファイルは spawn で起動できない）。
export function testServerBinPath(root = ROOT, platform = process.platform) {
  const name = platform === 'win32' ? 'gkill_server.exe' : 'gkill_server'
  const join = platform === 'win32' ? path.win32.join : path.posix.join
  return join(root, ...TEST_BIN_DIR.split('/'), name)
}

// requireTestServerBin は exe があればそのパスを返し、無ければ作り方を添えて投げる。
export function requireTestServerBin(root = ROOT, platform = process.platform) {
  const bin = testServerBinPath(root, platform)
  if (!fs.existsSync(bin)) {
    throw new Error(`テスト用の gkill_server が無い: ${bin}\n先に npm run build_test_server を実行すること（作業ツリーから ${TEST_BIN_DIR}/ に作る。go install は使わない）`)
  }
  return bin
}

// testServerBuildEnv はテスト用の exe をビルドするときの環境変数を返す。
// 配布物と同じ命令でテストするため、amd64 の PC では GOAMD64=v3 にする（package.json の amd64 ビルドと同じ。ADR-0906）。
// arm64 などの PC では付けない（GOAMD64 は amd64 にしか効かず、付けても害は無いが意味が無い）。
// 利用者が GOAMD64 を自分で指定していれば、その値を使う
export function testServerBuildEnv(arch, env) {
  if (arch !== 'x64' || env.GOAMD64) return { ...env }
  return { ...env, GOAMD64: 'v3' }
}

function build() {
  if (!fs.existsSync(EMBED_LOCALES_DIR) || fs.readdirSync(EMBED_LOCALES_DIR).length === 0) {
    throw new Error('embed が空。先に npm run prepare_install を実行すること（npm run build_test_server なら自動で実行される）')
  }
  const bin = testServerBinPath()
  fs.mkdirSync(path.dirname(bin), { recursive: true })
  const res = spawnSync('go', ['build', '-o', bin, './gkill/main/gkill_server'], {
    cwd: path.join(ROOT, 'src', 'server'),
    stdio: 'inherit',
    env: testServerBuildEnv(process.arch, process.env),
  })
  if (res.error) throw new Error(`go を起動できない: ${res.error.message}`)
  if (res.status !== 0) throw new Error(`テスト用の gkill_server のビルドが失敗した（終了コード ${res.status}）`)
  console.log(`テスト用の gkill_server を作った: ${path.relative(ROOT, bin)}`)
}

// テストから import できるよう、直接実行されたときだけ動かす（Windows はドライブ文字が大文字のことも小文字のこともある）
function isDirectRun() {
  if (!process.argv[1]) return false
  const a = path.resolve(process.argv[1])
  const b = fileURLToPath(import.meta.url)
  return process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b
}

if (isDirectRun()) {
  const sub = process.argv[2]
  try {
    if (sub === 'build') build()
    else throw new Error(`使い方: node src/tools/test_server_bin.mjs build（指定: ${sub ?? 'なし'}）`)
  } catch (e) {
    console.error(e.message)
    process.exit(1)
  }
}
