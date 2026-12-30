package gkill_server_api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/safefetch"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/twpayne/go-gpx"
)

func GenerateNewID() string {
	return uuid.New().String()
}

// reForbiddenChars はWindows/Android不正文字の正規表現です。
// クライアント側 sanitize_filename と同じ文字セットです。
var reForbiddenChars = regexp.MustCompile(`[\\/:*?"<>|{}]`)

// reControlChars は制御文字 (0x00-0x1f, 0x7f) の正規表現です。
var reControlChars = regexp.MustCompile("[\x00-\x1f\x7f]")

// sanitizeFilename はOS不正文字・制御文字を除去してファイル名を安全にします。
// クライアント側の sanitize_filename と同じロジックです。
func sanitizeFilename(name string) string {
	name = reForbiddenChars.ReplaceAllString(name, "")
	name = reControlChars.ReplaceAllString(name, "")
	name = strings.TrimSpace(name)
	if name == "" {
		return "file"
	}
	return name
}

func (g *GkillServerAPI) resolveFileName(repDir string, filename string, behavior req_res.FileUploadConflictBehavior) (string, error) {
	// OS不正文字・制御文字を除去する (クライアント側 sanitize_filename と同じ処理)
	filename = sanitizeFilename(filename)
	// パストラバーサル対策: repDir外へのアクセスを禁止する
	fullFilename, ok := reps.SecureJoin(repDir, filename)
	if !ok {
		return "", fmt.Errorf("invalid filename: path traversal detected")
	}
	_, err := os.Stat(fullFilename)
	if err != nil {
		return fullFilename, nil
	} else {
		switch string(behavior) {
		case string(req_res.Override):
			return fullFilename, nil
		case string(req_res.Rename):
			// カッコのついていないファイル名。例えば「hogehoge (1).txt」なら「hogehoge.txt」。
			planeFileName := g.planeFileName(fullFilename)
			ext := filepath.Ext(planeFileName)
			withoutExt := planeFileName[:len(planeFileName)-len(ext)]

			// ファイルが存在しない名前になるまでカッコ内の数字をインクリメントし続ける
			// targetFilenameは最終的な移動先ファイル名
			fullFilename = planeFileName
			for count := 1; ; count++ {
				if _, err := os.Stat(fullFilename); err != nil {
					break
				}
				fullFilename = os.Expand("${name} (${count})${ext}", func(str string) string {
					switch str {
					case "name":
						return withoutExt
					case "count":
						return strconv.Itoa(count)
					case "ext":
						return ext
					}
					return ""
				})
			}
			return fullFilename, nil
		case string(req_res.Merge):
			return fullFilename, nil
		}
	}
	err = fmt.Errorf("does not set file upload conflict behavior")
	return "", err
}

func (g *GkillServerAPI) generateGPXFileContent(gpsLogs []reps.GPSLog) (string, error) {
	gpxData := &gpx.GPX{}
	gpxData.Trk = []*gpx.TrkType{&gpx.TrkType{}}
	gpxData.Trk[0].TrkSeg = []*gpx.TrkSegType{&gpx.TrkSegType{}}
	trkPts := []*gpx.WptType{}
	for _, gpslog := range gpsLogs {
		trkPts = append(trkPts, &gpx.WptType{
			Time: gpslog.RelatedTime,
			Lat:  gpslog.Latitude,
			Lon:  gpslog.Longitude,
		})
	}
	gpxData.Trk[0].TrkSeg[0].TrkPt = trkPts

	buf := bytes.NewBufferString("")
	writer := bufio.NewWriter(buf)
	err := gpxData.Write(writer)
	if err != nil {
		err = fmt.Errorf("error at write gpx data: %w", err)
		return "", err
	}

	err = writer.Flush()
	if err != nil {
		err = fmt.Errorf("error at write gpx data flush: %w", err)
		return "", err
	}

	return buf.String(), nil
}

