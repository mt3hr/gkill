// 導入動画の撮影パイプライン（src/tools/intro_video/）の純粋関数のテスト。
// VM・VBoxManage・入力エージェントは使わない（それらはステップごとに実機で確かめる）。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import {
    AGENT_VERSION, VM_DEFAULTS, agentUpdateScript, biosTimeOffsetMs, createVmCommands, customizeUnattendedTemplate,
    encodePowerShell, guestClockScript, findOsTypeId, findVBoxManage, guestAuthArgs, guestRecordArgs, parseMachineReadable, pickSampleDataAsset, postInstallCommand,
    sampleDataGuestHome, sampleDataInstallScript, sampleDataReplaceScript, snapshotForLang, snapshotNames, unattendedArgs,
    AI_APPS, aiAppsInstallScript, parseAiAppsResult,
} from '../intro_video/vm_commands.mjs'
import { parseDeskPath } from '../intro_video/file_desk.mjs'
import { easeInOut, elementCenterOnScreen, mousePath, rectCenter } from '../intro_video/motion.mjs'
import { alignToRecording, applyFastForward, checkFast, compressTime, createTimeline, fastForward, runScenes } from '../intro_video/timeline.mjs'
import { parseArgs } from '../intro_video/create_vm.mjs'
import { parseCaptureArgs } from '../intro_video/capture_vm.mjs'
import { OFFSCREEN, cursorCommands, cursorPositionAt, movesOf } from '../intro_video/cursor.mjs'
import { escapeAss, formatAssTime, formatSrtTime, splitNarration, toAss, toBadgeAss, toSrt } from '../intro_video/subtitles.mjs'
import {
    CHAPTER_RULES, VIDEOS, chaptersFromCues, composeFfmpegArgs, concatList, contactSheetTimes, fastSetptsExpr, formatChapters, encodeArgs, joinCues, parseComposeArgs,
} from '../intro_video/compose.mjs'
import { CREDITS_MS, PROJECT, checkSameStreams, creditRows, creditsFfmpegArgs, creditsHtml } from '../intro_video/credits.mjs'
import { VIDEO_FILES, YOUTUBE_LIMITS, buildDescription, captureVersion, checkYoutubeText, parseYoutubeArgs } from '../intro_video/youtube.mjs'
import { encodeWav, joinWithGaps, normalizePeak, parseWav, placeClips, wavDurationMs } from '../intro_video/wav.mjs'
import {
    CUE_GAP_MS, NARRATION_LEAD_MS, NARRATION_TAIL_MS, VOICES,
    applyReading, checkManifest, cueCacheKey, placeNarration, planNarration, sceneDigest, sceneHoldMs, tightenSpacing,
} from '../intro_video/narration.mjs'
import { parseTtsArgs } from '../intro_video/tts.mjs'
import { passToolsPage } from '../intro_video/setup_wizard.mjs'
import { RECORD_COUNT } from '../intro_video/sample_data.mjs'
import { LABELS as HOOK_LABELS } from '../intro_video/scripts/v1_hook.mjs'
import { LABELS as TOUR_LABELS } from '../intro_video/scripts/v2_tour.mjs'
import { LABELS as AI_LABELS, connectorListed, findNoticeClose, findPlus } from '../intro_video/scripts/v3_ai.mjs'
import { stampNarrationDigests, withNarrationHolds } from '../intro_video/capture_vm.mjs'
import { HYPERVISOR_SWITCHES, afterMessage, beforeMessage, createHypervisorNotice, parseHostState } from '../intro_video/host_hypervisor.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))

describe('ホストのハイパーバイザーの案内', () => {
    test('状態の読み取り: レジストリの値が無ければ null、数は数にする', () => {
        expect(parseHostState('{"hypervisorPresent":true,"vbs":1,"hvci":null}\r\n')).toEqual({ hypervisorPresent: true, vbs: 1, hvci: null })
        expect(parseHostState('{"hypervisorPresent":false,"vbs":0,"hvci":0}')).toEqual({ hypervisorPresent: false, vbs: 0, hvci: 0 })
    })

    test('動いていれば止め方を3つとも出して止め、止まっていれば最後に戻し方を出すと知らせる', () => {
        const running = beforeMessage({ hypervisorPresent: true, vbs: 1, hvci: 0 })
        expect(running.ok).toBe(false)
        for (const s of HYPERVISOR_SWITCHES) expect(running.lines.some((line) => line.includes(s.off))).toBe(true)
        expect(running.lines.find((line) => line.includes('EnableVirtualizationBasedSecurity'))).toContain('いまは有効')
        expect(running.lines.find((line) => line.includes('メモリ整合性'))).toContain('いまは止まっている')
        const stopped = beforeMessage({ hypervisorPresent: false, vbs: 0, hvci: 0 })
        expect(stopped.ok).toBe(true)
        expect(stopped.lines.join('\n')).toContain('最後に出します')
        // 読めなかったときは止めない（固まったときの手がかりだけ出す）
        expect(beforeMessage({ error: 'denied' }).ok).toBe(true)
        for (const s of HYPERVISOR_SWITCHES) expect(afterMessage().some((line) => line.includes(s.on))).toBe(true)
    })

    test('前で止めたときは後の案内を出さない。Windows 以外では何もしない', () => {
        const logs = []
        const stopped = createHypervisorNotice({ platform: 'win32', readState: () => ({ hypervisorPresent: false, vbs: 0, hvci: 0 }), log: (text) => logs.push(text) })
        stopped.before()
        stopped.after()
        expect(logs).toHaveLength(2)
        expect(logs[1]).toContain('撮影をすべて終えたら')

        const running = createHypervisorNotice({ platform: 'win32', readState: () => ({ hypervisorPresent: true, vbs: 1, hvci: 1 }), log: (text) => logs.push(text) })
        expect(() => running.before()).toThrow('ハイパーバイザーが動いています')
        running.after()
        expect(logs).toHaveLength(2)

        const linux = createHypervisorNotice({ platform: 'linux', readState: () => { throw new Error('読まない') }, log: (text) => logs.push(text) })
        linux.before()
        linux.after()
        expect(logs).toHaveLength(2)
    })
})

