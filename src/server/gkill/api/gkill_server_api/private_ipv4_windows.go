//go:build windows

package gkill_server_api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"unsafe"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"golang.org/x/sys/windows"
)

// adapterBufferSize は、インタフェースの一覧を受け取る領域の最初の大きさ。足りないと一覧を作るところからやり直しになるので、大きめにする。
const adapterBufferSize = 64 * 1024

// activeInterfaceIPs は、標準ライブラリで集めたときと同じアドレスを、Windows への1回の問い合わせで返します。
//
// 標準ライブラリの Interface.Addrs は、呼ぶたびに全部のインタフェースの一覧を取り直します。1回に数十ミリ秒かかるので、
// 画面を開くたびに呼ばれる設定の取得では、その大半がこの待ち時間になっていました。
func activeInterfaceIPs() ([]net.IP, error) {
	ips, err := adapterIPs(adapterBufferSize)
	if err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at get adapters addresses. uses net.Interfaces", "error", fmt.Sprintf("%q", err))
		return standardActiveInterfaceIPs()
	}
	return ips, nil
}

func adapterIPs(bufferSize uint32) ([]net.IP, error) {
	// 何回かやり直しても足りなければあきらめる（一覧を取り直すあいだに増えることがある）
	for range 5 {
		// ポインタを含む構造体として読むので、uint64 の配列にして8バイト境界にそろえる
		buffer := make([]uint64, bufferSize/8+1)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		size := uint32(len(buffer) * 8)
		const flags = windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			bufferSize = size
			continue
		}
		if err == windows.ERROR_NO_DATA {
			return []net.IP{}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("error at GetAdaptersAddresses: %w", err)
		}

		return activeIPsOf(first), nil
	}
	return nil, fmt.Errorf("error at GetAdaptersAddresses: %w", windows.ERROR_BUFFER_OVERFLOW)
}

// activeIPsOf は、動いているインタフェース（ループバックを除く）のアドレスを、標準ライブラリと同じ並びで返します。
func activeIPsOf(first *windows.IpAdapterAddresses) []net.IP {
	ips := []net.IP{}
	for adapter := first; adapter != nil; adapter = adapter.Next {
		if adapter.OperStatus != windows.IfOperStatusUp || adapter.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		for address := adapter.FirstUnicastAddress; address != nil; address = address.Next {
			ips = appendIP(ips, address.Address)
		}
		for address := adapter.FirstAnycastAddress; address != nil; address = address.Next {
			ips = appendIP(ips, address.Address)
		}
	}
	return ips
}

func appendIP(ips []net.IP, address windows.SocketAddress) []net.IP {
	// IP は元の領域を指したまま返るのでコピーする
	if ip := address.IP(); ip != nil {
		return append(ips, append(net.IP{}, ip...))
	}
	return ips
}
