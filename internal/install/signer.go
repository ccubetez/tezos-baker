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
// octez-signer-26.1/bin/octez-signer из проверенных архивов Tzinit в pins.go.
func signerPin(platform string) pin {
	switch platform {
	case "linux/amd64", "linux/arm64":
		return binaries[platform]["octez-signer"]
	case "darwin/amd64":
		return pin{size: 50435616, sha: "bee2482d21f74930e46a3f800c687780da0877c5745d98ff20bddd19cc82904a"}
	case "darwin/arm64":
		return pin{size: 50225328, sha: "2ddcb7e650e38167339544e71a8c566888dfb302ad7fca0607ed5f26207909e4"}
	default:
		return pin{}
	}
}

// Даже до обновления узла сохраняем доступ к проверенному подписанту 26.0.
func signer260(platform string) pin {
	switch platform {
	case "linux/amd64":
		return pin{size: 35622140, sha: "116455bddf9d17c84bd16c72a1bfe1285d913f06ba11019c74510197be66a81c"}
	case "linux/arm64":
		return pin{size: 37554540, sha: "e71865a5484c0341ec75f67aa795debf6de828eadd74217519aa79b424da2980"}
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
	platform := runtime.GOOS + "/" + runtime.GOARCH
	return verifySigner(path, signerPin(platform)) || verifySigner(path, signer260(platform))
}

func verifySigner(path string, expected pin) bool {
	return filepath.Base(path) == "octez-signer" && verifyExecutable(path, expected)
}

func verifyExecutable(path string, expected pin) bool {
	if expected.size <= 0 || !filepath.IsAbs(path) || filepath.Clean(path) != path {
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