describe('vm_commands', () => {
    test('VBoxManage は環境変数 → デフォルトの場所の順に探し、無ければ null', () => {
        const exists = (p) => p === 'D:\\vbox\\VBoxManage.exe' || p === 'C:\\Program Files\\Oracle\\VirtualBox\\VBoxManage.exe'
        expect(findVBoxManage({ VBOX_MSI_INSTALL_PATH: 'D:\\vbox\\' }, exists, 'win32')).toBe('D:\\vbox\\VBoxManage.exe')
        expect(findVBoxManage({ ProgramFiles: 'C:\\Program Files' }, exists, 'win32')).toBe('C:\\Program Files\\Oracle\\VirtualBox\\VBoxManage.exe')
        expect(findVBoxManage({}, () => false, 'win32')).toBeNull()
        // つなぎ方は実行中の OS ではなく platform に従う（Windows で回しても Linux の形、Linux の CI でも Windows の形になる）
        expect(findVBoxManage({ VBOX_INSTALL_PATH: '/opt/vbox' }, (p) => p === '/opt/vbox/VBoxManage', 'linux')).toBe('/opt/vbox/VBoxManage')
    })

    test('OS 種別の ID は list ostypes の説明文から引く（前後の別の OS に引きずられない）', () => {
        const listing = [
            'ID:          WinA_64', 'Description: Windows A (64-bit)', 'Family ID:   Windows', '',
            'ID:          WinB_64', 'Description: Windows 11 (64-bit)', 'Family ID:   Windows', '',
            'ID:          WinC_64', 'Description: Windows C (64-bit)', '',
        ].join('\r\n')
        expect(findOsTypeId(listing, VM_DEFAULTS.osTypeDescription)).toBe('WinB_64')
        expect(findOsTypeId(listing, 'Windows Z (64-bit)')).toBeNull()
        // 7.1 からの1行の形（説明文が前方一致するだけの別の OS は選ばない）
        const combined = [
            'ID / Description: WinA_64 -- Windows A (64-bit)', 'Family:           Windows (Microsoft Windows)', '',
            'ID / Description: WinB_64 -- Windows 11 (64-bit)', 'Family:           Windows (Microsoft Windows)', '',
            'ID / Description: WinB_arm64 -- Windows 11 on ARM (64-bit)', '',
        ].join('\r\n')
        expect(findOsTypeId(combined, VM_DEFAULTS.osTypeDescription)).toBe('WinB_64')
        expect(findOsTypeId(combined, 'Windows Z (64-bit)')).toBeNull()
    })

    test('VM の設定: 入力エージェントと CDP はホストの 127.0.0.1 だけで受け、クリップボードとファイルは渡さない', () => {
        const commands = createVmCommands(VM_DEFAULTS, { diskPath: 'D:\\vms\\gkill_intro_video.vdi' })
        const modify = commands.find((args) => args[0] === 'modifyvm')
        expect(modify).toContain('--natpf1=agent,tcp,127.0.0.1,47011,,47011')
        expect(modify).toContain('--natpf1=cdp,tcp,127.0.0.1,47012,,9223')
        expect(modify).toContain('--clipboard-mode=disabled')
        expect(modify).toContain('--drag-and-drop=disabled')
        // 録画は VM の中の ffmpeg で行う（VirtualBox の録画は使わない）
        expect(modify).toContain('--recording=off')
        expect(modify.some((arg) => arg.startsWith('--recording-'))).toBe(false)
        expect(commands).toContainEqual(['setextradata', 'gkill_intro_video', 'VBoxInternal/Devices/VMMDev/0/Config/GetHostTimeDisabled', '1'])
        // ディスクは作ってからつなぐ
        const created = commands.findIndex((args) => args[0] === 'createmedium')
        const attached = commands.findIndex((args) => args[0] === 'storageattach')
        expect(created).toBeGreaterThanOrEqual(0)
        expect(attached).toBeGreaterThan(created)
        expect(commands[attached]).toContain('--medium=D:\\vms\\gkill_intro_video.vdi')
        // ホストの I/O キャッシュを使う（値は「=」で付けず別の引数で渡す）
        const controller = commands.find((args) => args[0] === 'storagectl')
        expect(controller.slice(-2)).toEqual(['--hostiocache', 'on'])
    })

    test('VM の中の録画: カーソルは描かずに取り、可逆で mkv に書き、録り始めを -progress で確かめられる', () => {
        const args = guestRecordArgs(VM_DEFAULTS, { output: 'C:\\v\\take.mkv', progress: 'C:\\v\\progress.txt' })
        // カーソルは入力エージェントの記録から合成のときに重ねる（gdigrab が描くカーソルは崩れる）
        expect(args.slice(args.indexOf('-f'), args.indexOf('-i') + 2)).toEqual(['-f', 'gdigrab', '-framerate', '30', '-draw_mouse', '0', '-i', 'desktop'])
        expect(args).toContain('-qp')
        expect(args[args.indexOf('-qp') + 1]).toBe('0')
        expect(args[args.indexOf('-progress') + 1]).toBe('C:\\v\\progress.txt')
        expect(args.at(-1)).toBe('C:\\v\\take.mkv')
        // 止めるときに標準入力へ q を送るので、標準入力を閉じる指定は付けない
        expect(args).not.toContain('-nostdin')
    })

    test('入力エージェントの入れ替え: ファイル受け渡しサーバーからダウンロードして古い入力エージェントだけを止め、タスクから起動し直す', () => {
        const script = agentUpdateScript(VM_DEFAULTS, [{ name: 'agent.ps1', url: 'http://10.0.2.2:47013/abc/get/agent.ps1' }])
        const lines = script.split('\n')
        const download = lines.findIndex((line) => line.includes("DownloadFile('http://10.0.2.2:47013/abc/get/agent.ps1'"))
        const stop = lines.findIndex((line) => line.includes('Stop-Process'))
        const restart = lines.findIndex((line) => line.includes("Start-ScheduledTask -TaskName 'gkill_intro_video_agent'"))
        expect(download).toBeGreaterThanOrEqual(0)
        expect(stop).toBeGreaterThan(download)
        expect(restart).toBeGreaterThan(stop)
        // 入れ替えを実行している自分（同じく powershell.exe）は止めない
        expect(lines[stop]).toContain('$_.ProcessId -ne $PID')
        expect(() => agentUpdateScript(VM_DEFAULTS, [{ name: "a'.ps1", url: 'http://x/' }])).toThrow()
        expect(Buffer.from(encodePowerShell('Write-Output 1'), 'base64').toString('utf16le')).toBe('Write-Output 1')
        expect(AGENT_VERSION).toBeGreaterThanOrEqual(2)
    })

    test('ファイル受け渡しサーバー: トークンと登録名の形だけを通し、パスを組み立てさせない', () => {
        expect(parseDeskPath('/tok/get/agent.ps1', 'tok')).toEqual({ kind: 'get', name: 'agent.ps1' })
        expect(parseDeskPath('/tok/put/take.mkv', 'tok')).toEqual({ kind: 'put', name: 'take.mkv' })
        expect(parseDeskPath('/other/get/agent.ps1', 'tok')).toBeNull()
        expect(parseDeskPath('/tok/del/agent.ps1', 'tok')).toBeNull()
        expect(parseDeskPath('/tok/get/..%5Cboot.ps1', 'tok')).toBeNull()
        expect(parseDeskPath('/tok/get/%2E%2E', 'tok')).toBeNull()
        expect(parseDeskPath('/tok/get/a/b', 'tok')).toBeNull()
        expect(parseDeskPath('/tok/get/%E0%A4%A', 'tok')).toBeNull()
    })

    test('無人インストール: パスワードはファイルで渡し、後処理で boot.ps1 を SYSTEM で実行するタスクを登録する', () => {
        const args = unattendedArgs(VM_DEFAULTS, { iso: 'D:\\iso\\win.iso', passwordFile: 'D:\\pw.txt' })
        expect(args.slice(0, 3)).toEqual(['unattended', 'install', 'gkill_intro_video'])
        expect(args).toContain('--password-file=D:\\pw.txt')
        expect(args.some((arg) => arg.startsWith('--password='))).toBe(false)
        expect(args).toContain('--install-additions')
        expect(args).toContain('--locale=ja_JP')
        expect(args.some((arg) => arg.startsWith('--image-index'))).toBe(false)
        expect(unattendedArgs(VM_DEFAULTS, { iso: 'x', passwordFile: 'y', imageIndex: 3 })).toContain('--image-index=3')
        const post = postInstallCommand(VM_DEFAULTS)
        expect(post).toContain('icacls C:\\gkill_intro_video /grant *S-1-5-32-545:(OI)(CI)M')
        expect(post).toContain('/ru SYSTEM')
        expect(post).toContain('-File C:\\gkill_intro_video\\boot.ps1')
        expect(guestAuthArgs(VM_DEFAULTS, 'D:\\pw.txt')).toEqual(['--username=gkill-demo', '--passwordfile=D:\\pw.txt'])
    })

    test('応答ファイルのひな形: 後処理を初回サインインから specialize フェーズ（SYSTEM）へ移す。書き換える箇所が無ければ投げる', () => {
        // VirtualBox 付属のひな形（win_nt6_unattended.xml）の骨組みだけをコピーした合成のひな形
        const template = [
            '<unattend xmlns:wcm="x">',
            '    <settings pass="specialize">',
            '        <component name="Microsoft-Windows-Shell-Setup"></component>',
            '        <component name="Microsoft-Windows-Deployment"',
            '            versionScope="nonSxS">',
            '            <RunAsynchronous></RunAsynchronous>',
            '        </component>',
            '    </settings>',
            '    <settings pass="oobeSystem">',
            '            <FirstLogonCommands>',
            '                <SynchronousCommand wcm:action="add">',
            '                    <CommandLine>reg.exe add "HKLM\\X"</CommandLine>',
            '                </SynchronousCommand>',
            '                <SynchronousCommand wcm:action="add">',
            '                    <CommandLine>cmd.exe /c @@VBOX_INSERT_AUXILIARY_INSTALL_DIR@@VBOXPOST.CMD --vista-or-newer</CommandLine>',
            '                </SynchronousCommand>',
            '            </FirstLogonCommands>',
            '    </settings>',
            '</unattend>',
            '',
        ].join('\r\n')
        const out = customizeUnattendedTemplate(template)
        const firstLogon = out.slice(out.indexOf('<FirstLogonCommands>'), out.indexOf('</FirstLogonCommands>'))
        expect(firstLogon).not.toContain('VBOXPOST')
        expect(firstLogon).toContain('reg.exe add')
        const specialize = out.slice(out.indexOf('pass="specialize"'), out.indexOf('pass="oobeSystem"'))
        expect(specialize).toContain('<RunSynchronous>')
        expect(specialize).toContain('do @if exist %d:\\VBOXPOST.CMD %d:\\VBOXPOST.CMD --vista-or-newer</Path>')
        // RunSynchronous は Deployment の component の中（閉じタグの前）に入る
        expect(specialize.indexOf('<RunSynchronous>')).toBeGreaterThan(specialize.indexOf('Microsoft-Windows-Deployment'))
        expect(specialize.indexOf('</RunSynchronous>')).toBeLessThan(specialize.lastIndexOf('</component>'))
        // 足した行もひな形と同じ CRLF で区切る（LF だけの行を混ぜない）
        expect(out.split('\r\n').every((line) => !line.includes('\n'))).toBe(true)
        expect(() => customizeUnattendedTemplate(template.replace('VBOXPOST', 'OTHER'))).toThrow('VBOXPOST.CMD')
        expect(() => customizeUnattendedTemplate(template.replace('Microsoft-Windows-Deployment', 'Other'))).toThrow('Deployment')
        expect(unattendedArgs(VM_DEFAULTS, { iso: 'x', passwordFile: 'y', scriptTemplate: 'D:\\t.xml' })).toContain('--script-template=D:\\t.xml')
    })

    test('撮影の日付は BIOS の時計のずれ（ms）にする。null なら合わせない・読めない日付は投げる', () => {
        const now = Date.parse('2024-01-01T00:00:00Z')
        expect(biosTimeOffsetMs('2024-01-02T00:00:00Z', now)).toBe(86400000)
        expect(biosTimeOffsetMs(null, now)).toBeNull()
        expect(() => biosTimeOffsetMs('きのう', now)).toThrow('日付として読めません')
    })

    test('VM の中の時計を合わせる命令は、Windows Update を更新元へつながらなくしてから、UTC の時刻を VM の地域の時刻に直して渡す。読めない時刻は投げる', () => {
        const lines = guestClockScript(Date.parse('2024-01-01T00:00:00Z')).split('\n')
        expect(lines.slice(0, -1).join('\n')).toContain('-Name UseWUServer -Value 1')
        expect(lines.at(-1)).toBe('Set-Date -Date ([DateTimeOffset]::FromUnixTimeMilliseconds(1704067200000).LocalDateTime)')
        expect(() => guestClockScript(Number.NaN)).toThrow('読めません')
    })

    test('showvminfo --machinereadable の行を読む（引用符付きのキーと値）', () => {
        const parsed = parseMachineReadable('name="gkill_intro_video"\r\nVMState="poweroff"\r\nmemory=8192\r\n"CfgFile"="D:\\vms\\a.vbox"')
        expect(parsed).toEqual({ name: 'gkill_intro_video', VMState: 'poweroff', memory: '8192', CfgFile: 'D:\\vms\\a.vbox' })
    })
})

test('前に撮ったものを消すのは、ハイパーバイザーの確認を通ってから', () => {
    const source = fs.readFileSync(path.resolve(__dirname, '..', 'intro_video', 'capture_vm.mjs'), 'utf8')
    const checked = source.indexOf('hypervisor.before()')
    const removed = source.indexOf('fs.rmSync(outDir')
    expect(checked).toBeGreaterThan(-1)
    expect(removed).toBeGreaterThan(checked)
})

