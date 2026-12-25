# 入力エージェント。VM の中で撮影用の利用者のサインインのたびに起動し（タスク gkill_intro_video_agent。boot.ps1 が登録）、
# ホストの capture_vm.mjs から TCP で 1行1件の JSON を受けて、本物のマウスとキーボードで操作する。
# 受けるのは NAT のゲートウェイ（= ホストの 127.0.0.1 からのポート転送）からだけ（boot.ps1 のファイアウォール規則）。
# 応答も 1行1件の JSON で、成功は {"ok":true,...}、失敗は {"ok":false,"error":"..."}。
# 録画（record_start / record_stop）もここで行う。VM の中の ffmpeg で画面をカーソルごと録り、ホストの
# ファイル受け渡しサーバー（file_desk.mjs）へ送る。命令を足したり変えたりしたら、ping の version とホストの AGENT_VERSION を上げる。
$ErrorActionPreference = 'Stop'
$script:recorder = $null
# 録画中のマウスの記録（位置・押下・文字入力と、その時刻 us）。録画にはカーソルを描かないので
# （ffmpeg の gdigrab は Windows 11 のカーソルを崩して描き、ddagrab は VM の中で動かなかった）、合成のときにこの記録から重ねる。
# 時刻 us は録画のコマの時刻と同じ時計（NowUs）で、ホストが録画の最初のコマの時刻を引いて 0 始まりにする
$script:track = $null
function Add-Track([hashtable]$entry) {
    if ($null -eq $script:track) { return }
    $entry['us'] = [GkillInput]::NowUs()
    $script:track.Add($entry)
}
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$config = Get-Content (Join-Path $dir 'guest_config.json') -Raw | ConvertFrom-Json
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes

Add-Type -TypeDefinition @'
using System;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Text;

public static class GkillInput {
    [StructLayout(LayoutKind.Sequential)] struct MOUSEINPUT { public int dx; public int dy; public uint mouseData; public uint dwFlags; public uint time; public IntPtr dwExtraInfo; }
    [StructLayout(LayoutKind.Sequential)] struct KEYBDINPUT { public ushort wVk; public ushort wScan; public uint dwFlags; public uint time; public IntPtr dwExtraInfo; }
    [StructLayout(LayoutKind.Explicit)] struct INPUTUNION { [FieldOffset(0)] public MOUSEINPUT mi; [FieldOffset(0)] public KEYBDINPUT ki; }
    [StructLayout(LayoutKind.Sequential)] struct INPUT { public uint type; public INPUTUNION u; }
    [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left; public int Top; public int Right; public int Bottom; }
    [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X; public int Y; }
    delegate bool EnumProc(IntPtr hwnd, IntPtr lParam);

    [DllImport("user32.dll")] static extern uint SendInput(uint n, INPUT[] inputs, int size);
    [DllImport("user32.dll")] static extern bool GetCursorPos(out POINT p);
    [DllImport("user32.dll")] static extern int GetSystemMetrics(int index);
    [DllImport("user32.dll")] static extern bool SetProcessDPIAware();
    [DllImport("user32.dll")] static extern IntPtr GetDC(IntPtr hwnd);
    [DllImport("user32.dll")] static extern int ReleaseDC(IntPtr hwnd, IntPtr hdc);
    [DllImport("gdi32.dll")] static extern uint GetPixel(IntPtr hdc, int x, int y);
    [DllImport("gdi32.dll")] static extern IntPtr CreateCompatibleDC(IntPtr hdc);
    [DllImport("gdi32.dll")] static extern IntPtr CreateCompatibleBitmap(IntPtr hdc, int w, int h);
    [DllImport("gdi32.dll")] static extern IntPtr SelectObject(IntPtr hdc, IntPtr obj);
    [DllImport("gdi32.dll")] static extern bool DeleteObject(IntPtr obj);
    [DllImport("gdi32.dll")] static extern bool DeleteDC(IntPtr hdc);
    [DllImport("gdi32.dll")] static extern bool BitBlt(IntPtr dst, int dx, int dy, int w, int h, IntPtr src, int sx, int sy, uint op);

