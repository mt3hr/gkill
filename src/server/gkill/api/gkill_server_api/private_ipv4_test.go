package gkill_server_api

import (
	"net"
	"slices"
	"testing"
)

// 外の人へ渡すリンクになるので、外へつながるアドレスやループバックを混ぜない。
func TestOnlyPrivateIPv4(t *testing.T) {
	ips := []net.IP{}
	for _, text := range []string{
		"127.0.0.1", "192.168.0.10", "192.167.0.1", "192.169.0.1", "169.254.1.1", "::1", "fe80::1", "fd00::1",
		"172.15.0.1", "172.16.0.1", "172.31.255.255", "172.32.0.1", "10.0.0.1", "11.0.0.1", "203.0.113.1", "::ffff:10.1.2.3",
	} {
		ips = append(ips, net.ParseIP(text))
	}
	got := []string{}
	for _, ip := range onlyPrivateIPv4(ips) {
		got = append(got, ip.String())
	}
	if want := []string{"192.168.0.10", "172.16.0.1", "172.31.255.255", "10.0.0.1", "10.1.2.3"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v（並びも元のまま）", got, want)
	}
}

// 画面に出すのは先頭の1つなので、標準ライブラリで集めたときと並びまで同じにする。
func TestPrivateIPv4s_SameAsStandardLibrary(t *testing.T) {
	// 比べるあいだにつなぎ方が変わることがあるので、何回か試す
	got, want := []net.IP{}, []net.IP{}
	for range 3 {
		ips, err := standardActiveInterfaceIPs()
		if err != nil {
			t.Fatalf("standardActiveInterfaceIPs: %v", err)
		}
		want = onlyPrivateIPv4(ips)
		if got, err = privateIPv4s(); err != nil {
			t.Fatalf("privateIPv4s: %v", err)
		}
		if slices.EqualFunc(got, want, net.IP.Equal) {
			return
		}
	}
	t.Errorf("標準ライブラリで集めたときと違う（%d個と%d個）", len(got), len(want))
}

func BenchmarkPrivateIPv4s(b *testing.B) {
	b.Run("standard", func(b *testing.B) {
		for b.Loop() {
			if _, err := standardActiveInterfaceIPs(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("gkill", func(b *testing.B) {
		for b.Loop() {
			if _, err := privateIPv4s(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
