package webapp

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies says which reverse proxies may name a visitor's address.
type Proxies struct {
	Trusted []netip.Prefix
	// TrustLast believes the last X-Forwarded-For entry when Trusted is empty.
	TrustLast bool
}

// ParseTrustedProxies reads addresses and networks separated by commas.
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
