# tools テスト仕様

## 概要

`src/tools/` のうち、リリースゲート（テスト済み attestation）を構成する 5 ファイル（`attestation.mjs` / `run_test_suite.mjs` / `verify_release_gate.mjs` / `verify_release_artifacts.mjs` / `put_version_info.mjs`）の判定関数と、`npm_audit_gate.mjs`（Nightly の npm audit の判定と例外リスト）、`verify_docs.mjs` の解析部（正規表現と composeTools の読み方、境界対応表の突き合わせ、テストファイルの索引網羅、`src/server/ABOUT_TEST.md` の分類表の和）のテスト。MCP の tools/list 予算は Go 側（`gkill_server mcp schema-budget`、`src/server/gkill/mcp/tool_schema_budget_test.go`）が持つ。
壊れると「テスト未実施のコミットが配布される」（指摘 F-006 の再来）に戻るので、
ローカル `npm test` と CI（`ci.yml` の `frontend` ジョブ）の両方で回す。

## テストフレームワーク

Vitest（`vitest.config.tools.ts`、`environment: node`）。使い捨ての git リポジトリを `os.tmpdir()` に作って
git を実際に呼ぶので、`git` が PATH に要る。リポジトリ本体の index・作業ツリーには触らない。

## テストファイル

233テスト（7ファイル）。静的計数、`test.each` は 1 と数える。

