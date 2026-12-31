package main

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	"time"
)

// The native score files are large. Bind every 1 MiB while streaming once.
// Later random access can authenticate a single field without reading the archive.
type stream struct {
	file   *os.File
	name   string
	buffer []byte
	left   []byte
	seal   r.Seal
}

func open(name string) *stream {
	f, e := os.Open(filepath.Join(r.Dir, name))
	check(e)
	return &stream{file: f, name: name, buffer: make([]byte, r.BlockSize)}
}
func (s *stream) pull() bool {
	n, e := io.ReadFull(s.file, s.buffer)
	if e == io.EOF {
		return false
	}
	if e != io.ErrUnexpectedEOF {
		check(e)
	}
	s.left = s.buffer[:n]
	s.seal.Blocks = append(s.seal.Blocks, r.Hash(s.left))
	s.seal.Bytes += int64(n)
	return true
}
func (s *stream) take(n int) []byte {
	if len(s.left) == 0 {
		require(s.pull(), "提前結束 "+s.name)
	}
	if len(s.left) >= n {
		a := s.left[:n]
		s.left = s.left[n:]
		return a
	}
	b := make([]byte, n)
	k := copy(b, s.left)
	s.left = nil
	copy(b[k:], s.take(n-k))
	return b
}
func (s *stream) close(files r.Files) {
	require(len(s.left) == 0 && !s.pull(), "尾端多出資料 "+s.name)
	check(s.file.Close())
	files[s.name] = s.seal
}
func digestFile(files r.Files, name string) {
	s := open(name)
	for s.pull() {
		s.left = nil
	}
	s.close(files)
}
func link(name string) {
	dir := ".cache/fast2/full"
	if name == "allcols.bin" {
		dir = ".cache/fast2"
	}
	src := filepath.Join(dir, name)
	dst := filepath.Join(r.Dir, name)
	a, e := os.Stat(src)
	check(e)
	b, e := os.Stat(dst)
	if os.IsNotExist(e) {
		check(os.Link(src, dst))
		return
	}
	check(e)
	require(os.SameFile(a, b), "其他檔案已佔用 "+name)
}
func dbl(b []byte) float64 { return math.Float64frombits(r.Order.Uint64(b)) }
func count(b []byte) int64 { return int64(r.Order.Uint32(b)) }

type census [479][73]int64

func moments(g *r.ProfileGroup, id int, m *r.Table) {
	a := m[72]
	n := float64(a.N)
	mu := a.Sum / n
	variance := a.Square/n - mu*mu
	scale := math.Sqrt(max(variance, 0))
	require(n > 0 && n <= r.Quoted && variance >= -1e-9*max(1, mu*mu) && !math.IsInf(variance, 0), "母體分布")
	for i, v := range m[:72] {
		k := float64(v.N)
		if v.N < 1 || v.N >= a.N || !(v.Square >= -1e-10) || math.IsInf(v.Square, 0) || math.IsNaN(v.Sum) || math.IsInf(v.Sum, 0) {
			panic(fmt.Sprintf("位置 %d/%d", id, i))
		}
		z := 0.
		if scale > 0 {
			z = (v.Sum/k - (a.Sum-v.Sum)/(n-k)) / scale
		}
		g.Deltas[i/24][i%24].Add(z, id)
	}
}
func directions(g *r.ProfileGroup, id int, m *r.Table) {
	a := m[72]
	for i, v := range m {
		if v.N <= 0 || v.Positive < 0 || v.Positive > v.N || v.Positive > a.Positive || a.Positive-v.Positive > a.N-v.N || !(v.Low <= v.High) || math.IsInf(v.Low, 0) || math.IsInf(v.High, 0) {
			panic(fmt.Sprintf("方向 %d/%d", id, i))
		}
		if i == 72 {
			break
		}
		diff := float64(v.Positive)/float64(v.N) - float64(a.Positive-v.Positive)/float64(a.N-v.N)
		g.Positive[i/24][i%24].Add(diff, id)
	}
}
func plain(src *stream, c *r.Checkpoint, id int) {
	var row r.Table
	read(bytes.NewReader(src.take(73*48)), &row)
	g := &c.Groups[r.Describe(id).Family]
	moments(g, id, &row)
	directions(g, id, &row)
}

