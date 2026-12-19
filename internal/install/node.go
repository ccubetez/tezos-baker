package install

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	// OctezVersion и контрольные суммы в pins.go меняются вместе.
	OctezVersion = "26.1"
	fingerprint  = "7AE089A61391B6C20186DE05AB2D2EF43BE148D3"
	linuxURL     = "https://octez.tezos.com/releases/octez-v" + OctezVersion + "/binaries/"
	signatures   = "https://gitlab.com/api/v4/projects/3836952/packages/generic/octez-binaries-" + OctezVersion + "/" + OctezVersion + "/"
	macURL       = "https://github.com/drchrispinnock/homebrew-octez/releases/download/octez-v" + OctezVersion + "/"
)

var node = []string{"octez-node"}
var services = []string{"octez-client", "octez-baker", "octez-accuser", "octez-dal-node", "octez-signer"}

func assets(system, arch string, names []string) map[string]asset {
	pins := binaries[system+"/"+arch]
	if len(pins) == 0 {
		return nil
	}
	if arch == "amd64" {
		arch = "x86_64"
	}
	a := make(map[string]asset)
	if names[0] == "octez-node" {
		a["sapling-spend.params"] = asset{"https://download.z.cash/downloads/sapling-spend.params", 47958396, "8e48ffd23abb3a5fd9c5589204f32d9c31285a04b78096ba40a79b75677efc13"}
		a["sapling-output.params"] = asset{"https://download.z.cash/downloads/sapling-output.params", 3592860, "2f0ebbcbb9bb0bcffe95a397e7eba89c29eb4dde6191c339db88570e3f3fb0e4"}
	}
	if system == "linux" {
		a["octez.asc"] = asset{"https://packages.nomadic-labs.com/octez.asc", 17010, "5dfceecd3dc3f7674a4cd2e91a380a5d5efe99a7dd65031b8339dac981f75665"}
	}
	for _, name := range names {
		p := pins[name]
		if system == "linux" {
			a[name] = asset{linuxURL + arch + "/" + name, p.size, p.sha}
			a[name+".sig"] = asset{signatures + arch + "-" + name + ".sig", 1132, p.sig}
		} else if name != "octez-accuser" {
			// В macOS accuser входит в архив baker.
			a[name+".tar.gz"] = asset{macURL + name + "-" + OctezVersion + "-" + arch + "-macos.tar.gz", p.size, p.sha}
		}
	}
	return a
}

func PlanNode(ctx context.Context) (Plan, error)     { return planFor(ctx, node) }
func PlanServices(ctx context.Context) (Plan, error) { return planFor(ctx, services) }

func planFor(ctx context.Context, names []string) (Plan, error) {
	a := assets(runtime.GOOS, runtime.GOARCH, names)
	if len(a) == 0 {
		return Plan{}, errors.New("для этой архитектуры нет проверенной сборки Octez")
	}
	p := Plan{Title: "Octez " + OctezVersion}
	if runtime.GOOS == "darwin" {
		p.Title += " (Tzinit)"
	}
	if names[0] == "octez-node" {
		p.Title += " · узел и параметры Sapling"
	} else {
		p.Title += " · клиент, бейкер, DAL, подписант и accuser"
	}
	for _, f := range a {
		p.Size += f.size
	}
	if runtime.GOOS == "linux" {
		if _, err := exec.LookPath("gpg"); err != nil {
			return Plan{}, errors.New("для проверки подписи установите GnuPG и откройте приложение заново")
		}
	} else if req := MacRequirements(names[0] != "octez-node"); len(req.Missing) > 0 {
		return Plan{}, missingError(req.Missing)
	}
	return p, ctx.Err()
}

// Изолированная связка ключей. Не читаем пользовательский gpg.conf.
func verifyGPG(ctx context.Context, tmp string, names []string) error {
	ring := filepath.Join(tmp, "nl.gpg")
	gpg := func(args ...string) ([]byte, error) {
		args = append([]string{"--batch", "--no-options", "--homedir", tmp, "--no-autostart"}, args...)
		return exec.CommandContext(ctx, "gpg", args...).Output()
	}
	if _, err := gpg("--dearmor", "--output", ring, filepath.Join(tmp, "octez.asc")); err != nil {
		return errors.New("GnuPG не смог открыть ключ Nomadic Labs")
	}
	for _, name := range names {
		path := filepath.Join(tmp, name)
		status, err := gpg("--no-default-keyring", "--keyring", ring, "--status-fd=1", "--verify", path+".sig", path)
		if err != nil || !trustedSignatures(string(status)) {
			return fmt.Errorf("GPG-подпись %s не подтверждена. Установка отменена", name)
		}
	}
	return nil
}
func trustedSignatures(status string) bool {
	seen := map[string]bool{}
	for _, line := range strings.Split(status, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "[GNUPG:]" {
			continue
		}
		switch f[1] {
		case "VALIDSIG":
			if len(f) != 12 || f[11] != fingerprint {
				return false
			}
			seen[f[2]] = true
		case "BADSIG", "ERRSIG", "EXPKEYSIG", "EXPSIG", "REVKEYSIG":
			return false
		}
	}
	return len(seen) == 2
}

