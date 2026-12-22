// リリース工程の「書く側」のテスト。
//
// attestation.test.mjs は記録の評価とゲート（読む側）を固定している。ここは
//   - run_test_suite.mjs が「どのときだけ記録するか」（失敗・CI・絞り込み引数では記録しない）
//   - put_version_info.mjs が version.json に何を書くか（tree_hash・git が無いときの unknown）
//   - verify_release_artifacts.mjs の成果物一覧・7za 一覧の読み方・debug 署名判定・apksigner 探索
// を固定する。どれも誤った状態になってもビルドは通り、気づかないうちにゲートの検査が弱くなる種類の変更なので自動チェックする。
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUITES, decideRecording, parseServerTreeHash } from '../run_test_suite.mjs'
import { buildVersionInfo, formatBuildTime } from '../put_version_info.mjs'
import {
  REQUIRED_SAMPLE_ENTRIES,
  certificateFingerprintLine,
  expectedArtifacts,
  findApksigner,
  isDebugSigned,
  missingSampleEntries,
  parse7zaListingPaths,
  requiredPluginZipEntries,
} from '../verify_release_artifacts.mjs'
import { listPluginSources, releaseArtifactNames, windowsGoBuildEnv } from '../build_windows_installer.mjs'
import { testServerBuildEnv } from '../test_server_bin.mjs'
import { APK_TARGETS, androidVersionCode } from '../build_mobile.mjs'
import { apkCopyPlan, binaryZipPlan, sampleDataZipName } from '../package_release.mjs'
import { gradlewInvocation } from '../gradle_wrapper.mjs'
import { releaseAttestationName } from '../attestation.mjs'

describe('run_test_suite: 記録の条件', () => {
  const allowed = SUITES.test_server.allowed

  test('成功・非CI・許可された引数だけなら記録する', () => {
    expect(decideRecording({ status: 0, signal: null, ci: false, args: [], allowed })).toEqual({ record: true })
    expect(decideRecording({ status: 0, signal: null, ci: false, args: ['-p', '2'], allowed })).toEqual({ record: true })
  })

  test('失敗したスイートは記録しない（exit 非0・シグナル中断）', () => {
    expect(decideRecording({ status: 1, signal: null, ci: false, args: [], allowed }).record).toBe(false)
    expect(decideRecording({ status: null, signal: 'SIGTERM', ci: false, args: [], allowed }).record).toBe(false)
  })

  test('CI 環境では記録しない（CI の記録は誰も読まない）', () => {
    const decision = decideRecording({ status: 0, signal: null, ci: true, args: [], allowed })
    expect(decision.record).toBe(false)
    expect(decision.reason).toContain('CI')
  })

  test('絞り込み引数（-run / spec 名）は全件通ったと言えないので記録しない', () => {
    const decision = decideRecording({ status: 0, signal: null, ci: false, args: ['-run', 'TestFoo'], allowed })
    expect(decision.record).toBe(false)
    expect(decision.reason).toContain('-run')
    expect(decideRecording({ status: 0, signal: null, ci: false, args: ['foo.spec.ts'], allowed: SUITES.test_client_e2e.allowed }).record).toBe(false)
  })

  test('引数が検査内容を置き換えるスイート（verify_docs 等）は引数が1つでもあれば記録しない', () => {
    for (const suite of ['verify_docs', 'test_plugins', 'test_android', 'test_wear_os']) {
      expect(decideRecording({ status: 0, signal: null, ci: false, args: ['--list'], allowed: SUITES[suite].allowed }).record, suite).toBe(false)
    }
  })

  test('gkill_server version の出力から tree の行だけを読む', () => {
    const stdout = ['gkill_server:\t1.1.9-dev', 'build_time:\t2026-09-16 07:00:00 +0900 JST', 'hash:\t\tabcdef0', 'tree:\t\t0123456789abcdef', ''].join('\n')
    expect(parseServerTreeHash(stdout)).toBe('0123456789abcdef')
    expect(parseServerTreeHash('gkill_server:\t1.1.9-dev\n')).toBeNull()
    expect(parseServerTreeHash('')).toBeNull()
    expect(parseServerTreeHash(undefined)).toBeNull()
  })
})

