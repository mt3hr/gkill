package main

import (
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// renderMessageHTML は1Kyouの詳細HTMLを組み立てる。
//
// 描画は SDK の chatview に任せ、ここでは Claude Code のログの形を共通モデルへ変換するだけにする（ADR-0315）。
// 返事は最後のテキストを本文にし、それより前のテキスト・thinking・ツール実行・システム通知は
// 「作業の経過」1つに時系列でまとめる（Codex と同じ組み方。Claude Code のログには最終回答を示す項目が無いので、
// ADR-0314 の「最終回答が無い区切りでは最後の発言を本文にする」規則をそのまま使う）。
// rykv は一覧の行にこのHTMLをそのまま描くので、途中のテキストを全部並べると会話が読めなくなる。
//
// lang は表示の言語（人間側のラベル・SDK の固定文言）。キャッシュの値はそのまま描く。
func renderMessageHTML(t message, lang string) string {
	return chatview.Render(toChatView(t, lang))
}

// toChatView は message を chatview の共通モデルへ変換する。
func toChatView(t message, lang string) chatview.Message {
	out := chatview.Message{
		Lang:        lang,
		Title:       t.SessionTitle,
		Chips:       []string{t.Project, t.Branch, t.Model},
		Role:        chatview.RoleAssistant,
		Sender:      "Claude Code",
		Text:        t.Text,
		RelatedTime: t.RelatedTime,
	}
	if t.Role == roleHuman {
		out.Role = chatview.RoleHuman
		out.Sender = tr(lang, "SENDER_YOU")
		return out
	}

	// 所要時間は返事のまとまりの最初のレコードから最後に触ったレコードまで
	// （バックグラウンドの待ちや通知も含むので、Codex の task_complete より長めに出うる）。
	if d := t.UpdateTime.Sub(t.RelatedTime); d > 0 {
		out.Chips = append(out.Chips, chatview.FormatDuration(lang, d))
	}
	body, process := splitReply(t.Items)
	out.Body = toBlocks(body, lang)
	out.Process = toBlocks(process, lang)
	return out
}

// splitReply は返事の要素を「本文」と「作業の経過」に分ける。
// 最後のテキストが本文、残り（それより前のテキスト・thinking・ツール・通知）は時系列のまま経過へ。
// テキストが1つも無い返事（ツール実行だけで切れた）は本文が空になり、経過だけが出る。
func splitReply(items []turnItem) (body []turnItem, process []turnItem) {
	last := -1
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].Kind == "text" {
			last = i
			break
		}
	}
	for i, item := range items {
		if i == last {
			body = append(body, item)
		} else {
			process = append(process, item)
		}
	}
	return body, process
}

// toBlocks は返事の要素列を chatview のブロックへ変換する。サブエージェントの中も同じ方法で変換する。
func toBlocks(items []turnItem, lang string) []chatview.Block {
	blocks := make([]chatview.Block, 0, len(items))
	for _, item := range items {
		switch item.Kind {
		case "text":
			blocks = append(blocks, chatview.Block{Kind: chatview.KindText, Text: item.Text})
		case "notice":
			blocks = append(blocks, chatview.Block{Kind: chatview.KindNotice, Text: item.Text})
		case "thinking":
			blocks = append(blocks, chatview.Block{Kind: chatview.KindThinking, Thinking: item.Thinking})
		case "tools":
			blocks = append(blocks, chatview.Block{Kind: chatview.KindTools, Tools: toToolCalls(item.Tools, lang)})
		}
	}
	return blocks
}

func toToolCalls(tools []toolCall, lang string) []chatview.ToolCall {
	out := make([]chatview.ToolCall, 0, len(tools))
	for _, tc := range tools {
		call := chatview.ToolCall{Name: tc.Name, Summary: tc.Summary}
		if tc.Agent != nil {
			call.Agent = toSubAgent(tc.Agent, lang)
		}
		out = append(out, call)
	}
	return out
}

// toSubAgent はサブエージェントを変換する。見出しは「種別「説明」」（括弧は lang の書き方）。
func toSubAgent(sa *subAgent, lang string) *chatview.SubAgent {
	label := sa.AgentType
	if label == "" {
		label = "Agent"
	}
	if sa.Description != "" {
		label = tr(lang, "SUBAGENT_LABEL", "type", label, "description", sa.Description)
	}
	return &chatview.SubAgent{Label: label, Prompt: sa.Prompt, Items: toBlocks(sa.Items, lang)}
}