// 台本は画面の要素を文言で探す。gkill か Vuetify の文言だけが変わると、公開した後の撮る日に初めて止まるので、ここで食い違いを見つける
describe('台本が探す画面の文言', () => {
    const root = path.resolve(__dirname, '..', '..', '..')
    const locale = (lang) => JSON.parse(fs.readFileSync(path.join(root, 'src', 'locales', `${lang}.json`), 'utf8'))
    const KEYS = {
        switchToDetail: 'SWITCH_TO_DETAIL_VIEW_TITLE',
        lifelogTitle: 'RYKV_APP_NAME',
        dashboard: 'DASHBOARD_APP_NAME',
        situation: 'PLAYING_TIMEIS_QUERY_TITLE',
        situationKeyword: 'PLAYING_TIMEIS_QUERY_KEYWORD_TITLE',
        search: 'SEARCH_TITLE',
        period: 'CALENDAR_QUERY_TITLE',
        startDate: 'CALENDAR_QUERY_START_DATE_TITLE',
        endDate: 'CALENDAR_QUERY_END_DATE_TITLE',
        calendarTab: 'KYOU_CALENDAR_DISPLAY_CALENDAR_TITLE',
        dayView: 'KYOU_CALENDAR_VIEW_DAY_TITLE',
        noResults: 'NO_RESULTS_MESSAGE',
        place: 'MAP_QUERY_TITLE',
        range: 'RANGE_TITLE',
        dnoteSettings: 'EDIT_DNOTE_TITLE',
        loading: 'DNOTE_GETTING_DATA',
    }
    const ADD_MENU_KEYS = ['ADD_DNOTE_ITEM_MENU_TITLE', 'ADD_DNOTE_LIST_MENU_TITLE', 'ADD_DNOTE_TREND_GRAPH_MENU_TITLE', 'ADD_DNOTE_CORRELATION_GRAPH_MENU_TITLE']
    // gkill の文言ではないもの（サンプルデータの値・Google マップ）と、下の別のテストで見るもの
    const NOT_GKILL = ['situationWord', 'expense', 'cameraControl', 'zoomOut', 'recordCount', 'dnoteAddMenu', 'monthPicker', 'month', 'yearPicker', 'previousYear', 'day']

    test.each([['v1_hook', HOOK_LABELS], ['v2_tour', TOUR_LABELS]])('%s の文言は src/locales と同じ', (_name, table) => {
        for (const lang of ['ja', 'en']) {
            for (const [label, value] of Object.entries(table[lang])) {
                if (NOT_GKILL.includes(label)) continue
                expect(KEYS, `${label} の文言のキーを KEYS に足す`).toHaveProperty(label)
                const text = locale(lang)[KEYS[label]]
                if (value instanceof RegExp) expect(text, `${lang} ${label}`).toMatch(value)
                else expect(value, `${lang} ${label}`).toBe(text)
            }
        }
        if (table.ja.dnoteAddMenu) {
            for (const lang of ['ja', 'en']) expect(table[lang].dnoteAddMenu).toEqual(ADD_MENU_KEYS.map((key) => locale(lang)[key]))
        }
    })

    test('件数は、行と記録の数が同じときも違うときも読める', () => {
        for (const lang of ['ja', 'en']) {
            const text = locale(lang)
            expect(`12${text.N_COUNT_ITEMS_TITLE}`).toMatch(RECORD_COUNT[lang])
            expect(text.N_ROWS_N_ITEMS_TITLE.replace('{0}', '34').replace('{1}', '12')).toMatch(RECORD_COUNT[lang])
            expect(text.NO_RESULTS_MESSAGE).not.toMatch(RECORD_COUNT[lang])
        }
    })

    test('日付選びの読み上げ名は、Vuetify の訳と同じ', async () => {
        const vuetify = await import('vuetify/locale')
        for (const [lang, month, year] of [['ja', '12月', '2026年'], ['en', 'Dec', '2026']]) {
            const names = vuetify[lang].datePicker.ariaLabel
            expect(`${month}, ${names.selectMonth}`).toMatch(TOUR_LABELS[lang].monthPicker)
            expect(TOUR_LABELS[lang].yearPicker.exec(`${year}, ${names.selectYear}`)?.[1]).toBe('2026')
            expect(TOUR_LABELS[lang].previousYear).toBe(names.previousYear)
        }
    })
})

describe('インストーラーの「追加ツール」のページ', () => {
    const labels = { setupWindow: '^ウィンドウ$', setupToolsPage: '^追加ツール$', setupNext: '次へ(N)', setupInstall: 'インストール(I)' }

    // 画面の移り変わりの代わり。screens は、出ている要素の名前の集まりを順に並べたもの（「次へ」を押すと次へ進む）
    function fakeWizard(screens) {
        const clicks = []
        let current = 0
        return {
            clicks,
            ctx: {
                fastForward: (factor, act) => act(),
                agent: {
                    async request(command, target) {
                        expect(command).toBe('uia_find')
                        expect(target.windowMatch).toBe(labels.setupWindow)
                        const found = screens[current].some((name) => (target.name ? name === target.name : new RegExp(target.nameMatch).test(name)))
                        if (!found) throw new Error('not found')
                        return { left: 0, top: 0 }
                    },
                },
                input: {
                    async click({ uia }) {
                        clicks.push(uia.name)
                        current++
                    },
                },
            },
        }
    }

    test('ページが出たら、何も選ばずに「次へ」を1回押し、「インストール」のボタンが出たところで返す', async () => {
        const { ctx, clicks } = fakeWizard([['追加ツール', '次へ(N)'], ['インストール準備完了', 'インストール(I)']])
        const install = await passToolsPage(ctx, labels, { factor: 4, showMs: 0 })
        expect(clicks).toEqual(['次へ(N)'])
        expect(install).toEqual({ windowMatch: '^ウィンドウ$', name: 'インストール(I)' })
    })

    test('ページの無いバージョンでは、「次へ」を押さずに進む', async () => {
        const { ctx, clicks } = fakeWizard([['インストール準備完了', 'インストール(I)']])
        await passToolsPage(ctx, labels, { factor: 4, showMs: 0 })
        expect(clicks).toEqual([])
    })

    test('3本目は、公開したバージョンでも開発版でもインストーラーを探せる（公開の前に下見をするため）', () => {
        for (const version of ['1.2.3', '1.2.3-dev']) {
            for (const lang of ['ja', 'en']) expect(`gkill_setup_${version}`).toMatch(new RegExp(AI_LABELS[lang].setupItem))
            expect(`gkill ${version} セットアップ`).toMatch(new RegExp(AI_LABELS.ja.setupWindow))
            expect(`Setup - gkill ${version}`).toMatch(new RegExp(AI_LABELS.en.setupWindow))
        }
    })

    test('Claude Desktop の「+」は、入力欄の高さが変わっても見つけ、文字やカーソルとは間違えない', async () => {
        const ink = { r: 110, g: 110, b: 110 }
        const paper = { r: 255, g: 255, b: 255 }
        // 「+」の中心の高さ。縦棒は中心の6つ上から5つ下まで、横棒は中心の高さで左右に広がる
        const screen = (plusY) => (x, y) => {
            if (plusY !== null && x >= 653 && x <= 654 && y >= plusY - 6 && y <= plusY + 5) return ink
            if (plusY !== null && x >= 648 && x <= 659 && (y === plusY - 1 || y === plusY)) return ink
            return x === 654 && y >= 455 && y <= 466 ? ink : paper // 横棒の無い縦の線（入力欄のカーソル）
        }
        const ctx = (at) => ({ agent: { request: async (_op, { points }) => ({ colors: points.map(([x, y]) => at(x, y)) }) } })
        for (const y of [524, 571]) expect(await findPlus(ctx(screen(y)), { x: 0, y: 0 })).toEqual({ x: 654, y })
        await expect(findPlus(ctx(screen(null)), { x: 0, y: 0 })).rejects.toThrow('見つかりません')
    })

    test('コネクタの一覧が開いたかは、一覧の幅が変わっても青いスイッチで見分け、別のメニューなら false にする', async () => {
        const ctx = (from) => ({ agent: { request: async (_op, { points }) => ({
            colors: points.map(([x]) => (from !== null && x >= from && x < from + 28 ? { r: 37, g: 125, b: 224 } : { r: 240, g: 240, b: 240 })),
        }) } })
        for (const from of [1218, 1274]) expect(await connectorListed(ctx(from), { x: 654, y: 571 })).toBe(true)
        expect(await connectorListed(ctx(null), { x: 654, y: 571 })).toBe(false)
    })

    test('Claude Desktop のお知らせの「×」を、高さが変わっても形で見つけ、文字や縦横の線では見つけない', async () => {
        const ink = { r: 27, g: 27, b: 27 }
        const paper = { r: 255, g: 255, b: 255 }
        const ctx = (isInk) => ({ agent: { request: async (_op, { points }) => ({ colors: points.map(([x, y]) => (isInk(x, y) ? ink : paper)) }) } })
        // 10 画素四方の「×」（中心は偶数の幅なので2画素。撮った画面と同じ形）
        const cross = (left, top) => (x, y) => {
            const dx = x - left, dy = y - top
            return dx >= 0 && dx < 10 && dy >= 0 && dy < 10 && (dx === dy || dx === 9 - dy)
        }
        for (const top of [77, 90]) {
            const found = await findNoticeClose(ctx(cross(1875, top)), { x: 0, y: 0 })
            expect(Math.abs(found.x - 1879.5)).toBeLessThanOrEqual(1)
            expect(Math.abs(found.y - (top + 4.5))).toBeLessThanOrEqual(1)
        }
        expect(await findNoticeClose(ctx(() => false), { x: 0, y: 0 })).toBeNull()
        expect(await findNoticeClose(ctx((x) => x === 1880), { x: 0, y: 0 })).toBeNull()
        expect(await findNoticeClose(ctx((x, y) => y === 82 || x === 1880), { x: 0, y: 0 })).toBeNull()
        expect(await findNoticeClose(ctx((x, y) => y > 80), { x: 0, y: 0 })).toBeNull()
    })

    test('台本が探すページの見出しは、gkill.iss の文言と同じ（文言だけ変えると、撮る日に初めて止まる）', () => {
        const root = path.resolve(__dirname, '..', '..', '..')
        const iss = fs.readFileSync(path.join(root, 'src', 'installer', 'windows', 'gkill.iss'), 'utf8')
        const message = (lang, key) => iss.match(new RegExp(`^${lang}\\.${key}=(.*)$`, 'm'))[1].trim()
        for (const [script, label, key] of [['v1_setup', 'setupToolsPage', 'ToolsTitle'], ['v3_ai', 'setupToolsPage', 'ToolsTitle'], ['v3_ai', 'setupAiPage', 'AITitle']]) {
            const source = fs.readFileSync(path.join(root, 'src', 'tools', 'intro_video', 'scripts', `${script}.mjs`), 'utf8')
            const patterns = [...source.matchAll(new RegExp(`^\\s+${label}: '(.*)',$`, 'gm'))].map((m) => new RegExp(m[1].replaceAll('\\\\', '\\')))
            expect(patterns, script).toHaveLength(2)
            expect(message('ja', key), script).toMatch(patterns[0])
            expect(message('en', key), script).toMatch(patterns[1])
        }
    })
})

