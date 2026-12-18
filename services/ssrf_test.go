package services

import "testing"

func TestValidateExternalURL(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		allowHTTP    bool
		allowPrivate bool
		wantErr      bool
	}{
		{"https public", "https://s3.us-east-1.amazonaws.com", false, false, false},
		{"http disallowed", "http://s3.us-east-1.amazonaws.com", false, false, true},
		{"http allowed", "http://s3.us-east-1.amazonaws.com", true, false, false},
		{"file scheme rejected", "file:///etc/passwd", true, true, true},
		{"metadata IPv4 blocked", "http://169.254.169.254/latest/meta-data/", true, false, true},
		{"metadata hostname blocked", "https://metadata.google.internal/computeMetadata/v1/", false, false, true},
		{"loopback blocked", "http://127.0.0.1:9000", true, false, true},
		{"localhost blocked", "http://localhost:9000", true, false, true},
		{"rfc1918 10.x blocked", "https://10.0.0.5:8080", false, false, true},
		{"rfc1918 192.168.x blocked", "https://192.168.1.10", false, false, true},
		{"loopback allowed when private permitted", "http://127.0.0.1:9000", true, true, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateExternalURL(tc.url, tc.allowHTTP, tc.allowPrivate)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateExternalURL(%q) err = %v, wantErr = %v", tc.url, err, tc.wantErr)
			}
		})
	}
}

func TestValidateObjectStorePrefix(t *testing.T) {
	if err := ValidateObjectStorePrefix("s3://my-bucket/data/"); err != nil {
		t.Fatalf("expected s3:// to be valid: %v", err)
	}
	for _, bad := range []string{"/etc/passwd", "file:///etc/passwd", "http://169.254.169.254/latest", "https://example.com"} {
		if err := ValidateObjectStorePrefix(bad); err == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
}
