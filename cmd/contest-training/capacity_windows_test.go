//go:build capacity

package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"unsafe"
)

// Applies only to the opt-in timing test, never to the server.
func TestMain(m *testing.M) {
	runtime.GOMAXPROCS(4)
	debug.SetMemoryLimit(320 << 20)
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		panic(err)
	}
	var v windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	v.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY
	v.ProcessMemoryLimit = 512 << 20
	p := unsafe.Pointer(&v)
	size := uint32(unsafe.Sizeof(v))
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(p), size); err != nil {
		panic(err)
	}
	if err = windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		panic(err)
	}
	mem := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	guard := func() {
		var info struct {
			Length, Load uint32
			Total, Free  uint64
			Other        [5]uint64
		}
		info.Length = uint32(unsafe.Sizeof(info))
		ok, _, _ := mem.Call(uintptr(unsafe.Pointer(&info)))
		if ok == 0 || info.Free < 2048<<20 {
			fmt.Fprintln(os.Stderr, "RAM guard: stopped capacity test")
			os.Exit(2)
		}
	}
	guard()
	go func() {
		for range time.Tick(time.Second) {
			guard()
		}
	}()
	code := m.Run()
	if err = windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(p), size, nil); err != nil {
		panic(err)
	}
	var counters struct {
		CB, Faults             uint32
		PeakWS, WS             uintptr
		Quota                  [4]uintptr
		Pagefile, PeakPagefile uintptr
	}
	counters.CB = uint32(unsafe.Sizeof(counters))
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&counters)), uintptr(counters.CB))
	if ok == 0 {
		panic(err)
	}
	fmt.Printf("peak_ws=%.1f MiB peak_commit=%.1f MiB limit=%d MiB\n", float64(counters.PeakWS)/(1<<20), float64(counters.PeakPagefile)/(1<<20), v.ProcessMemoryLimit>>20)
	windows.CloseHandle(job)
	os.Exit(code)
}