    // 何点もの色を読む。画面から1点ずつ読むと1点ごとに画面の合成を待たされて遅いので、点を囲む範囲を1回でコピーしてから読む
    public static int[][] Pixels(int[] xs, int[] ys) {
        int[][] result = new int[xs.Length][];
        if (xs.Length == 0) return result;
        int left = int.MaxValue, top = int.MaxValue, right = int.MinValue, bottom = int.MinValue;
        for (int i = 0; i < xs.Length; i++) {
            left = Math.Min(left, xs[i]); right = Math.Max(right, xs[i]);
            top = Math.Min(top, ys[i]); bottom = Math.Max(bottom, ys[i]);
        }
        int w = right - left + 1, h = bottom - top + 1;
        IntPtr screen = GetDC(IntPtr.Zero), memory = CreateCompatibleDC(screen), bitmap = CreateCompatibleBitmap(screen, w, h);
        IntPtr previous = SelectObject(memory, bitmap);
        try {
            if (!BitBlt(memory, 0, 0, w, h, screen, left, top, 0x00CC0020)) throw new InvalidOperationException("BitBlt failed");
            for (int i = 0; i < xs.Length; i++) {
                uint c = GetPixel(memory, xs[i] - left, ys[i] - top);
                result[i] = new int[] { (int)(c & 0xFF), (int)((c >> 8) & 0xFF), (int)((c >> 16) & 0xFF) };
            }
        } finally {
            SelectObject(memory, previous); DeleteObject(bitmap); DeleteDC(memory); ReleaseDC(IntPtr.Zero, screen);
        }
        return result;
    }

