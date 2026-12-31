package main

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// renderRecord は1件の本文の HTML と、付いている写真・動画の一覧を作る。描画は SDK の chatview に任せる（ADR-0315）。
func renderRecord(lang string, r record) sdk.Content {
	message, attachments := toChatView(lang, r)
	return sdk.Content{HTML: chatview.Render(message), Attachments: attachments}
}

func toChatView(lang string, r record) (chatview.Message, []sdk.Attachment) {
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
	blocks, attachments := mediaBlocks(lang, d, foldImages)
	out.Body = append(out.Body, blocks...)
	return out, attachments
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

// videoTypes は動画の拡張子と形式。書き出しに入っている動画は、拡張子で見分ける。
var videoTypes = map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm"}

// mediaBlocks は写真・動画のブロックと、その一覧を作る。中身は本文に入れず、gkill が見せるときに openAttachment で読む。
// 外（twimg.com）へは取りに行かない。
func mediaBlocks(lang string, d recordDetails, fold bool) ([]chatview.Block, []sdk.Attachment) {
	var attachments []sdk.Attachment
	var images, videos []chatview.Image
	var others []string
	videoCount := 0
	archives := mediaArchives{}
	defer archives.close()
	for _, media := range d.Media {
		name := path.Base(media.Entry)
		mime, isVideo := videoTypes[strings.ToLower(path.Ext(name))]
		if isVideo {
			videoCount++
		}
		head, size, err := readMediaHead(archives, media)
		if err != nil {
			sdk.LogWarn("%s: read media: %v", appName, err)
			others = append(others, tr(lang, "RECORD_IMAGE_UNREADABLE", "name", name))
			continue
		}
		if size > sdk.MaxAttachmentBytes {
			others = append(others, tr(lang, "RECORD_IMAGE_TOO_LARGE", "name", name))
			continue
		}
		view := chatview.Image{AttachmentKey: name, Alt: name}
		if isVideo {
			videos = append(videos, view)
		} else {
			// 拡張子と中身が違うことがあるので、中身で判定する
			mime = http.DetectContentType(head)
			if !slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, mime) {
				others = append(others, name)
				continue
			}
			images = append(images, view)
		}
		attachments = append(attachments, sdk.Attachment{Key: name, Name: name, MimeType: mime, SizeBytes: size, Folded: fold && !isVideo})
	}

	var blocks []chatview.Block
	if videoCount > 0 {
		blocks = append(blocks, notice(tr(lang, "RECORD_VIDEOS", "count", videoCount)))
	}
	if len(videos) > 0 {
		// 再生を押すまで中身は出ないので、折りたたまない
		blocks = append(blocks, chatview.Block{Kind: chatview.KindVideos, Images: videos})
	}
	if others = append(others, d.Files...); len(others) > 0 {
		blocks = append(blocks, chatview.Block{
			Kind: chatview.KindFold, Summary: tr(lang, "RECORD_ATTACHMENTS_FOLD", "count", len(others)), Items: others,
		})
	}
	if len(images) > 0 {
		block := chatview.Block{Kind: chatview.KindImages, Images: images}
		if fold {
			block.Summary = tr(lang, "RECORD_IMAGES_FOLD", "count", len(images))
		}
		blocks = append(blocks, block)
	}
	return blocks, attachments
}

// readMediaHead は、形式を見分けるのに要る先頭だけを読む。
func readMediaHead(archives mediaArchives, media mediaFile) ([]byte, int64, error) {
	body, size, err := archives.open(media)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = body.Close() }()
	head, err := io.ReadAll(io.LimitReader(body, 512))
	return head, size, err
}
