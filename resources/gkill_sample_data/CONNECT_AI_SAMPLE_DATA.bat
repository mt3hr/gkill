@echo off
pushd "%~dp0"

echo 【 gkillサンプルデータを AI アプリにつなぐ 】
echo この PC に入っている AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）に、
echo サンプルデータを読む連携（gkill_sample_data・読み取りだけ）を登録します。
echo Claude Desktop を使うときは、Claude Desktop を終了してから実行してください。
echo.

rem Register the MCP server of this folder to the installed AI apps (ADR-1005). Credentials are not written.
gkill_server --gkill_home_dir . ai_clients add --clients detected --kind read --name gkill_sample_data
if errorlevel 1 (
  echo.
  echo 登録できなかったアプリがあります。上のメッセージを確かめてください。
  pause
  popd
  exit /b 1
)

echo.
echo 1.AI アプリを開き直してください
echo 2.AI から使う間は LAUNCH_GKILL_SAMPLE_DATA.bat で gkill を起動したままにしてください
echo 3.外すときは DISCONNECT_AI_SAMPLE_DATA.bat を実行します
echo.
pause
popd
