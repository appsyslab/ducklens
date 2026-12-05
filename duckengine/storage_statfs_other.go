//go:build !unix && !windows

package duckengine

// availableDiskBytes returns 0 on platforms without Unix Statfs or Windows GetDiskFreeSpaceExW.
func availableDiskBytes(_ string) (int64, error) {
	return 0, nil
}