describe('put_version_info: version.json の中身', () => {
  test('build_time はローカル時刻＋タイムゾーンの ISO 形式', () => {
    const formatted = formatBuildTime(new Date(2026, 2, 19, 10, 30, 0))
    expect(formatted).toMatch(/^2026-03-19T10:30:00[+-]\d{2}:\d{2}$/)
  })

  test('git から HEAD と作業ツリーの tree hash をコピーする', () => {
    const info = buildVersionInfo({
      version: '1.2.3',
      now: new Date(2026, 0, 2, 3, 4, 5),
      readHead: () => 'a'.repeat(40),
      readWorkingTree: () => 'b'.repeat(40),
    })
    expect(info).toEqual({
      commit_hash: 'a'.repeat(40),
      build_time: formatBuildTime(new Date(2026, 0, 2, 3, 4, 5)),
      version: '1.2.3',
      tree_hash: 'b'.repeat(40),
    })
  })

  test('git が読めなければ環境変数の SHA か unknown で埋めてビルドを止めない', () => {
    const warnings = []
    const info = buildVersionInfo({
      version: undefined,
      env: { GITHUB_SHA: 'c'.repeat(40) },
      readHead: () => { throw new Error('not a git repository') },
      readWorkingTree: () => { throw new Error('not a git repository') },
      warn: (message) => warnings.push(message),
    })
    expect(info.commit_hash).toBe('c'.repeat(40))
    expect(info.tree_hash).toBe('unknown')
    expect(info.version).toBe('unknown')
    expect(warnings).toHaveLength(1)
    expect(warnings[0]).toContain('tree_hash')

    const noEnv = buildVersionInfo({ version: '1.0.0', env: {}, readHead: () => { throw new Error('x') }, readWorkingTree: () => 'd'.repeat(40) })
    expect(noEnv.commit_hash).toBe('unknown')
    expect(noEnv.tree_hash).toBe('d'.repeat(40))
  })
})