func (g *GkillServerAPI) initializeNewUserReps(ctx context.Context, account *account.Account) error {
	device, err := g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		return err
	}

	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(ctx, device)
	if err != nil {
		err = fmt.Errorf("error at get server config: %w", err)
		return err
	}

	// 設定 DB に保存する値なので、$GKILL_HOME を展開しない（使う側が os.ExpandEnv する）。
	// 絶対パスで保存すると、バックアップを別の場所へ復元したとき、元のホームを読み書きする（ADR-0233）
	userDataRootDirectory := path.Join(filepath.ToSlash(serverConfig.UserDataDirectory), account.UserID)
	if _, err := os.Stat(os.ExpandEnv(userDataRootDirectory)); err == nil {
		err := fmt.Errorf("error at initialize new user reps. user root directory already exist %s", userDataRootDirectory)
		return err
	} else {
		err := os.MkdirAll(os.ExpandEnv(userDataRootDirectory), fs.ModePerm)
		if err != nil {
			err = fmt.Errorf("error at initialize new user reps. error at create directory %s: %w", userDataRootDirectory, err)
			return err
		}
	}

	repositories := []*user_config.Repository{}

	repTypeFileNameMap := map[string]string{}
	repTypeFileNameMap["kmemo"] = "Kmemo.db"
	repTypeFileNameMap["kc"] = "KC.db"
	repTypeFileNameMap["urlog"] = "URLog.db"
	repTypeFileNameMap["timeis"] = "TimeIs.db"
	repTypeFileNameMap["mi"] = "Mi.db"
	repTypeFileNameMap["nlog"] = "Nlog.db"
	repTypeFileNameMap["lantana"] = "Lantana.db"
	repTypeFileNameMap["tag"] = "Tag.db"
	repTypeFileNameMap["text"] = "Text.db"
	repTypeFileNameMap["notification"] = "Notification.db"
	repTypeFileNameMap["rekyou"] = "ReKyou.db"
	repTypeFileNameMap["mirekyou"] = "MiReKyou.db"

	for repType, repFileName := range repTypeFileNameMap {
		repFileFullName := path.Join(userDataRootDirectory, repFileName)
		repFile, err := os.Create(os.ExpandEnv(repFileFullName))
		if err != nil {
			err = fmt.Errorf("error at create rep file %s: %w", repFileFullName, err)
			return err
		}
		err = repFile.Close()
		if err != nil {
			err = fmt.Errorf("error at close rep file %s: %w", repFileFullName, err)
			return err
		}

		repository := &user_config.Repository{
			ID:                        GenerateNewID(),
			UserID:                    account.UserID,
			Device:                    device,
			Type:                      repType,
			File:                      repFileFullName,
			UseToWrite:                true,
			IsExecuteIDFWhenReload:    true,
			IsWatchTargetForUpdateRep: false,
			IsEnable:                  true,
		}
		repositories = append(repositories, repository)
	}

	repType, repFileName := "directory", "Files"
	repFileFullName := path.Join(userDataRootDirectory, repFileName)
	err = os.MkdirAll(os.ExpandEnv(repFileFullName), fs.ModePerm)
	if err != nil {
		err = fmt.Errorf("error at initialize new user reps. error at add repository create directory reptype = %s repdirname = %s: %w", repType, repFileFullName, err)
		return err
	}
	repository := &user_config.Repository{
		ID:                        GenerateNewID(),
		UserID:                    account.UserID,
		Device:                    device,
		Type:                      repType,
		File:                      repFileFullName,
		UseToWrite:                true,
		IsExecuteIDFWhenReload:    true,
		IsWatchTargetForUpdateRep: false,
		IsEnable:                  true,
	}
	repositories = append(repositories, repository)

	repType, repFileName = "gpslog", "GPSLog"
	repFileFullName = path.Join(userDataRootDirectory, repFileName)
	err = os.MkdirAll(os.ExpandEnv(repFileFullName), fs.ModePerm)
	if err != nil {
		err = fmt.Errorf("error at initialize new user reps. error at add repository create directory reptype = %s repdirname = %s: %w", repType, repFileFullName, err)
		return err
	}
	repository = &user_config.Repository{
		ID:                        GenerateNewID(),
		UserID:                    account.UserID,
		Device:                    device,
		Type:                      repType,
		File:                      repFileFullName,
		UseToWrite:                true,
		IsExecuteIDFWhenReload:    true,
		IsWatchTargetForUpdateRep: false,
		IsEnable:                  true,
	}
	repositories = append(repositories, repository)

	ok, err := g.GkillDAOManager.ConfigDAOs.RepositoryDAO.DeleteWriteRepositories(ctx, account.UserID, repositories)
	if !ok || err != nil {
		err = fmt.Errorf("error at delete write repositories: %w", err)
		return err
	}

	return nil
}

