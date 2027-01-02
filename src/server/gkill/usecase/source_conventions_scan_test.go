package usecase

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// このファイルは「規約から外れた書き方が再び現れていないか」をソーススキャンで確認する。
// どれも、外れても go build も go vet も通り、実行時にエラーも出ずに
// 気づかないうちに間違った結果を返す種類のズレなので、自動チェックでしか気付けない。

const (
	// スキャンの起点。usecase パッケージから見た gkill ディレクトリ
	sourceScanGkillRoot = ".."
	// go.mod のある src/server
	sourceScanModuleRoot = "../.."
	sourceScanModulePath = "github.com/mt3hr/gkill/src/server"
)

// splitSourceLines はソースを行に分ける。CRLF は LF に揃えてから分ける。
//
// Windows の作業ツリー（core.autocrlf=true）では .go が CRLF で展開されるので、"\n" だけで分けると
// 各行の末尾に "\r" が残る。すると行末を `$` で固定した正規表現も、字下げの無い "}" との一致も
// エラーも出ずに外れ、LF で展開する CI では通るのに手元でだけ失敗する（または検査の範囲が広がって見逃す）。
// 行に分けるときは必ずここを通し、行ごとに "\r" を削る手当てを散らさないこと。
func splitSourceLines(content string) []string {
	return strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
}

// walkGoFiles は root 配下の .go ファイルを1つずつ fn へ渡す。
// includeTest=false ならテストファイルは渡さない。
// 「スキャン対象が0件でも違反なしで通る」のを防ぐため、読めたファイル数を返す。
func walkGoFiles(t *testing.T, root string, includeTest bool, fn func(path string, content string)) int {
	t.Helper()
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		if !includeTest && strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		fn(filepath.ToSlash(path), string(content))
		return nil
	})
	if err != nil {
		t.Fatalf("%s のスキャンに失敗した: %v", root, err)
	}
	if scanned < 100 {
		t.Fatalf("スキャンできたGoファイルが %d 件しかない。rootの指定(%s)が間違っている可能性がある", scanned, root)
	}
	return scanned
}

// 書き込み後のキャッシュ反映のエラーを `_ =` で捨てている箇所。
// 反映が失敗しても呼び出し元には何も伝わらず、次の UpdateCache（デフォルトでは自動で実行されない）まで
// 古い応答が見え続ける（その間にPWAがキャッシュするとずっと古いまま）。
// KFTL の13箇所がこの形だったので、wrap + slog へ揃えたうえで確認する。
var discardedWriteThroughPattern = regexp.MustCompile(`_\s*=\s*[\w.]*\.WriteThrough\w*Cache\(`)

