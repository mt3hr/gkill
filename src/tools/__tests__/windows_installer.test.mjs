// Windows インストーラー（ADR-1004）のテスト。
//
//   - gkill.iss が呼ぶ gkill_server.exe のサブコマンドが、すべて gkill_server に登録されていること
//     （サブコマンドを改名・削除しても Inno のビルドは通り、インストールの最中に初めて失敗する）
//   - gkill.iss の [Code] に処理（DB・HTTP・schtasks・ファイルの直接操作）が無いこと（処理は Go のサブコマンドに置く約束）
//   - build_windows_installer.mjs が生成するプラグインの一覧と、ISCC の探し方（WSL からも）
//   - npm run release がゲートの後ろでインストーラーを作ること（ADR-0904）
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  PLUGIN_NAME_PATTERN,
  findISCC,
  generatePluginsIss,
  installBasesFromEnv,
  isWSL,
  listPluginSources,
  parseWindowsEnvEcho,
  pluginZipEntries,
  releaseArtifactNames,
} from '../build_windows_installer.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..', '..')
const ISS = fs.readFileSync(path.join(ROOT, 'src', 'installer', 'windows', 'gkill.iss'), 'utf8')
const SERVER_MAIN = fs.readFileSync(path.join(ROOT, 'src', 'server', 'gkill', 'main', 'gkill_server', 'main.go'), 'utf8')

function codeSection(iss) {
  const index = iss.indexOf('\n[Code]')
  expect(index).toBeGreaterThan(0)
  return iss.slice(index)
}

