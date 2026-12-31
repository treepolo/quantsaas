package reversal

import "testing"

func TestOutcomes(t *testing.T) {
	b := make([]Bar, 61)
	for j := range b {
		b[j] = Bar{Time: uint16(j + Warm), C: 100}
	}
	if f, v := FlagFuture(b, 0); f != 3 || v != NoRally60|NoFall20 {
		t.Fatal(f, v)
	}
	b[1].C = 110
	b[2].C = 88
	if f, _ := FlagFuture(b, 0); f != 1 {
		t.Fatal("first pass", f)
	}
	b[1].C = 90
	b[2].C = 125
	if f, v := FlagFuture(b, 0); f != 2 || v != Continues {
		t.Fatal(f, v)
	}
	b[1].Flags = NoBuy
	if Executable(b, 0, 0) != 2 || Executable(b, 0, 1) != 1 {
		t.Fatal("limit")
	}
	if f, v := FlagFuture(b[1:], 0); f != 1 || v&NoRally60 != 0 {
		t.Fatal(f, v)
	}
	if f, _ := FlagFuture(b, 60); f != 4 {
		t.Fatal(f)
	}
	if f, _ := FlagFuture(append(b[:1:1], b[2:]...), 0); f != 4 {
		t.Fatal("gap")
	}
}
