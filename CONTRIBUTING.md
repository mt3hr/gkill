# 開発に参加する / Contributing

gkill へのバグの修正・機能の追加・資料の改善を、Pull Request（PR）で受け付けています。
Pull requests are welcome. Issues are disabled, so please use a (draft) pull request for questions and proposals too. English is fine.

## 窓口

- **修正・追加・質問・提案**: PR で送ってください。Issue は使っていません。まだコードが無い相談や、大きな変更を始める前の確認は、
  考えを書いた下書きの PR（Draft）で構いません。
- **脆弱性**: PR に書かず、[SECURITY.md](SECURITY.md) の手順で報告してください。

個人開発のプロジェクトなので、返事に時間がかかることや、方針が合わず取り込めないことがあります。

## 始め方

1. リポジトリをフォークしてクローンする（ホームフォルダの直下は避ける。gkill の記録の保存先 `$HOME/gkill` と同じ名前になるため）
2. [環境構築資料](documents/reverse/dev-setup.md) の 2 章のとおりに、開発ツールを入れて起動する

   ```bash
   npm run setup_gkill_develop_env -- --minimal
   npm run build_test_server
   ```

3. **普段 gkill を使っている PC では、`--gkill_home_dir` と `--address` を必ず付けて起動する。** 付けないと、自分の記録を開発中のコードで開いてしまいます

`--minimal` を外すと、Android / Wear OS のアプリと配布物の作成に使うものまで入ります。サーバーと Web の画面だけを触るなら要りません。

## コードを変える前に

[AGENTS.md](AGENTS.md) の「触る場所ごとの必読資料」の表から、変えるファイルに合う行の資料を読んでください。AI エージェント向けに書いてありますが、
人にも同じ決まりです。gkill には、守らなくてもエラーが出ず、検索結果だけが変わるような決まりが多くあります。

コードの構成は [リバース資料](documents/reverse/README.md)、そうなっている理由と採用しなかった案は [ADR](documents/adr/README.md) にあります。
コメントと資料は日本語で書いています。日本語で書けない場合は、英語のままで構いません。

## PR を出す前に

変えたところに合わせて実行してください。CI でも、Go・フロントエンド・プラグイン・資料の検査を実行します。

| 変えたもの | 実行するもの |
|---|---|
| どれでも | `npm run verify_docs`（コミットのときにも自動で実行される） |
| Go | `npm run test_server` |
| Web の画面 | `npm run lint` / `npm run type_check` / `npm run test_client_unit` |
| 画面の操作の流れ | `npm run build_test_server` のあと `npm run test_client_e2e -- 〈spec の名前〉` |
| プラグイン | `npm run test_plugins` |
| Android / Wear OS | `npm run test_android` / `npm run test_wear_os` |

全部（`npm test`）を実行する必要はありません。詳しくは [テストガイド](documents/reverse/testing-guide.md) を見てください。
PR には、何が起きていて、どう変わるかを書いてください。

## 個人の情報を入れない

gkill は個人の記録を扱います。コード・テスト・資料・コミットメッセージ・画面の画像に、自分や他人の記録、氏名、メールアドレス、
自分の PC のパスを入れないでください。テストのデータは架空の値で作ります。

## やらなくてよいこと

次の作業は管理者が行います。鍵や専用の環境が無くて実行できなくても、PR を出すのに問題はありません。

- リリース（`npm run release`・`npm run verify_release_gate`）と、APK の署名
- リリース前に仮想マシンで行う確認（`npm run test_ai_clients_vm`）と、導入動画・マニュアルの画像の撮影
- バージョンの変更とリリースノート

## ライセンス

送っていただいた変更は、gkill と同じ [MIT ライセンス](LICENSE) で公開します。