    // 画面の1点の色（r, g, b）。UI Automation から見えないウィンドウが出たかを、ウィンドウの色で確かめるのに使う
    public static int[] Pixel(int x, int y) {
        IntPtr dc = GetDC(IntPtr.Zero);
        try {
            uint c = GetPixel(dc, x, y);
            return new int[] { (int)(c & 0xFF), (int)((c >> 8) & 0xFF), (int)((c >> 16) & 0xFF) };
        } finally {
            ReleaseDC(IntPtr.Zero, dc);
        }
    }
    [DllImport("user32.dll")] static extern bool SetProcessDpiAwarenessContext(IntPtr value);
    [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc proc, IntPtr lParam);
    [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr parent, EnumProc proc, IntPtr lParam);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr hwnd);
    [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr hwnd, out RECT rect);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr hwnd, StringBuilder name, int max);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr hwnd, StringBuilder text, int max);
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
    [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();

    const uint INPUT_MOUSE = 0, INPUT_KEYBOARD = 1;
    const uint MOUSEEVENTF_MOVE = 0x1, MOUSEEVENTF_ABSOLUTE = 0x8000;
    const uint KEYEVENTF_EXTENDEDKEY = 0x1, KEYEVENTF_KEYUP = 0x2, KEYEVENTF_UNICODE = 0x4;

    public static void DpiAware() {
        // 物理 px で座標を扱う（Per-Monitor v2 が使えなければ旧来の DPI 対応）
        try { if (SetProcessDpiAwarenessContext(new IntPtr(-4))) return; } catch (EntryPointNotFoundException) { }
        SetProcessDPIAware();
    }
    public static int[] ScreenSize() { return new int[] { GetSystemMetrics(0), GetSystemMetrics(1) }; }
    // マウスの移動は SendInput の絶対座標で送る（利用者の操作と同じ入力にする）。SetCursorPos は入力として数えられず、
    // ウィンドウなしで起動した VM では Windows がポインターを隠したままになった
    public static void MoveTo(int x, int y) {
        int w = GetSystemMetrics(0), h = GetSystemMetrics(1);
        INPUT input = new INPUT(); input.type = INPUT_MOUSE;
        input.u.mi.dx = (int)Math.Round(x * 65535.0 / Math.Max(1, w - 1));
        input.u.mi.dy = (int)Math.Round(y * 65535.0 / Math.Max(1, h - 1));
        input.u.mi.dwFlags = MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE;
        Send(input);
    }
    public static int[] Cursor() { POINT p; GetCursorPos(out p); return new int[] { p.X, p.Y }; }
    // VM の中の時計（1970 年からの µs）。ffmpeg の gdigrab がコマに付ける時刻と同じ時計
    // （試し撮りで、録画の最初のコマの時刻が単調な時計ではなくこの形だった）。差だけを使うので、撮影の日付に
    // 合わせて VM の時計をずらしてあっても困らない（VM の時計は boot.ps1 で外と合わせないようにしてある）
    public static long NowUs() { return (DateTime.UtcNow.Ticks - 621355968000000000L) / 10L; }

    static void Send(INPUT input) {
        INPUT[] inputs = new INPUT[] { input };
        if (SendInput(1, inputs, Marshal.SizeOf(typeof(INPUT))) != 1) throw new InvalidOperationException("SendInput failed: " + Marshal.GetLastWin32Error());
    }
    public static void Mouse(uint flags, uint data) {
        INPUT input = new INPUT(); input.type = INPUT_MOUSE; input.u.mi.dwFlags = flags; input.u.mi.mouseData = data; Send(input);
    }
    public static void Key(ushort vk, bool up, bool extended) {
        INPUT input = new INPUT(); input.type = INPUT_KEYBOARD; input.u.ki.wVk = vk;
        input.u.ki.dwFlags = (up ? KEYEVENTF_KEYUP : 0) | (extended ? KEYEVENTF_EXTENDEDKEY : 0); Send(input);
    }
    public static void Char(char c, bool up) {
        INPUT input = new INPUT(); input.type = INPUT_KEYBOARD; input.u.ki.wScan = c;
        input.u.ki.dwFlags = KEYEVENTF_UNICODE | (up ? KEYEVENTF_KEYUP : 0); Send(input);
    }

    static string ClassOf(IntPtr hwnd) { StringBuilder sb = new StringBuilder(256); GetClassName(hwnd, sb, sb.Capacity); return sb.ToString(); }
    static string ProcessOf(IntPtr hwnd) {
        uint pid; GetWindowThreadProcessId(hwnd, out pid);
        try { return Process.GetProcessById((int)pid).ProcessName; } catch { return ""; }
    }
    static long Area(RECT r) { return (long)(r.Right - r.Left) * (r.Bottom - r.Top); }

    // Edge の描画領域（Chrome_RenderWidgetHostHWND）の画面上の矩形。手前の Edge のウィンドウを優先し、無ければ一番大きいウィンドウ
    public static int[] EdgeViewport() {
        IntPtr target = IntPtr.Zero;
        IntPtr fg = GetForegroundWindow();
        if (fg != IntPtr.Zero && ClassOf(fg) == "Chrome_WidgetWin_1" && ProcessOf(fg) == "msedge") target = fg;
        if (target == IntPtr.Zero) {
            long best = 0;
            EnumWindows(delegate (IntPtr h, IntPtr l) {
                RECT r;
                if (IsWindowVisible(h) && ClassOf(h) == "Chrome_WidgetWin_1" && ProcessOf(h) == "msedge" && GetWindowRect(h, out r) && Area(r) > best) { best = Area(r); target = h; }
                return true;
            }, IntPtr.Zero);
        }
        if (target == IntPtr.Zero) throw new InvalidOperationException("Edge window not found");
        RECT found = new RECT(); long foundArea = 0;
        EnumChildWindows(target, delegate (IntPtr h, IntPtr l) {
            RECT r;
            if (IsWindowVisible(h) && ClassOf(h) == "Chrome_RenderWidgetHostHWND" && GetWindowRect(h, out r) && Area(r) > foundArea) { foundArea = Area(r); found = r; }
            return true;
        }, IntPtr.Zero);
        if (foundArea == 0) throw new InvalidOperationException("Edge render widget not found");
        return new int[] { found.Left, found.Top, found.Right, found.Bottom };
    }

    public static string ForegroundTitle() {
        StringBuilder sb = new StringBuilder(512); GetWindowText(GetForegroundWindow(), sb, sb.Capacity); return sb.ToString();
    }
}
'@

[GkillInput]::DpiAware()

