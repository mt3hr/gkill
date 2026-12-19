package main

import (
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// renderMessageHTML は1Kyouの詳細HTMLを組み立てる。
//
// 描画は SDK の chatview に任せ、ここでは Codex のログの形を共通モデルへ変換するだけにする（ADR-0315）。
// 1件は人間の発言1つか Codex の返事1つの吹き出し。返事は最終回答と質問を本文にし、
// 途中報告・思考・ツール・変更ファイルなどは「作業の経過」1つにまとめる（ADR-0314）。
// rykv は一覧の行にこのHTMLをそのまま描くので、経過を開いたまま並べると会話が読めなくなる。
//
// lang は表示の言語（人間側のラベル・前置きの見出し・SDK の固定文言）。キャッシュの値はそのまま描く。
func renderMessageHTML(m message, lang string) string {
	return chatview.Render(toChatView(m, lang))
}

// toChatView は message を chatview の共通モデルへ変換する。
func toChatView(m message, lang string) chatview.Message {
	out := chatview.Message{
		Lang:        lang,
		Title:       m.Title,
		Chips:       []string{m.Project, m.Branch, m.Model, chatview.FormatDuration(lang, time.Duration(m.DurationMs)*time.Millisecond)},
		Role:        chatview.RoleAssistant,
		Sender:      "Codex",
		Text:        m.Text,
		RelatedTime: m.RelatedTime,
	}
	if m.Role == roleHuman {
		out.Role = chatview.RoleHuman
		out.Sender = tr(lang, "SENDER_YOU")
		if m.QuestionReply {
			out.Sender = tr(lang, "SENDER_YOU_QUESTION_REPLY")
		}
	}

	// 前置きは本文の「後ろ」にまとめて置く。
	// rykv は一覧の行にこのHTMLをそのまま描くので、
	// 前に出すとどの行も「開いているタブ一覧」で埋まって読めなくなる。
	if fold, ok := ideContextFold(m.IDEContext, lang); ok {
		out.Context = append(out.Context, fold)
	}
	if fold, ok := browserContextFold(m.IDEContext, lang); ok {
		out.Context = append(out.Context, fold)
	}

	body, process := splitRunBlocks(m.Items)
	out.Body = toBlocks(body, lang)
	out.Process = toBlocks(process, lang)
	return out
}

// toBlocks は返事のブロック列を chatview のブロックへ変換する。サブエージェントの中も同じ方法で変換する。
func toBlocks(items []turnItem, lang string) []chatview.Block {
	blocks := make([]chatview.Block, 0, len(items))
	for _, item := range items {
		switch item.Kind {
		case blockText:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindText, Text: item.Text})
		case blockQuestion:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindQuestion, Text: item.Text})
		case blockNotice:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindNotice, Text: item.Text})
		case blockThinking:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindThinking, Thinking: item.Thinking})
		case blockPlan:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindPlan, Text: item.Text})
		case blockPatch:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindFiles, Files: toFiles(item.Files)})
		case blockTools:
			blocks = append(blocks, chatview.Block{Kind: chatview.KindTools, Tools: toToolCalls(item.Tools, lang)})
		case blockSpawn:
			if item.Agent != nil {
				blocks = append(blocks, chatview.Block{Kind: chatview.KindAgent, Agent: toSubAgent(item.Agent, lang)})
			}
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

func toFiles(files []patchFile) []chatview.File {
	out := make([]chatview.File, 0, len(files))
	for _, f := range files {
		out = append(out, chatview.File{Path: f.Path, Type: f.Type, Added: f.Added, Removed: f.Removed})
	}
	return out
}

// toSubAgent はサブエージェントを変換する。見出しは「ニックネーム エージェントのパス」。
func toSubAgent(agent *subAgent, lang string) *chatview.SubAgent {
	label := agent.Nickname
	if label == "" {
		label = "Agent"
	}
	if agent.AgentPath != "" {
		label += " " + agent.AgentPath
	}
	return &chatview.SubAgent{Label: label, Prompt: agent.Prompt, Items: toBlocks(agent.Items, lang)}
}