describe('verify_release_artifacts: 判定', () => {
  test('成果物はゲートの記録 + Go 6種 + APK 3本 + サンプルデータ + インストーラーと同梱プラグインの 13 件', () => {
    const names = expectedArtifacts('1.2.3')
    expect(names).toHaveLength(13)
    // デスクトップ版 gkill.exe は廃止した（ADR-1008）。配布物に戻らないこと
    expect(names).not.toContain('windows_amd64_gkill_1.2.3.zip')
    expect(names[0]).toBe('RELEASE_ATTESTATION_1.2.3.json')
    expect(names.filter((name) => name.endsWith('.apk'))).toEqual(['gkill_1.2.3.apk', 'gkill_wear_companion_1.2.3.apk', 'gkill_wear_watch_1.2.3.apk'])
    expect(names).toContain('gkill_sample_data_1.2.3.zip')
    // ADR-0904: インストーラーとプラグインも SHA256SUMS と欠けの検査に載る
    expect(names).toContain('gkill_setup_1.2.3.exe')
    expect(names).toContain('windows_amd64_gkill_plugins_1.2.3.zip')
    expect(new Set(names).size).toBe(names.length)
  })

  test('同梱プラグインの zip は src/plugins/gkill_plugin_* の全モジュールの exe と manifest.json を要求し、1本でも欠けたら失敗する', () => {
    const plugins = listPluginSources()
    const required = requiredPluginZipEntries()
    expect(plugins.length).toBeGreaterThan(0)
    expect(required).toHaveLength(plugins.length * 2)
    for (const plugin of plugins) {
      expect(required).toContain(`plugins/${plugin.name}/${plugin.executable}.exe`)
      expect(required).toContain(`plugins/${plugin.name}/manifest.json`)
    }
    // 見本（examples/）は配らない
    expect(required.some((entry) => entry.includes('example'))).toBe(false)

    const complete = new Set(['plugins', ...required])
    expect(missingSampleEntries(complete, required)).toEqual([])
    const dropped = required[0]
    complete.delete(dropped)
    expect(missingSampleEntries(complete, required)).toEqual([dropped])
  })

  test('7za -slt の一覧から Path 行だけを取り出し、区切りを / に揃える', () => {
    const listing = [
      '7-Zip (a) 23.01',
      '',
      'Path = gkill_sample_data\\README.txt',
      'Size = 10',
      'Path = gkill_sample_data/configs/account.db',
      'Attributes = A',
      '',
    ].join('\n')
    const paths = parse7zaListingPaths(listing)
    expect([...paths]).toEqual(['gkill_sample_data/README.txt', 'gkill_sample_data/configs/account.db'])
  })

  test('必須エントリの欠けを列挙する', () => {
    const complete = new Set(REQUIRED_SAMPLE_ENTRIES)
    expect(missingSampleEntries(complete)).toEqual([])
    complete.delete('gkill_sample_data/gkill_server.exe')
    expect(missingSampleEntries(complete)).toEqual(['gkill_sample_data/gkill_server.exe'])
    expect(REQUIRED_SAMPLE_ENTRIES).toContain('gkill_sample_data/LAUNCH_GKILL_SAMPLE_DATA.bat')
  })

  test('サンプルデータのバッチは BOM なしの UTF-8 で、日本語は UTF-8 で始めた別の cmd が表示する :message_ の節にだけ置く', () => {
    // CP932 で書くと、日本語以外の Windows（コンソールが CP437 など）で日本語が化ける。BOM を付けると1行目の @echo off が実行できなくなる。
    // 日本語版 Windows で始めた cmd は、途中で chcp 65001 にしても以降の UTF-8 の行を読み違える（行の途中から実行する）ので、
    // ダブルクリックで動く cmd が通る行は ASCII だけにし、日本語は末尾の :message_<名前> の節を :show で別の cmd に表示させる
    const resources = fileURLToPath(new URL('../../../resources', import.meta.url))
    const bats = REQUIRED_SAMPLE_ENTRIES.filter((entry) => entry.endsWith('.bat'))
    expect(bats).toHaveLength(3)
    for (const entry of bats) {
      const bytes = fs.readFileSync(path.join(resources, entry))
      expect(bytes.subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf])), entry).toBe(false)
      const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
      const lines = text.split('\r\n')
      expect(lines[0], entry).toBe('@echo off')
      const dispatch = lines.indexOf('if defined GKILL_SAMPLE_DATA_MESSAGE goto :message_%GKILL_SAMPLE_DATA_MESSAGE%')
      const chcp = lines.findIndex((line) => /^chcp 65001\b/.test(line))
      const firstMessage = lines.findIndex((line) => line.startsWith(':message_'))
      expect(dispatch, entry).toBeGreaterThan(0)
      expect(chcp, entry).toBeGreaterThan(dispatch)
      expect(firstMessage, entry).toBeGreaterThan(chcp)
      lines.forEach((line, i) => {
        if (/[^\x00-\x7f]/.test(line)) expect(i, `${entry}: ${line}`).toBeGreaterThan(firstMessage)
      })
      const shown = [...text.matchAll(/call :show (\w+)/g)].map((m) => m[1])
      expect(shown.length, entry).toBeGreaterThan(0)
      for (const name of shown) expect(lines, `${entry}: :message_${name}`).toContain(`:message_${name}`)
    }
  })

  test('debug 証明書で署名された APK を見分け、フィンガープリントの行を取り出す', () => {
    const debugOut = 'Signer #1 certificate DN: CN=Android Debug, O=Android, C=US\nSigner #1 certificate SHA-256 digest: 00aa\n'
    const releaseOut = 'Signer #1 certificate DN: CN=gkill\nSigner #1 certificate SHA-256 digest: 11bb\n'
    expect(isDebugSigned(debugOut)).toBe(true)
    expect(isDebugSigned(releaseOut)).toBe(false)
    expect(certificateFingerprintLine(releaseOut)).toBe('Signer #1 certificate SHA-256 digest: 11bb')
    expect(certificateFingerprintLine('no certs')).toBeNull()
  })

  test('package_release が作る zip・APK・サンプルデータの名前は、ゲートの記録とインストーラーの2つを除いた成果物一覧とちょうど一致する', () => {
    const version = '1.2.3'
    const produced = [
      ...binaryZipPlan(version).map((entry) => entry.zip),
      ...apkCopyPlan(version).map((entry) => entry.to),
      sampleDataZipName(version),
    ]
    const others = [releaseAttestationName(version), releaseArtifactNames(version).installer, releaseArtifactNames(version).pluginsZip]
    expect([...produced, ...others].sort()).toEqual([...expectedArtifacts(version)].sort())
  })

  test('package_release がコピーする APK の元は、build_mobile が release/ の下に置く場所と同じ', () => {
    const placed = Object.values(APK_TARGETS).map((target) => target.release.replaceAll('\\', '/')).sort()
    expect(apkCopyPlan('1.2.3').map((entry) => entry.from).sort()).toEqual(placed)
  })

  test('apksigner は SDK の build-tools の最新版から探し、無ければ null', () => {
    const sdk = fs.mkdtempSync(path.join(os.tmpdir(), 'gkill-sdk-test-'))
    try {
      expect(findApksigner({})).toBeNull()
      expect(findApksigner({ ANDROID_HOME: sdk })).toBeNull()
      fs.mkdirSync(path.join(sdk, 'build-tools', '34.0.0'), { recursive: true })
      fs.mkdirSync(path.join(sdk, 'build-tools', '35.0.1'), { recursive: true })
      fs.writeFileSync(path.join(sdk, 'build-tools', '34.0.0', 'apksigner.bat'), '')
      fs.writeFileSync(path.join(sdk, 'build-tools', '35.0.1', 'apksigner'), '')
      expect(findApksigner({ ANDROID_HOME: sdk })).toBe(path.join(sdk, 'build-tools', '35.0.1', 'apksigner'))
      expect(findApksigner({ ANDROID_SDK_ROOT: sdk })).toBe(path.join(sdk, 'build-tools', '35.0.1', 'apksigner'))
    } finally {
      fs.rmSync(sdk, { recursive: true, force: true })
    }
  })
})

