//go:build linux

package main

import "syscall"

// diskUsage reports the total and user-available bytes of a mounted filesystem.
func diskUsage(mountpoint string) (total, available uint64, ok bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(mountpoint, &stat); err != nil {
		return 0, 0, false
	}
	total = stat.Blocks * uint64(stat.Bsize)
	if total == 0 {
		return 0, 0, false
	}
	available = stat.Bavail * uint64(stat.Bsize)
	if available > total {
		available = total
	}
	return total, available, true
}
