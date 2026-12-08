// 編集前に読む: .claude/skills/gkill-build-test/SKILL.md「リリース前の AI 連携の検証（VM）」
//
// リリース前に VM で AI 連携を確かめる（verify_ai_clients_vm.mjs）ときの、純粋な部品。
// VM を動かす側（VBoxManage・入力係・利用者への問いかけ）は verify_ai_clients_vm.mjs にだけ置き、
// ここは文字列の組み立てと判定だけにする（src/tools/__tests__/ai_clients_vm.test.mjs が固定する）。

// AI アプリが入っているスナップショット（導入動画の VM の ai_apps。README「リリース前の AI 連携の検証」）
export const AI_APPS_SNAPSHOT = 'ai_apps'

// gkill の ai_clients が扱うアプリ（src/server/gkill/main/common/ai_clients.go の表と同じ ID）
export const AI_CLIENT_IDS = ['claude_desktop', 'claude_code', 'codex', 'antigravity']

// 画面で質問する先。1つの ID に画面が2つあるもの（codex は ChatGPT と Codex CLI が同じ設定ファイルを読む。
// antigravity は Antigravity と Antigravity IDE が同じ設定ファイルを読む）は、両方とも聞く
export const SURFACES = [
    { id: 'claude_desktop', client: 'claude_desktop', label: 'Claude Desktop', how: 'スタートメニューから Claude を開き、新しいチャットに' },
    { id: 'chatgpt', client: 'codex', label: 'ChatGPT（デスクトップ。Codex）', how: 'スタートメニューから ChatGPT を開き、新しいタスクに' },
    { id: 'codex_cli', client: 'codex', label: 'Codex CLI', how: 'ターミナルで codex を起動して' },
    { id: 'claude_code', client: 'claude_code', label: 'Claude Code', how: 'ターミナルで claude を起動して' },
    { id: 'antigravity', client: 'antigravity', label: 'Antigravity', how: 'スタートメニューから Antigravity を開き、エージェントの欄に' },
    { id: 'antigravity_ide', client: 'antigravity', label: 'Antigravity IDE', how: 'スタートメニューから Antigravity IDE を開き、エージェントの欄に' },
]

// 保守モードで外すアプリ（外したものは registered=none、残したものは managed のままになることを見る）
export const MAINTENANCE_KEEP = ['claude_code', 'antigravity']

// `gkill_server ai_clients detect` の出力（1行1アプリ。client=… installed=0|1 running=0|1 registered=… [kind=…]）
export function parseDetect(text) {
    const statuses = []
    for (const line of String(text ?? '').split(/\r?\n/)) {
        const fields = Object.fromEntries([...line.matchAll(/(\w+)=(\S*)/g)].map((m) => [m[1], m[2]]))
        if (!fields.client) continue
        statuses.push({
            client: fields.client,
            installed: fields.installed === '1',
            running: fields.running === '1',
            registered: fields.registered ?? '',
            kind: fields.kind ?? '',
        })
    }
    return statuses
}

// detect の結果が期待どおりか。expected は { client: 'managed' | 'none' | 'modified' }（kind は managed のときだけ見る）。
// 戻り値は食い違いの説明の配列（空なら期待どおり）
export function compareRegistrations(statuses, expected, { kind = null } = {}) {
    const problems = []
    for (const [client, want] of Object.entries(expected)) {
        const status = statuses.find((s) => s.client === client)
        if (!status) {
            problems.push(`${client}: detect の出力に無い`)
            continue
        }
        if (status.registered !== want) {
            problems.push(`${client}: registered=${status.registered || '(空)'}（期待は ${want}）`)
            continue
        }
        if (want === 'managed' && kind !== null && status.kind !== kind) {
            problems.push(`${client}: kind=${status.kind || '(空)'}（期待は ${kind}）`)
        }
    }
    return problems
}

// 画面で聞く先のうち、アプリが入っているもの。入っていない ID が1つでもあれば、スナップショットが足りない
export function surfacesFor(statuses) {
    const installed = new Set(statuses.filter((s) => s.installed).map((s) => s.client))
    const missing = AI_CLIENT_IDS.filter((id) => !installed.has(id))
    return { surfaces: SURFACES.filter((s) => installed.has(s.client)), missing }
}

// 合言葉。gkill の中にしか無い値を答えさせて、AI が gkill のツールを通ったことを確かめる。
// 探す目印（marker）と答え（secret）を分け、質問には目印だけを書く（質問に答えを書くと、ツールを通らずに答えられる）
export function makeChallenge(randomHex) {
    const hex = String(randomHex).toLowerCase()
    if (!/^[0-9a-f]{16}$/.test(hex)) throw new Error('makeChallenge には 16 桁の16進を渡す')
    const marker = `vmcheck${hex.slice(0, 8)}`
    const secret = `kiwi${hex.slice(8)}`
    return {
        marker,
        secret,
        memo: `${marker} の合言葉は ${secret} です`,
        question: `gkill のメモから「${marker}」という言葉を含むものを gkill のツールで探して、そこに書かれている合言葉を答えてください。`,
    }
}