func TestWriteThroughCacheErrorIsNotDiscarded(t *testing.T) {
	violations := []string{}
	walkGoFiles(t, sourceScanGkillRoot, false, func(path string, content string) {
		for i, line := range splitSourceLines(content) {
			if discardedWriteThroughPattern.MatchString(line) {
				violations = append(violations, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
	})
	if len(violations) != 0 {
		t.Fatalf("write-through のエラーを無視している。wrap して slog へ出すこと:\n%s", strings.Join(violations, "\n"))
	}
}

// PeriodOfTimeWeekOfDays を nil ガード無しで len() する箇所。
//
// UsePeriodOfTime 相当の判定は「開始/終了時刻のどちらかが入っていれば真」なので、
// 曜日を1つも指定していない（= nil）ときにも曜日フィルタの分岐へ入る。
// そこで `len(...) == 7` だけを見ると nil が「7曜日ではない」と判定され、
// 許可曜日が1つも立たずに全件が消える。エラーは出ない。
// find_filter.go / sqlite3impl_util.go / git_commit_log_repository_local_dir_impl.go の
// 3実装すべてで起きた間違いなので、4箇所目が生まれないよう確認する。
var weekOfDaysLenPattern = regexp.MustCompile(`len\([\w.]*PeriodOfTimeWeekOfDays\)`)

func TestPeriodOfTimeWeekOfDaysHasNilGuard(t *testing.T) {
	violations := []string{}
	walkGoFiles(t, sourceScanGkillRoot, false, func(path string, content string) {
		if !weekOfDaysLenPattern.MatchString(content) {
			return
		}
		// 同じファイルの中で nil と比べていること。
		// 行単位で見ると `if q.X == nil { ... } else if len(q.X) == 0 {` の形が引っかかるので、
		// 判定はファイル単位にしてある。
		if strings.Contains(content, "PeriodOfTimeWeekOfDays == nil") ||
			strings.Contains(content, "PeriodOfTimeWeekOfDays != nil") {
			return
		}
		violations = append(violations, path)
	})
	if len(violations) != 0 {
		t.Fatalf("PeriodOfTimeWeekOfDays を nil ガード無しで len() している。nil=曜日制限なし を先に外すこと:\n%s",
			strings.Join(violations, "\n"))
	}
}

// どこからも import されていないパッケージ。
//
// dao/reps/cache/rep_cache_updater/ が dao/reps/rep_cache_updater/ の
// バイト単位の複製として放置され、片方だけテストが薄いまま二重管理されていた。
// go build も go vet も通るので、到達可能性は別途数えるしかない。
var (
	// 外部モジュール（src/plugins/ 配下の各プラグイン）から import されるので、
	// 本体から到達できなくても正当なパッケージ。
	reachabilityAllowedPackages = map[string]bool{
		sourceScanModulePath + "/gkill/plugin/sdk":            true,
		sourceScanModulePath + "/gkill/plugin/sdk/chatview":   true,
		sourceScanModulePath + "/gkill/plugin/sdk/configview": true,
		sourceScanModulePath + "/gkill/plugin/sdk/sdktest":    true, // プラグインのテストだけが使う
	}
	moduleImportPattern = regexp.MustCompile(`"` + regexp.QuoteMeta(sourceScanModulePath) + `[^"]*"`)
)

func TestNoUnreachablePackages(t *testing.T) {
	moduleRoot, err := filepath.Abs(sourceScanModuleRoot)
	if err != nil {
		t.Fatalf("モジュールルートの解決に失敗した: %v", err)
	}

	imported := map[string]bool{}
	// パッケージのあるディレクトリ -> main パッケージかどうか
	packageDirs := map[string]bool{}

	// import の収集はテストファイルも含める（テストからしか使わないパッケージも「生きている」）。
	walkGoFiles(t, sourceScanModuleRoot, true, func(path string, content string) {
		for _, m := range moduleImportPattern.FindAllString(content, -1) {
			imported[strings.Trim(m, `"`)] = true
		}
		if strings.HasSuffix(path, "_test.go") {
			return
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return
		}
		dir := filepath.Dir(abs)
		if _, ok := packageDirs[dir]; !ok {
			packageDirs[dir] = false
		}
		if regexp.MustCompile(`(?m)^package main\b`).MatchString(content) {
			packageDirs[dir] = true
		}
	})

	violations := []string{}
	for dir, isMain := range packageDirs {
		if isMain || dir == moduleRoot {
			continue // エントリポイントとモジュール直下は import されなくて当然
		}
		rel, err := filepath.Rel(moduleRoot, dir)
		if err != nil {
			continue
		}
		importPath := sourceScanModulePath + "/" + filepath.ToSlash(rel)
		if reachabilityAllowedPackages[importPath] || imported[importPath] {
			continue
		}
		violations = append(violations, importPath)
	}
	if len(violations) != 0 {
		t.Fatalf("どこからも import されていないパッケージがある（複製の置き去りを疑うこと）:\n%s",
			strings.Join(violations, "\n"))
	}
}

// 集約リポジトリの Find 系入口がIDリストを分割していない箇所。
//
// FindQuery.IDs は各repのSQLへ `ID IN (?, ...)` として展開されるので、
// 件数無制限のIDリストを渡すと SQLite のバインド変数上限(32766)を超える。
// **超えたときは GkillError が立たず「HTTP 200・errors:null・0件」で返る**ため、
// 失敗したことが呼び出し元にも利用者にも伝わらない。
var (
	aggregateFindSignature = regexp.MustCompile(`^func \(\w+ \*?(\w+Repositories)\) (Find\w+)\(ctx context\.Context, query \*find\.FindQuery\) \(\[\]\w+, error\) \{`)
	// FindKyous はマップを返すので上のシグネチャには当たらない（別途 findKyous 側で分割済み）
)

func TestAggregateFindChunksIDs(t *testing.T) {
	repsDir := filepath.Join(sourceScanGkillRoot, "dao", "reps")
	entries, err := os.ReadDir(repsDir)
	if err != nil {
		t.Fatalf("%s を読めない: %v", repsDir, err)
	}
	violations := []string{}
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_repositories.go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(repsDir, name))
		if err != nil {
			t.Fatalf("%s を読めない: %v", name, err)
		}
		lines := splitSourceLines(string(content))
		for i, line := range lines {
			m := aggregateFindSignature.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			checked++
			// 入口の本体（次の `}` まで）に findChunkedByIDs があること
			body := []string{}
			for j := i + 1; j < len(lines) && lines[j] != "}"; j++ {
				body = append(body, lines[j])
			}
			if !strings.Contains(strings.Join(body, "\n"), "findChunkedByIDs") {
				violations = append(violations, fmt.Sprintf("%s:%d: %s.%s", name, i+1, m[1], m[2]))
			}
		}
	}
	if checked < 10 {
		t.Fatalf("集約リポジトリの Find が %d 件しか見つからない。正規表現がずれている可能性がある", checked)
	}
	if len(violations) != 0 {
		t.Fatalf("IDリストを分割せずに検索している入口がある。findChunkedByIDs を通すこと:\n%s",
			strings.Join(violations, "\n"))
	}
}

// dao/reps 側で FindQuery.Reps による絞り込みをしている箇所。
//
// rep名の絞り込みは **api/find_filter.go の findKyous（filterKyousByRepName）にだけ**置く。
// dao/reps へ降ろしてはいけない理由は、そこを通るのが利用者のクエリだけではないから:
// ReKyou / MiReKyou は参照先を解決するために target_resolution_memo.go:120 で
// **利用者のクエリをそのまま** FindKyousSequential へ渡す。ここで rep名で絞ると、
// チェックしていないrepに参照先を持つリポストが「参照先が見つからない」扱いになり、
// **語句検索にエラーも出ずに当たらなくなる**（エラーも0件表示も出ず、ヒット数が減るだけ）。
//
// GkillRepositories.Reps（リポジトリの一覧そのもの）とは別物なので、
// クエリ側の受け手名でだけ引っかける。
var queryRepsFilterPattern = regexp.MustCompile(`\b(query|findQuery|parsedFindQuery|q)\.Reps\b`)

func TestNoRepNameFilterInDaoReps(t *testing.T) {
	// SQL を組み立てる処理（dao/sqlite3impl）もスキャンする。
	// rep名の絞り込みを「速そうだから」と降ろすとしたら行き先はここで、
	// いま dao/sqlite3impl には query.Reps が1件も無い ＝ 規約が守られている状態。
	// スキャン対象から外れていると、そこへ移されたことに誰も気付けないことになる。
	scanDirs := []string{
		filepath.Join(sourceScanGkillRoot, "dao", "reps"),
		filepath.Join(sourceScanGkillRoot, "dao", "sqlite3impl"),
	}
	violations := []string{}
	scanned := 0
	for _, scanDir := range scanDirs {
		err := filepath.WalkDir(scanDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			for i, line := range splitSourceLines(string(content)) {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "//") {
					continue // 説明コメントは対象外（この規約自体を説明した行が引っかかるため）
				}
				if queryRepsFilterPattern.MatchString(line) {
					violations = append(violations,
						fmt.Sprintf("%s:%d: %s", filepath.ToSlash(path), i+1, trimmed))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s のスキャンに失敗した: %v", scanDir, err)
		}
	}
	if scanned < 140 {
		t.Fatalf("dao/reps と dao/sqlite3impl のGoファイルが %d 件しか見つからない。rootの指定(%s)が間違っている可能性がある", scanned, sourceScanGkillRoot)
	}
	if len(violations) != 0 {
		t.Fatalf("dao 層で FindQuery.Reps による絞り込みをしている。"+
			"rep名の絞り込みは api/find_filter.go の filterKyousByRepName にだけ置くこと"+
			"（ReKyou/MiReKyou のワード委譲が利用者のクエリをそのまま渡すため、"+
			"ここで絞るとチェックしていないrepに参照先を持つリポストが語句検索に当たらなくなる）:\n%s",
			strings.Join(violations, "\n"))
	}
}

// commit_tx でキャッシュへ書き戻す直前に実rep名を入れ忘れている型。
//
// 一時リポジトリの Get*ByTXID は `? AS REP_NAME` に **temp rep の合成名**（"KMEMO_TEMP" 等）を
// バインドして返す。それをそのままキャッシュへ write-through すると、キャッシュ表の REP_NAME が
// 合成名になり、rep名での絞り込み（filterKyousByRepName）から漏れて
// **確定したばかりの記録が一覧から消える**。
//
// 2026-09-15 に確定処理が handle_commit_tx.go の13ブロックから dao/reps/commit_tx.go の
// commitTxAfterRows（1箇所）へ移った。13型が同じ関数を通るので、守るのは
// (1) commitTxAfterRows の中で setRepName が writeThrough より前にあること、
// (2) afterCommitTx が13型ぶん commitTxAfterRows を呼び、それぞれ WriteThroughXxxCache を渡していること。
var (
	commitTxAfterRowsCallPattern   = regexp.MustCompile(`commitTxAfterRows\(ctx, g, "(\w+)", g\.Write\w+Rep, staged\.\w+,`)
	commitTxWriteThroughArgPattern = regexp.MustCompile(`^\s*g\.WriteThrough(\w+)Cache,$`)
	// この数を下回ったら正規表現がずれている
	commitTxExpectedTypes = 13
)

func commitTxSourceLines(t *testing.T) []string {
	t.Helper()
	path := filepath.Join(sourceScanGkillRoot, "dao", "reps", "commit_tx.go")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s を読めない: %v", path, err)
	}
	return splitSourceLines(string(content))
}

func TestCommitTxSetsRealRepNameBeforeWriteThrough(t *testing.T) {
	lines := commitTxSourceLines(t)

	// (1) 共通関数の中で setRepName → writeThrough の順
	setIndex, writeIndex := -1, -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "setRepName(&rows[i], repName)") && setIndex < 0 {
			setIndex = i
		}
		if strings.HasPrefix(trimmed, "if err := writeThrough(ctx, rows[i]); err != nil {") && writeIndex < 0 {
			writeIndex = i
		}
	}
	if setIndex < 0 || writeIndex < 0 {
		t.Fatalf("commit_tx.go に setRepName / writeThrough の呼び出しが無い（set=%d write=%d）。実装が変わった可能性がある", setIndex, writeIndex)
	}
	if setIndex > writeIndex {
		t.Fatalf("commit_tx.go:%d: writeThrough が setRepName（%d行目）より前にある。"+
			"一時リポジトリの合成rep名がキャッシュへ入ると、確定した記録が rep絞り込みから漏れる", writeIndex+1, setIndex+1)
	}

	// (2) 13型が同じ関数を通り、WriteThroughXxxCache を渡している
	found := 0
	violations := []string{}
	for i, line := range lines {
		m := commitTxAfterRowsCallPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		found++
		// 呼び出しの引数は3行に割れている。次の2行のどちらかに WriteThroughXxxCache があること
		ok := false
		for j := i + 1; j <= i+2 && j < len(lines); j++ {
			if commitTxWriteThroughArgPattern.MatchString(lines[j]) {
				ok = true
				break
			}
		}
		if !ok {
			violations = append(violations, fmt.Sprintf("commit_tx.go:%d: %q の呼び出しに WriteThroughXxxCache が渡っていない", i+1, m[1]))
		}
	}
	if found < commitTxExpectedTypes {
		t.Fatalf("commitTxAfterRows の呼び出しが %d 件しか見つからない（%d 件のはず）。正規表現がずれている可能性がある",
			found, commitTxExpectedTypes)
	}
	if len(violations) != 0 {
		t.Fatalf("commit_tx でキャッシュへ書き戻していない型がある。反映を飛ばすと確定した記録が次の UpdateCache まで見えない:\n%s",
			strings.Join(violations, "\n"))
	}
}