| ファイル | テスト内容 |
|---------|-----------|
| `src/tools/__tests__/attestation.test.mjs` | `attestation.mjs` / `run_test_suite.mjs`（引数許可リスト・`SUITES` 表・スイートへ渡す環境変数）/ `test_server_bin.mjs`（テスト用の gkill_server の置き場）/ `verify_release_gate.mjs` の単体・結合テスト（読む側） |
| `src/tools/__tests__/verify_docs.test.mjs` | `verify_docs.mjs` の解析部。MCP のテスト件数を数える `MCP_TEST_RE`（`t.Run(` の行だけ。コメント・別名は数えない）と、`return composeTools(...)` の1行と `newNameSet(...)` の絞り込みからサーバごとのツール数を出す `countComposedToolNames`（連結・重複・知らないモジュール名・定義行を読まないこと）。境界対応表（`documents/reverse/cross-boundary-map.md`）の読み方と突き合わせ（ルート表・ハンドラ・GkillAPI の解析、表の切り出し、※ の付け忘れと付けすぎ、欠けた行に貼れる期待行を出すこと、並び、委譲先の字面、集合の双方向照合、契約の字面、reverse 資料の索引網羅）。全テストファイルの basename がいずれかの `ABOUT_TEST.md` に載っているかの照合（`checkTestFileCoverage`: 拡張子まで含めて照合する・同名は1回だけ報告・並びは名前順）と、`src/server/ABOUT_TEST.md` の分類表の和と合計行の突き合わせ（`checkServerAboutTestCategorySum`: 合計行より後ろの表の数字は足さない・ヘッダ行や合計行が無いときはその旨を報告する）。個人情報検査の対象（`personalInfoScanFiles` / `readPersonalInfoTarget`: 作業ツリーから消したが index に残っているファイルも列挙し、中身は index の版を読む。使い捨ての git リポジトリで確かめる）。ここが空振りしても verify_docs は「件数 0 が資料と合わない」でしか落ちず、資料側を 0 に直されると気付けない |
| `src/tools/__tests__/windows_installer.test.mjs` | Windows インストーラー（20テスト。ADR-1004・ADR-1005・ADR-0904・ADR-0324）。言語が gkill と同じ 7言語で、言語の選択の既定が Windows の表示言語（7言語に無ければ先頭の英語）で、どの言語にも全部の文言と同じ数の差し込みがあること、`gkill.iss` が呼ぶサブコマンドがすべて `gkill_server` に登録されていること、`[Code]` に処理（DB・HTTP・タスク登録・直接のファイル操作）が無く外部コマンドは gkill_server.exe とアンインストーラーだけであること（{tmp} の gkill_server.exe は AI 連携の detect だけ）、AI 連携の選択を setup の `--ai_clients` / `--ai_kind` で渡すこと、無人実行（`/VERYSILENT`）の `/GKILLAI` をページを通った印より先に見ること（無人でもページを通るので、印を先に見ると全部外す指定になる）、上書きの前（`autostart stop` の後）とアンインストールの前に、AI アプリが起こした gkill を止める `ai_clients stop` を呼ぶこと（{tmp} の exe は detect と stop だけ）、「インストール準備完了」の一覧に AI 連携で選んだアプリと許す操作が出ること（ページを出さなかったら出さない）、パスワードをコマンドラインに載せないこと、「ログを保管する」のチェックを画面で見せたとき（無人実行でないとき）だけ setup の `--plugin_archive_sources` で渡し、保守では「プラグインを足す・外す」を選んだときだけ出すこと、利用者単位のインストール、同梱プラグインの名前が小文字で manifest とフォルダ名が一致すること、生成するプラグインの一覧の形（既定では選ばない。ログの保管に対応するプラグインがあれば、そのどれかを選んだときだけ出すチェックを並べる）、対応の判定がソースの `sdk.ConfigKeyArchiveSources` で、ログを読む4本が対応していること、ISCC の探し方（無ければ null。WSL では cmd.exe の echo から Windows 側の環境変数を読む）、WSL の判定、`--release` が置く名前とプラグインの zip の中身の形、`release` の中でインストーラーの段がゲートと `prepare_install` の後・出力物の検査の前にあること |
| `src/tools/__tests__/release_scripts.test.mjs` | 書く側。`run_test_suite.mjs` の記録条件（`decideRecording`: 失敗・シグナル中断・CI・絞り込み引数では記録しない）と `gkill_server version` からの tree 読み取り、`put_version_info.mjs` の `version.json`（tree_hash・git が無いときは環境変数の SHA か unknown で止めない）、`verify_release_artifacts.mjs` の成果物一覧（14件。インストーラーと同梱プラグインの zip を含む）・7za 一覧の読み方・必須エントリ・サンプルデータのバッチが BOM なしの UTF-8 で、日本語を末尾の `:message_` の節にだけ置き `:show`（`chcp 65001` の後に始めた別の cmd）で表示すること（CP932 だと日本語以外の Windows で化け、日本語版 Windows の cmd は途中で切り替えた UTF-8 の行を読み違える）・同梱プラグインの zip が全モジュールの exe と manifest.json を要求し1本の欠けで落ちること・debug 署名判定・apksigner の探索。`package_release.mjs` の配布名（zip 7本・APK 3本・サンプルデータ）がインストーラー・同梱プラグインの zip・ゲート記録と合わせて成果物一覧と一致すること、APK の複製元が `build_mobile.mjs` の出力先と一致すること、`androidVersionCode`（major*10000+minor*100+patch・接尾辞を落とす・不正な版で投げる）、`gradle_wrapper.mjs` の呼び方（Windows は cmd 経由で gradlew.bat の絶対パス、それ以外は gradlew の絶対パス） |
| `src/tools/__tests__/npm_audit_gate.test.mjs` | `npm_audit_gate.mjs`。`npm audit --json` の読み方（via のオブジェクトだけを advisory として拾い連鎖は数えない・重複をまとめる・JSON でない／エラー／形の違い／high 以上のエントリがあるのに advisory を拾えないときは投げる）、例外リストの検証（5項目の欠け・実在しない日付・ID の重複）、判定（例外の条件を満たせば通す・リストに無い high 以上・本番依存に出た・対象範囲の変化・パッケージ名の違い・見直し期限の翌日で落とす・moderate 以下は落とさない・当たらない例外は警告だけ）、npm の呼び方（`npm_execpath`・Windows の cmd 経由）。条件が1つ緩むと本番依存の脆弱性や修正版の出た advisory が Nightly とリリースゲートを素通りする |
| `src/tools/__tests__/intro_video.test.mjs` | 導入動画の撮影パイプライン（`intro_video/`）の純粋関数。VM の設定（入力係と CDP はホストの 127.0.0.1 だけで受ける・クリップボードとファイルを流さない・ディスクは作ってからつなぐ）、無人インストールの引数（パスワードはファイルで渡す・後処理で boot.ps1 を SYSTEM の起動時タスクにする）、応答ファイルのひな形の書き換え（後処理を初回サインインから specialize の段へ移す・目印が無ければ投げる）、OS 種別の ID を説明文から引くこと（VirtualBox 7.0 までと 7.1 からの2つの形）、VBoxManage の探し方、撮影の日付を BIOS の時計のずれにすること、マウスの軌跡（目的地で終わる・時間の上限と下限）、要素の箱から画面座標への換算（devicePixelRatio・大きさ 0 と領域の外で投げる）、場面の時刻の記録と holdMs までの延長・settle（次の画面を待つ処理）は holdMs の後に場面の中で流す、早送り（区間は場面の中でだけ・入れ子と倍率 1 以下は投げる・待つ処理が投げても区間を閉じる・すぐ済んだ待ちは区間に残さない・切る区間は大きな倍率で詰めて印を出さない・holdMs は詰めた後の長さで数える・時刻の詰め方と ffmpeg の setpts の式・重なる区間は投げる・録画にそろえるとき区間もずらす・印は詰めた後の区間に右上へ出す）、録画の最初のコマへのそろえ（録り始めに気づく遅れの分だけ場面をずらす・マウスの記録を最初のコマからの ms にする・0 より前の位置は最後の1件だけ 0 に寄せる・時計が食い違えば投げる）、VM の中の録画の引数（カーソルを描かない・可逆・止めるために標準入力を閉じない）、入力係の入れ替え（窓口から落としてから古い入力係だけを止め、タスクから起動し直す・引用符の入る名前は投げる）、ファイルの窓口のパス（合言葉と登録名の形だけを通す）、字幕（説明文を文の終わり → 読点 → 空白 → 文字数の順で分ける・収まる文どうしはまとめ、分けた文のかけらは前の文に付けない・句点だけの字幕を作らない・英語は長さをならし冠詞や前置詞で終わる字幕を作らない・SRT と ASS の時刻・ASS の画面の大きさと { } \ の置き換え）、重ねるカーソル（記録の間を直線で補う・位置が変わったコマだけ命令を出す・指す先の分ずらす・クリックの印を押した位置に出し続けて押したら消さずに移す・記録が無ければ画面の外）、WAV（書いて読み戻せる・fmt と data 以外のチャンクを読み飛ばす・16 ビット PCM 以外は投げる・間を挟んでつなぎ開始位置を返す・形式が違えば投げる・いちばん大きいサンプルを指定の dBFS にそろえる・無音の上に置き重なりとはみ出しは投げる）、読み上げの段取り（読みの辞書は長い語から・英数字の語は大文字小文字を問わず語の境目だけ・置き換えた後に二度当てない・日本語の読み上げの文面だけ英数字と日本語の境目の空白を抜く・字幕と同じ区切りで字幕と読み上げの文面の対にする・鍵は声と文面で決まり声の表記では変わらない・読み上げの結果が台本の場面と今の説明文に合わなければ場面を挙げて投げる・場面を待つ長さ・音声は前の間の後に置き字幕は次の区切りまで出す・撮ったときの読み上げの鍵を timeline に残し今の読み上げと違えば投げる・場面が読み上げより短ければ投げる）、合成の ffmpeg の引数（一定のコマ数に直してから重ねる・読み上げを 48 kHz のステレオにそろえて2本へ分ける・フィルターの中に Windows のパスを書かない・2本を同じ長さで出す）とコンタクトシートの時刻、スナップショット sample_ready の用意（リリースの資産からサンプルデータの zip を1つだけ選び形の違う URL・名前は投げる・VM の中で落として展開し gkill_server.exe を確かめ、ディスクへ書き出してから目印を出す・撮る直前に置いた zip でサンプルデータを入れ替えて版を出す（`--sample_data`）・スナップショットの名前の取り出し）、テイクをつなぐ（字幕を前のテイクの長さの分だけずらす・concat の並びは Windows のパスを / にし引用符を逃がす・1本目はつかみ → 本編の順・テイクの名前を動画の名前と同じにしない）、チャプターの時刻表（見出しのある場面の最初の字幕から・最初は 0:00・秒の端数は切り捨て・1時間を越えたら h:mm:ss・3つ以上かつどれも 10 秒以上でなければ止める・見出しは ja / en で同じ場面に付き説明文のある場面で各動画の最初の場面から始まる）、ホストのハイパーバイザーの知らせ（動いていれば3つの止め方といまの値を出して VM を起こさずに止める・止まっていれば最後に戻し方を出す・前で止めたときと Windows 以外では後の知らせを出さない）、`create_vm` / `capture_vm` / `compose` / `tts` の引数（`--script` / `--take` にパスを渡せない・`--join` は決まった動画名だけで `--take` と一緒に使えない・`--lang`）。VM と VBoxManage は使わない。英語の撮影は台本のスナップショットに `_en` を付けた名前を使うこと（`snapshotForLang`）、リリース前の AI 連携の検証が使うスナップショット ai_apps へ入れる AI アプリが公式の入手元からで、落とす exe は署名の発行先を確かめること（`aiAppsInstallScript`）と、その結果の行の読み方 |
| `src/tools/__tests__/ai_clients_vm.test.mjs` | リリース前に VM で AI 連携を確かめる `test_ai_clients_vm`（`ai_clients_vm/`）の純粋な部品。AI アプリの ID が Go の `ai_clients` の表と同じで、画面で質問する先（6つ）がどの ID にも1つ以上あること、`ai_clients detect` の行の読み方と期待との突き合わせ（managed のときは kind も）、合言葉は質問に目印だけを書き答えはメモにだけ書くこと、stdio の MCP へ流す3行と id=2 の応答の判定、PowerShell・.cmd の引用、記録が1つでも NG なら ok=false で合言葉を含まないこと、試せないアプリは「skip 理由」で理由つきの OK 扱いにでき、理由の無い skip は認めないこと。サンプルデータの検証（`sample_data_vm.mjs`）が使う項の名前・URL がサンプルデータのバッチの中身と同じこと、バッチを `call` と標準入力 nul で流す .cmd、MCP の本文と rep 数の読み方、AI アプリの設定にある環境変数を MCP の起動へ渡すこと |

