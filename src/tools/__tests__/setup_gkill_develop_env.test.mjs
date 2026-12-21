// 開発ツールの導入スクリプト（setup_gkill_develop_env.sh / .mjs）の検査。
// 以前は、足りないものがあっても「Setup complete!」と出て正常終了していた。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { ANDROID_SERVER_TARGETS, ndkClang } from '../build_mobile.mjs'
import {
  collectChecks, compileSdkVersion, exitCodeFor, formatChecks, goModVersion, missingSigningKeys, parseJavaVersion, versionAtLeast,
} from '../setup_gkill_develop_env.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const read = (file) => fs.readFileSync(path.join(ROOT, file), 'utf8')
const setupScript = read('src/tools/setup_gkill_develop_env.sh')

const SIGNING_PROPERTIES = [
  'GKILL_RELEASE_KEYSTORE=/keys/test.jks', 'GKILL_RELEASE_KEYSTORE_PASSWORD=himitsu',
  'GKILL_RELEASE_KEY_ALIAS=test', 'GKILL_RELEASE_KEY_PASSWORD=himitsu',
].join('\n')

/** 全部そろっている環境。テストごとに1か所だけ欠けさせる */
function completeProbe(overrides = {}) {
  const ndkFiles = Object.values(ANDROID_SERVER_TARGETS).map((target) => ndkClang('/ndk', target.clang))
  const outputs = {
    go: 'go1.26.12\n', git: 'git version 2.43.0', java: 'openjdk version "17.0.10"', '7za': '7-Zip', which: '/go/bin/rsrc\n',
  }
  return {
    env: { ANDROID_HOME: '/sdk', NDK: '/ndk' },
    nodeVersion: '24.1.0',
    outputs,
    run(command) { return this.outputs[command] ?? null },
    exists: (file) => ['/sdk', ...ndkFiles].includes(file),
    listDir: () => ['android-36', 'android-37.0'],
    readFile: read,
    apksigner: '/sdk/build-tools/36.0.0/apksigner',
    iscc: '/mnt/c/ISCC.exe',
    gradleProperties: SIGNING_PROPERTIES,
    ...overrides,
  }
}

const failed = (probe) => collectChecks(probe).filter((check) => !check.ok).map((check) => check.name)

describe('バージョンの読み取りと比較', () => {
  test('桁数の違いを数として比べ、読み取れないものは満たさない', () => {
    expect(versionAtLeast('1.26.12', '1.26.3')).toBe(true)
    expect(versionAtLeast('1.25.8', '1.26.12')).toBe(false)
    expect(versionAtLeast('24', '20.19.0')).toBe(true)
    expect(versionAtLeast('20.19', '20.19.0')).toBe(true)
    expect(versionAtLeast('', '17')).toBe(false)
    expect(versionAtLeast(null, '17')).toBe(false)
  })

  test('java の新旧の書き方', () => {
    expect(parseJavaVersion('openjdk version "17.0.10" 2024-01-16')).toBe('17.0.10')
    expect(parseJavaVersion('openjdk version "21" 2023-09-19')).toBe('21')
    expect(parseJavaVersion('java version "1.8.0_201"')).toBe('8.0')
    expect(parseJavaVersion('')).toBeNull()
  })
})

