package reps

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/safefetch"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/saintfish/chardet"
	"golang.org/x/image/draw"
	"golang.org/x/net/html/charset"
)

// IsAllowedURLogURL は URLog の URL として保存してよいかを返す。
//
// 画面はこの URL をリンク（<a href>）にし、押すと window.open で開く。javascript: や data: の URL を
// 保存できると、MCP・メモ帳・ブックマークレットから入った1行が、押した利用者のセッションでスクリプトを動かす。
// そこで、スキームのある URL は http / https のときだけ通す。スキームの無いもの（example.com/page）は
// リンクにならないので通す。空も通す（タイトルだけのブックマーク）。
// 読み取れない URL（制御文字・先頭の空白のあとにスキームなど。ブラウザはこれを取り除いて解釈する）は拒む。
// 既に保存されている URL は書き換えない（画面側が http / https 以外をリンクにしないことで防ぐ）。
func IsAllowedURLogURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "", "http", "https":
		return true
	}
	return false
}

type URLog struct {
	IsDeleted bool `json:"is_deleted"`

	ID string `json:"id"`

	RepName string `json:"rep_name"`

	RelatedTime time.Time `json:"related_time"`

	DataType string `json:"data_type"`

	CreateTime time.Time `json:"create_time"`

	CreateApp string `json:"create_app"`

	CreateDevice string `json:"create_device"`

	CreateUser string `json:"create_user"`

	UpdateTime time.Time `json:"update_time"`

	UpdateApp string `json:"update_app"`

	UpdateUser string `json:"update_user"`

	UpdateDevice string `json:"update_device"`

	URL string `json:"url"`

	Title string `json:"title"`

	Description string `json:"description"`

	FaviconImage string `json:"favicon_image"`

	ThumbnailImage string `json:"thumbnail_image"`
}

// ErrURLogPageNotFetched は、ページを取得できず、題名・説明・画像を埋められなかったことを表す。
// 記録そのものは保存してよいので、呼び出し側は注意として利用者に伝える。
var ErrURLogPageNotFetched = errors.New("page could not be fetched")

// FillURLogField .
// 0値なURLogの値を埋めます（外向き取得の抑止なし。既存呼び出し元の互換用）
func (u *URLog) FillURLogField(serverConfig *server_config.ServerConfig, applicationConfig *user_config.ApplicationConfig) error {
	return u.FillURLogFieldSkipping(serverConfig, applicationConfig, false, false)
}

// RefetchURLogField は、説明・サムネイル・favicon をページから取り直す（タイトルは空のときだけ埋める）。
// 取れなかった項目には、呼び出す前の値をそのまま残す。ページがもう無い・一時的につながらないときに、
// 前に取れていた説明と画像まで失わせないため。
func (u *URLog) RefetchURLogField(serverConfig *server_config.ServerConfig, applicationConfig *user_config.ApplicationConfig) error {
	description, faviconImage, thumbnailImage := u.Description, u.FaviconImage, u.ThumbnailImage
	u.Description, u.FaviconImage, u.ThumbnailImage = "", "", ""
	err := u.FillURLogField(serverConfig, applicationConfig)
	if u.Description == "" {
		u.Description = description
	}
	if u.FaviconImage == "" {
		u.FaviconImage = faviconImage
	}
	if u.ThumbnailImage == "" {
		u.ThumbnailImage = thumbnailImage
	}
	return err
}

// ページ本文を取得する関数。ur_log_fill_skip_test.go が「呼ばれないこと」を確かめるために
// 差し替える（fetchFaviconBytes と同じやり方）。本体コードから書き換える経路は無い。
var fetchPageBody = getBody

