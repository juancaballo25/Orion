//go:build linux

package main

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// signalProcess sends a signal through a pidfd so the target PID cannot be
// reused between the identity check and the signal delivery.
func signalProcess(pid int, startTicks uint64, signal signalNumber) error {
	if pid <= 1 || pid == os.Getpid() || startTicks == 0 {
		return errProcessCritical
	}
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return translateSignalError(err)
	}
	defer unix.Close(fd)
	stat, uid, _, _, err := readProcIdentity(pid)
	if err != nil {
		return errProcessNotFound
	}
	if stat.PID != pid || stat.StartTicks != startTicks {
		return errProcessChanged
	}
	if criticalProcess(pid, uid, stat.Name, stat.State) {
		return errProcessCritical
	}
	if uid != uint64(os.Getuid()) {
		return errProcessOwner
	}
	return translateSignalError(unix.PidfdSendSignal(fd, unix.Signal(signal), nil, 0))
}

func translateSignalError(err error) error {
	switch {
	case errors.Is(err, syscall.ESRCH):
		return errProcessNotFound
	case errors.Is(err, syscall.EPERM):
		return errProcessOwner
	case errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EOPNOTSUPP):
		return errProcessSignallingUnsupported
	default:
		return err
	}
}
