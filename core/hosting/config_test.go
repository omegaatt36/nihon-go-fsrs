package hosting

import (
	"net/netip"
	"testing"
)

func TestSignIn(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{name: "nothing configured"},
		{name: "local account on the allowlist", config: Config{AllowedUserIDs: "5,6", LocalUserID: 5}},
		{name: "local account left off the allowlist", config: Config{AllowedUserIDs: "6", LocalUserID: 5}, wantErr: true},
		{name: "proxy that is not an address", config: Config{TrustedProxies: "proxy.example.com"}, wantErr: true},
		{name: "outside provider without a public address", config: Config{OIDCIssuer: "https://accounts.example.com", OIDCClientID: "id", OIDCClientSecret: "secret"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.config.signIn(); (err != nil) != tt.wantErr {
				t.Errorf("signIn() error = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}

func TestSignInUsesTheSettings(t *testing.T) {
	c := Config{
		AllowedUserIDs: "5", TrustedProxies: "10.0.0.0/8", TrustForwardedFor: true,
		OIDCIssuer: "https://accounts.example.com", OIDCClientID: "id", OIDCClientSecret: "secret", PublicURL: "https://english.example.com",
	}
	got, err := c.signIn()
	if err != nil {
		t.Fatal(err)
	}
	if !got.allowlist.IsAuthorized(5) || got.allowlist.IsAuthorized(6) {
		t.Errorf("allowlist lets in account 6 or keeps out account 5")
	}
	if len(got.proxies.Trusted) != 1 || got.proxies.Trusted[0] != netip.MustParsePrefix("10.0.0.0/8") || !got.proxies.TrustLast {
		t.Errorf("proxies = %+v, want 10.0.0.0/8 and the last forwarded address", got.proxies)
	}
	if got.external == nil {
		t.Error("the outside provider is off")
	}
}

func TestKeepLocal(t *testing.T) {
	for _, tt := range []struct {
		name   string
		config Config
		others []int64
		listen string
		ids    string
	}{
		{"no local account", Config{UIListen: ":7004"}, []int64{9}, ":7004", ""},
		{"loopback", Config{UIListen: "127.0.0.1:7004", LocalUserID: 7}, nil, "127.0.0.1:7004", "7"},
		{"IPv6 loopback", Config{UIListen: "[::1]:7004", LocalUserID: 7}, nil, "[::1]:7004", "7"},
		{"localhost", Config{UIListen: "localhost:7004", LocalUserID: 7}, []int64{9}, "127.0.0.1:7004", "7,9"},
		{"allowlist of its own", Config{UIListen: "127.0.0.1:7004", LocalUserID: 7, AllowedUserIDs: "7,8"}, []int64{9}, "127.0.0.1:7004", "7,8"},
		{"every address", Config{UIListen: ":7004", LocalUserID: 7}, nil, "", ""},
		{"public address", Config{UIListen: "0.0.0.0:7004", LocalUserID: 7}, nil, "", ""},
		{"no port", Config{UIListen: "127.0.0.1", LocalUserID: 7}, nil, "", ""},
		{"negative account", Config{UIListen: "127.0.0.1:7004", LocalUserID: -7}, nil, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.config
			err := c.KeepLocal(tt.others...)
			if (err != nil) != (tt.listen == "") {
				t.Fatalf("KeepLocal() = %v, want an address %q", err, tt.listen)
			}
			if err == nil && (c.UIListen != tt.listen || c.AllowedUserIDs != tt.ids) {
				t.Errorf("listens on %q for accounts %q, want %q for %q", c.UIListen, c.AllowedUserIDs, tt.listen, tt.ids)
			}
		})
	}
}
