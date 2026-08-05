//go:build !windows

package api

import (
	"context"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func lockStagingFile(ctx context.Context, file *os.File) error {
	for {
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return nil
		}
		if err != unix.EAGAIN && err != unix.EWOULDBLOCK {
			return err
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func unlockStagingFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_UN)
}
