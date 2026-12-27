package api

import "testing"

func TestUniverseHistory(t *testing.T) {
	a := memberInterval{ID: "issuer1", First: "2000-01-01", Last: "2002-01-01", Published: "2000-01-02"}
	b := memberInterval{ID: "issuer2", First: "2002-01-02", Published: "2002-01-02"}
	c := b
	c.ID = a.ID
	s := universeSpec{History: map[string][]memberInterval{"US/X": {b, a}, "US/Y": {c}}}
	if s.validateCalendar() != nil || s.resolve("US/X", "2000-01-01").ID != "" || s.resolve("US/X", "2001-01-01").ID != s.resolve("US/Y", "2002-02-01").ID || s.resolve("US/X", "2002-02-01").ID != b.ID {
		t.Fatal(s)
	}
	s.History["US/X"] = append(s.History["US/X"], b)
	if s.validateCalendar() == nil {
		t.Fatal("overlap")
	}
}
