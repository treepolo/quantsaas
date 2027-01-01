//go:build stage4capacity && amd64

package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	r "quantsaas/internal/saas/reversal"
)

// Use separate, sequential processes for market preparation and OpenCL.
// The device process never receives credentials or an open research handle.
func TestSpeed4DeviceInput(t *testing.T) {
	defer protect()()
	p := openFast4()
	x := expandedPanel4(p)
	n := native4{terms: terms4()}
	n.bind(p, dates4)
	p.rankings = [dates4]ranking4{}
	runtime.GC()
	var row [wide4 * wide4]day4
	goals := make([]mask4, len(row))
	var z scratch4
	for a := range wide4 {
		for b := range wide4 {
			ix := wide4 + 2*b
			z.combineMasks(&p.present, &x[a], &x[ix+1], &x[ix], p.meta.Age[baseOut4+b])
			goals[a*wide4+b] = z.goal
		}
	}
	f, e := os.OpenFile(filepath.Join(logDir4(), "device.bin"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(e)
	hash := sha256.New()
	out := bufio.NewWriterSize(io.MultiWriter(f, hash), 1024*1024)
	write := func(a unsafe.Pointer, size uintptr) {
		_, e := out.Write(unsafe.Slice((*byte)(a), size))
		must(e)
	}
	header := [4]uint32{0x34435351, r.Stocks, dates4, uint32(len(row))}
	write(unsafe.Pointer(&header), unsafe.Sizeof(header))
	write(unsafe.Pointer(&n.terms), unsafe.Sizeof(n.terms))
	for d := range dates4 {
		for i := range goals {
			row[i] = goals[i][d]
		}
		write(unsafe.Pointer(&p.sessions[d*r.Stocks]), r.Stocks*unsafe.Sizeof(p.sessions[0]))
		write(unsafe.Pointer(&n.rows[d]), unsafe.Sizeof(n.rows[0]))
		write(unsafe.Pointer(&row), unsafe.Sizeof(row))
	}
	must(out.Flush())
	must(f.Sync())
	must(f.Close())
	fmt.Printf("pairs=%d quotes=%d days=%d device_input=%x\n", len(row), r.Quoted, dates4, hash.Sum(nil))
}
