// 導入動画の撮影に使う VirtualBox の VM の設定と、VBoxManage に渡す引数を組み立てる。
// ここは純粋関数だけを置く（VBoxManage を実際に呼ぶのは vbox.mjs）。
// src/tools/__tests__/intro_video.test.mjs が引数の形を固定する。
import path from 'node:path'

// VM のデフォルト値。値は撮影の要件（1080p・30fps）と VirtualBox の NAT の仕様値から決めた
export const VM_DEFAULTS = Object.freeze({
    name: 'gkill_intro_video',
    // OS 種別は ID を書かず、`VBoxManage list ostypes` の説明文から引く（findOsTypeId）
    osTypeDescription: 'Windows 11 (64-bit)',
    // メモリは Windows 11 の最小要件（4 GB、仕様値）に留める。ホストのメモリに余裕が無いまま 8 GB を渡したら、ホストが
    // ページングを続けて VM の時計が分単位で遅れ、ディスクのタイムアウトや再起動の固まりが起きた
    memoryMb: 4096,
    // CPU は 4。Hyper-V の上（WSL2 のある PC）で 2 にしたら、起動の最初（EFI の PciHostBridgeDxe の直後）で止まることが続いた
    cpus: 4,
    vramMb: 128,
    diskMb: 65536,
    width: 1920,
    height: 1080,
    fps: 30,
    guestUser: 'gkill-demo',
    // コンピューター名は利用者名と別にする。同じだと名前の解決がコンピューターの方へ行き、
    // 応答ファイルのグループ指定も Add-LocalGroupMember も利用者を見つけられなかった
    hostname: 'gkill-video-vm.localdomain',
    // 日本語版の ISO を土台にする。英語の撮影は言語パックを足したスナップショットで行う
    locale: 'ja_JP',
    country: 'JP',
    // 入力エージェント（agent.ps1）。ホスト側は 127.0.0.1 だけで受ける
    agentHostPort: 47011,
    agentGuestPort: 47011,
    // Edge のリモートデバッグ。Edge は VM の中のループバックでしか受けないので、
    // VM の中で portproxy が cdpGuestPort → 127.0.0.1:edgeDebugPort へ中継する
    cdpHostPort: 47012,
    cdpGuestPort: 9223,
    edgeDebugPort: 9222,
    // ファイル受け渡しサーバー（file_desk.mjs）。ホストの 127.0.0.1 で受け、VM からは NAT のゲートウェイ越しに使う
    // （NAT のゲートウェイへの接続はホストのループバックへ届く。ポート転送は要らない）
    fileDeskPort: 47013,
    // VM の中の作業フォルダ（boot.ps1・agent.ps1・Edge のプロファイル）
    guestDir: 'C:\\gkill_intro_video',
    // NAT のゲートウェイ。VM の中のファイアウォールはここからの接続だけを通す（VirtualBox の NAT の仕様値）
    natGateway: '10.0.2.2',
})

// VBoxManage の場所。VirtualBox のインストーラーが設定する環境変数 → デフォルトの場所 → 見つからなければ null
export function findVBoxManage(env = process.env, exists = () => false, platform = process.platform) {
    const exe = platform === 'win32' ? 'VBoxManage.exe' : 'VBoxManage'
    // つなぎ方は動いている OS ではなく platform で選ぶ（path.join は Linux では Windows のパスも `/` でつなぐ）
    const join = platform === 'win32' ? path.win32.join : path.posix.join
    const candidates = []
    for (const key of ['VBOX_MSI_INSTALL_PATH', 'VBOX_INSTALL_PATH']) {
        if (env[key]) candidates.push(join(env[key], exe))
    }
    if (platform === 'win32') {
        candidates.push(join(env.ProgramFiles || 'C:\\Program Files', 'Oracle', 'VirtualBox', exe))
    } else {
        candidates.push('/usr/bin/VBoxManage', '/usr/local/bin/VBoxManage')
    }
    return candidates.find((candidate) => exists(candidate)) ?? null
}

