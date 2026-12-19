package resources

import (
	"math"
	"os"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const (
	hostCPULoadInfo = 3
	hostVMInfo64    = 4
)

type hostStats func(uint32, int32, *uint32, *uint32) int32

type machHost struct {
	port           uint32
	stats, stats64 hostStats
}

// Один порт Mach на время работы процесса. Не запускаем top или vm_stat
// и не получаем новое право отправки на каждом измерении.
var host = sync.OnceValue(func() machHost {
	var self func() uint32
	var h machHost
	for name, dst := range map[string]any{
		"mach_host_self":    &self,
		"host_statistics":   &h.stats,
		"host_statistics64": &h.stats64,
	} {
		addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil || addr == 0 {
			return machHost{}
		}
		purego.RegisterFunc(dst, addr)
	}
	h.port = self()
	return h
})

func readSystem() (ticks, int64, int64) {
	h := host()
	if h.port == 0 {
		return ticks{}, -1, -1
	}
	var cpu ticks
	var counters [4]uint32 // user, system, idle, nice
	count := uint32(len(counters))
	if h.stats(h.port, hostCPULoadInfo, &counters[0], &count) == 0 && count == 4 {
		cpu = ticks{busy: uint64(counters[0]) + uint64(counters[1]) + uint64(counters[3]), idle: uint64(counters[2])}
	}

	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil || total == 0 || total > math.MaxInt64 {
		return cpu, -1, -1
	}
	// Размер результата host_statistics64 передаётся в 32-битных словах.
	var vm [128]uint32
	count = uint32(len(vm))
	if h.stats64(h.port, hostVMInfo64, &vm[0], &count) != 0 || count > uint32(len(vm)) {
		return cpu, -1, int64(total)
	}
	return cpu, usedMemory(vm[:count], int64(os.Getpagesize()), int64(total)), int64(total)
}

func usedMemory(vm []uint32, pageSize, total int64) int64 {
	// Смещения стабильной части vm_statistics64_data_t в mach/vm_statistics.h.
	const wire, purgeable, compressor, internal = 3, 22, 32, 35
	if len(vm) <= internal || pageSize <= 0 {
		return -1
	}
	pages := int64(vm[internal]) - int64(vm[purgeable]) + int64(vm[wire]) + int64(vm[compressor])
	if pages <= 0 || pages > total/pageSize {
		return -1
	}
	return pages * pageSize
}
