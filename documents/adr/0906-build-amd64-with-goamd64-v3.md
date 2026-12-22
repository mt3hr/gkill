# ADR-0906: amd64 の配布物とテスト用の exe は GOAMD64=v3 でビルドする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `package.json` の `build_windows_amd64`・`build_windows_amd64_app`・`build_linux_amd64` / `src/tools/build_windows_installer.mjs` の `windowsGoBuildEnv` / `src/tools/test_server_bin.mjs` の `testServerBuildEnv` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/tools/build_windows_installer.mjs` の `windowsGoBuildEnv` のコメント、`src/tools/test_server_bin.mjs` の `testServerBuildEnv` のコメント |

## Context

Go は `GOAMD64` を指定しないと `v1`（2003 年ごろの x86-64 の命令だけ）でビルドする。
gkill の配布物はこれまで指定しておらず、新しい CPU でも、AVX2・BMI・FMA などを使わない命令で動いていた。
`v3` にすると、コンパイラがこれらの命令を前提にでき（ビット演算・メモリのコピーや比較・数学関数など）、
ランタイムと標準ライブラリの一部も速い形を選ぶ。

一方で `v3` でビルドした exe は、AVX2 などの無い CPU では起動直後に Go のランタイムが
`This program can only be run on AMD64 processors with v3 microarchitecture support.` と出して終了する。
目安は、Intel の Core i シリーズ第4世代（2013 年ごろ）以降と AMD の Ryzen 以降が対応し、Celeron・Pentium・Atom は新しいものでも対応していないことがある。
利用者は、この制約を受け入れて `v3` にすると決めた。

## Decision

- 配布物の amd64（Windows の `gkill_server.exe`・`gkill.exe`、Linux の `gkill_server`、インストーラーに入れる exe とプラグイン）は `GOAMD64=v3` でビルドする。
- テスト用の exe（`npm run build_test_server`）も、Go を動かしている PC が amd64 なら `GOAMD64=v3` でビルドする。配布物と同じ命令でテストするため。
  利用者が環境変数 `GOAMD64` を自分で指定していれば、その値を使う（AVX2 の無い開発機でもテストできるように）。
- arm / arm64（Android・Linux の ARM 版）は変えない。`GOAMD64` は amd64 にしか効かない。
- `go install`（`install_server`・`install_app`・`go_install`）と `go test` には付けない。開発機の手元で使うものなので、開発機の CPU に任せる。

## Rejected alternatives

- **`v2`（SSE4.2・POPCNT まで）にとどめる** — 動かせる CPU は増えるが、AVX2・BMI・FMA を前提にできず効果が小さい。利用者は `v3` を選んだ。
- **`v1` と `v3` の2種類を配る** — 配布物とテストの組み合わせが倍になり、リリースの手順（gkill-release）とゲートの検査も増える。
- **起動時に CPU を調べて、対応していなければ分かりやすい文言を出す** — Go のランタイムが `main` より前に CPU を調べて終了するので、gkill のコードからは出せない。

## Consequences

- AVX2 の無い CPU の PC では、1.1.15 以降の Windows 版・Linux（x86-64）版は起動しない。1.1.14 以前を使ってもらう（マニュアルの「エラーが出たとき」と「はじめに」に書いた）。
- インストーラーで入れた gkill はウィンドウを出さずに起動するので、上の文言は利用者に見えない。マニュアルでは、インストール先の `gkill_server.exe` をコマンドプロンプトから実行して確かめる手順を書いた。
- **リリースノートの「更新するときの注意」に、AVX2 の無い CPU では起動しなくなることを書く**（1.1.15 の下書きを作るとき。gkill-release の手順 3）。
- 意味検索の行列計算（`semantic`）は、もともと実行時に CPU を調べて AVX2 の経路を選んでいるので、変わらない。
- どこか1か所でも指定が抜けると、その配布物だけ `v1` のまま出て、エラーにもならない。`src/tools/__tests__/release_scripts.test.mjs` が package.json の amd64 の `go build` 全部・インストーラー・テスト用 exe の環境変数を確かめる。

**追記（2026-12-22）:** デスクトップアプリ版 `gkill.exe` を廃止したので（[ADR-1008](1008-remove-desktop-app-gkill-exe.md)）、`build_windows_amd64_app` と `install_app` は無くなった。上の一覧のうち残るのは `build_windows_amd64`・`build_linux_amd64`・インストーラー・テスト用 exe。

## Evidence

`GOAMD64=v3 go build` でビルドした `gkill_server.exe` を `go version -m` で見ると `build GOAMD64=v3` が入り、この開発機（AVX2 あり）で起動する。
対応しない CPU での文言は Go 1.26 の `runtime/asm_amd64.s` の `bad_cpu_msg`。

## Related tests

- `src/tools/__tests__/release_scripts.test.mjs`（「GOAMD64=v3 で amd64 をビルドする」）
