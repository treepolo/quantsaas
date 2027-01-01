//go:build stage4capacity && amd64

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	"runtime"
	"testing"
	"time"
)

// Each slot keeps its calendar in 27 groups of 64 stocks. Convert once
// from the per-stock dictionary. No materialized 139287 x 968 cube.
const (
	changeFlags4 = clockWords4 * 8
	maxEncoded4  = changeFlags4 + dates4*8
	indexBytes4  = 4 + sha256.Size
)

type column4 [dates4]uint64
type gridSquare4 [64]uint64

// Swap each of six bit pairs in the two indices. Bit zero of row i
// becomes bit i of row zero, including the two partial edge tiles.
func transpose4(x *gridSquare4) {
	m := uint64(0xffffffff)
	for s := 32; s > 0; {
		for i := 0; i < 64; i = (i + s + 1) &^ s {
			a, b := x[i], x[i+s]
			v := (a>>s ^ b) & m
			x[i], x[i+s] = a^(v<<s), b^v
		}
		s >>= 1
		m ^= m << s
	}
}

// Store only the complete words that change. Every omitted date repeats
// the previous mask. An absent quote is already a zero in that stock's bit.
func encodeColumn4(c *column4, b []byte) []byte {
	b = b[:changeFlags4]
	var prior uint64
	for k := range clockWords4 {
		var changes uint64
		for d := k * 64; d < min(dates4, (k+1)*64); d++ {
			v := c[d]
			if v != prior {
				b = binary.LittleEndian.AppendUint64(b, v)
				changes |= 1 << (d % 64)
				prior = v
			}
		}
		binary.LittleEndian.PutUint64(b[k*8:], changes)
	}
	return b
}
func decodeColumn4(b []byte, c *column4) {
	assert(len(b) >= changeFlags4 && len(b) <= maxEncoded4, "bad column")
	at := changeFlags4
	var last uint64
	for k := range clockWords4 {
		v := binary.LittleEndian.Uint64(b[k*8:])
		d := k * 64
		for ; v != 0; v &= v - 1 {
			end := k*64 + bits.TrailingZeros64(v)
			assert(end < dates4 && at+8 <= len(b), "bad change position")
			for ; d < end; d++ {
				c[d] = last
			}
			last = binary.LittleEndian.Uint64(b[at:])
			at += 8
		}
		for ; d < min(dates4, (k+1)*64); d++ {
			c[d] = last
		}
	}
	assert(at == len(b), "trailing column bytes")
}

func header4(size int) []byte {
	census, source := os.Getenv("QS_TIMING_CENSUS"), os.Getenv("QS_TIMING_HASH")
	assert(len(census) == 64 && len(source) == 64, "unverified timing source")
	return []byte(fmt.Sprintf("column4-v1/%d/%d/%d/%s/%s/%s\n", size, dates4, r.Stocks, gridHash4, census, source))
}
func columnPath4(dir string, w int) string {
	return filepath.Join(dir, fmt.Sprintf("columns-%02d.bin", w))
}

type stockGroup4 [64][]byte

