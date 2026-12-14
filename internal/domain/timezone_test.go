package domain

import "testing"

func TestParseTimezone(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"iana region", "Asia/Taipei", false},
		{"half-hour zone", "Asia/Kolkata", false},
		{"dst zone", "America/New_York", false},
		{"utc", "UTC", false},
		{"empty would silently become UTC", "", true},
		{"Local would silently become the server zone", "Local", true},
		{"fixed offset text", "+8", true},
		{"unknown", "Mars/Olympus", true},
		{"path traversal", "../../etc/passwd", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := ParseTimezone(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseTimezone(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if err == nil && loc.String() != tt.in {
				t.Errorf("ParseTimezone(%q) = %q", tt.in, loc)
			}
		})
	}
}
