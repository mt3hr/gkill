# VM の起動のたびに SYSTEM で実行される（unattended install の後処理が登録したタスク gkill_intro_video_boot）。
# 管理者の権限が要る設定だけをここに置く（guestcontrol で実行する処理は UAC で権限を下げられるため）。
# 何度実行しても同じ結果になるように書く。設定値は guest_config.json（ホストの create_vm.mjs が置く）から読む。
$ErrorActionPreference = 'Continue'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
Start-Transcript -Path (Join-Path $dir 'boot.log') -Append | Out-Null
$config = Get-Content (Join-Path $dir 'guest_config.json') -Raw | ConvertFrom-Json

function Set-Reg([string]$Path, [string]$Name, $Value, [string]$Type = 'DWord') {
    if (-not (Test-Path $Path)) { New-Item -Path $Path -Force | Out-Null }
    New-ItemProperty -Path $Path -Name $Name -Value $Value -PropertyType $Type -Force | Out-Null
}

# 1. 入力エージェントと CDP の受信ポート。NAT のゲートウェイ（= ホストの 127.0.0.1 からのポート転送）からだけ受ける
$rules = @(
    @{ Name = 'gkill_intro_video_agent'; Port = [int]$config.agentGuestPort },
    @{ Name = 'gkill_intro_video_cdp'; Port = [int]$config.cdpGuestPort }
)
foreach ($rule in $rules) {
    Remove-NetFirewallRule -Name $rule.Name -ErrorAction SilentlyContinue
    New-NetFirewallRule -Name $rule.Name -DisplayName $rule.Name -Direction Inbound -Protocol TCP `
        -LocalPort $rule.Port -RemoteAddress $config.natGateway -Action Allow -Profile Any | Out-Null
}
# Edge のリモートデバッグはループバックでしか受けないので、外向きのポートから中継する
netsh interface portproxy delete v4tov4 listenaddress=0.0.0.0 listenport=$($config.cdpGuestPort) 2>$null | Out-Null
netsh interface portproxy add v4tov4 listenaddress=0.0.0.0 listenport=$($config.cdpGuestPort) connectaddress=127.0.0.1 connectport=$($config.edgeDebugPort) | Out-Null

# 2. 時計をインターネットに合わせない（撮影の日付はホストが VM の BIOS の時計で決める）
Set-Service -Name w32time -StartupType Disabled -ErrorAction SilentlyContinue
Stop-Service -Name w32time -Force -ErrorAction SilentlyContinue

# 3. 撮影用の利用者を管理者にする。無人インストールの応答ファイルのグループ指定が、Windows 11 の新しいバージョンでは
#    効かないことがあった（利用者が Users だけになり、この VM に使える管理者がいなくなる）。
#    S-1-5-32-544 = BUILTIN\Administrators（表示名は言語で変わるので SID で引く）。反映は次のサインインから。
#    利用者は名前ではなく Get-LocalUser のオブジェクト（SID）で渡す。コンピューター名と同じ名前だと
#    名前の解決がコンピューターの方へ行き、MemberNotFound で失敗した
$admins = Get-LocalGroup -SID 'S-1-5-32-544'
$demoUser = Get-LocalUser -Name $config.user
if (-not (Get-LocalGroupMember -Group $admins | Where-Object { $_.SID -eq $demoUser.SID })) {
    Add-LocalGroupMember -Group $admins -Member $demoUser
}

# 自動サインイン（使い捨ての VM の、撮影専用の利用者）
$winlogon = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon'
Set-Reg $winlogon 'AutoAdminLogon' '1' 'String'
Set-Reg $winlogon 'DefaultUserName' $config.user 'String'
Set-Reg $winlogon 'DefaultPassword' $config.password 'String'
Set-Reg $winlogon 'DefaultDomainName' $env:COMPUTERNAME 'String'
Remove-ItemProperty -Path $winlogon -Name 'AutoLogonCount' -ErrorAction SilentlyContinue

# 4. 入力エージェントをサインインのたびに起動する（対話のセッションで。管理者のウィンドウにも入力を届けるため最上位の権限）
$agentPath = Join-Path $dir 'agent.ps1'
$action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$agentPath`""
# 利用者は「コンピューター名\利用者名」で指定する。名前だけ（SID を渡しても内部で名前に戻る）だと、
# コンピューター名と同じ名前のときに 0x80070057（パラメーターが間違っています）で登録できなかった
$qualifiedUser = "$env:COMPUTERNAME\$($config.user)"
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $qualifiedUser
$principal = New-ScheduledTaskPrincipal -UserId $qualifiedUser -LogonType Interactive -RunLevel Highest
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName 'gkill_intro_video_agent' -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null

# 5. 撮影を邪魔するものを止める（更新の自動再起動・ロック画面・スリープ・通知・おすすめ・ウィジェット）
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' 'NoAutoUpdate' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' 'NoAutoRebootWithLoggedOnUsers' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Personalization' 'NoLockScreen' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent' 'DisableWindowsConsumerFeatures' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent' 'DisableSoftLanding' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CurrentVersion\PushNotifications' 'NoToastApplicationNotification' 1
Set-Reg 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh' 'AllowNewsAndInterests' 0
powercfg /change monitor-timeout-ac 0
powercfg /change standby-timeout-ac 0
powercfg /change hibernate-timeout-ac 0

# 6. Edge の初回の案内・サインイン・おすすめを出さない。
#    ポリシーを置くと Edge の設定メニューに「組織が管理」と出る。映る場面ができたらステップ4で見直す
$edge = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'
foreach ($pair in @(
        @('HideFirstRunExperience', 1), @('BrowserSignin', 0), @('SyncDisabled', 1),
        @('DefaultBrowserSettingEnabled', 0), @('ShowRecommendationsEnabled', 0),
        @('PersonalizationReportingEnabled', 0), @('EdgeShoppingAssistantEnabled', 0),
        @('HubsSidebarEnabled', 0), @('PromotionalTabsEnabled', 0), @('ShowMicrosoftRewards', 0),
        @('StartupBoostEnabled', 0), @('BackgroundModeEnabled', 0),
        @('NewTabPageContentEnabled', 0), @('NewTabPageQuickLinksEnabled', 0), @('NewTabPageHideDefaultTopSites', 1),
        @('UserFeedbackAllowed', 0), @('SpotlightExperiencesAndRecommendationsEnabled', 0),
        @('AutoImportAtFirstRun', 4), @('ImportOnEachLaunch', 0),
        @('PasswordManagerEnabled', 0), @('AutofillAddressEnabled', 0), @('AutofillCreditCardEnabled', 0),
        # 英語版の Windows で日本語のサンプルデータを開くと「日本語から翻訳しますか」の吹き出しが出て映り込む
        @('TranslateEnabled', 0),
        @('RemoteDebuggingAllowed', 1))) {
    Set-Reg $edge $pair[0] $pair[1]
}

Set-Content -Path (Join-Path $dir 'boot.done') -Value (Get-Date -Format o)
Stop-Transcript | Out-Null
