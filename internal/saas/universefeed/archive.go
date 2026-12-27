package universefeed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/parquet-go/parquet-go"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// All names below are derived from the authenticated owner and server hashes.
// Publication of the manifest is last. Failed writes cannot replace old data.
type Partition struct {
	Market string
	Year   int
	Hash   string
	Rows   int
}
type Manifest struct {
	Corporate   *Corporate `json:",omitempty"`
	Request     Request
	RetrievedMS int64
	Parts       []Partition
	Gaps        []Gap
}
type Archive struct {
	Root  string
	Owner uint
}

func (a Archive) dir() string { return filepath.Join(a.Root, fmt.Sprint(a.Owner)) }
func digestFile(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func publish(dir, ext string, write func(*os.File) error) (string, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, ".stage-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	if e = write(f); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return "", e
	}
	hash, e := digestFile(f.Name())
	if e != nil {
		return "", e
	}
	target := filepath.Join(dir, hash+ext)
	if prior, err := digestFile(target); err == nil {
		if prior != hash {
			return "", errors.New("既有分區毀損")
		}
		return hash, nil
	}
	return hash, os.Rename(f.Name(), target)
}
func (a Archive) Save(req Request, b Batch) (string, error) {
	if a.Owner == 0 || len(b.Quotes) == 0 {
		return "", errors.New("空資料或缺少擁有者")
	}
	if e := req.Validate(); e != nil {
		return "", e
	}
	m := Manifest{Request: req, RetrievedMS: b.RetrievedMS, Gaps: b.Gaps, Corporate: b.Corporate}
	parts := map[int][]Quote{}
	for _, q := range b.Quotes {
		d, e := timeDate(q.Date)
		if e != nil || q.Market != req.market() || q.Source != req.Source {
			return "", errors.New("分區不符")
		}
		parts[d] = append(parts[d], q)
	}
	for y, rows := range parts {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Date != rows[j].Date {
				return rows[i].Date < rows[j].Date
			}
			return rows[i].Symbol < rows[j].Symbol
		})
		dir := filepath.Join(a.dir(), req.market(), fmt.Sprint(y))
		hash, e := publish(dir, ".parquet", func(f *os.File) error { return parquet.Write(f, rows) })
		if e != nil {
			return "", e
		}
		m.Parts = append(m.Parts, Partition{req.market(), y, hash, len(rows)})
	}
	sort.Slice(m.Parts, func(i, j int) bool { return m.Parts[i].Year < m.Parts[j].Year })
	return publish(a.dir(), ".json", func(f *os.File) error { return json.NewEncoder(f).Encode(m) })
}
func timeDate(s string) (int, error) { d, e := time.Parse(time.DateOnly, s); return d.Year(), e }
func verified(dir, hash, ext string) (string, error) {
	if _, e := hex.DecodeString(hash); len(hash) != 64 || e != nil {
		return "", errors.New("無效版本")
	}
	path := filepath.Join(dir, hash+ext)
	d, e := digestFile(path)
	if e != nil || d != hash {
		return "", errors.New("指定版本缺漏或內容已變更")
	}
	return path, nil
}
func (a Archive) Open(hash string) (Manifest, error) {
	var m Manifest
	path, e := verified(a.dir(), hash, ".json")
	if e != nil {
		return m, e
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return m, e
	}
	e = json.Unmarshal(data, &m)
	return m, e
}
func (a Archive) Read(p Partition) ([]Quote, error) {
	if p.Market != "US" && p.Market != "TW" {
		return nil, errors.New("市場代碼不符")
	}
	path, e := verified(filepath.Join(a.dir(), p.Market, fmt.Sprint(p.Year)), p.Hash, ".parquet")
	if e != nil {
		return nil, e
	}
	rows, e := parquet.ReadFile[Quote](path)
	if e == nil && len(rows) != p.Rows {
		return nil, errors.New("分區列數不符")
	}
	return rows, e
}
