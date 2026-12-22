package gkill_server_api

// 自己署名の証明書（selfSignedCertTemplate）の検査。
//
// 証明書は CA のフラグ付きで作る（Android が CA でない証明書を入れられないため）。そのまま信頼済みのルートに入れると、
// 鍵が漏れたときにどのサイトの証明書でも作れてしまう。名前の制約で、この PC から開く名前だけに限ったことを確かめる。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"math/big"
	"net"
	"testing"
	"time"
)

func newTestSelfSignedCA(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	notBefore := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	template := selfSignedCertTemplate(big.NewInt(1), notBefore, notBefore.Add(365*24*time.Hour), x509.KeyUsageDigitalSignature, true)
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func TestSelfSignedCertCoversOnlyLocalNames(t *testing.T) {
	ca, _ := newTestSelfSignedCA(t)
	if !ca.IsCA {
		t.Error("CA のフラグが無い（Android に CA 証明書として入れられない）")
	}
	if !ca.PermittedDNSDomainsCritical {
		t.Error("名前の制約が critical でない（制約を読まない検証で無視される）")
	}
	if len(ca.DNSNames) != 1 || ca.DNSNames[0] != "localhost" {
		t.Errorf("DNSNames = %v, want [localhost]", ca.DNSNames)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	for _, name := range []string{"localhost", "127.0.0.1", "::1"} {
		if _, err := ca.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, CurrentTime: ca.NotBefore.Add(time.Hour)}); err != nil {
			t.Errorf("%s で検証できない: %v", name, err)
		}
	}
}

// 鍵が漏れて、ほかのサイトや LAN のアドレスの証明書を作られても、この証明書を信頼した端末では通らない。
// （名前の制約の決まりで sub.localhost のような localhost の下の名前は通るが、ブラウザはそれも必ずこの PC へ向ける）
func TestSelfSignedCertKeyCannotSignOtherNames(t *testing.T) {
	ca, caKey := newTestSelfSignedCA(t)
	roots := x509.NewCertPool()
	roots.AddCert(ca)

	cases := []struct {
		name string
		leaf x509.Certificate
	}{
		{"example.com", x509.Certificate{DNSNames: []string{"example.com"}}},
		{"localhost.example.com", x509.Certificate{DNSNames: []string{"localhost.example.com"}}},
		{"192.0.2.10", x509.Certificate{IPAddresses: []net.IP{net.ParseIP("192.0.2.10").To4()}}},
	}
	for _, c := range cases {
		leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := c.leaf
		leaf.SerialNumber = big.NewInt(2)
		leaf.NotBefore = ca.NotBefore
		leaf.NotAfter = ca.NotAfter
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		der, err := x509.CreateCertificate(rand.Reader, &leaf, ca, &leafKey.PublicKey, caKey)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parsed.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: ca.NotBefore.Add(time.Hour)}); err == nil {
			t.Errorf("%s: 漏れた鍵で作った証明書が信頼された（名前の制約が効いていない）", c.name)
		}
	}
}
