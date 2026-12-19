// Package semantic は、文を「意味の近さを比べられる数の並び」（ベクトル）にする。
//
// 意味検索（api/semantic_search）と generate_semantic_cache（main/common）の両方が使う。
// ネットワークにも gkill の記録にも触らず、渡された文を計算するだけ。
//
//   - 読めるのは ruri-v3（ModernBERT + sentencepiece の Unigram）の形だけ。違う形は読み込みで断る
//   - Go と、CPU のまとめ計算の命令（matrix_amd64.s・matrix_arm64.s）だけで計算する。CGO も外部の実行環境も要らないので、
//     gkill が動く環境ならどこでも動く（命令の無い CPU では、遅いが同じ結果になる計算を使う）
//   - モデルのファイルは gkill に含めない。無ければ意味検索を出さない（external_tools.LookupSemanticModel）
//
// 経緯と却下案: documents/adr/0118-semantic-search-runs-in-process.md
package semantic

import "context"

// ruri-v3 は、調べる側と調べられる側で違う言葉を先頭に付けて学習してある。付けないと近さが正しく出ない。
const (
	queryPrefix    = "検索クエリ: "
	documentPrefix = "検索文書: "
)

// maxTokens を超える文は、そこから後ろを見ない。計算量がほぼ長さに比例するので、長い記録1つで
// 全体が止まらないように切る（モデル自体は 8192 まで読める）。
const maxTokens = 512

// EmbedQuery は検索文のベクトルを返す。長さは1に揃えてある。
func (m *Model) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	return m.embed(ctx, queryPrefix+text)
}

// EmbedDocument は記録の文のベクトルを返す。長さは1に揃えてある。
func (m *Model) EmbedDocument(ctx context.Context, text string) ([]float32, error) {
	return m.embed(ctx, documentPrefix+text)
}