describe('gkill.iss', () => {
  test('呼ぶサブコマンドがすべて gkill_server に登録されている', () => {
    // 'setup' + ... / "autostart unregister..." / 'autostart stop' の形で書いてある先頭の語を拾う
    const invoked = new Set()
    for (const match of ISS.matchAll(/['"](setup|autostart|plugin|migrate)\b/g)) {
      invoked.add(match[1])
    }
    expect([...invoked].sort()).toEqual(['autostart', 'setup'])
    const registered = {
      setup: 'common.SetupCmd',
      autostart: 'common.AutostartCmd',
      plugin: 'common.PluginCmd',
      migrate: 'common.MigrateCmd',
    }
    for (const name of invoked) {
      expect(SERVER_MAIN).toContain(`ServerCmd.AddCommand(${registered[name]})`)
    }
  })

  test('[Code] に処理を持たない（DB・HTTP・タスク登録・直接のファイル操作は Go 側）', () => {
    const code = codeSection(ISS).toLowerCase()
    for (const forbidden of ['.db', 'http.', 'winhttp', 'schtasks', 'sqlite', 'createoleobject', 'copyfile', 'renamefile', 'createdir']) {
      expect(code).not.toContain(forbidden)
    }
    // 外部コマンドとして起動してよいのは gkill_server.exe と、アンインストーラー（保守の画面から）だけ
    const execs = [...codeSection(ISS).matchAll(/\b(Exec|ExecAndCaptureOutput|ShellExec)\(([^,]*),/g)].map((m) => m[2].trim())
    for (const target of execs) {
      expect(target === "ExpandConstant('{app}\\gkill_server.exe')" || target === "''").toBe(true)
    }
  })

  test('パスワードをコマンドラインに載せない（入力ファイル経由）', () => {
    const code = codeSection(ISS)
    expect(code).toContain('--account_file')
    expect(code).not.toMatch(/--password|--admin_password/)
  })

  test('言語は gkill と同じ 7言語で、どの言語にもすべての文言がある（欠けると Inno は黙って英語の既定で出す）', () => {
    const languages = [...ISS.matchAll(/^Name: "(\w+)"; MessagesFile: "([^"]+)"/gm)].map((m) => ({ name: m[1], file: m[2] }))
    const gkillLocales = fs.readdirSync(path.join(ROOT, 'src', 'locales')).filter((f) => f.endsWith('.json')).map((f) => f.replace(/\.json$/, ''))
    expect(languages.map((l) => l.name).sort()).toEqual(gkillLocales.sort())
    expect(languages[0].name).toBe('ja')

    const messages = [...ISS.matchAll(/^(\w+)\.(\w+)=(.*)$/gm)].map((m) => ({ lang: m[1], key: m[2], text: m[3].trim() }))
    const keysOf = (lang) => messages.filter((m) => m.lang === lang).map((m) => m.key).sort()
    const jaKeys = keysOf('ja')
    expect(jaKeys.length).toBeGreaterThan(0)
    for (const { name } of languages) {
      expect(keysOf(name), name).toEqual(jaKeys)
      for (const m of messages.filter((x) => x.lang === name)) {
        expect(m.text, `${name}.${m.key}`).not.toBe('')
      }
    }
    // 差し込み（%1 %2）の数は言語ごとに同じ
    for (const key of jaKeys) {
      const placeholders = (lang) => (messages.find((m) => m.lang === lang && m.key === key).text.match(/%[12]/g) ?? []).sort().join()
      for (const { name } of languages) {
        expect(placeholders(name), `${name}.${key}`).toBe(placeholders('ja'))
      }
    }
    // 同梱されていない訳（compiler: でないもの）はリポジトリに置いてある
    for (const { name, file } of languages.filter((l) => !l.file.startsWith('compiler:'))) {
      expect(fs.existsSync(path.join(ROOT, 'src', 'installer', 'windows', ...file.split('\\'))), name).toBe(true)
    }
  })

  test('利用者単位のインストール（UAC なし）で、本番と同じ既定の置き場', () => {
    expect(ISS).toMatch(/^PrivilegesRequired=lowest$/m)
    expect(ISS).toMatch(/^DefaultDirName=\{localappdata\}\\Programs\\gkill$/m)
  })
})

describe('build_windows_installer', () => {
  test('同梱プラグインは小文字の名前で、manifest の name とフォルダ名が一致する', () => {
    const plugins = listPluginSources()
    expect(plugins.length).toBeGreaterThan(0)
    for (const plugin of plugins) {
      expect(plugin.name).toMatch(PLUGIN_NAME_PATTERN)
      expect(path.basename(plugin.dir)).toBe(plugin.name)
    }
  })

  test('プラグインの一覧は、選択肢と写すファイルを1本ずつ並べる（既定では選ばない）', () => {
    const iss = generatePluginsIss([
      { name: 'gkill_plugin_alpha', repName: 'Alpha', executable: 'gkill_plugin_alpha' },
      { name: 'gkill_plugin_beta', repName: '', executable: 'gkill_plugin_beta' },
    ])
    expect(iss).toContain('Name: "plugins\\gkill_plugin_alpha"; Description: "Alpha (gkill_plugin_alpha)"\r\n')
    expect(iss).toContain('Name: "plugins\\gkill_plugin_beta"; Description: "gkill_plugin_beta"\r\n')
    expect(iss).toContain('Source: "{#BuildDir}\\plugins\\gkill_plugin_alpha\\*"; DestDir: "{app}\\plugins\\gkill_plugin_alpha"; Flags: ignoreversion; Components: main')
    expect(iss).not.toMatch(/Types:/)
  })

  test('ISCC は PATH → 既定のインストール先の順に探し、無ければ null（黙って飛ばさない）', () => {
    const base = fs.mkdtempSync(path.join(os.tmpdir(), 'iscc-'))
    const userInstall = path.join(base, 'Programs', 'Inno Setup 6', 'ISCC.exe')
    const env = { PATH: path.join(base, 'nothing'), LOCALAPPDATA: base }
    expect(findISCC(env, () => false)).toBeNull()
    expect(findISCC(env, (p) => p === userInstall)).toBe(userInstall)
    const onPath = path.join(base, 'onpath', 'ISCC.exe')
    expect(findISCC({ ...env, PATH: path.dirname(onPath) }, (p) => p === onPath || p === userInstall)).toBe(onPath)
  })

  test('WSL では Windows 側の環境変数を cmd.exe の echo から読み、未定義の変数（%名前% のまま）は捨てる', () => {
    const stdout = ['C:\\Program Files (x86)', '%ProgramFiles%', 'C:\\Users\\testuser\\AppData\\Local', ''].join('\r\n')
    expect(parseWindowsEnvEcho(stdout)).toEqual({
      'ProgramFiles(x86)': 'C:\\Program Files (x86)',
      LOCALAPPDATA: 'C:\\Users\\testuser\\AppData\\Local',
    })
    expect(parseWindowsEnvEcho('')).toEqual({})
    // /mnt/c の形へ直した値から、利用者単位のインストール先を探せる（WSL の env には LOCALAPPDATA が無い）
    const bases = installBasesFromEnv({ LOCALAPPDATA: '/mnt/c/Users/testuser/AppData/Local' })
    const userInstall = path.join('/mnt/c/Users/testuser/AppData/Local', 'Programs', 'Inno Setup 6', 'ISCC.exe')
    expect(findISCC({ PATH: '' }, (p) => p === userInstall, bases)).toBe(userInstall)
    expect(findISCC({ PATH: '' }, () => false, bases)).toBeNull()
  })

  test('WSL の判定は linux かつ WSL の環境変数があるときだけ', () => {
    expect(isWSL({ WSL_DISTRO_NAME: 'Ubuntu' }, 'linux')).toBe(true)
    expect(isWSL({ WSL_INTEROP: '/run/WSL/1_interop' }, 'linux')).toBe(true)
    expect(isWSL({}, 'linux')).toBe(false)
    expect(isWSL({ WSL_DISTRO_NAME: 'Ubuntu' }, 'win32')).toBe(false)
  })

  test('--release が release/ に置く名前と、プラグインの zip の中身の形（ADR-0904）', () => {
    expect(releaseArtifactNames('1.2.3')).toEqual({ installer: 'gkill_setup_1.2.3.exe', pluginsZip: 'windows_amd64_gkill_plugins_1.2.3.zip' })
    expect(pluginZipEntries([{ name: 'gkill_plugin_alpha', executable: 'gkill_plugin_alpha' }])).toEqual([
      'plugins/gkill_plugin_alpha/gkill_plugin_alpha.exe',
      'plugins/gkill_plugin_alpha/manifest.json',
    ])
  })
})

describe('package.json の release', () => {
  test('インストーラーの段はゲートと prepare_install の後、出力物の検査の前にある', () => {
    const release = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')).scripts.release
    const gate = release.indexOf('npm run verify_release_gate')
    const prepare = release.indexOf('npm run prepare_install')
    const installer = release.indexOf('node src/tools/build_windows_installer.mjs --skip-prepare --release')
    const verify = release.indexOf('npm run verify_release_artifacts')
    expect(gate).toBe(0)
    expect(prepare).toBeGreaterThan(gate)
    expect(installer).toBeGreaterThan(prepare)
    expect(verify).toBeGreaterThan(installer)
  })
})
