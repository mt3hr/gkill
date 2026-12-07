# 撮影専用の利用者の設定（HKCU）。ホストの create_vm.mjs が guestcontrol でこの利用者として流す。
# 反映にはサインインし直しが要るものがあるので、流した後に VM を再起動する（create_vm.mjs が行う）。
$ErrorActionPreference = 'Continue'

function Set-Reg([string]$Path, [string]$Name, $Value, [string]$Type = 'DWord') {
    if (-not (Test-Path $Path)) { New-Item -Path $Path -Force | Out-Null }
    New-ItemProperty -Path $Path -Name $Name -Value $Value -PropertyType $Type -Force | Out-Null
}

# マウスポインターを大きくする（サイズ 3 = 既定の 2 倍の 64px）。録画にはカーソルを描かず合成の段で重ねるので
# （agent.ps1 の録画の記録）、これは VM の窓で様子を見るときの見やすさのため
Set-Reg 'HKCU:\SOFTWARE\Microsoft\Accessibility' 'CursorSize' 3
Set-Reg 'HKCU:\Control Panel\Cursors' 'CursorBaseSize' 64

# 拡大率は 100%（VM の設定値 1920x1080 で座標の計算を素直にする）
Set-Reg 'HKCU:\Control Panel\Desktop' 'LogPixels' 96
Set-Reg 'HKCU:\Control Panel\Desktop' 'Win8DpiScaling' 1

# 通知・おすすめ・「設定を完了しましょう」を出さない
Set-Reg 'HKCU:\Software\Microsoft\Windows\CurrentVersion\PushNotifications' 'ToastEnabled' 0
Set-Reg 'HKCU:\Software\Microsoft\Windows\CurrentVersion\UserProfileEngagement' 'ScoobeSystemSettingEnabled' 0
$cdm = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'
foreach ($name in @('SubscribedContent-310093Enabled', 'SubscribedContent-338388Enabled', 'SubscribedContent-338389Enabled',
        'SubscribedContent-353698Enabled', 'SystemPaneSuggestionsEnabled', 'SoftLandingEnabled')) {
    Set-Reg $cdm $name 0
}

# 窓のアニメーションを切る（文字のなめらかさは残すので、視覚効果の「パフォーマンス優先」は使わない）
Set-Reg 'HKCU:\Control Panel\Desktop\WindowMetrics' 'MinAnimate' '0' 'String'
Set-Reg 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced' 'TaskbarAnimations' 0
# タスクバーのタスクビューのボタンを隠す（映る物を減らす）
Set-Reg 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced' 'ShowTaskViewButton' 0

Write-Output 'setup_user: done'