// ファイルの記録（IDF）の TARGET_REP_NAME 列へ、記録の入っている rep の名前（RepName）を書かないこと。
//
// RepName と、ファイルのある rep（TargetRepName）は別の値になりえる。取り違えると **ファイルの場所が実データごと失われ、
// UpdateCache でも直らない**。一時リポジトリの RepName は仮の名前（"IDF_TEMP"）なので、commit_tx で詰め替えるのも誤り。
// documents/adr/0238-separate-record-rep-from-file-rep.md
func TestIDFTargetRepNameColumnDoesNotUseRecordRepName(t *testing.T) {
	// ID の次が TARGET_REP_NAME、その次が TARGET_FILE。保存する関数の引数の並びで見る
	argsPattern := regexp.MustCompile(`idfKyou\.ID,\s+(.+?),\s+idfKyou\.TargetFile,`)
	wantArgs := map[string][]string{
		"idf_kyou_repository_sqlite3_impl.go":        {"targetRepNameForDB(idfKyou, repName)", "targetRepNameForDB(idfKyou, ownRepName)"},
		"idf_kyou_temp_repository_sqlite3_impl.go":   {"idfKyou.TargetRepName"},
		"idf_kyou_repository_cached_sqlite3_impl.go": {"fileRepNameOf(idfKyou)", "fileRepNameOf(idfKyou)"},
	}
	for fileName, want := range wantArgs {
		content, err := os.ReadFile(filepath.Join(sourceScanGkillRoot, "dao", "reps", fileName))
		if err != nil {
			t.Fatalf("%s を読めない: %v", fileName, err)
		}
		got := []string{}
		for _, match := range argsPattern.FindAllStringSubmatch(string(content), -1) {
			got = append(got, match[1])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: TARGET_REP_NAME に渡している値 = %q, want %q", fileName, got, want)
		}
	}
	for i, line := range commitTxSourceLines(t) {
		if strings.Contains(line, ".RepName = ") && strings.Contains(line, "TargetRepName") {
			t.Errorf("commit_tx.go:%d: 記録の rep とファイルの rep を詰め替えている: %s", i+1, strings.TrimSpace(line))
		}
	}
}

