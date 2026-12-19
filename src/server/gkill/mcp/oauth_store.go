package mcp

// OAuth の認可コード・アクセストークン・リフレッシュトークン・動的クライアント登録の
// メモリ保管庫（旧 oauth-store.mjs）。エントリは TTL で期限切れになる。
// リフレッシュトークンとクライアント登録は JSON ファイルへ保存できる。
//
// ファイルの書式は Node 版と同じ（{"refreshTokens": {token: {value, expiresAt}}, "clients": {id: metadata}}、
// expiresAt はエポックミリ秒）。既存の状態ファイルをそのまま読めなければ、
// 稼働中の ChatGPT / claude.ai コネクタが全部再認可になる。

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// デフォルトの TTL。
const (
	TTLAuthorizationCode = 5 * time.Minute
	TTLAccessToken       = 60 * time.Minute
	TTLRefreshToken      = 30 * 24 * time.Hour
)

// randomBytes は乱数を読む関数（テストとゴールデンの再生では、毎回同じになる値の並びに差し替える）。
var randomBytes = func(n int) []byte {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return buf
}

// GenerateToken は推測できないランダムなトークン（64 桁の hex）を作る。
func GenerateToken() string {
	return hex.EncodeToString(randomBytes(32))
}

// OAuthStats は保管庫の件数（デバッグ用）。
type OAuthStats struct {
	Codes         int
	AccessTokens  int
	RefreshTokens int
	Clients       int
}

// OAuthStore は TTL 付きのメモリ保管庫。各エントリは {value, expiresAt}。
//
// 4つの表は挿入順を保つため *jsonobj.Object で持つ（Node の Map と同じ順序で保存される）。
type OAuthStore struct {
	mu            sync.Mutex
	codes         *jsonobj.Object
	accessTokens  *jsonobj.Object
	refreshTokens *jsonobj.Object
	clients       *jsonobj.Object
	persistPath   string
	log           *Logger
	stopCh        chan struct{}
}

// NewOAuthStore は保管庫を作る。persistPath が空ならメモリだけで動く。
func NewOAuthStore(persistPath string, log *Logger) *OAuthStore {
	return &OAuthStore{
		codes:         jsonobj.New(),
		accessTokens:  jsonobj.New(),
		refreshTokens: jsonobj.New(),
		clients:       jsonobj.New(),
		persistPath:   persistPath,
		log:           log,
	}
}

func epochMillis(t time.Time) int64 { return t.UnixMilli() }

func newEntry(value *jsonobj.Object, ttl time.Duration) *jsonobj.Object {
	return jsonobj.Obj("value", value, "expiresAt", epochMillis(timeNow().Add(ttl)))
}

func entryExpiresAt(entry *jsonobj.Object) int64 {
	f, ok := entry.Float("expiresAt")
	if !ok {
		return 0
	}
	return int64(f)
}

func entryValue(entry *jsonobj.Object) *jsonobj.Object {
	value, ok := entry.Object("value")
	if !ok {
		return nil
	}
	return value
}

// StartCleanup は期限切れの掃除を定期的に実行する（デフォルト 5 分）。
func (s *OAuthStore) StartCleanup(interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	s.StopCleanup()
	s.mu.Lock()
	stopCh := make(chan struct{})
	s.stopCh = stopCh
	s.mu.Unlock()
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.Sweep()
			case <-stopCh:
				return
			}
		}
	}()
}

// StopCleanup は定期掃除を止める。
func (s *OAuthStore) StopCleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopCh != nil {
		close(s.stopCh)
		s.stopCh = nil
	}
}

// --- Authorization Codes ---

// PutCode は認可コードをデフォルトの TTL で保存する。
func (s *OAuthStore) PutCode(code string, data *jsonobj.Object) {
	s.PutCodeWithTTL(code, data, TTLAuthorizationCode)
}

// PutCodeWithTTL は認可コードを TTL つきで保存する。
func (s *OAuthStore) PutCodeWithTTL(code string, data *jsonobj.Object, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes.Set(code, newEntry(data, ttl))
}

// GetAndDeleteCode は認可コードを取り出して消す（1回限り）。無いか期限切れなら false。
func (s *OAuthStore) GetAndDeleteCode(code string) (*jsonobj.Object, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.codes.Object(code)
	if !ok {
		return nil, false
	}
	s.codes.Delete(code)
	if epochMillis(timeNow()) > entryExpiresAt(entry) {
		return nil, false
	}
	return entryValue(entry), true
}

// CodesLen は保管中の認可コード数。
func (s *OAuthStore) CodesLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.codes.Len()
}

// --- Access Tokens ---

// PutAccessToken はアクセストークンをデフォルトの TTL で保存する。
func (s *OAuthStore) PutAccessToken(token string, data *jsonobj.Object) {
	s.PutAccessTokenWithTTL(token, data, TTLAccessToken)
}

// PutAccessTokenWithTTL はアクセストークンを TTL つきで保存する。
func (s *OAuthStore) PutAccessTokenWithTTL(token string, data *jsonobj.Object, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accessTokens.Set(token, newEntry(data, ttl))
}

