package services

import (
	"path/filepath"
	"testing"
)

func TestIsPathWithinDirWindowsEdgeCases(t *testing.T) {
	cases := []struct {
		name   string
		target string
		dir    string
		want   bool
	}{
		{
			name:   "drive root allows nested file",
			target: `C:\Data\sales.parquet`,
			dir:    `C:\`,
			want:   true,
		},
		{
			name:   "drive root allows itself",
			target: `C:\`,
			dir:    `C:\`,
			want:   true,
		},
		{
			name:   "case-insensitive drive and path match",
			target: `c:\DATA\SubDir\orders.csv`,
			dir:    `C:\Data`,
			want:   true,
		},
		{
			name:   "forward slashes normalized on windows",
			target: `C:/Data/orders.parquet`,
			dir:    `C:\Data`,
			want:   true,
		},
		{
			name:   "sibling prefix rejected",
			target: `C:\Data2\orders.parquet`,
			dir:    `C:\Data`,
			want:   false,
		},
		{
			name:   "different drive rejected",
			target: `D:\Data\orders.parquet`,
			dir:    `C:\`,
			want:   false,
		},
		{
			name:   "dot-dot traversal rejected",
			target: `C:\Data\..\Secret\keys.csv`,
			dir:    `C:\Data`,
			want:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPathWithinDirForOS(tc.target, tc.dir, true); got != tc.want {
				t.Fatalf("isPathWithinDirForOS(%q, %q, true) = %v, want %v", tc.target, tc.dir, got, tc.want)
			}
		})
	}
}

func TestSecurityPolicyIsLocalPathAllowedUnixAndGlobs(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()

	policy := SecurityPolicy{AllowedDirs: []string{base}}
	if !policy.IsLocalPathAllowed(filepath.Join(base, "nested", "*.parquet")) {
		t.Fatalf("expected glob under allowed dir to be permitted")
	}
	if policy.IsLocalPathAllowed(filepath.Join(other, "secret.parquet")) {
		t.Fatalf("expected path outside allowed dir to be rejected")
	}
	if policy.IsLocalPathAllowed(filepath.Join(base, "..", filepath.Base(other), "secret.parquet")) {
		t.Fatalf("expected traversal outside allowed dir to be rejected")
	}
	if !isPathWithinDirForOS("/data/sales.parquet", "/", false) {
		t.Fatalf("expected unix root '/' to allow nested path")
	}
}
