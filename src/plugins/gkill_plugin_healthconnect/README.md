# gkill_plugin_healthconnect

Android の**ヘルスコネクト**の書き出し（設定の「データの書き出し」で作る ZIP）を読み、
歩数・睡眠・心拍などを gkill の記録として表示するプラグイン。

1本で KC（数値）と TimeIs（時間帯）を返し、gkill は native の記録と同じ型別ビューで描く（本文 HTML は持たない）。

| 何を | gkill の記録 | 時刻 |
| --- | --- | --- |
| 歩数・距離・総消費カロリー・活動消費カロリー・上った階数・獲得標高・中強度 / 高強度の活動時間 | 日別の KC（1日1系列1件） | その日の現地の正午 |
| 心拍数の平均・最小・最大・安静時心拍数・心拍変動 RMSSD・皮膚温の変化 | 日別の KC | その日の現地の正午 |
| 睡眠時間・深い睡眠・浅い睡眠・レム睡眠・睡眠中の覚醒・運動時間 | 日別の KC | その日の現地の正午 |
| 体重・体脂肪率・最高血圧・最低血圧 | 測定ごとの KC（血圧は上と下で2件） | 測定の時刻 |
| 睡眠 | TimeIs `睡眠(ヘルスコネクト)` | 開始（終了の Kyou は終了） |
| 運動 | TimeIs `<運動の種類>(ヘルスコネクト)`（53 なら `ウォーキング(ヘルスコネクト)`） | 開始（終了の Kyou は終了） |

**記録の名前は全部「(ヘルスコネクト)」で終わる。** Fitbit プラグインの「歩数」と推移グラフ（Dnote）で混ざらないようにするため。
名前は推移グラフで同じ系列にまとめるキーなので後から変えない。全部の名前は設定画面の「記録の名前」に並ぶ。
タグは `HealthConnect` と指標のタグの2つ。**指標のタグは Fitbit プラグインのタグ（Fitbit / Google Health）と同じ書き方にそろえる**
（`series.go` の `Tag`）。単位は付けず、日ごとに足すものは `(日計)`、日平均は `(日平均)`、測定値はかっこなし。
Fitbit に同じ指標があれば、その名前そのもの（`歩数(日計)`・`体重`・`心拍変動(HRV)` など。`SameAsFitbit`）にして、
rykv のタグツリーで両方の記録をまとめて選べるようにする。出所は一緒に付く `HealthConnect` / `fitbit` タグで分かる。
Fitbit に無い指標は同じ書き方で名付ける（`睡眠時間(日計)`・`皮膚温の変化(日平均)`・`体脂肪率`・`最高血圧` など）。
皮膚温の変化は基準からの差なので、温度そのものである Fitbit の皮膚温とは重ねない。睡眠と運動の時間帯は、記録の名前から
「(ヘルスコネクト)」を外したもの（`睡眠`・`ウォーキング` など）。タグは検索のたびに作るので、変えてもキャッシュは作り直さない。

## セットアップ

### 1. ビルド

```bash
cd src/plugins/gkill_plugin_healthconnect
go build .

# Windows 向けにクロスコンパイルする場合
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_healthconnect.exe .
```

### 2. 配置

```
$GKILL_HOME/plugins/{userID}/gkill_plugin_healthconnect/
    manifest.json                   # 必須。バイナリに埋め込んであるので --gkill-print-manifest で出せる
    gkill_plugin_healthconnect.exe  # Windows
    config.json                     # 初回起動時に自動生成される。既存のものは上書きされない
```

ディレクトリ名・`manifest.json` の `name`・`executable` は**すべて `gkill_plugin_healthconnect`** で一致させること。
`manifest.json` とデフォルトの `config.json` は `--gkill-print-manifest` / `--gkill-print-config` でバイナリ自身から出せる。

> **PowerShell 5.1 では `>` を使わないこと。** UTF-16LE で書かれ、正しく読めない `manifest.json` は
> `plugin_manager.go` が**警告を出さずに読み飛ばす**（詳しくは `gkill_plugin_codex` の README）。

置いたら gkill を再起動する。

### 3. 取り込み元のフォルダを指定する

ヘルスコネクトの設定の「データの書き出し」で ZIP を作り、**展開せずそのまま**置く。
`config.json` の `source_dirs` にそのフォルダを書く（設定画面からも編集できる）。デフォルトは `$GKILL_USER_DATA/HealthConnect` と `$GKILL_USER_DATA/HealthConnect_*`。
`$GKILL_USER_DATA` はその利用者のデータのフォルダ（デフォルトでは `$GKILL_HOME/datas/{userID}`）で、`HealthConnect` のフォルダはプラグインが作る。

