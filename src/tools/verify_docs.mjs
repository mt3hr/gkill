#!/usr/bin/env node
// ドキュメント検証ツール（docs CI）
//
// 目的: 手書きの件数・相互リンク・参照パス・Mermaid をコードから検証し、
//       ドリフト（コード変更で docs の記載が古くなること）を防ぐ。
//
// 使い方:
//   node src/tools/verify_docs.mjs         検証（不整合があれば exit 1）
//   node src/tools/verify_docs.mjs --list  実測メトリクスを表示して終了
//   node src/tools/verify_docs.mjs --count-phrases
//       件数検査（buildCountAssertions）が資料に要求する語句を {"phrases":[…]} で出して終了。
//       コミット時の「実データの形」の検査（この PC の利用者設定側 check_personal_info.mjs --shapes）が、
//       コード由来の件数を免除するために呼ぶ。npm script を経由しない直接起動なので attestation は記録されない。
//
// 依存なし（Node 標準のみ）。リポジトリルートからでも任意の CWD からでも動作する。
//
// ファイル名の実在まで検査する理由と、除外を2種類に絞った理由:
// documents/adr/0803-verify-docs-checks-filenames.md

import { execFileSync, execSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import zlib from 'node:zlib'
import {
  renderAll, listImageCopies, extractImageRefs, imageRefProblems, IMAGE_FILE_RE, IMAGES_DIR, OUT_DIR, SRC_DIR,
} from './manual_build.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..') // src/tools/ → リポジトリルート

// ─────────────────────────────────────────────────────────────
// ユーティリティ
// ─────────────────────────────────────────────────────────────
const abs = (p) => path.join(ROOT, p)
const readText = (p) => fs.readFileSync(abs(p), 'utf8')
const exists = (p) => fs.existsSync(abs(p))

function listFiles(dir, filter) {
  const full = abs(dir)
  if (!fs.existsSync(full)) return []
  return fs.readdirSync(full).filter(filter)
}

// dir 直下の該当ファイル数。suffix で絞り、excludeTest でテストを除く。
function countIn(dir, suffix, { excludeTest = false, prefix = '' } = {}) {
  return listFiles(dir, (f) =>
    f.endsWith(suffix) &&
    f.startsWith(prefix) &&
    !(excludeTest && (f.endsWith('_test' + suffix) || f.endsWith('.test' + suffix) || f.endsWith('.spec' + suffix)))
  ).length
}

// dir 以下を再帰的にスキャンしてフルパス配列を返す。
function listFilesRec(dir, filter) {
  const full = abs(dir)
  if (!fs.existsSync(full)) return []
  const out = []
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, e.name)
      if (e.isDirectory()) walk(p)
      else if (filter(e.name, p)) out.push(p)
    }
  }
  walk(full)
  return out
}

// ファイルの行数。docs が「約N行」と書いている値の実測に使う。
function lineCount(rel) {
  if (!exists(rel)) return 0
  return readText(rel).split(/\r?\n/).length
}

// ファイル群に正規表現が何回マッチするかの合計（静的計数）。
function countMatches(files, re) {
  let n = 0
  for (const f of files) {
    const m = fs.readFileSync(f, 'utf8').match(re)
    if (m) n += m.length
  }
  return n
}

const errors = []
const warnings = []
const err = (m) => errors.push(m)
const warn = (m) => warnings.push(m)