// `VBoxManage list ostypes` の出力から、説明文が一致する ID を返す。形はバージョンで違う:
//   7.0 まで: 「ID:」と「Description:」の2行の組が空行で区切られて並ぶ
//   7.1 から: 「ID / Description: <ID> -- <説明文>」の1行
export function findOsTypeId(listing, description) {
    let id = null
    for (const line of String(listing).split(/\r?\n/)) {
        const combined = /^ID \/ Description:\s*(\S+)\s+--\s+(.*)$/.exec(line.trim())
        if (combined) {
            if (combined[2].trim() === description) return combined[1]
            continue
        }
        const match = /^(ID|Description):\s*(.*)$/.exec(line.trim())
        if (!match) continue
        if (match[1] === 'ID') id = match[2].trim()
        else if (match[2].trim() === description && id !== null) return id
    }
    return null
}

// VM を作って設定する VBoxManage の引数の列（unattended install の前まで）。
// diskPath は VM のフォルダ（createvm の後でないと決まらない）に置くので、呼ぶ側が渡す
export function createVmCommands(cfg, { diskPath }) {
    const vm = cfg.name
    return [
        ['modifyvm', vm,
            `--memory=${cfg.memoryMb}`, `--cpus=${cfg.cpus}`, '--ioapic=on',
            '--firmware=efi', '--tpm-type=2.0',
            '--graphicscontroller=vboxsvga', `--vram=${cfg.vramMb}`,
            '--mouse=usbtablet', '--usb-xhci=on',
            '--nic1=nat',
            `--natpf1=agent,tcp,127.0.0.1,${cfg.agentHostPort},,${cfg.agentGuestPort}`,
            `--natpf1=cdp,tcp,127.0.0.1,${cfg.cdpHostPort},,${cfg.cdpGuestPort}`,
            // ホストのクリップボードとファイルを VM へ渡さない（ホストの個人情報が映らないように）
            '--clipboard-mode=disabled', '--drag-and-drop=disabled',
            '--audio-enabled=off',
            // 録画は VM の中の ffmpeg で行う（guestRecordArgs）。VirtualBox の録画は使わない
            '--recording=off',
        ],
        // Windows のセットアップはセキュアブート対応を求めるので、Microsoft の署名鍵を入れておく
        ['modifynvram', vm, 'inituefivarstore'],
        ['modifynvram', vm, 'enrollmssignatures'],
        ['modifynvram', vm, 'enrollorclpk'],
        // VM の時計をホストに合わせない（撮影の日付を固定するため）
        ['setextradata', vm, 'VBoxInternal/Devices/VMMDev/0/Config/GetHostTimeDisabled', '1'],
        ['setextradata', vm, 'GUI/LastGuestSizeHint', `${cfg.width},${cfg.height}`],
        // VM のウィンドウの大きさに合わせて画面の大きさを変えない（撮影は width x height の仕様値に固定する）
        ['setextradata', vm, 'GUI/AutoresizeGuest', 'false'],
        // ホストの I/O キャッシュを使う。切ったままだと、Hyper-V の上で動く VirtualBox（WSL2 が入った PC）では
        // ディスクの入出力が滞って AHCI のポートがリセットされ、Windows のセットアップがエラーを出さずに止まった。
        // --hostiocache は「=」の形だと「Too few parameters」でエラーになるので、値を別の引数で渡す
        ['storagectl', vm, '--name=SATA', '--add=sata', '--controller=IntelAhci', '--portcount=2', '--hostiocache', 'on'],
        ['createmedium', 'disk', `--filename=${diskPath}`, `--size=${cfg.diskMb}`, '--format=VDI'],
        ['storageattach', vm, '--storagectl=SATA', '--port=0', '--device=0', '--type=hdd', `--medium=${diskPath}`],
    ]
}

// unattended install が SYSTEM で最後に実行するコマンド。作業フォルダを作って利用者に書けるようにし、
// 起動のたびに boot.ps1（管理者の設定。後から guestcontrol で置く）を SYSTEM で実行するタスクを登録する。
// guestcontrol で実行する処理は UAC で権限を下げられるので、管理者の設定はこのタスクに任せる
export function postInstallCommand(cfg) {
    const dir = cfg.guestDir
    return [
        `mkdir ${dir}`,
        // S-1-5-32-545 = BUILTIN\Users（表示名は言語で変わるので SID で書く）
        `icacls ${dir} /grant *S-1-5-32-545:(OI)(CI)M`,
        `schtasks /create /f /tn gkill_intro_video_boot /sc onstart /ru SYSTEM /rl HIGHEST /tr "powershell.exe -NoProfile -ExecutionPolicy Bypass -File ${dir}\\boot.ps1"`,
    ].join(' & ')
}

