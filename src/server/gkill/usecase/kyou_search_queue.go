package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

// kyouSearchQueue は、画面から同時に届いた重い検索を、利用者ごとに、届いた順に1本ずつ実行するための待ち行列。
//
// 検索が読むキャッシュは利用者ごとに1つのメモリ上の DB で、同時に読むと互いに待つ。並べて実行しても全部が終わる時刻は
// 早くならず、どの検索も最後のほうまで終わらない。順に実行すると、全部が終わる時刻はほぼ同じで、最初の結果は
// 1本だけで検索したときと同じ速さで出る。
//
// **ここを通すのは GetKyous だけ。FindFilter.FindKyous の中に移さない。** MCP・共有・HTML 出力・メモ帳の打刻の終了まで
// 待たせることになる。検索の途中でもう一度 FindKyous を呼ぶ処理もあり（似た記録の起点を探す findSimilarOrigin。
// 今は ID の指定なので待たない）、重い条件で呼ぶ処理を足すと、順番を持ったまま自分の順番を待つ。
//
// 理由・効果・却下案: documents/adr/0139-run-heavy-searches-in-turn.md
type kyouSearchQueue struct {
	// turns は利用者 ID → 容量1のチャネル。送れた検索が、ほかの検索を待たせて実行する。
	// 送信を待つ goroutine は待ち始めた順に起こされるので、届いた順になる。
	turns sync.Map
}

// maxKyouSearchTurn は、1本の検索がほかの検索を待たせる時間の上限。過ぎたら、終わっていなくても次の検索を始める。
//
// 長くすると、全部の期間を探すような重い検索が先に届いたとき、後ろの検索が、並べて実行するより遅くなる。
// 短くすると、1か月分の検索が終わる前に次が始まり、順に実行する効果が無くなる。
// 応答しないプラグインや、止まっていた外付けのディスクを待つ検索が、ほかの列を止め続けないためでもある。
const maxKyouSearchTurn = time.Second

// maxKyouSearchWait は、1本の検索が待つ時間の合計の上限。過ぎたら、順番を待たずに始める。
//
// 重い検索が何本も先に並んでいても、後ろの検索が、本数の分だけ長く待たされないようにする。
// すぐ終わる検索でも、条件からは分からないことがある（期間が無くても、語の索引で数件に絞れる検索など）。
const maxKyouSearchWait = 2 * time.Second

// maxLightSearchPeriod は、順番を待たずに実行する検索の、期間の長さの上限。
// 期間で絞る検索の時間は、期間の長さにほぼ比例する。数日までなら、ほかの検索の終わりを待つより並べて実行したほうが早く終わる。
const maxLightSearchPeriod = 3 * 24 * time.Hour

// wait は、query の検索を始めてよくなるまで待つ。検索が終わったら、返した関数を呼ぶ。
// 待っているあいだに ctx が終わったら（列を検索し直した・画面を閉じた）、順番を取らずにそのエラーを返す。
func (q *kyouSearchQueue) wait(ctx context.Context, userID string, query *find.FindQuery) (done func(), err error) {
	if !needsKyouSearchTurn(query) {
		return func() {}, nil
	}
	value, _ := q.turns.LoadOrStore(userID, make(chan struct{}, 1))
	turn := value.(chan struct{})
	select {
	case turn <- struct{}{}:
	default:
		timer := api.NewSearchPhaseTimer()
		select {
		case turn <- struct{}{}:
			timer.Log(ctx, "waited for other kyou searches")
		case <-time.After(maxKyouSearchWait):
			timer.Log(ctx, "waited for other kyou searches", "timeout", true)
			return func() {}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	// 上限の時間が過ぎたときと、検索が終わったときの、早いほうで1回だけ次へ渡す。
	// 2回受け取ると、次の検索の順番まで空けてしまう
	pass := sync.OnceFunc(func() { <-turn })
	timer := time.AfterFunc(maxKyouSearchTurn, pass)
	return func() {
		timer.Stop()
		pass()
	}, nil
}

// needsKyouSearchTurn は、query の検索を、ほかの重い検索と順番に実行するかを返す。
// どちらを返しても検索結果は変わらず、かかる時間だけが変わる。
func needsKyouSearchTurn(query *find.FindQuery) bool {
	if !gkill_options.IsCacheInMemory {
		// メモリ上の DB を使わず、元の DB のファイルを読む。同時に読んでも待ち合わないので、並べたほうが早く終わる
		return false
	}
	if query.UpdateCache {
		// キャッシュの更新には時間がかかるが、そのあいだもほかの検索は進められる
		return false
	}
	if query.ForMi || query.PlayingTime != nil || query.IDs != nil {
		// タスク・実行中の打刻・ID の指定は、調べる記録がもともと少ない
		return false
	}
	start, end := query.OverallCalendarRange()
	return start == nil || end == nil || end.Sub(*start) > maxLightSearchPeriod
}
