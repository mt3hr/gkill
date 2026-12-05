@echo off
pushd "%~dp0"

echo 【 gkillサンプルデータ 】
echo 1.ブラウザが開き、自動でログインします
echo    開かないときは http://localhost:8888/ にアクセス
echo.

echo 2.ログアウトしたあとは、以下のアカウントでログイン
echo    ユーザID: gkill_sample_data
echo    パスワード: sample
echo.

echo 3.この黒窓をクリックして CTRL+C で終了
echo.

rem Migrate the data to this version of gkill before starting (ADR-0224). Does nothing if already up to date.
gkill_server --gkill_home_dir . migrate
if errorlevel 1 (
  pause
  popd
  exit /b 1
)

start "" "http://localhost:8888/"
gkill_server --gkill_home_dir . > nul

popd