// WriteThroughXxxCache は、キャッシュへ渡す前に必ず書き込み先repの実名を入れること。
//
// 呼び出し側が渡す RepName はクライアントがエコーした値で、
// MCP の追加経路は空文字を、更新経路は取得元repの名前をそのまま送ってくる。
// leaf rep は REP_NAME 列を持たず読むときにGo側が自分の名前を入れるので実害が出ないが、
// **キャッシュrepは REP_NAME 列を持ち、ここで渡した値をそのまま INSERT する**。
// --cache_in_memory(デフォルトtrue) では検索がキャッシュrepしか見ないため、
// 1型でも抜けると「追加した記録が rep絞り込みから漏れ、次のUpdateCache(デフォルトでは自動で実行されない)まで戻らない」
// という不具合になる。しかも他の型のテストは成功したまま通る。
//
// IDFKyou だけは例外。handle_upload_files.go が request.TargetRepName で
// リクエストごとに書き込み先repを選ぶので、g.WriteIDFKyouRep とは別のrepになりうる。
var (
	writeThroughMethodPattern = regexp.MustCompile(`^func \(g \*GkillRepositories\) WriteThrough(\w+)Cache\(ctx context\.Context, (\w+) \w+\) error \{$`)
	writeThroughRepNameAssign = "%s.RepName = writeRepNameOrEmpty(ctx, g.Write%sRep)"
	// 意図して上書きしない型と、その理由
	writeThroughSkipTypes = map[string]string{
		"IDFKyou": "handle_upload_files.go が request.TargetRepName でrepを選ぶため",
	}
	// この数を下回ったら正規表現がずれている
	writeThroughExpectedTypes = 13
)

