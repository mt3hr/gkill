package gkill_server_api

import (
	"net"
)

// privateIPv4s は、この PC の LAN のアドレス（プライベート IPv4）を返します。共有のリンクに使います。
func privateIPv4s() ([]net.IP, error) {
	ips, err := activeInterfaceIPs()
	if err != nil {
		return nil, err
	}
	return onlyPrivateIPv4(ips), nil
}

// standardActiveInterfaceIPs は、動いているネットワークインタフェース（ループバックを除く）のアドレスを、標準ライブラリだけで集めます。
//
// Windows では、インタフェースの数だけ全部の一覧を取り直すので遅く、うまく取れないときにだけ使います（private_ipv4_windows.go）。
func standardActiveInterfaceIPs() ([]net.IP, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	ips := []net.IP{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				ips = append(ips, v.IP)
			case *net.IPAddr:
				ips = append(ips, v.IP)
			}
		}
	}
	return ips, nil
}

// onlyPrivateIPv4 は、プライベート IPv4 だけを、並びを変えずに返します。
func onlyPrivateIPv4(ips []net.IP) []net.IP {
	privates := []net.IP{}
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil && isPrivateIPv4(ip4) {
			privates = append(privates, ip4)
		}
	}
	return privates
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
