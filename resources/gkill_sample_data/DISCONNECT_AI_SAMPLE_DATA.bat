@echo off
rem This file is UTF-8 (without BOM). The messages are in the :message_ sections at the end, and are shown by another cmd
rem started after switching the console to UTF-8, so that Japanese is shown correctly on every Windows.
rem (cmd misreads UTF-8 lines when it started with code page 932, as on Japanese Windows. Keep the lines above them ASCII.)
if defined GKILL_SAMPLE_DATA_MESSAGE goto :message_%GKILL_SAMPLE_DATA_MESSAGE%
chcp 65001 > nul
pushd "%~dp0"

call :show intro

rem Remove only the entries this folder wrote and nobody changed since (ADR-1005).
gkill_server --gkill_home_dir . ai_clients remove --managed --name gkill_sample_data
if errorlevel 1 (
  call :show failed
  pause
  popd
  exit /b 1
)

call :show done
pause
popd
exit /b

rem Show the :message_<name> section below with another cmd that starts in UTF-8.
:show
setlocal
set "GKILL_SAMPLE_DATA_MESSAGE=%~1"
cmd /d /c call "%~f0"
endlocal
exit /b

:message_intro
echo 【 gkillサンプルデータと AI アプリの連携を外す 】 Disconnect the gkill sample data from AI apps
echo CONNECT_AI_SAMPLE_DATA.bat で登録した連携（gkill_sample_data）を外します。
echo 登録した後に書き換えられた項目は残します。
echo Removes the connection (gkill_sample_data) registered by CONNECT_AI_SAMPLE_DATA.bat.
echo Entries changed after they were registered are kept.
echo Claude Desktop につないでいたときは、Claude Desktop を終了してから実行してください。
echo If it was connected to Claude Desktop, quit Claude Desktop before running this.
echo.
exit /b

:message_failed
echo.
echo 外せなかったアプリがあります。上のメッセージを確かめてください。
echo Some apps could not be disconnected. Check the messages above.
exit /b

:message_done
echo.
echo 外しました。AI アプリを開き直してください。
echo Disconnected. Restart the AI apps.
echo.
exit /b