// GetAccessToken はアクセストークンの中身。無いか期限切れなら false（期限切れは消す）。
func (s *OAuthStore) GetAccessToken(token string) (*jsonobj.Object, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.accessTokens.Object(token)
	if !ok {
		return nil, false
	}
	if epochMillis(timeNow()) > entryExpiresAt(entry) {
		s.accessTokens.Delete(token)
		return nil, false
	}
	return entryValue(entry), true
}

// HasAccessToken はトークンが（期限に関わらず）保管されているか。
func (s *OAuthStore) HasAccessToken(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accessTokens.Has(token)
}

// DeleteAccessToken はアクセストークンを消す。
func (s *OAuthStore) DeleteAccessToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accessTokens.Delete(token)
}

// --- Refresh Tokens ---

// PutRefreshToken はリフレッシュトークンをデフォルトの TTL で保存し、ファイルへ書く。
func (s *OAuthStore) PutRefreshToken(token string, data *jsonobj.Object) {
	s.PutRefreshTokenWithTTL(token, data, TTLRefreshToken)
}

// PutRefreshTokenWithTTL はリフレッシュトークンを TTL つきで保存し、ファイルへ書く。
func (s *OAuthStore) PutRefreshTokenWithTTL(token string, data *jsonobj.Object, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshTokens.Set(token, newEntry(data, ttl))
	s.saveLocked()
}

// GetRefreshToken はリフレッシュトークンの中身。無いか期限切れなら false（期限切れは消す）。
func (s *OAuthStore) GetRefreshToken(token string) (*jsonobj.Object, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.refreshTokens.Object(token)
	if !ok {
		return nil, false
	}
	if epochMillis(timeNow()) > entryExpiresAt(entry) {
		s.refreshTokens.Delete(token)
		return nil, false
	}
	return entryValue(entry), true
}

// DeleteRefreshToken はリフレッシュトークンを消し（回転時など）、ファイルへ書く。
func (s *OAuthStore) DeleteRefreshToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshTokens.Delete(token)
	s.saveLocked()
}

// RevokeGkillSession は、gkill のセッション sessionID にひも付くアクセストークンと更新トークンを全部消し、
// 更新トークンを消したときはファイルへ書く。消した数（アクセス・更新）を返す。
//
// gkill がそのセッションを拒否した（期限切れ・失効）ときに呼ぶ。更新トークンは使うたびに延びるが、
// 中のセッションは延びないので、残すと「更新は通るのに全ツールが失敗する」トークンが生き続け、
// クライアントは認可をやり直す理由を得られない（ADR-0639）。
func (s *OAuthStore) RevokeGkillSession(sessionID string) (int, int) {
	if sessionID == "" {
		return 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	revoke := func(table *jsonobj.Object) int {
		count := 0
		for _, token := range table.Keys() {
			entry, ok := table.Object(token)
			if !ok {
				continue
			}
			value := entryValue(entry)
			if value == nil {
				continue
			}
			if sid, _ := value.String("gkillSessionId"); sid == sessionID {
				table.Delete(token)
				count++
			}
		}
		return count
	}
	accessCount := revoke(s.accessTokens)
	refreshCount := revoke(s.refreshTokens)
	if refreshCount > 0 {
		s.saveLocked()
	}
	return accessCount, refreshCount
}

// --- Client Registrations ---

// PutClient は動的登録されたクライアントを保存し、ファイルへ書く。
func (s *OAuthStore) PutClient(clientID string, metadata *jsonobj.Object) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients.Set(clientID, metadata)
	s.saveLocked()
}

// MaxOAuthClients は動的登録（DCR）で持てるクライアントの数の上限。
// 登録は認証なしで誰でも呼べ、クライアントはファイルへ書かれて消えないので、上限が無いと
// 登録を繰り返すだけでファイルとメモリを際限なく膨らませられる。AI アプリは接続のたびに登録し直すことがあるので、
// 上限に達したら、生きているトークンを1つも持たない古いクライアントから消して空ける（ADR-0716）
const MaxOAuthClients = 500

// registerGracePeriod は、登録したばかりのクライアントを追い出さない時間。
// 登録してから利用者がログインし終わるまではトークンが1つも無いので、生きているトークンの有無だけで選ぶと、
// 認可の途中のクライアントが「使われていない」と見なされて消える。認可画面でログインするのに足りる長さにする
const registerGracePeriod = 10 * time.Minute

// isRecentlyRegistered はクライアントが registerGracePeriod の間に登録されたか。
func isRecentlyRegistered(metadata *jsonobj.Object) bool {
	if metadata == nil {
		return false
	}
	issuedAt, ok := metadata.Float("client_id_issued_at")
	return ok && timeNow().Sub(time.Unix(int64(issuedAt), 0)) < registerGracePeriod
}