// FillURLogFieldSkipping は FillURLogField の本体。外向き取得を項目別に抑止できる。
// skipFetchMetadata=true でページ本文の取得（空の Title・Description・ThumbnailImage の補完）を、
// skipFetchFavicon=true で favicon の取得を行わない。
// ID・RelatedTime の補完は抑止と無関係に必ず行う（IDが無いと登録できない）。
// MCP の gkill_add_urlog が fetch_metadata:false / fetch_favicon:false をこの2つへコピーする
// （MCPレビュー）。デフォルトは両方 false = 従来どおり全部取得。
func (u *URLog) FillURLogFieldSkipping(serverConfig *server_config.ServerConfig, applicationConfig *user_config.ApplicationConfig, skipFetchMetadata bool, skipFetchFavicon bool) error {
	ctx := context.Background()
	u.URL = strings.TrimSpace(u.URL)
	if u.URL == "" {
		err := fmt.Errorf("url value has not been set")
		return err
	}
	// 保存を断る URL のために外へ取りに行かない。断るのは書き込みの手前（usecase）で、ここはそれより先に走る
	if !IsAllowedURLogURL(u.URL) {
		return fmt.Errorf("url scheme is not allowed")
	}

	// id
	if u.ID == "" {
		u.ID = sqlite3impl.GenerateNewID()
	}

	// time
	if u.RelatedTime.IsZero() {
		u.RelatedTime = time.Now()
	}

	// favicon。サーバ設定で止めていれば取らない（外部の favicon サービスへホスト名を送るため）
	if serverConfig != nil && !serverConfig.FetchURLogFavicon {
		skipFetchFavicon = true
	}
	if !skipFetchFavicon && u.FaviconImage == "" {
		err := u.fillFavicon()
		if err != nil {
			err = fmt.Errorf("failed to fill favicon: %w", err)
			slog.Log(ctx, gkill_log.Debug, "failed to fill favicon", "error", fmt.Sprintf("%q", err))
		}
	}

	if skipFetchMetadata {
		return nil
	}
	enableProxy := false
	proxyURL := ""
	body, err := fetchPageBody(u.URL, serverConfig.URLogTimeout, serverConfig.URLogUserAgent, enableProxy, proxyURL)
	if err != nil {
		err = fmt.Errorf("failed to get body: %w", err)
		slog.Log(ctx, gkill_log.Debug, "failed to get body", "error", fmt.Sprintf("%q", err))
		return fmt.Errorf("%w: %w", ErrURLogPageNotFetched, err)
	}

	// title
	if u.Title == "" {
		err := u.fillTitle(body)
		if err != nil {
			err = fmt.Errorf("failed to fill title to urlog.: %w", err)
			slog.Log(ctx, gkill_log.Debug, "failed to fill title to urlog", "error", fmt.Sprintf("%q", err))
		}
	}

	// description
	if u.Description == "" {
		err := u.fillDescription(body)
		if err != nil {
			err = fmt.Errorf("failed to fill description to urlog.: %w", err)
			slog.Log(ctx, gkill_log.Debug, "failed to fill description to urlog", "error", fmt.Sprintf("%q", err))
		}
	}

	// image
	if u.ThumbnailImage == "" {
		err := u.fillImage(body)
		if err != nil {
			err = fmt.Errorf("failed to fill image to urlog.: %w", err)
			slog.Log(ctx, gkill_log.Debug, "failed to fill image to urlog", "error", fmt.Sprintf("%q", err))
		}
	}
	return nil
}

// faviconを取得してurlogに書き込む
func (u *URLog) fillFavicon() error {
	faviconBase64 := ""
	favicon, err := getFavicon(u.URL)
	if err != nil {
		err = fmt.Errorf("failed to getFavicon: %w", err)
		return err
	}
	defer func() {
		err := favicon.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
		}
	}()
	b, err := io.ReadAll(favicon)
	if err != nil {
		err = fmt.Errorf("failed to readFavicon: %w", err)
		return err
	}
	// **中身が画像であることを確かめてから保存する。**
	// ここだけ fillImage の CheckImageDimensions を通らないので、
	// 以前は404ページのHTMLがそのままbase64でFaviconImageに入っていた。
	// 2xx判定を入れた今でも、エラーページを200で返すサイトは残るので中身で見る。
	if !safefetch.LooksLikeSupportedImage(b) {
		return fmt.Errorf("failed to get favicon: response is not a supported image")
	}
	if err := safefetch.CheckImageDimensions(b, safefetch.DefaultMaxImagePixels); err != nil {
		return fmt.Errorf("failed to get favicon: %w", err)
	}
	faviconBase64 = base64.StdEncoding.EncodeToString(b)
	u.FaviconImage = faviconBase64
	return nil
}

// titleを取得してurlogに書き込む
func (u *URLog) fillTitle(body []byte) error {
	title, err := getTitle(body)
	if err != nil {
		err = fmt.Errorf("failed to getTitle: %w", err)
		return err
	}
	u.Title = title
	return nil
}

// descriptionを取得してurlogに書き込む
func (u *URLog) fillDescription(body []byte) error {
	// description もしくは descriptionOG
	description, err := getDescriptionOG(body)
	if err != nil {
		description, err = getDescription(body)
		if err != nil {
			err = fmt.Errorf("failed to getDescription and getDescriptionOG: %w", err)
			return err
		}
	}
	u.Description = description
	return nil
}

