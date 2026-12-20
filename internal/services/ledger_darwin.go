package services

import "golang.org/x/sys/unix"

func publishLedger(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
