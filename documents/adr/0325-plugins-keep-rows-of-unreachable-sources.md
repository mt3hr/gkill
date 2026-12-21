# ADR-0325: プラグインは、取り込み元が今は確かめられないとき、その取り込み元の行をキャッシュから消さない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `.claude/skills/gkill-plugin/SKILL.md` / `src/plugins/README.md` / `documents/reverse/plugin-system.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/source_presence.go`（`SplitMissing` / `MarkUnreadable` / `StaleMtimeUnix` / `ArchiveReadFailed`） / `src/server/gkill/plugin/sdk/source.go`（`ExpandSourcePatterns` / `OpenSources`） / `src/plugins/gkill_plugin_{antigravity,claudecode,codex,vrchat,google_locationhistory,archived_git_commit_log}/cache.go` / `src/plugins/gkill_plugin_fitbit/builder.go` |

## Context

ファイル単位の差分キャッシュを持つ7本（antigravity・claudecode・codex・vrchat・fitbit・google_locationhistory・archived_git_commit_log）は、
スキャンで見つからなくなったファイルの行を `cache.db` から消す。元が消えたら、次の構築で検索結果からも消えるようにするため。

ところが、外付けのドライブを外している・NAS に届かない・フォルダを読む権限が無いときも、スキャンの結果は同じ「見つからない」になる。
SDK もプラグインもスキャンのエラーを捨てていたので、区別できなかった。常駐ビルダーは数分おきに動くので、
ドライブを外すと数分で記録が一覧から消え、つなぎ直して構築し直すまで戻らなかった。

ヘルスコネクトだけは `allowRemoval`（取り込み元が1つも見つからないときは消さない）を持っていた。
ただし、複数の取り込み元のうち1つだけが外れているときは守れず、設定から外したときの扱いとも分けられない。
本体のキャッシュの整理（[ADR-0232](0232-remove-unused-caches-after-30-days.md)）も「無い」と「確かめられない」を分けるが、
そちらは作り直せるキャッシュが対象なので30日の猶予も付ける。検索に出る行に猶予を付けると、消した記録が検索に出続ける。

## Decision

- **見つからなくなったファイルは、行を消す前に `SplitMissing` で「消えた」と「確かめられない」に分ける。** 確かめられないものの行は残す。ファイルごとに判定するので、
  1つの取り込み元が外れていても、ほかの取り込み元の追加・更新・削除はふつうに反映される。
- **「消えた」とみなすのは、残っている一番近い親フォルダの一覧を読めて、そこに名前が無いときだけ。** ドライブや共有の先頭が無い、一覧を読めない、名前はあるのに開けない、
  スキャンの途中で読めなかった場所（`MarkUnreadable`）の下、は残す。
- **Linux・macOS・Android でドライブをつなぐ決まった場所**（`/Volumes`・`/media`・`/mnt`・`/run/media`・`/storage` など）では、名前が無い・直下のフォルダが空でも残す。
  外すとフォルダごと無くなるか、空のフォルダに見えるため。
- **猶予の日数は付けない。** 消えたと分かったものは、次の構築で今までどおり消える。
- **設定（`source_dirs`）から外した場所の行は、つながっていなくても消す。** 今の指定に合うかだけで判定する。
- **残すファイルは「前回から変わっていないファイル」として扱い、重複の判定に加える。** 同じ会話が別の場所や保管先（[ADR-0324](0324-plugins-keep-source-logs-in-plugin-folder.md)）にもあるとき、
  二重にならないようにする。fitbit は、外した書き出しも世代の並びに入れたままにするので、日次の値が古い書き出しの値へ変わらない。
- **言語の変更では、行を先に全部消さない。** `file_cache.mtime_unix` を `StaleMtimeUnix` にして全部を読み直しの対象にする。読めたものから入れ替わり、読めないものは前の言語のまま残る。
  fitbit のタイムゾーンの変更も同じで、`size` に負の値を入れる。
- **読んでいる途中で読めなくなったファイル・ZIP は、前回の行を残し、読み終えたことにしない。** 次の構築で読み直す。書きかけや同期の途中で開けない ZIP も、前の行を残す。

## Rejected alternatives

- **行に30日の猶予を付ける** — 本当に消した記録が、その間ずっと検索に出る。
- **取り込み元が1つでも読めなければ、その回は何も消さない** — いつも外している取り込み元が1つあるだけで、ほかの場所で消した記録がいつまでも残る。
- **`source_dirs` の指定ごとに判定する** — `~/Kyou/ClaudeCode_*` のような指定は、合うフォルダが1つでもあれば「読めた」になり、その中の1つだけが外れていることが分からない。
- **フォルダが見つからなければ、いつも残す** — 取り込み元のフォルダごと消したときに記録が残り続ける。Windows では、外れたドライブはドライブ文字ごと無くなるので、フォルダだけが無いのは消えたと判断できる。
- **ドライブのシリアル番号を覚えて、同じドライブかを確かめる** — OS ごとに別の実装が要り、ネットワークの共有では取れない。
- **つなぐ場所を `/proc/mounts` などで調べる** — 外れたあとには載っていないので、「前はつながっていた」ことまで保存しないと判定できない。決まった場所の表で足りる。

## Consequences

- ドライブを外している間も、前回までに取り込んだ記録が一覧と検索に出る。
- 次の作り直しは、今までどおり全部の行を先に消す。取り込み元が見えないと、つなぎ直すまでその分は出ない。
  プラグインの更新によるスキーマ（`cacheSchemaVersion`）の変更、fitbit の指標の表の変更、vrchat のログのタイムゾーンの変更（残すと、同じ起動が別の記録として二重になる）、`clear_cache`。
- 見分けられない場合がある。同じドライブ文字に別のドライブがつながっているときと、決まった場所以外につないだドライブが外れて空のフォルダに見えるときは、「消えた」と判断して行を消す（つなぎ直せば戻る）。
- 反対に、`/mnt/nas` のような場所の中身を本当に全部消したときは、行が残る。設定から外せば消える。
- chatgpt・claudeai・gemini（全部を作り直す方式）とヘルスコネクト（`allowRemoval`）は変えていない。
- SDK とプラグインの変更なので、バイナリを作り直して配り直すまで反映されない。

## Evidence

速度の実測は無い。Windows で、隔離したフォルダを `subst` で一時的なドライブ文字にし、claudecode と fitbit のバイナリを `--gkill-build-cache` で動かして、
ドライブを外しても行が残ること、つなぎ直しても増えないこと、ファイルを消すと行が消えることを確かめた（合成データ）。
Linux（WSL）では、同じテストが通ることだけを確かめた。Linux・macOS・Android で本物のドライブを抜き差しした確認はしていない。

## Related tests

- `src/server/gkill/plugin/sdk/source_presence_test.go`（消えた・外れている・読めない・設定から外した・保管先のコピー・ZIP の見分け）
- `src/plugins/gkill_plugin_{antigravity,claudecode,codex,vrchat,fitbit,google_locationhistory,archived_git_commit_log}/unreachable_source_test.go`
  （外しても行が残る・つなぎ直しても増えない・本当に消えたら消える・設定から外したら消える・読んでいる途中の失敗で残る）
