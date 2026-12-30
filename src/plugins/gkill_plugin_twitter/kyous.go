package main

import (
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// maxResponseBytes は FindKyous の応答の大きさの上限。テストが小さくできるよう var。
//
// gkill 本体はプラグインの応答を1行 32MiB までしか読まず（dao/reps/plugin_repository_impl.go の scanner.Buffer）、
// 超えると、その検索ではこのプラグインの記録が1件も出なくなる。「いいね」は数万件になりうるので、手前で止める。
var maxResponseBytes = 28 << 20

// kyousOfRecords はキャッシュの記録を検索条件で絞って Kyou にする。trimmed は応答の上限に合わせて省いた「いいね」の数。
//
// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。対象は本文・URL・表示名・会話の見出し。
// 期間と ID は SQL でも先に絞ってあるが、最終の判定はここで行う。LIMIT は絞った後に掛ける。
func kyousOfRecords(lang string, records []record, q sdk.Query) (kyous []sdk.Kyou, trimmed int) {
	matcher, idMatcher := q.Matcher(), q.IDMatcher()
	matched := make([]record, 0, len(records))
	size := 0
	for _, r := range records {
		related := time.Unix(r.RelatedUnix, 0)
		if q.CalendarStartTime != nil && related.Before(*q.CalendarStartTime) {
			continue
		}
		if q.CalendarEndTime != nil && related.After(*q.CalendarEndTime) {
			continue
		}
		if !idMatcher.Match(r.ID) || !matcher.MatchText(r.Text+"\n"+r.URL+"\n"+r.Extra, r.ID) {
			continue
		}
		if q.Limit > 0 && len(matched) >= q.Limit {
			break
		}
		matched = append(matched, r)
		if r.Kind != kindLike {
			size += kyouBaseBytes
		}
	}

	// 自分の投稿と会話は必ず返し、残った大きさに「いいね」を新しい順に入れる（records は新しい順）
	for _, r := range matched {
		kyou := kyouOf(lang, r)
		if r.Kind == kindLike {
			urlog := kyou.Typed.URLog
			size += kyouBaseBytes + jsonSize(urlog.Title) + jsonSize(urlog.Description) + len(urlog.URL)
			if size > maxResponseBytes {
				trimmed++
				continue
			}
		}
		kyous = append(kyous, kyou)
	}
	return kyous, trimmed
}

// kyouBaseBytes は Kyou 1件の JSON のうち、本文以外の大きさの見積もり（少し多め）。
// 多すぎると、上限に収まるはずの「いいね」まで省く。TestKyouBaseBytesIsCloseToActualSize が実際の大きさと比べる。
const kyouBaseBytes = 480

// jsonSize は文字列を JSON にしたときの大きさの上限を返す。
func jsonSize(text string) int {
	size := len(text)
	for i := range len(text) {
		switch c := text[i]; {
		case c < 0x20, c == '<', c == '>', c == '&':
			size += 5 // \u003c の形になる
		case c == '"', c == '\\':
			size++
		}
	}
	return size
}

// kyouOf は1件の記録を gkill へ返す Kyou にする。
func kyouOf(lang string, r record) sdk.Kyou {
	related := time.Unix(r.RelatedUnix, 0)
	kyou := sdk.Kyou{
		ID: r.ID, RepName: repName, DataType: dataTypeOf(r.Kind),
		RelatedTime: related, CreateTime: related, UpdateTime: related,
		CreateApp: appName, UpdateApp: appName,
		Tags: []string{tagOf(r.Kind)},
	}
	if r.Kind == kindLike {
		title := firstLine(r.Text, maxTitleRunes)
		if title == "" {
			title = tr(lang, "RECORD_LIKE_NO_TEXT")
		}
		// 関連時刻は相手が投稿した日時。いいねした日時と取り違えないよう、説明の先頭に書く
		description := tr(lang, "RECORD_LIKE_TIME_NOTE")
		if r.Text != "" {
			description += "\n" + r.Text
		}
		kyou.Typed = &sdk.TypedData{URLog: &sdk.URLog{URL: r.URL, Title: title, Description: strings.TrimSpace(description)}}
	}
	return kyou
}
