// 開発ツールの導入スクリプト（setup_gkill_develop_env.sh / .mjs）の検査。
// 以前は、足りないものがあっても「Setup complete!」と出て正常終了していた。
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { ANDROID_SERVER_TARGETS, ndkClang } from '../build_mobile.mjs'
import {
  collectChecks, compileSdkVersion, exitCodeFor, formatChecks, goModVersion, missingSigningKeys, parseJavaVersion, parseOptions, versionAtLeast,
} from '../setup_gkill_develop_env.mjs'
import * as windows from '../setup_gkill_develop_env_windows.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const read = (file) => fs.readFileSync(path.join(ROOT, file), 'utf8')
const setupScript = read('src/tools/setup_gkill_develop_env.sh')
const windowsScript = read('src/tools/setup_gkill_develop_env_windows.mjs')

const SIGNING_PROPERTIES = [
  'GKILL_RELEASE_KEYSTORE=/keys/test.jks', 'GKILL_RELEASE_KEYSTORE_PASSWORD=himitsu',
  'GKILL_RELEASE_KEY_ALIAS=test', 'GKILL_RELEASE_KEY_PASSWORD=himitsu',
].join('\n')

/** 全部そろっている環境。テストごとに1か所だけ欠けさせる */
function completeProbe(overrides = {}) {
  const ndkFiles = Object.values(ANDROID_SERVER_TARGETS).map((target) => ndkClang('/ndk', target.clang))
  const outputs = {
    go: 'go1.26.12\n', git: 'git version 2.43.0', java: 'openjdk version "17.0.10"', '7za': '7-Zip', which: '/go/bin/rsrc\n',
    packages: '', chromium: '', ffmpeg: 'ffmpeg version 9', ffprobe: 'ffprobe version 9', vips: 'vips-8.15', gcc: 'gcc 13',
  }
  return {
    platform: 'linux',
    env: { ANDROID_HOME: '/sdk', NDK: '/ndk' },
    nodeVersion: '24.1.0',
    outputs,
    // node で呼ぶのは check_develop_packages.mjs だけなので、その引数（packages / chromium）で引く
    run(command, args) { return this.outputs[command === 'node' ? args[1] : command] ?? null },
    exists: (file) => ['/sdk', '/sdk/platform-tools/adb', ...ndkFiles].includes(file),
    listDir: () => ['android-36', 'android-37.0'],
    readFile: read,
    apksigner: '/sdk/build-tools/36.0.0/apksigner',
    iscc: '/mnt/c/ISCC.exe',
    gradleProperties: SIGNING_PROPERTIES,
    ...overrides,
  }
}

/** Windows でそろっている環境 */
function completeWindowsProbe(overrides = {}) {
  const probe = completeProbe({
    platform: 'win32',
    env: { ANDROID_HOME: 'C:\\sdk' },
    exists: (file) => ['C:\\sdk', 'C:\\sdk\\platform-tools\\adb.exe'].includes(file),
    gradleProperties: '',
    ...overrides,
  })
  probe.outputs.where = 'C:\\go\\bin\\rsrc.exe\r\n'
  for (const command of ['which', 'gcc', '7za']) delete probe.outputs[command]
  return probe
}

