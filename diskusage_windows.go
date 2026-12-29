//go:build windows

package main

// diskUsage is not implemented on Windows; the UI shows disks as unavailable.
func diskUsage(mountpoint string) (total, available uint64, ok bool) {
	return 0, 0, false
}
