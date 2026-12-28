// Package publicnet makes HTTP requests to addresses that someone else chose, without
// letting them reach into the server's own network.
package publicnet

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 3 * time.Second, Control: publicAddressOnly}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 3 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// why: 100.64.0.0/10 is RFC 6598 carrier-grade NAT, which overlay networks such as Tailscale use for private hosts
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

func publicAddressOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	addr := ap.Addr().Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || sharedAddressSpace.Contains(addr) {
		return fmt.Errorf("refusing to connect to non-public address %s", addr)
	}
	return nil
}
