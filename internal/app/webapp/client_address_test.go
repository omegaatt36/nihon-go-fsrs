package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientAddress(t *testing.T) {
	const chain = "10.1.0.0/16, 192.0.2.0/24,2001:db8:c::/48"
	tests := []struct {
		name      string
		remote    string
		forwarded []string
		trusted   string
		trustLast bool
		want      string
		wantKey   string
	}{
		{name: "direct peer", remote: "203.0.113.9:5000", want: "203.0.113.9"},
		{name: "header ignored without a proxy", remote: "203.0.113.9:5000", forwarded: []string{"198.51.100.1"}, want: "203.0.113.9"},
		{name: "last entry behind one proxy", remote: "10.0.0.1:5000", forwarded: []string{"6.6.6.6, 198.51.100.7"}, trustLast: true, want: "198.51.100.7"},
		{name: "last entry over several header lines", remote: "10.0.0.1:5000", forwarded: []string{"6.6.6.6", "198.51.100.7"}, trustLast: true, want: "198.51.100.7"},
		{name: "last entry is garbage", remote: "10.0.0.1:5000", forwarded: []string{"nonsense"}, trustLast: true, want: "10.0.0.1"},
		{name: "last entry without a header", remote: "10.0.0.1:5000", trustLast: true, want: "10.0.0.1"},
		{name: "ipv6 shares a limit per /64", remote: "[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:5000", want: "2001:db8:1:2:aaaa:bbbb:cccc:dddd", wantKey: "2001:db8:1:2::/64"},
		{name: "ipv4-mapped ipv6 is a plain ipv4", remote: "[::ffff:203.0.113.9]:5000", want: "203.0.113.9"},

		{name: "client behind a CDN and an ingress", remote: "10.1.0.5:5000", forwarded: []string{"198.51.100.7, 192.0.2.10"}, trusted: chain, want: "198.51.100.7"},
		{name: "client writes entries of its own", remote: "10.1.0.5:5000", forwarded: []string{"6.6.6.6, 10.1.0.9, 198.51.100.7, 192.0.2.10"}, trusted: chain, want: "198.51.100.7"},
		{name: "client reaches the ingress past the CDN", remote: "10.1.0.5:5000", forwarded: []string{"198.51.100.7"}, trusted: chain, want: "198.51.100.7"},
		{name: "client reaches the server past every proxy", remote: "203.0.113.9:5000", forwarded: []string{"6.6.6.6"}, trusted: chain, want: "203.0.113.9"},
		{name: "ipv6 proxy", remote: "10.1.0.5:5000", forwarded: []string{"2001:db8:1:2::9, 2001:db8:c::1"}, trusted: chain, want: "2001:db8:1:2::9", wantKey: "2001:db8:1:2::/64"},
		{name: "garbage stops at the last proxy that can be believed", remote: "10.1.0.5:5000", forwarded: []string{"198.51.100.7, nonsense, 192.0.2.10"}, trusted: chain, want: "192.0.2.10"},
		{name: "request from a proxy itself", remote: "10.1.0.5:5000", trusted: chain, want: "10.1.0.5"},
		{name: "networks win over the last entry", remote: "10.1.0.5:5000", forwarded: []string{"198.51.100.7, 192.0.2.10"}, trusted: chain, trustLast: true, want: "198.51.100.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trusted, err := ParseTrustedProxies(tt.trusted)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/ui/api/auth", nil)
			req.RemoteAddr = tt.remote
			for _, v := range tt.forwarded {
				req.Header.Add("X-Forwarded-For", v)
			}
			proxies := Proxies{Trusted: trusted, TrustLast: tt.trustLast}
			if got := proxies.client(req).String(); got != tt.want {
				t.Errorf("client = %q, want %q", got, tt.want)
			}
			wantKey := tt.wantKey
			if wantKey == "" {
				wantKey = tt.want
			}
			if got := proxies.limiterKey(req); got != wantKey {
				t.Errorf("limiterKey = %q, want %q", got, wantKey)
			}
		})
	}
}

func TestParseTrustedProxies(t *testing.T) {
	got, err := ParseTrustedProxies(" 10.0.0.0/8, 192.0.2.7,, 2001:db8::1 ")
	if err != nil || len(got) != 3 || got[1].String() != "192.0.2.7/32" || got[2].String() != "2001:db8::1/128" {
		t.Errorf("ParseTrustedProxies = %v, %v", got, err)
	}
	for _, raw := range []string{"traefik", "10.0.0.0/99", "10.0.0.0/8 192.0.2.7"} {
		if got, err := ParseTrustedProxies(raw); err == nil {
			t.Errorf("ParseTrustedProxies(%q) = %v, want an error", raw, got)
		}
	}
}
