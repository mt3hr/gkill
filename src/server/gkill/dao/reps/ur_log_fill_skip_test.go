package reps

// FillURLogFieldSkipping の抑止フラグの回帰テスト。
//
// MCP の gkill_add_urlog は fetch_metadata:false / fetch_favicon:false を
// SkipFetchMetadata / SkipFetchFavicon へコピーして「外向き通信なしのブックマーク登録」を
// 約束する（MCPレビュー）。呼び出しが抜けてもその場ではエラーにならず、
// 「抑止したはずなのに対象サイトと favicon サービスへ通信が飛ぶ」という
// 気づかないうちに約束を破ることになるので、取得する関数ごと差し替えて「呼ばれないこと」を確かめる。
//
// 取得する関数は2つとも差し替え可能なパッケージ変数（fetchFaviconBytes / fetchPageBody。
// ur_log_favicon_test.go と同じやり方）。パッケージ変数を書き換えるので t.Parallel() は使わない。

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
)

func fillSkipTestServerConfig() *server_config.ServerConfig {
	return &server_config.ServerConfig{
		URLogTimeout:      5 * time.Second,
		URLogUserAgent:    "gkill-test",
		FetchURLogFavicon: true,
	}
}

// overridePageBodyFetch はページ本文の取得する関数を差し替える。
func overridePageBodyFetch(t *testing.T, impl func(targeturl string, timeout time.Duration, useragent string, enableProxy bool, proxyURL string) ([]byte, error)) {
	t.Helper()
	orig := fetchPageBody
	fetchPageBody = impl
	t.Cleanup(func() { fetchPageBody = orig })
}

// overrideFaviconFetchFunc は favicon の取得する関数をホスト名ベースのまま差し替える。
func overrideFaviconFetchFunc(t *testing.T, impl func(hostname string) ([]byte, error)) {
	t.Helper()
	orig := fetchFaviconBytes
	fetchFaviconBytes = impl
	t.Cleanup(func() { fetchFaviconBytes = orig })
	overrideHostLookupPublic(t)
}

// 保存を断る URL（javascript: など）のときは、抑止を頼まれていなくても外へ取りに行かない。
// ハンドラは保存の可否を決める usecase より前にここを呼ぶので、ここで止めないと、断る要求のたびに通信が出る。
func TestURLogFillSkipping_DoesNotFetchForDisallowedURL(t *testing.T) {
	overridePageBodyFetch(t, func(targeturl string, _ time.Duration, _ string, _ bool, _ string) ([]byte, error) {
		t.Errorf("保存を断る URL なのにページ本文の取得が飛んだ: url=%q", targeturl)
		return nil, fmt.Errorf("unexpected page body request")
	})
	overrideFaviconFetchFunc(t, func(hostname string) ([]byte, error) {
		t.Errorf("保存を断る URL なのに favicon の取得が飛んだ: hostname=%q", hostname)
		return nil, fmt.Errorf("unexpected favicon request")
	})
	for _, url := range []string{"javascript:alert(1)", "ftp://example.com/file", "javascript://example.com/%0aalert(1)", "file://example.com/a"} {
		urlog := &URLog{URL: url}
		if err := urlog.FillURLogField(fillSkipTestServerConfig(), nil); err == nil {
			t.Errorf("%q: エラーにならない", url)
		}
	}
}

// 両方 skip なら外向き取得は1回も走らず、ID と RelatedTime だけが補完される。
func TestURLogFillSkipping_SkipsAllOutboundFetches(t *testing.T) {
	overridePageBodyFetch(t, func(targeturl string, _ time.Duration, _ string, _ bool, _ string) ([]byte, error) {
		t.Errorf("skip_fetch_metadata なのにページ本文の取得が飛んだ: url=%q", targeturl)
		return nil, fmt.Errorf("unexpected page body request")
	})
	overrideFaviconFetchFunc(t, func(hostname string) ([]byte, error) {
		t.Errorf("skip_fetch_favicon なのに favicon の取得が飛んだ: hostname=%q", hostname)
		return nil, fmt.Errorf("unexpected favicon request")
	})

	urlog := &URLog{URL: "https://example.com/page"}
	if err := urlog.FillURLogFieldSkipping(fillSkipTestServerConfig(), nil, true, true); err != nil {
		t.Fatalf("FillURLogFieldSkipping failed: %v", err)
	}

	// 抑止と無関係に補完される2つ（IDが無いと登録できない）
	if urlog.ID == "" {
		t.Error("skip 指定で ID が補完されていない")
	}
	if urlog.RelatedTime.IsZero() {
		t.Error("skip 指定で RelatedTime が補完されていない")
	}
	// 取得由来の4つは空のまま
	if urlog.Title != "" || urlog.Description != "" || urlog.FaviconImage != "" || urlog.ThumbnailImage != "" {
		t.Errorf("skip 指定なのに取得由来のフィールドが埋まっている: title=%q description=%q favicon=%dchars thumbnail=%dchars",
			urlog.Title, urlog.Description, len(urlog.FaviconImage), len(urlog.ThumbnailImage))
	}
}

