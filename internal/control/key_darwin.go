package control

import "golang.org/x/sys/unix"

func publishKey(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
