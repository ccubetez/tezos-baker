package install

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// В Linux загружается сам файл. Для macOS зафиксированы размер и SHA-256
// octez-signer-26.0/bin/octez-signer из проверенных архивов Tzinit в pins.go.
func signerPin(platform string) pin {
	switch platform {
	case "linux/amd64", "linux/arm64":
		return binaries[platform]["octez-signer"]
	case "darwin/amd64":
		return pin{size: 50430928, sha: "93ae934d5d9a6147c7ad6255ec52b9195f2baa01005eb7731a92bb14607b4fec"}
	case "darwin/arm64":
		return pin{size: 50208192, sha: "ed6dc97c09b6552ac8db7915ddae7933557ead5b687cf0f29ed50f895ef7d277"}
	default:
		return pin{}
	}
}

// VerifiedSigner проверяет файл подписанта перед запуском без исполнения его кода.
func VerifiedSigner(path string) bool {
	return verifySigner(path, signerPin(runtime.GOOS+"/"+runtime.GOARCH))
}

func verifySigner(path string, expected pin) bool {
	if expected.size <= 0 || !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != "octez-signer" {
		return false
	}
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || !safeSignerOwner(dir) {
		return false
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !safeSignerOwner(info) || info.Size() != expected.size {
		return false
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, expected.size+1))
	if err != nil || n != expected.size || hex.EncodeToString(hash.Sum(nil)) != expected.sha {
		return false
	}
	now, err := os.Lstat(path)
	return err == nil && os.SameFile(info, now) && now.Mode() == info.Mode() &&
		now.Size() == n && now.ModTime().Equal(info.ModTime()) && safeSignerOwner(now)
}

func safeSignerOwner(info os.FileInfo) bool {
	mode := info.Mode()
	if mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky|0022) != 0 {
		return false
	}
	uid := info.Sys().(*syscall.Stat_t).Uid
	if uid == uint32(os.Geteuid()) {
		return mode&0100 != 0
	}
	return uid == 0 && mode&0001 != 0
}
