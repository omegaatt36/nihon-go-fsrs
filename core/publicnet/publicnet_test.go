package publicnet

import "testing"

func TestPublicAddressOnly(t *testing.T) {
	for addr, ok := range map[string]bool{
		"93.184.216.34:443":  true,
		"127.0.0.1:443":      false,
		"10.0.0.5:443":       false,
		"192.168.1.1:443":    false,
		"169.254.169.254:80": false,
		"100.100.1.1:443":    false,
		"[::1]:443":          false,
		"[fd00::1]:443":      false,
		"[2606:4700::1]:443": true,
	} {
		if err := publicAddressOnly("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("publicAddressOnly(%s) = %v, want ok %v", addr, err, ok)
		}
	}
}
