package gkill_server_api

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// JSONを返すハンドラは「defer の中で response をエンコードする」形で書かれていて、
// その1箇所が唯一の書き込み点になっている。HTTPステータスはそこより前に書かないと反映されない
// (本文を1バイト書いた時点でnet/httpが200を確定させる)。
//
// つまり新しいハンドラを既存のコピペで作ると、writeErrorStatus の1行だけが抜けて
// **そのエンドポイントだけ、異常時も200を返す状態に戻る**。エラーは errors 配列に
// 入っているので画面は普段どおり動き、気付く手立てが無い。
//
// そこでソースをスキャンして、エンコード行の直前に writeErrorStatus があることを自動で確認する。

// canonicalEncode はJSONハンドラ共通のエンコード行。
const canonicalEncode = "err := json.NewEncoder(w).Encode(response)"

// writeErrorStatusCall は直前に来ていなければならない呼び出し。
const writeErrorStatusCall = "writeErrorStatus(r.Context(), w, response.Errors)"

// sharedServeCall は、意味検索の API の共通処理（semantic_handler_helper.go）を使う呼び出し。
// エンコードもステータスも共通処理が書くので、ハンドラのファイルには canonicalEncode が無い。
// 共通処理そのものは TestSharedServeWritesErrorStatus が見る。
const sharedServeCall = "serveSemantic(w, r, request, response, "

// statusExemptHandlers はこの検査の対象外にするファイル。
//
// いずれも「GkillErrorを載せるレスポンス構造体を持たない」経路で、
// 自前で WriteHeader を呼んでステータスだけを返している。
var statusExemptHandlers = map[string]string{
	"handle_file_serve.go":                "/files/ のバイナリ配信。JSONを返さない",
	"handle_urlog_bookmarklet_address.go": "ブックマークレットからの遷移。ステータスだけを返す(ファイル冒頭に理由あり)",
	"handle_urlog_bookmarklet_page.go":    "ブックマークレット設置ページ。HTMLを返す",
}

// TestAllJSONHandlersWriteErrorStatus は、全ハンドラのエンコード行の直前に
// writeErrorStatus があることを確認する。
//
// **失敗したら、ハンドラを足したのに writeErrorStatus の1行を入れていない。**
// defer の中の json.NewEncoder(w).Encode(response) の直前へ
// writeErrorStatus(r.Context(), w, response.Errors) を足すこと。
func TestAllJSONHandlersWriteErrorStatus(t *testing.T) {
	files, err := filepath.Glob("handle_*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("handle_*.go が1つも見つからない（テストの場所が変わった可能性がある）")
	}

	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		if _, exempt := statusExemptHandlers[filepath.Base(file)]; exempt {
			continue
		}

		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}

		lines := strings.Split(string(body), "\n")
		found := strings.Contains(string(body), sharedServeCall)
		for i, line := range lines {
			if !strings.Contains(line, canonicalEncode) {
				continue
			}
			found = true
			if i == 0 || !strings.Contains(lines[i-1], writeErrorStatusCall) {
				t.Errorf("%s:%d の %q の直前に %q が無い。"+
					"本文より先にステータスを書かないと、異常時も200で返る",
					file, i+1, canonicalEncode, writeErrorStatusCall)
			}
		}
		if !found {
			t.Errorf("%s に %q が無い。JSONハンドラの書き方を変えたなら、"+
				"このテストと statusExemptHandlers も見直すこと", file, canonicalEncode)
			continue
		}
		checked++
	}

	// スキャンの対象が0件になっていないことを確かめる（グロブやファイル名の規約が変わったとき用）。
	if checked < 80 {
		t.Errorf("検査できたハンドラが %d 本しか無い。ハンドラの命名か場所が変わった可能性がある", checked)
	}
}

// TestSharedServeWritesErrorStatus は、共通処理もエンコード行の直前でステータスを書くことを確認する。
// ここから抜けると、共通処理を使うハンドラの全部が、異常時も200を返すようになる。
func TestSharedServeWritesErrorStatus(t *testing.T) {
	body, err := os.ReadFile("semantic_handler_helper.go")
	if err != nil {
		t.Fatal(err)
	}
	encodes := regexp.MustCompile(`(?m)^.*\n.*json\.NewEncoder\(w\)\.Encode\(.*$`).FindAllString(string(body), -1)
	if len(encodes) != 1 || !strings.Contains(encodes[0], "writeErrorStatus(r.Context(), w, *common.errors)") {
		t.Errorf("共通処理のエンコード行が1つでないか、直前に writeErrorStatus が無い: %q", encodes)
	}
}

// TestStatusExemptHandlersExist は免除リストのファイルが実在することを確認する。
//
// 免除リストに存在しないファイル名が残っていると、リネームで検査を外れたハンドラを
// 見逃す。ファイルを消したりリネームしたりしたときにここで気付ける。
func TestStatusExemptHandlersExist(t *testing.T) {
	for file, reason := range statusExemptHandlers {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("statusExemptHandlers の %s (%s) が実在しない。"+
				"リネーム・削除したなら免除リストも直すこと", file, reason)
		}
	}
}

// TestMiddlewaresWriteStatusWithJSONBody は、ハンドラより手前で打ち切る2経路が
// ステータスとJSON本文の両方を書いていることを確認する。
//
// 認証ミドルウェアとローカル限定アクセスのフィルタは、以前は本文だけ(または本文すら無しで)
// 返していた。クライアントはステータスを見ずに res.json() するので、
// 本文が空だとそこで例外になり、認証エラーが「証明書が必要です」と表示される。
func TestMiddlewaresWriteStatusWithJSONBody(t *testing.T) {
	// 直に json.NewEncoder(w).Encode(...) を書くとステータスを書き忘れられるので、
	// 必ず writeGkillErrorResponse を通す。
	rawEncode := regexp.MustCompile(`json\.NewEncoder\(w\)\.Encode\(`)
	// 逆に、単独の w.WriteHeader(...) は本文なしでステータスだけを返す書き方。
	// readAuthBody の 413/500 が実際にこの形で書かれていて（2026-08-24 に修正）、
	// 上の2検査では検出できなかった。ステータスも本文も writeGkillErrorResponse に任せること。
	rawWriteHeader := regexp.MustCompile(`w\.WriteHeader\(`)

	for _, file := range []string{"auth_middleware.go", "filter_local_only.go"} {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		text := string(body)

		if !strings.Contains(text, "writeGkillErrorResponse(") {
			t.Errorf("%s が writeGkillErrorResponse を使っていない。"+
				"ステータスと本文の両方を書くにはこのヘルパを通すこと", file)
		}
		if rawEncode.MatchString(text) {
			t.Errorf("%s が json.NewEncoder(w).Encode( を直に書いている。"+
				"writeGkillErrorResponse を使うこと（ステータスの書き忘れを防ぐため）", file)
		}
		if rawWriteHeader.MatchString(text) {
			t.Errorf("%s が w.WriteHeader( を直に呼んでいる。"+
				"本文なしのステータスだけが返り、クライアントの res.json() が例外になる。"+
				"writeGkillErrorResponse を使うこと", file)
		}
	}
}