describe('build_mobile / gradle_wrapper: APK のビルド', () => {
  test('versionCode は major*10000+minor*100+patch で、-dev などのサフィックスは捨てる', () => {
    expect(androidVersionCode('1.1.12')).toBe(10112)
    expect(androidVersionCode('1.1.12-dev')).toBe(10112)
    expect(androidVersionCode('2.0')).toBe(20000)
    expect(() => androidVersionCode('dev')).toThrow()
  })

  test('Gradle ラッパーは絶対パスで呼ぶ（Windows は cmd 経由の gradlew.bat。パスなしの名前だとカレントを探さない環境で失敗する）', () => {
    const projectDir = path.join(os.tmpdir(), 'gkill-gradle-test')
    const windows = gradlewInvocation(projectDir, ['assembleRelease'], 'win32', { ComSpec: 'C:\Windows\system32\cmd.exe' })
    expect(windows.command).toBe('C:\Windows\system32\cmd.exe')
    expect(windows.args).toEqual(['/d', '/s', '/c', path.join(projectDir, 'gradlew.bat'), 'assembleRelease'])
    const linux = gradlewInvocation(projectDir, ['test'], 'linux', {})
    expect(linux.command).toBe(path.join(projectDir, 'gradlew'))
    expect(linux.args).toEqual(['test'])
  })
})

// 配布物の amd64 は GOAMD64=v3 でビルドする（ADR-0906）。どこか1か所でも抜けると、その配布物だけ遅い命令のまま出て、
// エラーにもならないので自動チェックする。arm / arm64 には付けない（GOAMD64 は amd64 にしか効かない）
describe('GOAMD64=v3 で amd64 をビルドする', () => {
  const pkg = JSON.parse(fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..', 'package.json'), 'utf8'))
  const goBuildScripts = Object.entries(pkg.scripts).filter(([, command]) => /\bgo build\b/.test(command))

  it('package.json の amd64 の go build には全部 GOAMD64=v3 が付いている', () => {
    const amd64 = goBuildScripts.filter(([, command]) => /GOARCH=amd64/.test(command))
    expect(amd64.map(([name]) => name).sort()).toEqual(['build_linux_amd64', 'build_windows_amd64'])
    for (const [name, command] of amd64) {
      expect(command, name).toMatch(/GOARCH=amd64 GOAMD64=v3 go build/)
    }
  })

  it('amd64 以外の go build には GOAMD64 を付けない', () => {
    for (const [name, command] of goBuildScripts.filter(([, command]) => !/GOARCH=amd64/.test(command))) {
      expect(command, name).not.toMatch(/GOAMD64/)
    }
  })

  it('インストーラーの exe も GOAMD64=v3 でビルドする', () => {
    expect(windowsGoBuildEnv({ PATH: 'x' })).toEqual({ PATH: 'x', CGO_ENABLED: '0', GOOS: 'windows', GOARCH: 'amd64', GOAMD64: 'v3' })
  })

  it('テスト用の exe は amd64 の PC でだけ GOAMD64=v3 にし、利用者の指定があればそれを使う', () => {
    expect(testServerBuildEnv('x64', { PATH: 'x' })).toEqual({ PATH: 'x', GOAMD64: 'v3' })
    expect(testServerBuildEnv('arm64', { PATH: 'x' })).toEqual({ PATH: 'x' })
    expect(testServerBuildEnv('x64', { GOAMD64: 'v1' })).toEqual({ GOAMD64: 'v1' })
  })
})
