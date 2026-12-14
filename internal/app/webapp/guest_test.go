package webapp

import (
	"testing"
)

// Strictly negative IDs keep guests clear of positive Telegram user_ids.
// 1000 samples is a range check, not a distribution test.
func TestGuestMintUserIDRangeAndNegativity(t *testing.T) {
	t.Helper()
	const (
		lo int64 = -2147483648
		hi int64 = -1
	)
	const samples = 1000
	for i := range samples {
		got, err := GuestMintUserID()
		if err != nil {
			t.Fatalf("sample %d: GuestMintUserID returned error: %v", i, err)
		}
		if got >= 0 {
			t.Fatalf("sample %d: GuestMintUserID = %d, want strictly negative", i, got)
		}
		if got < lo || got > hi {
			t.Fatalf("sample %d: GuestMintUserID = %d, want in [%d, %d]", i, got, lo, hi)
		}
	}
}