describe('sample_ready', () => {
    // バージョンとリリースの名前はテスト用の合成値
    const zip = { name: 'gkill_sample_data_9.9.9.zip', browser_download_url: 'https://github.com/mt3hr/gkill/releases/download/v9.9.9/gkill_sample_data_9.9.9.zip' }

    test('リリースの資産からサンプルデータの zip を1つだけ選び、形の違う URL・名前は投げる', () => {
        const other = { name: 'gkill_setup_9.9.9.exe', browser_download_url: 'https://github.com/mt3hr/gkill/releases/download/v9.9.9/gkill_setup_9.9.9.exe' }
        expect(pickSampleDataAsset({ tag_name: 'v9.9.9', assets: [other, zip] })).toEqual({ name: zip.name, url: zip.browser_download_url })
        expect(() => pickSampleDataAsset({ tag_name: 'v9.9.9', assets: [other] })).toThrow('0 個')
        expect(() => pickSampleDataAsset({ tag_name: 'v9.9.9', assets: [zip, zip] })).toThrow('2 個')
        expect(() => pickSampleDataAsset({ assets: [{ ...zip, browser_download_url: 'https://example.com/gkill_sample_data_9.9.9.zip' }] })).toThrow('URL')
        expect(() => pickSampleDataAsset({ assets: [{ ...zip, browser_download_url: `${zip.browser_download_url}'; Remove-Item x` }] })).toThrow('URL')
    })

    test('VM の中でダウンロードして展開する PowerShell: 作業フォルダを作り直し、展開後に gkill_server.exe を確かめ、ディスクへ書き出してから完了を示す行を出す', () => {
        const script = sampleDataInstallScript(VM_DEFAULTS, { name: zip.name, url: zip.browser_download_url })
        expect(script).toContain(`Invoke-WebRequest -UseBasicParsing -Uri '${zip.browser_download_url}'`)
        expect(script).toContain("$ProgressPreference = 'SilentlyContinue'")
        expect(script.indexOf('Expand-Archive')).toBeLessThan(script.indexOf('gkill_server.exe'))
        expect(script).toContain(`'${sampleDataGuestHome(VM_DEFAULTS)}\\gkill_server.exe'`)
        // 止め方が電源断になっても展開したものが残るよう、完了を示す行を出す前にディスクへ書き出す
        expect(script.trim().split('\n').slice(-2)).toEqual(['Write-VolumeCache -DriveLetter C', "'sample_ready_ok'"])
        expect(() => sampleDataInstallScript(VM_DEFAULTS, { name: "x'.zip", url: zip.browser_download_url })).toThrow('想定と違います')
    })

    test('撮る直前にサンプルデータを入れ替える PowerShell: 作業フォルダを作り直して置いた zip を展開し、gkill_server.exe とバージョンを確かめて完了を示す行を出す', () => {
        const zipPath = `${VM_DEFAULTS.guestDir}\\sample_zip\\gkill_sample_data_9.9.9.zip`
        const script = sampleDataReplaceScript(VM_DEFAULTS, zipPath)
        expect(script).toContain(`Expand-Archive -Path '${zipPath}' -DestinationPath $dir`)
        expect(script.indexOf('Remove-Item -Recurse -Force $dir')).toBeLessThan(script.indexOf('Expand-Archive'))
        expect(script).not.toContain('Invoke-WebRequest')
        expect(script).toContain(`& '${sampleDataGuestHome(VM_DEFAULTS)}\\gkill_server.exe' version`)
        expect(script.trim().split('\n').at(-1)).toBe("'sample_data_ok'")
        expect(() => sampleDataReplaceScript(VM_DEFAULTS, `${VM_DEFAULTS.guestDir}\\other.zip`)).toThrow('想定と違います')
        expect(() => sampleDataReplaceScript(VM_DEFAULTS, `C:\\x'y\\gkill_sample_data_9.9.9.zip`)).toThrow('想定と違います')
    })

    test('snapshot list --machinereadable からスナップショットの名前を取り出す', () => {
        const text = [
            'SnapshotName="clean"',
            'SnapshotUUID="00000000-0000-0000-0000-000000000001"',
            'SnapshotName-1="sample_ready"',
            'SnapshotUUID-1="00000000-0000-0000-0000-000000000002"',
            'CurrentSnapshotName="sample_ready"',
        ].join('\n')
        expect(snapshotNames(text)).toEqual(['clean', 'sample_ready'])
        expect(snapshotNames('')).toEqual([])
    })

    test('英語の撮影は、台本のスナップショットに _en を付けた名前を使う（ja は台本の名前のまま、none は戻さない）', () => {
        expect(snapshotForLang('sample_ready', 'ja')).toBe('sample_ready')
        expect(snapshotForLang('sample_ready', 'en')).toBe('sample_ready_en')
        expect(snapshotForLang('none', 'en')).toBe('none')
    })

    test('AI アプリ（スナップショット ai_apps）は公式の入手元から入れ、ダウンロードする exe は署名の発行先を確かめる', () => {
        expect(AI_APPS.map((a) => a.id)).toEqual(['claude_desktop', 'chatgpt', 'antigravity', 'antigravity_ide', 'claude_code', 'codex_cli'])
        for (const app of AI_APPS) {
            expect([app.winget, app.script, app.download].filter(Boolean)).toHaveLength(1)
            if (app.download) expect(app.download.url).toMatch(/^https:\/\/(claude\.ai|storage\.googleapis\.com|edgedl\.me\.gvt1\.com)\//)
            if (app.script) expect(app.script).toMatch(/^https:\/\/(claude\.ai|chatgpt\.com)\//)
        }
        const script = aiAppsInstallScript()
        expect(script).toContain("winget install --id '9PLM9XGG6VKS' --source msstore")
        expect(script.match(/Get-AuthenticodeSignature/g)).toHaveLength(AI_APPS.filter((a) => a.download).length)
        expect(script).toContain("Invoke-RestMethod -UseBasicParsing -Uri 'https://claude.ai/install.ps1' | Invoke-Expression")
        expect(script.trim().split('\n').at(-1)).toBe("'ai_apps_done'")
    })

    test('AI アプリの結果の行を読む（1つ失敗しても残りの行は読む）', () => {
        expect(parseAiAppsResult('ai_app chatgpt ok\r\nai_app antigravity ng 署名が想定と違う: NotSigned \r\nai_apps_done\r\n')).toEqual({
            done: true,
            results: [{ id: 'chatgpt', ok: true, reason: '' }, { id: 'antigravity', ok: false, reason: '署名が想定と違う: NotSigned' }],
        })
        expect(parseAiAppsResult('').done).toBe(false)
    })
})

describe('motion', () => {
    test('ease は始めと終わりが 0 と 1 で、途中は単調に増える', () => {
        expect(easeInOut(0)).toBe(0)
        expect(easeInOut(1)).toBe(1)
        let previous = 0
        for (let i = 1; i <= 20; i++) {
            const value = easeInOut(i / 20)
            expect(value).toBeGreaterThanOrEqual(previous)
            previous = value
        }
    })

    test('マウスの軌跡は目的地で終わり、時間は距離に比例して上限・下限で切る', () => {
        const long = mousePath({ x: 0, y: 0 }, { x: 1800, y: 900 })
        expect(long.points.at(-1)).toEqual([1800, 900])
        expect(long.durationMs).toBe(1200)
        const short = mousePath({ x: 100, y: 100 }, { x: 110, y: 100 })
        expect(short.durationMs).toBe(250)
        expect(short.points).toHaveLength(25)
        expect(mousePath({ x: 5, y: 5 }, { x: 5, y: 5 }).points).toEqual([[5, 5]])
    })

    test('要素の中心を画面座標にする（描画領域の位置と devicePixelRatio）。大きさ 0・領域の外は投げる', () => {
        const viewport = { left: 0, top: 120, right: 1920, bottom: 1040 }
        expect(elementCenterOnScreen({ x: 100, y: 50, width: 200, height: 40 }, viewport)).toEqual({ x: 200, y: 190 })
        expect(elementCenterOnScreen({ x: 100, y: 50, width: 200, height: 40 }, viewport, 1.5)).toEqual({ x: 300, y: 225 })
        expect(() => elementCenterOnScreen(null, viewport)).toThrow('大きさが 0')
        expect(() => elementCenterOnScreen({ x: 0, y: 0, width: 0, height: 10 }, viewport)).toThrow('大きさが 0')
        expect(() => elementCenterOnScreen({ x: 0, y: 2000, width: 10, height: 10 }, viewport)).toThrow('描画領域の外')
        expect(rectCenter({ left: 10, top: 20, right: 31, bottom: 40 })).toEqual({ x: 21, y: 30 })
    })
})

describe('timeline', () => {
    test('録画にそろえる: 場面は録り始めに気づくまでの遅れの分ずらし、マウスの記録は最初のコマからの ms にする', () => {
        // 時刻の値はテスト用の合成値
        const aligned = alignToRecording({
            firstFrameUs: 100000000,
            startedUs: 100500000,
            scenes: [{ id: 'a', startMs: 0, endMs: 1000 }],
            track: [{ kind: 'move', x: 1, y: 2, us: 101200000 }, { kind: 'click', button: 'left', count: 1, us: 101900400 }],
        })
        expect(aligned.offsetMs).toBe(500)
        expect(aligned.scenes).toEqual([{ id: 'a', startMs: 500, endMs: 1500 }])
        expect(aligned.track).toEqual([{ t: 1200, kind: 'move', x: 1, y: 2 }, { t: 1900, kind: 'click', button: 'left', count: 1 }])
        // 録画の最初のコマより前のカーソルの位置は、最後の位置だけを 0 に寄せる
        const early = alignToRecording({
            firstFrameUs: 100000000,
            startedUs: 100400000,
            scenes: [],
            track: [{ kind: 'move', x: 1, y: 1, us: 60000000 }, { kind: 'move', x: 5, y: 6, us: 90000000 }, { kind: 'move', x: 7, y: 8, us: 100100000 }],
        })
        expect(early.track).toEqual([{ t: 0, kind: 'move', x: 5, y: 6 }, { t: 100, kind: 'move', x: 7, y: 8 }])
        // 時計が食い違う（差が負・大きすぎる）ときは、そのままずらさずに例外を投げる
        expect(() => alignToRecording({ firstFrameUs: 100500000, startedUs: 100000000, scenes: [], track: [] })).toThrow()
        expect(() => alignToRecording({ firstFrameUs: 0, startedUs: 100000000, scenes: [], track: [] })).toThrow()
    })

    function fakeClock() {
        let t = 1000
        return { now: () => t, advance: (ms) => { t += ms } }
    }

    test('場面の時刻は start() からの経過で記録する', () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        timeline.start()
        clock.advance(500)
        timeline.begin('a')
        clock.advance(1500)
        timeline.end()
        timeline.begin('b')
        clock.advance(250)
        timeline.end()
        expect(timeline.toJSON()).toEqual({ scenes: [{ id: 'a', startMs: 500, endMs: 2000 }, { id: 'b', startMs: 2000, endMs: 2250 }], fast: [] })
    })

    test('始める前・終わる前の次の場面・重複した ID・終わっていない書き出しは投げる', () => {
        const timeline = createTimeline(fakeClock().now)
        expect(() => timeline.begin('a')).toThrow('start()')
        timeline.start()
        timeline.begin('a')
        expect(() => timeline.begin('b')).toThrow('終わっていません')
        expect(() => timeline.toJSON()).toThrow('終わっていません')
        timeline.end()
        expect(() => timeline.begin('a')).toThrow('重複')
        expect(() => timeline.end()).toThrow('始まっている場面がありません')
    })

    test('runScenes は操作が早く終わった場面を holdMs まで延ばし、遅い場面はそのまま', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        const slept = []
        const sleep = async (ms) => { slept.push(ms); clock.advance(ms) }
        timeline.start()
        await runScenes([
            { id: 'fast', holdMs: 1000, act: async () => clock.advance(300) },
            { id: 'slow', holdMs: 1000, act: async () => clock.advance(1800) },
        ], {}, timeline, { now: clock.now, sleep })
        expect(slept).toEqual([700])
        expect(timeline.toJSON().scenes).toEqual([{ id: 'fast', startMs: 0, endMs: 1000 }, { id: 'slow', startMs: 1000, endMs: 2800 }])
    })
})