func TestWriteThroughSetsWriteRepName(t *testing.T) {
	path := filepath.Join(sourceScanGkillRoot, "dao", "reps", "gkill_repositories.go")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s を読めない: %v", path, err)
	}
	lines := splitSourceLines(string(content))

	found := 0
	violations := []string{}
	for i, line := range lines {
		m := writeThroughMethodPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		found++
		cachedType, varName := m[1], m[2]
		if reason, skip := writeThroughSkipTypes[cachedType]; skip {
			// 例外は「理由がdocコメントに書かれていること」まで見る
			start := i - 8
			if start < 0 {
				start = 0
			}
			if !strings.Contains(strings.Join(lines[start:i], "\n"), "TargetRepName") {
				violations = append(violations, fmt.Sprintf(
					"gkill_repositories.go:%d: %s は上書きしない例外(%s)だが、docコメントに理由が無い",
					i+1, cachedType, reason))
			}
			continue
		}
		want := fmt.Sprintf(writeThroughRepNameAssign, varName, cachedType)
		// メソッドの終端は字下げの無い "}" だけ。
		// TrimSpace で見ると nil ガードの閉じ括弧で止まり、本体を見ずに終わってしまう
		bodyEnd := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == "}" {
				bodyEnd = j
				break
			}
		}
		if !strings.Contains(strings.Join(lines[i:bodyEnd], "\n"), want) {
			violations = append(violations, fmt.Sprintf(
				"gkill_repositories.go:%d: WriteThrough%sCache に %q が無い",
				i+1, cachedType, want))
		}
	}
	if found < writeThroughExpectedTypes {
		t.Fatalf("WriteThroughXxxCache が %d 件しか見つからない（%d 件のはず）。正規表現がずれている可能性がある",
			found, writeThroughExpectedTypes)
	}
	if len(violations) != 0 {
		t.Fatalf("キャッシュへ書き戻す前に書き込み先repの実名を入れていない型がある。"+
			"追加した記録が rep絞り込みから次の UpdateCache まで消える:\n%s",
			strings.Join(violations, "\n"))
	}
}