// fetchFaviconBytes はホスト名に対応するfaviconをfavicon APIから取得する。
// 取得先は固定ホスト google.com なのでSSRFではないが、無制限readを防ぐため上限付きで取る。
// パッケージ変数なのはテストのため。本番の取得先は外部ホスト固定でテストから到達できないので、
// ur_log_favicon_test.go が httptest.Server を指すクロージャへ差し替える。
// 本体コードから書き換える経路は無い。
var fetchFaviconBytes = func(hostname string) ([]byte, error) {
	return safefetch.GetCapped(`https://www.google.com/s2/favicons?domain=`+hostname, 30*time.Second, "", false, safefetch.DefaultMaxImageBytes)
}

// internalHostnameSuffixes は、インターネットの DNS に無い、LAN の中だけで使う名前の末尾。
var internalHostnameSuffixes = []string{
	".localhost", ".local", ".localdomain", ".lan", ".home", ".home.arpa", ".internal", ".intranet", ".private", ".corp", ".test",
}

// lookupHostIPs はホスト名の IP を引く。テストが外へ問い合わせずに済むよう、パッケージ変数にして差し替える。
// 本体コードから書き換える経路は無い。
var lookupHostIPs = func(hostname string) ([]net.IP, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupIP(ctx, "ip", hostname)
}

// isInternalHostname は、LAN の中（か、この PC）を指すホスト名かを判定する。
// ふつうのドメイン名でも、LAN の中の IP に向けてあれば内部として扱う。名前を引けないときも、
// LAN の中だけで引ける名前かもしれないので内部として扱う。
func isInternalHostname(hostname string) bool {
	hostname = strings.ToLower(strings.TrimSuffix(hostname, "."))
	if ip := net.ParseIP(hostname); ip != nil {
		return safefetch.IsDisallowedFetchIP(ip, false)
	}
	if !strings.Contains(hostname, ".") {
		return true
	}
	for _, suffix := range internalHostnameSuffixes {
		if strings.HasSuffix(hostname, suffix) {
			return true
		}
	}
	ips, err := lookupHostIPs(hostname)
	if err != nil || len(ips) == 0 {
		return true
	}
	return slices.ContainsFunc(ips, func(ip net.IP) bool { return safefetch.IsDisallowedFetchIP(ip, false) })
}

// ページURLからページのfaviconを取得する。
func getFavicon(urlstr string) (image io.ReadCloser, err error) {
	u, err := url.Parse(urlstr)
	if err != nil {
		err = fmt.Errorf("failed parse url %s: %w", urlstr, err)
		return nil, err
	}
	// **ホスト名が取れないURLでリクエストを出さない。**
	// スキーム無しのURL("example.com/foo")は url.Parse を通るが Hostname() が空になり、
	// "?domain=" だけのURLになる。Googleはそれに対して汎用アイコンを **200** で返すので、
	// ステータス検査だけでは見分けられない。無関係のアイコンがfaviconとして保存される。
	if u.Hostname() == "" {
		return nil, fmt.Errorf("failed to get favicon: url has no hostname: %s", urlstr)
	}
	// 取得先は外部のサービスなので、LAN の中の機器の名前や住所を送らない（どのみちアイコンは返ってこない）
	if isInternalHostname(u.Hostname()) {
		return nil, fmt.Errorf("skip favicon: internal host")
	}
	b, err := fetchFaviconBytes(u.Hostname())
	if err != nil {
		err = fmt.Errorf("failed to get favicon by google api. hostname = %s: %w", u.Hostname(), err)
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

// urlに対してhttpリクエストを飛ばし、bodyを取得する。
// 取得先は利用者が入力したURLなので SSRF 対策・サイズ上限つきの safefetch を通す。
// enableProxy=true のプロキシ経路は現状どこからも渡らない（互換のため残す）。
func getBody(targeturl string, timeout time.Duration, useragent string, enableProxy bool, proxyURL string) (body []byte, err error) {
	if enableProxy {
		proxy, err := url.Parse(proxyURL)
		if err != nil {
			return nil, err
		}
		client := &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				Proxy: http.ProxyURL(proxy),
			},
		}
		req, err := http.NewRequest("GET", targeturl, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create http request.: %w", err)
		}
		req.Header.Set("User-Agent", useragent)
		res, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to http get request: %w", err)
		}
		defer func() {
			if cerr := res.Body.Close(); cerr != nil {
				slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
			}
		}()
		return io.ReadAll(io.LimitReader(res.Body, safefetch.DefaultMaxBodyBytes+1))
	}
	return safefetch.GetCapped(targeturl, timeout, useragent, false, safefetch.DefaultMaxBodyBytes)
}

