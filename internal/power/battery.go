// Package power управляет питанием, пока у контроллера есть активные задачи.
package power

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Battery struct {
	Source  string // ac, battery, unknown
	Percent int    // -1, если ОС не сообщает заряд
}

func Critical(b Battery) bool {
	return b.Source == "battery" && b.Percent >= 0 && b.Percent <= 5
}

func Read() Battery {
	switch runtime.GOOS {
	case "linux":
		return readSysfs("/sys/class/power_supply")
	case "darwin":
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "/usr/bin/pmset", "-g", "batt").Output(); err == nil {
			return parsePMSet(string(out))
		}
	}
	return Battery{"unknown", -1}
}

var pmCharge = regexp.MustCompile("\\b([0-9]{1,3})%")

func parsePMSet(output string) Battery {
	b := Battery{"unknown", -1}
	header, devices, _ := strings.Cut(output, "\n")
	switch {
	case strings.Contains(header, "'AC Power'"):
		b.Source = "ac"
	case strings.Contains(header, "'Battery Power'"), strings.Contains(header, "'UPS Power'"):
		b.Source = "battery"
	}
	if match := pmCharge.FindStringSubmatch(devices); match != nil {
		if n, err := strconv.Atoi(match[1]); err == nil && n <= 100 {
			b.Percent = n
		}
	}
	return b
}

func readSysfs(root string) Battery {
	b := Battery{"unknown", -1}
	devices, err := os.ReadDir(root)
	if err != nil {
		return b
	}
	var total, count int
	var charging, discharging, ac, incomplete bool
	for _, device := range devices {
		get := func(attr string) string {
			data, _ := os.ReadFile(filepath.Join(root, device.Name(), attr))
			return strings.TrimSpace(string(data))
		}
		// В sysfs видны также батареи мышей и клавиатур.
		if get("scope") == "Device" || get("present") == "0" {
			continue
		}
		kind := get("type")
		switch {
		case kind == "Battery", kind == "UPS":
			if n, err := strconv.Atoi(get("capacity")); err == nil && n >= 0 && n <= 100 {
				count++
				total += n
			} else {
				incomplete = true
			}
			switch get("status") {
			case "Discharging":
				discharging = true
			case "Charging":
				charging = true
			}
		case kind == "Mains", kind == "Wireless", strings.HasPrefix(kind, "USB"):
			ac = ac || get("online") == "1"
		}
	}
	switch {
	case discharging && !charging:
		b.Source = "battery"
	case ac || charging:
		b.Source = "ac"
	}
	if count > 0 && !incomplete {
		b.Percent = total / count
	}
	return b
}
