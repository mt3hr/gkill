package common

import "testing"

// pprof には認証が無く、ヒープの中身（セッション ID・記録の本文）を出すので、
// GKILL_PPROF_ADDR はループバックのときだけ待ち受ける（ADR-0716）。
func TestPprofReachableOnlyLocally(t *testing.T) {
	cases := []struct {
		address string
		want    bool
	}{
		{"localhost:6060", true},
		{"127.0.0.1:6060", true},
		{"[::1]:6060", true},
		{":6060", false},
		{"0.0.0.0:6060", false},
		{"[::]:6060", false},
		{"192.168.1.10:6060", false},
		{"example.com:6060", false},
	}
	for _, c := range cases {
		if got := pprofReachableOnlyLocally(c.address); got != c.want {
			t.Errorf("pprofReachableOnlyLocally(%q) = %v, want %v", c.address, got, c.want)
		}
	}
}