// imageを取得してurlogに書き込む
func (u *URLog) fillImage(body []byte) error {
	// image
	imgSrc, err := getImageOG(body)
	if err != nil {
		err = fmt.Errorf("failed to getImageOG: %w", err)
		// amazonの商品画像を読み込む
		var e error
		imgSrc, e = getAmazonImage(body)
		if imgSrc != nil {
			defer func() {
				err := imgSrc.Close()
				if err != nil {
					slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
				}
			}()
		}
		if e != nil {
			err = fmt.Errorf("error at get amazon image: %s: %w", e, err)
			return err
		}
	}
	defer func() {
		err := imgSrc.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
		}
	}()
	// imgSrc は safefetch で上限バイトまでに絞った画像なので全読みしても安全。
	// デコード前に DecodeConfig で寸法を検査し、寸法が巨大な画像（展開するとメモリを使い切るもの）を拒否する。
	imgBytes, err := io.ReadAll(imgSrc)
	if err != nil {
		err = fmt.Errorf("failed to read image bytes: %w", err)
		return err
	}
	if err := safefetch.CheckImageDimensions(imgBytes, safefetch.DefaultMaxImagePixels); err != nil {
		return fmt.Errorf("failed to check image dimensions: %w", err)
	}
	img, imgType, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		err = fmt.Errorf("failed to decodeImage: %w", err)
		return err
	}

	// 画像が大きすぎればリサイズする
	resizedImg := resizeImage(img, 220)

	// bufにエンコードする
	var sb strings.Builder
	enc := base64.NewEncoder(base64.StdEncoding, &sb)
	switch imgType {
	case "jpeg", "jpg":
		err := jpeg.Encode(enc, resizedImg, &jpeg.Options{Quality: 100})
		if err != nil {
			err = fmt.Errorf("failed to image encode to %s: %w", imgType, err)
			return err
		}
	case "png":
		err := png.Encode(enc, resizedImg)
		if err != nil {
			err = fmt.Errorf("failed to image encode to %s: %w", imgType, err)
			return err
		}
	case "gif":
		err := gif.Encode(enc, resizedImg, nil)
		if err != nil {
			err = fmt.Errorf("failed to image encode to %s: %w", imgType, err)
			return err
		}
	default:
		err := fmt.Errorf("%s", imgType)
		err = fmt.Errorf("unknown image type %s: %w", imgType, err)
		return err
	}

	// base64にエンコードする
	u.ThumbnailImage = sb.String()
	return nil
}

// amazonのimageのURLを取得する
func getAmazonImage(body []byte) (io.ReadCloser, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		err = fmt.Errorf("error at get amazon image: %w", err)
		return nil, err
	}
	// src はフェッチしたHTMLの #landingImage 属性由来＝ブックマーク先ページが制御できるので
	// SSRF 対策つきの safefetch を通す。
	src := doc.Find("#landingImage").AttrOr("src", "")
	b, err := safefetch.GetCapped(src, 30*time.Second, "", false, safefetch.DefaultMaxImageBytes)
	if err != nil {
		err = fmt.Errorf("error at http get %s: %w", src, err)
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

// 幅と高さで大きい方をmaxまで下げて、小さい方をその比率に合わせる
func resizeImage(img image.Image, max int) image.Image {
	var resizedImg draw.Image
	width := img.Bounds().Dx()
	height := img.Bounds().Dy()
	if max < width || max < height {
		if width < height {
			h := max
			w := (width * h) / height
			height = h
			width = w
		} else {
			w := max
			h := (height * w) / width
			height = h
			width = w
		}
		resizedImg = image.NewRGBA(image.Rect(0, 0, width, height))
		draw.CatmullRom.Scale(resizedImg, resizedImg.Bounds(), img, img.Bounds(), draw.Over, nil)
	} else {
		return img
	}
	return resizedImg
}

// htmlBodyからページタイトルを取得する。
//
// 順に <title> → og:title → twitter:title を見て、最初に空でないものを使う。
// <title> を空のまま置いて JavaScript で書き込むページや、<title> を持たないページでも、
// 共有用のメタタグにはタイトルが入っていることが多い（<title> だけを見ていたころは空のまま登録された）。
// <title> は最初の1つだけを使う。本文の SVG にも <title> 要素があり、全部をつなぐと
// アイコンの名前がタイトルの後ろに連なる。
func getTitle(body []byte) (title string, err error) {
	body, err = toUTF8(body)
	if err != nil {
		err = fmt.Errorf("failed to body to utf8: %w", err)
		return "", err
	}
	r := bytes.NewReader(body)

	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		err = fmt.Errorf("failed to goquery.NewDocumentFromReader: %w", err)
		return "", err
	}
	candidates := []string{
		doc.Find("title").First().Text(),
		doc.Find(`meta[property="og:title"]`).First().AttrOr("content", ""),
		doc.Find(`meta[name="twitter:title"]`).First().AttrOr("content", ""),
	}
	for _, candidate := range candidates {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed, nil
		}
	}
	return "", nil
}

