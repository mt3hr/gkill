package mcp

import "context"

// forwardedForKey は「この要求は外から来たものを MCP が gkill へ中継している」ことを ctx に載せるキー。
type forwardedForKey struct{}

// WithForwardedFor は、中継元の接続元アドレスを ctx に載せる。GkillClient.Post はこれを見て
// gkill への要求に X-Forwarded-For を付ける。
//
// MCP の HTTP OAuth は、外へ開いたログイン画面で受けた資格情報を 127.0.0.1 から gkill の /api/login へ中継する。
// gkill は「同じ PC からならパスワード不要」（ADR-0715）を、ループバックかつ転送ヘッダの無い要求にしか許さないので、
// 転送ヘッダを付けておけば、中継された要求が同じ PC からの要求に見えることは無い
// （ブラウザの Sec-Fetch-Site も付かないので元々通らないが、二重に塞ぐ）。
func WithForwardedFor(ctx context.Context, remoteAddr string) context.Context {
	if remoteAddr == "" {
		remoteAddr = "unknown"
	}
	return context.WithValue(ctx, forwardedForKey{}, remoteAddr)
}

// forwardedForFrom は WithForwardedFor で載せた中継元を返す。載っていなければ空文字列。
func forwardedForFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	value, _ := ctx.Value(forwardedForKey{}).(string)
	return value
}
