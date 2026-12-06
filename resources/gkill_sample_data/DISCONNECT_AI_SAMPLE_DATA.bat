@echo off
pushd "%~dp0"

echo 【 gkillサンプルデータと AI アプリの連携を外す 】
echo CONNECT_AI_SAMPLE_DATA.bat で登録した連携（gkill_sample_data）を外します。
echo 登録した後に書き換えられた項目は残します。
echo Claude Desktop につないでいたときは、Claude Desktop を終了してから実行してください。
echo.

rem Remove only the entries this folder wrote and nobody changed since (ADR-1005).
gkill_server --gkill_home_dir . ai_clients remove --managed --name gkill_sample_data
if errorlevel 1 (
  echo.
  echo 外せなかったアプリがあります。上のメッセージを確かめてください。
  pause
  popd
  exit /b 1
)

echo.
echo 外しました。AI アプリを開き直してください。
echo.
pause
popd
