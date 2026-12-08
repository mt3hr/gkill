@echo off
rem This file is UTF-8 (without BOM). The messages are in the :message_ sections at the end, and are shown by another cmd
rem started after switching the console to UTF-8, so that Japanese is shown correctly on every Windows.
rem (cmd misreads UTF-8 lines when it started with code page 932, as on Japanese Windows. Keep the lines above them ASCII.)
if defined GKILL_SAMPLE_DATA_MESSAGE goto :message_%GKILL_SAMPLE_DATA_MESSAGE%
chcp 65001 > nul
pushd "%~dp0"

call :show intro

rem Migrate the data to this version of gkill before starting (ADR-0224). Does nothing if already up to date.
gkill_server --gkill_home_dir . migrate
if errorlevel 1 (
  pause
  popd
  exit /b 1
)

rem Open with 127.0.0.1 (not localhost) so that the cookies do not mix with an installed gkill on localhost:9999.
start "" "http://127.0.0.1:8888/"
gkill_server --gkill_home_dir . > nul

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
echo 【 gkillサンプルデータ 】 gkill sample data
echo 1.ブラウザが開き、自動でログインします
echo   A browser opens and signs you in automatically.
echo   開かないときは http://127.0.0.1:8888/ にアクセス
echo   If it does not open, go to http://127.0.0.1:8888/
echo.
echo 2.ログアウトしたあとは、以下のアカウントでログイン
echo   After you sign out, sign in with this account:
echo   ユーザID / User ID: gkill_sample_data
echo   パスワード / Password: sample
echo.
echo 3.この黒窓をクリックして CTRL+C で終了
echo   To stop, click this window and press CTRL+C.
echo.
echo AI アプリ（Claude Desktop など）から使うときは CONNECT_AI_SAMPLE_DATA.bat を実行
echo To use it from AI apps (Claude Desktop and others), run CONNECT_AI_SAMPLE_DATA.bat
echo.
exit /b
