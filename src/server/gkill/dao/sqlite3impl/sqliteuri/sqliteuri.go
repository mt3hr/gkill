// Package sqliteuri はファイルのパスを SQLite の file: URI にする。
//
// 本体（sqlite3impl.SQLiteFileURI）とプラグイン SDK（sdk.SQLiteFileURI）の両方が使う。
// SDK から sqlite3impl を import すると、SQLite を使わないプラグインにまで SQLite の driver が入るので、
// 標準ライブラリだけに依存するこのパッケージに置く。
package sqliteuri

import "strings"

// pathEscaper は SQLite の URI のパス部分で特別な意味を持つ文字だけを %HH へエスケープする。
// Replacer は1パスで置き換えるので、`%` をエスケープした結果の `%25` をもう一度エスケープすることはない。
var pathEscaper = strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F")

// FileURI はファイルのパス（またはメモリ DB の名前）を SQLite の file: URI にする（後ろに "?..." の引数を足してよい）。
//
// modernc の driver は "file:" で始まる DSN を SQLITE_OPEN_URI で開き、SQLite がパスを URI として解釈する。
// パスに `#` があるとそこから先を断片として捨て、**エラーを出さずに切り詰めた別のパスの DB を開く（無ければ作る）**。
// `%41` のような `%` + 16進2桁は文字にデコードされて別のパスになり、`?` はそこから先が引数になる。
// パスにはホーム（Windows では C:\Users\〈ユーザー名〉）と利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。
// エスケープするのは `%`・`#`・`?` の3つだけで、区切り文字（`\` / `/`）・空白・`&`・日本語はそのままでよい（SQLite が解釈しない）。
func FileURI(path string) string {
	return "file:" + pathEscaper.Replace(path)
}