// ファイル名に(n)がついていたら除去して返します。
// hogehoge.txt (1) (1) (1)とかにならないように。
// Windowsのファイル重複時Suffixに対応しています。？
func (g *GkillServerAPI) planeFileName(filename string) (fixedfilename string) {
	_ = "${name} (${count})${ext}" //このフォーマットが対象です。

	ext := filepath.Ext(filename)
	fnwithoutext := filename[:len(filename)-len(ext)]

	//それぞれLastIndex
	lindexP := strings.LastIndexAny(fnwithoutext, " (") //スペースがあります。
	lindexS := strings.LastIndexAny(fnwithoutext, ")")
	if lindexP != -1 && lindexS != -1 && //(と)が含まれていて、
		lindexS == len(fnwithoutext)-1 && //)が一番最後で、
		lindexP < lindexS { //)よりも(が前にあり、
		//その上括弧の間が数字であるとき、それは${count}でつけられたsuffixでありえる。
		num := fnwithoutext[lindexP+1 : lindexS] //スペース分+1
		_, err := strconv.Atoi(num)
		if err == nil {
			//${count}部分を除去して返す
			fnwithoutext = fnwithoutext[:len(fnwithoutext)-(len(num)+3)] //+3はカッコ2つとスペース分
			filename = fnwithoutext + ext
			return filename
		}
	}
	//${count}部分がなければそのまま返す
	return filename
}

func (g *GkillServerAPI) getTLSFileNames(device string) (certFileName string, pemFileName string, err error) {
	ctx := context.Background()
	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(context.Background(), device)
	if err != nil {
		err = fmt.Errorf("error at get server config device = %s: %w", device, err)
		slog.Log(ctx, gkill_log.Debug, "error at get server config device", "error", fmt.Sprintf("%q", err))
		return "", "", err
	}
	return serverConfig.TLSCertFile, serverConfig.TLSKeyFile, nil
}

func publicKey(priv any) any {
	switch k := priv.(type) {
	case *rsa.PrivateKey:
		return &k.PublicKey
	case *ecdsa.PrivateKey:
		return &k.PublicKey
	case ed25519.PrivateKey:
		return k.Public().(ed25519.PublicKey)
	default:
		return nil
	}
}

// httpGetBase64Data はブックマークレットの画像/favicon 取得用の薄いラッパです。
// SSRF・スキーム検査・サイズ上限は safefetch パッケージに集約してあり、
// URLog のタイトル/画像取得（dao/reps/ur_log.go）と同じ防御を共有します。
func httpGetBase64Data(urlString string) (string, error) {
	return safefetch.GetBase64Data(urlString)
}

