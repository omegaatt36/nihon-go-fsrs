package webapp

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies says how far to believe X-Forwarded-For, which any client can send.
// The zero value believes nothing and takes the peer's address.
type Proxies struct {
	// Trusted are the networks of the reverse proxies in front of the server.
	// The client is the last address in the header that is not one of them, so
	// it is right however many proxies are chained and whatever the client
	// wrote into the header itself.
	Trusted []netip.Prefix
	// TrustLast takes the last entry whoever sent it, which is right behind
	// exactly one proxy. It is ignored when Trusted is set.
	TrustLast bool
}

// ParseTrustedProxies reads a comma-separated list of addresses and networks,
// such as "10.1.0.0/16,192.0.2.7".
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var trusted []netip.Prefix
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			addr, addrErr := netip.ParseAddr(part)
			if addrErr != nil {
				return nil, fmt.Errorf("trusted proxy %q is neither an address nor a network", part)
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		trusted = append(trusted, prefix.Masked())
	}
	return trusted, nil
}

// client returns the address of whoever made the request; it is the zero Addr
// when the server cannot tell, as in tests without a peer.
func (p Proxies) client(r *http.Request) netip.Addr {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	client := peer.Addr().Unmap()
	if len(p.Trusted) == 0 && !p.TrustLast {
		return client
	}
	entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	if len(p.Trusted) == 0 {
		if last, ok := parseForwarded(entries[len(entries)-1]); ok {
			return last
		}
		return client
	}
	for i := len(entries) - 1; i >= 0 && p.trusts(client); i-- {
		next, ok := parseForwarded(entries[i])
		if !ok {
			break
		}
		client = next
	}
	return client
}

func (p Proxies) trusts(addr netip.Addr) bool {
	for _, prefix := range p.Trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parseForwarded(entry string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(entry))
	return addr.Unmap(), err == nil
}

// limiterKey names the client for rate limits. IPv6 clients share a limit per
// /64, the smallest block one of them typically controls.
func (p Proxies) limiterKey(r *http.Request) string {
	client := p.client(r)
	switch {
	case !client.IsValid():
		return r.RemoteAddr
	case client.Is6():
		return netip.PrefixFrom(client.WithZone(""), 64).Masked().String()
	default:
		return client.String()
	}
}
