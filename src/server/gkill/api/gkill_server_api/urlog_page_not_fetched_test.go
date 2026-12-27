package gkill_server_api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/safefetch"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 実際に取得を失敗させて、警告に出る理由を確かめる。エラーを手で組み立てると、
// 標準ライブラリが返すエラーの型が変わったときに気づけない。
func TestURLogPageNotFetchedMessage_TellsReason(t *testing.T) {
	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer refused.Close()

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	fetch := func(url string, timeout time.Duration) error {
		_, err := safefetch.GetCapped(url, timeout, "", true, 1024)
		if err == nil {
			t.Fatalf("%s: 取得できてしまった", url)
		}
		// dao/reps の FillURLogField と同じ包み方
		return fmt.Errorf("%w: %w", reps.ErrURLogPageNotFetched, fmt.Errorf("failed to get body: %w", err))
	}

	base := newURLogPageNotFetchedMessage("ja", "", errors.New("分類できない失敗")).Message
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"状態コード":    {fetch(refused.URL, 10*time.Second), "429"},
		"時間切れ":     {fetch(slow.URL, 100*time.Millisecond), "時間内に"},
		"接続できない":   {fetch(closedURL, 10*time.Second), "接続できません"},
		"分類できない失敗": {errors.New("分類できない失敗"), ""},
	} {
		got := newURLogPageNotFetchedMessage("ja", "", tc.err)
		if got.MessageCode != message.URLogPageNotFetchedWarningMessage || got.Level != message.MessageLevelWarning {
			t.Errorf("%s: コードか種類が違う: %+v", name, got)
		}
		reason, ok := strings.CutPrefix(got.Message, base)
		if !ok || !strings.Contains(reason, tc.want) || (tc.want == "") != (reason == "") {
			t.Errorf("%s: 理由 = %q, want %q を含む", name, reason, tc.want)
		}
		if strings.Contains(got.Message, "{status}") {
			t.Errorf("%s: 置き換え前の記号が残っている: %q", name, got.Message)
		}
	}

	// ホスト名を引けない失敗は、環境によって待ち時間が変わるので組み立てたエラーで確かめる
	dns := newURLogPageNotFetchedMessage("ja", "", fmt.Errorf("wrap: %w", &net.DNSError{Err: "no such host", Name: "example.invalid"}))
	if !strings.Contains(dns.Message, "接続できません") {
		t.Errorf("ホスト名を引けない: %q", dns.Message)
	}
}

// タイトルを入力して保存した人に「タイトルを入れられませんでした」と言わない。理由は同じように足す。
func TestURLogPageNotFetchedMessage_KeepsQuietAboutEnteredTitle(t *testing.T) {
	err := fmt.Errorf("wrap: %w", &net.DNSError{Err: "no such host", Name: "example.invalid"})
	for _, locale := range []string{"ja", "en", "zh", "ko", "es", "fr", "de"} {
		without := newURLogPageNotFetchedMessage(locale, "", err).Message
		with := newURLogPageNotFetchedMessage(locale, "入力したタイトル", err).Message
		if with == without {
			t.Errorf("%s: タイトルがあっても同じ文になっている: %q", locale, with)
		}
	}
	got := newURLogPageNotFetchedMessage("ja", "入力したタイトル", err).Message
	if strings.Contains(got, "タイトルや") || !strings.Contains(got, "接続できません") {
		t.Errorf("文 = %q", got)
	}
}
