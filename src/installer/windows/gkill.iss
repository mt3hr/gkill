; gkill の Windows インストーラー（Inno Setup 6）。
;
; このスクリプトが持つのは画面と、gkill_server.exe のサブコマンドの呼び出しだけ。処理（移行・自動起動・プラグイン・アカウント）は
; すべて `gkill_server setup` / `autostart` 側にあり、テストで固めてある。ここに分岐や処理が増えていたら ADR-1004 に反している。
; documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
;
; ビルドは `npm run build_windows_installer`（src/tools/build_windows_installer.mjs）。手で ISCC を叩くときは
;   ISCC.exe /DAppVersion=<版> /DBuildDir=<build/installer の絶対パス> src\installer\windows\gkill.iss
;
; 試験用の隠し引数（この PC の本番と衝突させずに試すため。利用者向けの画面には出さない）:
;   /GKILLHOME=<ホーム>  /GKILLADDRESS=<127.0.0.1:ポート>  /GKILLTASK=<タスク名>  /GKILLACCOUNTFILE=<無人でカスタムを試す入力>
;   /GKILLMAINT=plugins（2回目以降の無人実行で「プラグインを足す・外す」を選ぶ）
; ほかに Inno 標準の /DIR= /TYPE=quick|custom /COMPONENTS= /VERYSILENT /SUPPRESSMSGBOXES /LOG=

#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef BuildDir
  #error BuildDir を /DBuildDir=<build/installer の絶対パス> で渡してください
#endif
#define AppIdGuid "{6F2C5B1E-8D4A-4C7B-9E3F-2A1D5C8B7E40}"