// VirtualBox 付属の応答ファイルのひな形（UnattendedTemplates/win_nt6_unattended.xml）を撮影用に書き換える。
// ひな形は後処理（VBOXPOST.CMD: Guest Additions の導入と --post-install-command）を初回サインインの
// FirstLogonCommands で実行するが、Windows 11 の新しいバージョンではこれが実行されず、利用者も管理者グループに入らないことがあった。
// 後処理は specialize フェーズ（SYSTEM・サインインの前）の RunSynchronous へ移す。管理者への追加は boot.ps1 が毎回確かめる。
// 補助の ISO のドライブ文字は DVD の台数で変わるので、VBOXPOST.CMD のある文字を探して実行する。
// 書き換える箇所が見つからない（VirtualBox のバージョンでひな形が変わった）ときはそのまま進めずに例外を投げる
export function customizeUnattendedTemplate(xml) {
    const eol = xml.includes('\r\n') ? '\r\n' : '\n'
    const firstLogonPost = /[ \t]*<SynchronousCommand wcm:action="add">(?:(?!<\/SynchronousCommand>)[\s\S])*?VBOXPOST\.CMD(?:(?!<\/SynchronousCommand>)[\s\S])*?<\/SynchronousCommand>\r?\n/g
    const matches = xml.match(firstLogonPost) ?? []
    if (matches.length !== 1) throw new Error(`ひな形の FirstLogonCommands に VBOXPOST.CMD の行が1つではありません（${matches.length} 個）`)
    let out = xml.replace(firstLogonPost, '')

    const specialize = out.indexOf('<settings pass="specialize">')
    const deployment = specialize < 0 ? -1 : out.indexOf('<component name="Microsoft-Windows-Deployment"', specialize)
    const specializeEnd = specialize < 0 ? -1 : out.indexOf('</settings>', specialize)
    const componentEnd = deployment < 0 ? -1 : out.indexOf('</component>', deployment)
    if (deployment < 0 || componentEnd < 0 || componentEnd > specializeEnd) {
        throw new Error('ひな形の specialize フェーズに Microsoft-Windows-Deployment の component が見つかりません')
    }
    const indent = '            '
    const block = [
        `${indent}<RunSynchronous>`,
        `${indent}    <RunSynchronousCommand wcm:action="add">`,
        `${indent}        <Order>1</Order>`,
        `${indent}        <Description>VirtualBox post guest install steps (SYSTEM, gkill intro video)</Description>`,
        `${indent}        <Path>cmd.exe /c for %d in (D E F G H I J) do @if exist %d:\\VBOXPOST.CMD %d:\\VBOXPOST.CMD --vista-or-newer</Path>`,
        `${indent}    </RunSynchronousCommand>`,
        `${indent}</RunSynchronous>`,
        '',
    ].join(eol)
    const lineStart = out.lastIndexOf('\n', componentEnd) + 1
    return out.slice(0, lineStart) + block + out.slice(lineStart)
}

export function unattendedArgs(cfg, { iso, passwordFile, imageIndex = null, scriptTemplate = null }) {
    const args = ['unattended', 'install', cfg.name,
        `--iso=${iso}`,
        `--user=${cfg.guestUser}`,
        `--password-file=${passwordFile}`,
        `--full-user-name=${cfg.guestUser}`,
        `--hostname=${cfg.hostname}`,
        `--locale=${cfg.locale}`,
        `--country=${cfg.country}`,
        '--install-additions',
        `--post-install-command=${postInstallCommand(cfg)}`,
        '--start-vm=gui',
    ]
    if (imageIndex !== null) args.push(`--image-index=${imageIndex}`)
    if (scriptTemplate !== null) args.push(`--script-template=${scriptTemplate}`)
    return args
}