// Распаковываем только известные обычные файлы в закрытую папку.
func extract(ctx context.Context, tmp, name string) error {
	f, err := os.Open(filepath.Join(tmp, name+".tar.gz"))
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 1<<30))
	outputs := map[string]bool{name: true}
	if name == "octez-baker" {
		outputs["octez-accuser"] = true
	}
	for len(outputs) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err != nil {
			return fmt.Errorf("неполный архив Tzinit для %s", name)
		}
		output, ok := strings.CutPrefix(h.Name, name+"-"+OctezVersion+"/bin/")
		if !ok || !outputs[output] {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > 1<<30 {
			return errors.New("неверный файл в архиве")
		}
		binary, err := os.OpenFile(filepath.Join(tmp, output), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.CopyN(binary, tr, h.Size)
		if err = errors.Join(err, binary.Close()); err != nil {
			return err
		}
		delete(outputs, output)
	}
	return nil
}
func installParams(tmp, binDir string, a map[string]asset) error {
	dir := binDir
	for _, folder := range []string{"share", "zcash-params"} {
		dir = filepath.Join(dir, folder)
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			return errors.New("проверьте папку параметров Sapling")
		}
	}
	for _, name := range []string{"sapling-spend.params", "sapling-output.params"} {
		dest := filepath.Join(dir, name)
		if st, err := os.Lstat(dest); err == nil {
			if !st.Mode().IsRegular() || st.Size() != a[name].size {
				return errors.New("конфликт параметров Sapling")
			}
			f, err := os.Open(dest)
			if err != nil {
				return err
			}
			h := sha256.New()
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil || hex.EncodeToString(h.Sum(nil)) != a[name].sha {
				return errors.New("неверная контрольная сумма установленных параметров Sapling")
			}
			continue
		}
		if err := publish(filepath.Join(tmp, name), dest); err != nil {
			return err
		}
	}
	return nil
}

// Установка в отдельную папку приложения. Системные файлы не изменяются.
func InstallNode(ctx context.Context, p Plan, binDir string, progress func(int64)) error {
	return install(ctx, p, binDir, progress, node)
}

func InstallServices(ctx context.Context, p Plan, binDir string, progress func(int64)) error {
	return install(ctx, p, binDir, progress, services)
}

var pinnedVersion = regexp.MustCompile(`\bOctez\s+` + regexp.QuoteMeta(OctezVersion) + `(?:[)\s]|$)`)

func checkBinary(ctx context.Context, path string) error {
	if err := os.Chmod(path, 0700); err != nil {
		return err
	}
	check, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(check, path, "--version").Output()
	if err != nil || !pinnedVersion.Match(output) {
		return fmt.Errorf("%s не прошёл проверку запуска Octez %s", filepath.Base(path), OctezVersion)
	}
	return nil
}

func install(ctx context.Context, p Plan, binDir string, progress func(int64), names []string) error {
	plan, err := planFor(ctx, names)
	if err != nil {
		return err
	}
	if plan != p {
		return errors.New("обновите план установки Octez")
	}
	binDir, err = filepath.Abs(binDir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(binDir, name)); !os.IsNotExist(err) {
			return fmt.Errorf("%s уже установлен в этой папке", name)
		}
	}
	tmp, err := tempDir(binDir)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	a := assets(runtime.GOOS, runtime.GOARCH, names)
	m := &meter{progress: progress}
	for name, file := range a {
		if err := download(ctx, file, filepath.Join(tmp, name), "", "", m); err != nil {
			return fmt.Errorf("%s — %w", name, err)
		}
	}
	if runtime.GOOS == "linux" {
		if err := verifyGPG(ctx, tmp, names); err != nil {
			return err
		}
	} else {
		for _, name := range names {
			if name != "octez-accuser" {
				if err := extract(ctx, tmp, name); err != nil {
					return err
				}
			}
		}
	}
	for _, name := range names {
		if err := checkBinary(ctx, filepath.Join(tmp, name)); err != nil {
			return err
		}
	}
	if names[0] == "octez-node" {
		if err := installParams(tmp, binDir, a); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, name := range names {
		if err := publish(filepath.Join(tmp, name), filepath.Join(binDir, name)); err != nil {
			for _, prior := range names[:i] {
				dst := filepath.Join(binDir, prior)
				st, _ := os.Lstat(dst)
				own, _ := os.Lstat(filepath.Join(tmp, prior))
				if st != nil && own != nil && os.SameFile(st, own) {
					os.Remove(dst)
				}
			}
			return err
		}
	}
	return nil
}
