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

// handleGetPluginAttachment は、プラグインの記録1件に付いた添付を1つ返す。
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
	mimeType, _ := attachment.String("mime_type")
	if strings.HasPrefix(mimeType, "video/") {
		return nil, pluginVideoError(mimeType)
	}
	if size, ok := jsonobj.ToFloat(attachment.Value("size_bytes")); ok && int64(size) > MaxIDFFileBytes {
		return nil, pluginAttachmentTooLargeError(int64(size))
	}

	filePath := pluginAttachmentsPath + "?rep_name=" + encodeURIComponent(repName) + "&kyou_id=" + encodeURIComponent(id) + "&key=" + encodeURIComponent(key)
	file, err := ctx.Client.FetchFile(ctx.context(), filePath, ctx.SID)
	if err != nil {
		return nil, err
	}
	// 一覧の形式と大きさはプラグインの申告なので、受け取った中身でもう一度確かめる
	mimeType = NormalizeMimeType(file.ContentType)
	if strings.HasPrefix(mimeType, "video/") {
		return nil, pluginVideoError(mimeType)
	}
	if int64(len(file.Buffer)) > MaxIDFFileBytes {
		return nil, pluginAttachmentTooLargeError(int64(len(file.Buffer)))
	}
	payload := jsonobj.Obj("rep_name", repName, "id", id, "key", key)
	if name, ok := attachment.String("name"); ok && name != "" {
		payload.Set("name", name)
	}
	payload.Set("mime_type", mimeType)
	payload.Set("file_size_bytes", int64(len(file.Buffer)))
	payload.Set("is_image", strings.HasPrefix(mimeType, "image/"))
	payload.Set("file_content_base64", base64.StdEncoding.EncodeToString(file.Buffer))
	return payload, nil
}

func pluginVideoError(mimeType string) error {
	return NewGkillApiError(
		"This attachment is a video ("+mimeType+"), which cannot be shown to the model, and no still frame is available. "+
			"Tell the user to play it from the entry in the gkill web UI.",
		jsonobj.Obj("mime_type", mimeType),
	)
}

// pluginAttachmentTooLargeError は gkill_get_idf_file と同じ上限を超えたときのエラー。base64 は応答にそのまま載る。
func pluginAttachmentTooLargeError(sizeBytes int64) error {
	return NewGkillApiError(
		"Attachment is too large to return through MCP: "+jsString(sizeBytes)+" bytes (limit "+jsString(MaxIDFFileBytes)+"). "+
			"The user can see it in the gkill web UI; the person running the MCP server can raise the limit with GKILL_MCP_MAX_FILE_BYTES.",
		jsonobj.Obj("file_size_bytes", sizeBytes, "max_bytes", MaxIDFFileBytes),
	)
}
