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
			if _, err := tt.config.SignIn(); (err != nil) != tt.wantErr {
				t.Errorf("SignIn() error = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}

func TestSignInUsesTheSettings(t *testing.T) {
	c := Config{
		AllowedUserIDs: "5", TrustedProxies: "10.0.0.0/8", TrustForwardedFor: true,
		OIDCIssuer: "https://accounts.example.com", OIDCClientID: "id", OIDCClientSecret: "secret", PublicURL: "https://english.example.com",
	}
	got, err := c.SignIn()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Allowlist.IsAuthorized(5) || got.Allowlist.IsAuthorized(6) {
		t.Errorf("allowlist lets in account 6 or keeps out account 5")
	}
	if len(got.Proxies.Trusted) != 1 || got.Proxies.Trusted[0] != netip.MustParsePrefix("10.0.0.0/8") || !got.Proxies.TrustLast {
		t.Errorf("proxies = %+v, want 10.0.0.0/8 and the last forwarded address", got.Proxies)
	}
	if got.External == nil {
		t.Error("the outside provider is off")
	}
}