describe('subtitles', () => {
    test('説明文は文の終わりで分け、上限に収まる文どうしはまとめる', () => {
        expect(splitNarration('あいう。えお。', 10)).toEqual(['あいう。えお。'])
        expect(splitNarration('あいうえお。かきくけこ。', 8)).toEqual(['あいうえお。', 'かきくけこ。'])
        expect(splitNarration('  ', 8)).toEqual([])
        expect(splitNarration('Press it. Then type.', 40)).toEqual(['Press it. Then type.'])
    })

    test('長い文は読点 → 空白 → 文字数の順で分け、分けた文のかけらは前の文とまとめない', () => {
        // 1文目（短い）に2文目の頭（読点まで）が付かない
        expect(splitNarration('あい。うえおかき、くけこさしす。', 8)).toEqual(['あい。', 'うえおかき、', 'くけこさしす。'])
        expect(splitNarration('one two three four five', 9)).toEqual(['one two', 'three', 'four five'])
        // 空白で分けるときは、最後の字幕に語が少しだけ残らないよう長さをならす
        expect(splitNarration('aa bb cc dd ee', 11)).toEqual(['aa bb cc', 'dd ee'])
        expect(splitNarration('あいうえおかきくけこ', 4)).toEqual(['あいうえ', 'おかきく', 'けこ'])
        // 英語は冠詞や前置詞で終わる字幕を作らない（長さが少しそろわなくなっても、次の語と切り離さない）
        expect(splitNarration('This is a test subtitle that also checks whether a long narration is split into two subtitles on screen.', 84))
            .toEqual(['This is a test subtitle that also checks whether a long', 'narration is split into two subtitles on screen.'])
        // 句点だけが次の字幕に送られるときは前の字幕に残す
        expect(splitNarration('あいうえおかき」。', 7)).toEqual(['あいうえおかき」。'])
        expect(() => splitNarration('あ', 0)).toThrow('上限')
    })

    test('SRT と ASS の時刻の書き方', () => {
        expect(formatSrtTime(3723004)).toBe('01:02:03,004')
        expect(formatAssTime(3723004)).toBe('1:02:03.00')
        expect(formatAssTime(1239)).toBe('0:00:01.24')
        expect(() => formatSrtTime(-1)).toThrow('時刻')
        expect(toSrt([{ startMs: 0, endMs: 1500, text: 'あ' }, { startMs: 1500, endMs: 3000, text: 'い' }]))
            .toBe('1\r\n00:00:00,000 --> 00:00:01,500\r\nあ\r\n\r\n2\r\n00:00:01,500 --> 00:00:03,000\r\nい\r\n')
    })

    test('ASS は画面の大きさを動画にそろえ、本文の { } \\ を指定として読ませない', () => {
        const ass = toAss([{ startMs: 0, endMs: 1000, text: 'a{\\b}c' }], { width: 1920, height: 1080, font: 'Yu Gothic UI' })
        expect(ass).toContain('PlayResX: 1920\r\nPlayResY: 1080')
        expect(ass).toContain('Style: Default,Yu Gothic UI,')
        expect(ass).toContain('Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,a｛＼b｝c')
        expect(escapeAss('x\ny')).toBe('x y')
    })
})

// 1 ms = 1 サンプルになる形式（1000 Hz・モノラル）の WAV を作る。値はサンプルの並び
function pcm(values, sampleRate = 1000) {
    const data = Buffer.alloc(values.length * 2)
    values.forEach((v, i) => data.writeInt16LE(v, i * 2))
    return { sampleRate, channels: 1, data }
}
function samples(wav) {
    return Array.from({ length: wav.data.length / 2 }, (_, i) => wav.data.readInt16LE(i * 2))
}

describe('wav', () => {
    test('書いた WAV を読み戻せ、fmt と data 以外のチャンクは読み飛ばす', () => {
        const wav = pcm([1, -2, 3])
        const bytes = encodeWav(wav)
        expect(bytes.length).toBe(44 + 6)
        expect(samples(parseWav(bytes))).toEqual([1, -2, 3])
        // fmt の後に LIST チャンク（奇数の大きさ + パディング）が挟まっていても data を見つける
        const list = Buffer.concat([Buffer.from('LIST'), Buffer.from([3, 0, 0, 0]), Buffer.from('abc'), Buffer.from([0])])
        const withList = Buffer.concat([bytes.subarray(0, 36), list, bytes.subarray(36)])
        withList.writeUInt32LE(withList.length - 8, 4)
        expect(samples(parseWav(withList))).toEqual([1, -2, 3])
        expect(wavDurationMs(pcm([0, 0, 0, 0], 2000))).toBe(2)
    })

    test('16 ビット PCM 以外と WAV でないものは投げる', () => {
        expect(() => parseWav(Buffer.from('not a wav file'))).toThrow('WAV ではありません')
        const float = encodeWav(pcm([0]))
        float.writeUInt16LE(3, 20)
        expect(() => parseWav(float)).toThrow('16 ビット PCM')
    })

    test('間を挟んでつなぎ、各音声の開始位置を返す。形式が違えば投げる', () => {
        const { wav, offsetsMs } = joinWithGaps([pcm([1, 1]), pcm([2]), pcm([3, 3, 3])], 2)
        expect(samples(wav)).toEqual([1, 1, 0, 0, 2, 0, 0, 3, 3, 3])
        expect(offsetsMs).toEqual([0, 4, 7])
        expect(() => joinWithGaps([pcm([1]), pcm([1], 2000)], 0)).toThrow('形式の違う')
        expect(() => joinWithGaps([], 0)).toThrow('つなぐ音声')
    })

    test('いちばん大きいサンプルを指定の dBFS にそろえ、無音はそのまま', () => {
        // -6.02 dBFS ≒ 32767 の半分
        expect(samples(normalizePeak(pcm([1000, -2000, 500]), 20 * Math.log10(16384 / 32767)))).toEqual([8192, -16384, 4096])
        expect(samples(normalizePeak(pcm([0, 0]), -1))).toEqual([0, 0])
    })

    test('無音の上に置き、重なりとはみ出しは投げる', () => {
        expect(samples(placeClips([{ atMs: 3, wav: pcm([5, 6]) }, { atMs: 0, wav: pcm([7]) }], 6))).toEqual([7, 0, 0, 5, 6, 0])
        expect(() => placeClips([{ atMs: 0, wav: pcm([1, 1]) }, { atMs: 1, wav: pcm([2]) }], 6)).toThrow('重なります')
        expect(() => placeClips([{ atMs: 5, wav: pcm([1, 1]) }], 6)).toThrow('はみ出します')
    })
})

describe('narration', () => {
    test('読みの辞書は長い語から適用し、英数字の語は大文字小文字を問わず語の境目だけに適用する', () => {
        const reading = { gkill: 'ジーキル', gkill_server: 'ジーキル・サーバー', 'KFTL': 'ケーエフティーエル' }
        expect(applyReading('gkill と GKill を使う', reading)).toBe('ジーキル と ジーキル を使う')
        expect(applyReading('gkill_server を起動', reading)).toBe('ジーキル・サーバー を起動')
        // 英数字に挟まれたところには適用しない。置き換えた後の文面にもう一度は適用しない
        expect(applyReading('gkillx xgkill', reading)).toBe('gkillx xgkill')
        expect(applyReading('ジーキルとgkill', { gkill: 'gkill gkill' })).toBe('ジーキルとgkill gkill')
        expect(applyReading('a.b', { '.': '点' })).toBe('a点b')
        expect(applyReading('gkill', {})).toBe('gkill')
    })

    test('字幕と同じ区切りで、字幕の文面と読み上げの文面の対にする', () => {
        expect(planNarration('gkill を開きます。', { lang: 'ja', reading: { gkill: 'ジーキル' } }))
            .toEqual([{ text: 'gkill を開きます。', spoken: 'ジーキルを開きます。' }])
        expect(planNarration('', { lang: 'en', reading: {} })).toEqual([])
        expect(() => planNarration('a', { lang: 'fr', reading: {} })).toThrow('未対応の言語')
    })

    test('日本語の読み上げは、英数字と日本語の境目の空白だけを抜く（英数字どうしと英語は残す）', () => {
        expect(tightenSpacing('gkill は GitHub の AI アプリ', 'ja')).toBe('gkillはGitHubのAIアプリ')
        expect(tightenSpacing('Microsoft Edge で　開く', 'ja')).toBe('Microsoft Edgeで開く')
        expect(tightenSpacing('Open the app in Edge.', 'en')).toBe('Open the app in Edge.')
        expect(planNarration('gkill を開きます。', { lang: 'en', reading: {} })[0].spoken).toBe('gkill を開きます。')
    })

    test('キーは声と文面で決まり、声の表記（name・credit）では変わらない', () => {
        const plan = planNarration('あいう。', { lang: 'ja', reading: {} })
        const relabeled = { ...VOICES.ja, name: '別の表記', credit: '別のクレジット' }
        expect(cueCacheKey(relabeled, 'あ')).toBe(cueCacheKey(VOICES.ja, 'あ'))
        expect(sceneDigest(relabeled, plan)).toBe(sceneDigest(VOICES.ja, plan))
        expect(cueCacheKey({ ...VOICES.ja, speaker: 3 }, 'あ')).not.toBe(cueCacheKey(VOICES.ja, 'あ'))
        expect(sceneDigest(VOICES.ja, planNarration('あいう。', { lang: 'ja', reading: { あ: 'ア' } }))).not.toBe(sceneDigest(VOICES.ja, plan))
    })

    test('読み上げの結果が台本の場面と今の説明文に合わなければ、場面を挙げて投げる', () => {
        const narration = { a: 'あいう。', b: '' }
        const reading = {}
        const scenes = Object.fromEntries(Object.entries(narration).map(([id, text]) => [id, { digest: sceneDigest(VOICES.ja, planNarration(text, { lang: 'ja', reading })) }]))
        const manifest = { lang: 'ja', scenes }
        expect(() => checkManifest(manifest, { sceneIds: ['a', 'b'], narration, reading, lang: 'ja' })).not.toThrow()
        expect(() => checkManifest(null, { sceneIds: ['a'], narration, reading, lang: 'ja' })).toThrow('intro_video_tts -- --lang ja')
        expect(() => checkManifest({ ...manifest, lang: 'en' }, { sceneIds: ['a'], narration, reading, lang: 'ja' })).toThrow('ありません')
        expect(() => checkManifest(manifest, { sceneIds: ['a', 'b'], narration: { ...narration, a: 'かきく。' }, reading, lang: 'ja' })).toThrow('合いません（a）')
        expect(() => checkManifest(manifest, { sceneIds: ['a', 'c'], narration, reading, lang: 'ja' })).toThrow('場面 c の説明文')
    })

    test('場面を待つ長さは「前の間 + 音声 + 後の間」と台本の holdMs の長いほう', () => {
        expect(sceneHoldMs(2000)).toBe(NARRATION_LEAD_MS + 2000 + NARRATION_TAIL_MS)
        expect(sceneHoldMs(0, 1500)).toBe(1500)
        expect(sceneHoldMs(100, 60000)).toBe(60000)
        expect(withNarrationHolds([{ id: 'a', holdMs: 500 }, { id: 'b' }], { a: { durationMs: 1000 } }))
            .toEqual([{ id: 'a', holdMs: NARRATION_LEAD_MS + 1000 + NARRATION_TAIL_MS }, { id: 'b', holdMs: 0 }])
    })

    test('音声は場面の始まりから前の間の後に置き、字幕は区切りの音声の始まりから次の区切りまで出す', () => {
        const manifestScenes = {
            a: { digest: 'da', file: 'a.wav', durationMs: 2300, cues: [{ text: 'あ、', startMs: 0, endMs: 1000 }, { text: 'い。', startMs: 1000 + CUE_GAP_MS, endMs: 2300 }] },
            b: { digest: 'db', file: null, durationMs: 0, cues: [] },
        }
        const scenes = stampNarrationDigests([{ id: 'a', startMs: 1000, endMs: 5000 }, { id: 'b', startMs: 5000, endMs: 6000 }], manifestScenes)
        expect(scenes.map((scene) => scene.narrationDigest)).toEqual(['da', 'db'])
        const { clips, cues } = placeNarration(scenes, manifestScenes)
        const at = 1000 + NARRATION_LEAD_MS
        expect(clips).toEqual([{ sceneId: 'a', atMs: at, file: 'a.wav' }])
        expect(cues).toEqual([
            { sceneId: 'a', startMs: at, endMs: at + 1000 + CUE_GAP_MS, text: 'あ、' },
            { sceneId: 'a', startMs: at + 1000 + CUE_GAP_MS, endMs: at + 2300 + NARRATION_TAIL_MS / 2, text: 'い。' },
        ])
        // 撮った後に読み上げを作り直した（キーが違う）なら、長さが足りていても投げる
        expect(() => placeNarration([{ ...scenes[0], narrationDigest: 'old' }], manifestScenes)).toThrow('撮ったときと読み上げが違います（a）')
        // 場面が読み上げより短いなら投げる
        expect(() => placeNarration([{ id: 'a', narrationDigest: 'da', startMs: 0, endMs: 2000 }], manifestScenes)).toThrow('撮り直してください')
        expect(() => placeNarration([{ id: 'z', startMs: 0, endMs: 2000 }], manifestScenes)).toThrow('場面 z')
    })
})

