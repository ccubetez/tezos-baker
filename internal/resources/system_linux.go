package resources

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
)

func readSystem() (ticks, int64, int64) {
	var cpu ticks
	if f, err := os.Open("/proc/stat"); err == nil {
		line, err := bufio.NewReader(f).ReadString('\n')
		f.Close()
		if err == nil {
			cpu = parseTicks(line)
		}
	}
	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return cpu, -1, -1
	}
	used, total := parseMemory(string(mem))
	return cpu, used, total
}

// В /proc/stat guest и guest_nice уже учтены в user и nice.
// Время ожидания ввода-вывода не считаем занятостью CPU.
func parseTicks(line string) ticks {
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return ticks{}
	}
	var t ticks
	for i, field := range fields[1:9] {
		value, err := strconv.ParseUint(field, 10, 64)
		counter := &t.busy
		if i == 3 || i == 4 {
			counter = &t.idle
		}
		if err != nil || math.MaxUint64-*counter < value {
			return ticks{}
		}
		*counter += value
	}
	return t
}

func parseMemory(info string) (int64, int64) {
	var total, available int64 = -1, -1
	for line := range strings.SplitSeq(info, "\n") {
		if !strings.HasPrefix(line, "MemTotal:") && !strings.HasPrefix(line, "MemAvailable:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			continue
		}
		n, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || n < 0 || n > math.MaxInt64/1024 {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			available = n * 1024
		}
	}
	if total <= 0 {
		return -1, -1
	}
	if available < 0 || available > total {
		return -1, total
	}
	return total - available, total
}
