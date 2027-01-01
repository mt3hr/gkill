//go:build windows

package gkill_server_api

import (
	"net"
	"slices"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 動いていないインタフェースとループバックのアドレスは使わない（この PC のつなぎ方に左右されないよう、一覧を自分で作る）。
func TestActiveIPsOf(t *testing.T) {
	socketAddressOf := func(ip4 [4]byte) windows.SocketAddress {
		raw := &windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: ip4}
		return windows.SocketAddress{Sockaddr: (*syscall.RawSockaddrAny)(unsafe.Pointer(raw)), SockaddrLength: int32(unsafe.Sizeof(*raw))}
	}
	adapterOf := func(status uint32, ifType uint32, number byte, next *windows.IpAdapterAddresses) *windows.IpAdapterAddresses {
		second := &windows.IpAdapterUnicastAddress{Address: socketAddressOf([4]byte{192, 168, number, 2})}
		return &windows.IpAdapterAddresses{
			Next: next, OperStatus: status, IfType: ifType,
			FirstUnicastAddress: &windows.IpAdapterUnicastAddress{Address: socketAddressOf([4]byte{192, 168, number, 1}), Next: second},
			FirstAnycastAddress: &windows.IpAdapterAnycastAddress{Address: socketAddressOf([4]byte{192, 168, number, 3})},
		}
	}
	adapters := adapterOf(windows.IfOperStatusUp, windows.IF_TYPE_IEEE80211, 4, nil)
	adapters = adapterOf(windows.IfOperStatusUp, windows.IF_TYPE_ETHERNET_CSMACD, 3, adapters)
	adapters = adapterOf(windows.IfOperStatusUp, windows.IF_TYPE_SOFTWARE_LOOPBACK, 2, adapters)
	adapters = adapterOf(windows.IfOperStatusDown, windows.IF_TYPE_ETHERNET_CSMACD, 1, adapters)

	got := []string{}
	for _, ip := range activeIPsOf(adapters) {
		got = append(got, ip.String())
	}
	if want := []string{"192.168.3.1", "192.168.3.2", "192.168.3.3", "192.168.4.1", "192.168.4.2", "192.168.4.3"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := activeIPsOf(nil); len(got) != 0 {
		t.Errorf("インタフェースが1つも無い: got %v", got)
	}
}

// 受け取る領域が足りないときは、足りる大きさで取り直す。
func TestAdapterIPs_RetriesWithLargerBuffer(t *testing.T) {
	small, err := adapterIPs(8)
	if err != nil {
		t.Fatalf("adapterIPs(8): %v", err)
	}
	large, err := adapterIPs(adapterBufferSize)
	if err != nil {
		t.Fatalf("adapterIPs(%d): %v", adapterBufferSize, err)
	}
	if !slices.EqualFunc(small, large, net.IP.Equal) {
		t.Errorf("領域の大きさで結果が違う（%d個と%d個）", len(small), len(large))
	}
}