describe('cursor', () => {
    const track = [
        { t: 0, kind: 'move', x: 100, y: 100 },
        { t: 100, kind: 'move', x: 200, y: 300 },
        { t: 150, kind: 'click', button: 'left', count: 1 },
        { t: 160, kind: 'click', button: 'left', count: 1 },
        { t: 400, kind: 'type' },
    ]

    test('記録の間は直線で補い、前後は端の位置。移動の記録が無ければ null', () => {
        const moves = movesOf(track)
        expect(cursorPositionAt(moves, -50)).toEqual({ x: 100, y: 100 })
        expect(cursorPositionAt(moves, 50)).toEqual({ x: 150, y: 200 })
        expect(cursorPositionAt(moves, 999)).toEqual({ x: 200, y: 300 })
        expect(cursorPositionAt([], 0)).toBeNull()
        // 同じ時刻の記録は後のものを使う
        expect(movesOf([{ t: 0, kind: 'move', x: 1, y: 1 }, { t: 0, kind: 'move', x: 2, y: 2 }])).toEqual([{ t: 0, x: 2, y: 2 }])
    })

    test('コマごとに位置が変わったときだけ命令を出し、指す先（hotspot）の分ずらす', () => {
        const { initial, commands } = cursorCommands(track, { fps: 10, durationMs: 300, hotspot: { x: 3, y: 3 }, ringSize: 64 })
        expect(initial).toEqual({ x: 97, y: 97 })
        const lines = commands.trim().split('\n')
        expect(lines[0]).toBe('0.100 overlay@cursor x 197, overlay@cursor y 297;')
        // 0.2 秒のコマは位置が変わらないので出さない
        expect(lines.filter((line) => line.includes('overlay@cursor'))).toHaveLength(1)
    })

    test('クリックのマークは押した位置を中心に出し、続けて押したら消さずに移す', () => {
        const { commands } = cursorCommands(track, { fps: 10, durationMs: 1000, hotspot: { x: 0, y: 0 }, ringSize: 64, ringMs: 350 })
        const ring = commands.trim().split('\n').filter((line) => line.includes('overlay@ring'))
        expect(ring).toEqual([
            '0.150 overlay@ring x 168, overlay@ring y 268;',
            '0.160 overlay@ring x 168, overlay@ring y 268;',
            `0.510 overlay@ring x ${OFFSCREEN};`,
        ])
    })

    test('移動の記録が無ければカーソルを画面の外に置く。長さと fps が不正なら投げる', () => {
        expect(cursorCommands([], { fps: 30, durationMs: 1000, hotspot: { x: 0, y: 0 }, ringSize: 64 })).toEqual({ initial: { x: OFFSCREEN, y: OFFSCREEN }, commands: '' })
        expect(() => cursorCommands([], { fps: 0, durationMs: 1000, hotspot: { x: 0, y: 0 }, ringSize: 64 })).toThrow('fps')
    })
})

describe('早送り', () => {
    // 時刻の値はテスト用の合成値
    function fakeClock() {
        let t = 1000
        return { now: () => t, advance: (ms) => { t += ms } }
    }

    test('早送りの区間を記録し、短くなる長さを数える（始まっている区間は今までの分）', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        timeline.start()
        timeline.begin('a')
        clock.advance(100)
        await fastForward(timeline, 4, async () => {
            clock.advance(400)
            expect(timeline.savedMs()).toBe(300)
        })
        clock.advance(100)
        timeline.end()
        expect(timeline.savedMs()).toBe(300)
        expect(timeline.toJSON().fast).toEqual([{ startMs: 100, endMs: 500, factor: 4 }])
    })

    test('場面の外・入れ子・倍率 1 以下・早送りを閉じずに場面を終えるのは投げる', async () => {
        const timeline = createTimeline(fakeClock().now)
        timeline.start()
        expect(() => timeline.beginFast(4)).toThrow('場面の中')
        timeline.begin('a')
        expect(() => timeline.beginFast(1)).toThrow('倍率')
        expect(() => timeline.endFast()).toThrow('早送りがありません')
        timeline.beginFast(4)
        expect(() => timeline.beginFast(4)).toThrow('早送りの中')
        expect(() => timeline.end()).toThrow('早送りが終わっていません')
        // 待つ処理が投げても区間は閉じる
        timeline.endFast()
        await expect(fastForward(timeline, 2, async () => { throw new Error('待てなかった') })).rejects.toThrow('待てなかった')
        timeline.end()
    })

    test('runScenes の holdMs は合成した後の長さで数える（早送りで短くなる分も待つ）', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        const slept = []
        const sleep = async (ms) => { slept.push(ms); clock.advance(ms) }
        timeline.start()
        await runScenes([
            // 300 ms の操作と、4 倍で短縮する 800 ms の待ち → 合成後は 500 ms なので、残り 500 ms 待つ
            { id: 'a', holdMs: 1000, act: async () => { clock.advance(300); await fastForward(timeline, 4, async () => clock.advance(800)) } },
        ], {}, timeline, { now: clock.now, sleep })
        expect(slept).toEqual([500])
        expect(compressTime(timeline.toJSON().fast, timeline.toJSON().scenes[0].endMs)).toBe(1000)
    })

    test('runScenes の settle は holdMs まで待った後に場面の中で実行する（次の画面を待つのは説明を読み終えてから）', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        const order = []
        const sleep = async (ms) => { order.push(`hold ${ms}`); clock.advance(ms) }
        timeline.start()
        await runScenes([
            { id: 'a', holdMs: 1000, act: async () => { order.push('act'); clock.advance(200) }, settle: async () => { order.push('settle'); await fastForward(timeline, 4, async () => clock.advance(2000)) } },
            { id: 'b', act: async () => { order.push('b') } },
        ], {}, timeline, { now: clock.now, sleep })
        expect(order).toEqual(['act', 'hold 800', 'settle', 'b'])
        expect(timeline.toJSON().scenes).toEqual([{ id: 'a', startMs: 0, endMs: 3000 }, { id: 'b', startMs: 3000, endMs: 3000 }])
        expect(timeline.toJSON().fast).toEqual([{ startMs: 1000, endMs: 3000, factor: 4 }])
    })

    test('minMs より早く済んだ早送りは区間に残さない', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        timeline.start()
        timeline.begin('a')
        await fastForward(timeline, 4, async () => clock.advance(1000), { minMs: 1500 })
        await fastForward(timeline, 4, async () => clock.advance(1500), { minMs: 1500 })
        timeline.end()
        expect(timeline.toJSON().fast).toEqual([{ startMs: 1000, endMs: 2500, factor: 4 }])
        expect(timeline.savedMs()).toBe(1125)
    })

    test('時刻を短縮する: 区間の前はそのまま、中は倍率分の 1、後は短くなった分だけ前へ', () => {
        const fast = [{ startMs: 1000, endMs: 5000, factor: 4 }, { startMs: 6000, endMs: 8000, factor: 2 }]
        expect(compressTime(fast, 500)).toBe(500)
        expect(compressTime(fast, 3000)).toBe(1500)
        expect(compressTime(fast, 5000)).toBe(2000)
        expect(compressTime(fast, 5500)).toBe(2500)
        expect(compressTime(fast, 7000)).toBe(3500)
        expect(compressTime(fast, 9000)).toBe(5000)
        expect(compressTime([], 1234)).toBe(1234)
        const applied = applyFastForward({
            scenes: [{ id: 'a', startMs: 0, endMs: 5500, narrationDigest: 'x' }],
            track: [{ t: 3000, kind: 'move', x: 1, y: 2 }],
            durationMs: 9000,
            fast,
        })
        expect(applied.scenes).toEqual([{ id: 'a', startMs: 0, endMs: 2500, narrationDigest: 'x' }])
        expect(applied.track).toEqual([{ t: 1500, kind: 'move', x: 1, y: 2 }])
        expect(applied.durationMs).toBe(5000)
        expect(applied.spans).toEqual([{ startMs: 1000, endMs: 2000, factor: 4 }, { startMs: 3000, endMs: 4000, factor: 2 }])
    })

    test('重なる区間・逆の区間・倍率 1 以下は投げる', () => {
        expect(() => checkFast([{ startMs: 0, endMs: 2000, factor: 2 }, { startMs: 1000, endMs: 3000, factor: 2 }])).toThrow('重なって')
        expect(() => checkFast([{ startMs: 2000, endMs: 1000, factor: 2 }])).toThrow('逆')
        expect(() => checkFast([{ startMs: 0, endMs: 1000, factor: 1 }])).toThrow('倍率')
    })

    test('録画にそろえるとき、早送りの区間も同じだけずらす', () => {
        const aligned = alignToRecording({
            firstFrameUs: 100000000, startedUs: 100500000, scenes: [], track: [], fast: [{ startMs: 1000, endMs: 2000, factor: 4 }],
        })
        expect(aligned.fast).toEqual([{ startMs: 1500, endMs: 2500, factor: 4 }])
    })

    test('setpts の式は compressTime と同じ短縮のしかたを、録画の最初のコマを 0 とした秒で書く', () => {
        const fast = [{ startMs: 1000, endMs: 5000, factor: 4 }, { startMs: 6000, endMs: 8000, factor: 2 }]
        expect(fastSetptsExpr(fast)).toBe('((PTS-STARTPTS)*TB-clip((PTS-STARTPTS)*TB-1.000,0,4.000)*0.750000-clip((PTS-STARTPTS)*TB-6.000,0,2.000)*0.500000)/TB')
    })

    test('早送りの表示は短縮した後の区間に右上へ出し、長さ 0 の区間は出さない', () => {
        const ass = toBadgeAss([{ startMs: 1000, endMs: 2000, factor: 8 }, { startMs: 3000, endMs: 3000, factor: 4 }], { width: 1920, height: 1080, font: 'Meiryo', label: '早送り' })
        expect(ass).toContain('Style: Badge,Meiryo,40,')
        expect(ass).toContain(',9,40,40,40,1')
        const events = ass.split('\r\n').filter((line) => line.startsWith('Dialogue:'))
        expect(events).toEqual(['Dialogue: 0,0:00:01.00,0:00:02.00,Badge,,0,0,0,,早送り ×8'])
    })

    test('切る区間（badge: false）は大きな倍率で短縮して、表示を出さない', async () => {
        const clock = fakeClock()
        const timeline = createTimeline(clock.now)
        timeline.start()
        timeline.begin('a')
        await fastForward(timeline, 1000, async () => clock.advance(2000), { badge: false })
        clock.advance(1000)
        timeline.end()
        const { fast, scenes } = timeline.toJSON()
        expect(fast).toEqual([{ startMs: 0, endMs: 2000, factor: 1000, badge: false }])
        const applied = applyFastForward({ scenes, track: [], durationMs: 3000, fast })
        expect(applied.durationMs).toBe(1002)
        expect(applied.spans).toEqual([{ startMs: 0, endMs: 2, factor: 1000, badge: false }])
        const ass = toBadgeAss(applied.spans, { width: 1920, height: 1080, font: 'Meiryo', label: '早送り' })
        expect(ass.split('\r\n').filter((line) => line.startsWith('Dialogue:'))).toEqual([])
    })
})