func (x *stockGroup4) column(slot, width int, c *column4) {
	var row [64][]byte
	for i, packed := range x {
		if packed != nil {
			k := int(binary.LittleEndian.Uint16(packed[slot*2:]))
			off := width*2 + k*changeFlags4
			row[i] = packed[off : off+changeFlags4]
		}
	}
	for k := range clockWords4 {
		var block gridSquare4
		for i, r := range row {
			if r != nil {
				block[i] = binary.LittleEndian.Uint64(r[k*8:])
			}
		}
		transpose4(&block)
		copy(c[k*64:], block[:])
	}
}
func (a *timeline4) transposed(w int, mem, idx []byte) uint32 {
	assert(len(idx) == a.spec.size*indexBytes4, "index size")
	var g stockGroup4
	for i := range g {
		j := 64*w + i
		if j < r.Stocks {
			g[i] = a.packed(j, mem)
			mem = mem[len(g[i]):]
		}
	}
	f, e := os.OpenFile(columnPath4(logDir4(), w), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	must(e)
	out := bufio.NewWriterSize(f, 1<<20)
	var end uint32
	var c, copyOfC column4
	var tmp [maxEncoded4]byte
	for i := range a.spec.size {
		g.column(i, a.spec.size, &c)
		b := encodeColumn4(&c, tmp[:])
		decodeColumn4(b, &copyOfC)
		assert(c == copyOfC, "calendar compression mismatch")
		if i == 0 {
			assert(c == (column4{}), "nonempty reserved slot")
		}
		if w == words4-1 && r.Stocks%64 != 0 {
			for _, v := range c {
				assert(v>>(r.Stocks%64) == 0, "stock padding")
			}
		}
		check := sha256.Sum256(b)
		end += uint32(len(b))
		entry := idx[i*indexBytes4:][:indexBytes4]
		binary.LittleEndian.PutUint32(entry, end)
		copy(entry[4:], check[:])
		_, e = out.Write(b)
		must(e)
	}
	must(out.Flush())
	must(f.Close())
	return end
}
func TestSpeed4Orientation(t *testing.T) {
	defer protect()()
	for i := range 64 {
		for j := range 64 {
			var x, y gridSquare4
			x[i] = 1 << j
			y[j] = 1 << i
			transpose4(&x)
			assert(x == y, "calendar orientation")
		}
	}
	var b [maxEncoded4]byte
	var c, out column4
	for _, step := range []int{1, 2, 63, 64, 65, dates4 - 1, dates4} {
		for d := range dates4 {
			c[d] = uint64(d/step+1) * uint64(0x09e3779b97f4a7c)
		}
		data := encodeColumn4(&c, b[:])
		decodeColumn4(data, &out)
		assert(out == c, "calendar decoder")
		clear(c[:])
		decodeColumn4(encodeColumn4(&c, b[:]), &out)
		assert(out == c, "reset decoder")
	}
	fmt.Println("basis=4096 roundtrips=14 different=0")
}
func TestSpeed4Bank(t *testing.T) {
	defer protect()()
	start := time.Now()
	a := timelines4()
	var largest int
	for w := range words4 {
		n := 0
		for j := 64 * w; j < min(64*w+64, r.Stocks); j++ {
			n += a.cache.Rows[j].Bytes
		}
		largest = max(largest, n)
	}
	assert(largest <= 210<<20 && a.spec.size*words4*indexBytes4 < 36<<20, "column memory guard")
	header := header4(a.spec.size)
	step := indexBytes4 * a.spec.size
	index := make([]byte, len(header)+words4*step)
	copy(index, header)
	runtime.GC()
	data := make([]byte, largest)
	var total int64
	for w := range words4 {
		total += int64(a.transposed(w, data, index[len(header)+step*w:][:step]))
	}
	writeNew(filepath.Join(logDir4(), "bank.bin"), index)
	fmt.Printf("stocks=%d cols=%d slots=%d roundtrips=%d bytes=%d index=%d bank=%s seconds=%.3f\n",
		r.Stocks, words4, a.spec.size, words4*a.spec.size, total, len(index), r.Hash(index), time.Since(start).Seconds())
}

type columns4 struct {
	f    [words4]*os.File
	idx  [words4][]byte
	spec *roleSlots4
}

func bank4(spec *roleSlots4) *columns4 {
	dir := artifact4("BANK")
	header := header4(spec.size)
	step := indexBytes4 * spec.size
	b, e := os.ReadFile(filepath.Join(dir, "bank.bin"))
	must(e)
	assert(len(b) == len(header)+words4*step && bytes.HasPrefix(b, header) && r.Hash(b) == os.Getenv("QS_TIMING_BANKHASH"), "different bank")
	c := &columns4{spec: spec}
	b = b[len(header):]
	for w := range words4 {
		c.idx[w] = b[:step]
		b = b[step:]
		c.f[w], e = os.Open(columnPath4(dir, w))
		must(e)
		info, e := c.f[w].Stat()
		must(e)
		assert(info.Size() == int64(binary.LittleEndian.Uint32(c.idx[w][step-indexBytes4:])), "calendar size")
	}
	return c
}
func (c *columns4) close() {
	for _, f := range c.f {
		must(f.Close())
	}
}
func (c *columns4) row(slot int, x *mask4, intersect bool) {
	assert(slot >= 0 && slot < c.spec.size, "invalid column")
	var buffer [maxEncoded4]byte
	var day column4
	for w, f := range c.f {
		p := slot * indexBytes4
		start := uint32(0)
		if p != 0 {
			start = binary.LittleEndian.Uint32(c.idx[w][p-indexBytes4:])
		}
		entry := c.idx[w][p:][:indexBytes4]
		end := binary.LittleEndian.Uint32(entry)
		assert(start < end && end-start <= maxEncoded4, "offset mismatch")
		b := buffer[:end-start]
		n, e := f.ReadAt(b, int64(start))
		if e != nil && !(e == io.EOF && n == len(b)) {
			must(e)
		}
		sum := sha256.Sum256(b)
		assert(n == len(b) && bytes.Equal(entry[4:], sum[:]), "column checksum")
		decodeColumn4(b, &day)
		if intersect {
			for d, v := range day {
				x[d][w] &= v
			}
		} else {
			for d, v := range day {
				x[d][w] = v
			}
		}
	}
}
func (c *columns4) entry(i int, m *mask4) {
	pair := c.spec.entry[i]
	c.row(pair[0], m, false)
	if pair[1] != 0 {
		c.row(pair[1], m, true)
	}
}
func (c *columns4) exit(i int, off, can *mask4) {
	pair := c.spec.exit[i]
	c.row(pair[0], off, false)
	c.row(pair[1], can, false)
}
