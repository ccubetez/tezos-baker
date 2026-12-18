package services

import "golang.org/x/sys/unix"

func peerMatches(fd, pid int) bool {
	u, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	return err == nil && int(u.Pid) == pid && int(u.Uid) == unix.Geteuid()
}
