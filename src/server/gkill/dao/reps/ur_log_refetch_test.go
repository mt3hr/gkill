package reps

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

// 「再取得」で取れなかった項目には、前の値が残ること。
// 以前は画面が3項目を空にしてから送っていたので、ページがもう無いと説明と画像が失われていた。
func TestURLogRefetch_KeepsPreviousValuesWhenFetchFails(t *testing.T) {
	overridePageBodyFetch(t, func(string, time.Duration, string, bool, string) ([]byte, error) {
		return nil, fmt.Errorf("fetch failed (test)")
	})
	overrideFaviconFetchFunc(t, func(string) ([]byte, error) { return nil, fmt.Errorf("fetch failed (test)") })

	urlog := &URLog{URL: "https://example.com/page", Title: "題名", Description: "前の説明", FaviconImage: "icon", ThumbnailImage: "thumbnail"}
	if err := urlog.RefetchURLogField(fillSkipTestServerConfig(), nil); !errors.Is(err, ErrURLogPageNotFetched) {
		t.Fatalf("RefetchURLogField failed: %v", err)
	}
	if urlog.Title != "題名" || urlog.Description != "前の説明" || urlog.FaviconImage != "icon" || urlog.ThumbnailImage != "thumbnail" {
		t.Errorf("前の値が残っていない: %+v", urlog)
	}
}

func TestURLogRefetch_ReplacesWhatWasFetched(t *testing.T) {
	overridePageBodyFetch(t, func(string, time.Duration, string, bool, string) ([]byte, error) {
		return []byte(`<html><head><title>新しい題名</title><meta name="description" content="新しい説明"></head></html>`), nil
	})
	icon := makeFaviconTestPNG(t)
	overrideFaviconFetchFunc(t, func(string) ([]byte, error) { return icon, nil })

	urlog := &URLog{URL: "https://example.com/page", Title: "自分で付けた題名", Description: "前の説明", FaviconImage: "icon"}
	if err := urlog.RefetchURLogField(fillSkipTestServerConfig(), nil); err != nil {
		t.Fatalf("RefetchURLogField failed: %v", err)
	}
	if urlog.Title != "自分で付けた題名" {
		t.Errorf("利用者が付けた題名を上書きした: %q", urlog.Title)
	}
	if urlog.Description != "新しい説明" {
		t.Errorf("Description = %q, want 取り直した値", urlog.Description)
	}
	if urlog.FaviconImage != base64.StdEncoding.EncodeToString(icon) {
		t.Errorf("FaviconImage が取り直した値になっていない")
	}
}

// LAN の中の機器の名前や住所は、favicon を配る外部のサービスへ送らない。
func TestURLogFavicon_DoesNotSendInternalHostname(t *testing.T) {
	overridePageBodyFetch(t, func(string, time.Duration, string, bool, string) ([]byte, error) {
		return nil, fmt.Errorf("fetch failed (test)")
	})
	requested := []string{}
	overrideFaviconFetchFunc(t, func(hostname string) ([]byte, error) {
		requested = append(requested, hostname)
		return nil, fmt.Errorf("fetch failed (test)")
	})
	lookupHostIPs = func(hostname string) ([]net.IP, error) {
		switch hostname {
		case "nas.example.com":
			return []net.IP{net.ParseIP("192.168.0.10")}, nil
		case "unresolved.example.com":
			return nil, fmt.Errorf("no such host (test)")
		}
		return []net.IP{net.ParseIP("93.184.215.14")}, nil
	}

	for _, internalURL := range []string{
		"http://localhost:9999/", "http://127.0.0.1/", "http://192.168.0.10/", "http://10.0.0.1/", "http://[::1]/", "http://[fd00::1]/",
		"http://nas/", "http://nas.local/", "http://NAS.LAN./", "http://wiki.corp/", "http://router.home.arpa/",
		"http://nas.example.com/", "http://unresolved.example.com/",
	} {
		urlog := &URLog{URL: internalURL}
		if err := urlog.FillURLogField(fillSkipTestServerConfig(), nil); !errors.Is(err, ErrURLogPageNotFetched) {
			t.Fatalf("FillURLogField(%s) failed: %v", internalURL, err)
		}
		if len(requested) != 0 {
			t.Errorf("%s のホスト名を外部へ送った: %v", internalURL, requested)
			requested = requested[:0]
		}
	}

	urlog := &URLog{URL: "https://example.com/"}
	if err := urlog.FillURLogField(fillSkipTestServerConfig(), nil); !errors.Is(err, ErrURLogPageNotFetched) {
		t.Fatalf("FillURLogField failed: %v", err)
	}
	if len(requested) != 1 {
		t.Errorf("外部のサイトのアイコンを取りに行っていない: %v", requested)
	}
}
