package gkill_server_api

import (
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/safefetch"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// newURLogPageNotFetchedMessage は、ブックマークは保存するがページを取得できなかったことを伝える警告を作る。
// 原因が分かるときは、待てばよいのか・サイトが断っているのか・つながらないのかを利用者が見分けられるように、文の後ろに足す。
// 詳しい原因は取得側が debug で残す。
// title は保存するブックマークのタイトル。利用者が入力していれば、「タイトルを入れられなかった」とは言わない。
func newURLogPageNotFetchedMessage(localeName string, title string, err error) *message.GkillMessage {
	localizer := api.GetLocalizer(localeName)
	messageID := "URLOG_PAGE_NOT_FETCHED_MESSAGE"
	if title != "" {
		messageID = "URLOG_PAGE_NOT_FETCHED_WITH_TITLE_MESSAGE"
	}
	text := localizer.MustLocalizeMessage(&i18n.Message{ID: messageID})
	if reasonID := urlogPageFetchFailureReasonID(err); reasonID != "" {
		text += localizer.MustLocalizeMessage(&i18n.Message{ID: reasonID})
	}
	var statusError *safefetch.HTTPStatusError
	if errors.As(err, &statusError) {
		text = strings.ReplaceAll(text, "{status}", strconv.Itoa(statusError.StatusCode))
	}
	return &message.GkillMessage{
		MessageCode: message.URLogPageNotFetchedWarningMessage,
		Level:       message.MessageLevelWarning,
		Message:     text,
	}
}

// urlogPageFetchFailureReasonID は、取得に失敗した理由の文のキーを返す。分からなければ空文字。
// エラーの文字列は見ない（Go や OS で変わる）。
func urlogPageFetchFailureReasonID(err error) string {
	var statusError *safefetch.HTTPStatusError
	if errors.As(err, &statusError) {
		return "URLOG_PAGE_FETCH_STATUS_REASON"
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return "URLOG_PAGE_FETCH_TIMED_OUT_REASON"
	}
	var operationError *net.OpError
	var dnsError *net.DNSError
	var certificateError *tls.CertificateVerificationError
	if errors.As(err, &operationError) || errors.As(err, &dnsError) || errors.As(err, &certificateError) {
		return "URLOG_PAGE_FETCH_UNREACHABLE_REASON"
	}
	return ""
}