// 入力エージェント（vm/agent.ps1）のバージョン。ping の version がこれより古ければ、撮影の前にファイル受け渡しサーバーから入れ替える。
// agent.ps1 の命令を足したり変えたりしたら、agent.ps1 の ping の version と一緒に上げる
export const AGENT_VERSION = 17

// VM の中で録る ffmpeg の引数。VirtualBox の録画は、ホストが描くマウスカーソルを映さず、Hyper-V の上では
// 画面の更新も届かなかった（最初の1コマのまま）。gdigrab で VM の中の画面を取る。
// カーソルは描かない（gdigrab は Windows 11 のカーソルを細い線のかけらに崩して描き、カーソルを別に受け取れる ddagrab は
// 3D の無い VM で起動しなかった）。入力エージェントが録画中のマウスの位置と押下を記録し（record_stop の track）、合成のときに重ねる。
// 文字をにじませないよう可逆（-qp 0）で色を間引かずに（yuv444p）録り、圧縮は後の合成でやり直す。
// 途中で止まっても読める mkv に書く。録り始めは入力エージェントが -progress のファイルの frame= で確かめる。
// コマの時刻は gdigrab が付けた VM の中の時計の値のまま残す（-copyts）。入力エージェントのマウスの記録も同じ時計で測るので、
// ホストが最初のコマの時刻を読んで両方を 0 始まりにそろえる（timeline.mjs の alignToRecording）
export function guestRecordArgs(cfg, { output, progress }) {
    return ['-hide_banner', '-loglevel', 'error',
        '-f', 'gdigrab', '-framerate', String(cfg.fps), '-draw_mouse', '0', '-i', 'desktop',
        '-c:v', 'libx264', '-preset', 'ultrafast', '-qp', '0', '-pix_fmt', 'yuv444p',
        '-copyts', '-stats_period', '0.05', '-progress', progress, '-y', output]
}

