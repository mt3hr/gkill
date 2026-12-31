package mcp

// プラグインの記録に付いた写真・動画（添付）を AI に見せる処理。
//
// 本文をテキストに変えると写真は消えるので、gkill_get_kyous の include_plugin_content は添付の一覧
// （content_attachments）を付け、中身は gkill_get_plugin_attachment が1つずつ返す。
//
// 経緯と却下案: documents/adr/0328-plugin-attachments-over-stdio.md

import (
	"encoding/base64"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// pluginAttachmentsPath は本体の配信経路。/files/ と同じく GET で中身がそのまま返る。
const pluginAttachmentsPath = "/plugin_attachments/"

// maxListedPluginAttachments は content_attachments に並べる数の上限。全部の数は content_attachment_count で分かる。
const maxListedPluginAttachments = 20

// pluginAttachmentList は、本文の応答に付いた添付の一覧を読む。
func pluginAttachmentList(response *jsonobj.Object) []*jsonobj.Object {
	attachments := []*jsonobj.Object{}
	if response == nil {
		return attachments
	}
	for _, item := range arrayOrEmpty(response.Value("attachments")) {
		attachment, ok := item.(*jsonobj.Object)
		if !ok || attachment == nil {
			continue
		}
		if key, ok := attachment.String("key"); ok && key != "" {
			attachments = append(attachments, attachment)
		}
	}
	return attachments
}

// setContentAttachments は、添付があるときだけ、その数と一覧をペイロードに付ける。中身は載せない。
func setContentAttachments(payload *jsonobj.Object, attachments []*jsonobj.Object) {
	if len(attachments) == 0 {
		return
	}
	list := []any{}
	for _, attachment := range attachments[:min(len(attachments), maxListedPluginAttachments)] {
		item := jsonobj.New()
		for _, name := range []string{"key", "name", "mime_type", "size_bytes", "folded"} {
			if jsTruthy(attachment.Value(name)) {
				item.Set(name, attachment.Value(name))
			}
		}
		list = append(list, item)
	}
	payload.Set("content_attachment_count", int64(len(attachments)))
	payload.Set("content_attachments", list)
}

// handleGetPluginAttachment は、プラグインの記録1件に付いた添付を1つ返す。thumb の決まりは gkill_get_idf_file と同じ。
//
// 先に一覧を確かめるのは、キーの間違い・動画・大きすぎるものを、中身を受け取る前に断るため
// （本体は1つ256MiB まで配信する）。
func handleGetPluginAttachment(ctx *CallContext, args any) (*jsonobj.Object, error) {
	normalized, err := NormalizePluginAttachmentArgs(args)
	if err != nil {
		return nil, err
	}
	repName, id, key := jsString(normalized.Value("rep_name")), jsString(normalized.Value("id")), jsString(normalized.Value("key"))

	body := jsonobj.Obj("rep_name", repName, "kyou_id", id)
	if normalized.Defined("locale_name") {
		body.Set("locale_name", normalized.Value("locale_name"))
	}
	response, err := ctx.callApi(GetPluginContentHTMLEndpoint, body)
	if err != nil {
		return nil, err
	}
	var attachment *jsonobj.Object
	attachments := pluginAttachmentList(response)
	keys := []any{}
	for _, candidate := range attachments {
		candidateKey, _ := candidate.String("key")
		keys = append(keys, candidateKey)
		if candidateKey == key {
			attachment = candidate
		}
	}
	if attachment == nil {
		return nil, NewGkillApiError(
			"No such attachment: rep_name="+jsonobj.MarshalString(repName)+" id="+jsonobj.MarshalString(id)+" key="+jsonobj.MarshalString(key)+". "+
				"Copy key from content_attachments[].key, which gkill_get_kyous returns with include_plugin_content:true. "+
				"This entry has "+itoa(len(attachments))+" attachment(s); the first keys are in detail.available_keys.",
			jsonobj.Obj("attachment_count", int64(len(attachments)), "available_keys", keys[:min(len(keys), maxListedPluginAttachments)]),
		)
	}
	isThumb, isVideoFrame := normalized.Defined("thumb"), jsTruthy(normalized.Value("is_video"))
	mimeType, _ := attachment.String("mime_type")
	if strings.HasPrefix(mimeType, "video/") && !isVideoFrame {
		return nil, pluginVideoError(mimeType)
	}
	listedSize, isSizeListed := jsonobj.ToFloat(attachment.Value("size_bytes"))
	if isSizeListed && int64(listedSize) > MaxIDFFileBytes && !isThumb {
		return nil, pluginAttachmentTooLargeError(int64(listedSize), false)
	}

	filePath := pluginAttachmentsPath + "?rep_name=" + encodeURIComponent(repName) + "&kyou_id=" + encodeURIComponent(id) + "&key=" + encodeURIComponent(key)
	for _, item := range thumbQuery(normalized) {
		filePath += "&" + item
	}
	file, err := ctx.Client.FetchFile(ctx.context(), filePath, ctx.SID)
	if err != nil {
		if apiErr, ok := AsGkillApiError(err); ok && apiErr.Detail != nil && isVideoFrame {
			if status, ok := jsonobj.ToFloat(apiErr.Detail.Value("status")); ok && status == 500 {
				return nil, NewGkillApiError(
					"No still frame could be taken from this video. The usual cause is that ffmpeg is not installed on the gkill server: "+
						installToolsHint+" Until then, tell the user to play it from the entry in the gkill web UI.",
					apiErr.Detail,
				)
			}
		}
		return nil, err
	}
	// 一覧の形式と大きさはプラグインの申告なので、受け取った中身でもう一度確かめる
	mimeType = NormalizeMimeType(file.ContentType)
	if strings.HasPrefix(mimeType, "video/") {
		return nil, pluginVideoError(mimeType)
	}
	if int64(len(file.Buffer)) > MaxIDFFileBytes {
		return nil, pluginAttachmentTooLargeError(int64(len(file.Buffer)), isThumb)
	}
	payload := jsonobj.Obj("rep_name", repName, "id", id, "key", key)
	if name, ok := attachment.String("name"); ok && name != "" {
		payload.Set("name", name)
	}
	payload.Set("mime_type", mimeType)
	payload.Set("file_size_bytes", int64(len(file.Buffer)))
	payload.Set("is_image", strings.HasPrefix(mimeType, "image/"))
	// 縮小できなければ元の写真が届く。縮小したものと取り違えないように、本当に縮小したときだけ載せる
	if isThumb && mimeType == "image/jpeg" && int64(len(file.Buffer)) != int64(listedSize) {
		payload.Set("thumb", normalized.Value("thumb"))
		payload.Set("thumb_mode", normalized.Value("thumb_mode"))
	}
	payload.Set("file_content_base64", base64.StdEncoding.EncodeToString(file.Buffer))
	return payload, nil
}

// installToolsHint は、サーバの PC に縮小用のツールを入れる方法の案内。
const installToolsHint = "the person running gkill can install the tools with `gkill_server install_tools`."

func pluginVideoError(mimeType string) error {
	return NewGkillApiError(
		"This attachment is a video ("+mimeType+"), which cannot be shown to the model as it is. "+
			`Retry with thumb and is_video:true (e.g. thumb:"1024x1024") to get one still frame, `+
			"or tell the user to play it from the entry in the gkill web UI.",
		jsonobj.Obj("mime_type", mimeType),
	)
}

// pluginAttachmentTooLargeError は gkill_get_idf_file と同じ上限を超えたときのエラー。base64 は応答にそのまま載る。
// isThumb は、縮小を頼んだのに元の写真が届いたとき（縮小したものは、上限を超えるほど大きくならない）。
func pluginAttachmentTooLargeError(sizeBytes int64, isThumb bool) error {
	advice := `Retry with thumb (e.g. thumb:"1024x1024") to get a downscaled JPEG that fits.`
	if isThumb {
		advice = "The server could not downscale it, so the original came back. Some pictures need vips or ffmpeg on the gkill server: " + installToolsHint
	}
	return NewGkillApiError(
		"Attachment is too large to return through MCP: "+jsString(sizeBytes)+" bytes (limit "+jsString(MaxIDFFileBytes)+"). "+
			advice+" The user can see it in the gkill web UI.",
		jsonobj.Obj("file_size_bytes", sizeBytes, "max_bytes", MaxIDFFileBytes),
	)
}
