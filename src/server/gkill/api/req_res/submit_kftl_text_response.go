package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

type SubmitKFTLTextResponse struct {
	Messages message.GkillMessages `json:"messages"`
	Errors   message.GkillErrors   `json:"errors"`

	// Created は確定したレコード。KFTLは1つのテキストから複数のKyouを作るのに、
	// 2026-08-24 まで応答は「記録しました」の1文だけで、件数も種別もIDも返らなかった。
	// 確定は1つの SQLite トランザクション（commit_tx と同じ）なので、失敗したときは何も
	// 残らず空（`[]`。`null` にはしない）。再送の重複を防ぐキーで再送をまとめたときは**元の送信の created[]** が入る
	// （2026-09-19 まで空だった。応答を受け取り損ねた呼び出し側が ID を回収できるように）。
	Created []*SubmitKFTLTextCreated `json:"created"`
	// Replayed は再送の重複を防ぐキーでまとめた再送であることを表す。true のとき Created は元の送信の結果で、
	// 今回は何も書いていない。仕様は追加だけ（Wear / Web / MCP は未知のキーを無視する）。
	Replayed bool `json:"replayed"`
}

// SubmitKFTLTextCreated はKFTLが書いた1件。
type SubmitKFTLTextCreated struct {
	ID       string `json:"id"`
	DataType string `json:"data_type"`
	// Updated は新規作成ではなく既存レコードの更新であることを表す（打刻の終了）。
	Updated bool `json:"updated"`
	// RelatedTime は書いた記録の関連時刻（打刻の終了は終了時刻）。Web が引き直しを待たずに
	// 「、、」でずらした分を実行中画面へ渡すために使う（2026-09-15 追加。Wear / MCP は読まない）。
	RelatedTime time.Time `json:"related_time"`
}
