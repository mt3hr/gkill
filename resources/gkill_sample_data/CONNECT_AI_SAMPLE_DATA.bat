@echo off
rem This file is UTF-8 (without BOM). The messages are in the :message_ sections at the end, and are shown by another cmd
rem started after switching the console to UTF-8, so that Japanese is shown correctly on every Windows.
rem (cmd misreads UTF-8 lines when it started with code page 932, as on Japanese Windows. Keep the lines above them ASCII.)
if defined GKILL_SAMPLE_DATA_MESSAGE goto :message_%GKILL_SAMPLE_DATA_MESSAGE%
chcp 65001 > nul
pushd "%~dp0"

call :show intro

rem Register the MCP server of this folder to the installed AI apps (ADR-1005). Credentials are not written.
gkill_server --gkill_home_dir . ai_clients add --clients detected --kind read --name gkill_sample_data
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
echo 【 gkillサンプルデータを AI アプリにつなぐ 】 Connect the gkill sample data to AI apps
echo この PC に入っている AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）に、
echo サンプルデータを読む連携（gkill_sample_data・読み取りだけ）を登録します。
echo Registers a read-only connection to the sample data (gkill_sample_data) in the AI apps on this PC
echo (Claude Desktop, Claude Code, ChatGPT/Codex, Antigravity).
echo Claude Desktop を使うときは、Claude Desktop を終了してから実行してください。
echo If you use Claude Desktop, quit it before running this.
echo.
exit /b

:message_failed
echo.
echo 登録できなかったアプリがあります。上のメッセージを確かめてください。
echo Some apps could not be registered. Check the messages above.
exit /b

:message_done
echo.
echo 1.AI アプリを開き直してください
echo   Restart the AI apps.
echo 2.AI から使う間は LAUNCH_GKILL_SAMPLE_DATA.bat で gkill を起動したままにしてください
echo   Keep gkill running with LAUNCH_GKILL_SAMPLE_DATA.bat while you use it from AI.
echo 3.外すときは DISCONNECT_AI_SAMPLE_DATA.bat を実行します
echo   To disconnect, run DISCONNECT_AI_SAMPLE_DATA.bat
echo.
exit /b
