@echo off
pushd "%~dp0"

echo 【 gkillサンプルデータ 】
echo 1.ブラウザが開き、自動でログインします
echo    開かないときは http://127.0.0.1:8888/ にアクセス
echo.

echo 2.ログアウトしたあとは、以下のアカウントでログイン
echo    ユーザID: gkill_sample_data
echo    パスワード: sample
echo.

echo 3.この黒窓をクリックして CTRL+C で終了
echo.
echo AI アプリ（Claude Desktop など）から使うときは CONNECT_AI_SAMPLE_DATA.bat を実行
echo.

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
