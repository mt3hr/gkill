//go:build !windows

package gkill_server_api

import "net"

func activeInterfaceIPs() ([]net.IP, error) {
	return standardActiveInterfaceIPs()
}