```json
{
  "source_dirs": [
    "$GKILL_USER_DATA/HealthConnect",
    "$GKILL_USER_DATA/HealthConnect_*"
  ]
}
```

フォルダを指定するとその下の `*.zip` を再帰的に探し、中に `health_connect_export.db` があるものを書き出しとして読む。
**ZIP の名前は見ない**（「ヘルスコネクト.zip」は端末の言語で名前が変わる）。

書き出しは毎回データ全体を含む。週ごとの書き出しを `HealthConnect_<端末>_<日付>/` のように別のフォルダへ並べて置いてよい。

### 4. 表示の言語

`config.json` の `language`（`ja` / `en` / `zh` / `ko` / `es` / `fr` / `de`。設定画面の言語の欄でも選べる）で、
設定画面と**記録の名前**（KC / TimeIs のタイトル）の言語が決まる。無ければ OS の言語、OS が7言語のどれでもなければ英語。
訳は `locales/<言語>.json`（バイナリに埋め込み）。

- 記録の名前はどの言語でもヘルスコネクトのサフィックスで終わる（`Steps (Health Connect)`・`걸음 수 (헬스 커넥트)` など）。
  推移グラフ（Dnote）は名前でまとまるので、**言語を変えると推移グラフの設定も新しい名前に合わせ直す必要がある**
- 日本語の名前は多言語対応の前と1文字も変えていない（Dnote の集計のキー。`i18n_test.go` が確かめる）
- キャッシュには日本語の名前を入れ、Kyou を作るときに訳す。言語を変えてもキャッシュは作り直さない（ZIP を展開し直さない）
- Kyou の ID・タグ・`data_type`・rep 名は言語で変わらない（タグは日本語のまま）。語の検索は表示の言語の名前で一致を判定する

## 動作の要点

### アプリの重なりは優先順位でまとめる

歩数・距離・消費カロリーなどは、スマホ本体の歩数計・Fitbit・Google Fit などの複数のアプリが同じ時間帯に書いている。
単純に足すと2〜3倍になる。ヘルスコネクト自身の集計と同じく、全記録の境界で時間を細かく区切り、
区間ごとに**ヘルスコネクトの優先順位**（アプリの「データの優先順位」）で記録を1つだけ採って、重なった長さで按分して足す。

- **優先順位に載っていないアプリの値は数えない**（ヘルスコネクトと同じ）。カテゴリの優先順位そのものが無いときだけ全アプリを使う。
- 区間は、採った記録の開始時のオフセットで見た現地の0時でさらに切って日に振る。
- 心拍・安静時心拍・心拍変動・皮膚温は累積値ではないので、全アプリの測定値から日平均・最小・最大を出す。
- 睡眠と運動のセッションは、優先順位の高い順に採り、下位のセッションは長さの半分以上が採用済みと重なれば捨てる。
- 体重・体脂肪率・血圧は、違うアプリどうしで ±60 秒以内・値の差が許容幅以内の測定を1件にまとめる（同じアプリの記録はまとめない）。

総消費カロリーは、ヘルスコネクトのアプリの表示より小さい日がありうる（アプリは記録の無い時間を基礎代謝で埋めている可能性がある。
このプラグインは書かれた記録だけを足す）。

### 書き出しが溜まっていく扱い

- (系列, 日) ごとに**一番新しい書き出しの値だけ**を使う。書き出しをまたいで足さない。新しい書き出しに無い日だけ古い書き出しの値を使う。
- 書き出しの新旧は、ZIP の中の DB の時刻 → 書き出しの中の最新の記録の時刻 → 中身の識別子（`CRC32:Size`）の順で決める。
- 同じ ZIP が何か所にあっても、中身（`CRC32:Size`）が同じなら1つの書き出しとして1回だけ読む。
- 書き出し1つを読むのは中身が新しいときの1回だけ。採用しなかった行は消す（消さないと行数が書き出しの数の2乗で増える）。
  一番新しい書き出しを消したときは、古い書き出しを読み直して値を戻す。
- 読めなかった書き出しは、設定を保存したときと `generate_plugin_cache` のときだけ読み直す（5分ごとの定期確認では読み直さない）。
- 取り込み元が丸ごと見つからない回（外付けのドライブが外れているなど）は、取り込んだ書き出しを消さない。

### ZIP の中の SQLite は一時ファイルへ展開して読む