// 入力エージェントを入れ替える PowerShell。古い入力エージェントの start_process で実行する。スナップショットに入っている入力エージェントは
// 撮り直しのたびに作ったときのバージョンへ戻り、guestcontrol（VM の中でコマンドを実行する VirtualBox の仕組み）は
// Hyper-V の上で使えなかったため、ファイル受け渡しサーバーから取り直す。
// files の URL から作業フォルダへダウンロードし、走っている入力エージェントを止めて、サインイン時のタスクから起動し直す
export function agentUpdateScript(cfg, files) {
    for (const { name, url } of files) {
        if (/['\r\n]/.test(name + url)) throw new Error(`入力エージェントの入れ替えに渡せない文字があります: ${name}`)
    }
    return [
        "$ErrorActionPreference = 'Stop'",
        `$dir = '${cfg.guestDir}'`,
        '$wc = New-Object System.Net.WebClient',
        '$wc.Proxy = $null',
        ...files.map(({ name, url }) => `$wc.DownloadFile('${url}', (Join-Path $dir '${name}'))`),
        "Get-CimInstance Win32_Process -Filter \"Name = 'powershell.exe'\" | Where-Object { $_.ProcessId -ne $PID -and $_.CommandLine -like '*agent.ps1*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }",
        "Start-ScheduledTask -TaskName 'gkill_intro_video_agent'",
    ].join('\n')
}

// サンプルデータの zip（GitHub のリリースの資産。名前にバージョンが入る）
export const SAMPLE_DATA_ASSET = /^gkill_sample_data_[0-9.]+\.zip$/
// 撮る直前に入れ替える zip（手元のファイル）。公開の前の下見では、開発版（-dev）のものも使う
export const LOCAL_SAMPLE_DATA = /^gkill_sample_data_[0-9.]+(-dev)?\.zip$/
const SAMPLE_DATA_URL = /^https:\/\/github\.com\/mt3hr\/gkill\/releases\/download\/[A-Za-z0-9._-]+\/gkill_sample_data_[0-9.]+\.zip$/

// GitHub の API（releases/latest）の応答から、サンプルデータの zip の名前と URL を選ぶ。
// 値は VM の中の PowerShell に埋め込むので、形が違えば（1つに決まらない・別の場所を指す）投げる
export function pickSampleDataAsset(release) {
    const assets = (release?.assets ?? []).filter((asset) => SAMPLE_DATA_ASSET.test(asset?.name ?? ''))
    if (assets.length !== 1) throw new Error(`リリース ${release?.tag_name ?? '?'} にサンプルデータの zip が ${assets.length} 個あります（1個のはず）`)
    const { name, browser_download_url: url } = assets[0]
    if (!SAMPLE_DATA_URL.test(url ?? '')) throw new Error(`サンプルデータの zip の URL が想定と違います: ${url}`)
    return { name, url }
}

// サンプルデータを置く VM の中の場所。zip は gkill_sample_data フォルダーごと入っている。台本の前処理はここから起動する
export function sampleDataGuestDir(cfg) {
    return `${cfg.guestDir}\\sample`
}
export function sampleDataGuestHome(cfg) {
    return `${sampleDataGuestDir(cfg)}\\gkill_sample_data`
}

// サンプルデータをダウンロードして展開する PowerShell（スナップショット sample_ready を作るときに VM の中で実行する）。
// 終わりに完了を示す行（sample_ready_ok）を出す
export function sampleDataInstallScript(cfg, { name, url }) {
    if (!SAMPLE_DATA_ASSET.test(name) || !SAMPLE_DATA_URL.test(url)) throw new Error(`サンプルデータの zip の名前か URL が想定と違います: ${name} ${url}`)
    return [
        "$ErrorActionPreference = 'Stop'",
        // 進み具合を出すと Invoke-WebRequest が何倍も遅くなる
        "$ProgressPreference = 'SilentlyContinue'",
        `$dir = '${sampleDataGuestDir(cfg)}'`,
        'if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }',
        'New-Item -ItemType Directory -Force -Path $dir | Out-Null',
        `$zip = Join-Path $dir '${name}'`,
        `Invoke-WebRequest -UseBasicParsing -Uri '${url}' -OutFile $zip`,
        'Expand-Archive -Path $zip -DestinationPath $dir',
        'Remove-Item $zip',
        ...sampleDataCheckLines(cfg),
        // スナップショットの前の止め方は電源断になることがある（電源ボタンに応えない）ので、書いたものをディスクへ出し切っておく
        'Write-VolumeCache -DriveLetter C',
        "'sample_ready_ok'",
    ].join('\n')
}

function sampleDataCheckLines(cfg) {
    return [`if (-not (Test-Path '${sampleDataGuestHome(cfg)}\\gkill_server.exe')) { throw 'zip の中に gkill_sample_data\\gkill_server.exe がありません' }`]
}

// 撮る直前に、VM の中のサンプルデータを置いた zip で入れ替える PowerShell（capture_vm.mjs の --sample_data）。
// スナップショットのサンプルデータは作ったときのバージョンのままなので、公開したバージョンを映すときに使う。
// zip は入力エージェントが作業フォルダへダウンロードしたもの。終わりに入った gkill_server のバージョンの行と完了を示す行（sample_data_ok）を出す
export function sampleDataReplaceScript(cfg, zipGuestPath) {
    const name = zipGuestPath.split('\\').pop()
    if (!LOCAL_SAMPLE_DATA.test(name) || zipGuestPath.includes("'")) throw new Error(`サンプルデータの zip の名前が想定と違います: ${zipGuestPath}`)
    return [
        "$ErrorActionPreference = 'Stop'",
        "$ProgressPreference = 'SilentlyContinue'",
        `$dir = '${sampleDataGuestDir(cfg)}'`,
        'if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }',
        'New-Item -ItemType Directory -Force -Path $dir | Out-Null',
        `Expand-Archive -Path '${zipGuestPath}' -DestinationPath $dir`,
        ...sampleDataCheckLines(cfg),
        `& '${sampleDataGuestHome(cfg)}\\gkill_server.exe' version`,
        "'sample_data_ok'",
    ].join('\n')
}

// リリース前の AI 連携の検証（src/tools/ai_clients_vm/）が使うスナップショット ai_apps に入れる AI アプリ。
// どれも公式の入手元（各社の配布ページ・Microsoft Store・winget の公式パッケージ）から取る。
//   winget: winget のパッケージ ID（source が msstore なら Store のアプリ）
//   script: 各社が配っている PowerShell のインストーラー（Claude Code・Codex CLI。利用者のホームの .local\bin へ入る）
//   download: 配布元の exe をダウンロードし、署名の発行先（signer）を確かめてから起動する（画面が出るものは VM のウィンドウで利用者が進める）
export const AI_APPS = [
    { id: 'claude_desktop', label: 'Claude Desktop', download: { url: 'https://claude.ai/api/desktop/win32/x64/exe/latest/redirect', file: 'ClaudeSetup.exe', signer: 'Anthropic' } },
    { id: 'chatgpt', label: 'ChatGPT（Codex）', winget: { id: '9PLM9XGG6VKS', source: 'msstore' } },
    // Antigravity は最新版を指す URL が無く、配布ページ（antigravity.google の Download）のリンクはバージョンごとに変わる。
    // ダウンロードできなくなったら配布ページの Windows x64 のリンクに差し替える（winget の Google.Antigravity は Google の公式ではない）
    { id: 'antigravity', label: 'Antigravity', download: { url: 'https://storage.googleapis.com/antigravity-public/antigravity-hub/2.39.0-6460267027103744/windows-x64/Antigravity-x64.exe', file: 'Antigravity-x64.exe', signer: 'Google LLC' } },
    { id: 'antigravity_ide', label: 'Antigravity IDE', download: { url: 'https://edgedl.me.gvt1.com/edgedl/release2/j0qc3/antigravity/stable/2.10.0-5643617398816768/windows-x64/Antigravity%20IDE.exe', file: 'Antigravity IDE.exe', signer: 'Google LLC' } },
    { id: 'claude_code', label: 'Claude Code', script: 'https://claude.ai/install.ps1' },
    { id: 'codex_cli', label: 'Codex CLI', script: 'https://chatgpt.com/codex/install.ps1' },
]

// AI アプリを入れる PowerShell（スナップショット ai_apps を作るときに、VM のデスクトップから ふつうの権限で実行する）。
// 1つ失敗しても残りは入れ、終わりにアプリごとの結果の行（ai_app <id> ok|ng <理由>）と完了を示す行（ai_apps_done）を出す
export function aiAppsInstallScript(apps = AI_APPS) {
    const lines = [
        "$ProgressPreference = 'SilentlyContinue'",
        "$winget = Join-Path $env:LOCALAPPDATA 'Microsoft\\WindowsApps\\winget.exe'",
        "$downloads = Join-Path $env:USERPROFILE 'Downloads'",
    ]
    for (const app of apps) {
        lines.push(`try {`)
        if (app.winget) {
            lines.push(`    & $winget install --id '${app.winget.id}' --source ${app.winget.source} --exact --silent --accept-source-agreements --accept-package-agreements`)
            // 0 は入った、-1978335189（0x8A15002B）はもう入っていて更新も無い（winget の仕様値）
            lines.push(`    if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne -1978335189) { throw "winget の終了コード $LASTEXITCODE" }`)
        } else if (app.script) {
            lines.push(`    Invoke-RestMethod -UseBasicParsing -Uri '${app.script}' | Invoke-Expression`)
        } else if (app.download) {
            lines.push(`    $file = Join-Path $downloads '${app.download.file}'`)
            lines.push(`    Invoke-WebRequest -UseBasicParsing -Uri '${app.download.url}' -OutFile $file`)
            lines.push(`    $sig = Get-AuthenticodeSignature $file`)
            lines.push(`    if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.Subject -notmatch '${app.download.signer}') { throw "署名が想定と違う: $($sig.Status) $($sig.SignerCertificate.Subject)" }`)
            lines.push(`    Start-Process -FilePath $file -Wait`)
        }
        lines.push(`    "ai_app ${app.id} ok"`)
        lines.push(`} catch { "ai_app ${app.id} ng $($_.Exception.Message)" }`)
    }
    lines.push("'ai_apps_done'")
    return lines.join('\n')
}

// aiAppsInstallScript の結果の行を読む。戻り値は { done, results: [{ id, ok, reason }] }
export function parseAiAppsResult(text) {
    const results = []
    for (const m of String(text ?? '').matchAll(/^ai_app (\S+) (ok|ng)(?: (.*))?$/gm)) {
        results.push({ id: m[1], ok: m[2] === 'ok', reason: (m[3] ?? '').trim() })
    }
    return { done: /^ai_apps_done\s*$/m.test(String(text ?? '')), results }
}

// snapshot list --machinereadable の出力から、スナップショットの名前を取り出す
export function snapshotNames(text) {
    return Object.entries(parseMachineReadable(text)).filter(([key]) => /^SnapshotName(-[0-9-]+)?$/.test(key)).map(([, value]) => value)
}

// 台本のスナップショットの、言語ごとの名前。ja は台本に書いた名前のまま、ほかの言語は「名前_言語」
// （sample_ready → sample_ready_en。言語パックを足して表示言語を切り替えたものを別に取る。README の「英語の撮影」）
export function snapshotForLang(name, lang) {
    if (name === 'none' || lang === 'ja') return name
    return `${name}_${lang}`
}

// powershell.exe -EncodedCommand に渡す形（UTF-16LE の base64。引用符の入れ子を避ける）
export function encodePowerShell(script) {
    return Buffer.from(script, 'utf16le').toString('base64')
}

// guestcontrol の共通の前置き（利用者とパスワードのファイル）
export function guestAuthArgs(cfg, passwordFile) {
    return [`--username=${cfg.guestUser}`, `--passwordfile=${passwordFile}`]
}

// VM の BIOS の時計を target に合わせるためのずれ（ms）。VM が止まっている間に modifyvm で渡す。
// target が null なら合わせない（null を返す）
export function biosTimeOffsetMs(target, nowMs) {
    if (target === null || target === undefined) return null
    const targetMs = Date.parse(target)
    if (Number.isNaN(targetMs)) throw new Error(`日付として読めません: ${target}`)
    return targetMs - nowMs
}

// VM の中の Windows の時計を合わせる PowerShell（管理者の権限が要るので、入力エージェントから実行する）。
// 動いたまま取ったスナップショットは、戻すと時計も取ったときの時刻に戻り、BIOS の時計のずれ（biosTimeOffsetMs）は効かない。
// 時計が何日も進むと Windows Update がすぐ動き出し、VM が重くなって操作も AI の検索も間に合わなくなるので、先に更新元へつながらなくする。
// サービスを無効にするだけでは Windows が十数秒で元に戻し、自動更新を止めるポリシー（boot.ps1）は Defender の定義と
// Store のアプリの更新には効かなかった。VM の中だけの設定で、スナップショットを戻せば元に戻る
export function guestClockScript(targetMs) {
    if (!Number.isSafeInteger(targetMs)) throw new Error(`時刻（ms）として読めません: ${targetMs}`)
    return [
        "$update = 'HKLM:\\SOFTWARE\\Policies\\Microsoft\\Windows\\WindowsUpdate'",
        "$store = 'HKLM:\\SOFTWARE\\Policies\\Microsoft\\WindowsStore'",
        'foreach ($key in $update, "$update\\AU", $store) { if (-not (Test-Path $key)) { New-Item -Path $key -Force | Out-Null } }',
        "foreach ($name in 'WUServer', 'WUStatusServer') { Set-ItemProperty -Path $update -Name $name -Value 'http://127.0.0.1:9' }",
        'Set-ItemProperty -Path $update -Name DoNotConnectToWindowsUpdateInternetLocations -Value 1 -Type DWord',
        'Set-ItemProperty -Path "$update\\AU" -Name UseWUServer -Value 1 -Type DWord',
        'Set-ItemProperty -Path $store -Name AutoDownload -Value 2 -Type DWord',
        'Stop-Service -Name UsoSvc, wuauserv -Force -ErrorAction SilentlyContinue',
        `Set-Date -Date ([DateTimeOffset]::FromUnixTimeMilliseconds(${targetMs}).LocalDateTime)`,
    ].join('\n')
}

// showvminfo --machinereadable の出力（key="value" の行）を読む
export function parseMachineReadable(text) {
    const out = {}
    for (const line of String(text).split(/\r?\n/)) {
        const match = /^"?([^"=]+)"?=(.*)$/.exec(line)
        if (!match) continue
        let value = match[2]
        if (value.startsWith('"') && value.endsWith('"')) value = value.slice(1, -1)
        out[match[1]] = value
    }
    return out
}
