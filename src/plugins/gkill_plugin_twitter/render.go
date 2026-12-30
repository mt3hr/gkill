package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// 1件の本文に埋め込む写真の大きさの上限。超えたものは名前だけを出す。
// 応答の上限（32MiB）と、一覧の行数ぶんの本文が続けて読まれることから決めた。
const (
	maxImageBytes      = 4 << 20
	maxTotalImageBytes = 8 << 20
)

// renderRecordHTML は1件の本文の HTML を作る。描画は SDK の chatview に任せる（ADR-0315）。
func renderRecordHTML(lang string, r record) string {
	return chatview.Render(toChatView(lang, r))
}

func toChatView(lang string, r record) chatview.Message {
	lang = languageOrOS(lang)
	d := r.Details
	out := chatview.Message{Lang: lang, Role: chatview.RoleHuman, Text: r.Text, RelatedTime: time.Unix(r.RelatedUnix, 0)}
	// 見たくない写真がいきなり出ないようにする。投稿は X の印に従い、印の無い会話ではいつも折りたたむ
	foldImages := true

	switch r.Kind {
	case kindTweet:
		foldImages = d.Sensitive
		out.Sender = d.Sender
		out.Chips = tweetChips(lang, d)
		if d.ReplyTo != "" {
			out.Body = append(out.Body, notice(tr(lang, "RECORD_REPLY_TO", "name", "@"+d.ReplyTo)))
		}
		out.Body = append(out.Body, notice(r.URL))
	case kindGrok:
		out.Title = d.ConvTitle
		if out.Sender = tr(lang, "RECORD_SENDER_ME"); !d.Mine {
			out.Role, out.Sender = chatview.RoleAssistant, "Grok"
		}
	case kindDM:
		out.Title = tr(lang, "RECORD_DM_GROUP")
		if !d.Group {
			out.Title = tr(lang, "RECORD_DM_WITH", "id", d.Peer)
		}
		if out.Sender = tr(lang, "RECORD_SENDER_ME"); !d.Mine {
			out.Role, out.Sender = chatview.RoleAssistant, "ID "+d.Sender
		}
	}
	out.Body = append(out.Body, mediaBlocks(lang, d, foldImages)...)
	return out
}

func notice(text string) chatview.Block {
	return chatview.Block{Kind: chatview.KindNotice, Text: text}
}

func tweetChips(lang string, d recordDetails) []string {
	kind := "RECORD_TWEET"
	switch {
	case d.IsRetweet:
		kind = "RECORD_RETWEET"
	case d.IsReply:
		kind = "RECORD_REPLY"
	}
	chips := []string{tr(lang, kind)}
	if d.Retweets > 0 {
		chips = append(chips, fmt.Sprintf("🔁 %d", d.Retweets))
	}
	if d.Likes > 0 {
		chips = append(chips, fmt.Sprintf("♥ %d", d.Likes))
	}
	return chips
}

// mediaBlocks は写真・動画のブロックを作る。写真は ZIP から読んで埋め込み、外（twimg.com）へは取りに行かない。
func mediaBlocks(lang string, d recordDetails, fold bool) []chatview.Block {
	var blocks []chatview.Block
	var images []chatview.Image
	var others []string
	videos, remain := 0, int64(maxTotalImageBytes)
	for _, media := range d.Media {
		name := path.Base(media.Entry)
		switch strings.ToLower(path.Ext(name)) {
		case ".mp4", ".mov", ".m4v", ".webm":
			videos++
			continue
		}
		limit := min(maxImageBytes, remain)
		if media.Size > limit {
			others = append(others, tr(lang, "RECORD_IMAGE_TOO_LARGE", "name", name))
			continue
		}
		data, err := readMedia(media, limit)
		if err != nil {
			sdk.LogWarn("%s: read media: %v", appName, err)
			others = append(others, tr(lang, "RECORD_IMAGE_UNREADABLE", "name", name))
			continue
		}
		// 拡張子と中身が違うことがあるので、中身で判定する
		mime := http.DetectContentType(data)
		if !slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, mime) {
			others = append(others, name)
			continue
		}
		remain -= int64(len(data))
		images = append(images, chatview.Image{
			DataURI: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
			Alt:     name,
		})
	}
	if videos > 0 {
		blocks = append(blocks, notice(tr(lang, "RECORD_VIDEOS", "count", videos)))
	}
	if others = append(others, d.Files...); len(others) > 0 {
		blocks = append(blocks, chatview.Block{
			Kind: chatview.KindFold, Summary: tr(lang, "RECORD_ATTACHMENTS_FOLD", "count", len(others)), Items: others,
		})
	}
	// 写真は最後に置く。大きいので、先に置くと後ろのブロックが chatview の上限で省かれる
	if len(images) > 0 {
		block := chatview.Block{Kind: chatview.KindImages, Images: images}
		if fold {
			block.Summary = tr(lang, "RECORD_IMAGES_FOLD", "count", len(images))
		}
		blocks = append(blocks, block)
	}
	return blocks
}
