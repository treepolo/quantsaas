package reversal

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBlockAndTamper(t *testing.T) {
	root := t.TempDir()
	chunk := bytes.Repeat([]byte{7}, BlockSize)
	rest := []byte{9}
	name := "bars.bin"
	path := filepath.Join(root, name)
	if e := os.WriteFile(path, append(chunk, rest...), 0600); e != nil {
		t.Fatal(e)
	}
	v := View{Root: root, Catalog: Files{name: {BlockSize + 1, []string{Hash(chunk), Hash(rest)}}}}
	var z [2]byte
	if v.Read(name, BlockSize-1, &z) != nil || z != [2]byte{7, 9} {
		t.Fatal(z)
	}
	if v.Read(name, BlockSize, &z) == nil || v.Read("../bars.bin", 0, &z) == nil || v.Read(name, -1, &z) == nil {
		t.Fatal("bounds")
	}
	if e := os.WriteFile(path, append(chunk, 0), 0600); e != nil {
		t.Fatal(e)
	}
	v.recent = ""
	if v.Read(name, BlockSize-1, &z) == nil {
		t.Fatal("tamper")
	}
	if _, e := Mount(root, "../bad"); e == nil {
		t.Fatal("path")
	}
}
func TestShapeAPI(t *testing.T) {
	h := (Index{Calendar: make([]string, Days)}).Coverage("")
	if h.Parameters != 6860740 || h.Columns != 13658139 || h.Directions != 27316278 || h.Cells != 997044147 {
		t.Fatal(h)
	}
	if !((Probe{}).Valid()) || (Probe{Hit: [3]uint32{1}}).Valid() {
		t.Fatal("invariants")
	}
}
