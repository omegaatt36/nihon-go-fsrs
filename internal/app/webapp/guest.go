package webapp

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
)

func GuestMintUserID() (int64, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("guest: mint user id: %w", err)
	}
	b[0] &^= 0x80
	u := binary.BigEndian.Uint32(b[:])
	return -int64(u) - 1, nil
}