[Setup]
AppId={{#AppIdGuid}
AppName=gkill
AppVersion={#AppVersion}
AppVerName=gkill {#AppVersion}
AppPublisher=gkill
DefaultDirName={localappdata}\Programs\gkill
DisableDirPage=auto
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#BuildDir}\out
OutputBaseFilename=gkill_setup_{#AppVersion}
SetupIconFile=..\..\..\public\favicon.ico
UninstallDisplayIcon={app}\gkill_server.exe
UninstallDisplayName=gkill
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
WizardSizePercent=120
CloseApplications=no
RestartApplications=no

[Languages]
Name: "ja"; MessagesFile: "compiler:Languages\Japanese.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
ja.TypeQuick=クイックインストール（おすすめ。この PC からパスワードなしで使う）
en.TypeQuick=Quick install (recommended: use from this PC without a password)
ja.TypeCustom=カスタム（アカウントとプラグインを決める）
en.TypeCustom=Custom (choose the account and plugins)
ja.ComponentMain=gkill 本体
en.ComponentMain=gkill
ja.ComponentPlugins=プラグイン（ほかのアプリの記録を gkill に並べる。設定は gkill の画面で行う）
en.ComponentPlugins=Plugins (show records from other apps in gkill; configure them in gkill)
ja.AccountTitle=アカウント
en.AccountTitle=Account
ja.AccountDescription=gkill で使う利用者と、管理者のパスワードを決めてください。
en.AccountDescription=Choose your user and the administrator password for gkill.
ja.AccountUserID=利用者 ID（英数字と _ . -）:
en.AccountUserID=User ID (letters, digits, _ . -):
ja.AccountPassword=パスワード:
en.AccountPassword=Password:
ja.AccountPasswordRetype=パスワード（もう一度）:
en.AccountPasswordRetype=Password (again):
ja.AccountAdminPassword=管理者 admin のパスワード:
en.AccountAdminPassword=Password of the administrator "admin":
ja.AccountAdminPasswordRetype=管理者 admin のパスワード（もう一度）:
en.AccountAdminPasswordRetype=Password of the administrator "admin" (again):
ja.AccountPasswordless=この PC からはパスワードなしで入る
en.AccountPasswordless=Sign in from this PC without a password
ja.AccountErrorUserID=利用者 ID を入れてください。
en.AccountErrorUserID=Enter a user ID.
ja.AccountErrorPassword=パスワードを入れてください。
en.AccountErrorPassword=Enter a password.
ja.AccountErrorPasswordMismatch=パスワードが一致しません。
en.AccountErrorPasswordMismatch=The passwords do not match.
ja.AccountErrorAdminPasswordMismatch=管理者のパスワードが一致しません。
en.AccountErrorAdminPasswordMismatch=The administrator passwords do not match.
ja.MaintTitle=gkill はインストール済みです
en.MaintTitle=gkill is already installed
ja.MaintDescription=入っている版: %1%nこのインストーラーの版: %2%n%n何をしますか？
en.MaintDescription=Installed version: %1%nThis installer: %2%n%nWhat do you want to do?
ja.MaintRepair=修復する（同じ版を入れ直す。記録とアカウントはそのまま）
en.MaintRepair=Repair (reinstall the same version; records and accounts are kept)
ja.MaintUpdate=版 %1 へ更新する（記録とアカウントはそのまま。データの形は自動で移行する）
en.MaintUpdate=Update to version %1 (records and accounts are kept; data is migrated)
ja.MaintPlugins=プラグインを足す・外す
en.MaintPlugins=Add or remove plugins
ja.MaintUninstall=アンインストールする
en.MaintUninstall=Uninstall
ja.StopFailed=動いている gkill を止められませんでした。gkill を閉じてから、もう一度実行してください。
en.StopFailed=Could not stop the running gkill. Close gkill and run the installer again.
ja.RunningSetup=gkill を設定しています（データの移行・自動起動・アカウント）...
en.RunningSetup=Setting up gkill (data migration, autostart, accounts)...
ja.SetupFailed=gkill の設定に失敗しました。%n%n%1
en.SetupFailed=Setting up gkill failed.%n%n%1
ja.OpenGkill=gkill を開く
en.OpenGkill=Open gkill
ja.DeleteDataConfirm=記録データ（%1）も消しますか？%n%n「いいえ」なら残します。消すと元に戻せません。
en.DeleteDataConfirm=Also delete your records (%1)?%n%nChoose No to keep them. Deleting cannot be undone.

[Types]
Name: "quick"; Description: "{cm:TypeQuick}"
Name: "custom"; Description: "{cm:TypeCustom}"; Flags: iscustom

[Components]
Name: "main"; Description: "{cm:ComponentMain}"; Types: quick custom; Flags: fixed
#include AddBackslash(BuildDir) + "plugins.generated.iss"

[Files]
Source: "{#BuildDir}\gkill_server.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: main
Source: "{#BuildDir}\gkill_launcher.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: main

[INI]
Filename: "{app}\gkill.url"; Section: "InternetShortcut"; Key: "URL"; String: "{code:GetGkillURL}"

[Icons]
Name: "{autoprograms}\gkill"; Filename: "{app}\gkill.url"; IconFilename: "{app}\gkill_server.exe"

[Registry]
Root: HKCU; Subkey: "Software\gkill\installer"; ValueType: string; ValueName: "GkillHomeDir"; ValueData: "{code:GetGkillHomeDir}"; Flags: uninsdeletekey

[Run]
Filename: "{code:GetGkillURL}"; Description: "{cm:OpenGkill}"; Flags: postinstall shellexec nowait skipifsilent

[UninstallRun]
Filename: "{app}\gkill_server.exe"; Parameters: "autostart unregister{code:GetServerArgs}"; WorkingDir: "{app}"; Flags: runhidden waituntilterminated; RunOnceId: "UnregisterAutostart"

[UninstallDelete]
Type: files; Name: "{app}\gkill.url"

[Code]
const
  UninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{#AppIdGuid}_is1';
  InstallerKey = 'Software\gkill\installer';

var
  AccountPage: TInputQueryWizardPage;
  PasswordlessCheck: TNewCheckBox;
  MaintenancePage: TInputOptionWizardPage;
  InstalledVersion: String;
  IsMaintenance: Boolean;
  LaunchedUninstaller: Boolean;
  UninstallHomeDir: String;

function TestParam(const Name: String): String;
begin
  Result := ExpandConstant('{param:' + Name + '|}');
end;

// gkill_server へ渡す、試験用の引数（無ければ空）。本番のインストールでは何も付かない
function GetServerArgs(Param: String): String;
begin
  Result := '';
  if TestParam('GKILLHOME') <> '' then
    Result := Result + ' --gkill_home_dir ' + AddQuotes(TestParam('GKILLHOME'));
  if TestParam('GKILLADDRESS') <> '' then
    Result := Result + ' --address ' + AddQuotes(TestParam('GKILLADDRESS'));
  if TestParam('GKILLTASK') <> '' then
    Result := Result + ' --task_name ' + AddQuotes(TestParam('GKILLTASK'));
end;

function GetGkillURL(Param: String): String;
begin
  if TestParam('GKILLADDRESS') <> '' then
    Result := 'http://' + TestParam('GKILLADDRESS') + '/'
  else
    Result := 'http://localhost:9999/';
end;

function GetGkillHomeDir(Param: String): String;
begin
  if TestParam('GKILLHOME') <> '' then
    Result := TestParam('GKILLHOME')
  else
    Result := ExpandConstant('{%USERPROFILE}') + '\gkill';
end;

function InitializeSetup(): Boolean;
begin
  IsMaintenance := RegQueryStringValue(HKCU, UninstallKey, 'DisplayVersion', InstalledVersion);
  Result := True;
end;

procedure InitializeWizard();
begin
  if IsMaintenance then
  begin
    MaintenancePage := CreateInputOptionPage(wpWelcome, CustomMessage('MaintTitle'),
      FmtMessage(CustomMessage('MaintDescription'), [InstalledVersion, '{#AppVersion}']), '', True, False);
    if InstalledVersion = '{#AppVersion}' then
      MaintenancePage.Add(CustomMessage('MaintRepair'))
    else
      MaintenancePage.Add(FmtMessage(CustomMessage('MaintUpdate'), ['{#AppVersion}']));
    MaintenancePage.Add(CustomMessage('MaintPlugins'));
    MaintenancePage.Add(CustomMessage('MaintUninstall'));
    MaintenancePage.SelectedValueIndex := 0;
    // 無人の試験で「プラグインを足す・外す」を選ぶため（/GKILLMAINT=plugins）
    if TestParam('GKILLMAINT') = 'plugins' then
      MaintenancePage.SelectedValueIndex := 1;
  end;

  AccountPage := CreateInputQueryPage(wpSelectComponents, CustomMessage('AccountTitle'), CustomMessage('AccountDescription'), '');
  AccountPage.Add(CustomMessage('AccountUserID'), False);
  AccountPage.Add(CustomMessage('AccountPassword'), True);
  AccountPage.Add(CustomMessage('AccountPasswordRetype'), True);
  AccountPage.Add(CustomMessage('AccountAdminPassword'), True);
  AccountPage.Add(CustomMessage('AccountAdminPasswordRetype'), True);
  AccountPage.Values[0] := Lowercase(GetUserNameString());
  PasswordlessCheck := TNewCheckBox.Create(AccountPage);
  PasswordlessCheck.Parent := AccountPage.Surface;
  PasswordlessCheck.Top := AccountPage.Edits[4].Top + AccountPage.Edits[4].Height + ScaleY(10);
  PasswordlessCheck.Width := AccountPage.SurfaceWidth;
  PasswordlessCheck.Caption := CustomMessage('AccountPasswordless');
  PasswordlessCheck.Checked := True;
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if IsMaintenance then
  begin
    if PageID = wpSelectComponents then
      Result := MaintenancePage.SelectedValueIndex <> 1
    else if PageID = AccountPage.ID then
      Result := True;
  end
  else if PageID = AccountPage.ID then
    // 試験用の入力ファイルを渡されたら、この画面の入力は使わない
    Result := (WizardSetupType(False) <> 'custom') or (TestParam('GKILLACCOUNTFILE') <> '');
end;

// 入力欄の確認だけ（形の検査そのものは gkill_server setup が行う）
function NextButtonClick(CurPageID: Integer): Boolean;
var
  UninstallString: String;
  ResultCode: Integer;
begin
  Result := True;
  if IsMaintenance and (CurPageID = MaintenancePage.ID) and (MaintenancePage.SelectedValueIndex = 2) then
  begin
    if RegQueryStringValue(HKCU, UninstallKey, 'UninstallString', UninstallString) then
      ShellExec('', RemoveQuotes(UninstallString), '', '', SW_SHOWNORMAL, ewNoWait, ResultCode);
    LaunchedUninstaller := True;
    WizardForm.Close;
    Result := False;
  end
  else if (not IsMaintenance) and (CurPageID = AccountPage.ID) then
  begin
    if Trim(AccountPage.Values[0]) = '' then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorUserID'), mbError, MB_OK, IDOK);
      Result := False;
    end
    else if AccountPage.Values[1] = '' then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorPassword'), mbError, MB_OK, IDOK);
      Result := False;
    end
    else if AccountPage.Values[1] <> AccountPage.Values[2] then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorPasswordMismatch'), mbError, MB_OK, IDOK);
      Result := False;
    end
    else if AccountPage.Values[3] <> AccountPage.Values[4] then
    begin
      SuppressibleMsgBox(CustomMessage('AccountErrorAdminPasswordMismatch'), mbError, MB_OK, IDOK);
      Result := False;
    end;
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  if LaunchedUninstaller then
    Confirm := False;
end;

// ファイルを写す前に、動いている gkill を止める（動いたままだと exe を上書きできない）
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  if FileExists(ExpandConstant('{app}\gkill_server.exe')) then
  begin
    if (not Exec(ExpandConstant('{app}\gkill_server.exe'), 'autostart stop' + GetServerArgs(''), ExpandConstant('{app}'),
        SW_HIDE, ewWaitUntilTerminated, ResultCode)) or (ResultCode <> 0) then
      Result := CustomMessage('StopFailed');
  end;
end;

// 画面で選ばれたことを、gkill_server setup の引数にする
function SetupParams(): String;
var
  AccountFile: String;
  Lines: TArrayOfString;
begin
  Result := 'setup' + GetServerArgs('') +
    ' --launcher ' + AddQuotes(ExpandConstant('{app}\gkill_launcher.exe')) +
    ' --plugins_from ' + AddQuotes(ExpandConstant('{app}\plugins'));
  if IsMaintenance then
  begin
    Result := Result + ' --account keep';
    if MaintenancePage.SelectedValueIndex = 1 then
      Result := Result + ' --components ' + AddQuotes(WizardSelectedComponents(False))
    else
      Result := Result + ' --plugins keep';
    exit;
  end;

  AccountFile := TestParam('GKILLACCOUNTFILE');
  if (AccountFile = '') and (WizardSetupType(False) = 'custom') then
  begin
    // パスワードはコマンドラインに載せない（プロセスの一覧から見える）。{tmp} に書き、setup が読んだら消す
    AccountFile := ExpandConstant('{tmp}\gkill_account.txt');
    SetArrayLength(Lines, 4);
    Lines[0] := 'user_id=' + Trim(AccountPage.Values[0]);
    Lines[1] := 'password=' + AccountPage.Values[1];
    Lines[2] := 'admin_password=' + AccountPage.Values[3];
    if PasswordlessCheck.Checked then
      Lines[3] := 'passwordless_local_login=true'
    else
      Lines[3] := 'passwordless_local_login=false';
    SaveStringsToUTF8File(AccountFile, Lines, False);
  end;
  if AccountFile <> '' then
    Result := Result + ' --account custom --account_file ' + AddQuotes(AccountFile)
  else
    Result := Result + ' --account quick';
  Result := Result + ' --components ' + AddQuotes(WizardSelectedComponents(False));
end;

procedure RunGkillSetup();
var
  Output: TExecOutput;
  ResultCode: Integer;
  I: Integer;
  Text: String;
begin
  WizardForm.StatusLabel.Caption := CustomMessage('RunningSetup');
  if not ExecAndCaptureOutput(ExpandConstant('{app}\gkill_server.exe'), SetupParams(), ExpandConstant('{app}'),
      SW_HIDE, ewWaitUntilTerminated, ResultCode, Output) then
    ResultCode := -1;
  for I := 0 to GetArrayLength(Output.StdOut) - 1 do
    Log(Output.StdOut[I]);
  for I := 0 to GetArrayLength(Output.StdErr) - 1 do
    Log(Output.StdErr[I]);
  if ResultCode <> 0 then
  begin
    Text := '';
    for I := 0 to GetArrayLength(Output.StdErr) - 1 do
      Text := Text + Output.StdErr[I] + #13#10;
    SuppressibleMsgBox(FmtMessage(CustomMessage('SetupFailed'), [Text]), mbError, MB_OK, IDOK);
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    RunGkillSetup();
end;

// 記録データを消すかは利用者に聞く（既定は残す。無人のアンインストールでも残す）
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    if not RegQueryStringValue(HKCU, InstallerKey, 'GkillHomeDir', UninstallHomeDir) then
      UninstallHomeDir := '';
  end
  else if (CurUninstallStep = usPostUninstall) and (UninstallHomeDir <> '') and DirExists(UninstallHomeDir) then
  begin
    if SuppressibleMsgBox(FmtMessage(CustomMessage('DeleteDataConfirm'), [UninstallHomeDir]),
        mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) = IDYES then
      DelTree(UninstallHomeDir, True, True, True);
  end;
end;