describe('compose', () => {
    test('ffmpeg の引数: 一定のコマ数に直してから早送りの表示とカーソルを重ね、埋め込みあり・なしの2本を同じ長さで出す', () => {
        const args = composeFfmpegArgs({
            takeFile: 'D:\\takes\\take.mkv', cursorPng: 'cursor.png', ringPng: 'ring.png', commandsFile: 'cursor.cmd', assFile: 'subtitles.ass',
            audioFile: 'narration.wav', initial: { x: 10, y: 20 }, fps: 30, durationMs: 4500, plainOut: 'D:\\out\\a.mp4', subbedOut: 'D:\\out\\a.subbed.mp4',
        })
        const filter = args[args.indexOf('-filter_complex') + 1]
        expect(filter).toContain('[0:v]fps=30,sendcmd=f=cursor.cmd')
        // 読み上げは 4 番目の入力。48 kHz のステレオにそろえて両方の出力へ分ける
        expect(args[args.indexOf('narration.wav') - 1]).toBe('-i')
        expect(filter).toContain('[3:a]aresample=48000,aformat=channel_layouts=stereo,asplit[aplain][asubbed]')
        expect(args.filter((a) => a === '[aplain]' || a === '[asubbed]')).toEqual(['[aplain]', '[asubbed]'])
        expect(filter.indexOf('overlay@ring')).toBeLessThan(filter.indexOf('overlay@cursor'))
        expect(filter).toContain('overlay@cursor=x=10:y=20:')
        expect(filter).toContain('ass=subtitles.ass')
        // フィルターの中には Windows のパスを書かない（: と \\ のエスケープを避けて相対で渡す）
        expect(filter).not.toMatch(/[A-Z]:\\/)
        expect(args.filter((a) => a === '-t').length).toBe(2)
        expect(args[args.indexOf('-t') + 1]).toBe('4.500')
        expect(args.at(-1)).toBe('D:\\out\\a.subbed.mp4')
        // 早送りが無ければ setpts も表示も入れない
        expect(filter).not.toContain('setpts')
        expect(filter).toContain('[cursored]split[forplain][forsubbed]')
    })

    test('ffmpeg の引数: 早送りはコマ数を直す前に setpts で短縮し、表示は埋め込みあり・なしの両方に重ねる', () => {
        const fast = [{ startMs: 1000, endMs: 5000, factor: 4 }]
        const args = composeFfmpegArgs({
            takeFile: 'take.mkv', cursorPng: 'cursor.png', ringPng: 'ring.png', commandsFile: 'cursor.cmd', assFile: 'subtitles.ass',
            audioFile: 'narration.wav', initial: { x: 0, y: 0 }, fps: 30, durationMs: 2000, plainOut: 'a.mp4', subbedOut: 'a.subbed.mp4',
            fast, badgeAssFile: 'badges.ass',
        })
        const filter = args[args.indexOf('-filter_complex') + 1]
        expect(filter).toContain(`[0:v]setpts='${fastSetptsExpr(fast)}',fps=30,sendcmd=f=cursor.cmd[base]`)
        expect(filter).toContain('[cursored]ass=badges.ass,split[forplain][forsubbed]')
    })

    test('テイクをつなぐ: 字幕は前のテイクの長さの分だけ後ろへずらす', () => {
        // 時刻の値はテスト用の合成値
        const joined = joinCues([
            { durationMs: 10000, cues: [{ sceneId: 'a', startMs: 600, endMs: 4000, text: 'つかみ' }] },
            { durationMs: 20000, cues: [{ sceneId: 'b', startMs: 600, endMs: 3000, text: '本編1' }, { sceneId: 'b', startMs: 3000, endMs: 5000, text: '本編2' }] },
        ])
        expect(joined.durationMs).toBe(30000)
        expect(joined.cues.map((cue) => [cue.startMs, cue.endMs, cue.text])).toEqual([[600, 4000, 'つかみ'], [10600, 13000, '本編1'], [13000, 15000, '本編2']])
        // 1本目はつかみ → 本編の順
        expect(VIDEOS.v1).toEqual(['v1_hook', 'v1_setup'])
        expect(VIDEOS.v2).toEqual(['v2_tour'])
        expect(VIDEOS.v3).toEqual(['v3_ai'])
        // テイクの名前が動画の名前と同じだと、テイクの合成とつないだ結果が同じフォルダ（build/video/out/<名前>/）に書かれる
        const takes = Object.values(VIDEOS).flat()
        expect(takes.filter((take) => Object.hasOwn(VIDEOS, take))).toEqual([])
    })

    test('チャプター: 見出しのある場面の最初の字幕から始まり、最初は 0:00、秒の端数は切り捨てる', () => {
        // 時刻の値はテスト用の合成値
        const cues = [
            { sceneId: 'a', startMs: 900, endMs: 5000, text: 'つかみ' },
            { sceneId: 'a', startMs: 5000, endMs: 9000, text: 'つかみ2' },
            { sceneId: 'b', startMs: 12500, endMs: 20000, text: '本編' },
            { sceneId: 'c', startMs: 25000, endMs: 30000, text: '続き（見出しなし）' },
            { sceneId: 'd', startMs: 61700, endMs: 70000, text: '締め' },
        ]
        const chapters = chaptersFromCues(cues, { a: 'はじめに', b: '本編', d: '締め' }, 3_725_000)
        expect(chapters.map((c) => [c.startMs, c.title])).toEqual([[0, 'はじめに'], [12000, '本編'], [61000, '締め']])
        expect(formatChapters(chapters)).toBe('0:00 はじめに\n0:12 本編\n1:01 締め\n')
        expect(formatChapters([{ startMs: 3_725_000, title: '長い' }])).toBe('1:02:05 長い\n')
    })

    test('チャプター: YouTube の条件（3つ以上・どれも 10 秒以上）を守れなければ止める', () => {
        const cues = [{ sceneId: 'a', startMs: 0, endMs: 1, text: '' }, { sceneId: 'b', startMs: 15000, endMs: 1, text: '' }, { sceneId: 'c', startMs: 30000, endMs: 1, text: '' }]
        expect(() => chaptersFromCues(cues, { a: 'A', b: 'B' }, 60000)).toThrow('3 つ以上')
        expect(() => chaptersFromCues(cues, { a: 'A', b: 'B', c: 'C' }, 35000)).toThrow('「C」')
        expect(chaptersFromCues(cues, { a: 'A', b: 'B', c: 'C' }, 40000)).toHaveLength(CHAPTER_RULES.minCount)
    })

    test('チャプターの見出し: ja / en で同じ場面に付き、どれも説明文のある場面で、各動画の最初の場面から始まる', () => {
        const dir = path.join(__dirname, '..', 'intro_video', 'narration')
        const read = (name) => JSON.parse(fs.readFileSync(path.join(dir, name), 'utf8'))
        const ja = read('chapters.ja.json')
        const en = read('chapters.en.json')
        expect(Object.keys(en)).toEqual(Object.keys(ja))
        const narration = read('ja.json')
        for (const sceneId of Object.keys(ja)) expect(Object.hasOwn(narration, sceneId), sceneId).toBe(true)
        for (const video of Object.keys(VIDEOS)) {
            const first = Object.keys(narration).find((id) => id.startsWith(`${video}_`))
            expect(Object.hasOwn(ja, first), first).toBe(true)
        }
    })

    test('concat に渡す並び: Windows のパスは / にし、引用符は concat の書式でエスケープする', () => {
        expect(concatList(['D:\\out\\a.mp4', "D:/out/it's.mp4"])).toBe("file 'D:/out/a.mp4'\nfile 'D:/out/it'\\''s.mp4'\n")
    })

    test('コンタクトシートは数秒おき、短い動画でも最低の枚数を並べる', () => {
        expect(contactSheetTimes(60000)).toEqual([2500, 7500, 12500, 17500, 22500, 27500, 32500, 37500, 42500, 47500, 52500, 57500])
        expect(contactSheetTimes(4000)).toHaveLength(8)
        expect(() => contactSheetTimes(0)).toThrow('長さ')
    })
})

