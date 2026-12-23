// Package safefetch は、利用者が入力したURLや、そのページのHTMLが指す
// og:image / #landingImage といった攻撃者制御になりうるURLを、
// SSRF・無制限read・寸法が巨大な画像から守って取得するための共通ヘルパです。
//
// 以前は gkill_server_api/utils.go の中にブックマークレット画像取得専用として
// 閉じていました。URLog のタイトル/画像取得（dao/reps/ur_log.go）にも同じ防御が
// 要るので、共有パッケージへ切り出しています。
//
// 文字列検査ではなく接続直前に実IPを見る理由（DNSリバインディング）:
// documents/adr/0704-safefetch-for-user-urls.md
package safefetch

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	// image.DecodeConfig / image.Decode 用にデコーダを登録する。
	// 呼び出し側のプロセスに依存せず、このパッケージ単体で寸法検査できるようにする。
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

const (
	// DefaultMaxBodyBytes は HTML 本文取得の上限（10MB）。
	DefaultMaxBodyBytes int64 = 10 * 1024 * 1024
	// DefaultMaxImageBytes は画像取得の上限（10MB）。
	DefaultMaxImageBytes int64 = 10 * 1024 * 1024
	// DefaultMaxImagePixels は寸法が巨大な画像対策の総ピクセル上限（8192×8192）。
	DefaultMaxImagePixels int64 = 8192 * 8192
)

// IsDisallowedFetchIP は取得先にできないIPかを判定します。
// allowPrivate=false: loopback / プライベート / リンクローカル / マルチキャスト / 未指定を全拒否。
// allowPrivate=true: loopback / プライベートは許可するが、リンクローカル（169.254.169.254 の
// クラウドメタデータ含む）/ マルチキャスト / 未指定 / 特殊な用途の範囲は常に拒否する。
//
// IPv6 の中に IPv4 を埋め込んだアドレスは、埋め込まれた IPv4 のほうで判定する。一律に拒むと、
// IPv6 だけの回線（NAT64 で IPv4 のサイトへ出る）で何も取れなくなる。
//
// 198.18.0.0/15（ベンチマーク用）は拒まない。一部の VPN・プロキシのソフトが、全部の通信の宛先を
// いったんこの範囲に置き換えるので、拒むとその PC では通知もファビコンも届かなくなる（ADR-0717）。
func IsDisallowedFetchIP(ip net.IP, allowPrivate bool) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || containsAddr(alwaysDisallowedPrefixes, addr) {
		return true
	}
	if !allowPrivate && (addr.IsLoopback() || addr.IsPrivate() || containsAddr(privateLikePrefixes, addr)) {
		return true
	}
	if addr.IsLoopback() {
		// ::1 は IPv4 互換の範囲（::/96）にも入るが、埋め込みの IPv4 ではない
		return false
	}
	if embedded, ok := embeddedIPv4(addr); ok {
		return IsDisallowedFetchIP(embedded.AsSlice(), allowPrivate)
	}
	return false
}

// alwaysDisallowedPrefixes は allowPrivate に関わらず取得先にしない範囲。どれも公開のホストを指さない。
var alwaysDisallowedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),    // このネットワーク（OS によっては自分自身につながる）
	netip.MustParsePrefix("192.0.0.0/24"), // IETF のプロトコル用
	netip.MustParsePrefix("240.0.0.0/4"),  // 予約済み（255.255.255.255 を含む）
	netip.MustParsePrefix("fec0::/10"),    // 廃止された site-local
}

// privateLikePrefixes はプライベートと同じ扱いにする範囲。
var privateLikePrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),  // 通信事業者の内側（CGNAT）。Tailscale などの VPN もここを使う
	netip.MustParsePrefix("64:ff9b:1::/48"), // 組織の中だけで使う NAT64
}

// IPv4 を埋め込む IPv6 の範囲。
var (
	nat64Prefix          = netip.MustParsePrefix("64:ff9b::/96")
	ipv4CompatiblePrefix = netip.MustParsePrefix("::/96")
	sixToFourPrefix      = netip.MustParsePrefix("2002::/16")
)

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// embeddedIPv4 は IPv6 のアドレスに埋め込まれた IPv4 を取り出す。
func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	if !addr.Is6() {
		return netip.Addr{}, false
	}
	bytes16 := addr.As16()
	switch {
	case nat64Prefix.Contains(addr), ipv4CompatiblePrefix.Contains(addr):
		return netip.AddrFrom4([4]byte(bytes16[12:16])), true
	case sixToFourPrefix.Contains(addr):
		return netip.AddrFrom4([4]byte(bytes16[2:6])), true
	}
	return netip.Addr{}, false
}

// newClient は Dialer.Control で実際の接続先IPを検証するHTTPクライアントを返します。
// これにより DNSリバインディングやリダイレクトで内部アドレスへ誘導されても接続段階で拒否されます。
func newClient(timeout time.Duration, allowPrivate bool) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout: 10 * time.Second,
				Control: func(_ string, address string, _ syscall.RawConn) error {
					host, _, err := net.SplitHostPort(address)
					if err != nil {
						return err
					}
					if IsDisallowedFetchIP(net.ParseIP(host), allowPrivate) {
						return fmt.Errorf("blocked request to disallowed address: %s", address)
					}
					return nil
				},
			}).DialContext,
		},
	}
}