func (g *GkillServerAPI) ifRedirectResetAdminAccountIsNotFound(w http.ResponseWriter, r *http.Request) bool {
	// GET 以外は対象外
	if r.Method != http.MethodGet {
		return false
	}

	// ブラウザの通常ナビゲーション(HTMLドキュメント)の時だけ
	if d := r.Header.Get("Sec-Fetch-Dest"); d != "" && d != "document" {
		return false
	}
	if m := r.Header.Get("Sec-Fetch-Mode"); m != "" && m != "navigate" && m != "nested-navigate" {
		return false
	}

	// 静的アセットはリダイレクトしない。
	// ビルド成果物は基本 /assets/ 配下 (content hash付き) に出るので prefix 判定で見分けられるが、
	// Sec-Fetch-* ヘッダを送らない古いWebView経由だと上の早期returnを通らずここまで来るため、
	// 拡張子でも見分けられるようにしている。
	p := r.URL.Path
	if strings.HasPrefix(p, "/assets/") ||
		strings.HasSuffix(p, ".js") ||
		strings.HasSuffix(p, ".css") ||
		strings.HasSuffix(p, ".map") ||
		strings.HasSuffix(p, ".png") ||
		strings.HasSuffix(p, ".webp") ||
		strings.HasSuffix(p, ".avif") ||
		strings.HasSuffix(p, ".svg") ||
		strings.HasSuffix(p, ".ico") ||
		strings.HasSuffix(p, ".woff2") ||
		strings.HasSuffix(p, ".webmanifest") {
		return false
	}

	// この関数は bool を返すだけでレスポンスを組み立てないので、
	// GkillError を作っても載せる先が無い。エラーコードはログに残す
	admin, err := g.findAdminBeforeFirstRegistration(r.Context())
	if err != nil {
		slog.Log(r.Context(), gkill_log.Debug, "error at get all account config", "error", fmt.Sprintf("%q", err), "error_code", message.GetAllAccountConfigError)
		return false
	}
	if admin == nil {
		return false
	}

	// リセットトークンは admin を丸ごと取れてしまう秘密なので、
	// 同一マシンから直接来たリクエストにしか載せない。
	// 外から見えている状態だと `curl -sI http://host:9999/` だけで奪われてしまう。
	// ループバック以外からの初回セットアップは、起動時に標準出力へ出しているURLを使う
	// (PrintStartedMessage を参照)。
	// 期限切れのトークンの出し直しも、必ずこの判定の後で行う（外からの要求で DB を書き換えさせない）。
	if !isTrustedLocalRequest(r) {
		return false
	}

	// 期限切れのまま送ると、登録ボタンを押したところで ERR000408 になる。スマートフォンでは
	// `gkill_server reset_password` を実行できないので、そこから先へ進めなくなる（ADR-0725）
	if admin.IsPasswordResetTokenExpired(*admin.PasswordResetToken, time.Now()) {
		renewed, err := g.renewExpiredFirstRegistrationToken(r.Context())
		switch {
		case err != nil:
			// 応答に載せる先が無いので、ここのログだけが記録になる。
			// 古いトークンのまま登録画面へ送り、期限切れであることは登録画面のエラーで伝える
			slog.Log(r.Context(), gkill_log.Error, "error at renew first registration token", "error", fmt.Sprintf("%q", err))
		case renewed == nil:
			// 待っている間に登録が済んだ
			return false
		default:
			admin = renewed
		}
	}

	http.Redirect(w, r, fmt.Sprintf("/register_first_account?reset_token=%s", url.QueryEscape(*admin.PasswordResetToken)), http.StatusTemporaryRedirect)
	return true
}

// findAdminBeforeFirstRegistration は初回登録がまだのとき（アカウントが admin だけで、パスワードが未設定）に
// その admin を返す。登録が済んでいれば nil を返す。
func (g *GkillServerAPI) findAdminBeforeFirstRegistration(ctx context.Context) (*account.Account, error) {
	accounts, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("error at get all account config: %w", err)
	}
	if len(accounts) != 1 {
		return nil, nil
	}
	admin := accounts[0]
	if admin.UserID != "admin" || admin.PasswordHash != nil || admin.PasswordResetToken == nil {
		return nil, nil
	}
	return admin, nil
}

// renewExpiredFirstRegistrationToken は初回登録の admin のリセットトークンが期限切れなら出し直し、いまの admin を返す。
// 登録が済んでいれば nil を返す。
//
// 1件ずつ順に行い、ロックを取ってから読み直す。並んで出し直すと、先に登録画面へ送った利用者のトークンが
// 後の出し直しで無効になる。
func (g *GkillServerAPI) renewExpiredFirstRegistrationToken(ctx context.Context) (*account.Account, error) {
	g.firstRegistrationTokenMutex.Lock()
	defer g.firstRegistrationTokenMutex.Unlock()

	admin, err := g.findAdminBeforeFirstRegistration(ctx)
	if err != nil || admin == nil {
		return nil, err
	}
	now := time.Now()
	if !admin.IsPasswordResetTokenExpired(*admin.PasswordResetToken, now) {
		return admin, nil
	}

	passwordResetToken := GenerateNewID()
	passwordResetTokenExpiration := now.Add(account.PasswordResetTokenTTL)
	admin.PasswordResetToken = &passwordResetToken
	admin.PasswordResetTokenExpiration = &passwordResetTokenExpiration
	if _, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(ctx, admin); err != nil {
		return nil, fmt.Errorf("error at update admin account: %w", err)
	}
	return admin, nil
}