# キーの名前 → 仮想キーコード。拡張キー（矢印など）は EXTENDEDKEY を付けて送る
$virtualKeys = @{
    ctrl = 0x11; shift = 0x10; alt = 0x12; win = 0x5B; enter = 0x0D; tab = 0x09; esc = 0x1B; space = 0x20
    backspace = 0x08; delete = 0x2E; insert = 0x2D; home = 0x24; end = 0x23; pageup = 0x21; pagedown = 0x22
    left = 0x25; up = 0x26; right = 0x27; down = 0x28; apps = 0x5D
    f1 = 0x70; f2 = 0x71; f3 = 0x72; f4 = 0x73; f5 = 0x74; f6 = 0x75; f7 = 0x76; f8 = 0x77; f9 = 0x78; f10 = 0x79; f11 = 0x7A; f12 = 0x7B
}
$extendedKeys = @('delete', 'insert', 'home', 'end', 'pageup', 'pagedown', 'left', 'up', 'right', 'down', 'win', 'apps')

function Get-VirtualKey([string]$name) {
    $key = $name.ToLowerInvariant()
    if ($virtualKeys.ContainsKey($key)) { return [uint16]$virtualKeys[$key] }
    if ($key.Length -eq 1 -and $key -match '[a-z0-9]') { return [uint16][char]$key.ToUpperInvariant() }
    throw "unknown key: $name"
}

function Send-Keys($names) {
    $codes = @($names | ForEach-Object { @{ Vk = (Get-VirtualKey $_); Ext = ($extendedKeys -contains $_.ToLowerInvariant()) } })
    foreach ($c in $codes) { [GkillInput]::Key($c.Vk, $false, $c.Ext) }
    [System.Threading.Thread]::Sleep(30)
    [array]::Reverse($codes)
    foreach ($c in $codes) { [GkillInput]::Key($c.Vk, $true, $c.Ext) }
}

function Send-Click([string]$button, [int]$count) {
    $flags = switch ($button) { 'right' { @(0x0008, 0x0010) } default { @(0x0002, 0x0004) } }
    for ($i = 0; $i -lt $count; $i++) {
        [GkillInput]::Mouse([uint32]$flags[0], 0)
        [System.Threading.Thread]::Sleep(40)
        [GkillInput]::Mouse([uint32]$flags[1], 0)
        if ($i -lt $count - 1) { [System.Threading.Thread]::Sleep(60) }
    }
}

# ホストのファイル受け渡しサーバー（file_desk.mjs）へ PUT で送る。録画は大きいので、メモリに溜めずに送る
function Send-File([string]$file, [string]$url) {
    $request = [System.Net.HttpWebRequest]::Create($url)
    $request.Method = 'PUT'
    $request.Proxy = $null
    $request.AllowWriteStreamBuffering = $false
    $request.Timeout = 600000
    $request.ReadWriteTimeout = 600000
    $source = [System.IO.File]::OpenRead($file)
    try {
        $request.ContentLength = $source.Length
        $target = $request.GetRequestStream()
        try { $source.CopyTo($target) } finally { $target.Close() }
    } finally { $source.Close() }
    $request.GetResponse().Close()
}

# 書き込み中のファイルを読む（ffmpeg が -progress を書いている最中でも開けるように共有で開く）
function Read-Shared([string]$file) {
    if (-not (Test-Path $file)) { return '' }
    $stream = [System.IO.File]::Open($file, 'Open', 'Read', 'ReadWrite')
    try { return (New-Object System.IO.StreamReader($stream)).ReadToEnd() } finally { $stream.Close() }
}

function ConvertTo-ArgumentString($list) {
    return (@($list) | ForEach-Object { $s = [string]$_; if ($s -match '[\s"]') { '"' + ($s -replace '"', '\"') + '"' } else { $s } }) -join ' '
}

# 最上位のウィンドウを名前で探す。window は名前の完全一致、windowMatch は正規表現（Edge のウィンドウの名前はページの題名で変わる）
function Find-UiaWindow($req) {
    $ae = [System.Windows.Automation.AutomationElement]
    if ($req.window) {
        $windowCondition = New-Object System.Windows.Automation.PropertyCondition($ae::NameProperty, [string]$req.window)
        $found = $ae::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, $windowCondition)
        if ($null -eq $found) { throw "window not found: $($req.window)" }
        return $found
    }
    if ($req.windowMatch) {
        foreach ($element in $ae::RootElement.FindAll([System.Windows.Automation.TreeScope]::Children, [System.Windows.Automation.Condition]::TrueCondition)) {
            if ($element.Current.Name -match [string]$req.windowMatch) { return $element }
        }
        throw "window not found: /$($req.windowMatch)/"
    }
    return $null
}