// NewClient は、接続の直前に実際の接続先 IP を検査する HTTP クライアントを返します（newClient と同じ）。
// 取得ではなく送信（Web Push の宛先への POST など）で、宛先を利用者が決められる場合に使います。
func NewClient(timeout time.Duration, allowPrivate bool) *http.Client {
	return newClient(timeout, allowPrivate)
}

// HTTPStatusError は、接続はできたが 2xx 以外の状態コードが返ったことを表す。
// 呼び出し側が、理由（サイトが断った・ページが無いなど）を利用者へ伝えるために状態コードを取り出せるようにする。
type HTTPStatusError struct {
	URL        string
	StatusCode int
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("error at http get %s: status = %d", e.URL, e.StatusCode)
}

// GetCapped は http/https のURLを取得し、maxBytes で本文を打ち切ります。
// スキーム検査・接続先IP検査・タイムアウトを適用します。
func GetCapped(urlString string, timeout time.Duration, userAgent string, allowPrivate bool, maxBytes int64) ([]byte, error) {
	parsed, err := url.Parse(urlString)
	if err != nil {
		return nil, fmt.Errorf("error at parse url %s: %w", urlString, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("unsupported url scheme %q at http get %s", parsed.Scheme, urlString)
	}

	req, err := http.NewRequest("GET", urlString, nil)
	if err != nil {
		return nil, fmt.Errorf("error at new http get request: %w", err)
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Referer", urlString)

	res, err := newClient(timeout, allowPrivate).Do(req)
	if err != nil {
		return nil, fmt.Errorf("error at http get %s: %w", urlString, err)
	}
	defer func() { _ = res.Body.Close() }()

	// **2xx 以外の本文は「そのURLの中身」ではない。**
	// ここを見ていなかったので、404ページのHTMLがそのまま favicon として
	// base64 で保存されていた(指摘でGoogleの "Error 404 (Not Found)!!1" を実測)。
	// 同じ理由で、404ページの <title> がブックマークのタイトルとして
	// 保存される経路も開いていた。
	//
	// ログイン必須のSaaSやCloudflareのチャレンジページのように、401/403でも
	// 有用な <title> を返すサイトではタイトルが空になるが、
	// 「取れなかったものを取れたことにしない」ほうを選んでいる。
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, &HTTPStatusError{URL: urlString, StatusCode: res.StatusCode}
	}

	// gzip はトランスポートが透過展開するので、これは展開後バイトへの上限になる。
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("error at read all body %s: %w", urlString, err)
	}
	if int64(len(b)) > maxBytes {
		return nil, fmt.Errorf("response body too large at http get %s", urlString)
	}
	return b, nil
}

// GetBase64Data は http/https のURLを SSRF 安全に取得し、base64 で返します。
// ブックマークレットの画像/favicon 取得用（private 拒否・10MB上限）。
func GetBase64Data(urlString string) (string, error) {
	b, err := GetCapped(urlString, 30*time.Second, "", false, DefaultMaxBodyBytes)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// imageMagics は「クライアントが表示できる画像形式」のマジックバイト。
//
// 判定する形式を絞っているのは退行ではない。クライアント側の
// src/client/classes/use-ur-log-view.ts の base64_to_data_uri は
// gif/jpeg/png/webp の4つしかマジックを見ておらず、それ以外は data:image/png へ
// フォールバックするので、**SVG や ICO の favicon は今でも表示できない画像として
// 表示されている**。ここで弾いても表示できるものは減らない。
var imageMagics = [][]byte{
	[]byte("GIF87a"),
	[]byte("GIF89a"),
	{0xFF, 0xD8, 0xFF}, // jpeg
	{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, // png
	[]byte("RIFF"), // webp(先頭4バイト。8バイト目以降の "WEBP" も見る)
}

// LooksLikeSupportedImage はデータがクライアントで表示できる画像形式かを返します。
//
// HTTPステータスが2xxでも画像とは限らない(エラーページを200で返すサイト、
// Content-Type が正しくないサイト)ので、中身のマジックバイトで確かめます。
func LooksLikeSupportedImage(data []byte) bool {
	for _, magic := range imageMagics {
		if !bytes.HasPrefix(data, magic) {
			continue
		}
		if string(magic) == "RIFF" {
			// RIFF は webp 以外(wav など)にも使われるので、"WEBP" まで見る。
			return len(data) >= 12 && string(data[8:12]) == "WEBP"
		}
		return true
	}
	return false
}

// CheckImageDimensions は image.DecodeConfig でデコード前に寸法を検査し、
// 総ピクセルが maxPixels を超える画像を拒否します。
func CheckImageDimensions(data []byte, maxPixels int64) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("error at decode image config: %w", err)
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return fmt.Errorf("image too large: %dx%d exceeds %d pixels", cfg.Width, cfg.Height, maxPixels)
	}
	return nil
}
