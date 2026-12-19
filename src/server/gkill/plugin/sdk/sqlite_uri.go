package sdk

import "github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl/sqliteuri"

// SQLiteFileURI はファイルのパスを SQLite の file: URI にする（後ろに "?..." の引数を足して sql.Open へ渡す）。
// プラグインは sql.Open("sqlite", ...) の DSN を "file:" + パスの連結で組まず、必ずこれを通すこと。
//
// modernc の driver は "file:" で始まる DSN を URI として開くので、パスに `#` があると
// **エラーを出さずにそこで切り詰めた別のパスの DB を開く（無ければ作る）**。`%41` のような `%` + 16進2桁は
// 文字にデコードされて別のパスになる。キャッシュ DB のパス（CacheDBPath）にはホーム（Windows では
// C:\Users\〈ユーザー名〉）と利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。
// 本体と同じ規則（sqliteuri.FileURI）を使う。sqliteuri は標準ライブラリだけに依存するので、
// SQLite を使わないプラグインに SQLite の driver を持ち込まない。
func SQLiteFileURI(path string) string {
	return sqliteuri.FileURI(path)
}