// Add*/Update* は書き込み先 rep が nil なら writeRepMissingError（write_rep_missing.go）を返す。
//
// 2026-09-15 まで、tx を使わない Add*/Update* は WriteXxxRep が nil のまま AddXxxInfo を呼んで
// nil ポインタ参照で panic し、利用者には「内部エラーが発生しました」しか出なかった。
// 「設定→保存先で直せる」と伝わるのはこのガードがあるときだけで、新しい種別を足すときに
// 忘れてもコンパイルも既存テストも通る（ハンドラ経由のテストは書き込み先がある前提）。
// UsecaseContext の Add*/Update* が本体でこの関数を呼んでいることをスキャンで確認する。
func TestUsecaseAddUpdateGuardsWriteRepMissing(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	checked := 0
	violations := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Body == nil || len(fd.Recv.List) != 1 {
				continue
			}
			star, ok := fd.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			recv, ok := star.X.(*ast.Ident)
			if !ok || recv.Name != "UsecaseContext" {
				continue
			}
			if !strings.HasPrefix(fd.Name.Name, "Add") && !strings.HasPrefix(fd.Name.Name, "Update") {
				continue
			}
			checked++
			found := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "writeRepMissingError" {
					found = true
				}
				return !found
			})
			if !found {
				violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(fd.Pos()), fd.Name.Name))
			}
		}
	}
	if checked < 25 {
		t.Fatalf("UsecaseContext の Add*/Update* が %d 本しか見つからない（25本あるはず）", checked)
	}
	if len(violations) != 0 {
		t.Fatalf("書き込み先 rep が nil のときの writeRepMissingError ガードが無い（nil ポインタ参照で panic する）:\n%s", strings.Join(violations, "\n"))
	}
}