// favicon だけ skip してもページ本文由来の補完（Title・Description）は従来どおり動く。
// フラグ2つが独立であることの確認。
func TestURLogFillSkipping_FaviconOnlySkipStillFillsMetadata(t *testing.T) {
	overridePageBodyFetch(t, func(_ string, _ time.Duration, _ string, _ bool, _ string) ([]byte, error) {
		return []byte(`<html><head><title>Example Title</title><meta name="description" content="Example Description"></head><body></body></html>`), nil
	})
	overrideFaviconFetchFunc(t, func(hostname string) ([]byte, error) {
		t.Errorf("skip_fetch_favicon なのに favicon の取得が飛んだ: hostname=%q", hostname)
		return nil, fmt.Errorf("unexpected favicon request")
	})

	urlog := &URLog{URL: "https://example.com/page"}
	if err := urlog.FillURLogFieldSkipping(fillSkipTestServerConfig(), nil, false, true); err != nil {
		t.Fatalf("FillURLogFieldSkipping failed: %v", err)
	}

	if urlog.Title != "Example Title" {
		t.Errorf("Title がページ本文から補完されていない: %q", urlog.Title)
	}
	if urlog.FaviconImage != "" {
		t.Errorf("skip したはずの favicon が埋まっている: %d chars", len(urlog.FaviconImage))
	}
}

// サーバ設定でアイコンの取得を止めていれば、外部の favicon サービスへホスト名を送らない。
// ページ本文の取得（題名・説明・画像）は止めない。
func TestURLogFill_ServerConfigStopsFaviconFetch(t *testing.T) {
	pageBodyCalls := 0
	overridePageBodyFetch(t, func(_ string, _ time.Duration, _ string, _ bool, _ string) ([]byte, error) {
		pageBodyCalls++
		return []byte("<html><head><title>T</title></head></html>"), nil
	})
	overrideFaviconFetchFunc(t, func(hostname string) ([]byte, error) {
		t.Errorf("サーバ設定で止めたのに favicon の取得が飛んだ: hostname=%q", hostname)
		return nil, fmt.Errorf("unexpected favicon request")
	})
	cfg := fillSkipTestServerConfig()
	cfg.FetchURLogFavicon = false
	urlog := &URLog{URL: "https://example.com/page"}
	if err := urlog.FillURLogField(cfg, nil); err != nil {
		t.Fatalf("FillURLogField failed: %v", err)
	}
	if pageBodyCalls != 1 {
		t.Errorf("アイコンを止めただけなのにページ本文を取っていない: calls=%d", pageBodyCalls)
	}
	if urlog.FaviconImage != "" {
		t.Errorf("取っていないはずのアイコンが入っている")
	}
}

// 互換ラッパ FillURLogField は従来どおり両方の取得を行う（skip のデフォルトが false であること）。
func TestURLogFillField_CompatWrapperStillFetchesBoth(t *testing.T) {
	pageBodyCalls := 0
	faviconCalls := 0
	overridePageBodyFetch(t, func(_ string, _ time.Duration, _ string, _ bool, _ string) ([]byte, error) {
		pageBodyCalls++
		return nil, fmt.Errorf("fetch failed (test)")
	})
	overrideFaviconFetchFunc(t, func(_ string) ([]byte, error) {
		faviconCalls++
		return nil, fmt.Errorf("fetch failed (test)")
	})

	urlog := &URLog{URL: "https://example.com/page"}
	if err := urlog.FillURLogField(fillSkipTestServerConfig(), nil); !errors.Is(err, ErrURLogPageNotFetched) {
		t.Fatalf("err = %v, want ErrURLogPageNotFetched（取得の失敗は知らせるが、favicon の取得は続ける）", err)
	}

	if pageBodyCalls != 1 {
		t.Errorf("互換ラッパでページ本文の取得が走っていない: calls=%d", pageBodyCalls)
	}
	if faviconCalls != 1 {
		t.Errorf("互換ラッパで favicon の取得が走っていない: calls=%d", faviconCalls)
	}
}

// ページを取得できなかったことは、呼び出し側が利用者へ伝えられるように専用のエラーで返す。
// 記録そのものは保存してよいので、ID などの補完は済んでいる。
func TestURLogFill_PageNotFetchedIsReported(t *testing.T) {
	overridePageBodyFetch(t, func(string, time.Duration, string, bool, string) ([]byte, error) {
		return nil, fmt.Errorf("connection refused")
	})
	overrideFaviconFetchFunc(t, func(string) ([]byte, error) { return nil, fmt.Errorf("no favicon") })

	urlog := &URLog{URL: "https://example.com/"}
	err := urlog.FillURLogField(fillSkipTestServerConfig(), nil)
	if !errors.Is(err, ErrURLogPageNotFetched) {
		t.Fatalf("err = %v, want ErrURLogPageNotFetched", err)
	}
	if urlog.ID == "" {
		t.Error("ID が補完されていない（このままでは保存できない）")
	}

	urlog.Description = "前に取れていた説明"
	if err := urlog.RefetchURLogField(fillSkipTestServerConfig(), nil); !errors.Is(err, ErrURLogPageNotFetched) {
		t.Errorf("取り直し: err = %v, want ErrURLogPageNotFetched", err)
	}
	if urlog.Description != "前に取れていた説明" {
		t.Errorf("取り直しに失敗したのに説明が変わった: %q", urlog.Description)
	}
}
