# ADR-0907: 開発ツールの導入コマンドは、引数なしでリリース用まで全部入れる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-28 |
| Sources | `documents/reverse/dev-setup.md`「9. 開発ツールの一括セットアップ」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/tools/setup_gkill_develop_env.sh`・`src/tools/setup_gkill_develop_env_windows.mjs` の先頭のコメント |

## Context

`npm run setup_gkill_develop_env` は、リリースを作る Ubuntu / WSL のためのもので、テストに使うもの（Playwright の Chromium・ffmpeg・vips・gcc）と
npm の依存パッケージを入れず、Windows では動かなかった。新しく開発に参加する人は、何が足りないかをテストの失敗から探すことになる。
ffmpeg と vips は、無くてもテストがスキップされて成功と表示されるので、足りないことに気づけない。

## Decision

- 引数なしで、Android とリリースに使うものまで全部入れる。普段の開発（ビルド・起動・テスト）に使うものだけなら `-- --minimal` を付ける。
- Ubuntu / WSL と Windows に対応する。Windows には、配布物を WSL で作るときだけ使う 7za と Android NDK を入れない。
- `node_modules` があれば変えない。その OS で動かないことは検査で知らせ、入れ直すかは利用者が決める。
- 利用規約に自動で同意しない（Android SDK も winget も）。

## Rejected alternatives

- **引数なしでは普段の開発用だけを入れ、リリース用は `--all` にする** — 新しく参加する人の多くには、数 GB の Android SDK と規約への同意は要らない。
  それでも、コマンド1つで全部のテストとビルドができる状態になる分かりやすさを選んだ。規約に同意しなくても、残りは入る。
- **`npm ci` を毎回実行する** — `node_modules` には OS ごとに違う部品が入る。Windows と WSL で同じフォルダを使っていると、入れた側では動き、
  もう一方では Vite や Vitest が起動しなくなる。
- **`node_modules` があるかどうかだけで判定する** — 上の状態を「入っている」と判定してしまう。そのため、検査は Vite を実際に読み込み、Chromium を実際に起動する。
- **Windows にも NDK を入れる** — `src/tools/build_mobile.mjs` は Linux 版の NDK の clang を使い、`npm run release` は WSL で実行する。Windows に入れても使われない。
- **Chocolatey や Scoop を使う** — winget は今の Windows に入っていて、先に入れるものが増えない。
- **winget に `--accept-package-agreements` を付ける** — 利用者が読んでいない規約に、代わりに同意することになる。
- **macOS にも対応する** — 動くことを確かめる環境が無い。確かめていない導入コマンドを配らず、資料に手動の手順だけを書く。
- **Docker の開発用イメージ（devcontainer）を用意する** — Android・Wear OS・Windows インストーラーのビルドを含められず、別に保守するものが増える。

## Consequences

- 引数なしの実行は時間がかかり、数 GB を使う。PR を出すだけの人には `--minimal` を案内する（`CONTRIBUTING.md`）。
- **PowerShell では `npm run 〈名前〉 -- --check` の `--` が npm に届かず、引数が消える。** 見落とすと、検査だけのつもりで全部入れてしまう。
  npm が環境変数 `npm_config_check` に残すので、それも読む（`parseOptions`）。`npm run dev -- --api=…` も同じで、消えると普段使う 9999 につながる。
- winget のパッケージ名が変わると、Windows の導入だけが動かなくなる。自動のテストでは確かめられない。
- Go のバージョンは OS で違う。Ubuntu と CI は `src/server/go.mod` のバージョン、Windows は winget が配る最新のものになる。新しい Go で動きが変わった所は、
  Windows で新しく始めた人のテストだけが失敗して分かる（Go 1.27 では `json.Marshal` が文字列でないキーをエラーにしなくなり、`dao/skills` のテストが失敗した）。
- Ubuntu と Windows の導入は別の実装なので、入れるバージョンが同じことをテストが比べる。

## Evidence

`node_modules` を別の OS で入れたときに Vite が起動しないことと、PowerShell で引数が消えることは、実際に実行して確かめた。

## Related tests

- `src/tools/__tests__/setup_gkill_develop_env.test.mjs`
- `src/tools/__tests__/dev.test.mjs`
