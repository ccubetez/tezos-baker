package services

import "golang.org/x/sys/unix"

func peerMatches(fd, pid int) bool {
	peer, err := unix.GetsockoptInt(fd, unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	return err == nil && peer == pid
}
