//go:build windows

package main

// signalProcess is not implemented on Windows: OriónF only ships the Linux
// pidfd path, and the API reports an honest unsupported state instead.
func signalProcess(pid int, startTicks uint64, signal signalNumber) error {
	return errProcessSignallingUnsupported
}
