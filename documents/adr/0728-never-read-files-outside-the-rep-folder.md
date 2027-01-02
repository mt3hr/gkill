# ADR-0728: ファイルの記録の名前が rep のフォルダの外を指していたら、そのファイルを読まない

| | |
|---|---|
| Status | Accepted |
| Date | 2027-01-02 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「ファイルの記録（IDF）の場所は `idfContentPath` で組み立てる」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/idf_content_path.go` / `src/server/gkill/usecase/idf_kyou.go` / `src/server/gkill/api/semantic_search/files.go` |

## Context

ファイルの記録（IDF）は、rep のフォルダからの相対パスを `TargetFile`（JSON では `file_name`）に持つ。取り込みとアップロードは
フォルダの中の名前しか作らないが、`/api/update_idf_kyou` は要求の `file_name` を確かめずに保存していた。
同期で、ほかの端末の DB から入ってくることもある。

読む側は `filepath.Join(contentDir, TargetFile)` で絶対パスを作っていたので、`../` を含む名前だと rep のフォルダの外を指した。
ファイルの配信（`/files/`）とサムネイルは `SecureJoin` で断っていたが、絶対パス（`ContentPath`）を直接使う処理は
そのまま読んでいた。ZIP の中身の表示、`.md` / `.txt` の本文の検索、意味検索、MCP のファイルのパスと大きさ、「ファイルを開く」である。

意味検索は、組み立てた後のパスをさらに `os.ExpandEnv` で展開していた。`.${無い変数}.` という名前は展開すると `..` になるので、
組み立てるときに確かめるだけでは足りなかった。

## Decision

- **`ContentPath` は `idfContentPath` だけで組み立てる。** 中身は既存の `SecureJoin` で、フォルダの外を指す名前なら空文字にする。
  読む側で止めるので、前のバージョンで保存された記録にも、同期で入った記録にも効く。
- 組み立てた後のパスを、環境変数で展開しない。rep のフォルダは、設定を読むときに展開し終えている。
- **`ContentPath` が空の記録は、本文の無い記録として扱う。** キャッシュ rep の `FindKyous` は空の行を読み飛ばし、`FindIDFKyou` は
  空の行が1件でもあると全体をエラーにしていた。そのままだと、外を指す記録が1件あるだけで、共有ページと意味検索が使えなくなる。
  キャッシュを使わない rep と同じく、名前だけで判定して結果に入れる。
- 保存するとき（`UpdateIDFKyou`）も、外を指す名前へ変えようとしたら ERR000252（400）で断る。ただし、その記録に
  もう保存されている名前なら通す。断ると、その記録を削除できなくなる。

## Rejected alternatives

- **保存するときに断るだけにする** — もう保存された記録と、同期で入った記録には効かない。
- **`ContentPath` を使う側で1つずつ確かめる** — 使う側は5か所以上あり、足すたびに忘れるおそれがある。実際に、配信だけが
  確かめていて、ほかは確かめていなかった。
- **外を指す記録を、検索の結果から除く** — 利用者から見えなくなり、削除もできない。
- **シンボリックリンクの先まで確かめる** — フォルダの中に置いたリンクは、この PC のファイルを直接さわれる人が自分で作ったもので、
  取り込みも配信も今までリンクの先を読んでいる。API からリンクは作れない（アップロードは通常のファイルだけを書き、ZIP の展開は
  リンクを飛ばす）。

## Consequences

- `ContentPath` が空になりうる。使う側は、空なら読まずに終える（`os.Stat("")` はエラーになるが、`filepath.Clean("")` は `.` になる）。
- `SecureJoin` を通るので、rep のフォルダがドライブの直下（`D:\`）や `/` でも、中のファイルを断らないようにした。設定の `D:\` は
  読み込むときに `D:.`（D ドライブの現在のフォルダ）になるので、その形も絶対パスに直してから比べる。
- 名前に `$` を含むファイルも、意味検索の対象になる。今までは環境変数として展開され、見つからなかった。
- **前のバージョンで作った意味検索のデータは消さない。** 外を指す記録の中身を前に調べていた場合、そのとき取り出した文が
  意味検索の結果に出ることがある（新しく読むことは無い）。その記録を削除すれば出なくなる。

## Evidence

`file_outside_rep_test.go` を修正前のコードで実行すると、`../`・`..\`・サブフォルダを通る `../` の名前で、ZIP の中身、本文の検索、意味検索、
MCP のパスと大きさ、「ファイルを開く」が、どれも外のファイルに届いた。環境変数を使う名前は、意味検索だけが届いた。
絶対パスの名前は、どの処理も届かなかった。

## Related tests

- `src/server/gkill/api/gkill_server_api/file_outside_rep_test.go`
- `src/server/gkill/dao/reps/secure_join_test.go`
- `src/server/gkill/dao/reps/find_word_match_skip_body_test.go`