SQLite は ZIP の中を直接開けないので、キャッシュフォルダの `extract/<pid>/` へ少しずつ書き出しながら展開し、読み終えたらすぐ消す。
展開の前に先頭16バイトで SQLite かを確かめ、ZIP の CRC32 が合わなければ途中のファイルを消してエラーにする。
書き出し1つは数百 MB あり、展開と読み取りに数十秒〜数分かかる（取り込みはバックグラウンド）。
2GiB を超える DB は SDK が読まない。

### 時刻とタイムゾーン

ヘルスコネクトの記録はすべてゾーンオフセットを持つので、`time.Local` も tzdata も使わない。
日別の記録の時刻は、その日の記録で最も多いオフセットで見た現地の正午（旅行した日は正午がずれうる）。

### Kyou の ID

UUIDv5（名前空間はこのプラグイン固有の固定値）。種に値・オフセット・書き出しを入れないので、
優先順位や書き出しが変わっても同じ日・同じ測定の ID は変わらず、利用者が付けたタグやテキストが外れない。

| 種類 | 種 |
| --- | --- |
| 日別 | `gkill_plugin_healthconnect\|<系列キー>\|<YYYY-MM-DD>` |
| 測定 | `gkill_plugin_healthconnect\|measure\|<種類>\|<ヘルスコネクトの uuid>` |
| セッション | `gkill_plugin_healthconnect\|session\|<sleep または exercise>\|<ヘルスコネクトの uuid>` |

uuid を書き直すアプリの測定・セッションでは、付けたタグが外れうる。

## プラグイン情報

| 項目 | 値 |
| --- | --- |
| `name` / `executable` | `gkill_plugin_healthconnect` |
| `rep_name` | `HealthConnect` |
| `data_type`（manifest） | `kc`（代表の種類。各 Kyou は `kc` / `timeis_start`） |
| `provides` | `kc` / `timeis` / `tag` |
| キャッシュ | `$GKILL_HOME/caches/plugin_cache/{userID}/gkill_plugin_healthconnect/cache.db` |

## ファイル構成

| ファイル | 役割 |
| --- | --- |
| `main.go` | `sdk.Handler` の登録、`kyouOf`（行 → Kyou と型別データ）、ワード検索 |
| `types.go` | 定数（rep 名・data_type・タグ）、`recordRow` |
| `hcconst.go` | ヘルスコネクトの定数（カテゴリ・睡眠段階・活動の強さ） |
| `series.go` | 記録の名前の訳のキー・単位の換算・桁・タグの表（`registryVersion`） |
| `i18n.go` | 訳（`locales/*.json` の埋め込み）、運動の種類の名前、キャッシュの日本語の名前から表示の言語への変換 |
| `config.go` | `config.json` のデフォルトと解釈 |
| `source.go` | ZIP の列挙と、中身ごとに書き出しをまとめる |
| `extract.go` | 一時ファイルへの展開と後始末 |
| `hcdb.go` | 書き出しの DB を読む（表と列の有無の確認・アプリ名・優先順位・区間と時点の記録） |
| `priority.go` | 累積値を時間順に見ながら優先順位でまとめる処理 |
| `vitals.go` | 心拍・安静時心拍・心拍変動・皮膚温の日別集計 |
| `sessions.go` | 睡眠・運動のセッションの重なりの除去と内訳 |
| `measurements.go` | 測定の重複の除去 |
| `ingest.go` | 書き出し1つを読んで日別の値・測定・セッションにする |
| `cache.go` | SQLite キャッシュ、書き出しの同期、再集計、不要な行の削除 |
| `query.go` | 一覧・1件・設定画面の統計（ZIP を開かない） |
| `builder.go` | 常駐ビルダ |
| `html.go` | 設定画面（`sdk/configview`） |
| `uuid.go` | UUIDv5 |

## テスト

```bash
cd src/plugins/gkill_plugin_healthconnect
go test ./...
```

書き出しの DB と ZIP はテストの中で組む（`fixture_test.go`）。値はすべて合成値（歩数 10000、パッケージ `com.example.*`）。
実際の書き出しの DB や ZIP をコミットしないこと。

## 関連資料

- [ADR-0322](../../../documents/adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md) — ZIP の中の SQLite を一時ファイルへ展開して読み、アプリの重なりは優先順位でまとめる
- [ADR-0312](../../../documents/adr/0312-fitbit-one-data-source-per-day.md) — Fitbit プラグインの「1日1系統だけ採る」方式（こちらでは採らなかった）
- [plugin-system.md](../../../documents/reverse/plugin-system.md) — プラグインの仕組み全体
