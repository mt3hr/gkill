package reps

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// キーワード判定の本体は api/find_word.MatchLoweredWords にある。
//
// SQLite で検索するリポジトリは sqlite3impl.GenerateFindSQLCommon が生成する
// WHERE 句で同じ判定をしていて、プラグイン SDK（plugin/sdk の Query.MatchText）も同じ関数を使う。
// Go 側で判定する IDF / git（local_dir）/ プラグイン型別アダプタは、このファイルのヘルパで
// 検索対象テキストと ID を組み立てて find_word へ渡す。規則を変えるときは SQL 側も揃えること。

// findWordIDOf はキーワード判定に渡す ID を返します。
//
// 肯定語は「対象テキストに含む OR ID が語で始まる」だが、query.WordsSkipIDMatch が true のときは
// ID を見ない（除外語を肯定語として再検索する内部クエリ用。find.FindQuery の doc を参照）。
// find_word.MatchLoweredWords は空の id を「ID の一致判定なし」と解釈する。
func findWordIDOf(query *find.FindQuery, id string) string {
	if query.WordsSkipIDMatch {
		return ""
	}
	return strings.ToLower(id)
}

// onIDFFileBodyRead はテストがファイルの本文を読みに行った回数を数えるためのフック。本番では nil。
var onIDFFileBodyRead func(path string)

// idfKyouMatchesWords は、IDFKyou がワード検索の条件（語と除外語）を満たすかを返します。
//
// 判定の規則は find_word.MatchLoweredWords のとおりで、読まなくても答えが決まるときだけ、
// ファイルの本文（.md / .txt）を読まずに答えます。語の欄を空にした検索や、除外語だけの検索の本検索
// （find_filter.go が除外語を外して全体を取る）でも、対象の全ファイルを開いていたためです。
//
// 本文は相対パスの後ろに続けて判定するので、読んでも「含む語」が増えるだけで、減ることはありません。
// そのため次の3つは、本文が何であっても答えが変わりません。
//   - 語も除外語も無い → 満たす
//   - 相対パスが除外語を含む → 満たさない
//   - 除外語が無く、相対パスと ID だけで語の条件を満たす → 満たす
//
// absolutePath は本文を読むためだけに使います（findWordTextOfIDFKyou を参照）。
// loweredWords・loweredNotWords には query.Words・query.NotWords を find_word.LowerWords に通したものを渡します。
// 行ごとに作り直さないよう、呼び出し側が1回の検索につき1度だけ作ります。
func idfKyouMatchesWords(ctx context.Context, query *find.FindQuery, targetFile string, absolutePath string, id string, loweredWords []string, loweredNotWords []string) bool {
	if len(loweredWords) == 0 && len(loweredNotWords) == 0 {
		return true
	}

	// 除外語だけを渡しているので、false なら相対パスが除外語を含んでいる
	loweredTargetFile := strings.ToLower(targetFile)
	if !find_word.MatchLoweredWords(loweredTargetFile, "", nil, loweredNotWords, false) {
		return false
	}

	// こちらは語だけ。除外語があるときは、本文に除外語が無いことまで確かめないと答えが決まらない
	loweredID := findWordIDOf(query, id)
	matchesWithoutBody := find_word.MatchLoweredWords(loweredTargetFile, loweredID, loweredWords, nil, query.WordsAnd)
	if matchesWithoutBody && len(loweredNotWords) == 0 {
		return true
	}
	if !hasIDFWordSearchBody(targetFile, absolutePath) {
		return matchesWithoutBody
	}

	return find_word.MatchLoweredWords(findWordTextOfIDFKyou(ctx, targetFile, absolutePath), loweredID, loweredWords, loweredNotWords, query.WordsAnd)
}

// hasIDFWordSearchBody は、本文もワード検索の対象になるファイルかを返します（.md / .txt だけ）。
func hasIDFWordSearchBody(targetFile string, absolutePath string) bool {
	if absolutePath == "" {
		return false
	}
	switch strings.ToLower(filepath.Ext(targetFile)) {
	case ".md", ".txt":
		return true
	default:
		return false
	}
}

// findWordTextOfIDFKyou はIDFKyouのキーワード検索対象テキストを小文字で組み立てます。
//
// 対象はrep内の相対パス（targetFile）と、拡張子が .md / .txt のときはその本文です。
// absolutePath は本文を読むためだけに使い、検索対象には含めません。
// 絶対パスを含めると、repの置かれたフォルダ名やドライブ文字が検索語・除外語に
// 引っかかってしまい、たとえば除外語 -downloads で Downloads rep が丸ごと消える。
//
// 本文が読めないファイルは本文なしとして扱い、検索自体は続行します。
// 1ファイルの読み取り失敗でrep全体の検索が失敗するのを避けるため。
func findWordTextOfIDFKyou(ctx context.Context, targetFile string, absolutePath string) string {
	text := strings.ToLower(targetFile)

	if !hasIDFWordSearchBody(targetFile, absolutePath) {
		return text
	}

	if onIDFFileBodyRead != nil {
		onIDFFileBodyRead(absolutePath)
	}
	file, err := os.OpenFile(absolutePath, os.O_RDONLY, os.ModePerm)
	if err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at open file for find word", "file", absolutePath, "error", fmt.Sprintf("%q", err))
		return text
	}
	b, err := io.ReadAll(file)
	file.Close()
	if err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at read all file content for find word", "file", absolutePath, "error", fmt.Sprintf("%q", err))
		return text
	}
	return text + strings.ToLower(string(b))
}

// findWordTextOfGitCommit はGitCommitLogのキーワード検索対象テキストを小文字で組み立てます。
//
// 対象はコミットメッセージだけです。コミットIDは検索対象テキストに連結せず、
// find_word.MatchLoweredWords の id 引数として渡します（肯定語は前方一致、除外語は見ない）。
// キャッシュ側のSQL（COMMIT_MESSAGE 列 + ID の前方一致）と同じ意味になります。
// 以前は NUL 区切りで ID を連結して部分一致させており、短い hex 語で無関係なコミットが当たっていました。
func findWordTextOfGitCommit(message string) string {
	return strings.ToLower(message)
}