// htmlBodyからページDescriptionの内容を取得する
func getDescription(body []byte) (description string, err error) {
	body, err = toUTF8(body)
	if err != nil {
		err = fmt.Errorf("failed to body to utf8: %w", err)
		return "", err
	}
	r := bytes.NewReader(body)

	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		err = fmt.Errorf("failed to goquery.NewDocumentFromReader: %w", err)
		return "", err
	}
	description = doc.Find(`meta[name="description"]`).AttrOr("content", "")
	if description == "" {
		err := fmt.Errorf("description not found from html body")
		return "", err
	}
	return description, nil
}

// htmlBodyからページDescriptionOGの内容を取得する:
func getDescriptionOG(body []byte) (descriptionOG string, err error) {
	body, err = toUTF8(body)
	if err != nil {
		err = fmt.Errorf("failed to body to utf8: %w", err)
		return "", err
	}
	r := bytes.NewReader(body)

	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		err = fmt.Errorf("failed to goquery.NewDocumentFromReader: %w", err)
		return "", err
	}
	descriptionOG = doc.Find(`meta[property="og:description"]`).AttrOr("content", "")
	if descriptionOG == "" {
		err := fmt.Errorf("descriptionOG not found from html body")
		return "", err
	}
	return descriptionOG, nil
}

// htmlBodyからImageOGの内容を取得する
func getImageOG(body []byte) (image io.ReadCloser, err error) {
	body, err = toUTF8(body)
	if err != nil {
		err = fmt.Errorf("failed to body to utf8: %w", err)
		return nil, err
	}
	r := bytes.NewReader(body)

	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		err = fmt.Errorf("failed to goquery.NewDocumentFromReader: %w", err)
		return nil, err
	}
	imageURL := doc.Find(`meta[property="og:image"]`).AttrOr("content", "")
	if imageURL == "" {
		return nil, fmt.Errorf("imageOG not found from html body")
	}
	// imageURL は og:image 由来＝ブックマーク先ページが制御できるので SSRF 対策つきで取る。
	b, err := safefetch.GetCapped(imageURL, 30*time.Second, "", false, safefetch.DefaultMaxImageBytes)
	if err != nil {
		err = fmt.Errorf("failed to get image %s: %w", imageURL, err)
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

var detector = chardet.NewHtmlDetector()

// 文字列をUTF8に統一する
func toUTF8(str []byte) (utf8str []byte, err error) {
	// 既に有効なUTF-8であればそのまま返す（chardetの誤検出による文字化けを防ぐ）
	if utf8.Valid(str) {
		return str, nil
	}

	detectorResult, err := detector.DetectBest([]byte(str))
	if err != nil {
		err = fmt.Errorf("failed to detect charset: %w", err)
		return nil, err
	}

	// 文字コード名から変換器を引くのは x/text（html/charset が WHATWG の名前の表を持つ）。
	// 以前は保守の止まった mahonia を使っていた
	encoding, _ := charset.Lookup(detectorResult.Charset)
	if encoding == nil {
		err := fmt.Errorf("not found %s decoder", detectorResult.Charset)
		return nil, err
	}
	utf8b, err := encoding.NewDecoder().Bytes(str)
	if err != nil {
		err = fmt.Errorf("failed to decode %s: %w", detectorResult.Charset, err)
		return nil, err
	}
	return utf8b, nil
}

// urlogImageColumnsSQL は FAVICON_IMAGE / THUMBNAIL_IMAGE の SELECT 句を返します。
//
// THUMBNAIL_IMAGE は base64 で埋め込まれており、実データでは1行あたり平均 数百KB・
// 最大 十MB 級で、数百行の合計が数十MBあります。
// サムネイルを使わない呼び出しでは空文字を返す式に差し替えて、
// DBから読む段階で外します。
// 列の並びと数は変えないので、呼び出し側のScanはそのままで動きます。
//
// FAVICON_IMAGE は合計でも MB に届かず・平均 1KB 未満しかないので常に取得します。
func urlogImageColumnsSQL(query *find.FindQuery) string {
	if query != nil && query.ExcludeURLogThumbnailImage {
		return "FAVICON_IMAGE,\n  '' AS THUMBNAIL_IMAGE"
	}
	return "FAVICON_IMAGE,\n  THUMBNAIL_IMAGE"
}
