package resources

import "testing"

func TestMacMemory(t *testing.T) {
	var vm [38]uint32
	vm[3], vm[22], vm[32], vm[35] = 10, 2, 8, 47
	for _, pageSize := range []int64{4096, 16384} {
		if used := usedMemory(vm[:], pageSize, 1024*pageSize); used != 63*pageSize {
			t.Fatal(used)
		}
	}
	if usedMemory(vm[:30], 4096, 1048576) != -1 || usedMemory(vm[:], 4096, 32*4096) != -1 {
		t.Error("неверные данные Mach")
	}
}
