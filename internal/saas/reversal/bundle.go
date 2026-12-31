package reversal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const BlockSize = 1 << 20

type Seal struct {
	Bytes  int64
	Blocks []string
}
type Files map[string]Seal
type Manifest struct {
	Version, Parent, Source string
	Files                   Files
}

func Hash(b []byte) string { a := sha256.Sum256(b); return hex.EncodeToString(a[:]) }
func ManifestID(id string) bool {
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == sha256.Size
}
func Paths() map[string]int64 {
	_, powerSize := PowerOffset(0, 0, 0)
	names := map[string]int64{
		"index.json": 0, "labels.bin": 0, "bars.bin": int64(AllBars * 56),
		"allcols.bin": Single * 73 * 48, "moments.bin": powerSize, "singles.bin": Single * BothBytes,
		"profiles.json": 0, "counts.json": 0, "relations.json": 0,
	}
	for i := 0; i < Pairs; i += Chunk {
		n := int64(min(Chunk, Pairs-i))
		names[SignalFile(i)] = n * Width * BothBytes
		names[PairFile(i)] = n * PairBytes
	}
	return names
}
func VerifySet(dir string, files Files) error {
	expected := Paths()
	if len(expected) != len(files) {
		return Err
	}
	for name, want := range expected {
		seal, ok := files[name]
		if !ok || seal.Bytes <= 0 || want != 0 && seal.Bytes != want || want == 0 && seal.Bytes > 32<<20 || int64(len(seal.Blocks)) != (seal.Bytes+BlockSize-1)/BlockSize {
			return Err
		}
		f, e := os.Stat(filepath.Join(dir, name))
		if e != nil || !f.Mode().IsRegular() || f.Size() != seal.Bytes {
			return Err
		}
	}
	return nil
}
func Mount(dir, id string) (Files, error) {
	if !ManifestID(id) {
		return nil, Err
	}
	file, e := os.Open(filepath.Join(dir, "manifest.json"))
	if e != nil {
		return nil, Err
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, 8<<20))
	var m Manifest
	if e != nil || Hash(raw) != id || json.Unmarshal(raw, &m) != nil || m.Version != Edition || m.Parent != Digest || m.Source != Source {
		return nil, Err
	}
	if e = VerifySet(dir, m.Files); e != nil {
		return nil, e
	}
	return m.Files, nil
}

// A range request verifies every accessed block without rehashing tens of GB.
type View struct {
	Root    string
	Catalog Files
	recent  string
	page    int
	data    []byte
}

func (v *View) Block(name string, page int) ([]byte, error) {
	f, ok := v.Catalog[name]
	if !ok || page < 0 || page >= len(f.Blocks) || filepath.Base(name) != name {
		return nil, Err
	}
	if page == v.page && name == v.recent && len(v.data) > 0 {
		return v.data, nil
	}
	off := int64(page) * BlockSize
	b := make([]byte, min(BlockSize, f.Bytes-off))
	file, e := os.Open(filepath.Join(v.Root, name))
	if e != nil {
		return nil, Err
	}
	defer file.Close()
	if _, e = file.ReadAt(b, off); e != nil || Hash(b) != f.Blocks[page] {
		return nil, Err
	}
	v.recent = name
	v.data = b
	v.page = page
	return b, nil
}
func (v *View) Read(name string, off int64, dest any) error {
	size := int64(binary.Size(dest))
	if size < 0 || off < 0 || size > 32<<20 || off > v.Catalog[name].Bytes-size {
		return Err
	}
	b, e := v.Block(name, int(off/BlockSize))
	if e != nil {
		return e
	}
	b = b[off%BlockSize:]
	if int64(len(b)) >= size {
		return binary.Read(bytes.NewReader(b[:size]), Order, dest)
	}
	data := make([]byte, size)
	n := copy(data, b)
	for int64(n) < size {
		b, e = v.Block(name, int((off+int64(n))/BlockSize))
		if e != nil {
			return e
		}
		n += copy(data[n:], b)
	}
	return binary.Read(bytes.NewReader(data), Order, dest)
}
func (v *View) JSON(name string, dst any) error {
	q := v.Catalog[name]
	if q.Bytes == 0 || q.Bytes > 32<<20 {
		return Err
	}
	b := make([]byte, q.Bytes)
	if e := v.Read(name, 0, b); e != nil {
		return e
	}
	if json.Unmarshal(b, dst) != nil {
		return Err
	}
	return nil
}
func (v *View) Index() (Index, error) {
	var x Index
	if e := v.JSON("index.json", &x); e != nil || !x.Valid() {
		return Index{}, Err
	}
	return x, nil
}
func (v *View) Series(m Stock) ([]Bar, error) {
	if m.From < 0 || m.Count <= 0 || m.Count > Days || m.From+m.Count > AllBars {
		return nil, Err
	}
	b := make([]Bar, m.Count)
	if e := v.Read("bars.bin", int64(m.From)*56, b); e != nil {
		return nil, Err
	}
	return b, nil
}
func (v *View) Rank(role int, key uint32) (uint32, error) {
	if role < 0 || role > 2 || key == 0 {
		return 0, Err
	}
	var stamp [64]byte
	if v.Read("labels.bin", 0, &stamp) != nil || string(stamp[:]) != Digest {
		return 0, Err
	}
	at := int64(64 + Days)
	for r := 0; r < 3; r++ {
		var n uint32
		if v.Read("labels.bin", at, &n) != nil || n > AllBars || n == 0 {
			return 0, Err
		}
		at += 4
		if r == role {
			var bar uint32
			if key >= n || v.Read("labels.bin", at+int64(key)*4, &bar) != nil || bar >= AllBars {
				return 0, Err
			}
			return bar, nil
		}
		at += int64(n) * 4
	}
	return 0, Err
}

type Aggregate struct {
	N              int
	Mean, Min, Max float64
	Low, High      int
}

func (a *Aggregate) Add(x float64, col int) {
	if a.N == 0 || x < a.Min || x == a.Min && col < a.Low {
		a.Min = x
		a.Low = col
	}
	if a.N == 0 || x > a.Max || x == a.Max && col < a.High {
		a.Max = x
		a.High = col
	}
	a.N++
	a.Mean += (x - a.Mean) / float64(a.N)
}

type ProfileGroup struct {
	Family           int
	Name             string
	Deltas, Positive [3][24]Aggregate
}
type Checkpoint struct {
	Files  Files
	Groups [Families]ProfileGroup
}

func (c Checkpoint) Check() error {
	n := 0
	for f, g := range c.Groups {
		want := 1
		if f >= 6 {
			want = 239
		}
		if f >= 33 {
			want = Pairs
		}
		if f >= 35 {
			want *= 239
		}
		if g.Family != f || g.Name != Names[f] {
			return Err
		}
		for i := range g.Deltas {
			for k, r := range g.Deltas[i] {
				if r.N != want || g.Positive[i][k].N != want {
					return fmt.Errorf("欄位覆蓋不全 %d %d %d", f, i, k)
				}
			}
		}
		n += want
	}
	if n != Columns {
		return Err
	}
	return nil
}
