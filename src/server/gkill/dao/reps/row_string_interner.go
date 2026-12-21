package reps

// rowStringInterner は、1回の検索の行ループの中で、同じ値の文字列を1つにまとめる。
//
// 作成・更新の欄（アプリ名・端末名・利用者）と rep 名は、何万行あっても値の種類が少ない。
// SQLite のドライバは行ごとに新しい文字列を作るので、そのまま持つと同じ中身の文字列が行の数だけメモリに残る。
// 読んだ直後に、先に出てきた同じ値の文字列へ差し替えれば、ドライバが作ったほうはすぐ捨てられる。
//
// **確保の回数と量（allocs/op・B/op）は減らない。** ドライバが文字列を作る時点で確保は済んでいるため
// （Go 1.27 の driver.RowsColumnScanner を使えば減らせるが、今の go.mod は 1.26）。
// 減るのは、検索結果を持っているあいだのメモリ（kmemo 2万行で約 25%。cache_find_bench_test.go のベンチの値）。
// 理由と測り方は documents/adr/0230-cut-search-memory-by-interning-and-in-place-maps.md
//
// 1件だけ引く Get 系・履歴には使わない（行が少なく、map を作るぶん損になる）。
// どの関数に入れるかは row_string_interner_test.go のソースを調べるテストが確かめる。
type rowStringInterner struct {
	values map[string]string
}

// rowStringInternerMaxEntries は覚える値の上限。値の種類が多い列に誤って使っても、メモリが増え続けないようにする。
const rowStringInternerMaxEntries = 1024

func newRowStringInterner() *rowStringInterner {
	return &rowStringInterner{values: map[string]string{}}
}

// intern は s と同じ中身の、先に覚えた文字列を返す。初めての値なら覚えて s をそのまま返す。
func (in *rowStringInterner) intern(s string) string {
	if v, ok := in.values[s]; ok {
		return v
	}
	if len(in.values) < rowStringInternerMaxEntries {
		in.values[s] = s
	}
	return s
}

// internAuditFields は作成・更新の欄6つと rep 名を、まとめて差し替える。
func (in *rowStringInterner) internAuditFields(createApp, createDevice, createUser, updateApp, updateDevice, updateUser, repName *string) {
	*createApp = in.intern(*createApp)
	*createDevice = in.intern(*createDevice)
	*createUser = in.intern(*createUser)
	*updateApp = in.intern(*updateApp)
	*updateDevice = in.intern(*updateDevice)
	*updateUser = in.intern(*updateUser)
	*repName = in.intern(*repName)
}