// ─────────────────────────────────────────────────────────────
// 1. 実測メトリクスの計算
// ─────────────────────────────────────────────────────────────
function computeMetrics() {
  const handlers = listFiles('src/server/gkill/api/gkill_server_api',
    (f) => f.startsWith('handle_') && f.endsWith('.go')).length
  const reqRes = listFiles('src/server/gkill/api/req_res',
    (f) => f.endsWith('.go')).length
  const views = listFiles('src/client/pages/views', (f) => f.endsWith('.vue')).length
  const dialogs = listFiles('src/client/pages/dialogs', (f) => f.endsWith('.vue')).length
  const pages = listFiles('src/client/pages', (f) => f.endsWith('.vue')).length

  // エンドポイント数 = gkill_server_api_address.go のルート表（apiRoutes）の行数。
  //   表は serve.go とテストハーネスがそのまま登録する定義元なので「定義数」と「登録数」は同じ数。
  //   かつては定義（アドレス定数）と登録（serve.go の HandleFunc）が別で、「92件定義・90件登録」
  //   という二重の数を資料に書かせていた（ADR-0709）。
  //   行の書式 `{Path: "...", Method: "...", Auth: ..., Body: ..., Handler: g.HandleXxx},` は
  //   表の冒頭コメントで決めている（TS 側の gkill-api.test.ts も同じ正規表現で読む）。
  const addressGo = readText('src/server/gkill/api/gkill_server_api/gkill_server_api_address.go')
  const routeRows = [...addressGo.matchAll(/\{Path:\s*"([^"]+)",\s*Method:\s*"(GET|POST)",\s*Auth:\s*(\w+),/g)]
  const endpoints = routeRows.length
  const endpointsPost = routeRows.filter((m) => m[2] === 'POST').length
  const endpointsGet = routeRows.filter((m) => m[2] === 'GET').length
  if (endpoints === 0) err('ルート表（gkill_server_api_address.go の apiRoutes）を読み取れない。行の書式が変わったなら verify_docs の正規表現も直すこと')

  // 認証区分別の件数。表の authNone / authSession / authSessionRepos は
  // auth_middleware.go の wrapNoAuth（capped 含む）/ wrapAuth / wrapAuthRepos と1対1。
  const authCount = (kind) => routeRows.filter((m) => m[3] === kind).length
  const wrapNoAuth = authCount('authNone')
  const wrapAuth = authCount('authSession')
  const wrapAuthRepos = authCount('authSessionRepos')

  // i18n キー数（全ロケール一致を検査、ja を代表値に）
  const localeFiles = listFiles('src/locales', (f) => f.endsWith('.json'))
  const localeKeyCounts = {}
  for (const f of localeFiles) {
    try {
      const obj = JSON.parse(readText(path.join('src/locales', f)))
      localeKeyCounts[f] = Object.keys(obj).length
    } catch (e) {
      err(`locale JSON parse 失敗: src/locales/${f}: ${e.message}`)
    }
  }
  const i18nKeys = localeKeyCounts['ja.json']

  return {
    handlers, reqRes, views, dialogs, pages, endpoints, i18nKeys,
    endpointsPost, endpointsGet,
    wrapNoAuth, wrapAuth, wrapAuthRepos,
    componentTotal: views + dialogs + pages,
    localeKeyCounts,
    ...computeDirMetrics(),
    ...computeTestMetrics(),
    ...computeMiscMetrics(),
  }
}

// ─────────────────────────────────────────────────────────────
// 1-b. ディレクトリ別ファイル数
//   README.md 群が「（N ファイル）」と書いている数値の実測。
//   テストを含むか否かは doc 側の書き方に合わせて両方を出す。
// ─────────────────────────────────────────────────────────────
// useFloatingDialog() を使うダイアログ（src/client/pages/dialogs/*.vue）の本数。
// ダイアログの大半は .vue 本体では呼ばず、`@/classes/use-xxx-dialog` のコンポーザブルが呼ぶので、
// .vue から `@/classes/` の import を（コンポーザブル同士の import も含めて）辿って到達するかを見る。
// 定義ファイル use-floating-dialog.ts 自体は辿らない（型だけ import しても「使っている」にしないため）。
function countFloatingDialogs() {
  const DIALOGS = 'src/client/pages/dialogs'
  const CLASSES = 'src/client/classes'
  const DEFINITION = `${CLASSES}/use-floating-dialog.ts`
  const memo = new Map()
  const reaches = (rel, visiting) => {
    if (memo.has(rel)) return memo.get(rel)
    if (rel === DEFINITION || visiting.has(rel) || !exists(rel)) return false
    visiting.add(rel)
    const src = readText(rel)
    let found = /\buseFloatingDialog\(/.test(src)
    for (const m of found ? [] : src.matchAll(/from\s+['"]@\/classes\/([\w\-/]+)['"]/g)) {
      if (reaches(`${CLASSES}/${m[1]}.ts`, visiting)) { found = true; break }
    }
    memo.set(rel, found)
    return found
  }
  return listFiles(DIALOGS, (f) => f.endsWith('.vue')).filter((f) => reaches(`${DIALOGS}/${f}`, new Set())).length
}

function computeDirMetrics() {
  const SA = 'src/server/gkill/api/gkill_server_api'
  const API = 'src/server/gkill/api'
  const DN = 'src/client/classes/dnote'
  return {
    // api/ 直下と小さなサブパッケージ（api/README.md の「（N ファイル）」。テストを含めて数えている）
    apiRootGo: countIn(API, '.go'),
    apiRootTestGo: listFiles(API, (f) => f.endsWith('_test.go')).length,
    apiFindGo: countIn(`${API}/find`, '.go'),
    apiFindWordGo: countIn(`${API}/find_word`, '.go'),
    apiGkillPluginGo: countIn(`${API}/gkill_plugin`, '.go'),
    apiGpslogsGo: countIn(`${API}/gpslogs`, '.go'),
    apiSafefetchGo: countIn(`${API}/safefetch`, '.go'),
    // gkill_server_api/ の全ファイル数（.go に README.md / ABOUT_TEST.md を足した数。README の「合計」行）。
    // 数える対象を名前で限る。readdirSync は testdata/ などのサブディレクトリも返すので、
    // 全エントリを数えると README の内訳（基盤 + 実装 + テスト + README 1 + ABOUT_TEST 1）と合わなくなる
    serverApiAllFiles: listFiles(SA, (f) => f.endsWith('.go') || f === 'README.md' || f === 'ABOUT_TEST.md').length,
    // サーバ
    serverApiGo: countIn(SA, '.go'),
    serverApiTest: listFiles(SA, (f) => f.endsWith('_test.go')).length,
    // handlers（既存）はテストも含む handle_*.go。実装本数は別に出す。
    handlersImpl: listFiles(SA, (f) => f.startsWith('handle_') && f.endsWith('.go') && !f.endsWith('_test.go')).length,
    serverApiBase: listFiles(SA, (f) => f.endsWith('.go') && !f.startsWith('handle_') && !f.endsWith('_test.go')).length,
    reqResType: countIn('src/server/gkill/api/req_res', '.go', { excludeTest: true }),
    kftlGo: countIn('src/server/gkill/api/kftl', '.go'),
    // message/README.md の「ファイル一覧」はテストも含めて数えている。
    messageGo: countIn('src/server/gkill/api/message', '.go'),
    repsGo: countIn('src/server/gkill/dao/reps', '.go'),
    repsImpl: countIn('src/server/gkill/dao/reps', '.go', { excludeTest: true }),
    // usecase/README.md が数えているのは本番の実装面。
    // テストファイルを混ぜると「ファイル一覧」に載っていないファイルまで数に入り、
    // 「Add 系 12 + Update 系 13 + ...」という関数の内訳とも合わなくなる
    usecaseGo: countIn('src/server/gkill/usecase', '.go', { excludeTest: true }),
    usecaseFuncs: countMatches(
      listFilesRec('src/server/gkill/usecase', (f) => f.endsWith('.go') && !f.endsWith('_test.go')), /^func /gm),
    sdkGo: countIn('src/server/gkill/plugin/sdk', '.go'),
    // クライアント
    classesRoot: countIn('src/client/classes', '.ts'),
    classesUse: countIn('src/client/classes', '.ts', { prefix: 'use-' }),
    // gkill-api.ts は編集のたびに数行動くので、100の位に丸めた「約N,N00行」を検査する。
    // 丸めない行数で検査すると1行足すたびに docs CI が失敗して、かえって形骸化する。
    gkillApiLinesApprox: Math.round(lineCount('src/client/classes/api/gkill-api.ts') / 100) * 100,
    classesApiRoot: countIn('src/client/classes/api', '.ts'),
    classesApiReqRes: countIn('src/client/classes/api/req_res', '.ts'),
    classesDatasRoot: countIn('src/client/classes/datas', '.ts'),
    kftlTsRoot: countIn('src/client/classes/kftl', '.ts'),
    dnoteRoot: countIn(DN, '.ts'),
    dnoteAggregateTarget: countIn(`${DN}/dnote-aggregate-target`, '.ts'),
    dnotePredicate: countIn(`${DN}/dnote-predicate`, '.ts'),
    dnoteTargetKyouPredicate: countIn(`${DN}/dnote-predicate/target-kyou-predicate`, '.ts'),
    dnoteKeyGetter: countIn(`${DN}/dnote-key-getter`, '.ts'),
    // ビュー / ダイアログのプレフィックス別
    viewsAdd: countIn('src/client/pages/views', '.vue', { prefix: 'add-' }),
    viewsEdit: countIn('src/client/pages/views', '.vue', { prefix: 'edit-' }),
    viewsConfirm: countIn('src/client/pages/views', '.vue', { prefix: 'confirm-' }),
    dialogsAdd: countIn('src/client/pages/dialogs', '.vue', { prefix: 'add-' }),
    dialogsEdit: countIn('src/client/pages/dialogs', '.vue', { prefix: 'edit-' }),
    dialogsConfirm: countIn('src/client/pages/dialogs', '.vue', { prefix: 'confirm-' }),
    // useFloatingDialog() を共有するダイアログの本数（frontend-architecture.md の「N ダイアログ中 M 件」）
    dialogsFloating: countFloatingDialogs(),
  }
}

// ─────────────────────────────────────────────────────────────
// 1-c. テスト件数（すべて「静的計数」）
//   実行件数は .each 展開 / skip / プロジェクト数で変わるため一致しない。
//   doc 側にも「静的計数」と明記して、実行結果と混同させないこと。
// ─────────────────────────────────────────────────────────────
const GO_TEST_RE = /^func Test/gm
const VITEST_RE = /^\s*(it|test)(\.each)?\(/gm
const PW_TEST_RE = /^\s*test\(/gm
// MCP サーバ（Go）は旧 vitest の describe / test の階層を TestXxx → t.Run に 1:1 で移してあるので、
// 静的計数は t.Run（サブテスト宣言）を数える。Go バックエンドの表とは別枠（二重計上しない）。
export const MCP_TEST_RE = /^\s*t\.Run\(/gm
const MCP_DIR = 'src/server/gkill/mcp'

// composeTools(...) の1行を読んで、そのサーバが載せるツール名の個数を返す。
// namesInModule(modName) はモジュール（ReadTools / WriteTools / PluginTools）の定義名一覧、
// 不明なモジュール名なら null。filterTools(Mod, set) は同じソース内の `set = newNameSet(...)` の
// 名前集合で絞る。定義 `func composeTools(lists ...)` ではなく `return composeTools(...)` を読む。
export function countComposedToolNames(src, namesInModule) {
  return composedToolNames(src, namesInModule).size
}

// countComposedToolNames と同じ読み方で、個数ではなくツール名の集合を返す。境界対応表（どのツールがどのサーバに載るか）も同じ読み方を使う。
export function composedToolNames(src, namesInModule) {
  const names = new Set()
  const compose = src.match(/return composeTools\(([^\n]*)\)\s*$/m)
  if (!compose) return names
  for (const item of compose[1].matchAll(/filterTools\((\w+),\s*(\w+)\)|(\w+)/g)) {
    const modName = item[1] || item[3]
    let modNames = namesInModule(modName)
    if (modNames === null || modNames === undefined) continue
    if (item[2]) {
      const setBlock = src.match(new RegExp(`${item[2]} = newNameSet\\(([\\s\\S]*?)\\n\\)`))
      if (setBlock) {
        const allow = new Set([...setBlock[1].matchAll(/"(gkill_[a-z_0-9]+)"/g)].map((x) => x[1]))
        modNames = modNames.filter((n) => allow.has(n))
      }
    }
    for (const n of modNames) names.add(n)
  }
  return names
}

// MCP のツール定義モジュール（composeTools の引数名 → 定義ファイル）
const MCP_TOOL_MODULES = {
  ReadTools: `${MCP_DIR}/read_tools.go`,
  WriteTools: `${MCP_DIR}/write_tools.go`,
  PluginTools: `${MCP_DIR}/plugin_tools.go`,
}
// 定義ファイルに書かれたツール名（`tool("gkill_…"` / `"name", "gkill_…"`）
function mcpToolNamesIn(rel) {
  return exists(rel)
    ? [...readText(rel).matchAll(/(?:\btool\(|"name",)\s*"(gkill_[a-z_0-9]+)"/g)].map((m) => m[1])
    : []
}
// server_*.go が載せるツール名の集合
function mcpServerToolNames(rel) {
  return exists(rel)
    ? composedToolNames(readText(rel), (modName) => (MCP_TOOL_MODULES[modName] ? mcpToolNamesIn(MCP_TOOL_MODULES[modName]) : null))
    : new Set()
}

// テストファイルの列挙（フルパス）。件数（computeTestMetrics）と ABOUT_TEST.md への記載漏れの検査
// （checkTestFileCoverageFiles）が同じ集合を見るよう、ここ1箇所で列挙する。
// プラグイン（src/plugins/）の _test.go は独立モジュールで plugins/ABOUT_TEST.md がモジュール単位に
// 書くので、ここには含めない（件数は pluginGoTests が別に数える）。
function listTestFiles() {
  const isMcp = (f) => f.split(path.sep).join('/').includes('/' + MCP_DIR + '/')
  // @Test を1つでも含む .kt（＝テストファイル）
  const ktTestFiles = (dir) => listFilesRec(dir, (f) => f.endsWith('.kt'))
    .filter((f) => /@Test/.test(fs.readFileSync(f, 'utf8')))
  return {
    goTestFiles: listFilesRec('src/server', (f) => f.endsWith('_test.go')).filter((f) => !isMcp(f)),
    unitFiles: listFilesRec('src/client/__tests__/unit', (f) => f.endsWith('.test.ts')),
    e2eFiles: listFilesRec('src/client/__tests__/e2e', (f) => f.endsWith('.spec.ts')),
    mcpFiles: listFilesRec(MCP_DIR, (f) => f.endsWith('_test.go')),
    // src/tools/ のリリースゲート・attestation ランナーのテスト（vitest.config.tools.ts）
    toolsFiles: listFilesRec('src/tools/__tests__', (f) => /\.test\.(mjs|js|ts)$/.test(f)),
    androidKtFiles: ktTestFiles('src/android'),
    wearKtFiles: [...ktTestFiles('src/wear_os/phone_companion'), ...ktTestFiles('src/wear_os/watch_app')],
  }
}

function computeTestMetrics() {
  const { goTestFiles, unitFiles, e2eFiles, mcpFiles, toolsFiles, androidKtFiles, wearKtFiles } = listTestFiles()
  const goPkgs = new Set(goTestFiles.map((f) => path.dirname(f)))
  const kt = (dir) => countMatches(listFilesRec(dir, (f) => f.endsWith('.kt')), /@Test/g)

  // ABOUT_TEST.md 群がディレクトリ単位で「（Nファイル）」と書いている数の実測。
  const unitDirFiles = (sub) =>
    listFiles(`src/client/__tests__/unit/${sub}`, (f) => f.endsWith('.test.ts')).length

  const m = {
    goTests: countMatches(goTestFiles, GO_TEST_RE),
    goTestFiles: goTestFiles.length,
    goTestPkgs: goPkgs.size,
    unitTests: countMatches(unitFiles, VITEST_RE),
    unitTestFiles: unitFiles.length,
    e2eTests: countMatches(e2eFiles, PW_TEST_RE),
    e2eTestFiles: e2eFiles.length,
    mcpTests: countMatches(mcpFiles, MCP_TEST_RE),
    mcpTestFiles: mcpFiles.length,
    toolsTests: countMatches(toolsFiles, VITEST_RE),
    toolsTestFiles: toolsFiles.length,
    pluginGoTests: countMatches(
      listFilesRec('src/plugins', (f) => f.endsWith('_test.go')), GO_TEST_RE),
    sdkTests: countMatches(
      listFilesRec('src/server/gkill/plugin/sdk', (f) => f.endsWith('_test.go')), GO_TEST_RE),
    sdkTestFiles: listFilesRec(
      'src/server/gkill/plugin/sdk', (f) => f.endsWith('_test.go')).length,
    wearCompanionTests: kt('src/wear_os/phone_companion'),
    wearWatchTests: kt('src/wear_os/watch_app'),
    androidTests: kt('src/android'),
    androidTestFiles: androidKtFiles.length,
    wearTestFiles: wearKtFiles.length,
    unitClassesFiles: unitDirFiles('classes'),
    unitComposablesFiles: unitDirFiles('composables'),
    unitApiFiles: unitDirFiles('api'),
    unitDatasFiles: unitDirFiles('datas'),
    unitDnoteFiles: unitDirFiles('dnote'),
    unitKftlFiles: unitDirFiles('kftl'),
    serverApiTestFiles: listFiles('src/server/gkill/api/gkill_server_api',
      (f) => f.endsWith('_test.go')).length,
    serverMainTestFiles: listFilesRec('src/server/gkill/main', (f) => f.endsWith('_test.go')).length,
    // 旧 Node 実装から採ったゴールデンの要求の一覧の件数（golden_test.go が再生する）
    mcpGoldenCases: exists(`${MCP_DIR}/testdata/golden/requests.json`)
      ? JSON.parse(readText(`${MCP_DIR}/testdata/golden/requests.json`)).length
      : 0,
  }

  // ABOUT_TEST.md の「合計」行。手計算で合わないまま放置されやすいので実測から出す。
  // Wear OS は phone_companion + watch_app の2モジュール分。
  m.totalTests = m.goTests + m.unitTests + m.e2eTests + m.mcpTests + m.toolsTests +
    m.androidTests + m.wearCompanionTests + m.wearWatchTests
  m.totalTestFiles = m.goTestFiles + m.unitTestFiles + m.e2eTestFiles + m.mcpTestFiles + m.toolsTestFiles +
    m.androidTestFiles + m.wearTestFiles
  return m
}

// ─────────────────────────────────────────────────────────────
// 1-d. その他（MCPツール数 / KFTLステートメント型数 / 用語集件数）
// ─────────────────────────────────────────────────────────────
function computeMiscMetrics() {
  // MCP サーバのツール一覧は Go の read_tools.go / write_tools.go / plugin_tools.go の
  // `tool("gkill_…"` 定義を、server_*.go の composeTools(...) が連結して組み立てる。
  // 書き込みサーバは読み取りツールの一部だけを載せる（newNameSet(...) の名前集合で絞る）ので、
  // 連結の並びと絞り込みの集合を辿って数える。
  const toolNames = (rel) => mcpServerToolNames(rel).size
  // ステートメント型 = 名前が StatementLine で終わる型のうち、基底の KFTLStatementLine を除いたもの。
  const BASE = 'KFTLStatementLine'
  const kftlTs = new Set(listFilesRec('src/client/classes/kftl', (f) => f.endsWith('.ts'))
    .flatMap((f) => [...fs.readFileSync(f, 'utf8')
      .matchAll(/export (?:abstract )?class (\w*StatementLine)\b/g)].map((m) => m[1])))
  const kftlGo = new Set(listFilesRec('src/server/gkill/api/kftl', (f) => f.endsWith('.go'))
    .flatMap((f) => [...fs.readFileSync(f, 'utf8')
      .matchAll(/^type (\w*StatementLine) (?:struct|interface)\b/gm)].map((m) => m[1])))
  kftlTs.delete(BASE)
  kftlGo.delete(BASE)

  // glossary の用語数 = §1-9 の表で先頭セルが太字の行（§10 は相互参照表なので除外）
  let glossaryTerms = 0
  if (exists('documents/reverse/glossary.md')) {
    const body = readText('documents/reverse/glossary.md').split('## 10.')[0]
    glossaryTerms = (body.match(/^\| \*\*[^*|]+\*\*/gm) || []).length
  }

  // usecase.md のユースケース数 = ユニークな UC-ID 数（延べ出現数ではない）
  const ucIds = exists('documents/reverse/usecase.md')
    ? new Set(readText('documents/reverse/usecase.md').match(/UC-\d{4}/g) || []).size
    : 0

  // sequence-diagrams.md のシーケンス図数 = mermaid ブロック数
  const seqDiagrams = exists('documents/reverse/sequence-diagrams.md')
    ? (readText('documents/reverse/sequence-diagrams.md').match(/```mermaid/g) || []).length
    : 0

  // エラー/メッセージコードのユニーク定数数
  const codeCount = (rel, re) => (exists(rel) ? new Set(readText(rel).match(re) || []).size : 0)
  const errCodes = codeCount('src/server/gkill/api/message/error_codes.go', /ERR000\d+/g)
  const msgCodes = codeCount('src/server/gkill/api/message/message_codes.go', /MSG000\d+/g)

  // 割り当て済みの番号の上限。件数だけ検査していると「406定数、ERR000001〜ERR000401」のように
  // 件数は合っているのに範囲が古い、という書き方が検査を通ってしまうので別途検査する。
  const codeMax = (rel, re) => {
    if (!exists(rel)) return ''
    const all = [...new Set(readText(rel).match(re) || [])].sort()
    return all.length ? all[all.length - 1] : ''
  }
  const errCodeMax = codeMax('src/server/gkill/api/message/error_codes.go', /ERR000\d+/g)
  const msgCodeMax = codeMax('src/server/gkill/api/message/message_codes.go', /MSG000\d+/g)

  // クライアント専用のエラーコード（ERR9xxxxx）。Go 側の error_codes.go には存在しない番号の範囲。
  // error_kind / reason の種類の数（Go の定数が定義元。Web の error-hints.ts は error-hints.test.ts が一致を確かめる）
  const errorKinds = codeCount('src/server/gkill/api/message/error_kind.go', /ErrorKind\w+\s*=\s*"[a-z_]+"/g)
  const reasonTokens = codeCount('src/server/gkill/api/message/error_reason.go', /^\s*Reason\w+\s*=\s*"[a-z_]+"/gm)
  const clientErrCodes = codeCount('src/client/classes/api/message/gkill_error.ts', /ERR9\d{5}/g)
  const clientErrCodeMax = codeMax('src/client/classes/api/message/gkill_error.ts', /ERR9\d{5}/g)

  // FindQuery のフィールド数（json タグ付き。json:"-" の ExcludeURLogThumbnailImage も含む）
  let findQueryFields = 0
  if (exists('src/server/gkill/api/find/find_query.go')) {
    const structBody = readText('src/server/gkill/api/find/find_query.go')
      .match(/type FindQuery struct \{[\s\S]*?\n\}/)
    findQueryFields = structBody ? (structBody[0].match(/json:"/g) || []).length : 0
  }

  // go.mod の Go バージョン
  const goVersion = exists('src/server/go.mod')
    ? (readText('src/server/go.mod').match(/^go (\d+\.\d+(?:\.\d+)?)/m) || [])[1] || ''
    : ''

  // docコメント網羅率。
  //   reps: *_repository.go のインターフェースメソッド宣言（タブ + 大文字始まり + 「(」）
  //   handlers: func (g *GkillServerAPI) HandleXxx
  // どちらも「直前行が // で始まるか」で判定する。
  const docCoverage = (files, declRe) => {
    let total = 0
    let documented = 0
    for (const file of files) {
      const lines = readText(file).split(/\r?\n/)
      for (let i = 0; i < lines.length; i++) {
        if (!declRe.test(lines[i])) continue
        total++
        if (i > 0 && /^\s*\/\//.test(lines[i - 1])) documented++
      }
    }
    return { total, documented }
  }
  const repsIfaceFiles = listFiles('src/server/gkill/dao/reps', (f) => f.endsWith('_repository.go'))
    .map((f) => path.join('src/server/gkill/dao/reps', f))
  const repsIfaceDocs = docCoverage(repsIfaceFiles, /^\t[A-Z]\w*\(/)
  const handlerFiles = listFiles('src/server/gkill/api/gkill_server_api', (f) => f.endsWith('.go'))
    .map((f) => path.join('src/server/gkill/api/gkill_server_api', f))
  const handlerDocs = docCoverage(handlerFiles, /^func \(g \*GkillServerAPI\) Handle/)

  // 書き込み後のキャッシュ反映（WriteThroughXxxCache）の呼び出し件数。
  //   CLAUDE.md が「N箇所」と書いているのはこの数。定義側（GkillRepositories のメソッド）と
  //   テストは除く。反映を飛ばすと次のキャッシュ更新まで古い応答が見え、PWA がその応答を保存したままになることがあるので、
  //   件数が動いたら CLAUDE.md も見直す、を自動チェックで促す。
  const writeThroughCalls = listFilesRec('src/server/gkill', (f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .reduce((sum, f) => {
      // 定義側（`func (r *GkillRepositories) WriteThroughXxxCache(`）とインターフェース宣言には
      // 先行する `.` が無いので、この正規表現には最初から一致しない。
      const src = fs.readFileSync(f, 'utf8')
      return sum + (src.match(/\.WriteThrough\w*Cache\(/g) || []).length
    }, 0)

  // dao/reps 直下のテストファイル数 / クライアント datas テストファイル数 / Wear OS Kotlin ファイル数
  const repsTestFiles = listFiles('src/server/gkill/dao/reps', (f) => f.endsWith('_test.go')).length
  // サブパッケージ（reps/cache, reps/rep_cache_updater）を含めた本数。
  // ABOUT_TEST.md の「リポジトリ」行はこちらの数を書いている
  const repsAllTestFiles = listFilesRec('src/server/gkill/dao/reps', (f) => f.endsWith('_test.go')).length
  const datasTestFiles = listFiles('src/client/__tests__/unit/datas', (f) => f.endsWith('.test.ts')).length
  const wearCompanionKt = listFilesRec('src/wear_os/phone_companion/src/main', (f) => f.endsWith('.kt')).length
  const wearWatchKt = listFilesRec('src/wear_os/watch_app/src/main', (f) => f.endsWith('.kt')).length

  // マニュアルのページ数（1言語あたり）。ja を代表値にする。
  // 言語間の集合一致は checkManuals() が別に見ているので、ここは枚数だけ。
  const manualPages = exists('resources/manual_src/ja')
    ? listFiles('resources/manual_src/ja', (f) => f.endsWith('.html')).length
    : 0

  // ルータのルート数。
  //   コンポーネントを持つルートと、旧パス吸収の redirect 専用ルートは別物。
  //   `/shared_mi` がコンポーネントから redirect に変わったとき、
  //   「13ルート」「14ルート」「表14行」が資料の中で3通りに食い違った。
  const routerSource = exists('src/client/router/index.ts') ? readText('src/client/router/index.ts') : ''
  const routeEntries = routerSource.split(/\n\s*\{\s*\n/).slice(1)
  const routeComponents = routeEntries.filter((e) => /^\s*component:/m.test(e)).length
  const routeRedirects = routeEntries.filter((e) =>
    /^\s*redirect:/m.test(e) && !/^\s*component:/m.test(e)).length

  // go.mod を持つモジュール数（src/server + src/plugins の各プラグイン）。
  // 依存を上げるときは全モジュールで tidy が要るので、資料の数が古いと取りこぼす。
  const goModModules = listFilesRec('src', (f) => f === 'go.mod').length

  // Web クライアント（GkillAPI）が持つ /api アドレス数と、それを gkill_fetch で呼び出すメソッド数。
  // 差はアドレスだけ持ってメソッドの無いもの（ブックマークレットの2本）。境界対応表と同じ読み方。
  const gkillApi = exists(GKILL_API_TS) ? parseGkillApi(readText(GKILL_API_TS)) : null

  // gkill_get_mcp_help の topic 名（help_topics.go の `var HelpTopics = []HelpTopic{ ... }` の並び）。
  // folder-structure.md が名前の列挙と件数を書いている（topic を足したのに資料が古いままになりやすい）
  const helpTopicsBlock = exists(`${MCP_DIR}/help_topics.go`)
    ? readText(`${MCP_DIR}/help_topics.go`).match(/^var HelpTopics = \[\]HelpTopic\{([\s\S]*?)^\}/m)
    : null
  const mcpHelpTopics = helpTopicsBlock
    ? [...helpTopicsBlock[1].matchAll(/\{Name: "([a-z_]+)"/g)].map((x) => x[1])
    : []

  return {
    mcpHelpTopics,
    reverseDocs: listFiles('documents/reverse', (f) => f.endsWith('.md')).length,
    tsApiAddresses: gkillApi ? gkillApi.addressByPath.size : 0,
    tsApiMethods: gkillApi ? gkillApi.methodByField.size : 0,
    writeThroughCalls,
    manualPages,
    routeComponents,
    routeRedirects,
    goModModules,
    mcpReadTools: toolNames(`${MCP_DIR}/server_read.go`),
    mcpWriteTools: toolNames(`${MCP_DIR}/server_write.go`),
    mcpReadWriteTools: toolNames(`${MCP_DIR}/server_readwrite.go`),
    mcpPluginTools: mcpToolNamesIn(`${MCP_DIR}/plugin_tools.go`).length,
    kftlStatementTs: kftlTs.size,
    kftlStatementGo: kftlGo.size,
    glossaryTerms,
    ucIds,
    seqDiagrams,
    errCodes,
    msgCodes,
    errCodeMax,
    msgCodeMax,
    clientErrCodes,
    clientErrCodeMax,
    errorKinds,
    reasonTokens,
    findQueryFields,
    goVersion,
    repsIfaceMethods: repsIfaceDocs.total,
    repsIfaceDocumented: repsIfaceDocs.documented,
    handlerMethods: handlerDocs.total,
    handlerDocumented: handlerDocs.documented,
    repsTestFiles,
    repsAllTestFiles,
    datasTestFiles,
    wearCompanionKt,
    wearWatchKt,
    adrCount: listFiles('documents/adr',
      (f) => /^\d{4}-.+\.md$/.test(f) && f !== '0000-template.md').length,
    skillCount: listFiles('.claude/skills',
      (d) => exists('.claude/skills/' + d + '/SKILL.md')).length,
    agentsMdBytes: exists('AGENTS.md')
      ? Buffer.byteLength(readText('AGENTS.md').replace(/\r\n/g, '\n'), 'utf8') : 0,
  }
}

// ─────────────────────────────────────────────────────────────
// 2. 件数の一致確認（各 doc に「正しい件数を含む語句」が存在するか）
//    ドリフト時: コードが変わると期待語句が変化し、doc に無いので FAIL。
// ─────────────────────────────────────────────────────────────
function buildCountAssertions(m) {
  const A = []
  const add = (file, phrase) => A.push({ file, phrase })

  // handlers
  add('documents/reverse/api-endpoints.md', `1ハンドラ1ファイル、${m.handlers}ファイル`)
  add('documents/reverse/folder-structure.md', `1ファイル1ハンドラ、${m.handlers}ファイル`)
  add('documents/reverse/glossary.md', `handle_*.go ${m.handlers}ファイル`)
  add('documents/reverse/program-spec.md', `handle_*.go ${m.handlers}ファイル`)

  // req_res
  add('documents/reverse/folder-structure.md', `構造体（${m.reqRes}ファイル）`)
  add('documents/reverse/glossary.md', `入出力構造体（${m.reqRes}ファイル）`)
  add('documents/reverse/frontend-architecture.md', `サーバー側は${m.reqRes}ファイル`)

  // views
  add('documents/reverse/folder-structure.md', `ビューコンポーネント（${m.views}ファイル）`)
  add('documents/reverse/screen-specs.md', `| ビューコンポーネント | ${m.views} |`)
  add('documents/reverse/program-spec.md', `| ビュー | ${m.views} |`)

  // dialogs
  add('documents/reverse/screen-specs.md', `| ダイアログコンポーネント | ${m.dialogs} |`)
  add('documents/reverse/program-spec.md', `| ダイアログ | ${m.dialogs} |`)
  add('documents/reverse/frontend-architecture.md', `${m.dialogs}ダイアログ中`)
  add('.claude/skills/gkill-client-foundation/SKILL.md', `${m.dialogs} dialog components`)

  // i18n keys
  add('documents/reverse/folder-structure.md', `${m.i18nKeys}キー/言語`)
  add('AGENTS.md', `${m.i18nKeys} keys per locale`)

  // endpoints（ルート表の行数）
  add('documents/reverse/glossary.md', `全エンドポイント（${m.endpoints}件）`)
  add('documents/reverse/program-spec.md', `全${m.endpoints}エンドポイント`)

  // コンポーネント合計
  add('documents/reverse/screen-specs.md', `**${m.componentTotal}**（ルートを除く`)

  // ── src/**/README.md（ディレクトリ別ファイル数）
  add('src/README.md', `${m.endpointsPost} POST + ${m.endpointsGet} GET API エンドポイント`)
  add('src/README.md', `HTTP API (${m.endpoints}エンドポイント)`)
  add('src/README.md', `View コンポーネント (${m.views}個)`)
  add('src/README.md', `Dialog コンポーネント (${m.dialogs}個)`)
  add('src/README.md', `Request/Response 構造体 (${m.reqRes}ファイル)`)
  add('src/server/README.md', `全${m.endpoints}エンドポイント一覧`)
  add('src/server/README.md', `HTTP ハンドラ（${m.serverApiGo}ファイル）`)
  add('src/server/gkill/api/README.md', `HTTP ハンドラ（${m.serverApiGo}ファイル）`)
  add('src/server/gkill/api/README.md', `全${m.endpoints}エンドポイントを登録`)
  add('src/server/gkill/api/README.md', `### \`kftl/\`（${m.kftlGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`req_res/\`（${m.reqRes}ファイル）`)
  add('src/server/gkill/api/message/README.md', `## ファイル一覧（${m.messageGo}ファイル）`)
  add('src/server/gkill/api/gkill_server_api/README.md', `ハンドラ実装${m.handlersImpl}`)
  add('src/server/gkill/api/req_res/README.md', `（${m.reqRes}ファイル: 型定義${m.reqResType} +`)
  add('src/server/gkill/dao/README.md', `### \`reps/\`（${m.repsImpl}ファイル。テストを含めると${m.repsGo}）`)
  add('src/server/gkill/usecase/README.md', `## ファイル一覧（${m.usecaseGo}ファイル）`)
  add('src/server/gkill/usecase/README.md', `**合計: ${m.usecaseFuncs} 関数**`)
  add('src/server/gkill/plugin/README.md', `Go SDK（${m.sdkGo}ファイル`)
  add('src/client/classes/README.md', `(ルートファイル ${m.classesRoot}個)`)
  add('src/client/classes/api/README.md', `### \`req_res/\`（${m.classesApiReqRes}ファイル）`)
  add('src/client/classes/datas/README.md', `## ルートファイル（${m.classesDatasRoot}ファイル）`)
  add('src/client/classes/kftl/README.md', `## ルートファイル（${m.kftlTsRoot}ファイル）`)
  add('src/client/classes/dnote/README.md', `\`dnote-aggregate-target/\`（${m.dnoteAggregateTarget}ファイル）`)
  add('src/client/classes/dnote/README.md', `\`dnote-predicate/\`（${m.dnotePredicate}ファイル）`)
  add('src/client/pages/README.md', `View コンポーネント一覧（${m.views} .vue）`)
  add('src/client/pages/README.md', `Dialog コンポーネント一覧（${m.dialogs} .vue）`)
  add('src/client/pages/README.md', `### データ追加系（${m.viewsAdd}コンポーネント）`)
  add('src/client/pages/README.md', `### データ編集系（${m.viewsEdit}コンポーネント）`)
  add('src/client/pages/README.md', `### 削除確認系（${m.viewsConfirm}コンポーネント）`)
  add('src/client/pages/README.md', `### データ追加ダイアログ（${m.dialogsAdd}コンポーネント）`)
  add('src/client/pages/README.md', `### データ編集ダイアログ（${m.dialogsEdit}コンポーネント）`)
  add('src/client/pages/README.md', `### 削除確認ダイアログ（${m.dialogsConfirm}コンポーネント）`)

  // ── テスト件数（静的計数）。実行件数ではないので doc 側にもその旨を書くこと。
  const testRows = [
    `| Go バックエンド (\`server/\`) | ${m.goTests} | ${m.goTestFiles} |`,
    `| フロントエンド ユニット (\`client/\`) | ${m.unitTests} | ${m.unitTestFiles} |`,
    `| フロントエンド E2E (\`client/\`) | ${m.e2eTests} | ${m.e2eTestFiles} |`,
    `| MCP サーバ (\`server/gkill/mcp/\`) | ${m.mcpTests} | ${m.mcpTestFiles} |`,
    `| ツール (\`tools/\`) | ${m.toolsTests} | ${m.toolsTestFiles} |`,
    `| Android (\`android/\`) | ${m.androidTests} | ${m.androidTestFiles} |`,
    `| Wear OS (\`wear_os/\`) | ${m.wearCompanionTests + m.wearWatchTests} | ${m.wearTestFiles} |`,
  ]
  for (const row of testRows) add('src/ABOUT_TEST.md', row)
  add('src/ABOUT_TEST.md', `Go テスト ${m.pluginGoTests}件`)
  add('documents/reverse/testing-guide.md', `| Go バックエンド | ${m.goTests} | ${m.goTestFiles} |`)
  add('documents/reverse/testing-guide.md', `| フロントエンド ユニット | ${m.unitTests} | ${m.unitTestFiles} |`)
  add('documents/reverse/testing-guide.md', `| フロントエンド E2E | ${m.e2eTests} |`)
  add('documents/reverse/testing-guide.md', `| MCP サーバ | ${m.mcpTests} | ${m.mcpTestFiles} |`)
  add('documents/reverse/testing-guide.md', `| ツール | ${m.toolsTests} | ${m.toolsTestFiles} |`)
  add('src/tools/ABOUT_TEST.md', `${m.toolsTests}テスト（${m.toolsTestFiles}ファイル）`)
  add('documents/reverse/testing-guide.md', `| Android | ${m.androidTests} | ${m.androidTestFiles} |`)
  add('documents/reverse/testing-guide.md', `| Wear OS | ${m.wearCompanionTests + m.wearWatchTests} | ${m.wearTestFiles} |`)
  add('src/server/ABOUT_TEST.md', `${m.goTests}テスト関数、${m.goTestFiles}テストファイル、${m.goTestPkgs}パッケージ`)
  add('src/server/gkill/plugin/sdk/ABOUT_TEST.md', `**${m.sdkTests}テスト（${m.sdkTestFiles}ファイル）**`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `${m.mcpTests}テスト（${m.mcpTestFiles}ファイル）`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `要求の一覧 ${m.mcpGoldenCases} 件`)
  add('documents/adr/0631-mcp-lives-in-gkill-server.md', `${m.mcpGoldenCases} 件`)
  add('src/wear_os/ABOUT_TEST.md', `合計${m.wearCompanionTests + m.wearWatchTests}テスト`)

  // ── MCP ツール数。toolNames が composeTools の連結（*_tools.go）を辿るので、
  //    プラグインツールもそこに含まれる（別途足さない）
  const mcpRead = m.mcpReadTools
  const mcpWrite = m.mcpWriteTools
  const mcpRW = m.mcpReadWriteTools
  add('.claude/skills/gkill-mcp/SKILL.md', `| Read | ${mcpRead} (`)
  add('.claude/skills/gkill-mcp/SKILL.md', `| Write | ${mcpWrite} (`)
  add('.claude/skills/gkill-mcp/SKILL.md', `| ReadWrite | ${mcpRW} (`)
  // 利用者向けのマニュアル（mcp.html）には本数を書かない（使い方に要らないので、書き直しで外した）

  // README / ABOUT_TEST は本数を「プラグイン1本を除いた内訳」でも書いている。
  // そこが検査から漏れていたため 11/26/32・10/24/30・Read 9/Write 24/ReadWrite 29 と
  // 3世代ぶんのドリフトが同時に残っていた（2巡目の指摘で発見）。内訳まで検査する。
  const mcpReadOnly = mcpRead - 1
  const mcpWriteOnly = mcpRW - mcpRead
  const mcpWriteConvenience = mcpWrite - mcpWriteOnly - 1
  add('src/server/gkill/mcp/README.md', `\`gkill_server mcp --kind read\` | ${mcpRead} (${mcpReadOnly} read + 1 plugin)`)
  add('src/server/gkill/mcp/README.md', `\`gkill_server mcp --kind write\` | ${mcpWrite} (${mcpWriteOnly} write + ${mcpWriteConvenience} read convenience + 1 plugin)`)
  add('src/server/gkill/mcp/README.md', `\`gkill_server mcp --kind readwrite\` | ${mcpRW} (${mcpReadOnly} read + ${mcpWriteOnly} write + 1 plugin)`)
  add('src/server/gkill/mcp/README.md', `ツール数（上の表の ${mcpRead} / ${mcpWrite} / ${mcpRW}）`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `ツール数（Read ${mcpRead} / Write ${mcpWrite} / ReadWrite ${mcpRW}）`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Read サーバ ${mcpReadOnly} + プラグイン1 = ${mcpRead}ツール`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Write サーバ ${mcpWrite - 1}（書き込み${mcpWriteOnly} + Read便利${mcpWriteConvenience}）+ プラグイン1 = ${mcpWrite}ツール`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `統合サーバ ${mcpRW - 1} + プラグイン1 = ${mcpRW}ツール`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Read ${mcpReadOnly}ツール分のハンドラ実行ロジック`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `${mcpWrite}ツールディスパッチ`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Write ${mcpWriteOnly}ツール定義（実物 import）`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `${mcpRW}ツール全ディスパッチ`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Read ${mcpReadOnly}ツール + Write ${mcpWriteOnly}ツール`)

  // documents/reverse 側の MCP ツール数。点検で、検査対象が src/mcp と
  // スキル・マニュアルの4ファイルに限られていたため reverse 資料に3〜4世代前の数が
  // 14箇所残っていた（同一ファイル内で新旧が同居する自己矛盾も2件）。言及箇所を全て検査に載せる。
  add('documents/reverse/folder-structure.md', `${mcpRead}ツール = 固有${mcpReadOnly} + プラグイン1、port 8808`)
  add('documents/reverse/folder-structure.md', `${mcpWrite}ツール = 固有${mcpWrite - 1} + プラグイン1、port 8809`)
  add('documents/reverse/folder-structure.md', `${mcpRW}ツール = 固有${mcpRW - 1} + プラグイン1、port 8810`)
  add('documents/reverse/glossary.md', `${mcpRead}ツール = 固有${mcpReadOnly} + プラグイン1、stdio/HTTP`)
  add('documents/reverse/glossary.md', `${mcpWrite}ツール = 書き込み${mcpWriteOnly} + Read便利${mcpWriteConvenience} + プラグイン1、stdio/HTTP`)
  add('documents/reverse/glossary.md', `${mcpRW}ツール = 固有${mcpRW - 1} + プラグイン1、stdio/HTTP`)
  add('documents/reverse/mcp-setup-guide.md', `\`gkill_server mcp --kind read\` | ${mcpRead} |`)
  add('documents/reverse/mcp-setup-guide.md', `\`gkill_server mcp --kind write\` | ${mcpWrite} |`)
  add('documents/reverse/mcp-setup-guide.md', `\`gkill_server mcp --kind readwrite\` | ${mcpRW} |`)
  add('documents/reverse/design-philosophy.md', `Read（${mcpRead}ツール、読み取りのみ）`)
  add('documents/reverse/design-philosophy.md', `Write（${mcpWrite}ツール）と ReadWrite（${mcpRW}ツール）`)
  add('documents/reverse/usecase.md', `Read サーバー（${mcpRead}ツール）は読み取りのみ、Write（${mcpWrite}ツール）/ ReadWrite（${mcpRW}ツール）`)
  add('documents/reverse/testing-guide.md', `Read ${mcpReadOnly}ツール分のハンドラ実行ロジック`)
  add('documents/reverse/testing-guide.md', `${mcpWrite}ツールディスパッチ`)
  add('documents/reverse/testing-guide.md', `Write ${mcpWriteOnly}ツール定義（実物 import）`)
  add('documents/reverse/testing-guide.md', `全${mcpRW}ツールディスパッチ`)
  add('documents/reverse/api-endpoints.md', `MCPツール${mcpRead}個`)
  // 点検で検査から漏れていた言及（operations-guide の表は2世代前の 24/30、
  // glossary の用語行は 26、「Read便利ツール4つ」は3ファイルで実体5より1少なかった）。
  add('documents/reverse/api-endpoints.md', `MCPサーバは${mcpRead}個のReadツールを提供する。内訳は固有の${mcpReadOnly}`)
  add('documents/reverse/operations-guide.md', `\`gkill_server mcp --kind read\` | ${mcpRead} (${mcpReadOnly} read + 1 plugin)`)
  add('documents/reverse/operations-guide.md', `\`gkill_server mcp --kind write\` | ${mcpWrite} (${mcpWriteOnly} write + ${mcpWriteConvenience} read convenience + 1 plugin)`)
  add('documents/reverse/operations-guide.md', `\`gkill_server mcp --kind readwrite\` | ${mcpRW} (${mcpReadOnly} read + ${mcpWriteOnly} write + 1 plugin)`)
  add('documents/reverse/glossary.md', `**Read専用**（\`gkill_server mcp --kind read\`、${mcpRead}ツール）・**Write専用**（\`gkill_server mcp --kind write\`、${mcpWrite}ツール）・**ReadWrite統合**（\`gkill_server mcp --kind readwrite\`、${mcpRW}ツール）`)
  add('documents/reverse/mcp-setup-guide.md', `Read便利ツール${mcpWriteConvenience}つ付属`)
  add('src/server/gkill/mcp/README.md', `Read便利ツール${mcpWriteConvenience}つ（`)
  add('src/server/gkill/mcp/ABOUT_TEST.md', `Read便利${mcpWriteConvenience}ツール`)

  // ── KFTL ステートメント型数 / glossary 用語数
  add('.claude/skills/gkill-client-kftl/SKILL.md', `行ラベルのための行分類器 (${m.kftlStatementTs} statement types; the Go side has ${m.kftlStatementGo})`)
  add('documents/reverse/folder-structure.md', `KFTLパーサー（${m.kftlStatementTs}ステートメント型）`)
  // frontend-architecture / glossary にも同じ数がある。folder-structure だけ検査していたため
  // 48/50 の食い違いが残っていた（点検）。
  add('documents/reverse/frontend-architecture.md', `KFTLパーサー (${m.kftlStatementTs} ステートメント型`)
  add('documents/reverse/glossary.md', `（${m.kftlStatementTs}ステートメント型。\`kftl_*/\` 配下の具象クラス数）`)
  add('documents/reverse/folder-structure.md', `バックエンド側、${m.kftlStatementGo}ステートメント型`)
  add('.claude/skills/gkill-docs/SKILL.md', `glossary.md (${m.glossaryTerms} terms)`)
  add('documents/reverse/README.md', `ドメイン用語の定義（${m.glossaryTerms}項目）`)
  add('documents/reverse/folder-structure.md', `用語集（${m.glossaryTerms}項目）`)

  // ── docコメント網羅率。
  //    reps のインターフェースと HandleXxx は 100% 維持する方針なので、
  //    ここが失敗したら「docを書かずにメソッド/ハンドラを足した」ことを意味する。
  add('.claude/skills/gkill-go-backend/SKILL.md', `${m.repsIfaceDocumented}/${m.repsIfaceMethods} documented`)
  add('.claude/skills/gkill-go-backend/SKILL.md', `${m.handlerDocumented}/${m.handlerMethods} handlers documented`)

  // ── ユースケース数（ユニークUC-ID） / シーケンス図数（mermaidブロック）
  add('documents/reverse/usecase.md', `**${m.ucIds}件（ユニークな UC-ID 数）**`)
  add('documents/reverse/README.md', `ユースケース一覧（${m.ucIds}件）`)
  add('documents/reverse/scenario.md', `（${m.ucIds}件、1操作ずつ静的に列挙）`)
  add('documents/reverse/folder-structure.md', `ユースケース一覧（${m.ucIds}件）`)
  add('.claude/skills/gkill-docs/SKILL.md', `usecase.md (${m.ucIds} use cases)`)
  add('documents/reverse/README.md', `シーケンス図（${m.seqDiagrams}本:`)
  add('documents/reverse/folder-structure.md', `シーケンス図（${m.seqDiagrams}本:`)
  add('.claude/skills/gkill-docs/SKILL.md', `sequence-diagrams.md (${m.seqDiagrams} diagrams)`)

  // ── handle_*.go ファイル数（CLAUDE.md / サーバ系README）
  const handlerTests = m.handlers - m.handlersImpl
  add('.claude/skills/gkill-go-backend/SKILL.md', `HTTP API handlers (${m.handlers} files incl. tests, 1 handler per file)`)
  add('.claude/skills/gkill-go-backend/SKILL.md', `repositories.WriteThroughXxxCache(ctx, ...)\` を使うこと（${m.writeThroughCalls}箇所）`)
  add('src/server/README.md', `（${m.handlers} handle_*.go`)
  add('src/server/gkill/api/README.md', `handle_*.go は${m.handlers}ファイル（実装${m.handlersImpl} + テスト${handlerTests}）`)
  add('src/server/gkill/api/gkill_server_api/README.md', `実装${m.handlersImpl}ファイル + テスト${handlerTests}ファイル`)

  // ── エラー/メッセージコード数 / FindQueryフィールド数 / Goバージョン
  add('src/server/gkill/api/README.md', `エラーコード定数（${m.errCodes}定数`)
  add('src/server/gkill/api/README.md', `メッセージコード定数（${m.msgCodes}定数`)
  add('src/server/gkill/api/message/README.md', `（${m.errCodes} 定数:`)
  add('src/server/gkill/api/message/README.md', `（${m.msgCodes} 定数:`)
  add('src/server/gkill/api/message/README.md', `## エラーコード体系（${m.errCodes} コード）`)
  // error_kind / reason の種類の数。Go の定数を足したら資料の表と Web の error-hints.ts も揃える
  add('src/server/gkill/api/message/README.md', `### error_kind（誰の問題か）— ${m.errorKinds} 種`)
  add('src/server/gkill/api/message/README.md', `### reason（何が起きたか）— ${m.reasonTokens} 種`)
  add('documents/reverse/error-handling-and-security.md', `\`error_kind\`（必ず載る。${m.errorKinds}種）`)
  add('documents/reverse/error-handling-and-security.md', `\`reason\`（分類できたときだけ。${m.reasonTokens}種）`)
  add('AGENTS.md', `（誰の問題か。${m.errorKinds}種）`)
  add('AGENTS.md', `（何が起きたか。${m.reasonTokens}種）`)
  add('src/server/gkill/api/find/README.md', `${m.findQueryFields} フィールドの検索条件`)
  add('src/server/gkill/api/README.md', `（${m.findQueryFields}フィールド:`)
  add('src/server/README.md', `**Go バージョン**: ${m.goVersion}`)
  add('AGENTS.md', `declares \`go ${m.goVersion}\``)

  // ── ADR 件数。documents/adr/ 配下の NNNN-*.md（0000-template.md を除く）。
  //   ADR は増える一方なので、CLAUDE.md の件数だけが古びるのを防ぐ。
  add('.claude/skills/gkill-docs/SKILL.md', `Architecture Decision Record（現在 ${m.adrCount} 件）`)

  // ── テストファイル数（ディレクトリ単位） / Wear OS Kotlinファイル数
  add('src/server/ABOUT_TEST.md', `リポジトリ実装 (${m.repsTestFiles}ファイル)`)
  add('src/ABOUT_TEST.md', `${m.datasTestFiles}ファイル（データモデル + 横断検証）`)
  add('src/client/ABOUT_TEST.md', `データモデル (${m.datasTestFiles}ファイル`)
  add('src/client/classes/datas/ABOUT_TEST.md', `テストする（${m.datasTestFiles}ファイル）`)
  add('src/client/ABOUT_TEST.md', `ユニットテスト（${m.unitTests}テスト宣言、${m.unitTestFiles}ファイル）`)
  add('src/client/ABOUT_TEST.md', `合計${m.unitTests + m.e2eTests}テスト宣言`)
  add('src/locales/ABOUT_TEST.md', `一致すること（${m.i18nKeys}キー）`)
  add('src/client/README.md', `View コンポーネント（${m.views} .vue）`)
  add('src/client/README.md', `Dialog コンポーネント（${m.dialogs} .vue）`)
  add('src/client/pages/README.md', `View コンポーネント（${m.views} .vue）`)
  add('src/client/pages/README.md', `Dialog コンポーネント（${m.dialogs} .vue）`)
  add('src/wear_os/README.md', `Kotlin ソース（${m.wearCompanionKt}ファイル）`)
  add('src/wear_os/README.md', `Kotlin ソース（${m.wearWatchKt}ファイル）`)

  // ── 2026-08 追加分。
  //   ここから下は「同じ数字が複数の資料に散っているのに、検査は1〜2ファイルしか
  //   見ていなかった」ために気づかないうちにドリフトしていた箇所。実例:
  //     - req_res が api-endpoints.md だけ 182 のまま（他は186）
  //     - gkill-api.ts の行数が 3,330 と 3,660 の2通りに分かれていた
  //     - エラーコードが「406定数」なのに範囲は「〜ERR000401」のまま
  //   数字を書いた資料は漏れなくここに登録すること。

  // ── 2026-08-10 追加分。
  //   検査から漏れていたために、同じ数字が資料の中で自己矛盾していた箇所。実例:
  //     - folder-structure.md のダイアログ数だけ 103 のまま（他は110）
  //     - pages/ABOUT_TEST.md が冒頭「41 specファイル218テスト宣言」・
  //       見出し「38 specファイル, 212テスト宣言」と同一ファイル内で食い違い
  //     - pages/ABOUT_TEST.md の Composable ファイル数が 18 のまま（実測と違う）
  add('documents/reverse/folder-structure.md', `ダイアログコンポーネント（${m.dialogs}ファイル`)
  add('src/client/pages/ABOUT_TEST.md', `${m.e2eTestFiles} specファイル${m.e2eTests}テスト宣言`)
  add('src/client/pages/ABOUT_TEST.md', `### E2E テスト（${m.e2eTestFiles} specファイル, ${m.e2eTests}テスト宣言）`)
  add('src/client/pages/ABOUT_TEST.md', `### Composable ユニットテスト（${m.unitComposablesFiles}ファイル）`)
  // e2eTestFiles は *.spec.ts の数（auth.setup.ts は含まない）
  add('documents/reverse/testing-guide.md', `| フロントエンド E2E | ${m.e2eTests} | ${m.e2eTestFiles}（+auth.setup.ts） |`)

  // ── 2026-08-20 追加分。
  //   ここから下も「同じ数字が複数の資料に散っているのに、検査は1〜2ファイルしか
  //   見ていなかった」ぶん。今回の点検で実際にずれていたものだけを登録してある。
  //     - CLAUDE.md のビュー数だけ 203 のまま（ダイアログ数は検査済みで正しかった）
  //     - screen-specs.md の合計行の**括弧の中**だけ 203 で、203+116+15=334≠333
  //     - documents/reverse/README.md の画面仕様だけ 307 のまま（実測 333）
  //     - testing-guide.md の本文だけ「40 specファイル・215テスト宣言」のまま
  //     - src/ABOUT_TEST.md の索引表だけ 894 / 719 / 18 / 1342 のまま
  //     - マニュアルのページ数が 21 のまま（ポート画面の追加で 22）
  //     - ルート数が「13」「14」「表14行」で3通りに食い違い

  // ビュー数（ダイアログ数は上で検査済み。CLAUDE.md はビューだけ漏れていた）
  add('.claude/skills/gkill-client-foundation/SKILL.md', `${m.views} view components`)
  // 合計行の内訳。合計だけ検査していると括弧の中が置き去りになる
  add('documents/reverse/screen-specs.md',
    `ビュー${m.views} + ダイアログ${m.dialogs} + ページ${m.pages}`)
  add('documents/reverse/README.md', `画面仕様・項目定義（${m.componentTotal}コンポーネント）`)

  // ルート数（コンポーネントを持つルート / redirect 専用ルート）
  const routeTotal = m.routeComponents + m.routeRedirects
  add('.claude/skills/gkill-client-foundation/SKILL.md',
    `${m.routeComponents} page routes`)
  add('.claude/skills/gkill-client-foundation/SKILL.md', `${m.routeRedirects} redirect-only routes`)
  add('documents/reverse/screen-specs.md', `| ルート | ${m.routeComponents} |`)
  add('documents/reverse/screen-specs.md',
    `で定義される${routeTotal}ルート（コンポーネント${m.routeComponents} + リダイレクト専用${m.routeRedirects}）`)
  add('documents/reverse/screen-transition.md',
    `### ルートページ一覧（${m.routeComponents}ルート）`)
  add('documents/reverse/program-spec.md', `### ルート構成（${m.routeComponents}ルート）`)
  add('documents/reverse/glossary.md', `${m.routeComponents}ルートの定義`)
  add('documents/reverse/folder-structure.md', `ルーター定義（${m.routeComponents}ルート）`)
  add('src/client/README.md', `## ルーティング（${m.routeComponents}ルート）`)
  add('src/client/ABOUT_TEST.md', `ルーター (${m.routeComponents}ルート`)

  // マニュアルのページ数（言語あたり）
  add('.claude/skills/gkill-docs/SKILL.md', `${m.manualPages} pages per language`)
  add('documents/reverse/folder-structure.md', `7言語×${m.manualPages}ページ`)

  // src/ABOUT_TEST.md の索引表（上の統計表とは別に、各行が件数を書いている）
  add('src/ABOUT_TEST.md', `フロントエンド全体（unit ${m.unitTests} + E2E ${m.e2eTests}）`)
  add('src/ABOUT_TEST.md', `Go バックエンド全体（${m.goTests}テスト / ${m.goTestPkgs}パッケージ）`)
  add('src/ABOUT_TEST.md', `MCP サーバ（${m.mcpTests}テスト）`)
  add('src/ABOUT_TEST.md', `${m.sdkTests}テスト）`)

  // src/client/ABOUT_TEST.md のツリー内の件数（冒頭の要約とは別の箇所）
  add('src/client/ABOUT_TEST.md', `# ユニットテスト (${m.unitTests}テスト宣言, ${m.unitTestFiles}ファイル)`)
  add('src/client/ABOUT_TEST.md', `# E2E テスト (${m.e2eTests}テスト宣言, ${m.e2eTestFiles} specファイル`)
  add('src/client/ABOUT_TEST.md', `### E2E テスト (${m.e2eTests}テスト宣言, ${m.e2eTestFiles} specファイル)`)
  add('src/client/ABOUT_TEST.md', `D-note モジュール (${m.unitDnoteFiles}ファイル`)
  add('src/client/ABOUT_TEST.md', `| D-note | ${m.unitDnoteFiles}ファイル |`)

  // testing-guide.md の本文（先頭の表とは別の箇所）
  add('documents/reverse/testing-guide.md',
    `${m.e2eTestFiles} specファイル + auth.setup.ts、${m.e2eTests}テスト宣言`)

  // src/server/ABOUT_TEST.md のカテゴリ表。合計行が「verify_docs と一致する」と
  // 自称していたのに検査されておらず、実測125に対して78のまま放置されていた
  add('src/server/ABOUT_TEST.md', `**合計 ${m.goTestFiles} ファイル**`)
  add('src/server/ABOUT_TEST.md', `| API 統合 | ${m.serverApiTestFiles} |`)
  add('src/server/ABOUT_TEST.md', `| リポジトリ | ${m.repsAllTestFiles} |`)
  add('src/server/ABOUT_TEST.md', `| プラグイン SDK | ${m.sdkTestFiles} |`)

  // go.mod のモジュール数（依存を上げるとき全モジュールで tidy が要る）
  add('src/tools/README.md', `全 go.mod（${m.goModModules}モジュール自動発見）`)

  // gkill-api.ts の行数（100の位で丸め。「3,400」表記）
  const apiLines = m.gkillApiLinesApprox.toLocaleString('en-US')
  add('documents/reverse/frontend-architecture.md', `(~${apiLines}行)`)
  add('documents/reverse/frontend-architecture.md', `約${apiLines}行`)
  add('documents/reverse/folder-structure.md', `~${apiLines}行`)
  add('documents/reverse/glossary.md', `約${apiLines}行`)
  add('documents/reverse/program-spec.md', `約${apiLines}行`)
  add('documents/reverse/class-diagrams.md', `約${apiLines}行`)
  add('.claude/skills/gkill-client-foundation/SKILL.md', `(~${apiLines} lines)`)

  // req_res（Go / TypeScript）
  add('documents/reverse/api-endpoints.md', `req_res/\`（${m.reqRes}ファイル）`)
  add('documents/reverse/api-endpoints.md', `構造体（${m.reqRes}ファイル）`)
  add('.claude/skills/gkill-go-backend/SKILL.md', `Request/response structs for every endpoint (${m.reqRes} files)`)
  add('documents/reverse/folder-structure.md', `リクエスト/レスポンス型（${m.classesApiReqRes}ファイル）`)
  add('documents/reverse/frontend-architecture.md',
    `(${m.classesApiReqRes}ファイル、サーバー側は${m.reqRes}ファイル)`)
  add('documents/reverse/glossary.md', `TypeScript 版入出力型（${m.classesApiReqRes}ファイル）`)

  // エンドポイント: ルート表の行数が唯一の数（定義 = 登録）。内訳（POST/GET・認証区分）も表から数える
  add('documents/reverse/api-endpoints.md',
    `エンドポイント ${m.endpoints}件（${m.endpointsPost} POST + ${m.endpointsGet} GET）`)
  add('documents/reverse/README.md', `全${m.endpoints}エンドポイントのリファレンス`)
  add('documents/reverse/README.md', `全APIエンドポイントのリファレンス（${m.endpoints}件）`)
  add('documents/reverse/folder-structure.md', `APIエンドポイント一覧（${m.endpoints}件）`)
  add('documents/reverse/folder-structure.md',
    `ルート表（${m.endpoints}エンドポイント: ${m.endpointsPost} POST + ${m.endpointsGet} GET`)
  add('documents/reverse/glossary.md', `全${m.endpoints}エンドポイントのパス・メソッド・認証区分・ハンドラ`)
  add('documents/reverse/program-spec.md', `全${m.endpoints}エンドポイント（${m.endpointsPost} POST + ${m.endpointsGet} GET）のハンドリング`)
  add('documents/reverse/program-spec.md',
    `### エンドポイント分類（${m.endpoints}件 = ${m.endpointsPost} POST + ${m.endpointsGet} GET`)
  add('documents/reverse/program-spec.md', `ルート表で定義されます（${m.endpoints}件`)
  add('src/server/gkill/api/README.md', `## 全エンドポイント一覧（${m.endpoints}エンドポイント）`)
  add('documents/reverse/program-spec.md', `| \`wrapNoAuth\` | ${m.wrapNoAuth} |`)
  add('documents/reverse/program-spec.md', `| \`wrapAuth\` | ${m.wrapAuth} |`)
  add('documents/reverse/program-spec.md', `| \`wrapAuthRepos\` | ${m.wrapAuthRepos} |`)

  // エラー/メッセージコードは件数だけでなく割り当て済みの番号の上限も見る。
  // 「406定数、ERR000001〜ERR000401」のように件数だけ直された状態を弾くため。
  add('documents/reverse/error-handling-and-security.md',
    `合計 **${m.errCodes}件** のエラーコードが存在する（ERR000001〜${m.errCodeMax}`)
  add('documents/reverse/glossary.md', `ERR000001〜${m.errCodeMax} の定数定義（計${m.errCodes}件`)
  add('src/server/gkill/api/message/README.md', `\`${m.errCodeMax}\` |`)
  add('src/server/gkill/api/message/README.md', `\`${m.msgCodeMax}\` |`)
  add('src/server/gkill/api/README.md', `ERR000001〜${m.errCodeMax}`)
  add('documents/reverse/error-handling-and-security.md',
    `\`ERR900001\`〜\`${m.clientErrCodeMax}\` の${m.clientErrCodes}件`)

  // i18n / ディレクトリ別ファイル数
  add('documents/reverse/glossary.md', `（${m.i18nKeys}キー/言語）`)
  add('documents/reverse/folder-structure.md', `HTTPハンドラ層（${m.serverApiGo}ファイル）`)
  add('documents/reverse/folder-structure.md', `Composition関数群（${m.classesUse}ファイル）`)
  add('documents/reverse/frontend-architecture.md', `等、${m.classesUse}ファイル）`)
  add('documents/reverse/frontend-architecture.md', `共有ロジック（${m.classesUse}ファイル）`)

  // テスト件数（合計行 / ディレクトリ別）。合計は手計算で放置されやすいので実測から出す。
  const totalRow = `| **合計** | **${m.totalTests.toLocaleString('en-US')}** | **${m.totalTestFiles}** |`
  add('src/ABOUT_TEST.md', totalRow)
  add('documents/reverse/testing-guide.md', totalRow)
  add('documents/reverse/testing-guide.md', `ハンドラ層（${m.serverApiTestFiles}ファイル）`)
  add('documents/reverse/testing-guide.md', `リポジトリ実装（${m.repsTestFiles}ファイル`)
  add('documents/reverse/testing-guide.md', `CLI・エントリポイント（${m.serverMainTestFiles}ファイル）`)
  add('documents/reverse/testing-guide.md', `ユーティリティ（${m.unitClassesFiles}ファイル）`)
  add('documents/reverse/testing-guide.md', `Vue Composable（${m.unitComposablesFiles}ファイル`)
  add('src/client/ABOUT_TEST.md', `ユーティリティクラス (${m.unitClassesFiles}ファイル`)
  add('src/client/ABOUT_TEST.md', `Vue Composable (${m.unitComposablesFiles}ファイル`)
  add('src/client/ABOUT_TEST.md', `| ユーティリティ | ${m.unitClassesFiles}ファイル |`)
  add('src/client/ABOUT_TEST.md', `| Composable | ${m.unitComposablesFiles}ファイル |`)
  add('src/client/pages/ABOUT_TEST.md', `${m.e2eTests}テスト宣言`)

  // reverse 資料の本数（資料を足したら3箇所の数も動く。索引への載せ忘れは checkReverseDocIndex が別に見る）
  add('.claude/skills/gkill-docs/SKILL.md', `Reverse-engineered design documents (${m.reverseDocs} files)`)
  add('.claude/skills/gkill-docs/SKILL.md', `api-endpoints.md (${m.endpoints} endpoints)`)
  add('documents/reverse/folder-structure.md', `\`documents/reverse/\` は全${m.reverseDocs}ファイル（README.md 含む）`)
  add('documents/adr/README.md', `\`documents/reverse/\` に${m.reverseDocs}本ある`)
  // Web クライアントの /api アドレス数とメソッド数（差はブックマークレットの2本、ルート表との差は MCP / CLI 専用）
  add('documents/reverse/frontend-architecture.md',
    `Web クライアントが呼び出す${m.tsApiAddresses}エンドポイントのアドレスを持ち、そのうち${m.tsApiMethods}本にメソッドがある`)
  add('documents/reverse/frontend-architecture.md',
    `\`/api/\` アドレスは${m.tsApiAddresses}件。MCP / CLI 専用の${m.endpoints - m.tsApiAddresses}件`)
  // 境界対応表の見出しの件数（表の行そのものは checkCrossBoundaryDoc が一致を確かめる）
  add(BOUNDARY_DOC, `（HTTP /api、全${m.endpoints}ルート）`)
  add(BOUNDARY_DOC, `公開ツール${m.mcpReadWriteTools}本`)

  // ── 2026-09-27 追加分。
  //   点検で検査から漏れていた数字。実例:
  //     - api-endpoints.md の認証区分の表（program-spec.md の同じ表だけ検査していた）
  //     - screen-specs.md の「ダイアログは全部で N 件」と frontend-architecture.md の
  //       「N ダイアログ中 M 件が useFloatingDialog()」（M は実測が無かった → dialogsFloating）
  //     - 要求の一覧の件数が testing-guide.md（331）と gkill-mcp スキル（345）で食い違っていた
  //     - mcp/README.md の見出し「Readツール（N」「Writeツール（N」（表の行だけ検査していた）
  //     - api/README.md と gkill_server_api/README.md のディレクトリ別ファイル数
  //     - src/ABOUT_TEST.md の索引行（handle_*.go 実装数・Wear OS・tools）
  add('documents/reverse/api-endpoints.md', `| \`wrapNoAuth\` | ${m.wrapNoAuth} |`)
  add('documents/reverse/api-endpoints.md', `| \`wrapAuth\` | ${m.wrapAuth} |`)
  add('documents/reverse/api-endpoints.md', `| \`wrapAuthRepos\` | ${m.wrapAuthRepos} |`)
  add('documents/reverse/screen-specs.md', `ダイアログは全部で${m.dialogs}件ある`)
  add('documents/reverse/frontend-architecture.md',
    `${m.dialogs}ダイアログ中${m.dialogsFloating}件が \`useFloatingDialog()\``)
  add('documents/reverse/testing-guide.md', `要求の一覧 ${m.mcpGoldenCases} 件`)
  add('.claude/skills/gkill-mcp/SKILL.md', `要求の一覧（\`requests.json\`、${m.mcpGoldenCases} 件）`)
  add('src/server/gkill/mcp/README.md', `#### Readツール（${mcpReadOnly} — `)
  add('src/server/gkill/mcp/README.md', `#### Writeツール（${mcpWriteOnly} — `)
  add('src/server/gkill/api/README.md', `などのテスト（${m.apiRootTestGo}ファイル）`)
  add('src/server/gkill/api/README.md', `各エンドポイントのハンドラ（${m.handlers}ファイル。うちテスト${handlerTests}）`)
  add('src/server/gkill/api/README.md', `## api/ ルートレベルファイル（${m.apiRootGo}ファイル）`)
  add('src/server/gkill/api/README.md', `| \`*_test.go\`（${m.apiRootTestGo}ファイル） |`)
  add('src/server/gkill/api/README.md', `### \`find/\`（${m.apiFindGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`find_word/\`（${m.apiFindWordGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`gkill_plugin/\`（${m.apiGkillPluginGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`gpslogs/\`（${m.apiGpslogsGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`message/\`（${m.messageGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`safefetch/\`（${m.apiSafefetchGo}ファイル）`)
  add('src/server/gkill/api/gkill_server_api/README.md',
    `テスト全${m.serverApiTest}ファイル（handle_*_test.go ${handlerTests}本を含む`)
  add('src/server/gkill/api/gkill_server_api/README.md',
    `**合計: ${m.serverApiAllFiles}ファイル**（基盤${m.serverApiBase} + ハンドラ実装${m.handlersImpl} + テスト${m.serverApiTest} +`)
  add('src/server/gkill/api/gkill_server_api/README.md',
    `\`.go\` だけなら${m.serverApiGo}ファイル。\`handle_*.go\` という名前のファイルは${m.handlers}あるが、うち${handlerTests}はテスト`)
  add('src/ABOUT_TEST.md', `handle_*.go 実装${m.handlersImpl}ファイル`)
  add('src/ABOUT_TEST.md', `Wear OS テスト（${m.wearCompanionTests + m.wearWatchTests}テスト）`)
  add('src/ABOUT_TEST.md', `${m.toolsTests}テスト、${m.toolsTestFiles}ファイル）`)

  //   続き（同じ点検の2周目で見つかった、件数ずれが実際に起きていた箇所）:
  //     - usecase/ のファイル数（17→18 が資料ごとにばらばらに直っていた。確認していたのは usecase/README.md だけだった）
  //     - api/README.md の gkill_server_api/ の見出し（ツリー行の「HTTP ハンドラ（N」だけ確認していた）
  //     - gkill_server_api/README.md の HandleXxx の本数（ルート表 + PathPrefix 配信の3本）
  //     - glossary.md のルート表の内訳、class-diagrams.md の「残り N エンドポイント省略」
  //     - folder-structure.md の help topic の列挙と件数
  add('documents/reverse/api-endpoints.md', `（HTTP非依存のユースケース関数、${m.usecaseGo}ファイル）`)
  add('documents/reverse/api-endpoints.md', `HTTP非依存のユースケース関数（${m.usecaseGo}ファイル）`)
  add('documents/reverse/folder-structure.md', `# ビジネスロジック層（${m.usecaseGo}ファイル）`)
  add('documents/reverse/program-spec.md', `\`gkill/usecase/\`パッケージ（${m.usecaseGo}ファイル）`)
  add('src/server/gkill/usecase/ABOUT_TEST.md', `HTTP 非依存のビジネスロジック層（${m.usecaseGo}ファイル）`)
  add('src/server/gkill/api/README.md', `### \`gkill_server_api/\`（${m.serverApiGo}ファイル）`)
  add('src/server/gkill/api/gkill_server_api/README.md',
    `\`HandleXxx\` は${m.handlerMethods}本（ルート表の${m.endpoints} + PathPrefix 配信の`)
  add('src/server/gkill/api/gkill_server_api/README.md',
    `\`HandleXxx\` は **${m.handlerDocumented}/${m.handlerMethods} で doc コメント`)
  add('documents/reverse/glossary.md', `ルート表（${m.endpointsPost} POST + ${m.endpointsGet} GET）`)
  // class 図に書き出した HandleXxx の行数を資料側から数え、「残り」はルート表の行数との差で出す
  // （図の行を足し引きしたときも、ルートが増えたときも、どちらでも数がずれたら失敗する）
  const classDiagrams = 'documents/reverse/class-diagrams.md'
  const apiClassBlock = exists(classDiagrams)
    ? readText(classDiagrams).match(/class GkillServerAPI \{([\s\S]*?)\}/)
    : null
  const shownHandlers = apiClassBlock ? (apiClassBlock[1].match(/^\s*\+Handle\w+\(/gm) || []).length : 0
  add(classDiagrams, `残り${m.endpoints - shownHandlers}エンドポイント省略（合計${m.endpoints}登録）`)
  add('documents/reverse/folder-structure.md',
    `topic 本文（${m.mcpHelpTopics.join(' / ')} の${m.mcpHelpTopics.length}件）`)

  return A
}

function checkCounts(m) {
  // ロケール間のキー数一致
  const counts = Object.entries(m.localeKeyCounts)
  const mismatched = counts.filter(([, c]) => c !== m.i18nKeys)
  if (mismatched.length) {
    err(`i18n キー数がロケール間で不一致: ja=${m.i18nKeys}, ` +
      mismatched.map(([f, c]) => `${f}=${c}`).join(', '))
  }

  for (const { file, phrase } of buildCountAssertions(m)) {
    if (!exists(file)) { err(`件数検査: ファイルが存在しない: ${file}`); continue }
    const text = readText(file)
    if (!text.includes(phrase)) {
      err(`件数ドリフト: ${file} に期待語句が見つからない → 「${phrase}」（実測に合わせて更新が必要）`)
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 3. 相互リンク（reverse docs の .md リンクが実在するか）
// ─────────────────────────────────────────────────────────────
// コードフェンスの中を取り除く。
//
// **バッククォート対のスキャンは必ずこれを通すこと。** フェンスは3連バッククォートなので、
// 生のテキストへ「` ... `」の正規表現を使うと
// 「開きフェンスの3本目」と「閉じフェンスの1本目」が対になり、以降の対応が全部ずれる。
// 実測では223個のパス記述のうち78個しか見えていなかった
// （frontend-architecture.md は528スパン中0個）。
function stripFencedBlocks(text) {
  return text.replace(/^\s*```[\s\S]*?^\s*```/gm, '\n')
}

// ─────────────────────────────────────────────────────────────
// 検査対象の Markdown（リポジトリルートからの相対パス）。
//   documents/reverse/*.md に加え、README.md 群と ABOUT_TEST.md 群も対象にする。
//   src/README.md の「各サブディレクトリの README / ABOUT_TEST」表がリンク切れのまま
//   放置されるのを防ぐのが主目的。
//
//   **検査対象の資料ジャンルを増やすときは、必ずこの関数へ足すこと。**
//   ここが唯一の入口なので、足し忘れるとリンク切れも存在しないファイル名も検出されない
//   （実例: documents/releasenote/ の27ファイルは今も対象外）。
//   AGENTS.md と .claude/skills/**/SKILL.md も対象（AI 資料再編。ADR-0804）。
function docMarkdownFiles() {
  const out = []
  for (const f of listFiles('documents/reverse', (f) => f.endsWith('.md'))) {
    out.push('documents/reverse/' + f)
  }
  // ADR。0000-template.md はプレースホルダを含むので対象外。
  for (const f of listFiles('documents/adr', (f) => f.endsWith('.md') && f !== '0000-template.md')) {
    out.push('documents/adr/' + f)
  }
  if (exists('README.md')) out.push('README.md')
  if (exists('CLAUDE.md')) out.push('CLAUDE.md')
  if (exists('AGENTS.md')) out.push('AGENTS.md')
  // 規約スキル（領域別の必ず守る条件の基準）。SKILL.md すべてを検査対象にする。
  // .gitignore が /.claude/* + !/.claude/skills/ である前提（checkSkills が0件を error にする）。
  for (const p of listFilesRec('.claude/skills', (f) => f.endsWith('.md'))) {
    out.push(path.relative(ROOT, p).split(path.sep).join('/'))
  }
  for (const p of listFilesRec('src', (f) => f === 'README.md' || f === 'ABOUT_TEST.md')) {
    out.push(path.relative(ROOT, p).split(path.sep).join('/'))
  }
  return out
}

function checkLinks() {
  const linkRe = /\]\(([^)]+)\)/g
  for (const rel of docMarkdownFiles()) {
    const dir = path.dirname(rel)
    const text = readText(rel)
    let mt
    while ((mt = linkRe.exec(text)) !== null) {
      const target = mt[1].trim()
      if (/^(https?:)?\/\//.test(target) || target.startsWith('#') || target.startsWith('mailto:')) continue
      const hashIdx = target.indexOf('#')
      const filePart = hashIdx >= 0 ? target.slice(0, hashIdx) : target
      if (!filePart) continue // 同一ファイル内アンカー
      const resolved = path.join(dir, filePart)
      if (!exists(resolved)) {
        err(`リンク切れ: ${rel} → ${target}`)
      }
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 4. 参照パス（docs 内の `src/...` 等の実在確認）※警告のみ
//    glob（*）や説明用の一般パスは除外し、具体ファイル/ディレクトリのみ検査。
// ─────────────────────────────────────────────────────────────
function checkPaths() {
  // 対象は docMarkdownFiles() と同じ（README / ABOUT_TEST 群も含む）。
  // 以前は documents/reverse + CLAUDE.md だけだったので、
  // src/**/README.md のパス記述はまったく検査されていなかった。
  const mdFiles = docMarkdownFiles()

  const codeRe = /`([^`\n]+)`/g
  const seen = new Set()
  for (const rel of mdFiles) {
    const text = stripFencedBlocks(readText(rel))
    let mt
    while ((mt = codeRe.exec(text)) !== null) {
      const tok = mt[1].trim()
      if (!/^(src|documents|resources|public)\/[\w./-]+$/.test(tok)) continue
      if (tok.includes('*')) continue
      // 拡張子を持つ、あるいは末尾がディレクトリ名らしいものだけを対象
      if (!/\.\w+$/.test(tok) && !tok.endsWith('/')) continue
      const key = rel + '::' + tok
      if (seen.has(key)) continue
      seen.add(key)
      if (!exists(tok)) {
        warn(`参照パス未検出（要確認）: ${rel} → ${tok}`)
      }
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 4-b. 資料に載っているファイル名が実在するか
//
//   件数だけを検査していると「数は合っているのに一覧は古い」が通り抜ける。
//   実例: classes/dnote/README.md は `dnote-predicate/（31ファイル）` の
//   件数検査を通ったまま、削除済みの述語2件を表に載せ続けていた。
//   ASCII ツリーや表セルに書かれた**ファイル名だけの記述**（バッククォートの有無を問わない）を
//   見つけ、同名のファイルがリポジトリのどこにも無ければ失敗とする。
//
//   パスではなくファイル名で確認するのは、資料の多くがツリー図で
//   「置き場所は図の形で示し、行にはファイル名だけ書く」形式だから。
//   同名別ディレクトリを見逃す代わりに、削除・リネームの取り残しを確実に見つける。
// ─────────────────────────────────────────────────────────────
const DOC_FILENAME_EXTENSIONS = ['go', 'ts', 'vue', 'mjs', 'kt']
// スキャンから外すディレクトリ（生成物・依存・IDE）
const DOC_FILENAME_SKIP_DIRS = new Set([
  'node_modules', '.git', 'release', 'build', '.gradle', '.idea',
])
// 実在を求めない書き方。
//   - `_repository.go` のような**サフィックスパターン**（先頭が `_`）
//   - `xxx_dao.go` / `use-xxx-view.ts` のような**プレースホルダ**
// どちらも資料が意図して使っている記法なので、実ファイルを探しに行かない。
const DOC_FILENAME_PLACEHOLDER = /^_|xxx|yyy|zzz/

function collectRepositoryBasenames() {
  const names = new Set()
  const walk = (dir) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      if (entry.isDirectory()) {
        if (DOC_FILENAME_SKIP_DIRS.has(entry.name)) continue
        walk(path.join(dir, entry.name))
        continue
      }
      names.add(entry.name)
    }
  }
  walk(ROOT)
  return names
}

function checkDocFilenames() {
  const basenames = collectRepositoryBasenames()
  const fileRe = new RegExp(
    `(?<![\\w./-])([A-Za-z0-9_][\\w.-]*\\.(?:${DOC_FILENAME_EXTENSIONS.join('|')}))(?![\\w-])`, 'g')

  // 同じ名前を何度も報告しない（ツリーと表で二重に出るため）
  const missing = new Map()
  for (const rel of docMarkdownFiles()) {
    // ADR は本質的に歴史を語るので、削除済みファイルの名前が本文に出てくる。
    // 「かつて存在した名前はコードフェンスで囲む」を規約にして、フェンス内だけ免除する
    // （documents/adr/README.md「削除済みファイルの名前を書くとき」）。
    // フェンスの外は従来どおり実在を要求するので、現役ファイルのリネーム取り残しは捕まる。
    const text = rel.startsWith('documents/adr/') ? stripFencedBlocks(readText(rel)) : readText(rel)
    for (const mt of text.matchAll(fileRe)) {
      const name = mt[1]
      if (DOC_FILENAME_PLACEHOLDER.test(name)) continue
      if (basenames.has(name)) continue
      if (!missing.has(name)) missing.set(name, new Set())
      missing.get(name).add(rel)
    }
  }
  for (const name of [...missing.keys()].sort()) {
    err(`資料に載っているファイルが実在しない: ${name}`
      + `（${[...missing.get(name)].sort().join(', ')}）`)
  }
}

// ─────────────────────────────────────────────────────────────
// 5. Mermaid ブロックの軽量検証（構文の型宣言があるか）
// ─────────────────────────────────────────────────────────────
function checkMermaid() {
  const dir = 'documents/reverse'
  const mds = listFiles(dir, (f) => f.endsWith('.md'))
  const known = ['graph', 'flowchart', 'sequenceDiagram', 'classDiagram',
    'stateDiagram', 'stateDiagram-v2', 'erDiagram', 'journey', 'gantt',
    'pie', 'gitGraph', 'mindmap', 'timeline', 'quadrantChart']
  const blockRe = /```mermaid\r?\n([\s\S]*?)```/g
  for (const f of mds) {
    const rel = path.join(dir, f)
    const text = readText(rel)
    let mt
    let idx = 0
    while ((mt = blockRe.exec(text)) !== null) {
      idx++
      const body = mt[1].trim()
      if (!body) { err(`Mermaid 空ブロック: ${rel} #${idx}`); continue }
      const firstLine = body.split(/\r?\n/)[0].trim()
      const ok = known.some((k) => firstLine.startsWith(k))
      if (!ok) {
        warn(`Mermaid 図種別が不明（要確認）: ${rel} #${idx} → 「${firstLine.slice(0, 40)}」`)
      }
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 6. マニュアル（build/manual。resources/manual_src から生成）の検証
//    - 生成物が最新か: manual_src から生成した内容が on-disk と一致するか
//    - a11y の必須条件: <main> 有り / 全 <table> に <caption> / 属性なしの <th> 無し
//    - 言語構成一致: 全言語のページ集合が同一
//    - マニュアル内リンク: 相対リンクが解決するか
// ─────────────────────────────────────────────────────────────
// マニュアルの1本のリンク（href の値）を確かめ、問題があればその種類を返す（無ければ null）。
// readTarget(ファイル部分) は、そのファイルが無ければ null、あれば中身（.html 以外は空文字でよい）を返す。
// 外部・mailto・同じページ内（#…）のリンクは見ない。`#見出し` 付きは、ファイルの有無を見たうえで、
// 行き先のページにその id があるかまで見る（以前は # を外さずにファイルを探していて、見出し付きのリンクが全部「切れ」になった）。
export function manualLinkProblem(href, readTarget) {
  const h = href.trim()
  if (/^(https?:)?\/\//.test(h) || h.startsWith('#') || h.startsWith('mailto:')) return null
  const hash = h.indexOf('#')
  const fragment = hash >= 0 ? h.slice(hash + 1) : ''
  const beforeHash = hash >= 0 ? h.slice(0, hash) : h
  const q = beforeHash.indexOf('?')
  const filePart = q >= 0 ? beforeHash.slice(0, q) : beforeHash
  if (!filePart) return null
  const content = readTarget(filePart)
  if (content === null) return 'マニュアル内リンク切れ'
  if (fragment && filePart.endsWith('.html') && !content.includes(`id="${fragment}"`)) {
    return 'マニュアル内リンク先の見出しが無い'
  }
  return null
}

function checkManuals() {
  // 生成物が最新か
  let rendered
  try {
    rendered = renderAll()
  } catch (e) {
    err(`マニュアル生成に失敗: ${e.message}`)
    return
  }
  for (const { relPath, outPath, content } of rendered) {
    if (!fs.existsSync(outPath)) { err(`マニュアル未生成: ${relPath}（npm run build_manuals）`); continue }
    // 改行差（CRLF/LF）は無視して比較（LFは .gitattributes で固定）
    if (fs.readFileSync(outPath, 'utf8').replace(/\r\n/g, '\n') !== content.replace(/\r\n/g, '\n')) {
      err(`マニュアルの生成物が古い: ${relPath} が manual_src と不一致（npm run build_manuals で再生成）`)
    }
  }
  checkManualImages()

  if (!fs.existsSync(OUT_DIR)) { err('build/manual が存在しない（npm run build_manuals）'); return }
  const langs = fs.readdirSync(OUT_DIR).filter((d) =>
    fs.statSync(path.join(OUT_DIR, d)).isDirectory())

  // 言語構成一致
  let baseSet = null
  let baseLang = null
  for (const lang of langs) {
    const pages = fs.readdirSync(path.join(OUT_DIR, lang)).filter((f) => f.endsWith('.html')).sort()
    if (baseSet === null) { baseSet = pages.join(','); baseLang = lang; continue }
    if (pages.join(',') !== baseSet) {
      err(`マニュアル言語構成の不一致: ${lang} のページ集合が ${baseLang} と異なる`)
    }
  }

  // a11y の必須条件 + マニュアル内リンク
  for (const lang of langs) {
    const langDir = path.join(OUT_DIR, lang)
    for (const page of fs.readdirSync(langDir).filter((f) => f.endsWith('.html'))) {
      const rel = `build/manual/${lang}/${page}`
      const text = fs.readFileSync(path.join(langDir, page), 'utf8')
      if (!text.includes('<main>')) err(`a11y: <main> 無し: ${rel}`)
      const tables = (text.match(/<table>/g) || []).length
      const captions = (text.match(/<caption/g) || []).length
      if (tables !== captions) err(`a11y: <table>(${tables}) と <caption>(${captions}) の数が不一致: ${rel}`)
      if (/<th>/.test(text)) err(`a11y: scope 無しの <th> が残存: ${rel}`)

      // 相対リンク解決（href="...")。ほかのページの見出しへのリンク（records.html#menu）は、その id がある所まで見る
      const hrefRe = /href="([^"]+)"/g
      let mt
      while ((mt = hrefRe.exec(text)) !== null) {
        const problem = manualLinkProblem(mt[1], (filePart) => {
          const target = path.join(langDir, filePart)
          if (!fs.existsSync(target)) return null
          return filePart.endsWith('.html') ? fs.readFileSync(target, 'utf8') : ''
        })
        if (problem) err(`${problem}: ${rel} → ${mt[1].trim()}`)
      }
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 6-a. マニュアルの画像（resources/manual_images/{lang}/ → build/manual/{lang}/images/）
//   - 本文の <img> は images/<ファイル名> でその言語の画像を指し、alt を持つ
//   - 保存先の言語フォルダはマニュアルの言語にある・ファイル名と形式の決まりを守る
//   - build/manual へのコピーが元と同じバイトで、元に無い画像が残っていない
//   - どのページからも指されない画像は警告（バイナリに埋め込まれるだけになる）
// ─────────────────────────────────────────────────────────────
function checkManualImages() {
  const srcLangs = fs.existsSync(SRC_DIR)
    ? fs.readdirSync(SRC_DIR).filter((d) => fs.statSync(path.join(SRC_DIR, d)).isDirectory())
    : []
  const copies = listImageCopies()
  const available = new Map(srcLangs.map((lang) => [lang, new Set()]))
  for (const { lang, file } of copies) available.get(lang)?.add(file)

  if (fs.existsSync(IMAGES_DIR)) {
    for (const lang of fs.readdirSync(IMAGES_DIR)) {
      const langDir = path.join(IMAGES_DIR, lang)
      if (!fs.statSync(langDir).isDirectory()) {
        err(`マニュアル画像の保存先に言語フォルダ以外がある: resources/manual_images/${lang}`)
        continue
      }
      if (!srcLangs.includes(lang)) err(`マニュアル画像の言語フォルダにマニュアルの言語が無い: resources/manual_images/${lang}`)
      for (const f of fs.readdirSync(langDir)) {
        if (!IMAGE_FILE_RE.test(f)) {
          err(`マニュアル画像の名前か形式が決まりと違う（英小文字・数字・ハイフンの .png / .webp）: resources/manual_images/${lang}/${f}`)
        }
      }
    }
  }

  const referenced = new Set()
  for (const lang of srcLangs) {
    const langDir = path.join(SRC_DIR, lang)
    for (const page of fs.readdirSync(langDir).filter((f) => f.endsWith('.html'))) {
      for (const ref of extractImageRefs(fs.readFileSync(path.join(langDir, page), 'utf8'))) {
        for (const problem of imageRefProblems(ref, available.get(lang))) {
          err(`マニュアルの画像: resources/manual_src/${lang}/${page} の <img> — ${problem}`)
        }
        referenced.add(`${lang}/${(ref.src ?? '').replace(/^images\//, '')}`)
      }
    }
  }

  for (const { lang, file, srcPath, outPath, relPath } of copies) {
    if (!referenced.has(`${lang}/${file}`)) {
      warn(`どのページからも指されないマニュアル画像: resources/manual_images/${lang}/${file}`)
    }
    if (!fs.existsSync(outPath) || !fs.readFileSync(outPath).equals(fs.readFileSync(srcPath))) {
      err(`マニュアル画像のコピーが古い: ${relPath}（npm run build_manuals で再生成）`)
    }
  }
  if (fs.existsSync(OUT_DIR)) {
    const expected = new Set(copies.map((c) => c.relPath))
    for (const lang of fs.readdirSync(OUT_DIR)) {
      const imgDir = path.join(OUT_DIR, lang, 'images')
      if (!fs.existsSync(imgDir)) continue
      for (const f of fs.readdirSync(imgDir)) {
        const rel = `build/manual/${lang}/images/${f}`
        if (!expected.has(rel)) err(`元に無いマニュアル画像が生成物に残っている: ${rel}（npm run build_manuals で再生成）`)
      }
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 6-b. ユーザー向け資料の用語検査
//   方針: ユーザー向け資料は開発コード名を出さず、UI（i18n）に出てくる語だけを使う。
//   ここでは「UI ラベルとして使われていない開発コード名」を明示的に列挙して禁止する。
//   ロケール値に出るかどうかで自動判定はしない —— NOT_FOUND_*_ERROR_MESSAGE が
//   Kmemo / URLog / ReKyou 等をそのまま出しており、それを根拠にすると検出できないため。
// ─────────────────────────────────────────────────────────────
const USER_DOC_FORBIDDEN_TERMS = [
  'IDFKyou', 'IDF', 'WAN', 'MiReKyou', 'ReKyou', 'Kyou', 'KFTL',
  'Rykv', 'Mkfl', 'Dnote', 'Ryuu', 'Playing', 'Lantana', 'Nlog',
  'URLog', 'TimeIs', 'Kmemo', 'DVNF', 'RepType',
  // ポート画面の開発コード名。URL（/rudbeckia）・ファイル名・保存キーには出るが、
  // 利用者に見せる呼び名は「ポート」だけ。現状マニュアル本文への混入は無く、
  // 止め金がこれしか無いので入れておく
  'Rudbeckia', 'rudbeckia',
  // 小文字形。URL・保存キー・ファイル名・KFTL の型指定（`/timeis`）に出る形で、
  // `<code>` / `<pre>` の外に出ていれば利用者に内部名を見せている。
  // 'playing' は英単語と衝突するので入れない（大文字の 'Playing' は上にある）。
  'idfkyou', 'idf', 'mirekyou', 'rekyou', 'kyou', 'kftl', 'rykv', 'mkfl', 'dnote', 'ryuu',
  'lantana', 'nlog', 'urlog', 'timeis', 'kmemo', 'dvnf', 'reptype',
]
// 内部識別子（語の区切りを問わず部分文字列で見る）。API の生パス・エラーコード・環境変数・型名・引数名で、
// 利用者向けには UI 上の名前（画面名・ボタン名・エラーの文言）で書く
const USER_DOC_FORBIDDEN_IDENTIFIERS = ['/api/', 'ERR000', 'GKILL_HOME', 'FindQuery', 'tx_id']
// 例外: Saihate は ja 以外の SAIHATE_APP_NAME がそのまま "Saihate" なので UI ラベル。
// `<code>` / `<pre>` の中（server-config.html の rep type 一覧、kftl-syntax.html の入力例など、
// 利用者が加工前の値をそのまま読む・打つ箇所）は対象外。

// body に現れた禁止語（USER_DOC_FORBIDDEN_TERMS → USER_DOC_FORBIDDEN_IDENTIFIERS の並び）
export function userDocTermHits(body) {
  return [
    ...USER_DOC_FORBIDDEN_TERMS.filter((term) => new RegExp(`(^|[^A-Za-z])${term}([^A-Za-z]|$)`).test(body)),
    ...USER_DOC_FORBIDDEN_IDENTIFIERS.filter((id) => body.includes(id)),
  ]
}

// マニュアル原稿（HTML）から、利用者の目に入る文字だけを残す。
// `<code>` / `<pre>` は属性付き（`<code class="...">`）も取り除く。`<code>` 完全一致で書いていると、
// 属性を1つ足しただけで**除外の対象から外れて用語が見えるようになる**のに検査では検出されない。
// タグは属性ごと取り除き、`alt` / `title` / `aria-label` の値だけを残す（読み上げやツールチップとして見える）。
// `href` / `src` を取り除くのは、ページのファイル名は開発コード名のままでよく（`rudbeckia.html`）、
// 利用者の目に入るのはリンクの**文字**のほうだから。`class` / `id` も見えないので取り除く
// （小文字形を禁止語に入れたので、`class="kftl-box"` のような名前で失敗しないようにする）。
export function manualProseForTermCheck(html) {
  return html
    .replace(/<(code|pre|script|style)(?:\s[^>]*)?>[\s\S]*?<\/\1>/g, ' ')
    .replace(/<!--[\s\S]*?-->/g, ' ')
    .replace(/<[A-Za-z][^>]*>/g, (tag) => ' ' +
      [...tag.matchAll(/\s(?:alt|title|aria-label)\s*=\s*(?:"([^"]*)"|'([^']*)')/g)]
        .map((x) => x[1] ?? x[2]).join(' ') + ' ')
    .replace(/<\/[A-Za-z][^>]*>/g, ' ')
}

function checkUserDocTerms(body, rel) {
  for (const term of userDocTermHits(body)) {
    err(`ユーザー向け資料用語NG: ${rel} に開発コード名・内部識別子「${term}」`
      + '（i18n の UI 用語に置き換えること。加工前の値を見せる必要があるなら <code> / <pre> で包む）')
  }
}

function checkManualTerminology() {
  if (!fs.existsSync(SRC_DIR)) return
  const langs = fs.readdirSync(SRC_DIR).filter((d) =>
    fs.statSync(path.join(SRC_DIR, d)).isDirectory())
  for (const lang of langs) {
    const langDir = path.join(SRC_DIR, lang)
    for (const page of fs.readdirSync(langDir).filter((f) => f.endsWith('.html'))) {
      const body = manualProseForTermCheck(fs.readFileSync(path.join(langDir, page), 'utf8'))
      checkUserDocTerms(body, `resources/manual_src/${lang}/${page}`)
    }
  }

  const userGuidePath = path.join(ROOT, 'documents/reverse/user-guide.md')
  if (!fs.existsSync(userGuidePath)) return
  // コードフェンスとインラインコードは運用コマンド等の正確な表記に必要なので除外する。
  // Markdownリンクは利用者に見えるラベルだけを残し、リンク先のファイル名・URLは検査しない。
  const userGuideBody = fs.readFileSync(userGuidePath, 'utf8')
    .replace(/```[\s\S]*?```/g, '')
    .replace(/`[^`\n]*`/g, '')
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/\[([^\]]*)\]\([^)]+\)/g, '$1')
  checkUserDocTerms(userGuideBody, 'documents/reverse/user-guide.md')
}

// ─────────────────────────────────────────────────────────────
// 6-c. アプリから参照されるマニュアルページが実在するか
//   HelpDialog の screen_name と、直接 URL を組み立てている箇所を集める。
// ─────────────────────────────────────────────────────────────
function checkManualHelpPages() {
  const wanted = new Set()
  for (const p of listFilesRec('src/client', (f) => f.endsWith('.vue') || f.endsWith('.ts'))) {
    const t = fs.readFileSync(p, 'utf8')
    for (const m of t.matchAll(/screen_name\s*[=:]\s*["']([a-z0-9-]+)["']/g)) wanted.add(m[1])
    for (const m of t.matchAll(/\/resources\/manual\/\$\{[^}]+\}\/([a-z0-9-]+)\.html/g)) wanted.add(m[1])
  }
  const jaDir = path.join(SRC_DIR, 'ja')
  if (!fs.existsSync(jaDir)) return
  const have = new Set(fs.readdirSync(jaDir).filter((f) => f.endsWith('.html'))
    .map((f) => f.replace(/\.html$/, '')))
  for (const name of [...wanted].sort()) {
    if (!have.has(name)) {
      err(`アプリが参照するマニュアルページが無い: ${name}.html（HelpDialog screen_name / 直接URL）`)
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 7. 構造パリティ（日本語=基準 に対する各言語の見出し/表構造のズレ）
//    翻訳・構造同期（Phase 5）の指針。通常は警告、--parity で詳細マトリクス。
// ─────────────────────────────────────────────────────────────
const CANONICAL_LANG = 'ja'

function pageShape(lang, page) {
  const p = path.join(SRC_DIR, lang, page)
  if (!fs.existsSync(p)) return null
  const t = fs.readFileSync(p, 'utf8')
  return {
    h2: (t.match(/<h2[\s>]/g) || []).length,
    h3: (t.match(/<h3[\s>]/g) || []).length,
    table: (t.match(/<table[\s>]/g) || []).length,
  }
}

function checkManualParity(detailed) {
  const jaDir = path.join(SRC_DIR, CANONICAL_LANG)
  if (!fs.existsSync(jaDir)) return
  const pages = fs.readdirSync(jaDir).filter((f) => f.endsWith('.html')).sort()
  const langs = fs.readdirSync(SRC_DIR)
    .filter((d) => fs.statSync(path.join(SRC_DIR, d)).isDirectory() && d !== CANONICAL_LANG)
    .sort()

  const rows = []
  for (const page of pages) {
    const ja = pageShape(CANONICAL_LANG, page)
    const diffs = []
    for (const lang of langs) {
      const s = pageShape(lang, page)
      if (!s) { diffs.push(`${lang}:欠落`); continue }
      const parts = []
      if (s.h2 !== ja.h2) parts.push(`h2=${s.h2}`)
      if (s.h3 !== ja.h3) parts.push(`h3=${s.h3}`)
      if (s.table !== ja.table) parts.push(`表=${s.table}`)
      if (parts.length) diffs.push(`${lang}(${parts.join(',')})`)
    }
    if (diffs.length) {
      rows.push({ page, ja, diffs })
      warn(`構造パリティ差異: ${page} [ja h2=${ja.h2},h3=${ja.h3},表=${ja.table}] ↔ ${diffs.join(' ')}`)
    }
  }

  if (detailed) {
    console.log(`\n構造パリティ（基準=${CANONICAL_LANG}、差異のあるページのみ）:`)
    if (!rows.length) { console.log('  （全ページ一致）'); return }
    for (const { page, ja, diffs } of rows) {
      console.log(`  ${page.padEnd(28)} ja[h2=${ja.h2} h3=${ja.h3} 表=${ja.table}]  → ${diffs.join('  ')}`)
    }
  }
}

// ─────────────────────────────────────────────────────────────
// 4-d. ADR（documents/adr/）の構造検査
//
//   ADR が持つのは「却下案・実測値・問題が起きたときの経緯」で、禁止文の定義元ではない
//   （層ごとの持ち分は documents/adr/README.md の「資料ごとの分担の規約」）。
//   ここで検査するのは、その役割を果たせる形になっているかどうか。
//
//   Related tests の実在検査に Status: Superseded の免除があるのは、
//   **決定を覆す実体が「ガードテストを消すこと」**だから。免除が無いと
//   Superseded にした瞬間に CI が失敗し、回避する方法が「歴史であるはずの
//   ADR を書き換える」ことしか無くなる。
// ─────────────────────────────────────────────────────────────
const ADR_REQUIRED_HEADINGS = [
  'Context', 'Decision', 'Rejected alternatives',
  'Consequences', 'Evidence', 'Related tests',
]
const ADR_STATUSES = ['Accepted', 'Superseded', 'Deprecated']

function adrFiles() {
  return listFiles('documents/adr',
    (f) => /^\d{4}-.+\.md$/.test(f) && f !== '0000-template.md')
}

// メタ表（本文冒頭の2列テーブル）から1項目を取る。
function adrMeta(text, key) {
  const mt = text.match(new RegExp('^\\|\\s*' + key + '\\s*\\|(.*)\\|\\s*$', 'm'))
  return mt ? mt[1].trim() : null
}

// 「## 見出し」の直後から次の「## 」までを返す。見出しが無ければ null。
function adrSection(text, heading) {
  const mt = text.match(new RegExp('^## ' + heading + '\\s*$', 'm'))
  if (!mt) return null
  const rest = text.slice(mt.index + mt[0].length)
  const next = rest.search(/^## /m)
  return next < 0 ? rest : rest.slice(0, next)
}

function checkADR() {
  const files = adrFiles()
  if (!files.length) return
  const indexText = exists('documents/adr/README.md') ? readText('documents/adr/README.md') : ''
  const seen = new Map()
  const supersedes = new Map()
  const supersededBy = new Map()
  const numsIn = (v) => (v && v !== 'なし') ? [...v.matchAll(/(\d{4})/g)].map((mt) => mt[1]) : []

  for (const f of files) {
    const rel = 'documents/adr/' + f
    const text = readText(rel)
    const num = f.slice(0, 4)

    for (const h of ADR_REQUIRED_HEADINGS) {
      if (adrSection(text, h) === null) err(`ADR に必須見出しが無い: ${rel} → ## ${h}`)
    }

    if (!new RegExp('^# ADR-' + num + ':', 'm').test(text)) {
      err(`ADR の番号がファイル名と本文で食い違う: ${rel} → 本文の見出しが「# ADR-${num}: 」で始まっていない`)
    }
    if (seen.has(num)) err(`ADR 番号の重複: ${num}（${seen.get(num)} と ${rel}）`)
    seen.set(num, rel)

    const status = adrMeta(text, 'Status')
    if (!status) err(`ADR のメタ表に Status が無い: ${rel}`)
    else if (!ADR_STATUSES.includes(status)) {
      err(`ADR の Status が不正: ${rel} → 「${status}」（${ADR_STATUSES.join(' / ')} のいずれか）`)
    }

    const date = adrMeta(text, 'Date')
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date || '')) {
      err(`ADR のメタ表の Date が YYYY-MM-DD でない: ${rel} → 「${date}」`)
    }
    const sources = adrMeta(text, 'Sources')
    if (!sources || sources === 'なし') err(`ADR のメタ表に Sources が無い: ${rel}`)

    // 却下案が1つも無いなら、それは決定ではなく仕様。documents/reverse/ の担当。
    const rejected = adrSection(text, 'Rejected alternatives') || ''
    const rejectedItems = rejected.split(/\r?\n/).filter((l) => /^\s*[-*] \S/.test(l))
    if (!rejectedItems.length) {
      err(`ADR の Rejected alternatives が実質空: ${rel}（却下案が無いなら決定ではなく仕様。documents/reverse/ の担当）`)
    }

    // 実測が無い決定でも空欄にはしない（「実測なし — 理由」を書く）。
    if (!(adrSection(text, 'Evidence') || '').trim()) {
      err(`ADR の Evidence が空: ${rel}（実測が無いなら「実測なし — 理由」と書く）`)
    }

    if (status !== 'Superseded') {
      const related = adrSection(text, 'Related tests') || ''
      for (const mt of related.matchAll(/`(src\/[\w./-]+)`/g)) {
        if (!exists(mt[1])) err(`ADR の Related tests が実在しない: ${rel} → ${mt[1]}`)
      }
    }

    supersededBy.set(num, numsIn(adrMeta(text, 'Superseded-by')))
    supersedes.set(num, numsIn(adrMeta(text, 'Supersedes')))
    if (supersededBy.get(num).length && status !== 'Superseded') {
      err(`ADR に Superseded-by があるのに Status が Superseded でない: ${rel}`)
    }

    if (!indexText.includes(f)) {
      err(`ADR が索引に無い: ${rel}（documents/adr/README.md の索引表に1行足すこと）`)
    }
  }

  // Supersede は相互リンクでなければならない（片方向だと歴史がたどれない）。
  const reciprocal = (from, to, label) => {
    for (const [num, targets] of from) {
      for (const t of targets) {
        if (!seen.has(t)) { err(`ADR-${num} の ${label} が実在しない ADR-${t} を指している`); continue }
        if (!(to.get(t) || []).includes(num)) {
          err(`ADR の Supersede が片方向: ADR-${num} の ${label} は ADR-${t} を指しているが、逆向きが書かれていない`)
        }
      }
    }
  }
  reciprocal(supersededBy, supersedes, 'Superseded-by')
  reciprocal(supersedes, supersededBy, 'Supersedes')
}


// ─────────────────────────────────────────────────────────────
// 4-e. ADR の番号の範囲（documents/adr/README.md「番号の付け方」の表）
//
//   番号の範囲は「問題が起きたときに同じ場所を読み直すことになる範囲」で分けてある。
//   10番ごとに分けていた頃、4つの範囲が満杯になり、中身が MCP の ADR 3本が
//   空いていた「開発規約と資料」の範囲へ入れられた。番号は割り当て後は変えないので、
//   入れた時点で気づかなければ恒久的にずれたまま残る（経緯は ADR-0805）。
//
//   だから「満杯になってから」ではなく **空きが ADR_BAND_MIN_FREE を切った時点で**
//   失敗とする。失敗したときの正しい対応は範囲を広げるか新しい範囲を作ることで、
//   別の範囲へ入れることではない。
// ─────────────────────────────────────────────────────────────
const ADR_BAND_MIN_FREE = 10

// README の「## 番号の付け方」節から `| NNNN-NNNN | サブシステム |` を取り出す。
function adrBands() {
  const rel = 'documents/adr/README.md'
  const text = readText(rel)
  const head = text.match(/^## 番号の付け方\s*$/m)
  if (!head) { err(`${rel} に「## 番号の付け方」節が無い（番号の範囲の定義元）`); return [] }
  const rest = text.slice(head.index + head[0].length)
  const next = rest.search(/^## /m)
  const section = next < 0 ? rest : rest.slice(0, next)
  const bands = []
  for (const mt of section.matchAll(/^\|\s*(\d{4})-(\d{4})\s*\|\s*([^|]+?)\s*\|\s*$/gm)) {
    bands.push({ from: Number(mt[1]), to: Number(mt[2]), name: mt[3] })
  }
  return bands
}

function checkADRBands() {
  const bands = adrBands()
  if (!bands.length) {
    err('documents/adr/README.md の「番号の付け方」に番号の範囲の表が無い')
    return
  }

  for (const b of bands) {
    if (b.from > b.to) err(`ADR の番号の範囲が逆: ${b.from}-${b.to}（${b.name}）`)
  }

  // 範囲の重なり。重なると「どちらの範囲に属するか」が読み手ごとに変わる。
  const sorted = [...bands].sort((a, b) => a.from - b.from)
  for (let i = 1; i < sorted.length; i++) {
    if (sorted[i].from <= sorted[i - 1].to) {
      err('ADR の番号の範囲が重なっている: ' +
        `${sorted[i - 1].from}-${sorted[i - 1].to}（${sorted[i - 1].name}）と ` +
        `${sorted[i].from}-${sorted[i].to}（${sorted[i].name}）`)
    }
  }

  const nums = adrFiles().map((f) => Number(f.slice(0, 4)))
  for (const n of nums) {
    if (!bands.some((b) => n >= b.from && n <= b.to)) {
      err(`ADR-${String(n).padStart(4, '0')} がどの番号の範囲にも入っていない` +
        '（documents/adr/README.md「番号の付け方」の表に範囲を足すこと）')
    }
  }

  // 空きの不足。予約用の範囲（0件）は正常なので、使用数ではなく残り空きだけを見る。
  for (const b of bands) {
    const used = nums.filter((n) => n >= b.from && n <= b.to).length
    const free = (b.to - b.from + 1) - used
    if (free < ADR_BAND_MIN_FREE) {
      err(`ADR の番号の範囲の空きが足りない: ${b.from}-${b.to}（${b.name}）は残り ${free}。` +
        '範囲を広げるか新しい範囲を作ること。別の範囲へ入れると恒久的にずれる（ADR-0805）')
    }
  }
}


// ─────────────────────────────────────────────────────────────
// 8. AI エージェント向け資料（AGENTS.md / CLAUDE.md / .claude/skills）
//    分割の設計と却下案: documents/adr/0804-split-claude-md-into-skills.md
//
//    AGENTS.md と CLAUDE.md は毎セッション全文が読み込まれるファイルなので、
//    大きくなるとすべてのタスクで常にコンテキストを消費する。上限を自動チェックで固定する。
//    **上限を超えたら上限を上げず、中身を .claude/skills/ へ移すこと。**
// ─────────────────────────────────────────────────────────────
const SKILLS_DIR = '.claude/skills'
const AGENTS_MD_MAX_BYTES = 24000   // LF 正規化後の実測 約17.5KB + 余裕。上げる前に分割を検討する
const CLAUDE_MD_MAX_LINES = 40

// 作業ツリーは CRLF なので、バイト計測・正規表現の前に必ず LF へ正規化する
const normalizeLF = (s) => s.replace(/\r\n/g, '\n')

function skillNames() {
  return listFiles(SKILLS_DIR, (d) => exists(`${SKILLS_DIR}/${d}/SKILL.md`)).sort()
}

function checkAgentEntrypoints() {
  if (!exists('AGENTS.md')) { err('AGENTS.md が無い（AI エージェント共通の入口）'); return }
  const agents = normalizeLF(readText('AGENTS.md'))
  const bytes = Buffer.byteLength(agents, 'utf8')
  if (bytes > AGENTS_MD_MAX_BYTES) {
    err(`AGENTS.md が ${bytes} バイト（上限 ${AGENTS_MD_MAX_BYTES}）。` +
      '上限を上げるのではなく、領域別の内容を .claude/skills/ へ移してルーティング表に載せること')
  }
  if (!agents.includes('<!-- ROUTING-TABLE:BEGIN')) err('AGENTS.md にルーティング表のマーカーが無い')

  if (!exists('CLAUDE.md')) { err('CLAUDE.md が無い（Claude Code の入口）'); return }
  const claude = normalizeLF(readText('CLAUDE.md'))
  if (!/^@AGENTS\.md\s*$/m.test(claude)) {
    err('CLAUDE.md に `@AGENTS.md` の行が無い（Claude Code に AGENTS.md が読み込まれない）')
  }
  const claudeLines = claude.split('\n').length
  if (claudeLines > CLAUDE_MD_MAX_LINES) {
    err(`CLAUDE.md が ${claudeLines} 行（上限 ${CLAUDE_MD_MAX_LINES}）。` +
      '規約の基準は AGENTS.md と .claude/skills/。CLAUDE.md は入口だけを持つこと')
  }

  // 他AIツールの入口ファイルは案内だけを持つ。規約本文の複製は必ずドリフトする
  for (const rel of ['.github/copilot-instructions.md', '.cursor/rules/gkill.mdc']) {
    if (!exists(rel)) { err(`AI 入口ファイルが無い: ${rel}`); continue }
    const pointer = normalizeLF(readText(rel))
    if (!pointer.includes('AGENTS.md')) err(`AI 入口が AGENTS.md を指していない: ${rel}`)
    if (Buffer.byteLength(pointer, 'utf8') > 4096) err(`AI 入口が大きすぎる: ${rel}（案内だけにする）`)
    if (/してはいけない|してはならない/.test(pointer)) {
      err(`AI 入口に規約本文が書かれている: ${rel}（基準は AGENTS.md と .claude/skills/）`)
    }
  }
  if (!exists('.gemini/settings.json')) err('AI 入口ファイルが無い: .gemini/settings.json')
}

function checkSkills() {
  const names = skillNames()
  if (!names.length) {
    err(`規約スキルが1つも見つからない: ${SKILLS_DIR}/*/SKILL.md` +
      '（.gitignore が /.claude/* + !/.claude/skills/ になっているか確認。' +
      'ディレクトリごと無視すると CI の checkout に存在せず、検査が気づかないうちにゼロ件になる）')
    return
  }
  const agents = exists('AGENTS.md') ? normalizeLF(readText('AGENTS.md')) : ''
  const tableMatch = agents.match(/<!-- ROUTING-TABLE:BEGIN[\s\S]*?<!-- ROUTING-TABLE:END -->/)
  const table = tableMatch ? tableMatch[0] : ''
  const linked = new Set()
  for (const mt of table.matchAll(/\]\((\.claude\/skills\/[\w-]+\/SKILL\.md)\)/g)) linked.add(mt[1])

  for (const name of names) {
    const rel = `${SKILLS_DIR}/${name}/SKILL.md`
    const text = normalizeLF(readText(rel))
    const fm = text.match(/^---\n([\s\S]*?)\n---\n/)
    if (!fm) { err(`SKILL.md に frontmatter が無い: ${rel}`); continue }
    const nameLine = fm[1].match(/^name:\s*(.+?)\s*$/m)
    if (!nameLine || nameLine[1] !== name) {
      err(`SKILL.md の name がディレクトリ名と違う: ${rel} → 「${nameLine ? nameLine[1] : '(無し)'}」`)
    }
    // description は二重引用符でくくった1物理行（オンデマンド発動の唯一の手がかり）
    const descLine = fm[1].match(/^description:\s*"(.+)"\s*$/m)
    if (!descLine) {
      err(`SKILL.md の description が無いか、二重引用符1行の形式でない: ${rel}`)
    } else {
      const d = descLine[1]
      if (d.length < 80) err(`description が短すぎて発動精度が出ない: ${rel}（${d.length}字）`)
      if (d.length > 1024) err(`description が長すぎる（常にコンテキストを消費する）: ${rel}（${d.length}字）`)
      if (!/(src\/|\.claude\/|documents\/|resources\/|package\.json|AGENTS\.md|CLAUDE\.md|\.(ts|go|vue|mjs)\b)/.test(d)) {
        err(`description に発動の手がかり（パスやファイル名）が無い: ${rel}`)
      }
    }
    if (!linked.has(rel)) {
      err(`スキルが AGENTS.md のルーティング表に無い: ${rel}` +
        '（表に行が無いスキルは、パス連動のスキル機構を持たないエージェントから永遠に読まれない）')
    }
    // 1スキル = SKILL.md 1ファイル。補助 .md の散在は「索引に載らず読まれない資料」になる
    for (const f of listFiles(`${SKILLS_DIR}/${name}`, (f2) => f2.endsWith('.md') && f2 !== 'SKILL.md')) {
      err(`スキルに SKILL.md 以外の .md がある: ${SKILLS_DIR}/${name}/${f}（1スキル=1ファイル。内容は SKILL.md へ）`)
    }
  }
  for (const p of linked) {
    const dirName = p.split('/')[2]
    if (!names.includes(dirName)) err(`ルーティング表にあるスキルが実在しない: ${p}`)
  }
}

// ADR の | Sources | が指す資料ファイルと節名の実在。
// 節が別ファイルへ移った・リネームされたのに出典が旧位置を指し続ける問題は、
// これまでどの検査にも掛かっていなかった（今回の分割で 20 ADR の出典が動いた）。
// 節名の比較はバッククォートと『』/「」の違いを吸収した部分文字列一致。
function checkADRSources() {
  const norm = (s) => s.replace(/`/g, '').replace(/『/g, '「').replace(/』/g, '」')
  for (const f of adrFiles()) {
    const rel = 'documents/adr/' + f
    const sources = adrMeta(readText(rel), 'Sources')
    if (!sources) continue
    for (const mt of sources.matchAll(/`([\w./-]+\.md)`\s*(?:の)?「([^」]+)」/g)) {
      const [, file, section] = mt
      if (!exists(file)) { err(`ADR の Sources が実在しないファイルを指している: ${rel} → ${file}`); continue }
      if (!norm(normalizeLF(readText(file))).includes(norm(section))) {
        err(`ADR の Sources の節が見つからない: ${rel} → ${file}「${section}」` +
          '（節の移動・リネーム。出典のファイルパスを追随させること）')
      }
    }
  }
}

// 個人情報・実環境情報の混入検査（AGENTS.md「AI エージェントへの約束」の自動チェック）。
// 公開リポジトリなので、実在の利用者ID・端末のローカル絶対パス・メールアドレスを資料に書かない。
// パターンで表せない固有の NG 語（実在の名前など）は、それ自体をコミットすると意味がなくなるので、
// gitignore 済みの verify_docs_personal_ngwords.local.txt（1行1語）に置くとその環境でだけ検査に加わる。
// 個人情報検査の対象ファイル列挙（資料 Markdown に加えて src/ のコード・テストと
// resources/manual_src/ の原稿）。点検で、資料層だけの検査では
// ソースコメントへの混入（実ハンドルを使った例示など）を原理的に検出できないと分かったため広げた。
// gitignore 済みのビルド生成物（.gradle / build 等）は DOC_FILENAME_SKIP_DIRS で外れる。
// 依存 OSS のライセンス原文（ルート直下の LICENSES_DEPENDENCE）は原著者のメールを含むが、
// 対象パスに入っていないので誤検出しない。
// index には残っているが作業ツリーから消したファイル（git rm でステージしていない削除・リネームの旧パス）も
// 列挙に残す。コミットに載るのは index のバージョンなので、飛ばすと「消したつもりの実データ入りファイルが
// ステージ漏れのままコミットされる」のを検査で検出できない。中身は readPersonalInfoTarget が index から読む。
export function personalInfoScanFiles(root = ROOT) {
  const exts = /\.(go|ts|vue|mjs|js|kt|java|json|html|md|mdc|css|ps1|sh|kts|gradle|ya?ml|xml|properties|txt|csv|svg|db)$/
  // 対象: src・resources・documents・.github 配下、ルート直下の設定と資料（package.json・vite.config.ts・README.md など）、
  // エージェント設定と git フック（.githooks・.cursor・.gemini・.vscode）。.githooks の中は拡張子が無いので名前で見つける。
  // 第三者の文字列（依存の lock・ライセンス一覧）は利用者の情報ではなく、NG 語が偶発一致するので見ない。
  const inScope = (rel) =>
    /^(src|resources|documents|\.github)\//.test(rel) || !rel.includes('/') || /^\.(githooks|cursor|gemini|vscode)\//.test(rel)
  const thirdParty = /^(package-lock\.json|LICENSE[^/]*|LICENSES_DEPENDENCE[^/]*|DEPENDENCE_LICENSES[^/]*)$/
  // 「追跡済み + 未追跡だが ignore されていない」= リポジトリに入り得るファイルだけを見る。
  // ファイルシステムスキャンだと gitignore 済みのローカル設定（Android の local.properties や
  // ビルド生成物）まで対象にして誤検出になるし、逆に ignore されていない置き忘れは検出したい。
  const out = execSync('git ls-files -z --cached --others --exclude-standard', { cwd: root })
  return [...new Set(out.toString('utf8').split('\0').filter(Boolean))]
    .filter((rel) => (exts.test(rel) || /^\.githooks\/[^/]+$/.test(rel)) && inScope(rel) && !thirdParty.test(rel))
    // サンプルデータは実データ由来を許容する運用（2026-08-24 の判断）。検査対象外。
    // 3文字級の短い NG 語は DB 内の base64 や複合語の一部に偶発一致するため、
    // ここを対象に戻すなら語側を前後にアンダースコア等の区切りを付けた形へ変えること。
    .filter((rel) => !rel.startsWith('resources/gkill_sample_data/'))
}

// 個人情報検査で読む中身。作業ツリーにあればそれを、無ければ index のバージョン（`git show :<path>`）を返す。
// where は指摘に出す場所の名前で、index のバージョンなら「git rm でステージすれば消える」ことが分かる書き方にする。
export function readPersonalInfoTarget(rel, root = ROOT) {
  const full = path.join(root, rel)
  if (fs.existsSync(full)) return { buf: fs.readFileSync(full), where: rel }
  const buf = execFileSync('git', ['show', `:${rel}`], { cwd: root, maxBuffer: 1024 * 1024 * 1024 })
  return { buf, where: `${rel}（作業ツリーでは削除済みだが index に残っているバージョン。git rm でステージしないとこの中身がコミットされる）` }
}

// ZIP コンテナ文書（xlsx / docx / zip）の列挙。Office 文書は ZIP+deflate なので、
// 生バイトの UTF-8 スキャンでは内部 XML の文字列が原理的に見えない（点検で、
// 公開 xlsx の内部 XML に環境固有語が残っていたのに checkPersonalInfo が検出していなかった）。
// そのため ZIP は展開してテキスト系エントリだけを同じ検査に通す。
const PERSONAL_INFO_ZIP_EXEMPT = new Set([
  // 既存の巨大証跡3件は実データ由来を許容する運用で対象外（gkill_sample_data と同じ判断。
  // 数十〜100MB の展開回避も兼ねる）。新規に追加した ZIP/Office 文書は検査対象に入る。
  'documents/evidences/gkill_全体テスト1_エビデンス.zip',
  'documents/evidences/gkill_全体テスト2_エビデンス.xlsx',
  'documents/evidences/gkill_全体テスト2_フィードバック分テスト_エビデンス.xlsx',
])

function personalInfoZipFiles() {
  const out = execSync('git ls-files -z --cached --others --exclude-standard', { cwd: ROOT })
  return out.toString('utf8').split('\0').filter(Boolean)
    .filter((rel) => /\.(xlsx|docx|pptx|zip)$/.test(rel) && /^(src|resources|documents|\.github)\//.test(rel))
    .filter((rel) => !rel.startsWith('resources/gkill_sample_data/'))
    .filter((rel) => !PERSONAL_INFO_ZIP_EXEMPT.has(rel))
  // 作業ツリーから消したが index に残っているものも列挙に残す（personalInfoScanFiles と同じ理由。
  // 中身は readPersonalInfoTarget が index から読む）
}

// ZIP の central directory を直接読み、テキスト系エントリを { name, text } で返す。
// 依存を増やさないための最小実装（deflate は zlib、無圧縮はそのまま）。
// ZIP64・未知の圧縮方式・読めないヘッダは「読めないので検査できない」を err にする
// （エラーを出さずに通すと、この検査を足した理由がそのまま再発する）。
// rel は指摘に出す場所の名前、buf は ZIP の中身（作業ツリーか index のバージョン）。
function readZipTextEntries(rel, buf) {
  // End of Central Directory (0x06054b50) を末尾から探す（ZIP コメントは最大 64KB）
  let eocd = -1
  const scanEnd = Math.max(0, buf.length - 65557)
  for (let i = buf.length - 22; i >= scanEnd; i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break }
  }
  if (eocd < 0) {
    err(`ZIP として読めないため個人情報検査ができない: ${rel}`)
    return []
  }
  const count = buf.readUInt16LE(eocd + 10)
  const cdOffset = buf.readUInt32LE(eocd + 16)
  if (count === 0xffff || cdOffset === 0xffffffff) {
    err(`ZIP64 形式は個人情報検査が未対応: ${rel}（検査を拡張するか、理由を書いて対象から外すこと）`)
    return []
  }
  const entries = []
  let p = cdOffset
  for (let i = 0; i < count; i++) {
    if (p + 46 > buf.length || buf.readUInt32LE(p) !== 0x02014b50) {
      err(`ZIP の central directory が破損しているため個人情報検査ができない: ${rel}`)
      break
    }
    const method = buf.readUInt16LE(p + 10)
    const compSize = buf.readUInt32LE(p + 20)
    const nameLen = buf.readUInt16LE(p + 28)
    const extraLen = buf.readUInt16LE(p + 30)
    const commentLen = buf.readUInt16LE(p + 32)
    const localOffset = buf.readUInt32LE(p + 42)
    const name = buf.subarray(p + 46, p + 46 + nameLen).toString('utf8')
    p += 46 + nameLen + extraLen + commentLen
    // 画像等のバイナリは対象外（UTF-8 に無理やり載せると偶発一致の誤検出だけが増える）
    if (!/\.(xml|rels|txt|csv|json|html)$/i.test(name)) continue
    if (compSize === 0) continue
    const lNameLen = buf.readUInt16LE(localOffset + 26)
    const lExtraLen = buf.readUInt16LE(localOffset + 28)
    const dataStart = localOffset + 30 + lNameLen + lExtraLen
    const data = buf.subarray(dataStart, dataStart + compSize)
    if (method === 0) entries.push({ name, text: data.toString('utf8') })
    else if (method === 8) entries.push({ name, text: zlib.inflateRawSync(data).toString('utf8') })
    else err(`ZIP の圧縮方式 ${method} は個人情報検査が未対応: ${rel} → ${name}`)
  }
  return entries
}

// ─────────────────────────────────────────────────────────────
// 6-e. リネーム済みの綴りが復活していないか（ADR-0806）
//
//   ADR-0802 は plaing の綴りを凍結していたが、その決定は「文書だけが防御線で、
//   一括置換で壊せる状態にある」と ADR 自身が書いていたとおり自動チェックを持たなかった。
//   ADR-0806 で playing へ全面リネームしたので、今度は逆向きに固定する。
//   pre-commit が npm run verify_docs を必ず実行するので、ここで止めるのが一番確実になる。
//
//   除外は「過去にそう書かれた事実」を記録するものだけ。増やすときは ADR-0806 の
//   Consequences に理由を1行足すこと（allowlist が育つと防御線がまた文書へ戻る）。
// ─────────────────────────────────────────────────────────────
const RETIRED_SPELLINGS = [
  {
    label: 'plaing',
    correct: 'playing',
    adr: 'ADR-0806',
    re: /plaing/i,
    exemptFiles: new Set([
      // 凍結を決めた ADR そのもの。documents/adr/README.md「ファイル名の slug はリネームしない」
      // に従い、ファイル名も本文もそのまま残す
      'documents/adr/0802-freeze-plaing-spelling.md',
      // リネームを決めた ADR。旧綴りを名指しできないと、何を直したのか書けない
      'documents/adr/0806-fix-spellings-instead-of-freezing.md',
      // この検査自身。旧綴りは検出パターンとして書く必要がある
      'src/tools/verify_docs.mjs',
    ]),
    // 公開済みの歴史記録。書き換えると「そのとき何を配ったか」が消える
    exemptPrefixes: ['documents/releasenote/'],
    // 行に含まれていれば見逃す語。
    //   0802-freeze-plaing-… — 上の ADR へのリンク先ファイル名
    //   retired-spelling-ok  — 旧綴りを名指しする必要がある1行だけの明示的な例外の指定。
    //                          用語集の「凍結された綴り」表のように、記録することが目的の行に付ける
    exemptLine: /0802-freeze-plaing-spelling|retired-spelling-ok/,
  },
  {
    label: 'calendar_start_date / calendar_end_date',
    correct: 'calendar_start_time / calendar_end_time',
    adr: 'ADR-0413',
    re: /calendar_(start|end)_date|Calendar(Start|End)Date/,
    exemptFiles: new Set([
      // リネームを決めた ADR。旧キー名を名指しできないと、何を直したのか書けない
      'documents/adr/0413-rename-calendar-date-to-time.md',
      // この検査自身。旧キー名は検出パターンとして書く必要がある
      'src/tools/verify_docs.mjs',
      // 一度きりの変換の実装。旧キー名を知っていないとリネームできない
      'src/server/gkill/api/find/find_query_legacy_json.go',
      'src/client/classes/api/find_query/normalize-legacy-find-kyou-query-json.ts',
      // 変換の試験。旧キー入りの JSON を読ませるのが目的
      'src/server/gkill/api/find/find_query_legacy_json_test.go',
      'src/server/gkill/dao/share_kyou_info/share_kyou_info_schema_migration_test.go',
      'src/client/__tests__/unit/api/normalize-legacy-find-kyou-query-json.test.ts',
    ]),
    // 公開済みの歴史記録。書き換えると「そのとき何を配ったか」が消える
    exemptPrefixes: ['documents/releasenote/'],
    exemptLine: /0413-rename-calendar-date-to-time|retired-spelling-ok/,
  },
]

// 中身の綴りを直せない・直す意味がないもの。バイナリは NUL 判定でも除外するが、
// 拡張子で先に除外して数十MBの読み込みを避ける。
const RETIRED_SPELLING_SKIP_EXT =
  /\.(png|jpe?g|gif|webp|ico|pdf|zip|xlsx|docx|db|jar|so|dll|exe|keystore|jks|woff2?|ttf|mp4|webm)$/i

function checkRetiredSpellings() {
  // 追跡済み + 未追跡だが ignore されていない = リポジトリに入り得るファイルだけを見る
  // （checkPersonalInfo と同じ列挙。生成物やローカル設定で誤検出を出さないため）。
  const out = execSync('git ls-files -z --cached --others --exclude-standard', { cwd: ROOT })
  const files = out.toString('utf8').split('\0').filter(Boolean)
  for (const spell of RETIRED_SPELLINGS) {
    for (const rel of files) {
      if (spell.exemptFiles.has(rel)) continue
      if (spell.exemptPrefixes.some((p) => rel.startsWith(p))) continue
      if (RETIRED_SPELLING_SKIP_EXT.test(rel)) continue
      let buf
      try { buf = fs.readFileSync(abs(rel)) } catch { continue }
      if (buf.includes(0)) continue
      const text = buf.toString('utf8')
      if (!spell.re.test(text)) continue
      normalizeLF(text).split('\n').forEach((line, i) => {
        if (!spell.re.test(line)) return
        if (spell.exemptLine.test(line)) return
        err(`リネーム済みの綴りが復活している: ${rel}:${i + 1} → 「${spell.label}」は`
          + `「${spell.correct}」へリネーム済み（${spell.adr}）`)
      })
    }
  }
}

function checkPersonalInfo() {
  const patterns = [
    [/[A-Za-z]:\\+Users\\+(?![〈<]|(?:user(?:name)?|me|testuser|someone)\b)[A-Za-z0-9]/, 'Windows のユーザープロファイル実パス'],
    [/\/(?:home|Users)\/(?!(?:user|me|testuser|someone)\/|〈|<)[a-z0-9_-]{2,}\//, 'ホームディレクトリの実パス'],
    [/[A-Za-z0-9._%+-]+@(?!example\.)[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}/, 'メールアドレス'],
  ]
  // NG 語の比較は大文字小文字を無視する（小文字で書いた1行が大文字混じりの出現も検出する）。
  // 1行1語・部分一致。語そのものをコミットしないための gitignore 済みローカルファイル。
  const ngWords = exists('verify_docs_personal_ngwords.local.txt')
    ? normalizeLF(readText('verify_docs_personal_ngwords.local.txt')).split('\n')
      .map((w) => w.trim().toLowerCase()).filter(Boolean)
    : []
  // 作業ツリーにも index にも無い（列挙と読み取りの間に消えた等）ものは、そのまま飛ばさず、読めなかったと報告する
  const readTarget = (rel) => {
    try {
      return readPersonalInfoTarget(rel)
    } catch (e) {
      err(`個人情報検査で読めない: ${rel}（作業ツリーにも index にも無い: ${String(e.message).split('\n')[0]}）`)
      return null
    }
  }
  const targets = [...new Set([...docMarkdownFiles(), ...personalInfoScanFiles()])]
  for (const rel of targets) {
    const target = readTarget(rel)
    if (!target) continue
    const { where } = target
    const text = normalizeLF(target.buf.toString('utf8'))
    for (const [re, label] of patterns) {
      const mt = text.match(re)
      if (mt) {
        err(`個人情報の疑い（${label}）: ${where} → 「${mt[0].slice(0, 40)}」` +
          '（$HOME や 〈ユーザー名〉 のプレースホルダに置き換えること）')
      }
    }
    if (ngWords.length !== 0) {
      const lowered = text.toLowerCase()
      for (const w of ngWords) {
        if (lowered.includes(w)) err(`個人情報の疑い（ローカル NG 語）: ${where} に「${w}」`)
      }
    }
  }
  // ZIP コンテナ文書の内部テキスト。パターン検査は全部適用するが、NG 語は4文字以上に限る:
  // 表計算 XML には数値・座標・base64 断片が大量にあり、2〜3文字の短語は偶発一致だらけで
  // 信号にならない（gkill_sample_data を対象外にしたのと同じ判断）。
  const zipNgWords = ngWords.filter((w) => w.length >= 4)
  for (const rel of personalInfoZipFiles()) {
    const target = readTarget(rel)
    if (!target) continue
    for (const entry of readZipTextEntries(target.where, target.buf)) {
      const text = normalizeLF(entry.text)
      const where = `${target.where} 内 ${entry.name}`
      for (const [re, label] of patterns) {
        const mt = text.match(re)
        if (mt) {
          err(`個人情報の疑い（${label}）: ${where} → 「${mt[0].slice(0, 40)}」` +
            '（$HOME や 〈ユーザー名〉 のプレースホルダに置き換えること）')
        }
      }
      if (zipNgWords.length !== 0) {
        const lowered = text.toLowerCase()
        for (const w of zipNgWords) {
          if (lowered.includes(w)) err(`個人情報の疑い（ローカル NG 語）: ${where} に「${w}」`)
        }
      }
    }
  }
}


// ソース内アンカーコメント（規約スキルへの参照）の実在検査。
// コメント内の参照は checkLinks に載らないので、スキルのリネーム・削除で気づかないうちに古びる。
// 高リスクファイルの先頭に「編集前に読む: .claude/skills/<name>/SKILL.md」を置く運用（ADR-0804）。
function checkSkillAnchors() {
  const re = /\.claude\/skills\/[\w-]+\/SKILL\.md/g
  const exts = /\.(go|ts|vue|mjs|kt)$/
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name)
      if (e.isDirectory()) {
        if (DOC_FILENAME_SKIP_DIRS.has(e.name)) continue
        walk(p)
        continue
      }
      if (!exts.test(e.name)) continue
      const text = fs.readFileSync(p, 'utf8')
      for (const mt of text.matchAll(re)) {
        if (!exists(mt[0])) {
          err('ソースのアンカーコメントが指すスキルが実在しない: ' +
            `${path.relative(ROOT, p).split(path.sep).join('/')} → ${mt[0]}`)
        }
      }
    }
  }
  walk(abs('src'))
}

// ─────────────────────────────────────────────────────────────
// 4-f. 境界対応表（documents/reverse/cross-boundary-map.md）
//
//   言語・プロセスをまたぐ呼び出し（TS → HTTP → Go、MCP / Kotlin / CLI → /api、時計 ↔ スマホの
//   Data Layer、Go 本体 ↔ プラグインの stdio、iframe の postMessage）は**文字列だけ**でつながっていて、
//   CodeGraph / Graphify のような呼び出しグラフには見えない。その対応を手書きの表で持ち、ここでコードと
//   照らし合わせて一致を確かめる。表を生成しないのは ADR-0709（ルート情報の生成は却下し、ソーススキャンで一致を確かめる方法を採った）と同じ理由。
//
//   表は `<!-- BOUNDARY-TABLE:<id>:BEGIN -->` 〜 `<!-- BOUNDARY-TABLE:<id>:END -->` で囲む。
//   範囲内の最初の `|` 行が見出し、2行目が区切り、以降がデータ行（`|` で始まらない行は注記）。
//   1列目のバッククォート内の文字列がキー。セルの中に `|` を書かない。
//
//   解析は純粋関数（export して src/tools/__tests__/verify_docs.test.mjs で固定する）、
//   ファイルを読むのは gatherBoundaryFacts / checkCrossBoundaryDoc だけ。
//   コードから読んだ件数が最小値を下回ったら失敗とする（書式が変わって正規表現が何にも一致しなくなったとき、
//   資料側を0件に直して通してしまうのを防ぐ）。
// ─────────────────────────────────────────────────────────────
export const BOUNDARY_DOC = 'documents/reverse/cross-boundary-map.md'
export const BOUNDARY_TABLE_IDS = [
  'web-routes', 'service-worker', 'server-prefix', 'mcp-tools', 'mcp-entities', 'mcp-http',
  'wear-datalayer', 'wear-api', 'cli-api', 'plugin-commands', 'plugin-flags', 'post-message',
  'contracts', 'req-res-files',
]
// web-routes の「他経路」列に書く呼び出し元（この順で空白区切り）
export const OTHER_CALLERS = ['SW', 'MCP', 'CLI', 'Wear', '配信HTML']
export const WEB_ROUTE_COLUMNS = ['パス', 'M', '認証', 'TS（GkillAPI）', '他経路', 'Go ハンドラ', '実装ファイル', '委譲先', 'Go 型', 'TS 型']
// 命名規則（/api/xxx ↔ handle_xxx.go ↔ HandleXxx ↔ xxx() ↔ UsecaseCtx.Xxx ↔ XxxRequest/Response）から外れることを示すマーク
const IRREGULAR_MARK = ' ※'
const TS_NON_WEB = '— 非Web'
const TS_ADDRESS_ONLY = '— アドレスのみ'
const DELEGATE_DIRECT = '直接'
export const ROUTE_ROW_RE = /\{Path:\s*"([^"]+)",\s*Method:\s*"(GET|POST)",\s*Auth:\s*(\w+),\s*Body:\s*(\w+),\s*Handler:\s*g\.(\w+)\}/g
const GKILL_API_TS = 'src/client/classes/api/gkill-api.ts'
const GKILL_SERVER_API_DIR = 'src/server/gkill/api/gkill_server_api'

// ルート表（apiRoutes）の行。並びは表のまま
export function parseRouteTable(src) {
  return [...normalizeLF(src).matchAll(ROUTE_ROW_RE)]
    .map((m) => ({ path: m[1], method: m[2], auth: m[3], body: m[4], handler: m[5] }))
}

// gkill_server_api/*.go の HandleXxx ごとに、定義ファイル・呼ぶ usecase・要求/応答の型を読む。
// 本体の範囲は「行頭の func から次の行頭の func の手前まで」（クロージャは字下げされているので切れない）。
export function parseGoHandlers(files) {
  const out = new Map()
  for (const { name, src } of files) {
    const text = normalizeLF(src)
    const starts = [...text.matchAll(/^func /gm)].map((m) => m.index)
    starts.forEach((start, i) => {
      const body = text.slice(start, i + 1 < starts.length ? starts[i + 1] : text.length)
      const head = body.match(/^func \(g \*GkillServerAPI\) (Handle\w+)\(/)
      if (!head) return
      const usecases = [...new Set([...body.matchAll(/\bg\.UsecaseCtx\.(\w+)\(/g)].map((m) => m[1]))]
      const req = body.match(/\brequest\s*:?=\s*&req_res\.(\w+)\{/)
      const res = body.match(/\bresponse\s*:?=\s*&req_res\.(\w+)\{/)
      out.set(head[1], { file: name, usecases, req: req ? req[1] : null, res: res ? res[1] : null, body })
    })
  }
  return out
}

// gkill-api.ts の GkillAPI クラス（共有ページ用の子クラス GkillAPIForSharedKyou は含めない）から、
// /api アドレスのフィールドと、それを gkill_fetch で呼び出すメソッドを読む。
//   addressByPath: '/api/xxx' → フィールド名のプレフィックス（`xxx_address` の xxx）
//   methodByField: フィールド名のプレフィックス → { name, req, res }
// メンバーの見出しはクラス直下の字下げ（空白8つ）で探す。メソッド本体の中は12以上なので混ざらない。
export function parseGkillApi(src) {
  const text = normalizeLF(src)
  const start = text.indexOf('export class GkillAPI {')
  const end = text.indexOf('export class GkillAPIForSharedKyou')
  const cls = start < 0 ? '' : text.slice(start, end > start ? end : text.length)
  const addressByPath = new Map()
  for (const m of cls.matchAll(/this\.(\w+)_address\s*=\s*"(\/api\/[a-z0-9_]+)"/g)) addressByPath.set(m[2], m[1])
  const methodByField = new Map()
  const headers = [...cls.matchAll(/^ {8}(?:(?:public|private|protected|static|override|async)\s+)*(\w+)\s*\(([^\n]*)$/gm)]
  headers.forEach((h, i) => {
    const body = cls.slice(h.index, i + 1 < headers.length ? headers[i + 1].index : cls.length)
    const fetch = body.match(/gkill_fetch\(this\.(\w+)_address/)
    if (!fetch) return
    const req = h[2].match(/^\s*_?req\s*:\s*(\w+)/)
    const res = h[2].match(/Promise<(\w+)>/)
    methodByField.set(fetch[1], { name: h[1], req: req ? req[1] : null, res: res ? res[1] : null })
  })
  return { addressByPath, methodByField }
}

// 資料から表を1つ切り出す。rows の line は資料の行番号（1始まり）
export function extractBoundaryBlock(doc, id) {
  const text = normalizeLF(doc)
  const beginMarker = `<!-- BOUNDARY-TABLE:${id}:BEGIN -->`
  const endMarker = `<!-- BOUNDARY-TABLE:${id}:END -->`
  const begin = text.indexOf(beginMarker)
  const end = text.indexOf(endMarker)
  if (begin < 0 || end < 0 || end < begin) return null
  const firstLine = text.slice(0, begin).split('\n').length
  const blockText = text.slice(begin, end)
  const rows = []
  let tableLines = 0
  blockText.split('\n').forEach((line, i) => {
    if (!line.startsWith('|')) return
    tableLines++
    if (tableLines <= 2) return // 見出しと区切り
    const cells = line.replace(/^\|/, '').replace(/\|\s*$/, '').split('|').map((c) => c.trim())
    rows.push({ cells, line: firstLine + i })
  })
  return { text: blockText, rows }
}

// セルのバッククォート内の文字列（キー・識別子）
export function cellKeys(cell) {
  return [...(cell ?? '').matchAll(/`([^`]+)`/g)].map((m) => m[1])
}

// 表や注記に出てくる /api パス（バッククォートで囲んだもの）
function apiPathMentions(text) {
  return [...new Set([...text.matchAll(/`(\/api\/[a-z0-9_]+)`/g)].map((m) => m[1]))]
}

// web-routes の1行に書くべきセル（コードから一意に決まる正規形）。委譲先（index 7）は
// usecase を呼ぶハンドラなら正規形、呼ばないなら null（「直接: …」の自由記述を別規則で見る）
export function expectedWebRouteCells(route, facts) {
  const name = route.path.replace(/^\/api\//, '')
  const base = route.handler.replace(/^Handle/, '')
  const handler = facts.handlers.get(route.handler)

  const field = facts.api.addressByPath.get(route.path)
  const method = field === undefined ? undefined : facts.api.methodByField.get(field)
  let ts
  if (field === undefined) ts = TS_NON_WEB
  else if (!method) ts = TS_ADDRESS_ONLY
  else {
    const irregular = method.name !== name || field !== method.name
    ts = `\`${method.name}()\`${irregular ? IRREGULAR_MARK : ''}${field !== method.name ? ` \`${field}_address\`` : ''}`
  }

  const others = OTHER_CALLERS.filter((c) => facts.otherCallers[c]?.has(route.path)).join(' ') || '—'
  const file = handler ? handler.file : '（ハンドラ未検出）'
  const fileCell = file + (file === `handle_${name}.go` ? '' : IRREGULAR_MARK)

  let delegate = null
  if (handler && handler.usecases.length) {
    delegate = handler.usecases.map((u) => `\`UsecaseCtx.${u}\``).join(', ') +
      (handler.usecases.includes(base) ? '' : IRREGULAR_MARK)
  }

  const req = handler ? handler.req : null
  const res = handler ? handler.res : null
  const goTypes = `${req ?? '—'} / ${res ?? '—'}` +
    (req === `${base}Request` && res === `${base}Response` ? '' : IRREGULAR_MARK)
  let tsTypes = '—'
  if (method) tsTypes = method.req === req && method.res === res ? '=' : `${method.req ?? '—'} / ${method.res ?? '—'}`

  return [`\`${route.path}\``, route.method, route.auth, ts, others, `\`${route.handler}\``, fileCell, delegate, goTypes, tsTypes]
}

// 行が欠けているときにエラー文へ載せる、そのまま貼れる1行
function expectedWebRouteRowText(route, facts) {
  const cells = expectedWebRouteCells(route, facts)
  if (cells[3] === TS_ADDRESS_ONLY) cells[3] = `${TS_ADDRESS_ONLY}（使い道を書く）`
  if (cells[7] === null) cells[7] = `${DELEGATE_DIRECT}: （委譲先を書く）`
  return `| ${cells.join(' | ')} |`
}

export function checkWebRouteRows(rows, facts) {
  const out = []
  const at = (row) => `${BOUNDARY_DOC}:${row.line}`
  const routeByPath = new Map(facts.routes.map((r) => [r.path, r]))
  const seen = new Map()
  const docOrder = []
  for (const row of rows) {
    if (row.cells.length !== WEB_ROUTE_COLUMNS.length) {
      out.push(`境界対応表: ${at(row)} web-routes の列数が${row.cells.length}（${WEB_ROUTE_COLUMNS.length}列で書く）`)
      continue
    }
    const path = cellKeys(row.cells[0])[0]
    if (!path) { out.push(`境界対応表: ${at(row)} web-routes の1列目にパスが無い`); continue }
    if (seen.has(path)) { out.push(`境界対応表: ${at(row)} web-routes に ${path} が重複（${seen.get(path)}行目にもある）`); continue }
    seen.set(path, row.line)
    const route = routeByPath.get(path)
    if (!route) { out.push(`境界対応表: ${at(row)} の ${path} はルート表に無い（ルートが消えたかリネームされた）`); continue }
    docOrder.push(path)

    const expected = expectedWebRouteCells(route, facts)
    const handler = facts.handlers.get(route.handler)
    WEB_ROUTE_COLUMNS.forEach((column, i) => {
      const actual = row.cells[i]
      const mismatch = (want) => out.push(`境界対応表: ${at(row)} ${path} の${column}列 → 資料「${actual}」／期待「${want}」`)
      if (i === 7) {
        if (expected[7] !== null) {
          if (actual !== expected[7]) mismatch(expected[7])
          return
        }
        if (!actual.startsWith(DELEGATE_DIRECT) || actual.includes('UsecaseCtx.')) {
          mismatch(`${DELEGATE_DIRECT}: （${route.handler} が直接使うものをバッククォートで書く）`)
          return
        }
        const keys = cellKeys(actual)
        if (keys.length === 0) {
          out.push(`境界対応表: ${at(row)} ${path} の委譲先「${actual}」にバッククォートの文字列が無い（${route.handler} が直接使う DAO や関数を書く）`)
        }
        for (const key of keys) {
          if (!handler || !handler.body.includes(key)) {
            out.push(`境界対応表: ${at(row)} ${path} の委譲先の文字列「${key}」が ${route.handler} の本体に無い`)
          }
        }
        return
      }
      if (i === 3 && expected[3] === TS_ADDRESS_ONLY) {
        if (!actual.startsWith(TS_ADDRESS_ONLY)) mismatch(`${TS_ADDRESS_ONLY}（使い道）`)
        return
      }
      if (actual !== expected[i]) mismatch(expected[i])
    })
  }
  for (const route of facts.routes) {
    if (seen.has(route.path)) continue
    out.push(`境界対応表: ${BOUNDARY_DOC} に ${route.path} の行が無い（ルート表 gkill_server_api_address.go と同じ位置へ1行足すこと）→「${expectedWebRouteRowText(route, facts)}」`)
  }
  const expectedOrder = facts.routes.map((r) => r.path).filter((p) => seen.has(p))
  const firstDiff = docOrder.findIndex((p, i) => p !== expectedOrder[i])
  if (firstDiff >= 0) {
    out.push(`境界対応表: web-routes の並びがルート表と違う（最初のずれ: 資料 ${docOrder[firstDiff]}／ルート表 ${expectedOrder[firstDiff]}）`)
  }
  return out
}

// 資料のキー集合とコードの集合を両方向から比べる（資料側の重複もエラーにする）
export function compareKeySets(label, docKeys, codeKeys, codeWhere) {
  const out = []
  const docSet = new Set()
  for (const k of docKeys) {
    if (docSet.has(k)) out.push(`境界対応表: ${label}: ${k} が重複`)
    docSet.add(k)
  }
  const code = new Set(codeKeys)
  for (const k of [...docSet].sort()) {
    if (!code.has(k)) out.push(`境界対応表: ${label}: 資料にだけある ${k}（${codeWhere} に無い。消えたかリネームされた）`)
  }
  for (const k of [...code].sort()) {
    if (!docSet.has(k)) out.push(`境界対応表: ${label}: 資料に無い ${k}（${codeWhere} にある。表へ1行足すこと）`)
  }
  return out
}

// contracts: 1列目に文字列（バッククォート。複数可）がある行は、置き場所（3列目。パスの末尾）の
// 全ファイルにその文字列があること。文字列の無い取り決め（—）は飛ばす。
export function checkContractRows(rows, resolveSuffix, readFile) {
  const out = []
  for (const row of rows) {
    const literals = cellKeys(row.cells[0])
    if (literals.length === 0) continue
    const places = cellKeys(row.cells[2])
    if (places.length < 2) {
      out.push(`境界対応表: ${BOUNDARY_DOC}:${row.line} 取り決め「${literals[0]}」の置き場所が${places.length}件（文字列で検査する取り決めは境界の両側を書く）`)
    }
    for (const place of places) {
      const hits = resolveSuffix(place)
      if (hits.length !== 1) {
        out.push(`境界対応表: ${BOUNDARY_DOC}:${row.line} 置き場所「${place}」が${hits.length}件のファイルに一致する（一意になるまでパスの末尾を伸ばすこと）`)
        continue
      }
      const text = readFile(hits[0])
      for (const literal of literals) {
        if (!text.includes(literal)) {
          out.push(`境界対応表: ${BOUNDARY_DOC}:${row.line} 取り決めの文字列「${literal}」が ${hits[0]} に無い（片側だけ直すと境界の反対側がエラーも出ずに正しく動かなくなる）`)
        }
      }
    }
  }
  return out
}

// 資料全体の検査（14の表）。facts は gatherBoundaryFacts が組み立てる
export function checkBoundaryDoc(doc, facts) {
  const out = []
  const blocks = {}
  for (const id of BOUNDARY_TABLE_IDS) {
    const block = extractBoundaryBlock(doc, id)
    if (!block) out.push(`境界対応表: ${BOUNDARY_DOC} に <!-- BOUNDARY-TABLE:${id}:BEGIN --> 〜 END の表が無い`)
    else blocks[id] = block
  }
  const col0 = (id) => (blocks[id] ? blocks[id].rows.flatMap((r) => cellKeys(r.cells[0])) : [])
  const routePaths = new Set(facts.routes.map((r) => r.path))

  // /api を呼び出す他の呼び出し元のパスは、どれもルート表にあること（資料と無関係にコード同士で見る）
  for (const caller of OTHER_CALLERS) {
    for (const p of [...(facts.otherCallers[caller] ?? [])].sort()) {
      if (!routePaths.has(p)) out.push(`境界対応表: ${caller} が呼び出す ${p} はルート表に無い（呼び出す側だけ残っている）`)
    }
  }

  if (blocks['web-routes']) out.push(...checkWebRouteRows(blocks['web-routes'].rows, facts))
  if (blocks['service-worker']) {
    out.push(...compareKeySets('service-worker', col0('service-worker').filter((k) => k.startsWith('/api/')),
      facts.otherCallers.SW, 'serviceWorker.ts'))
  }
  if (blocks['server-prefix']) {
    const keys = col0('server-prefix')
    out.push(...compareKeySets('server-prefix', keys, facts.servePrefixes, 'serve.go の PathPrefix / Path'))
    const docSet = new Set(keys)
    for (const p of [...facts.routerPaths].sort()) {
      if (!docSet.has(p)) out.push(`境界対応表: server-prefix: vue-router の ${p} が表に無い（サーバが配信していない画面パスになっていないか確かめること）`)
    }
  }
  if (blocks['mcp-tools']) {
    out.push(...compareKeySets('mcp-tools', col0('mcp-tools'), facts.mcpTools.keys(), 'MCP の server_*.go が載せるツール'))
    for (const row of blocks['mcp-tools'].rows) {
      const tool = cellKeys(row.cells[0])[0]
      const servers = facts.mcpTools.get(tool)
      if (!servers) continue
      const want = ['read', 'write', 'readwrite'].filter((s) => servers.has(s)).join(' ')
      if ((row.cells[1] ?? '') !== want) {
        out.push(`境界対応表: ${BOUNDARY_DOC}:${row.line} ${tool} の載るサーバ → 資料「${row.cells[1] ?? ''}」／期待「${want}」`)
      }
    }
  }
  if (blocks['mcp-tools'] && blocks['mcp-entities'] && blocks['mcp-http']) {
    const mentioned = apiPathMentions(blocks['mcp-tools'].text + blocks['mcp-entities'].text + blocks['mcp-http'].text)
    out.push(...compareKeySets('MCP が呼び出す /api（mcp-tools・mcp-entities・mcp-http の表と注記）', mentioned,
      facts.otherCallers.MCP, 'src/server/gkill/mcp/*.go'))
  }
  if (blocks['mcp-entities']) {
    const docTriples = blocks['mcp-entities'].rows.map((r) => r.cells.slice(0, 3).map((c) => cellKeys(c)[0] ?? '').join(' '))
    out.push(...compareKeySets('mcp-entities', docTriples,
      facts.mcpEntities.map((e) => `${e.dataType} ${e.get} ${e.update}`), 'mcp/constants.go の EntityTargets'))
  }
  if (blocks['mcp-http']) out.push(...compareKeySets('mcp-http', col0('mcp-http'), facts.mcpHttpRoutes, 'mcp/http_transport.go の parseRoute'))
  if (blocks['wear-datalayer']) {
    const keys = col0('wear-datalayer')
    out.push(...compareKeySets('wear-datalayer（時計）', keys, facts.wearWatchPaths, 'watch_app の GkillWearClient.kt'))
    out.push(...compareKeySets('wear-datalayer（スマホ）', keys, facts.wearCompanionPaths, 'phone_companion の WearRequestHandler.kt'))
  }
  if (blocks['wear-api']) {
    out.push(...compareKeySets('wear-api', col0('wear-api'), facts.otherCallers.Wear, 'phone_companion の GkillApiClient.kt'))
    for (const row of blocks['wear-api'].rows) {
      for (const fn of cellKeys(row.cells[1]).map((k) => k.replace(/\(\)$/, ''))) {
        if (!facts.wearApiFunctions.has(fn)) out.push(`境界対応表: ${BOUNDARY_DOC}:${row.line} ${fn} は GkillApiClient.kt に無い`)
      }
    }
  }
  if (blocks['cli-api']) out.push(...compareKeySets('cli-api', col0('cli-api'), facts.otherCallers.CLI, 'src/server/gkill/main/**/*.go'))
  if (blocks['plugin-commands']) {
    const keys = col0('plugin-commands')
    out.push(...compareKeySets('plugin-commands（本体）', keys, facts.pluginHostCommands, 'plugin_repository_impl.go'))
    out.push(...compareKeySets('plugin-commands（SDK）', keys, facts.pluginSdkCommands, 'plugin/sdk/sdk.go の dispatch'))
  }
  if (blocks['plugin-flags']) {
    const keys = col0('plugin-flags').map((k) => k.replace(/^--/, ''))
    out.push(...compareKeySets('plugin-flags（本体）', keys, facts.pluginHostFlags, 'plugin_repository_impl.go / generate_plugin_cache.go / setup_plugin_language.go / setup_plugin_data_folder.go'))
    out.push(...compareKeySets('plugin-flags（SDK）', keys, facts.pluginSdkFlags, 'plugin/sdk/sdk.go の flag 定義'))
  }
  if (blocks['post-message']) {
    out.push(...compareKeySets('post-message', col0('post-message'), facts.postMessageKeys,
      'plugin-html-view.vue / plugin-attachment.ts / plugin-config-dialog.vue / use-plugin-config-dialog.ts'))
  }
  if (blocks.contracts) out.push(...checkContractRows(blocks.contracts.rows, facts.resolveSuffix, facts.readFile))
  if (blocks['req-res-files']) {
    out.push(...compareKeySets('req-res-files', col0('req-res-files'), facts.reqResUnpaired, 'req_res/*.go と classes/api/req_res/*.ts の名前の対'))
  }
  return out
}

// コードから境界の事実を読む。errors は抽出件数が最小値を下回ったもの
export function gatherBoundaryFacts() {
  const errors = []
  const atLeast = (label, n, min, where) => {
    if (n < min) errors.push(`境界対応表: ${where} から${label}を${n}件しか読み取れない（最小${min}。書式が変わったなら verify_docs の正規表現も直すこと）`)
  }
  const goFiles = (dir) => listFiles(dir, (f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .map((f) => ({ name: f, src: readText(`${dir}/${f}`) }))
  const setOf = (texts, re) => new Set(texts.flatMap((t) => [...normalizeLF(t).matchAll(re)].map((m) => m[1])))

  const routes = parseRouteTable(readText(`${GKILL_SERVER_API_DIR}/gkill_server_api_address.go`))
  atLeast('ルート', routes.length, 80, 'gkill_server_api_address.go')
  const serverApiFiles = goFiles(GKILL_SERVER_API_DIR)
  const handlers = parseGoHandlers(serverApiFiles)
  atLeast('ハンドラ', handlers.size, 80, GKILL_SERVER_API_DIR)
  const api = parseGkillApi(readText(GKILL_API_TS))
  atLeast('/api アドレス', api.addressByPath.size, 80, 'gkill-api.ts')

  const quotedApi = /"(\/api\/[a-z0-9_]+)"/g
  const otherCallers = {
    SW: setOf([readText('src/client/serviceWorker.ts')], /['"](\/api\/[a-z0-9_]*[a-z0-9])['"]/g),
    MCP: setOf(goFiles(MCP_DIR).map((f) => f.src), quotedApi),
    CLI: setOf(listFilesRec('src/server/gkill/main', (f) => f.endsWith('.go') && !f.endsWith('_test.go'))
      .map((f) => fs.readFileSync(f, 'utf8')), quotedApi),
    Wear: setOf(listFilesRec('src/wear_os/phone_companion/src/main', (f) => f.endsWith('.kt'))
      .map((f) => fs.readFileSync(f, 'utf8')), /\$serverUrl(\/api\/[a-z0-9_]+)/g),
    配信HTML: setOf(serverApiFiles.map((f) => f.src), /fetch\(\s*['"](\/api\/[a-z0-9_]+)['"]/g),
  }
  atLeast('SW の /api パス', otherCallers.SW.size, 10, 'serviceWorker.ts')
  atLeast('MCP の /api パス', otherCallers.MCP.size, 20, MCP_DIR)
  atLeast('CLI の /api パス', otherCallers.CLI.size, 2, 'src/server/gkill/main')
  atLeast('companion の /api パス', otherCallers.Wear.size, 3, 'phone_companion')
  atLeast('Go が配る HTML の /api パス', otherCallers.配信HTML.size, 1, GKILL_SERVER_API_DIR)

  const addressGo = normalizeLF(readText(`${GKILL_SERVER_API_DIR}/gkill_server_api_address.go`))
  const swConst = (addressGo.match(/const serviceWorkerJSPath\s*=\s*"([^"]+)"/) || [])[1]
  const serveGo = normalizeLF(readText(`${GKILL_SERVER_API_DIR}/serve.go`))
  const servePrefixes = new Set([...serveGo.matchAll(/router\.(?:PathPrefix|Path)\((?:"([^"]+)"|(serviceWorkerJSPath))\)/g)]
    .map((m) => m[1] ?? swConst).filter(Boolean))
  atLeast('配信のプレフィックス', servePrefixes.size, 10, 'serve.go')
  const routerPaths = setOf([readText('src/client/router/index.ts')], /\bpath:\s*'(\/[^']*)'/g)
  atLeast('vue-router の path', routerPaths.size, 5, 'router/index.ts')

  const mcpTools = new Map()
  for (const kind of ['read', 'write', 'readwrite']) {
    for (const tool of mcpServerToolNames(`${MCP_DIR}/server_${kind}.go`)) {
      if (!mcpTools.has(tool)) mcpTools.set(tool, new Set())
      mcpTools.get(tool).add(kind)
    }
  }
  atLeast('MCP ツール', mcpTools.size, 30, `${MCP_DIR}/server_*.go`)
  const mcpEntities = [...normalizeLF(readText(`${MCP_DIR}/constants.go`))
    .matchAll(/\{DataType:\s*"(\w+)",\s*GetEndpoint:\s*"([^"]+)",[^}]*?UpdateEndpoint:\s*"([^"]+)"/g)]
    .map((m) => ({ dataType: m[1], get: m[2], update: m[3] }))
  atLeast('EntityTargets', mcpEntities.length, 10, 'mcp/constants.go')
  const httpTransport = readText(`${MCP_DIR}/http_transport.go`)
  const mcpHttpRoutes = new Set([
    ...setOf([httpTransport], /pathname == "([^"]+)"/g),
    ...setOf([httpTransport], /HasPrefix\(pathname, "([^"]+)"\)/g),
  ])
  atLeast('MCP HTTP の経路', mcpHttpRoutes.size, 5, 'mcp/http_transport.go')

  // 同名ファイルのテスト側（src/test）とビルド生成物は読まない
  const kt = (basename) => listFilesRec('src/wear_os', (f, p) => f === basename &&
    !p.split(path.sep).some((seg) => seg === 'test' || seg === 'build'))
    .map((p) => fs.readFileSync(p, 'utf8'))
  const wearPathRe = /^\s*(?:private |internal )?const val PATH_\w+\s*=\s*"([^"]+)"/gm
  const wearWatchPaths = setOf(kt('GkillWearClient.kt'), wearPathRe)
  const wearCompanionPaths = setOf(kt('WearRequestHandler.kt'), wearPathRe)
  atLeast('時計側の Data Layer パス', wearWatchPaths.size, 5, 'GkillWearClient.kt')
  atLeast('スマホ側の Data Layer パス', wearCompanionPaths.size, 5, 'WearRequestHandler.kt')
  const wearApiFunctions = setOf(kt('GkillApiClient.kt'), /\bfun (\w+)\(/g)

  const pluginImpl = readText('src/server/gkill/dao/reps/plugin_repository_impl.go')
  const sdk = normalizeLF(readText('src/server/gkill/plugin/sdk/sdk.go'))
  const dispatchStart = sdk.indexOf('func dispatch(')
  const dispatchEnd = dispatchStart < 0 ? -1 : sdk.indexOf('\nfunc ', dispatchStart + 1)
  const dispatchBody = dispatchStart < 0 ? '' : sdk.slice(dispatchStart, dispatchEnd < 0 ? sdk.length : dispatchEnd)
  const pluginHostCommands = setOf([pluginImpl], /Command:\s*"(\w+)"/g)
  const pluginSdkCommands = setOf([dispatchBody], /case "(\w+)":/g)
  atLeast('本体が送るプラグインコマンド', pluginHostCommands.size, 5, 'plugin_repository_impl.go')
  atLeast('SDK が受けるプラグインコマンド', pluginSdkCommands.size, 5, 'sdk.go の dispatch')
  const pluginHostFlags = setOf([pluginImpl, readText('src/server/gkill/main/common/generate_plugin_cache.go'), readText('src/server/gkill/main/common/setup_plugin_language.go'), readText('src/server/gkill/main/common/setup_plugin_data_folder.go')], /"--(gkill-[a-z-]+)"/g)
  const pluginSdkFlags = setOf([sdk], /flag\.\w+\("(gkill-[a-z-]+)"/g)
  atLeast('本体が渡すプラグインのフラグ', pluginHostFlags.size, 3, 'plugin_repository_impl.go / generate_plugin_cache.go / setup_plugin_language.go / setup_plugin_data_folder.go')
  atLeast('SDK が受けるフラグ', pluginSdkFlags.size, 3, 'sdk.go')

  const postMessageKeys = setOf([
    'src/client/pages/views/plugin-html-view.vue',
    'src/client/classes/plugin-attachment.ts',
    'src/client/pages/dialogs/plugin-config-dialog.vue',
    'src/client/classes/use-plugin-config-dialog.ts',
  ].map(readText), /\b(gkill_(?:plugin|iframe)_[a-z_]+|gkill_theme|gkill_attachment(?:_request)?)\b/g)
  atLeast('postMessage のキー', postMessageKeys.size, 5, 'plugin-html-view.vue ほか')

  const goReqRes = listFiles('src/server/gkill/api/req_res', (f) => f.endsWith('.go') && !f.endsWith('_test.go'))
  const tsReqRes = listFiles('src/client/classes/api/req_res', (f) => f.endsWith('.ts'))
  const tsSet = new Set(tsReqRes)
  const goSet = new Set(goReqRes)
  const reqResUnpaired = new Set([
    ...goReqRes.filter((f) => !tsSet.has(f.replace(/\.go$/, '.ts').replace(/_/g, '-'))),
    ...tsReqRes.filter((f) => !goSet.has(f.replace(/\.ts$/, '.go').replace(/-/g, '_'))),
  ])

  const trackedFiles = execSync('git ls-files -z --cached --others --exclude-standard', { cwd: ROOT })
    .toString('utf8').split('\0').filter(Boolean)
    // index には残っているが作業ツリーから消したファイル（git rm 前のリネーム・削除）は置き場所に数えない。
    // 数えると、その1件に一致した取り決めの readFile が ENOENT で検査全体を止める。境界対応表は作業ツリーの
    // コードとの一致の確認なので、index のバージョンまで読む個人情報検査（readPersonalInfoTarget）とは扱いを分ける。
    .filter((rel) => exists(rel))
  const resolveSuffix = (suffix) => trackedFiles.filter((rel) => rel === suffix || rel.endsWith('/' + suffix))
  const readFile = (rel) => readText(rel)

  return {
    errors,
    facts: {
      routes, handlers, api, otherCallers, servePrefixes, routerPaths, mcpTools, mcpEntities, mcpHttpRoutes,
      wearWatchPaths, wearCompanionPaths, wearApiFunctions, pluginHostCommands, pluginSdkCommands,
      pluginHostFlags, pluginSdkFlags, postMessageKeys, reqResUnpaired, resolveSuffix, readFile,
    },
  }
}

function checkCrossBoundaryDoc() {
  if (!exists(BOUNDARY_DOC)) { err(`境界対応表: ${BOUNDARY_DOC} が無い`); return }
  const { errors: factErrors, facts } = gatherBoundaryFacts()
  for (const e of factErrors) err(e)
  for (const e of checkBoundaryDoc(readText(BOUNDARY_DOC), facts)) err(e)
}

// ─────────────────────────────────────────────────────────────
// 4-g. reverse 資料の索引の漏れ
//   documents/reverse/ に資料を足したのに README.md（読む順・要約表・依存図）と
//   folder-structure.md のツリーへ載せ忘れると、索引から辿れない資料になる（ADR は checkADR が見ている）。
// ─────────────────────────────────────────────────────────────
export function checkReverseDocIndex(docNames, readme, folderStructure) {
  const out = []
  for (const f of docNames) {
    if (f === 'README.md') continue
    const links = readme.split(`](${f})`).length - 1
    if (links < 2) out.push(`reverse 資料の索引: documents/reverse/README.md の読む順と要約表に ${f} へのリンクが${links}件（2件要る）`)
    if (!readme.includes(`${f}<br/>`)) out.push(`reverse 資料の索引: documents/reverse/README.md の依存図（Mermaid）に ${f} のノードが無い`)
    if (!folderStructure.includes(`── ${f}`)) out.push(`reverse 資料の索引: documents/reverse/folder-structure.md のツリーに ${f} が無い`)
  }
  return out
}

function checkReverseDocIndexFiles() {
  const names = listFiles('documents/reverse', (f) => f.endsWith('.md'))
  for (const e of checkReverseDocIndex(names, normalizeLF(readText('documents/reverse/README.md')),
    normalizeLF(readText('documents/reverse/folder-structure.md')))) err(e)
}

// ─────────────────────────────────────────────────────────────
// 4-h. テストファイルの索引の漏れ
//   テストを足したのに ABOUT_TEST.md のどこにも名前が無いと、仕様書から辿れないテストになる。
//   listTestFiles() が数える種類（Go の _test.go、vitest の .test.ts / .test.mjs、Playwright の .spec.ts、
//   Android / Wear OS の @Test を含む .kt。src/plugins/ の独立モジュールは含まない）の1本ずつについて、
//   それを指す記述がいずれかの ABOUT_TEST.md にあることを見る（どの ABOUT_TEST.md に書くかは問わない）。
//
//   「指す記述」は次の条件で数える。単純な部分文字列で比較していたときは、2つの載せ漏れを見逃した:
//   - 名前の前後が区切られていること。前が英数字・`_`・`.`・`-`、後ろが英数字・`_` なら名前の一部。
//     （`oauth_store_test.go` の中の `store_test.go` を「載っている」としていた）
//   - パス付きの記述（`api/find_word/x_test.go`、`phone_companion/.../X.kt`）はそのファイルに一致すること。
//     リポジトリ相対パスの末尾一致で見る。`...`（`…`）は途中のディレクトリの省略、`{a,b}` は候補、
//     `*` は1階層の中の任意の文字列。`./` / `../` で始まる記述（Markdown リンクの宛先）は
//     ABOUT_TEST.md の場所から解決する。
//   - 同じ名前のテストが別の場所にもあるときは、どれを指すか区別できること。区別できるのは、
//     パス付きの記述が同名のうち1本だけに一致する場合と、名前だけの記述が、同名のうち1本だけを配下に持つ
//     ABOUT_TEST.md にある場合。（basename で重複を除いて比較していたので、同名の1本が載っていれば
//     残りも全部「載っている」になっていた。main_test.go・config_test.go・match_words_test.go・
//     Wear OS の MainActivityTest.kt / StringsParityTest.kt が該当）
//   名前が一意なテストは、名前だけの記述ならどこにあっても数える。
// ─────────────────────────────────────────────────────────────
const escapeRegExp = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
// パス付きの記述として後ろ向きに読み進める文字（ディレクトリ名・区切り・省略・候補・ワイルドカード）
const TEST_REF_PATH_CHAR = /[A-Za-z0-9_.\-/{},*…]/

// text の中で name を指す記述を列挙する。パスが前に付いていれば `dir/.../name` の形で、無ければ name だけを返す
function testFileRefsIn(text, name) {
  const refs = []
  if (!text.includes(name)) return refs
  for (const m of text.matchAll(new RegExp(`${escapeRegExp(name)}(?![A-Za-z0-9_])`, 'g'))) {
    if (m.index > 0 && /[A-Za-z0-9_.-]/.test(text[m.index - 1])) continue
    let start = m.index
    while (start > 0 && TEST_REF_PATH_CHAR.test(text[start - 1])) start--
    const prefix = text.slice(start, m.index)
    refs.push(prefix.endsWith('/') ? prefix + name : name)
  }
  return refs
}

// パス付きの記述を「リポジトリ相対パスの末尾に一致する」正規表現にする。組み立てられなければ null
function testFileRefPattern(ref) {
  const segs = ref.replace(/^\/+/, '').split('/')
  let re = ''
  segs.forEach((seg, i) => {
    if (seg === '...' || seg === '…' || seg === '**') { re += '(?:[^/]+/)*'; return }
    re += seg.replace(/[.+?^$()|[\]\\]/g, '\\$&')
      .replace(/\{([^{}]*)\}/g, (_, alts) => `(?:${alts.split(',').join('|')})`)
      .replace(/\*/g, '[^/]*')
    if (i < segs.length - 1) re += '/'
  })
  try { return new RegExp(`(?:^|/)${re}$`) } catch { return null }
}

// testFiles: リポジトリ相対パス（`/` 区切り）。aboutTests: [{ path: ABOUT_TEST.md のリポジトリ相対パス, text }]
export function checkTestFileCoverage(testFiles, aboutTests) {
  const out = []
  const byName = new Map()
  for (const f of [...new Set(testFiles)].sort()) {
    const name = path.posix.basename(f)
    if (!byName.has(name)) byName.set(name, [])
    byName.get(name).push(f)
  }
  for (const [name, same] of byName) {
    const covered = new Set()
    for (const about of aboutTests) {
      const aboutDir = path.posix.dirname(about.path)
      for (const ref of testFileRefsIn(about.text, name)) {
        let hits
        if (ref === name) {
          hits = same.length === 1 ? same : same.filter((f) => aboutDir === '.' || f.startsWith(aboutDir + '/'))
        } else {
          const resolved = /^\.\.?\//.test(ref) ? path.posix.normalize(path.posix.join(aboutDir, ref)) : ref
          const re = testFileRefPattern(resolved)
          hits = re ? same.filter((f) => re.test(f)) : []
        }
        if (hits.length === 1) covered.add(hits[0])
      }
    }
    for (const f of same) {
      if (covered.has(f)) continue
      out.push(same.length === 1
        ? `テストの索引: ${f} がどの ABOUT_TEST.md にも載っていない`
        : `テストの索引: ${f} を指す記述がどの ABOUT_TEST.md にも無い（同名のテストが${same.length}本ある。` +
          `\`親ディレクトリ/${name}\` のようにパスで書くか、このファイルだけを配下に持つ ABOUT_TEST.md に書く）`)
    }
  }
  return out.sort()
}

function checkTestFileCoverageFiles() {
  const rel = (p) => path.relative(ROOT, p).split(path.sep).join('/')
  const testFiles = Object.values(listTestFiles()).flat().map(rel)
  const aboutTests = listFilesRec('src', (f) => f === 'ABOUT_TEST.md')
    .map((p) => ({ path: rel(p), text: fs.readFileSync(p, 'utf8') }))
  if (aboutTests.length === 0) { err('テストの索引: src/ 配下に ABOUT_TEST.md が1つも無い'); return }
  for (const e of checkTestFileCoverage(testFiles, aboutTests)) err(e)
}

// ─────────────────────────────────────────────────────────────
// 4-i. src/server/ABOUT_TEST.md の分類表の和
//   「| カテゴリ | テストファイル数 | 内容 |」の表の N を足した数が「**合計 N ファイル**」と一致すること。
//   合計行は件数検査（goTestFiles）が見ているが、行の側は誰も足していなかったので
//   「1行だけ古いまま合計だけ直す」が通ってしまっていた。
//   表の範囲はヘッダ行から合計行の手前まで（後ろの表に数字の列があっても混ぜない）。
// ─────────────────────────────────────────────────────────────
export function checkServerAboutTestCategorySum(text) {
  const out = []
  const start = text.search(/^\|\s*カテゴリ\s*\|/m)
  const total = text.match(/^\*\*合計 (\d+) ファイル\*\*/m)
  if (start < 0) out.push('src/server/ABOUT_TEST.md: 分類表のヘッダ行「| カテゴリ | … |」が無い')
  if (!total) out.push('src/server/ABOUT_TEST.md: 「**合計 N ファイル**」の行が無い')
  if (out.length) return out
  const rows = [...text.slice(start, total.index).matchAll(/^\|\s*([^|]+?)\s*\|\s*(\d+)\s*\|/gm)]
  if (rows.length === 0) { out.push('src/server/ABOUT_TEST.md: 分類表の行「| 名前 | N | … |」が1行も読めない'); return out }
  const sum = rows.reduce((s, r) => s + Number(r[2]), 0)
  if (sum !== Number(total[1])) {
    out.push(`src/server/ABOUT_TEST.md: 分類表の和 ${sum}（${rows.length}行）が「**合計 ${total[1]} ファイル**」と合わない`)
  }
  return out
}

function checkServerAboutTestCategorySumFiles() {
  const rel = 'src/server/ABOUT_TEST.md'
  if (!exists(rel)) { err(`${rel} が無い`); return }
  for (const e of checkServerAboutTestCategorySum(readText(rel))) err(e)
}

// ─────────────────────────────────────────────────────────────
// メイン
// ─────────────────────────────────────────────────────────────
// 件数検査が資料に要求する語句（重複除去）。コミット時の形の検査が「コード由来の件数」を免除するのに使う
export function countPhrases(m) {
  return [...new Set(buildCountAssertions(m).map((a) => a.phrase))]
}

function main() {
  const m = computeMetrics()

  if (process.argv.includes('--list')) {
    console.log('実測メトリクス:')
    console.log(JSON.stringify(m, null, 2))
    return
  }

  if (process.argv.includes('--count-phrases')) {
    console.log(JSON.stringify({ phrases: countPhrases(m) }))
    return
  }

  // 構造パリティ（翻訳同期の指針）は明示実行のみ。通常/CIはクリーンに保つ。
  if (process.argv.includes('--parity')) {
    checkManualParity(true)
    return
  }

  checkCounts(m)
  checkLinks()
  checkPaths()
  checkDocFilenames()
  checkReverseDocIndexFiles()
  checkTestFileCoverageFiles()
  checkServerAboutTestCategorySumFiles()
  checkCrossBoundaryDoc()
  checkADR()
  checkADRBands()
  checkSkills()
  checkAgentEntrypoints()
  checkADRSources()
  checkPersonalInfo()
  checkRetiredSpellings()
  checkSkillAnchors()
  checkMermaid()
  checkManuals()
  checkManualTerminology()
  checkManualHelpPages()

  // 警告とエラーは stderr へ。stdout に出すと、成功時の出力だけを捨てる
  // パイプラインや stdout/stderr を分けている CI で失敗理由が消える
  // （src/tools の他のCLIは元から console.error を使っている）。
  if (warnings.length) {
    console.warn(`\n⚠️  警告 ${warnings.length}件:`)
    for (const w of warnings) console.warn('  - ' + w)
  }
  if (errors.length) {
    console.error(`\n❌ エラー ${errors.length}件:`)
    for (const e of errors) console.error('  - ' + e)
    console.error(`\n実測メトリクス: handlers=${m.handlers} reqRes=${m.reqRes} views=${m.views} dialogs=${m.dialogs} pages=${m.pages} endpoints=${m.endpoints} i18nKeys=${m.i18nKeys} total=${m.componentTotal}`)
    process.exit(1)
  }
  console.log(`✅ docs 検証OK（handlers=${m.handlers} reqRes=${m.reqRes} views=${m.views} dialogs=${m.dialogs} pages=${m.pages} endpoints=${m.endpoints} i18nKeys=${m.i18nKeys} total=${m.componentTotal}${warnings.length ? `, 警告${warnings.length}件` : ''}）`)
}

// スクリプトとして起動されたときだけ検証を実行する。解析の純粋関数（countComposedToolNames 等）を
// テストが import できるようにするため（import しただけで検証が実行されて exit すると vitest が失敗する）。
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main()
}