// ideContextFold はIDEの前置き（アクティブなファイルと開いているタブ）を折りたたみにする。無ければ false。
func ideContextFold(ideCtx *ideContext, lang string) (chatview.Block, bool) {
	if ideCtx == nil || ideCtx.ActiveFile == "" && len(ideCtx.OpenTabs) == 0 {
		return chatview.Block{}, false
	}
	label := tr(lang, "IDE_CONTEXT")
	switch {
	case ideCtx.ActiveFile != "" && len(ideCtx.OpenTabs) != 0:
		label = tr(lang, "IDE_CONTEXT_ACTIVE_AND_TABS", "active", ideCtx.ActiveFile, "count", len(ideCtx.OpenTabs))
	case ideCtx.ActiveFile != "":
		label = tr(lang, "IDE_CONTEXT_ACTIVE", "active", ideCtx.ActiveFile)
	case len(ideCtx.OpenTabs) != 0:
		label = tr(lang, "IDE_CONTEXT_TABS", "count", len(ideCtx.OpenTabs))
	}
	items := make([]string, 0, len(ideCtx.OpenTabs))
	for _, tab := range ideCtx.OpenTabs {
		item := tab.Name
		if tab.Path != "" {
			item += ": " + tab.Path
		}
		items = append(items, item)
	}
	return chatview.Block{Kind: chatview.KindFold, Summary: label, Items: items}, true
}

// browserContextFold はアプリ内ブラウザの前置きを折りたたみにする。無ければ false。
func browserContextFold(preamble *ideContext, lang string) (chatview.Block, bool) {
	if preamble == nil || preamble.BrowserContext == "" {
		return chatview.Block{}, false
	}
	return chatview.Block{Kind: chatview.KindFold, Summary: tr(lang, "BROWSER_CONTEXT"), Text: preamble.BrowserContext}, true
}

// splitRunBlocks は返事のブロックを「本文」と「作業の経過」に分ける。
//
// 本文は最終回答(phase=final_answer)と Codex からの質問。どちらも無い区切り
// (作業中に人間が割り込んだ、phase を持たない古いバージョン)では、最後の発言を本文にする。
// 残りは時系列のまま作業の経過へ入れる。人間の発言は Items を持たないので両方空になる。
//
// Codex は質問ツールを呼ぶとき、たいてい同じ文面を最終回答にも書く。
// 最終回答が設問の書き出しを含むなら、質問は経過の側へ回して本文に二度出さない。
func splitRunBlocks(blocks []turnItem) (body []turnItem, process []turnItem) {
	var finals []string
	for _, block := range blocks {
		if block.Kind == blockText && isFinalPhase(block.Phase) {
			finals = append(finals, block.Text)
		}
	}
	restated := func(question turnItem) bool {
		lead := questionLead(question.Text)
		return lead != "" && slices.ContainsFunc(finals, func(final string) bool {
			return strings.Contains(final, lead)
		})
	}
	isBody := func(block turnItem) bool {
		if block.Kind == blockQuestion {
			return !restated(block)
		}
		return block.Kind == blockText && isFinalPhase(block.Phase)
	}
	fallback := -1
	if !slices.ContainsFunc(blocks, isBody) {
		for i := len(blocks) - 1; i >= 0; i-- {
			if blocks[i].Kind == blockText {
				fallback = i
				break
			}
		}
	}
	for i, block := range blocks {
		if isBody(block) || i == fallback {
			body = append(body, block)
		} else {
			process = append(process, block)
		}
	}
	return body, process
}

// questionLeadRunes は、最終回答が質問を言い直しているかを見るときに比べる設問の書き出しの長さ。
// 最終回答はマークダウンで書き直されることがあるので、設問の全文ではなく書き出しだけを比べる。
const questionLeadRunes = 30

// questionLead は質問ブロックの最初の設問の書き出しを返す。
func questionLead(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	runes := []rune(strings.TrimSpace(first))
	if len(runes) > questionLeadRunes {
		runes = runes[:questionLeadRunes]
	}
	return string(runes)
}