describe('不足の判定', () => {
  test('全部そろっていれば成功', () => {
    const checks = collectChecks(completeProbe())
    expect(checks.filter((check) => !check.ok)).toEqual([])
    expect(exitCodeFor(checks)).toBe(0)
    expect(formatChecks(checks)).toContain('そろっています')
  })

  test.each([
    ['go', /^Go /], ['git', /^Git/], ['java', /^JDK/], ['7za', /^7za/], ['which', /^rsrc/],
  ])('%s が無ければ失敗', (command, name) => {
    const probe = completeProbe()
    delete probe.outputs[command]
    const checks = collectChecks(probe)
    expect(checks.filter((check) => !check.ok).map((check) => check.name)).toEqual([expect.stringMatching(name)])
    expect(exitCodeFor(checks)).toBe(1)
    expect(formatChecks(checks)).toMatch(/\[不足\][^\n]*\n\s+直し方: /)
  })

  test('JDK 11 では足りない（以前の default-jdk で入ったもの）', () => {
    const probe = completeProbe()
    probe.outputs.java = 'openjdk version "11.0.22"'
    expect(failed(probe)).toEqual([expect.stringMatching(/^JDK 17/)])
  })

  test('環境変数があっても、実物が無ければ失敗', () => {
    expect(failed(completeProbe({ exists: () => false, listDir: () => [], apksigner: null }))).toEqual([
      expect.stringMatching(/^Android SDK（/), expect.stringMatching(/^Android SDK Platform 37/),
      expect.stringMatching(/^Android SDK Build-Tools/), expect.stringMatching(/^Android NDK/),
    ])
  })

  test('Inno Setup と署名鍵の不足は注意だけで、失敗にしない', () => {
    const checks = collectChecks(completeProbe({ iscc: null, gradleProperties: '' }))
    expect(checks.filter((check) => !check.ok)).toHaveLength(2)
    expect(exitCodeFor(checks)).toBe(0)
    expect(formatChecks(checks)).toContain('[注意]')
  })

  test('署名鍵は名前だけを出し、値を出さない', () => {
    const properties = SIGNING_PROPERTIES.replace(/GKILL_RELEASE_KEY_ALIAS=.*/, 'GKILL_RELEASE_KEY_ALIAS=')
    expect(missingSigningKeys({}, properties)).toEqual(['GKILL_RELEASE_KEY_ALIAS'])
    expect(missingSigningKeys({ GKILL_RELEASE_KEY_ALIAS: 'test' }, properties)).toEqual([])
    expect(formatChecks(collectChecks(completeProbe({ gradleProperties: properties })))).not.toContain('himitsu')
  })
})

describe('導入スクリプトとビルド設定の一致', () => {
  test('go.mod から Go のバージョンを読める', () => {
    expect(goModVersion(read('src/server/go.mod'))).toMatch(/^\d+\.\d+\.\d+$/)
    expect(goModVersion('module x\r\ngo 1.26.12\r\n')).toBe('1.26.12')
  })

  // compileSdk だけを上げると、導入スクリプトが古い platform を入れ続ける
  test.each([
    'src/android/app/build.gradle.kts', 'src/wear_os/phone_companion/build.gradle.kts', 'src/wear_os/watch_app/build.gradle.kts',
  ])('入れる platform は %s の compileSdk と同じ', (file) => {
    expect(setupScript).toContain(`ANDROID_PLATFORM='platforms;android-${compileSdkVersion(read(file))}.0'`)
  })

  test('Node.js は CI と同じ系列', () => {
    const major = setupScript.match(/^NODE_MAJOR=(\d+)$/m)?.[1]
    expect(read('.github/workflows/ci.yml')).toMatch(new RegExp(`node-version: ['"]?${major}\\b`))
  })

  test('Android SDK の利用規約に自動で同意しない', () => {
    expect(setupScript).not.toMatch(/\byes\b|--licenses|accept.*license/i)
    // 今の sdkmanager は聞かずに同意済みとして入れるので、ダウンロードより前に自分で聞く
    const android = setupScript.slice(setupScript.indexOf('\nsetup_android() {'))
    expect(android.indexOf('confirm_android_terms || return 1')).toBeGreaterThan(-1)
    expect(android.indexOf('confirm_android_terms || return 1')).toBeLessThan(android.indexOf('download "'))
    expect(setupScript).toMatch(/read -r -p [^\n]*< \/dev\/tty/)
  })

  // setup_android は「||」付きで呼ばれるので set -e が効かず、書き忘れると合わないファイルを使い続ける
  test('チェックサムが合わなければ、Android の道具を入れずに止まる', () => {
    expect(setupScript).toMatch(/sha1sum -c -\) \|\| return 1/)
  })

  test('ツールを入れるたびに PATH を読み直す（読み直さないと、入れた直後の検査で不足になる）', () => {
    const main = setupScript.slice(setupScript.indexOf('\nmain() {'))
    for (const step of ['write_env_file', 'setup_go', 'setup_node', 'setup_rsrc']) {
      expect(main).toMatch(new RegExp(`\\n  ${step}\\n(  #[^\\n]*\\n)*  load_env_file\\n`))
    }
  })

  test('改行は LF だけ（CRLF だと bash が構文エラーになる）', () => {
    expect(setupScript).not.toContain('\r')
  })
})