// GetDevice はこのプロセスが動いているデバイス名を返します。
//
// 結果は1回だけ求めてキャッシュします。取得元の GetAllServerConfigs は
// SERVER_CONFIG への相関サブクエリを18本使う重いSQLで、毎回
// 約250行のSQL文字列を組み立てて PrepareContext している。
// これが認証付きAPI1本につき最低3回、/files/ の画像配信では1枚ごとに走っていた。
//
// 設定更新時は handle_update_server_configs がサーバを止めて
// GkillServerAPI ごと作り直すので、キャッシュの明示的な無効化は要らない。
//
// 以前は結果を g.device に代入していたが、直後に読むだけで他から参照されておらず、
// かつ全HTTPハンドラのgoroutineから排他無しで書かれていた(データ競合)。
func (g *GkillServerAPI) GetDevice() (string, error) {
	g.deviceOnce.Do(func() {
		g.device, g.deviceErr = g.findEnabledDevice()
	})
	return g.device, g.deviceErr
}

func (g *GkillServerAPI) findEnabledDevice() (string, error) {
	ctx := context.Background()
	serverConfigs, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		err = fmt.Errorf("error at get all server configs: %w", err)
		slog.Log(ctx, gkill_log.Debug, "error at get all server configs", "error", fmt.Sprintf("%q", err))
		return "", err
	}

	var device *string
	for _, serverConfig := range serverConfigs {
		if serverConfig.EnableThisDevice {
			if device != nil {
				err = fmt.Errorf("invalid status. enable device count is not 1")
				return "", err
			}
			device = &serverConfig.Device
		}
	}
	if device == nil {
		err = fmt.Errorf("invalid status. enable device count is not 1")
		return "", err
	}
	return *device, nil
}

func privateIPv4s() ([]net.IP, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	var ips []net.IP
	for _, iface := range ifaces {
		// down / loopback は除外
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			default:
				continue
			}

			ip4 := ip.To4()
			if ip4 == nil {
				continue // IPv4のみ
			}

			// 169.254.x.x (link-local) などは除外
			if ip4.IsLinkLocalUnicast() {
				continue
			}

			if isPrivateIPv4(ip4) {
				ips = append(ips, ip4)
			}
		}
	}
	return ips, nil
}

func isPrivateIPv4(ip net.IP) bool {
	// ip must be 4 bytes (To4済み想定)
	// RFC1918: 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16
	switch {
	case ip[0] == 10:
		return true
	case ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31:
		return true
	case ip[0] == 192 && ip[1] == 168:
		return true
	default:
		return false
	}
}

// withUserContentSecurityHeaders は、利用者のファイルをそのまま返す経路
// (/files/ と /zip_cache/) にセキュリティヘッダを付ける。
//
// これらの経路は取り込んだファイルやZIPの展開物を、拡張子から決めた
// Content-Type で同一オリジンから配信する。展開物に拡張子の許可リストは無いので、
// .html や .svg が含まれていればブラウザはそれをHTMLとして解釈する。
// セッションクッキーはクライアント側のJSが document.cookie で書いており
// HttpOnly を付けられないため、同一オリジンでスクリプトが動くと
// そのまま読み出せてしまう。
//
//   - nosniff: 拡張子から決めた Content-Type をブラウザが推測で上書きしないようにする（全拡張子）
//   - CSP sandbox: 拡張子で3通りに分ける（userContentSecurityPolicy）。
//     sandbox はドキュメントとして読み込まれたときにだけ働くので、
//     <img> や <video> のサブリソースとしての表示には影響しない。
//
// 判定は r.URL.Path の拡張子で行う。r.URL.Path はデコード済みなので
// %2Ehtml / %2Epdf のような表記もここで .html / .pdf に揃う。
func withUserContentSecurityHeaders(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if policy := userContentSecurityPolicy(r.URL.Path); policy != "" {
			w.Header().Set("Content-Security-Policy", policy)
		}
		next(w, r)
	}
}

