package main

import (
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// renderMessageHTML は1メッセージのHTMLを生成する。
//
// 描画は SDK の chatview に任せ、ここでは Claude.ai の書き出しの形を共通モデルへ変換するだけにする（ADR-0315）。
// 1件は人間の発言1つか Claude の返事1つの吹き出し。書き出しにはツール実行・思考・モデル名が無いので
// 本文だけになり、チップは出ない（会話タイトルは見出しに出す）。
//
// 訳すのは送り手のラベル（「あなた」）と SDK の固定文言だけで、ここで lang の訳にする（キャッシュには訳を入れない）。
// 本文・会話タイトルは書き出しのまま。
func renderMessageHTML(lang string, convTitle string, msg cachedMessage) string {
	return chatview.Render(toChatView(lang, convTitle, msg))
}

// toChatView は cachedMessage を chatview の共通モデルへ変換する。
func toChatView(lang string, convTitle string, msg cachedMessage) chatview.Message {
	out := chatview.Message{
		Lang:        lang,
		Title:       convTitle,
		Role:        chatview.RoleAssistant,
		Sender:      "Claude",
		Text:        strings.TrimSpace(msg.Text),
		RelatedTime: unixToTimeFromCache(msg.RelatedTimeUnix),
	}
	if msg.Sender == "human" {
		out.Role = chatview.RoleHuman
		out.Sender = tr(lang, "SENDER_YOU")
	}
	return out
}
