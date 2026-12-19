package updates

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	bundleDir    = "Tezos Baker.app"
	bundlePrefix = bundleDir + "/Contents/"
	bundleBinary = bundlePrefix + "MacOS/tezos-baker"
	bundlePlist  = bundlePrefix + "Info.plist"
)

func upgradeFrom(old, next string) bool {
	a, ok := feedVersion(old)
	b, valid := feedVersion(next)
	return ok && valid && slices.Compare(a[:], b[:]) < 0
}

func bundleVersion(info []byte) string {
	type item struct {
		XMLName xml.Name
		Text    string     `xml:",chardata"`
		Nested  []struct{} `xml:",any"`
	}
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dicts   []struct {
			Items []item `xml:",any"`
		} `xml:"dict"`
	}
	if xml.Unmarshal(info, &plist) != nil || len(plist.Dicts) != 1 {
		return ""
	}
	values := map[string]string{}
	items := plist.Dicts[0].Items
	for len(items) > 0 {
		if len(items) < 2 || items[0].XMLName.Local != "key" || len(items[0].Nested)+len(items[1].Nested) != 0 {
			return ""
		}
		key, val := items[0].Text, items[1]
		if _, found := values[key]; found {
			return ""
		}
		switch key {
		case "LSUIElement", "NSHighResolutionCapable":
			if val.XMLName.Local != "true" {
				return ""
			}
		case "CFBundleDevelopmentRegion", "CFBundleDisplayName", "CFBundleExecutable", "CFBundleIconFile", "CFBundleIdentifier", "CFBundleInfoDictionaryVersion", "CFBundleName", "CFBundlePackageType", "CFBundleShortVersionString", "CFBundleVersion", "LSApplicationCategoryType", "LSMinimumSystemVersion":
			if val.XMLName.Local != "string" {
				return ""
			}
		default:
			return ""
		}
		values[key] = val.Text
		items = items[2:]
	}
	if values["CFBundleExecutable"] != "tezos-baker" || values["CFBundleIdentifier"] != "org.tezosbaker.desktop" ||
		values["CFBundlePackageType"] != "APPL" || values["CFBundleShortVersionString"] != values["CFBundleVersion"] {
		return ""
	}
	return values["CFBundleVersion"]
}

// Те же две секции Mach-O, что проверяются перед публикацией в verify-release.py.
func universalExecutable(data []byte) bool {
	be, le := binary.BigEndian.Uint32, binary.LittleEndian.Uint32
	if len(data) < 48 || be(data) != 0xcafebabe || be(data[4:]) != 2 {
		return false
	}
	end := 48
	for i, cpu := range []uint32{0x01000007, 0x0100000c} {
		header := data[8+20*i:]
		offset, size := int(be(header[8:])), int(be(header[12:]))
		if be(header) != cpu || be(header[16:]) != 14 || offset%16384 != 0 || offset < end || size < 32 || offset+size > len(data) {
			return false
		}
		part := data[offset : offset+size]
		if le(part) != 0xfeedfacf || le(part[4:]) != cpu || le(part[8:]) != be(header[4:]) || le(part[12:]) != 2 {
			return false
		}
		end = offset + size
	}
	return end == len(data)
}

func unpackBundle(ctx context.Context, stage string, data []byte, version string) error {
	// Распаковываем только обычные файлы из package.py, каждый ровно один раз.
	limits := map[string]uint64{
		bundleBinary: 96 << 20, bundlePlist: 64 << 10,
		bundlePrefix + "Resources/tezos-baker.icns":       16 << 20,
		bundlePrefix + "Resources/ThirdPartyLicenses.txt": 2 << 20,
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != len(limits) {
		return ErrIntegrity
	}
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if f.Name == bundleBinary {
			mode = 0755
		}
		if f.Mode() != mode || f.UncompressedSize64 == 0 || f.UncompressedSize64 > limits[f.Name] {
			return ErrIntegrity
		}
		delete(limits, f.Name)
		rd, err := f.Open()
		if err != nil {
			return ErrIntegrity
		}
		contents, err := io.ReadAll(io.LimitReader(rd, int64(f.UncompressedSize64)+1))
		if closeErr := rd.Close(); err != nil || closeErr != nil || len(contents) != int(f.UncompressedSize64) {
			return ErrIntegrity
		}
		if f.Name == bundleBinary && !universalExecutable(contents) || f.Name == bundlePlist && bundleVersion(contents) != version {
			return ErrIntegrity
		}
		out := filepath.Join(stage, f.Name)
		if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
			return ErrDisk
		}
		fd, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return ErrDisk
		}
		if _, err = fd.Write(contents); err == nil {
			err = fd.Sync()
		}
		if closeErr := fd.Close(); err != nil || closeErr != nil {
			return ErrDisk
		}
	}
	return nil
}

// Текущая установка должна находиться непосредственно в каталоге Applications.
// Временная папка остаётся резервной копией только после атомарного обмена.
func applyBundle(ctx context.Context, exe string, roots []string, data []byte, r Release, quarantine func(string) error, swap func(string, string) error) error {
	root, found := strings.CutSuffix(exe, "/"+bundleBinary)
	if !found || !slices.Contains(roots, root) {
		return ErrManual
	}
	if physical, err := filepath.EvalSymlinks(exe); err != nil || physical != exe {
		return ErrManual
	}
	current := filepath.Join(root, bundleDir)
	info := filepath.Join(root, bundlePlist)
	prior, err := os.Lstat(current)
	if err != nil || !prior.IsDir() {
		return ErrManual
	}
	if st, err := os.Lstat(info); err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return ErrManual
	}
	old, err := os.ReadFile(info)
	if err != nil {
		return ErrManual
	}
	if !upgradeFrom(bundleVersion(old), r.Version) {
		return ErrIntegrity
	}
	stage, err := os.MkdirTemp(root, ".Tezos-Baker-backup-")
	if err != nil {
		return ErrManual
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(stage)
		}
	}()
	if err := unpackBundle(ctx, stage, data, r.Version); err != nil {
		return err
	}
	fresh := filepath.Join(stage, bundleDir)
	if quarantine(filepath.Join(stage, bundleBinary)) != nil || quarantine(fresh) != nil {
		return ErrDisk
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if now, err := os.Lstat(current); err != nil || !os.SameFile(prior, now) {
		return ErrIntegrity
	}
	if swap(fresh, current) != nil {
		return ErrManual
	}
	committed = true
	return nil
}
