package power

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPMSetBattery(t *testing.T) {
	for _, test := range []struct {
		text string
		want Battery
	}{
		{"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1234567)  4%; discharging; 0:20 remaining", Battery{"battery", 4}},
		{"Now drawing from 'AC Power'\n -InternalBattery-0 (id=501)  100%; charged", Battery{"ac", 100}},
		{"Now drawing from 'AC Power'\n", Battery{"ac", -1}},
		{"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=123)  900%; discharging", Battery{"battery", -1}},
		{"", Battery{"unknown", -1}},
	} {
		if got := parsePMSet(test.text); got != test.want {
			t.Errorf("got %+v, want %+v", got, test.want)
		}
	}
}

func TestLinuxPower(t *testing.T) {
	root := t.TempDir()
	write := func(rel, val string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(val+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want Battery, critical bool) {
		t.Helper()
		got := readSysfs(root)
		if got != want || Critical(got) != critical {
			t.Fatalf("got %+v critical=%v, expected %+v critical=%v", got, Critical(got), want, critical)
		}
	}
	write("hid/type", "Battery")
	write("hid/scope", "Device")
	write("hid/capacity", "0")
	check(Battery{"unknown", -1}, false)
	write("AC/type", "Mains")
	write("AC/online", "1")
	check(Battery{"ac", -1}, false)
	write("BAT0/type", "Battery")
	write("BAT0/status", "Charging")
	write("BAT0/capacity", "4")
	check(Battery{"ac", 4}, false)
	write("BAT0/status", "Discharging")
	write("AC/online", "0")
	check(Battery{"battery", 4}, true)
	write("BAT0/capacity", "0")
	check(Battery{"battery", 0}, true)
	write("BAT0/capacity", "1000")
	check(Battery{"battery", -1}, false)
}
