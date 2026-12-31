package contesttrain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadBoundary(t *testing.T) {
	root := t.TempDir()
	dir := account(root, 1)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	st := Stock{Symbol: "2330"}
	h, e := store(dir, st)
	if e != nil {
		t.Fatal(e)
	}
	idx := Index{Edition: Edition, Calendar: []string{"2012-01-02", "2017-12-29"}, Members: []Entry{{"2330", h}}}
	id, e := store(dir, idx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root, 1, id); e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root, 2, id); e == nil {
		t.Fatal("owner")
	}
	if _, e = Open(root, 1, "../escape"); e == nil {
		t.Fatal("path")
	}
	for _, d := range []string{"2011-12-31", "2018-01-01", "2021-01-01", "2026-01-01", "2017-02-29"} {
		idx.Calendar[1] = d
		bad, e := store(dir, idx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = Open(root, 1, bad); e == nil {
			t.Fatal(d)
		}
	}
	if e = os.WriteFile(filepath.Join(dir, h+".json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Load(root, 1, idx.Members[0]); e == nil {
		t.Fatal("tamper")
	}
	for _, id := range []string{"9103", "0050", "2330A", "A000", ""} {
		if validID(id) {
			t.Fatal(id)
		}
	}
	if !validID("1234") {
		t.Fatal("ordinary")
	}
}
