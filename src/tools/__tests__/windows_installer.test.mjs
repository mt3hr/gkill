// Windows インストーラー（ADR-1004）のテスト。
//
//   - gkill.iss が呼ぶ gkill_server.exe のサブコマンドが、すべて gkill_server に登録されていること
//     （サブコマンドをリネーム・削除しても Inno のビルドは通り、インストールの最中に初めて失敗する）
//   - gkill.iss の [Code] に処理（DB・HTTP・schtasks・ファイルの直接操作）が無いこと（処理は Go のサブコマンドに置く決まり）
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
  referencesArchiveSources,
  pluginZipEntries,
  releaseArtifactNames,
} from '../build_windows_installer.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..', '..')
const ISS = fs.readFileSync(path.join(ROOT, 'src', 'installer', 'windows', 'gkill.iss'), 'utf8')
const SERVER_MAIN = fs.readFileSync(path.join(ROOT, 'src', 'server', 'gkill', 'main', 'gkill_server', 'main.go'), 'utf8')
const COMMON_DIR = path.join(ROOT, 'src', 'server', 'gkill', 'main', 'common')

function codeSection(iss) {
  const index = iss.indexOf('\n[Code]')
  expect(index).toBeGreaterThan(0)
  return iss.slice(index)
}

describe('gkill.iss', () => {
  test('呼ぶサブコマンドがすべて gkill_server に登録されている', () => {
    // 'setup' + ... / "autostart unregister..." / 'autostart stop' / 'ai_clients detect' の形で書いてある先頭の語を取り出す
    const invoked = new Set()
    for (const match of ISS.matchAll(/['"](setup|autostart|plugin|migrate|ai_clients|install_tools)\b/g)) {
      invoked.add(match[1])
    }
    // ai_clients は AI 連携のページの検出（detect）とアンインストール時の解除（remove --managed）だけ（ADR-1005）。
    // install_tools は追加ツールのページの状態（--list）と、選ばれたものを入れる・外すとき（ADR-1006）
    expect([...invoked].sort()).toEqual(['ai_clients', 'autostart', 'install_tools', 'setup'])
    const registered = {
      setup: 'common.SetupCmd',
      autostart: 'common.AutostartCmd',
      plugin: 'common.PluginCmd',
      migrate: 'common.MigrateCmd',
      ai_clients: 'common.AIClientsCmd',
      install_tools: 'common.InstallToolsCmd',
    }
    for (const name of invoked) {
      expect(SERVER_MAIN).toContain(`ServerCmd.AddCommand(${registered[name]})`)
    }
  })

  test('言語の選択のデフォルトは Windows の表示言語で、7言語に無い言語のときは英語', () => {
    // 画面の choose-ui-locale.ts と同じ決め方。Inno は一致する言語が無いとき [Languages] の先頭を選ぶ
    expect(ISS).toMatch(/^LanguageDetectionMethod=uilanguage$/m)
    const languages = ISS.split(/^\[Languages\]$/m)[1].split(/^\[/m)[0]
    const names = [...languages.matchAll(/^Name: "([a-z]+)"/gm)].map((m) => m[1])
    expect(names).toEqual(['en', 'ja', 'zh', 'ko', 'es', 'fr', 'de'])
  })

  test('[Code] に処理を持たない（DB・HTTP・タスク登録・直接のファイル操作は Go 側）', () => {
    const code = codeSection(ISS).toLowerCase()
    for (const forbidden of ['.db', 'http.', 'winhttp', 'schtasks', 'sqlite', 'createoleobject', 'copyfile', 'renamefile', 'createdir']) {
      expect(code).not.toContain(forbidden)
    }
    // 外部コマンドとして起動してよいのは gkill_server.exe と、アンインストーラー（保守の画面から）だけ。
    // {tmp} に取り出した gkill_server.exe（これから入れるバージョン）は、今あるアカウントを調べる setup detect・AI 連携のページの detect・追加ツールのページの --list・autostart status と、上書きの前に
    // AI アプリが起動した gkill を止める ai_clients stop（--exe で {app} の exe を渡す）にだけ使う（設定は何も書かない）
    const execs = [...codeSection(ISS).matchAll(/\b(Exec|ExecAndCaptureOutput|ExecAndLogOutput|ShellExec)\(([^,]*),\s*([^,]*),/g)].map((m) => ({ name: m[1], target: m[2].trim(), params: m[3].trim() }))
    // 起動の書き方が増えて、ここで読み取れなくなっていないか
    expect(execs.length).toBe([...codeSection(ISS).matchAll(/\b\w*Exec\w*\(/g)].length)
    expect(execs.map((e) => e.name)).toContain('ExecAndLogOutput')
    for (const { target, params } of execs) {
      if (target === "ExpandConstant('{tmp}\\gkill_server.exe')") {
        expect(["'setup detect'", "'ai_clients detect'", "'ai_clients stop --exe '", "'install_tools --list'", "'autostart status'"].some((allowed) => params.startsWith(allowed)), params).toBe(true)
        continue
      }
      expect(target === "ExpandConstant('{app}\\gkill_server.exe')" || target === "''").toBe(true)
    }
  })

  test('もうアカウントがあるときは、それをそのまま使うと知らせる（読む行の形が setup detect と合っている）', () => {
    const code = codeSection(ISS)
    const setupGo = fs.readFileSync(path.join(COMMON_DIR, 'setup.go'), 'utf8')
    // 行の形が変わっても Inno のビルドは通り、知らせるページが出なくなるだけで気付けない
    expect(setupGo).toContain('SetupCmd.AddCommand(setupDetectCmd)')
    expect(setupGo).toContain('"user_id=%s\\n"')
    const detect = code.slice(code.indexOf('procedure DetectExistingUsers('), code.indexOf('procedure DetectAIClients('))
    expect(detect).toContain("'setup detect' + GetHomeArgs('')")
    expect(detect).toContain("Pos('user_id=', Line) <> 1")
    // カスタムの入力欄には今の ID を入れておく（Windows の利用者名のまま進むと、別のアカウントができる）
    expect(detect).toContain('AccountPage.Values[0] := ExistingUsers')
    // 保守（いつも今のアカウントのまま）と無人実行では出さない
    const skip = code.slice(code.indexOf('function ShouldSkipPage('), code.indexOf('function NextButtonClick('))
    expect(skip).toMatch(/if PageID = ExistingPage\.ID then\s+begin\s+\/\/[^\n]*\s+if IsMaintenance or WizardSilent then/)
    // クイックのときだけ、「インストール準備完了」の一覧にも出す
    const memo = code.slice(code.indexOf('function UpdateReadyMemo('), code.indexOf('function ArchiveSourcesParams('))
    expect(memo).toContain("CustomMessage('ExistingMemo')")
  })

  test('AI 連携の選択は setup の --ai_clients / --ai_kind で渡し、そのフラグが setup にある', () => {
    const code = codeSection(ISS)
    // 空の選択（全部外す）でも値として渡す。AddQuotes は空文字を引用符で囲まないので、次の --ai_kind が値として読まれてしまう
    expect(code).toContain(`' --ai_clients "' + List + '"'`)
    expect(code).not.toMatch(/--ai_clients ' \+ AddQuotes/)
    const setupGo = fs.readFileSync(path.join(COMMON_DIR, 'setup.go'), 'utf8')
    for (const flag of ['ai_clients', 'ai_kind']) {
      expect(setupGo).toContain(`SetupCmd.Flags().StringVar(&setup${flag === 'ai_clients' ? 'AIClients' : 'AIKind'}, "${flag}"`)
    }
    const aiClientsGo = fs.readFileSync(path.join(COMMON_DIR, 'ai_clients.go'), 'utf8')
    expect(ISS).toContain('ai_clients remove --managed')
    expect(aiClientsGo).toContain('BoolVar(&aiClientsManaged, "managed"')
  })

  test('無人実行の /GKILLAI は、ページを通ったことを示すフラグ（AIPageShown）より先に見る', () => {
    // /VERYSILENT でも Inno は画面を出さずにページを通り CurPageChanged を呼ぶ。フラグを先に見ると、
    // 何もチェックしていない選択（＝全部外す）が setup に渡り、/GKILLAI で選んだアプリに何も入らない
    const code = codeSection(ISS)
    const fn = code.slice(code.indexOf('function AIClientsParams('), code.indexOf('function AIMemo('))
    const silent = fn.indexOf("if WizardSilent and (TestParam('GKILLAI') <> '') then")
    expect(silent).toBeGreaterThan(0)
    expect(silent).toBeLessThan(fn.indexOf('AIPageShown then'))
  })

  test('上書きとアンインストールの前に、AI アプリが起動した gkill（MCP サーバ）を止める', () => {
    // AI アプリを開いたままだと、それが起動した gkill_server.exe mcp が exe を使用中にし、上書きもアンインストールも「使用中」で止まる
    const code = codeSection(ISS)
    const prepare = code.slice(code.indexOf('function PrepareToInstall('), code.indexOf('procedure CurPageChanged('))
    expect(prepare.indexOf("'autostart stop'")).toBeGreaterThan(0)
    expect(prepare.indexOf("'ai_clients stop --exe '")).toBeGreaterThan(prepare.indexOf("'autostart stop'"))
    expect(prepare).toContain("Result := CustomMessage('AIStopFailed')")
    const uninstallRun = ISS.split(/^\[UninstallRun\]$/m)[1].split(/^\[/m)[0]
    const stop = uninstallRun.indexOf('Parameters: "ai_clients stop')
    expect(stop).toBeGreaterThan(0)
    expect(stop).toBeLessThan(uninstallRun.indexOf('Parameters: "ai_clients remove --managed'))
    const aiClientsGo = fs.readFileSync(path.join(COMMON_DIR, 'ai_clients.go'), 'utf8')
    expect(aiClientsGo).toContain('aiClientsStopCmd.Flags().StringVar(&aiClientsStopExe, "exe"')
  })

  test('「インストール準備完了」の一覧に、AI 連携で選んだアプリと許す操作が出る', () => {
    const code = codeSection(ISS)
    // UpdateReadyMemo を定義すると、Inno のデフォルトの一覧は出なくなる。デフォルトの項目（場所・種類・コンポーネントなど）も自分で並べ直す
    const memo = code.slice(code.indexOf('function UpdateReadyMemo('), code.indexOf('function ArchiveSourcesParams('))
    expect(memo.length).toBeGreaterThan(0)
    expect(memo.length).toBeLessThan(code.length)
    for (const info of ['MemoDirInfo', 'MemoTypeInfo', 'MemoComponentsInfo', 'MemoGroupInfo', 'MemoTasksInfo']) {
      expect(memo).toContain(`if ${info} <> '' then`)
    }
    expect(memo).toContain('AIMemo(Space, NewLine)')
    expect(memo).toContain('ToolsMemo(Space, NewLine)')
    const aiMemo = code.slice(code.indexOf('function AIMemo('), code.indexOf('function ToolsMemo('))
    for (const message of ['AIMemoTitle', 'AIMemoNone', 'AIKindRead', 'AIKindReadWrite']) {
      expect(aiMemo).toContain(`CustomMessage('${message}')`)
    }
    // ページを出さなかったら（setup に --ai_clients を渡さないとき）AI 連携の項目を出さない。追加ツールも同じ
    expect(aiMemo).toContain('if not AIPageShown then')
    const toolsMemo = code.slice(code.indexOf('function ToolsMemo('), code.indexOf('function UpdateReadyMemo('))
    expect(toolsMemo).toContain('if not ToolsPageShown then')
    // 意味検索用のデータを毎日作るタスクも、登録する前の一覧に出す
    expect(toolsMemo).toContain("CustomMessage('SemanticTaskName')")
  })

  test('アカウントの画面で決めるパスワードは、空欄でなければ 8 文字以上にする（画面と setup の最小の文字数と同じ）', () => {
    const code = codeSection(ISS)
    const next = code.slice(code.indexOf('function NextButtonClick('), code.indexOf('procedure CancelButtonClick('))
    expect(next).toContain("((AccountPage.Values[1] <> '') and (Length(AccountPage.Values[1]) < 8))")
    expect(next).toContain("((AccountPage.Values[3] <> '') and (Length(AccountPage.Values[3]) < 8))")
    expect(next).toContain("CustomMessage('AccountErrorPasswordTooShort')")
    for (const lang of ['ja', 'en', 'zh', 'ko', 'es', 'fr', 'de']) {
      expect(ISS).toContain(`${lang}.AccountErrorPasswordTooShort=`)
    }
  })

  test('追加ツールは、ページで選ばれたときと無人実行の /GKILLTOOLS のときだけ、setup が終わった後に入れる・外す', () => {
    const code = codeSection(ISS)
    // 無人実行と、保守で別のことを選んだとき（更新・修復）はページを出さない。無人でもページは「通る」ので、出さないと決める所で止める
    const skip = code.slice(code.indexOf('function ShouldSkipPage('), code.indexOf('function NextButtonClick('))
    expect(skip).toContain('if WizardSilent or (IsMaintenance and (MaintenancePage.SelectedValueIndex <> MaintIndexTools)) then')
    const apply = code.slice(code.indexOf('procedure ApplyTools('), code.indexOf('procedure CurStepChanged('))
    expect(apply).toContain("TestParam('GKILLTOOLS') <> ''")
    expect(apply).toContain('else if ToolsPageShown then')
    // 外すのは install_tools が入れていたものだけ（初めから無いものに --remove を実行しない）
    expect(apply).toContain('else if ToolInstalled[I] then')
    // setup の中から呼ぶと、ダウンロードの間 gkill が止まったままになる
    const post = code.slice(code.indexOf('procedure CurStepChanged('), code.indexOf('procedure CurUninstallStepChanged('))
    expect(post.indexOf('if RunGkillSetup() then')).toBeGreaterThan(0)
    expect(post.indexOf('ApplyTools();')).toBeGreaterThan(post.indexOf('if RunGkillSetup() then'))
    const setupParams = code.slice(code.indexOf('function SetupParams('), code.indexOf('function RunGkillSetup('))
    expect(setupParams).not.toContain('install_tools')
    // 失敗しても入れ直し方を伝えるだけ（インストールは失敗にしない）
    expect(code).toContain("FmtMessage(CustomMessage('ToolsFailed'), [ToolsError])")
    // 理由の行は「install_tools 」で始まる（標準出力と標準エラーは混ざって届くので、書き出しで見分ける）
    expect(code).toContain("Pos('install_tools ', S) = 1")
    expect(code).toContain("Pos('autostart ', S) = 1")
    // 使うフラグが install_tools にある
    const installToolsGo = fs.readFileSync(path.join(COMMON_DIR, 'install_tools.go'), 'utf8')
    for (const flag of ['list', 'remove', 'ignore_path']) {
      expect(ISS).toContain(`--${flag}`)
      expect(installToolsGo).toContain(`, "${flag}", false,`)
    }
    const failure = installToolsGo.match(/Fprintf\(os\.Stderr, cli_lang\.Text\("([^"]*)", "([^"]*)"\), err\)/)
    expect(failure[1].startsWith('install_tools ')).toBe(true)
    expect(failure[2].startsWith('install_tools ')).toBe(true)
  })

  test('install_tools --list が出す追加ツールには、どれも画面の文言がある（無いと、内部の名前がそのまま出る）', () => {
    const code = codeSection(ISS)
    const catalogGo = fs.readFileSync(path.join(ROOT, 'src/server/gkill/external_tools/catalog.go'), 'utf8')
    const constants = catalogGo.match(/var PackageNames = \[\]string\{([^}]*)\}/)[1].split(',').map((name) => name.trim())
    const names = constants.map((name) => catalogGo.match(new RegExp(`const ${name} = "([^"]+)"`))?.[1] ?? catalogGo.match(new RegExp(`${name}\\s*= "([^"]+)"`))[1])
    expect(names).toEqual(['ffmpeg', 'vips', 'semantic', 'semantic_image'])
    const label = code.slice(code.indexOf('function ToolLabel('), code.indexOf('function ToolName('))
    for (const name of names) {
      expect(label).toMatch(new RegExp(`ID (=|<>) '${name}'`))
    }
    // 進み具合の表示に使う短い名前も同じ。ffmpeg だけは、そのままの名前で出す
    const shortName = code.slice(code.indexOf('function ToolName('), code.indexOf('procedure DetectSemanticTask('))
    for (const name of names.filter((name) => name !== 'ffmpeg')) {
      expect(shortName).toContain(`ID = '${name}'`)
    }
    // all は扱うものの全部なので、全部外すときに名前を足さない（足し忘れたものが残らない）
    expect(code).toContain("RunInstallTools('all', ' --remove', 'RemovingTool')")
  })

  test('意味検索用のデータを毎日作るタスクは、モデルが入ったときだけ登録し、モデルを消す前に消す', () => {
    const code = codeSection(ISS)
    const autostartGo = fs.readFileSync(path.join(COMMON_DIR, 'autostart.go'), 'utf8')
    for (const action of ['register', 'unregister']) {
      expect(code).toContain(`RunSemanticTask('${action}')`)
      expect(autostartGo).toContain(`newAutostartSubcommand("${action}_semantic_cache",`)
    }
    expect(code).toContain("RunToolCommand('autostart ' + Action + '_semantic_cache' + GetServerArgs('')")
    // 作っている間は gkill_server がモデルのファイルを開いているので、消すのはモデルより先。登録はモデルが入った後
    const apply = code.slice(code.indexOf('procedure ApplyTools('), code.indexOf('procedure CurStepChanged('))
    const silent = apply.slice(0, apply.indexOf('else if ToolsPageShown then'))
    const page = apply.slice(apply.indexOf('else if ToolsPageShown then'))
    expect(silent).toContain("TestParam('GKILLSEMANTICTASK') = 'off'")
    expect(silent).toContain("if ModelReady and (TestParam('GKILLSEMANTICTASK') = 'on') then")
    expect(page).toContain('if ModelReady and ToolsPage.Values[I] then')
    for (const branch of [silent, page]) {
      expect(branch.indexOf("RunSemanticTask('unregister')")).toBeGreaterThan(0)
      expect(branch.indexOf("RunSemanticTask('unregister')")).toBeLessThan(branch.indexOf('RunInstallTools('))
    }
    expect(silent.indexOf("RunSemanticTask('register')")).toBeGreaterThan(silent.lastIndexOf('RunInstallTools('))
    // ページのほうは並び順に処理するので、「毎日作る」はモデルのすぐ後に並べる
    const detectTools = code.slice(code.indexOf('procedure DetectTools('), code.indexOf('function ShouldSkipPage('))
    expect(detectTools.indexOf("if ToolIDs[Index] <> 'semantic' then")).toBeGreaterThan(0)
    expect(detectTools.indexOf('SemanticTaskIndex := ToolsPage')).toBeGreaterThan(detectTools.indexOf("if ToolIDs[Index] <> 'semantic' then"))
    // チェックはモデルの子（レベル 1）で、モデルを選ぶと一緒に入る（AddCheckBox の最後から2つ目が True）
    expect(code).toMatch(/AddCheckBox\(CustomMessage\('SemanticTask'\), '', 1,\s+Installed and SemanticTaskRegistered, True, False, True, nil\)/)
    // 今の状態は autostart status の1行から読む。名前が変わると、登録済みでもチェックが外れて見え、そのまま進むと消してしまう
    const detect = code.slice(code.indexOf('procedure DetectSemanticTask('), code.indexOf('procedure DetectTools('))
    expect(detect).toContain("DetectField(Output.StdOut[I], 'task') = 'semantic_cache'")
    expect(detect).toContain("DetectField(Output.StdOut[I], 'registered') = '1'")
    expect(autostartGo).toContain('"task=%s registered=%d name=%s\\n"')
    expect(autostartGo).toMatch(/semanticCacheJobName = "semantic_cache"/)
  })

  test('install_tools --list の1行から読む名前が、Go の側の行にある', () => {
    // 名前を変えても Inno のビルドは通り、ページが出なくなるだけで気付けない
    const line = fs.readFileSync(path.join(ROOT, 'src', 'server', 'gkill', 'external_tools', 'install.go'), 'utf8').match(/Sprintf\("(tool=[^"]*)"/)[1]
    const code = codeSection(ISS)
    const detect = code.slice(code.indexOf('function ToolLabel('), code.indexOf('function ShouldSkipPage('))
    const fields = new Set([...detect.matchAll(/DetectField\(Line, '(\w+)'\)/g)].map((m) => m[1]))
    expect([...fields].sort()).toEqual(['download_bytes', 'installable', 'installed', 'source', 'tool', 'update', 'version'])
    for (const field of fields) expect(line).toMatch(new RegExp(`(^| )${field}=`))
    // 場所は空白を含みうるので、必ず行の最後
    expect(line.endsWith(' path=%s')).toBe(true)
  })

  test('アンインストールでは、サーバを止めた後に、追加ツールを消す', () => {
    const uninstallRun = ISS.split(/^\[UninstallRun\]$/m)[1].split(/^\[/m)[0]
    const remove = uninstallRun.indexOf('Parameters: "install_tools all --remove')
    expect(remove).toBeGreaterThan(uninstallRun.indexOf('Parameters: "autostart unregister'))
  })

  test('試験用のタスク名（--task_name）は、それを知っている setup と autostart にだけ渡す', () => {
    // ai_clients と install_tools に渡すと「unknown flag」で失敗し、試験用の引数を付けたときだけインストーラーが止まる
    for (const match of ISS.matchAll(/['"](ai_clients|install_tools)[^\n]*(GetServerArgs|GetHomeArgs)/g)) {
      expect(match[2], match[0]).toBe('GetHomeArgs')
    }
    for (const file of ['setup.go', 'autostart.go']) {
      expect(fs.readFileSync(path.join(COMMON_DIR, file), 'utf8')).toContain('"task_name"')
    }
  })

  test('「ログを保管する」のチェックは、画面で見せたときだけ setup の --plugin_archive_sources で渡し、そのフラグが setup にある', () => {
    // 無人実行（/VERYSILENT）でもページは通るので、WizardSilent のときはフラグを立てない（本番の更新で config.json を上書きしない）
    const code = codeSection(ISS)
    expect(code).toContain('if (CurPageID = wpSelectTasks) and (not WizardSilent) then')
    const fn = code.slice(code.indexOf('function ArchiveSourcesParams('), code.indexOf('function SetupParams('))
    expect(fn).toContain('if not ArchiveTaskShown then')
    expect(fn).toContain("WizardIsTaskSelected('archivesources')")
    expect(fn).toContain("' --plugin_archive_sources on'")
    expect(fn).toContain("' --plugin_archive_sources off'")
    // 新規と保守の両方の引数に付く
    const setupParams = code.slice(code.indexOf('function SetupParams('), code.indexOf('function RunGkillSetup('))
    expect(setupParams.match(/ArchiveSourcesParams\(\)/g)).toHaveLength(2)
    // 保守では「プラグインを追加・削除する」を選んだときだけチェックを出す
    expect(code).toContain('if (PageID = wpSelectComponents) or (PageID = wpSelectTasks) then')
    const setupGo = fs.readFileSync(path.join(COMMON_DIR, 'setup.go'), 'utf8')
    expect(setupGo).toContain('SetupCmd.Flags().StringVar(&setupPluginArchive, "plugin_archive_sources"')
  })

  test('入れたプラグインのデータの入れ方は、setup の --plugin_guide_file に書かせた文を最後のページに出し、そのフラグが setup にある', () => {
    expect(ISS).toContain("' --plugin_guide_file ' + AddQuotes(GuideFile())")
    const setupGo = fs.readFileSync(path.join(COMMON_DIR, 'setup.go'), 'utf8')
    expect(setupGo).toContain('SetupCmd.Flags().StringVar(&setupPluginGuideFile, "plugin_guide_file"')
    // 終わりの画面の前。無人実行と、setup が文を書かなかったとき（更新・修復・プラグインなし）は出さない
    expect(ISS).toContain('GuidePage := CreateOutputMsgMemoPage(wpInfoAfter,')
    expect(ISS).toMatch(/PageID = GuidePage\.ID then\r?\n.*\r?\n\s+Result := WizardSilent or \(not GuideLoaded\)/)
    // 手順の文と置く場所はプラグインが持つ。ここに書くと、プラグインを変えたときに食い違う
    expect(ISS).not.toMatch(/takeout\.google|データのアーカイブ|GKILL_USER_DATA/)
  })

  test('パスワードをコマンドラインに載せない（入力ファイル経由）', () => {
    const code = codeSection(ISS)
    expect(code).toContain('--account_file')
    expect(code).not.toMatch(/--password|--admin_password/)
  })

  test('言語は gkill と同じ 7言語で、どの言語にもすべての文言がある（欠けると Inno はエラーを出さずに英語のデフォルトで出す）', () => {
    const languages = [...ISS.matchAll(/^Name: "(\w+)"; MessagesFile: "([^"]+)"/gm)].map((m) => ({ name: m[1], file: m[2] }))
    const gkillLocales = fs.readdirSync(path.join(ROOT, 'src', 'locales')).filter((f) => f.endsWith('.json')).map((f) => f.replace(/\.json$/, ''))
    expect(languages.map((l) => l.name).sort()).toEqual(gkillLocales.sort())
    // 先頭は Windows の表示言語が7言語のどれにも一致しないときに選ばれる（下の「言語の選択のデフォルト」）
    expect(languages[0].name).toBe('en')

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

  test('利用者単位のインストール（UAC なし）で、本番と同じデフォルトのインストール先', () => {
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

  test('プラグインの一覧は、選択肢とコピーするファイルを1本ずつ並べる（デフォルトでは選ばない）', () => {
    const iss = generatePluginsIss([
      { name: 'gkill_plugin_alpha', repName: 'Alpha', executable: 'gkill_plugin_alpha' },
      { name: 'gkill_plugin_beta', repName: '', executable: 'gkill_plugin_beta' },
    ])
    expect(iss).toContain('Name: "plugins\\gkill_plugin_alpha"; Description: "Alpha (gkill_plugin_alpha)"\r\n')
    expect(iss).toContain('Name: "plugins\\gkill_plugin_beta"; Description: "gkill_plugin_beta"\r\n')
    expect(iss).toContain('Source: "{#BuildDir}\\plugins\\gkill_plugin_alpha\\*"; DestDir: "{app}\\plugins\\gkill_plugin_alpha"; Flags: ignoreversion; Components: main')
    expect(iss).not.toMatch(/Types:/)
  })

  test('ログの保管に対応するプラグインがあれば、そのどれかを選んだときだけ出すチェックを並べる', () => {
    const iss = generatePluginsIss([
      { name: 'gkill_plugin_alpha', repName: 'Alpha', executable: 'gkill_plugin_alpha', archivesSources: true },
      { name: 'gkill_plugin_beta', repName: '', executable: 'gkill_plugin_beta', archivesSources: false },
      { name: 'gkill_plugin_gamma', repName: '', executable: 'gkill_plugin_gamma', archivesSources: true },
    ])
    expect(iss).toContain('[Tasks]\r\nName: "archivesources"; Description: "{cm:TaskArchiveSources}"; Components: plugins\\gkill_plugin_alpha plugins\\gkill_plugin_gamma\r\n')
    // デフォルトでオン（unchecked を付けない）
    expect(iss).not.toContain('unchecked')
    expect(generatePluginsIss([{ name: 'gkill_plugin_beta', repName: '', executable: 'gkill_plugin_beta', archivesSources: false }])).not.toContain('[Tasks]')
  })

  test('ログの保管に対応しているかはソースの sdk.ConfigKeyArchiveSources で見る（ログを読む4本が対応）', () => {
    const plugins = listPluginSources()
    const archiving = plugins.filter((plugin) => plugin.archivesSources).map((plugin) => plugin.name)
    for (const name of ['gkill_plugin_claudecode', 'gkill_plugin_codex', 'gkill_plugin_antigravity', 'gkill_plugin_vrchat']) {
      expect(archiving).toContain(name)
    }
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'archive-plugin-'))
    fs.writeFileSync(path.join(dir, 'main_test.go'), 'package main // sdk.ConfigKeyArchiveSources')
    expect(referencesArchiveSources(dir)).toBe(false)
    fs.writeFileSync(path.join(dir, 'config.go'), 'package main\nvar _ = sdk.ConfigKeyArchiveSources\n')
    expect(referencesArchiveSources(dir)).toBe(true)
  })

  test('ISCC は PATH → デフォルトのインストール先の順に探し、無ければ null（そのまま飛ばさない）', () => {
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
  test('インストーラーを作るステップはゲートと prepare_install の後、出力物の検査の前にある', () => {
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
