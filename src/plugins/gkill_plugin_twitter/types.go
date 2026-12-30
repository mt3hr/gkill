package main

import (
	"strconv"
	"strings"
)

// X（Twitter）の「データのアーカイブ」の形。data/*.js は
//
//	window.YTD.<種類>.part0 = [ {...}, ... ]
//
// という JavaScript で、"=" より後ろは JSON。値はほとんど文字列で、数や ID も文字列になっている。

// accountRecord は data/account.js の1要素。メールアドレスなども入っているが、使う欄だけを読む。
type accountRecord struct {
	Account struct {
		AccountID   string `json:"accountId"`
		Username    string `json:"username"`
		DisplayName string `json:"accountDisplayName"`
	} `json:"account"`
}

// archiveManifest は data/manifest.js（配列ではなくオブジェクト）。
type archiveManifest struct {
	ArchiveInfo struct {
		GenerationDate string `json:"generationDate"`
	} `json:"archiveInfo"`
}

// urlEntity は本文の中の短縮 URL（t.co）と、元の URL の組。
type urlEntity struct {
	URL         string `json:"url"`
	ExpandedURL string `json:"expanded_url"`
}

// mediaEntity は投稿に付いた写真・動画。
type mediaEntity struct {
	URL  string `json:"url"`
	Type string `json:"type"`
}

type entities struct {
	URLs  []urlEntity   `json:"urls"`
	Media []mediaEntity `json:"media"`
}

// tweetRecord は data/tweets.js の1要素。
type tweetRecord struct {
	Tweet struct {
		ID                string   `json:"id_str"`
		FullText          string   `json:"full_text"`
		CreatedAt         string   `json:"created_at"`
		RetweetCount      looseInt `json:"retweet_count"`
		FavoriteCount     looseInt `json:"favorite_count"`
		PossiblySensitive bool     `json:"possibly_sensitive"`
		InReplyToName     string   `json:"in_reply_to_screen_name"`
		InReplyToStatusID string   `json:"in_reply_to_status_id_str"`
		Entities          entities `json:"entities"`
		ExtendedEntities  entities `json:"extended_entities"`
	} `json:"tweet"`
}

// noteTweetRecord は data/note-tweet.js の1要素。長文の投稿の全文。
// tweets.js の側は途中で切れていて、対応する ID も無いので、時刻と書き出しで突き合わせる（fullTextOf）。
type noteTweetRecord struct {
	NoteTweet struct {
		CreatedAt string `json:"createdAt"`
		Core      struct {
			Text string `json:"text"`
			URLs []struct {
				ShortURL    string `json:"shortUrl"`
				ExpandedURL string `json:"expandedUrl"`
			} `json:"urls"`
		} `json:"core"`
	} `json:"noteTweet"`
}

// likeRecord は data/like.js の1要素。**いいねした日時は書き出されない。**
type likeRecord struct {
	Like struct {
		TweetID  string `json:"tweetId"`
		FullText string `json:"fullText"`
	} `json:"like"`
}

// grokRecord は data/grok-chat-item.js の1要素。発言の ID は書き出されない。
type grokRecord struct {
	Item struct {
		ChatID    string `json:"chatId"`
		CreatedAt string `json:"createdAt"`
		Message   string `json:"message"`
		Sender    struct {
			Name string `json:"name"`
		} `json:"sender"`
		Attachments []struct {
			MediaID  string `json:"mediaId"`
			FileName string `json:"fileName"`
		} `json:"attachments"`
	} `json:"grokChatItem"`
}

// dmRecord は data/direct-messages.js と data/direct-messages-group.js の1要素。
// messages には参加・退出・会話名の変更なども並ぶが、発言（messageCreate）だけを読む。
type dmRecord struct {
	Conversation struct {
		ID       string `json:"conversationId"`
		Messages []struct {
			Create *struct {
				ID          string   `json:"id"`
				SenderID    string   `json:"senderId"`
				RecipientID string   `json:"recipientId"`
				Text        string   `json:"text"`
				CreatedAt   string   `json:"createdAt"`
				MediaURLs   []string `json:"mediaUrls"`
				URLs        []struct {
					URL      string `json:"url"`
					Expanded string `json:"expanded"`
				} `json:"urls"`
			} `json:"messageCreate"`
		} `json:"messages"`
	} `json:"dmConversation"`
}

// looseInt は数でも文字列でも読める整数（書き出しでは "12" のような文字列）。読めなければ 0。
type looseInt int

func (n *looseInt) UnmarshalJSON(data []byte) error {
	value, _ := strconv.Atoi(strings.Trim(string(data), `"`))
	*n = looseInt(value)
	return nil
}

// 記録の種類。Kyou ID の材料とキャッシュの kind 列に入るので、変えないこと。
const (
	kindTweet = "tweet"
	kindLike  = "like"
	kindGrok  = "grok"
	kindDM    = "dm"
)

// Kyou の data_type。いいねだけが標準のブックマーク（URLog）で、ほかはこのプラグインが本文を描く。
const (
	dataTypeTweet = "twitter_tweet"
	dataTypeLike  = "urlog"
	dataTypeGrok  = "twitter_grok"
	dataTypeDM    = "twitter_dm"
)

func dataTypeOf(kind string) string {
	switch kind {
	case kindLike:
		return dataTypeLike
	case kindGrok:
		return dataTypeGrok
	case kindDM:
		return dataTypeDM
	}
	return dataTypeTweet
}

// tagOf は記録に付けるタグ。タグ名は訳さない（変わると、タグの絞り込みの条件から外れる）。
func tagOf(kind string) string { return "Twitter_" + kind }

// mediaFile は記録に付いた写真・動画。中身は読まず、ZIP の中の場所だけを持つ。
type mediaFile struct {
	Archive string `json:"archive"`
	Entry   string `json:"entry"`
	Size    int64  `json:"size"`
}

// recordDetails は本文を描くときにだけ使う値。キャッシュには JSON で置く。
type recordDetails struct {
	// Sender は投稿・発言した人。投稿では「表示名 @利用者名」、DM では相手の ID。自分の DM と Grok では空。
	Sender string `json:"sender,omitempty"`
	// Mine は自分の発言か（Grok と DM）。
	Mine bool `json:"mine,omitempty"`
	// ConvTitle は会話の見出し（Grok は最初の質問）。
	ConvTitle string `json:"conv_title,omitempty"`
	// Peer は DM の相手の ID。Group は3人以上の DM か。
	Peer  string `json:"peer,omitempty"`
	Group bool   `json:"group,omitempty"`

	ReplyTo   string `json:"reply_to,omitempty"`
	IsReply   bool   `json:"is_reply,omitempty"`
	IsRetweet bool   `json:"is_retweet,omitempty"`
	Retweets  int    `json:"retweets,omitempty"`
	Likes     int    `json:"likes,omitempty"`
	// Sensitive は「センシティブな内容を含む」の印が付いた投稿か。画像を折りたたむ。
	Sensitive bool        `json:"sensitive,omitempty"`
	Media     []mediaFile `json:"media,omitempty"`
	// Files は ZIP の中に見つからなかった添付の名前。
	Files []string `json:"files,omitempty"`
}

// record はキャッシュの1行。
type record struct {
	ID          string
	Kind        string
	RelatedUnix int64
	Text        string
	URL         string
	// Extra はワード検索の対象に足す文（表示名・会話の見出しなど）。
	Extra   string
	Details recordDetails
}