// The sum files and sign files have different orders. Walk each in its
// native order, with the common physical column ID as the join key.
func runProfiles(pilot bool) {
	start := time.Now()
	var c r.Checkpoint
	c.Files = r.Files{}
	for i, name := range r.Names {
		c.Groups[i].Family = i
		c.Groups[i].Name = name
	}
	link("allcols.bin")
	x := open("allcols.bin")
	for j := 0; j < r.Single; j++ {
		plain(x, &c, j)
	}
	x.close(c.Files)
	link("moments.bin")
	s := open("moments.bin")
	var n census
	var m [2]r.Table
	for k := 478; k >= 3; k-- {
		v := s.take(73 * 4)
		for b := 0; b < 73; b++ {
			n[k][b] = count(v[4*b:])
			require(n[k][b] > 0 && n[k][b] <= r.Quoted, "非預期暖機筆數")
		}
		for l := min(240, k); l >= max(3, k+2-240); l-- {
			g := k + 2 - l
			if g == l {
				continue
			}
			for f := 2; f < l; f++ {
				if f == g {
					continue
				}
				v = s.take(73 * 32)
				for b := 0; b < 73; b++ {
					z := v[32*b:]
					m[0][b].N = n[k][b]
					m[1][b].N = n[k][b]
					m[0][b].Sum = dbl(z)
					m[0][b].Square = dbl(z[8:])
					m[1][b].Sum = dbl(z[16:])
					m[1][b].Square = dbl(z[24:])
				}
				col := r.ID(35, 0, f, l, g)
				moments(&c.Groups[35], col, &m[0])
				moments(&c.Groups[36], col+1, &m[1])
			}
		}
		if pilot && k == 476 {
			break
		}
	}
	if !pilot {
		s.close(c.Files)
	} else {
		check(s.file.Close())
	}
	var src *stream
	for i := 0; i < r.Pairs; i++ {
		if i%r.Chunk == 0 {
			name := r.PairFile(i)
			link(name)
			src = open(name)
		}
		id := r.Single + i*r.Width
		p := r.Describe(id)
		for _, col := range []int{id, id + 1, id + 2 + (p.F-2)*2, id + 3 + (p.F-2)*2, id + 2 + (p.L-2)*2, id + 3 + (p.L-2)*2} {
			plain(src, &c, col)
		}
		for g := 2; g <= 240; g++ {
			v := src.take(73 * 40)
			if p.F == g || p.L == g || pilot {
				continue
			}
			for b := 0; b < 73; b++ {
				z := v[b*40:]
				m[0][b].N = n[p.L+g-2][b]
				m[1][b].N = m[0][b].N
				m[0][b].Positive = count(z)
				m[1][b].Positive = count(z[4:])
				m[0][b].Low = dbl(z[8:])
				m[0][b].High = dbl(z[16:])
				m[1][b].Low = dbl(z[24:])
				m[1][b].High = dbl(z[32:])
			}
			col := id + 2 + (g-2)*2
			directions(&c.Groups[35], col, &m[0])
			directions(&c.Groups[36], col+1, &m[1])
		}
		if (i+1)%r.Chunk == 0 || i+1 == r.Pairs {
			src.close(c.Files)
		}
		if pilot && i == 2 {
			check(src.file.Close())
			fmt.Println("分布及首尾索引小測通過")
			return
		}
	}
	check(c.Check())
	var total int64
	for _, m := range c.Files {
		total += m.Bytes
	}
	require(total == 36214967704 && len(c.Files) == 58, "統計資料數量")
	saveJSON("profiles.json", c)
	fmt.Printf("columns=%d cells=%d bytes=%d seconds=%.3f\n", r.Columns, r.Cells, total, time.Since(start).Seconds())
}
