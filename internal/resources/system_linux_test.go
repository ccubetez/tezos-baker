package resources

import "testing"

func TestLinuxCPU(t *testing.T) {
	if cpu := parseTicks("cpu  100 2 47 39 5 1 4 3 12 1"); cpu != (ticks{157, 44}) {
		t.Fatal(cpu)
	}
	for _, line := range []string{"", "cpu  0 0", "cpu0  1 2 3 4 5 6 7 8", "cpu 1 2 -3 4 5 6 7 8", "cpu 1 18446744073709551615 0 0 0 0 0 0"} {
		if cpu := parseTicks(line); cpu != (ticks{}) {
			t.Fatal(cpu)
		}
	}
}

func TestLinuxMemory(t *testing.T) {
	for _, tc := range []struct {
		in          string
		used, total int64
	}{
		{"MemTotal: 100 kB\nMemFree:   10 kB\nMemAvailable:  30 kB\n", 70 * 1024, 100 * 1024},
		{"MemAvailable: 0 kB\nMemTotal: 10 kB", 10240, 10240},
		{"MemTotal: 10 kB", -1, 10240},
		{"MemTotal: 10 kB\nMemAvailable: 11 kB", -1, 10240},
		{"MemTotal: 123 TB", -1, -1},
		{"MemTotal: 9223372036854775807 kB", -1, -1},
	} {
		if used, total := parseMemory(tc.in); used != tc.used || total != tc.total {
			t.Errorf("%q => %d/%d", tc.in, used, total)
		}
	}
}
