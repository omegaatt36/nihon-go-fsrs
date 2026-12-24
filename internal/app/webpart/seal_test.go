package webpart

import "testing"

func TestSealerOpensOnlyItsOwnTokens(t *testing.T) {
	s := NewSealer("exam")
	token, err := s.Seal("secret")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if !s.Open(token, &got) || got != "secret" {
		t.Fatalf("Open = %q, want what was sealed", got)
	}
	changed := []byte(token)
	changed[len(changed)/2] ^= 1
	// The same key under another purpose must not open it either.
	repurposed := &Sealer{key: s.key, purpose: []byte("explain")}
	tests := []struct {
		name   string
		sealer *Sealer
		token  string
	}{
		{"empty", s, ""},
		{"not a token", s, "not-a-token"},
		{"changed", s, string(changed)},
		{"another start", NewSealer("exam"), token},
		{"another purpose", repurposed, token},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var v string
			if tt.sealer.Open(tt.token, &v) {
				t.Errorf("Open accepted the token as %q", v)
			}
		})
	}
}
