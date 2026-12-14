package webapp

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
)

// GuestMintUserID samples a random int64 in the closed range [-2147483648, -1].
// The value is always strictly negative and cannot collide with a Telegram user_id.
func GuestMintUserID() (int64, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("guest: mint user id: %w", err)
	}
	// b[0] holds the sign bit; clearing it bounds the value to [0, 2^31-1].
	b[0] &^= 0x80
	u := binary.BigEndian.Uint32(b[:])
	return -int64(u) - 1, nil
}