describe('末尾のクレジット', () => {
    test('作者と、声の選定（VOICES）の表記をそのまま出す。表記の無い言語は止める', () => {
        for (const lang of ['ja', 'en']) {
            const rows = creditRows(lang)
            expect(rows.map((row) => row.lines)).toEqual([['mt3hr'], VOICES[lang].credit])
            const html = creditsHtml({ lang, iconDataUrl: 'data:image/png;base64,AAAA', width: 1920, height: 1080 })
            for (const text of ['mt3hr', PROJECT.url, ...VOICES[lang].credit]) expect(html).toContain(text)
            expect(html).toContain('id="shot"')
        }
        // 利用規約・ライセンスが求める表記（動画の中か概要欄に書く）
        expect(VOICES.ja.credit).toContain('VOICEVOX:春日部つむぎ')
        expect(VOICES.en.credit.join(' ')).toContain('CC BY 4.0')
        expect(() => creditRows('fr')).toThrow('言語')
        expect(() => creditRows('constructor')).toThrow('言語')
    })

    test('テイクと同じエンコードの設定で、無音の音声を付けて作る。長さはチャプターの下限より短い', () => {
        const encode = encodeArgs({ fps: 30, durationMs: CREDITS_MS })
        const args = creditsFfmpegArgs({ pngFile: 'credits.png', fps: 30, encode, out: 'credits.mp4' })
        expect(args.join(' ')).toContain(encode.join(' '))
        expect(args).toContain('anullsrc=r=48000:cl=stereo')
        expect(args.at(-1)).toBe('credits.mp4')
        // テイクの合成も同じ encodeArgs を使う（違うと作り直さずにつなげない）
        const take = composeFfmpegArgs({
            takeFile: 'take.mkv', cursorPng: 'cursor.png', ringPng: 'ring.png', commandsFile: 'cursor.cmd', assFile: 'subtitles.ass',
            audioFile: 'narration.wav', initial: { x: 0, y: 0 }, fps: 30, durationMs: CREDITS_MS, plainOut: 'a.mp4', subbedOut: 'b.mp4',
        })
        expect(take.join(' ').split(encode.join(' '))).toHaveLength(3)
        expect(CREDITS_MS).toBeLessThan(CHAPTER_RULES.minMs)
    })

    test('エンコードの設定が違う部品は、つなぐ前に止める', () => {
        const streams = [{ codec_name: 'h264', extradata_hash: 'SHA256:a' }]
        expect(() => checkSameStreams([{ file: 'a.mp4', streams }, { file: 'b.mp4', streams: [{ ...streams[0] }] }])).not.toThrow()
        expect(() => checkSameStreams([{ file: 'a.mp4', streams }, { file: 'b.mp4', streams: [{ ...streams[0], extradata_hash: 'SHA256:b' }] }])).toThrow('b.mp4')
    })
})

describe('YouTube 用の一式', () => {
    const read = (lang) => JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'intro_video', 'narration', `youtube.${lang}.json`), 'utf8'))

    test('文面: ja / en とも全部の動画にあり、リンク・チャプター・バージョン・声の表記が入り、YouTube の上限に収まる', () => {
        expect(Object.keys(VIDEO_FILES)).toEqual(Object.keys(VIDEOS))
        for (const lang of ['ja', 'en']) {
            const texts = read(lang)
            expect(Object.keys(texts.videos), lang).toEqual(Object.keys(VIDEOS))
            // 概要欄から案内する再生リストの名前は、実際の名前と同じ
            expect(texts.notes.some((note) => note.includes(texts.playlist.title)), lang).toBe(true)
            for (const video of Object.keys(VIDEOS)) {
                // バージョンの値はテスト用の合成値
                const description = buildDescription({ lang, video, texts, version: '9.9.9', chapters: '0:00 はじめに\n0:12 本編\n' })
                expect(() => checkYoutubeText({ title: texts.videos[video].title, description })).not.toThrow()
                for (const text of ['https://github.com/mt3hr/gkill/releases/latest', '\n0:00 はじめに\n0:12 本編\n', 'v9.9.9', 'mt3hr', ...VOICES[lang].credit]) {
                    expect(description, `${video}.${lang}`).toContain(text)
                }
            }
        }
    })

    test('YouTube が受け取らない文面は止める（長さ・< >・置き換え忘れのプレースホルダー）', () => {
        const ok = { title: 'gkill', description: 'x' }
        expect(() => checkYoutubeText({ ...ok, title: 'あ'.repeat(YOUTUBE_LIMITS.titleChars) })).not.toThrow()
        expect(() => checkYoutubeText({ ...ok, title: 'あ'.repeat(YOUTUBE_LIMITS.titleChars + 1) })).toThrow('タイトルが長すぎます')
        expect(() => checkYoutubeText({ ...ok, title: ' ' })).toThrow('空')
        // 概要欄はバイト数で数える（日本語は1文字3バイト）
        expect(() => checkYoutubeText({ ...ok, description: 'あ'.repeat(YOUTUBE_LIMITS.descriptionBytes / 2) })).toThrow('概要欄が長すぎます')
        expect(() => checkYoutubeText({ ...ok, description: 'a <b>' })).toThrow('< と >')
        expect(() => checkYoutubeText({ ...ok, description: 'gkill {version}' })).toThrow('{version}')
    })

    test('撮影のバージョンは timeline.json から読み、記録の無いテイクは飛ばし、そろっていなければ止める', () => {
        // バージョンの値はテスト用の合成値。区切りのタブは gkill_server version の出力の形
        const of = (take, version) => ({ take, sampleData: `gkill_server:\t${version}` })
        expect(captureVersion([of('v1_hook', '9.9.9'), { take: 'v1_setup' }, of('v2_tour', '9.9.9')])).toBe('9.9.9')
        expect(() => captureVersion([of('v1_hook', '9.9.9'), of('v2_tour', '9.9.8')])).toThrow('そろっていません')
        expect(() => captureVersion([{ take: 'v1_setup' }])).toThrow('記録がありません')
        expect(() => captureVersion([{ take: 'v2_tour', sampleData: 'unknown' }])).toThrow('v2_tour')
        // 公開の前の下見（開発版）で撮ったテイクが残っていたら、公開したバージョンと取り違えずに止まる
        expect(() => captureVersion([of('v1_hook', '9.9.9'), of('v2_tour', '9.9.9-dev')])).toThrow('開発版')
    })
})

describe('引数', () => {
    test('create_vm: サブコマンド・--iso・--image-index（= 区切りと空白区切り）', () => {
        expect(parseArgs(['create', '--iso', 'D:\\iso\\win.iso'])).toMatchObject({ command: 'create', iso: 'D:\\iso\\win.iso', imageIndex: null })
        expect(parseArgs(['create', '--iso=D:\\a.iso', '--image-index=2'])).toMatchObject({ iso: 'D:\\a.iso', imageIndex: 2 })
        expect(parseArgs(['snapshot', 'clean']).positional).toEqual(['clean'])
        expect(parseArgs(['sample_ready']).replace).toBe(false)
        expect(parseArgs(['sample_ready', '--replace']).replace).toBe(true)
        expect(() => parseArgs(['create', '--isoo', 'x'])).toThrow('不明な引数')
        expect(() => parseArgs(['create', '--image-index', 'x'])).toThrow('整数')
    })

    test('capture_vm: --script は必須で英小文字・数字・_ だけ（パスを渡せない）', () => {
        expect(parseCaptureArgs(['--script', 'smoke', '--snapshot=none', '--keep-running'])).toMatchObject({ script: 'smoke', lang: 'ja', snapshot: 'none', keepRunning: true })
        expect(parseCaptureArgs(['--script', 'smoke', '--lang', 'en']).lang).toBe('en')
        expect(() => parseCaptureArgs(['--script', 'smoke', '--lang', 'all'])).toThrow('--lang')
        // デフォルトは VM のウィンドウを出さない（ウィンドウの大きさが画面の大きさの指示を上書きするため）。--gui のときだけ出す
        expect(parseCaptureArgs(['--script', 'smoke']).gui).toBe(false)
        expect(parseCaptureArgs(['--script', 'smoke', '--gui']).gui).toBe(true)
        expect(parseCaptureArgs(['--script=smoke', '--date', '2024-01-01T10:00:00+09:00']).date).toBe('2024-01-01T10:00:00+09:00')
        expect(() => parseCaptureArgs([])).toThrow('--script')
        expect(parseCaptureArgs(['--script', 'v2_tour']).sampleData).toBe(null)
        // パスの区切りは OS に合わせる（Linux の CI では \ が区切りにならず、ファイル名を取り出せない）
        const zipArg = path.join('build', 'video', 'gkill_sample_data_9.9.9.zip')
        expect(parseCaptureArgs(['--script', 'v2_tour', '--sample_data', zipArg]).sampleData).toBe(zipArg)
        expect(() => parseCaptureArgs(['--script', 'v2_tour', '--sample_data', 'other.zip'])).toThrow('--sample_data')
        // 公開の前の下見では開発版の zip も使える
        expect(parseCaptureArgs(['--script', 'v2_tour', '--sample_data', 'gkill_sample_data_9.9.9-dev.zip']).sampleData).toBe('gkill_sample_data_9.9.9-dev.zip')
        expect(sampleDataReplaceScript(VM_DEFAULTS, `${VM_DEFAULTS.guestDir}\\sample_zip\\gkill_sample_data_9.9.9-dev.zip`)).toContain('gkill_sample_data_9.9.9-dev.zip')
        expect(() => parseCaptureArgs(['--script', '../x'])).toThrow('--script')
        expect(() => parseCaptureArgs(['--script', 'smoke', '--fps', '60'])).toThrow('不明な引数')
    })

    test('compose: --take か --join か --all のどれか1つ。--lang は ja / en / all（デフォルトは --take と --join が ja、--all が両方）', () => {
        expect(parseComposeArgs(['--take', 'smoke'])).toEqual({ take: 'smoke', join: null, all: false, langs: ['ja'] })
        expect(parseComposeArgs(['--join', 'v1', '--lang', 'en'])).toEqual({ take: null, join: 'v1', all: false, langs: ['en'] })
        expect(parseComposeArgs(['--join', 'v1', '--lang', 'all']).langs).toEqual(['ja', 'en'])
        expect(parseComposeArgs(['--all'])).toEqual({ take: null, join: null, all: true, langs: ['ja', 'en'] })
        expect(parseComposeArgs(['--all', '--lang=ja']).langs).toEqual(['ja'])
        expect(() => parseComposeArgs(['--all', '--take', 'smoke'])).toThrow('一緒に')
        expect(() => parseComposeArgs(['--join', 'v9'])).toThrow('--join')
        expect(() => parseComposeArgs(['--join', 'constructor'])).toThrow('--join')
        expect(() => parseComposeArgs(['--join', 'v1', '--take', 'smoke'])).toThrow('一緒に')
        expect(parseComposeArgs(['--take=smoke', '--lang=en']).langs).toEqual(['en'])
        expect(() => parseComposeArgs([])).toThrow('--take')
        expect(() => parseComposeArgs(['--take', '..\\x'])).toThrow('--take')
        expect(() => parseComposeArgs(['--take', 'smoke', '--lang', 'fr'])).toThrow('--lang')
    })

    test('youtube: --lang は ja / en / all（デフォルトは両方）', () => {
        expect(parseYoutubeArgs([])).toEqual({ langs: ['ja', 'en'] })
        expect(parseYoutubeArgs(['--lang=en'])).toEqual({ langs: ['en'] })
        expect(() => parseYoutubeArgs(['--lang', 'fr'])).toThrow('--lang')
        expect(() => parseYoutubeArgs(['--upload'])).toThrow('不明な引数')
    })

    test('tts: --lang は ja / en / all（デフォルトは両方）、--fresh でキャッシュを使わない', () => {
        expect(parseTtsArgs([])).toEqual({ langs: ['ja', 'en'], fresh: false })
        expect(parseTtsArgs(['--lang=en', '--fresh'])).toEqual({ langs: ['en'], fresh: true })
        expect(parseTtsArgs(['--lang', 'all']).langs).toEqual(['ja', 'en'])
        expect(() => parseTtsArgs(['--lang', 'fr'])).toThrow('--lang')
        expect(() => parseTtsArgs(['--voice', 'x'])).toThrow('不明な引数')
    })
})
