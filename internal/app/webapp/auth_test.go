package webapp

import "testing"

// An unset allowlist means no limit: it must admit everyone, not lock
// everyone out.
func TestAllowlistEmptyIsUnrestricted(t *testing.T) {
	cases := []string{"", "   "}
	for _, raw := range cases {
		a := NewAllowlist(raw)
		if !a.Unrestricted() {
			t.Errorf("NewAllowlist(%q).Unrestricted() = false, want true", raw)
		}
		for _, id := range []int64{0, 1, 12345, -1} {
			if !a.IsAuthorized(id) {
				t.Errorf("NewAllowlist(%q).IsAuthorized(%d) = false, want true", raw, id)
			}
		}
	}
}

func TestAllowlistConfiguredRestrictsToListedIDs(t *testing.T) {
	a := NewAllowlist("111, 222,333")
	if a.Unrestricted() {
		t.Error("NewAllowlist with IDs: Unrestricted() = true, want false")
	}
	for _, id := range []int64{111, 222, 333} {
		if !a.IsAuthorized(id) {
			t.Errorf("IsAuthorized(%d) = false, want true", id)
		}
	}
	if a.IsAuthorized(444) {
		t.Error("IsAuthorized(444) = true, want false")
	}
}

// Fail closed: an entirely malformed list denies everyone instead of falling
// back to unrestricted.
func TestAllowlistMalformedEntriesSkippedNotUnrestricted(t *testing.T) {
	a := NewAllowlist("abc, def")
	if a.Unrestricted() {
		t.Error("NewAllowlist(\"abc, def\").Unrestricted() = true, want false")
	}
	if a.IsAuthorized(123) {
		t.Error("IsAuthorized(123) = true, want false")
	}
}

func TestAllowlistNilIsNotAuthorized(t *testing.T) {
	var a *Allowlist
	if a.IsAuthorized(1) {
		t.Error("nil Allowlist.IsAuthorized = true, want false")
	}
	if a.Unrestricted() {
		t.Error("nil Allowlist.Unrestricted() = true, want false")
	}
}
