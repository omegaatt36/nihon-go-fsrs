package hosting

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
)

func TestSignInAccount(t *testing.T) {
	tests := []struct {
		name       string
		requested  int64
		configured []int64
		allowlist  string
		learners   []int64
		want       int64
		wantErr    bool
	}{
		{name: "new server", want: firstUserID},
		{name: "requested account wins", requested: 7, configured: []int64{42, 0}, want: 7},
		{name: "requested account not allowed", requested: 7, allowlist: "42", wantErr: true},
		{name: "guest accounts are refused", requested: -7, wantErr: true},
		{name: "admin", configured: []int64{42, 5}, allowlist: "42,43", want: 42},
		{name: "local account", configured: []int64{0, 5}, learners: []int64{5, 6}, want: 5},
		{name: "only allowed account", allowlist: "42", learners: []int64{7}, want: 42},
		{name: "only learner", learners: []int64{9}, want: 9},
		{name: "several allowed accounts", allowlist: "42,43", wantErr: true},
		{name: "several learners", learners: []int64{7, 9}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowlist := webapp.NewAllowlist(tt.allowlist)
			got, err := signInAccount(tt.requested, tt.configured, allowlist, allowlist.IsAuthorized, tt.learners)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("signInAccount = %d, %v, want %d, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
