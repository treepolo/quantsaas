package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	"time"
)

func load(name string, v any) {
	b, e := os.ReadFile(filepath.Join(r.Dir, name))
	check(e)
	check(json.Unmarshal(b, v))
}
func physical(buf []byte) r.Probe {
	var p r.Probe
	u := func() uint32 { v := r.Order.Uint32(buf); buf = buf[4:]; return v }
	p.Total = u()
	p.Known = u()
	p.Full5 = u()
	for _, s := range [][]uint32{p.Hit[:], p.Same[:], p.Late[:], p.Early[:], p.Fate[:], p.Stocks[:], p.Years[0][:], p.Years[1][:], p.Years[2][:], p.Years[3][:], p.Years[4][:]} {
		for i := range s {
			s[i] = u()
		}
	}
	for k := range p.Expected {
		p.Expected[k] = math.Float32frombits(u())
	}
	for _, s := range [][]uint32{p.Best[:], p.Miss[:], p.More[0][:], p.More[1][:], p.More[2][:]} {
		for i := range s {
			s[i] = u()
		}
	}
	require(len(buf) == 0 && p.Valid(), "雙向統計不平衡")
	return p
}
func counts(pilot bool) {
	start := time.Now()
	out := r.Counts{Files: r.Files{}}
	for j, k := range r.Names {
		out.Groups[j].Family = j
		out.Groups[j].Name = k
	}
	scan := func(name string, first, n int) {
		f := open(name)
		for j := first; j < first+n; j++ {
			k := r.Describe(j).Family
			for w := 0; w < 2; w++ {
				p := physical(f.take(r.BothBytes / 2))
				out.Groups[k].Directions[w].Add(j, p)
			}
		}
		f.close(out.Files)
	}
	scan("singles.bin", 0, r.Single)
	if pilot {
		fmt.Printf("單週期雙向欄核對 %d\n", r.Single*2)
		return
	}
	for j := 0; j < r.Pairs; j += r.Chunk {
		scan(r.SignalFile(j), r.Single+j*r.Width, min(r.Chunk, r.Pairs-j)*r.Width)
	}
	var q r.Checkpoint
	load("profiles.json", &q)
	check(q.Check())
	check(out.Check(&q))
	saveJSON("counts.json", out)
	fmt.Printf("families=%d orientations=%d seconds=%.2f\n", r.Families, r.Columns*2, time.Since(start).Seconds())
}
func seal() {
	source()
	idx, e := r.Open(r.Dir)
	check(e)
	var q r.Checkpoint
	var z r.Counts
	var exp r.Relations
	load("profiles.json", &q)
	load("counts.json", &z)
	load("relations.json", &exp)
	check(q.Check())
	check(z.Check(&q))
	check(exp.Check())
	files := r.Files{}
	for _, set := range []r.Files{q.Files, z.Files} {
		for path, seal := range set {
			files[path] = seal
		}
	}
	for _, name := range []string{"bars.bin", "index.json", "labels.bin", "profiles.json", "counts.json", "relations.json"} {
		digestFile(files, name)
	}
	check(r.VerifySet(r.Dir, files))
	x := r.Manifest{Version: r.Edition, Parent: r.Digest, Source: r.Source, Files: files}
	saveJSON("manifest.json", x)
	b, e := os.ReadFile(filepath.Join(r.Dir, "manifest.json"))
	check(e)
	id := r.Hash(b)
	m, e := r.Mount(r.Dir, id)
	check(e)
	v := &r.View{Root: r.Dir, Catalog: m}
	t, e := v.Index()
	check(e)
	require(t.Coverage(id) == idx.Coverage(id), "索引")
	fmt.Printf("manifest=%s files=%d groups=%d\n", id, len(files), r.Families)
}