## テスト内容

- **`parseGithubRepo`**: `https://` / `git@host:o/r.git` / `ssh://` の 3 形式と、解釈できない文字列
- **`evaluateSuites`**: 全スイート記録済み／記録なし／tree 不一致（記録側の先頭 7 桁と時刻を出す）／E2E の `server_tree` 未記録・不一致
- **`evaluateCiRuns`**: success あり／未完了だけ／run 無し（push されていない）／failure だけ
- **`evaluateNightly`**: success・48 時間以内・祖先・依存未変更で ok。run 無し／failure／古い／祖先でない／依存変更のそれぞれで NG
- **`firstDisallowedArg`（ランナーの引数許可リスト）**: `=` 区切りと空白区切りの等価性、値の欠落・形の違い、値を取らないフラグへの値、絞り込み引数（`-run` / `--grep` / ファイル名）、許可リストが空のスイート（`verify_docs` / `test_plugins` / `test_android` / `test_wear_os`）
- **`SUITES` 表**: `REQUIRED_SUITES` と 1:1、引数が検査内容を置き換えるスイートは許可リストが空、`server_tree` を記録するのは E2E だけ、`test_mcp` は `src/server` で Go の MCP パッケージを `go test` する（旧 Node 実装の vitest 設定を指したままだと 0 件実行で緑になる）
- **テスト用の gkill_server（`test_server_bin.mjs`）**: 置き場は `build/test_bin/`（Windows だけ `.exe`）、無ければ `npm run build_test_server` を添えて投げる、E2E の tree hash は指定した exe だけを見て無ければ null（PATH へ落ちない）、`npm test` の先頭が `build_test_server` でテストの経路に `install_server` / `go install` が無いこと、`run-e2e.mjs` が `gkill_server` を名前（PATH）で起動しないこと。開発機では PATH の `gkill_server` が本番サービスの実体であることがあり、戻すとエラーも出ずに本番の exe を上書き・起動する
- **`suiteEnv`**: スイートへ渡す環境から `GKILL_HOME` だけを消す（綴りの大小を問わない）、渡した環境そのものは書き換えない
- **`verify_docs.mjs` の個人情報検査の対象と件数字句**: 使い捨てリポジトリで、ルート直下の設定・資料と `.githooks/` の拡張子なしファイルを列挙し、依存の lock とライセンス一覧は除くこと。`--count-phrases` が件数検査の字句を重複なしの JSON で出し、検査は走らせないこと
- **`verify_docs.mjs` の解析部**: `MCP_TEST_RE` と `countComposedToolNames` / `composedToolNames`、境界対応表の `parseRouteTable` / `parseGoHandlers` / `parseGkillApi` / `extractBoundaryBlock` / `checkWebRouteRows` / `compareKeySets` / `checkContractRows` / `checkBoundaryDoc` / `checkReverseDocIndex`、テストファイルの索引網羅 `checkTestFileCoverage`（拡張子まで含める・同名は1回・名前順）、`src/server/ABOUT_TEST.md` の分類表の和と合計行を突き合わせる `checkServerAboutTestCategorySum`（後ろの表の数字を混ぜない・ヘッダ行や合計行が無いときの報告）、個人情報検査の対象の列挙と読み取り `personalInfoScanFiles` / `readPersonalInfoTarget`（`git rm` でステージしていない削除は index の版を検査する。飛ばすと消したつもりの実データ入りファイルがそのままコミットされる）（`verify_docs.test.mjs`。合成のソースと資料で固定し、CRLF も通す）
- **git（使い捨てリポジトリ）**: クリーンなら `workingTree()` = `HEAD^{tree}`、編集・untracked で変わる、実 index に stage されない、そのままコミットすれば一致する、**CRLF で書き換えても tree は変わらない**（WSL の偽 dirty を吸収する根拠）、attestation ファイルが ignore されていなければ止まる、`isAncestor` / `pathsChangedBetween`（exit 1 と 128 の区別）
- **記録ファイル**: 無ければ空、追記で別スイートが残る、temp ファイルが残らない、壊れた JSON・違うスキーマは「記録なし」扱い
- **GitHub API**: URL の形、非 2xx は投げる（fail-closed）、トークンがあれば `Authorization`、fetch が無い環境は投げる
- **`runGate` end-to-end**（fetch スタブ）: 全部そろえば `RELEASE_ATTESTATION_<version>.json` を書く／dirty／attestation 不足は 1 スイート 1 件／GitHub 不通は CI と Nightly の 2 件／CI failure + Nightly が古い／Nightly 以後の依存変更
- **記録の条件（`decideRecording`）**: 成功・非 CI・許可された引数だけなら記録し、exit 非 0・シグナル中断・CI・絞り込み引数・引数が検査内容を置き換えるスイートの引数ありでは記録しない。「失敗したのに記録する」変更は attestation の前提を壊す
- **`version.json`**: `build_time` はローカル時刻＋タイムゾーン、`commit_hash` / `tree_hash` は git から、git が無ければ `GITHUB_SHA` / `COMMIT_SHA` か unknown でビルドを止めない
- **成果物の検証**: 成果物はゲートの記録 + Go 7種 + APK 3本 + サンプルデータの 12 件、`7za l -slt` の `Path = ` 行だけを拾い区切りを `/` に揃える、必須エントリの欠けの列挙、`CN=Android Debug` の検出、`build-tools` の最新版から `apksigner` を探す
- **npm audit の判定（`npm_audit_gate.mjs`）**: high 以上の advisory は例外リストに名指しされ、本番依存（`--omit=dev`）に出ず、パッケージ名と対象範囲が一致し、見直し期限（UTC の日付、当日まで有効）を過ぎていないときだけ通す。npm audit の出力・例外リストが読めないときは投げる（fail-closed）

## 実行方法

```bash
npm run test_tools
```

`run_test_suite.mjs` 経由で走るので、通れば `test_attestation.local.json` に `test_tools` が記録される。