# 台本を書くときの下調べ用。最上位のウィンドウ（window / windowMatch を渡せばそのウィンドウの中）の要素を、名前・種類・位置で並べる。
# 名前の無い要素は数が多いので省く。数は max（デフォルト 300）で切る
function Get-UiaList($req) {
    $ae = [System.Windows.Automation.AutomationElement]
    $scope = Find-UiaWindow $req
    $treeScope = [System.Windows.Automation.TreeScope]::Descendants
    if ($null -eq $scope) {
        $scope = $ae::RootElement
        $treeScope = [System.Windows.Automation.TreeScope]::Children
    }
    $max = if ($req.max) { [int]$req.max } else { 300 }
    $items = New-Object System.Collections.ArrayList
    foreach ($element in $scope.FindAll($treeScope, [System.Windows.Automation.Condition]::TrueCondition)) {
        $c = $element.Current
        if ([string]::IsNullOrEmpty($c.Name)) { continue }
        $r = $c.BoundingRectangle
        $box = if ($r.IsEmpty) { $null } else { @([int]$r.Left, [int]$r.Top, [int]$r.Right, [int]$r.Bottom) }
        # メソッドの引数の中に -replace 'a', 'b' を書くと、カンマが引数の区切りとして読まれる。先に変数へ取り出す
        $type = $c.ControlType.ProgrammaticName -replace '^ControlType\.', ''
        $item = @{ name = $c.Name; type = $type; box = $box }
        [void]$items.Add($item)
        if ($items.Count -ge $max) { break }
    }
    return @{ items = @($items) }
}

# 要素を探して画面上の矩形を返す。name は名前の完全一致、nameMatch は正規表現。controlType で種類も絞れる
function Find-Uia($req) {
    $ae = [System.Windows.Automation.AutomationElement]
    $scope = Find-UiaWindow $req
    if ($null -eq $scope) { $scope = $ae::RootElement }
    $condition = [System.Windows.Automation.Condition]::TrueCondition
    if ($req.name) { $condition = New-Object System.Windows.Automation.PropertyCondition($ae::NameProperty, [string]$req.name) }
    if ($req.controlType) {
        $typeCondition = New-Object System.Windows.Automation.PropertyCondition($ae::ControlTypeProperty, [System.Windows.Automation.ControlType]::($req.controlType))
        $condition = New-Object System.Windows.Automation.AndCondition($condition, $typeCondition)
    }
    $label = if ($req.name) { [string]$req.name } else { "/$($req.nameMatch)/" }
    $element = $null
    if ($req.nameMatch) {
        foreach ($candidate in $scope.FindAll([System.Windows.Automation.TreeScope]::Descendants, $condition)) {
            if ($candidate.Current.Name -match [string]$req.nameMatch) { $element = $candidate; break }
        }
    } else {
        $element = $scope.FindFirst([System.Windows.Automation.TreeScope]::Descendants, $condition)
    }
    if ($null -eq $element) { throw "element not found: $label" }
    $r = $element.Current.BoundingRectangle
    if ($r.IsEmpty) { throw "element has no bounds: $label" }
    return @{ left = [int]$r.Left; top = [int]$r.Top; right = [int]$r.Right; bottom = [int]$r.Bottom }
}