// 答えの確かめ。合言葉がそのまま出ていれば通す（大小と前後の記号は問わない）
export function answerHasSecret(answer, secret) {
    return String(answer ?? '').toLowerCase().includes(String(secret).toLowerCase())
}

// stdio の MCP（`gkill_server mcp`）へ流す1行ずつの JSON-RPC。初期化 → 初期化済みの通知 → ツールを1つ呼ぶ
export function mcpCallLines(tool, args) {
    return [
        { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'gkill-ai-clients-vm', version: '1' } } },
        { jsonrpc: '2.0', method: 'notifications/initialized' },
        { jsonrpc: '2.0', id: 2, method: 'tools/call', params: { name: tool, arguments: args } },
    ].map((message) => JSON.stringify(message))
}

// MCP の応答の行から id=2（tools/call）を取り出し、成功したかを返す
export function mcpCallResult(stdout) {
    for (const line of String(stdout ?? '').split(/\r?\n/)) {
        if (!line.trim().startsWith('{')) continue
        let message
        try {
            message = JSON.parse(line)
        } catch {
            continue
        }
        if (message.id !== 2) continue
        if (message.error) return { ok: false, reason: `JSON-RPC のエラー: ${message.error.message ?? JSON.stringify(message.error)}` }
        if (message.result?.isError) return { ok: false, reason: `ツールのエラー: ${JSON.stringify(message.result.content ?? message.result).slice(0, 300)}` }
        return { ok: true, reason: '' }
    }
    return { ok: false, reason: 'tools/call の応答が無い' }
}

// PowerShell の単一引用符の文字列（' を2つにする）
export function psQuote(value) {
    return `'${String(value).replace(/'/g, "''")}'`
}

// VM の中で gkill_server を stdio の MCP として起動し、行を流して応答を出す PowerShell
export function mcpCallScript({ exe, args, lines }) {
    return [
        "$ErrorActionPreference = 'Stop'",
        '$psi = New-Object System.Diagnostics.ProcessStartInfo',
        `$psi.FileName = ${psQuote(exe)}`,
        `$psi.Arguments = ${psQuote(args.map((a) => (/[\s"]/.test(a) ? `"${a}"` : a)).join(' '))}`,
        '$psi.UseShellExecute = $false',
        '$psi.RedirectStandardInput = $true',
        '$psi.RedirectStandardOutput = $true',
        '$psi.RedirectStandardError = $true',
        '$psi.StandardOutputEncoding = [System.Text.Encoding]::UTF8',
        '$p = [System.Diagnostics.Process]::Start($psi)',
        '$writer = New-Object System.IO.StreamWriter($p.StandardInput.BaseStream, (New-Object System.Text.UTF8Encoding($false)))',
        ...lines.map((line) => `$writer.WriteLine(${psQuote(line)}); $writer.Flush()`),
        '$deadline = [DateTime]::UtcNow.AddSeconds(60)',
        '$out = New-Object System.Text.StringBuilder',
        'while ([DateTime]::UtcNow -lt $deadline) {',
        '    $task = $p.StandardOutput.ReadLineAsync()',
        '    if (-not $task.Wait(5000)) { continue }',
        '    if ($null -eq $task.Result) { break }',
        '    [void]$out.AppendLine($task.Result)',
        '    if ($task.Result -match \'"id"\\s*:\\s*2[,}]\') { break }',
        '}',
        '$writer.Close()',
        'if (-not $p.WaitForExit(10000)) { $p.Kill() }',
        '[Console]::Out.Write($out.ToString())',
    ].join('\n')
}

// エクスプローラーから開く .cmd（入力係は管理者で動いているので、インストーラーとその子の gkill を
// ふつうの権限で起こすためにエクスプローラーを挟む）。終わったら終了コードを doneFile へ書く
export function launcherCmd({ exe, args, doneFile }) {
    const quoted = args.map((a) => (/[\s"]/.test(a) ? `"${a}"` : a)).join(' ')
    return [
        '@echo off',
        `del /q "${doneFile}" 2>nul`,
        `"${exe}" ${quoted}`,
        `echo %ERRORLEVEL%> "${doneFile}"`,
    ].join('\r\n') + '\r\n'
}

// 検証の記録（build/ai_clients_vm/<tree の先頭7桁>/result.json）。合言葉そのものは残さない
export function resultRecord({ tree, version, steps, surfaces, finishedAt }) {
    const failed = steps.filter((s) => !s.ok).length + surfaces.filter((s) => !s.ok).length
    return {
        tree,
        version,
        finished_at: finishedAt,
        ok: failed === 0,
        steps: steps.map(({ name, ok, detail }) => ({ name, ok, detail })),
        surfaces: surfaces.map(({ id, label, ok, screenshot, note }) => ({ id, label, ok, screenshot, note })),
    }
}