// userContentHTMLSandboxPolicy は利用者の HTML に付ける CSP。
//
// allow-scripts で中のスクリプトを動かす（取り込んだ単一ファイルの 3D ビューアなどが
// sandbox だけだと真っ白になる）。allow-same-origin は**絶対に付けない** —— 付けないことで
// 文書は opaque origin になり、document.cookie・localStorage・IndexedDB は例外になる。
// Cookie は SameSite=Lax なので opaque origin からの fetch や POST にも付かない。
// 付けると gkill のオリジンでスクリプトが動き、セッションIDがそのまま読める（この sandbox を
// 張った理由そのもの）。allow-top-navigation / allow-popups-to-escape-sandbox / allow-forms も付けない。
//   - allow-downloads: ビューアの画像保存（<a download>）のため
//   - allow-modals: prompt() / alert() のため
//
// 却下案（別ポート・別ホストでの配信、常にダウンロード、SPA 内の iframe）は ADR-0711。
const userContentHTMLSandboxPolicy = "sandbox allow-scripts allow-downloads allow-modals"

// userContentSecurityPolicy は利用者ファイルの URL パスから付ける CSP を決める。空文字は付けない。
//
//   - .html / .htm / .xhtml: userContentHTMLSandboxPolicy（opaque origin でスクリプトだけ許す）
//   - .pdf: 付けない。sandbox 下のドキュメントは opaque origin になり、Chrome が内蔵PDFビューワを
//     無効化して表示ではなくダウンロードになってしまうため。.pdf は nosniff と組み合わせて Content-Type が
//     application/pdf に固定されるので、同一オリジンでスクリプトが動く経路にはならない
//     （中身がHTMLでもPDFのパース失敗になるだけ）
//   - それ以外（.svg を含む）: allow-scripts の無い sandbox。SVG は <img> で表示する画像でもあり、
//     文書として開いたときにスクリプトを動かす理由が無い
//
// MCP の file-link 配信（mcp/http_transport.go）は HTML も sandbox のままで、ここと意図して違う。
func userContentSecurityPolicy(urlPath string) string {
	switch path.Ext(strings.ToLower(urlPath)) {
	case ".pdf":
		return ""
	case ".html", ".htm", ".xhtml":
		return userContentHTMLSandboxPolicy
	default:
		return "sandbox"
	}
}

// resolveSelfAuthContext は wrapNoAuth で登録したハンドラが自前でやっている
// 「セッションID → アカウント → 端末 → リポジトリ」の3つの処理をまとめる。
//
// wrapAuth / wrapAuthRepos のミドルウェアと同じ処理が、認証を自前でやる
// ハンドラ側へ逐語コピーされていた（3度目の複製）。1つ直すと他が置き去りになる。
//
// 失敗したときは呼び出し側が応答へ積むための GkillError を返す。
// エラーコードは経路ごとに違うので、リポジトリ取得の失敗メッセージIDだけ引数で受ける。
func (g *GkillServerAPI) resolveSelfAuthContext(
	ctx context.Context,
	sessionID string,
	localeName string,
	reposFailureMessageID string,
) (userID string, device string, repositories *reps.GkillRepositories, gkillError *message.GkillError) {
	account, gkillError, err := g.getAccountFromSessionID(ctx, sessionID, localeName)
	if err != nil {
		return "", "", nil, gkillError
	}
	userID = account.UserID

	device, err = g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(ctx, gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		return "", "", nil, &message.GkillError{
			ErrorCode:    message.GetDeviceError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		}
	}

	repositories, err = g.GkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		slog.Log(ctx, gkill_log.Debug, "error at get repositories user id", "error", fmt.Sprintf("%q", err))
		return "", "", nil, &message.GkillError{
			ErrorCode:    message.RepositoriesGetError,
			ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: reposFailureMessageID}),
			Cause:        err,
		}
	}
	return userID, device, repositories, nil
}