# デフォルトのブラウザで URL を開く操作（インストーラーの「gkill を開く」・バッチの start など）も、
# 撮影用のプロファイル（リモートデバッグ付きで起動中の Edge）で開かせる。
# Edge はデフォルトのプロファイルではリモートデバッグを受け付けず（ポリシーの UserDataDir でデフォルトを差し替えても同じ）、
# デフォルトのプロファイルで開くと台本から見えない別の Edge になる。利用者の関連付けのコマンドにだけ手を入れる。
# このキーは起動から数分のうちに消される（Edge の更新の処理とみられる）ので、台本が URL を開かせる直前にも書き直す（edge_url_handler）
function Set-EdgeUrlHandler {
    $edgeExe = Join-Path ${env:ProgramFiles(x86)} 'Microsoft\Edge\Application\msedge.exe'
    $profileDir = Join-Path $dir 'edge_profile'
    $handler = 'HKCU:\SOFTWARE\Classes\MSEdgeHTM\shell\open\command'
    New-Item -Force -Path $handler | Out-Null
    Set-Item -Path $handler -Value ('"' + $edgeExe + '" --user-data-dir="' + $profileDir + '" --single-argument %1')
}

function Invoke-Op($req) {
    switch ($req.op) {
        'ping' {
            $size = [GkillInput]::ScreenSize()
            # version はホストの AGENT_VERSION（vm_commands.mjs）と揃える。古ければホストが入れ替える
            return @{ version = 17; pid = $PID; user = $env:USERNAME; screen = @{ width = $size[0]; height = $size[1] } }
        }
        'cursor' { $p = [GkillInput]::Cursor(); return @{ x = $p[0]; y = $p[1] } }
        'path' {
            $step = [int]$req.stepMs
            foreach ($point in $req.points) {
                [GkillInput]::MoveTo([int]$point[0], [int]$point[1])
                Add-Track @{ kind = 'move'; x = [int]$point[0]; y = [int]$point[1] }
                [System.Threading.Thread]::Sleep($step)
            }
            return @{}
        }
        'click' {
            $button = if ($req.button) { [string]$req.button } else { 'left' }
            $count = if ($req.count) { [int]$req.count } else { 1 }
            Add-Track @{ kind = 'click'; button = $button; count = $count }
            Send-Click $button $count
            return @{}
        }
        'mouse_down' { Add-Track @{ kind = 'down' }; [GkillInput]::Mouse(0x0002, 0); return @{} }
        'mouse_up' { Add-Track @{ kind = 'up' }; [GkillInput]::Mouse(0x0004, 0); return @{} }
        'wheel' {
            # WHEEL_DELTA = 120。正で上、負で下
            # mouseData は符号付きの値をそのまま uint のビット列で渡す（負の値を [uint32] へ型変換すると例外になる）
            [GkillInput]::Mouse(0x0800, [BitConverter]::ToUInt32([BitConverter]::GetBytes([int]$req.delta), 0))
            return @{}
        }
        'type' {
            $interval = if ($req.intervalMs) { [int]$req.intervalMs } else { 60 }
            # 文字を打っている間は Windows がポインターを隠すので、合成でも隠せるように記録する
            Add-Track @{ kind = 'type' }
            foreach ($ch in ([string]$req.text).ToCharArray()) {
                if ($ch -eq "`n") { Send-Keys @('enter') }
                else { [GkillInput]::Char($ch, $false); [GkillInput]::Char($ch, $true) }
                [System.Threading.Thread]::Sleep($interval)
            }
            return @{}
        }
        'key' { Send-Keys @($req.keys); return @{} }
        'edge_viewport' {
            $r = [GkillInput]::EdgeViewport()
            return @{ left = $r[0]; top = $r[1]; right = $r[2]; bottom = $r[3] }
        }
        'start_edge' {
            $edgeExe = Join-Path ${env:ProgramFiles(x86)} 'Microsoft\Edge\Application\msedge.exe'
            $profileDir = Join-Path $dir 'edge_profile'
            Set-EdgeUrlHandler
            $edgeArgs = @(
                "--remote-debugging-port=$($config.edgeDebugPort)",
                "--user-data-dir=`"$profileDir`"",
                '--no-first-run', '--no-default-browser-check', '--start-maximized'
            )
            if ($req.url) { $edgeArgs += [string]$req.url }
            # 入力エージェントは管理者の権限で動いている。そのまま起動すると Edge も昇格したまま動き（--do-not-de-elevate が付く）、
            # ダウンロードの「ファイルを開く」「フォルダーを開く」が何もしなくなる。
            # エクスプローラーに VBScript を開かせて、ふつうの権限で起動する
            $commandLine = '"' + $edgeExe + '" ' + ($edgeArgs -join ' ')
            $launcher = Join-Path $dir 'start_edge.vbs'
            $quote = [char]34
            [System.IO.File]::WriteAllText($launcher, 'CreateObject("WScript.Shell").Run ' + $quote + ($commandLine -replace '"', '""') + $quote + ', 1, False', [System.Text.Encoding]::Unicode)
            Start-Process -FilePath 'explorer.exe' -ArgumentList ('"' + $launcher + '"')
            $deadline = [DateTime]::UtcNow.AddSeconds(60)
            $ready = $false
            while (-not $ready -and [DateTime]::UtcNow -lt $deadline) {
                try {
                    Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 -Uri "http://127.0.0.1:$($config.edgeDebugPort)/json/version" | Out-Null
                    $ready = $true
                } catch {
                    [System.Threading.Thread]::Sleep(500)
                }
            }
            if (-not $ready) { throw 'Edge のリモートデバッグが 60 秒たっても応答しません' }
            return @{}
        }
        'edge_url_handler' { Set-EdgeUrlHandler; return @{} }
        'start_process' {
            $startArgs = @{ FilePath = [string]$req.file; PassThru = $true }
            if ($req.args) { $startArgs.ArgumentList = @($req.args) }
            if ($req.cwd) { $startArgs.WorkingDirectory = [string]$req.cwd }
            # Normal / Minimized / Hidden / Maximized。サーバのコンソールウィンドウを映さないときに Minimized を渡す
            if ($req.windowStyle) { $startArgs.WindowStyle = [string]$req.windowStyle }
            $process = Start-Process @startArgs
            return @{ pid = $process.Id }
        }
        'fetch' {
            # ホストのファイル受け渡しサーバーから作業フォルダの下の subdir へダウンロードする。同じ大きさのファイルがもうあればダウンロードしない。
            # known が 'downloads' なら利用者の「ダウンロード」へ置く（台本がエクスプローラーから開くファイル）
            if ([string]$req.known -eq 'downloads') {
                $target = Join-Path $env:USERPROFILE 'Downloads'
            } else {
                $target = Join-Path $dir ([string]$req.subdir)
            }
            New-Item -ItemType Directory -Force -Path $target | Out-Null
            $wc = New-Object System.Net.WebClient
            $wc.Proxy = $null
            $fetched = 0
            foreach ($f in $req.files) {
                $file = Join-Path $target ([string]$f.name)
                if ((Test-Path $file) -and (Get-Item $file).Length -eq [long]$f.size) { continue }
                $wc.DownloadFile([string]$f.url, $file)
                $fetched++
            }
            return @{ fetched = $fetched; dir = $target }
        }
        'record_start' {
            # 録画（ffmpeg）を始め、最初のコマが書かれるまで待って返す。引数はホストが組み立てる（guestRecordArgs）
            if ($null -ne $script:recorder -and -not $script:recorder.HasExited) { throw 'already recording' }
            $progress = [string]$req.progress
            Remove-Item -Path $progress, ([string]$req.output) -ErrorAction SilentlyContinue
            $psi = New-Object System.Diagnostics.ProcessStartInfo
            $psi.FileName = [string]$req.exe
            $psi.Arguments = ConvertTo-ArgumentString $req.args
            $psi.UseShellExecute = $false
            # 止めるときに標準入力へ q を送る（強制終了すると最後の部分が書かれない）
            $psi.RedirectStandardInput = $true
            $psi.CreateNoWindow = $true
            $script:track = New-Object System.Collections.Generic.List[object]
            $p = [GkillInput]::Cursor()
            Add-Track @{ kind = 'move'; x = $p[0]; y = $p[1] }
            $script:recorder = [System.Diagnostics.Process]::Start($psi)
            # 最初のコマを待つ秒数。デフォルトは 60。事前の空起動（ホストの warmUpRecorder）は長く待つ
            $waitSec = if ($req.timeoutSec) { [int]$req.timeoutSec } else { 60 }
            $deadline = (Get-Date).AddSeconds($waitSec)
            while ((Get-Date) -lt $deadline) {
                if ($script:recorder.HasExited) { throw "ffmpeg exited before recording (exit code $($script:recorder.ExitCode))" }
                if ((Read-Shared $progress) -match 'frame=[1-9]') {
                    # 録り始めに気づいた時刻。エンコーダーの遅れで、最初のコマの時刻より遅れる（ホストが差を測って
                    # タイムラインをずらす。ホストのタイムラインはこの応答の後から測るため）
                    return @{ pid = $script:recorder.Id; startedUs = [GkillInput]::NowUs() }
                }
                [System.Threading.Thread]::Sleep(50)
            }
            $script:recorder.Kill()
            $script:track = $null
            throw 'ffmpeg did not start recording'
        }
        'record_stop' {
            # 録画を止め、upload があればホストのファイル受け渡しサーバーへ送る
            $recorder = $script:recorder
            if ($null -eq $recorder) { throw 'not recording' }
            $script:recorder = $null
            $track = if ($null -ne $script:track) { $script:track.ToArray() } else { @() }
            $script:track = $null
            if (-not $recorder.HasExited) {
                $recorder.StandardInput.Write('q')
                $recorder.StandardInput.Flush()
            }
            if (-not $recorder.WaitForExit(300000)) { $recorder.Kill(); throw 'ffmpeg did not stop' }
            $output = [string]$req.output
            $progress = Read-Shared ([string]$req.progress)
            $frames = if ($progress -match '(?s).*frame=(\d+)') { [int]$Matches[1] } else { 0 }
            $dropped = if ($progress -match '(?s).*drop_frames=(\d+)') { [int]$Matches[1] } else { 0 }
            if ($req.upload) { Send-File $output ([string]$req.upload) }
            return @{ exitCode = $recorder.ExitCode; bytes = (Get-Item $output).Length; frames = $frames; dropped = $dropped; track = $track }
        }
        'uia_find' { return Find-Uia $req }
        'uia_list' { return Get-UiaList $req }
        'pixel' { $c = [GkillInput]::Pixel([int]$req.x, [int]$req.y); return @{ r = $c[0]; g = $c[1]; b = $c[2] } }
        'pixels' {
            # 縦や横の線の色をまとめて読む（1点ずつ問い合わせると、通信の回数の分だけ遅い）
            $xs = [int[]]@($req.points | ForEach-Object { [int]$_[0] })
            $ys = [int[]]@($req.points | ForEach-Object { [int]$_[1] })
            $out = New-Object System.Collections.ArrayList
            foreach ($c in [GkillInput]::Pixels($xs, $ys)) { [void]$out.Add(@{ r = $c[0]; g = $c[1]; b = $c[2] }) }
            return @{ colors = $out.ToArray() }
        }
        # プロセスの数と、そのうちウィンドウを出しているものの数（UI Automation と違い、アプリが起動の途中でもすぐに返る）
        'process_count' {
            $processes = @(Get-Process -Name ([string]$req.name) -ErrorAction SilentlyContinue)
            return @{ count = $processes.Count; windows = @($processes | Where-Object { $_.MainWindowHandle -ne [IntPtr]::Zero }).Count }
        }
        'foreground' { return @{ title = [GkillInput]::ForegroundTitle() } }
        default { throw "unknown op: $($req.op)" }
    }
}

$utf8 = New-Object System.Text.UTF8Encoding($false)
$listener = New-Object System.Net.Sockets.TcpListener([System.Net.IPAddress]::Any, [int]$config.agentGuestPort)
$listener.Start()
while ($true) {
    $client = $listener.AcceptTcpClient()
    try {
        $stream = $client.GetStream()
        $reader = New-Object System.IO.StreamReader($stream, $utf8)
        $writer = New-Object System.IO.StreamWriter($stream, $utf8)
        $writer.AutoFlush = $true
        $writer.NewLine = "`n"
        while ($null -ne ($line = $reader.ReadLine())) {
            try {
                $res = Invoke-Op ($line | ConvertFrom-Json)
                $res['ok'] = $true
            } catch {
                $res = @{ ok = $false; error = $_.Exception.Message }
            }
            $writer.WriteLine(($res | ConvertTo-Json -Compress -Depth 5))
        }
    } catch {
        # 接続が切れたら次の接続を待つ
    } finally {
        $client.Close()
    }
}
