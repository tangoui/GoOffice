package perfmeasure

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// task_vm_info up through TASK_VM_INFO_REV1_COUNT.
type vmInfo struct {
	Virtual               uint64
	RegionCount, PageSize int32
	MemorySizes           [16]uint64
	PhysicalFootprint     uint64
}

type machAPI struct {
	taskInfo func(uint32, int32, *vmInfo, *uint32) int32
	self     uint32
	err      error
}

var mach = sync.OnceValue(func() machAPI {
	var api machAPI
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		api.err = err
		return api
	}
	taskInfo, err := purego.Dlsym(lib, "task_info")
	if err != nil {
		api.err = err
		return api
	}
	taskSelf, err := purego.Dlsym(lib, "task_self_trap")
	if err != nil {
		api.err = err
		return api
	}
	purego.RegisterFunc(&api.taskInfo, taskInfo)
	var self func() uint32
	purego.RegisterFunc(&self, taskSelf)
	api.self = self()
	return api
})

func ReadProcess() (Process, error) {
	api := mach()
	if api.err != nil {
		return Process{}, api.err
	}
	const taskVMInfo = 22
	var info vmInfo
	count := uint32(unsafe.Sizeof(info) / 4)
	if code := api.taskInfo(api.self, taskVMInfo, &info, &count); code != 0 {
		return Process{}, fmt.Errorf("task_info(TASK_VM_INFO): %d", code)
	}
	var usage unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &usage); err != nil {
		return Process{}, err
	}
	return Process{info.PhysicalFootprint, "task_info phys_footprint", time.Duration(unix.TimevalToNsec(usage.Utime) + unix.TimevalToNsec(usage.Stime))}, nil
}