const failed = (probe, options) => collectChecks(probe, options).filter((check) => !check.ok).map((check) => check.name)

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
    ['chromium', /^Playwright/], ['ffmpeg', /^ffmpeg/], ['ffprobe', /^ffmpeg/], ['vips', /^vips/], ['gcc', /^gcc/],
  ])('%s が無ければ失敗', (command, name) => {
    const probe = completeProbe()
    delete probe.outputs[command]
    const checks = collectChecks(probe)
    expect(checks.filter((check) => !check.ok).map((check) => check.name)).toEqual([expect.stringMatching(name)])
    expect(exitCodeFor(checks)).toBe(1)
    expect(formatChecks(checks)).toMatch(/\[不足\][^\n]*\n\s+直し方: /)
  })

  // 規約に同意しなかった人に、環境変数を直すよう案内しても直らない
  test('NDK を入れていないときと、設定した場所に無いときで直し方が違う', () => {
    const fixOf = (NDK) => collectChecks(completeProbe({ env: { ANDROID_HOME: '/sdk', NDK } })).find((check) => check.name.startsWith('Android NDK')).fix
    expect(fixOf('/sdk/ndk/26')).toContain('setup_gkill_develop_env.sh')
    expect(fixOf('/other')).toContain('環境変数 NDK')
  })

  test('足りないのが Android とリリースのものだけなら、普段の開発はできると知らせる', () => {
    const probe = completeProbe()
    delete probe.outputs.java
    expect(formatChecks(collectChecks(probe))).toContain('普段の開発（ビルド・起動・テスト）に使うものはそろっています')
    delete probe.outputs.ffmpeg
    expect(formatChecks(collectChecks(probe))).not.toContain('普段の開発')
  })

  test('JDK 11 では足りない（以前の default-jdk で入ったもの）', () => {
    const probe = completeProbe()
    probe.outputs.java = 'openjdk version "11.0.22"'
    expect(failed(probe)).toEqual([expect.stringMatching(/^JDK 17/)])
  })

  test('環境変数があっても、実物が無ければ失敗', () => {
    expect(failed(completeProbe({ exists: () => false, listDir: () => [], apksigner: null }))).toEqual([
      expect.stringMatching(/^Android SDK（/), expect.stringMatching(/^Android SDK Platform 37/),
      expect.stringMatching(/^Android SDK Build-Tools/), expect.stringMatching(/^Android SDK Platform-Tools/), expect.stringMatching(/^Android NDK/),
    ])
  })

  // Windows と WSL で同じフォルダを使うと起きる。導入コマンドは今ある node_modules を変えないので、直し方が違う
  test('npm の依存パッケージは、無いときと、別の OS のものがあるときで直し方が違う', () => {
    const fixOf = (exists) => {
      const probe = completeProbe({ exists })
      delete probe.outputs.packages
      return collectChecks(probe, { minimal: true }).filter((check) => !check.ok).map((check) => [check.name, check.fix])
    }
    expect(fixOf(() => false)).toEqual([['npm の依存パッケージ', expect.stringContaining('setup_gkill_develop_env')], [expect.stringMatching(/^Playwright/), expect.anything()]])
    expect(fixOf(() => true)[0][1]).toContain('npm ci')
  })

  test('--minimal では、Android とリリースに使うものを見ない', () => {
    const probe = completeProbe({ env: {}, exists: () => false, listDir: () => [], apksigner: null, iscc: null, gradleProperties: '' })
    for (const command of ['java', '7za', 'which']) delete probe.outputs[command]
    expect(failed(probe, { minimal: true })).toEqual([])
    expect(failed(probe)).toHaveLength(10)
    delete probe.outputs.ffmpeg
    expect(failed(probe, { minimal: true })).toEqual([expect.stringMatching(/^ffmpeg/)])
  })

  test('Windows では、WSL で配布物を作るときだけ使うもの（7za・NDK・署名鍵）を見ない', () => {
    expect(failed(completeWindowsProbe())).toEqual([])
    const checks = collectChecks(completeWindowsProbe({ iscc: null }))
    expect(checks.filter((check) => !check.ok).map((check) => check.name)).toEqual(['Inno Setup 6'])
    expect(exitCodeFor(checks)).toBe(1)
    // Windows に bash で動かす .sh を案内しない
    expect(formatChecks(collectChecks(completeWindowsProbe({ env: {} })))).not.toContain('.sh')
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

describe('引数', () => {
  test('--minimal と --check は一緒に使える。ほかは未対応として返す', () => {
    expect(parseOptions([], {})).toEqual({ minimal: false, check: false, unknown: [] })
    expect(parseOptions(['--check', '--minimal'], {})).toEqual({ minimal: true, check: true, unknown: [] })
    expect(parseOptions(['--all', '--check'], {}).unknown).toEqual(['--all'])
  })

  // 見落とすと、検査だけのつもりで全部入れてしまう
  test('PowerShell が -- を消して、npm の設定になった引数も読む', () => {
    expect(parseOptions([], { npm_config_check: 'true' })).toEqual({ minimal: false, check: true, unknown: [] })
    expect(parseOptions([], { npm_config_minimal: 'true' })).toEqual({ minimal: true, check: false, unknown: [] })
  })
})

describe('Windows の導入', () => {
  test('winget にも Android SDK にも、自動で同意しない', () => {
    expect(windows.wingetArgs('GoLang.Go')).toEqual(['install', '--id', 'GoLang.Go', '--exact', '--source', 'winget'])
    expect(windowsScript).not.toMatch(/--accept-(package|source)|--licenses/)
    const android = windowsScript.slice(windowsScript.indexOf('async function setupAndroid('))
    expect(android.indexOf('await confirmAndroidTerms()')).toBeGreaterThan(-1)
    expect(android.indexOf('await confirmAndroidTerms()')).toBeLessThan(android.indexOf('await installAndroidCommandLineTools('))
  })

  test('PATH は、足りないものだけを後ろに足す', () => {
    expect(windows.mergePath('C:\\a;C:\\B\\', 'c:\\b;C:\\new;;C:\\new\\')).toBe('C:\\a;C:\\B\\;C:\\new')
  })

  test('Android SDK は、足りない部品だけを入れる', () => {
    const files = ['C:\\sdk\\platforms\\android-37.0', 'C:\\sdk\\build-tools\\35.0.0\\apksigner.bat', 'C:\\sdk\\platform-tools\\adb.exe']
    const missing = (present) => windows.missingAndroidPackages('C:\\sdk', { exists: (file) => present.includes(file), listDir: () => ['35.0.0'] })
    expect(missing(files)).toEqual([])
    expect(missing([])).toEqual([windows.ANDROID_PLATFORM, windows.ANDROID_BUILD_TOOLS, 'platform-tools'])
    expect(missing(files.slice(0, 2))).toEqual(['platform-tools'])
  })

  // 部品の名前の「;」は、引用符が無いと cmd が引数の区切りとして扱う
  test.runIf(process.platform === 'win32')('.bat へ、空白のあるパスと「;」のある引数をそのまま渡せる', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gkill setup '))
    try {
      const bat = path.join(dir, 'echo args.bat')
      fs.writeFileSync(bat, '@echo %~1\r\n@echo %~2\r\n@echo %~3\r\n')
      const res = spawnSync('cmd.exe', windows.batchFileArgs(bat, ['--sdk_root=C:\\a b', 'platforms;android-37.0', 'last']), { encoding: 'utf8', windowsVerbatimArguments: true })
      expect(res.stdout.trim().split(/\r?\n/)).toEqual(['--sdk_root=C:\\a b', 'platforms;android-37.0', 'last'])
    } finally {
      fs.rmSync(dir, { recursive: true, force: true })
    }
  })

  test('Ubuntu と同じバージョンを入れる', () => {
    expect(setupScript).toContain(`RSRC_VERSION=${windows.RSRC_VERSION}\n`)
    expect(setupScript).toContain(`ANDROID_PLATFORM='${windows.ANDROID_PLATFORM}'\n`)
    expect(setupScript).toContain(`ANDROID_BUILD_TOOLS='${windows.ANDROID_BUILD_TOOLS}'\n`)
    expect(setupScript).toContain(`ANDROID_CMDLINE_TOOLS=${windows.ANDROID_CMDLINE_TOOLS.replace('-win-', '-linux-')}\n`)
  })

  // npm の依存パッケージを入れる前に動くので、読み込めずに起動しなくなる
  test('導入と検査は、Node.js の標準の機能だけで動く', () => {
    const seen = new Set()
    const visit = (file) => {
      if (seen.has(file)) return
      seen.add(file)
      for (const [, name] of read(file).matchAll(/^import [^'\n]*'([^']+)'/gm)) {
        if (name.startsWith('./')) visit(path.posix.join('src/tools', name))
        else expect(`${file}: ${name}`).toMatch(/: node:/)
      }
    }
    visit('src/tools/setup_gkill_develop_env.mjs')
    expect(seen.size).toBeGreaterThan(4)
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

  test('チェックサムが合わなければ、Android の道具を入れずに止まる', () => {
    expect(setupScript).toMatch(/sha1sum -c -\) \|\| return 1/)
  })

  test('ツールを入れるたびに PATH を読み直す（読み直さないと、入れた直後の検査で不足になる）', () => {
    const main = setupScript.slice(setupScript.indexOf('\nmain() {'))
    for (const step of ['write_env_file', 'run_step setup_go', 'run_step setup_node', 'run_step setup_release_packages', 'run_step setup_rsrc']) {
      expect(main).toMatch(new RegExp(`\\n *${step}\\n( *#[^\\n]*\\n)* *load_env_file\\n`))
    }
  })

  // 「|| 」や if に付けて呼ぶと、bash は中の set -e を効かせない。失敗したまま先へ進み、途中までのファイルを使ってしまう
  test('作業はどれも run_step を通す（失敗したらその作業だけを止め、残りを続ける）', () => {
    const main = setupScript.slice(setupScript.indexOf('\nmain() {'))
    expect(main.match(/^ *setup_\w+/gm)).toBeNull()
    expect(main).not.toMatch(/run_step [^\n]*(\|\||&&)/)
    expect(setupScript).toMatch(/set \+e\n {2}\(set -e; "\$@"\)\n {2}status=\$\?\n {2}set -e\n/)
  })

  // Windows と WSL で同じフォルダを使っていると、OS ごとに違う部品を入れ替えてしまい、もう一方で動かなくなる
  test('今ある node_modules を変えない', () => {
    const npm = setupScript.slice(setupScript.indexOf('\nsetup_npm_packages() {'))
    expect(npm.indexOf('-e "$REPO_ROOT/node_modules"')).toBeGreaterThan(-1)
    expect(npm.indexOf('-e "$REPO_ROOT/node_modules"')).toBeLessThan(npm.indexOf('npm ci'))
    const windowsNpm = windowsScript.slice(windowsScript.indexOf('function setupNpmPackages('))
    expect(windowsNpm.indexOf("existsSync(path.join(ROOT, 'node_modules'))")).toBeGreaterThan(-1)
    expect(windowsNpm.indexOf("existsSync(path.join(ROOT, 'node_modules'))")).toBeLessThan(windowsNpm.indexOf("'ci'"))
  })

  // go install は、普段使っている gkill_server を上書きする
  test('gkill 自体をインストールしない', () => {
    for (const script of [setupScript, windowsScript]) expect(script).not.toMatch(/install_server|go_install|go install \.?\//)
  })

  // 権限が無いと、Linux では手順どおりの ./gradlew とコミット前のフックが動かない。Windows で足したファイルは権限が付かない
  test('直接実行するファイルに、実行の権限が付いている', () => {
    const files = ['.githooks/commit-msg', '.githooks/pre-commit', 'src/android/gradlew', 'src/wear_os/gradlew']
    const res = spawnSync('git', ['ls-files', '--stage', '--', ...files], { cwd: ROOT, encoding: 'utf8' })
    expect(res.stdout.trim().split('\n').map((line) => [line.split('\t')[1], line.slice(0, 6)])).toEqual(files.map((file) => [file, '100755']))
  })

  test('改行は LF だけ（CRLF だと bash が構文エラーになる）', () => {
    expect(setupScript).not.toContain('\r')
  })
})
