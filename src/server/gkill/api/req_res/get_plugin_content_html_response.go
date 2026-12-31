package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

type GetPluginContentHTMLResponse struct {
	Messages message.GkillMessages `json:"messages"`
	Errors   message.GkillErrors   `json:"errors"`
	HTML     string                `json:"html"`
	// Attachments は本文が使う添付（写真・動画など）の一覧。中身は GET /plugin_attachments/ で受け取る
	Attachments []gkill_plugin.PluginAttachment `json:"attachments"`
}