// PutClientWithinLimit は PutClient と同じだが、クライアントの数を max に収める。
// 満杯なら、登録の古い順に、生きているアクセストークン・リフレッシュトークン・認可コードを1つも持たない
// クライアントを消してから入れる。登録したばかりのもの（registerGracePeriod）は消さない。消せるものが無ければ入れずに false を返す（いま使われている接続を外さない）。
func (s *OAuthStore) PutClientWithinLimit(clientID string, metadata *jsonobj.Object, max int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clients.Len() >= max {
		inUse := map[string]bool{}
		now := epochMillis(timeNow())
		for _, table := range []*jsonobj.Object{s.codes, s.accessTokens, s.refreshTokens} {
			for _, key := range table.Keys() {
				entry, ok := table.Object(key)
				if !ok || now > entryExpiresAt(entry) {
					continue
				}
				if value := entryValue(entry); value != nil {
					if id, ok := value.String("clientId"); ok {
						inUse[id] = true
					}
				}
			}
		}
		for _, existingID := range s.clients.Keys() {
			if s.clients.Len() < max {
				break
			}
			existing, _ := s.clients.Object(existingID)
			if !inUse[existingID] && !isRecentlyRegistered(existing) {
				s.clients.Delete(existingID)
			}
		}
		if s.clients.Len() >= max {
			return false
		}
	}
	s.clients.Set(clientID, metadata)
	s.saveLocked()
	return true
}

// GetClient は登録済みクライアントのメタデータ。無ければ false。
func (s *OAuthStore) GetClient(clientID string) (*jsonobj.Object, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	metadata, ok := s.clients.Object(clientID)
	if !ok || metadata == nil {
		return nil, false
	}
	return metadata, true
}

// --- Cleanup ---

// Sweep は codes / accessTokens / refreshTokens の期限切れを全部消す。
func (s *OAuthStore) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := epochMillis(timeNow())
	for _, table := range []*jsonobj.Object{s.codes, s.accessTokens, s.refreshTokens} {
		for _, key := range table.Keys() {
			entry, ok := table.Object(key)
			if ok && now > entryExpiresAt(entry) {
				table.Delete(key)
			}
		}
	}
}

// Stats は件数を返す（デバッグ用）。
func (s *OAuthStore) Stats() OAuthStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return OAuthStats{
		Codes:         s.codes.Len(),
		AccessTokens:  s.accessTokens.Len(),
		RefreshTokens: s.refreshTokens.Len(),
		Clients:       s.clients.Len(),
	}
}

// --- Persistence ---

// Load はリフレッシュトークンとクライアント登録をファイルから読む。
// ファイルが無い・内容が不正なときは、エラーにせず空から始める。期限切れのリフレッシュトークンは飛ばす。
func (s *OAuthStore) Load() {
	if s.persistPath == "" {
		return
	}
	raw, err := os.ReadFile(s.persistPath)
	if err != nil {
		return
	}
	parsed, err := jsonobj.Unmarshal(raw)
	if err != nil {
		return
	}
	data, ok := parsed.(*jsonobj.Object)
	if !ok || data == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := epochMillis(timeNow())
	if refreshTokens, ok := data.Object("refreshTokens"); ok {
		for _, token := range refreshTokens.Keys() {
			entry, ok := refreshTokens.Object(token)
			if !ok || entry == nil {
				continue
			}
			if entryExpiresAt(entry) > now {
				s.refreshTokens.Set(token, jsonobj.Obj("value", entry.Value("value"), "expiresAt", entry.Value("expiresAt")))
			}
		}
	}
	if clients, ok := data.Object("clients"); ok {
		for _, clientID := range clients.Keys() {
			s.clients.Set(clientID, clients.Value(clientID))
		}
	}
}

// saveLocked はリフレッシュトークンとクライアント登録をファイルへ書く。persistPath が空なら何もしない。
func (s *OAuthStore) saveLocked() {
	if s.persistPath == "" {
		return
	}
	data := jsonobj.Obj(
		"refreshTokens", s.refreshTokens,
		"clients", s.clients,
	)
	if err := s.writeStateFile(data); err != nil {
		// ここが失敗すると refresh token と DCR クライアントが失われ、次回は全部再認可になる。
		// stderr だけだと誰も見ない（サービス起動）ので、ログにも残す。
		s.log.Error("oauth_state_save_error", "error", err.Error())
		fmt.Fprintf(os.Stderr, "OAuth state save error: %s\n", err.Error())
	}
}

func (s *OAuthStore) writeStateFile(data *jsonobj.Object) error {
	if err := os.MkdirAll(filepath.Dir(s.persistPath), 0o755); err != nil {
		return err
	}
	// 一時ファイルへ 0600 で書いてから rename で本体を差し替える（同一ディレクトリなので途中の状態が見えない）。
	// そのまま上書きすると (1) デフォルト 0644 で30日有効の refresh token が他ローカルユーザから読める
	// (2) 書き込み途中でクラッシュすると JSON が不完全になり、次回 load が全 refresh token / DCR クライアントを
	// 捨てて再認可になる、の2点があった。mode 0600 は Windows では実質 no-op（ACL は親から継承）。
	tmpPath := s.persistPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(jsonobj.MarshalIndentString(data, "  ")), 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.persistPath)
}
