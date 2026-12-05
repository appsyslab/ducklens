//go:build !unix

package duckengine

// availableDiskBytes returns 0 on non-Unix platforms where syscall.Statfs is unavailable.
func availableDiskBytes(_ string) (int64, error) {
	return 0, nil
}
